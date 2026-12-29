package meshwa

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

var MeshwatchtowerCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshwatchtower",
	Summary: "Generate procedural outpost watchtower GLBs (wooden, firelookout, military, medieval, prison, scifi), and guard towers: military steel, a frontier fort tower and a sci-fi perimeter tower, and lookout posts: a timber cabin on a braced tower and a scrap metal one",
	Define:  mwtwDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"military-steel", "military"}, {"frontier", "frontier"}, {"scifi-guard", "scifi"}},
	Command: mgdtCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"lookout", "lookout"}, {"scrap", "scrap"}},
	Command: WatchpostCommand,
})

const (
	mwtwDefaultPreset    = "wooden"
	mwtwDefaultScale     = 1.0
	mwtwDefaultStairs    = true
	mwtwDefaultSpotlight = true
	mwtwDefaultSeed      = int64(1)
)

type mwtwOptions struct {
	Preset      string
	Scale       float64
	TowerHeight float64
	Stairs      bool
	Spotlight   bool
	Finish      string
	Seed        int64
}

type mwtwReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	TowerHeight float64    `json:"towerHeight"`
	Stairs      bool       `json:"stairs"`
	Spotlight   bool       `json:"spotlight"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mwtwResult struct {
	clikit.Result
	mwtwReport
}

func mwtwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		preset      string
		scale       float64
		towerHeight float64
		stairs      bool
		spotlight   bool
		finish      string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwtwDefaultPreset, "watchtower `style`: wooden, firelookout, military, medieval, prison, or scifi")
	fs.Float64Var(&scale, "scale", mwtwDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&towerHeight, "tower-height", 0, "support structure `height` in meters (0 uses style default)")
	fs.BoolVar(&stairs, "stairs", mwtwDefaultStairs, "include access ladder or switchback stairs")
	fs.BoolVar(&spotlight, "spotlight", mwtwDefaultSpotlight, "include roof/rail searchlight, hanging lantern, or signal brazier")
	fs.StringVar(&finish, "finish", "", "material `finish`: wood, stone, olive, concrete, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwtwDefaultSeed, "deterministic PRNG `seed` for structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh watchtower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh watchtower needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mwtwValidPreset(preset) {
			return clikit.Usagef("-style must be wooden, firelookout, military, medieval, prison, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight < 0 {
			return clikit.Usagef("-tower-height must be finite and >= 0, got %v", towerHeight)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mwtwValidFinish(finish) {
			return clikit.Usagef("-finish must be wood, stone, olive, concrete, or scifi, got %q", finish)
		}

		opts := mwtwOptions{
			Preset:      preset,
			Scale:       scale,
			TowerHeight: towerHeight,
			Stairs:      stairs,
			Spotlight:   spotlight,
			Finish:      finish,
			Seed:        seed,
		}

		rep, err := mwtwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwtwResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwatchtower"},
			mwtwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, height=%.2fm, scale=%.2f, stairs=%t, spotlight=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.TowerHeight, rep.Scale, rep.Stairs, rep.Spotlight, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwtwValidPreset(p string) bool {
	switch p {
	case "wooden", "firelookout", "military", "medieval", "prison", "scifi":
		return true
	default:
		return false
	}
}

func mwtwValidFinish(f string) bool {
	switch f {
	case "wood", "stone", "olive", "concrete", "scifi":
		return true
	default:
		return false
	}
}

func mwtwDefaultFinishForPreset(preset string) string {
	switch preset {
	case "wooden", "firelookout":
		return "wood"
	case "military":
		return "olive"
	case "medieval":
		return "stone"
	case "prison":
		return "concrete"
	case "scifi":
		return "scifi"
	default:
		return "wood"
	}
}

func mwtwDefaultHeightForPreset(preset string) float64 {
	switch preset {
	case "wooden":
		return 5.2
	case "firelookout":
		return 8.5
	case "military":
		return 6.4
	case "medieval":
		return 7.6
	case "prison":
		return 7.2
	case "scifi":
		return 8.0
	default:
		return 6.0
	}
}

type mwtwVec3 struct {
	x, y, z float64
}

func mwtwV3(x, y, z float64) mwtwVec3 {
	return mwtwVec3{x: x, y: y, z: z}
}

func mwtwAdd(a, b mwtwVec3) mwtwVec3 {
	return mwtwVec3{x: a.x + b.x, y: a.y + b.y, z: a.z + b.z}
}

func mwtwSub(a, b mwtwVec3) mwtwVec3 {
	return mwtwVec3{x: a.x - b.x, y: a.y - b.y, z: a.z - b.z}
}

func mwtwMul(a mwtwVec3, s float64) mwtwVec3 {
	return mwtwVec3{x: a.x * s, y: a.y * s, z: a.z * s}
}

func mwtwCross(a, b mwtwVec3) mwtwVec3 {
	return mwtwVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mwtwDot(a, b mwtwVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mwtwLen(a mwtwVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mwtwNorm(a mwtwVec3) mwtwVec3 {
	l := mwtwLen(a)
	if l < 1e-12 {
		return mwtwVec3{x: 0, y: 1, z: 0}
	}
	return mwtwVec3{x: a.x / l, y: a.y / l, z: a.z / l}
}

// mwtwRNG is a deterministic splitmix64 PRNG.
type mwtwRNG struct {
	state uint64
}

func mwtwNewRNG(seed int64) *mwtwRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mwtwRNG{state: s}
}

func (r *mwtwRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwtwRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mwtwRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

// mwtwSubmesh accumulates indexed triangles for one material slot.
type mwtwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mwtwSubmesh) addVertex(p, n mwtwVec3, u, v float64) uint32 {
	nn := mwtwNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwtwSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mwtwSubmesh) addQuad(a, b, c, d, n mwtwVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mwtwSubmesh) addTriFlat(a, b, c mwtwVec3) {
	n := mwtwNorm(mwtwCross(mwtwSub(b, a), mwtwSub(c, a)))
	ia := m.addVertex(a, n, 0, 0)
	ib := m.addVertex(b, n, 1, 0)
	ic := m.addVertex(c, n, 0.5, 1)
	m.addTri(ia, ib, ic)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (m *mwtwSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mwtwV3(x0, y0, z1), mwtwV3(x1, y0, z1), mwtwV3(x1, y1, z1), mwtwV3(x0, y1, z1), mwtwV3(0, 0, 1), 0, 0, sx, sy)
	// -Z back
	m.addQuad(mwtwV3(x1, y0, z0), mwtwV3(x0, y0, z0), mwtwV3(x0, y1, z0), mwtwV3(x1, y1, z0), mwtwV3(0, 0, -1), 0, 0, sx, sy)
	// +X right
	m.addQuad(mwtwV3(x1, y0, z1), mwtwV3(x1, y0, z0), mwtwV3(x1, y1, z0), mwtwV3(x1, y1, z1), mwtwV3(1, 0, 0), 0, 0, sz, sy)
	// -X left
	m.addQuad(mwtwV3(x0, y0, z0), mwtwV3(x0, y0, z1), mwtwV3(x0, y1, z1), mwtwV3(x0, y1, z0), mwtwV3(-1, 0, 0), 0, 0, sz, sy)
	// +Y top
	m.addQuad(mwtwV3(x0, y1, z1), mwtwV3(x1, y1, z1), mwtwV3(x1, y1, z0), mwtwV3(x0, y1, z0), mwtwV3(0, 1, 0), 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mwtwV3(x0, y0, z0), mwtwV3(x1, y0, z0), mwtwV3(x1, y0, z1), mwtwV3(x0, y0, z1), mwtwV3(0, -1, 0), 0, 0, sx, sz)
}

// addBeam appends an oriented rectangular strut from p0 to p1 with cross-section w x d.
func (m *mwtwSubmesh) addBeam(p0, p1 mwtwVec3, w, d float64) {
	axis := mwtwSub(p1, p0)
	length := mwtwLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mwtwMul(axis, 1.0/length)
	ref := mwtwV3(0, 1, 0)
	if math.Abs(mwtwDot(dir, ref)) > 0.95 {
		ref = mwtwV3(1, 0, 0)
	}
	right := mwtwNorm(mwtwCross(dir, ref))
	up := mwtwNorm(mwtwCross(right, dir))

	hw, hd := w*0.5, d*0.5
	off := [4]mwtwVec3{
		mwtwAdd(mwtwMul(right, -hw), mwtwMul(up, -hd)),
		mwtwAdd(mwtwMul(right, hw), mwtwMul(up, -hd)),
		mwtwAdd(mwtwMul(right, hw), mwtwMul(up, hd)),
		mwtwAdd(mwtwMul(right, -hw), mwtwMul(up, hd)),
	}
	var b0, b1 [4]mwtwVec3
	for i := 0; i < 4; i++ {
		b0[i] = mwtwAdd(p0, off[i])
		b1[i] = mwtwAdd(p1, off[i])
	}
	// Four side faces (CCW from outside).
	sideNormals := [4]mwtwVec3{
		mwtwMul(up, -1),
		right,
		up,
		mwtwMul(right, -1),
	}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		m.addQuad(b0[j], b0[i], b1[i], b1[j], sideNormals[i], w, 0, 0, length)
	}
	// End caps.
	m.addQuad(b0[2], b0[3], b0[0], b0[1], mwtwMul(dir, -1), w, 0, 0, d)
	m.addQuad(b1[1], b1[0], b1[3], b1[2], dir, w, 0, 0, d)
}

// addFrustum appends a vertical tapered cylinder/frustum along Y from y0 to y1.
func (m *mwtwSubmesh) addFrustum(cx, y0, y1, cz, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	h := y1 - y0
	if h < 1e-6 {
		return
	}
	slope := (r0 - r1) / h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mwtwV3(cx+r0*c0, y0, cz+r0*s0)
		p01 := mwtwV3(cx+r0*c1, y0, cz+r0*s1)
		p11 := mwtwV3(cx+r1*c1, y1, cz+r1*s1)
		p10 := mwtwV3(cx+r1*c0, y1, cz+r1*s0)

		n0 := mwtwNorm(mwtwV3(c0, slope, s0))
		n1 := mwtwNorm(mwtwV3(c1, slope, s1))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i00 := m.addVertex(p00, n0, u0, 0)
		i01 := m.addVertex(p01, n1, u1, 0)
		i11 := m.addVertex(p11, n1, u1, h)
		i10 := m.addVertex(p10, n0, u0, h)
		m.addTri(i00, i10, i11)
		m.addTri(i00, i11, i01)
	}
	// Bottom cap.
	if r0 > 1e-5 {
		cb := m.addVertex(mwtwV3(cx, y0, cz), mwtwV3(0, -1, 0), 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			v0 := m.addVertex(mwtwV3(cx+r0*math.Cos(a0), y0, cz+r0*math.Sin(a0)), mwtwV3(0, -1, 0), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(mwtwV3(cx+r0*math.Cos(a1), y0, cz+r0*math.Sin(a1)), mwtwV3(0, -1, 0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(cb, v0, v1)
		}
	}
	// Top cap.
	if r1 > 1e-5 {
		ct := m.addVertex(mwtwV3(cx, y1, cz), mwtwV3(0, 1, 0), 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			v0 := m.addVertex(mwtwV3(cx+r1*math.Cos(a0), y1, cz+r1*math.Sin(a0)), mwtwV3(0, 1, 0), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(mwtwV3(cx+r1*math.Cos(a1), y1, cz+r1*math.Sin(a1)), mwtwV3(0, 1, 0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(ct, v1, v0)
		}
	}
}

// addOrientedCylinder appends a cylinder/frustum between p0 (radius r0) and p1 (radius r1).
func (m *mwtwSubmesh) addOrientedCylinder(p0, p1 mwtwVec3, r0, r1 float64, segs int) {
	axis := mwtwSub(p1, p0)
	length := mwtwLen(axis)
	if length < 1e-6 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	dir := mwtwMul(axis, 1.0/length)
	ref := mwtwV3(0, 1, 0)
	if math.Abs(mwtwDot(dir, ref)) > 0.95 {
		ref = mwtwV3(1, 0, 0)
	}
	uAxis := mwtwNorm(mwtwCross(dir, ref))
	vAxis := mwtwNorm(mwtwCross(dir, uAxis))

	ringPt := func(center mwtwVec3, rad, ang float64) (mwtwVec3, mwtwVec3) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mwtwAdd(mwtwMul(uAxis, ca), mwtwMul(vAxis, sa))
		return mwtwAdd(center, mwtwMul(radial, rad)), radial
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		q00, n0 := ringPt(p0, r0, a0)
		q01, n1 := ringPt(p0, r0, a1)
		q11, _ := ringPt(p1, r1, a1)
		q10, _ := ringPt(p1, r1, a0)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i00 := m.addVertex(q00, n0, u0, 0)
		i01 := m.addVertex(q01, n1, u1, 0)
		i11 := m.addVertex(q11, n1, u1, length)
		i10 := m.addVertex(q10, n0, u0, length)
		m.addTri(i00, i01, i11)
		m.addTri(i00, i11, i10)
	}
	// End caps.
	if r0 > 1e-5 {
		nCap := mwtwMul(dir, -1)
		c0 := m.addVertex(p0, nCap, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			q0, _ := ringPt(p0, r0, a0)
			q1, _ := ringPt(p0, r0, a1)
			v0 := m.addVertex(q0, nCap, 0, 0)
			v1 := m.addVertex(q1, nCap, 1, 0)
			m.addTri(c0, v1, v0)
		}
	}
	if r1 > 1e-5 {
		c1 := m.addVertex(p1, dir, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			q0, _ := ringPt(p1, r1, a0)
			q1, _ := ringPt(p1, r1, a1)
			v0 := m.addVertex(q0, dir, 0, 0)
			v1 := m.addVertex(q1, dir, 1, 0)
			m.addTri(c1, v0, v1)
		}
	}
}

// addPyramidRoof appends a four-sided pitched hip/pyramid roof with overhang.
func (m *mwtwSubmesh) addPyramidRoof(cx, baseY, cz, sx, sz, roofH, thick float64) {
	hx, hz := sx*0.5, sz*0.5
	apex := mwtwV3(cx, baseY+roofH, cz)
	c0 := mwtwV3(cx-hx, baseY, cz+hz)
	c1 := mwtwV3(cx+hx, baseY, cz+hz)
	c2 := mwtwV3(cx+hx, baseY, cz-hz)
	c3 := mwtwV3(cx-hx, baseY, cz-hz)

	m.addTriFlat(c0, c1, apex)
	m.addTriFlat(c1, c2, apex)
	m.addTriFlat(c2, c3, apex)
	m.addTriFlat(c3, c0, apex)

	// Eave fascia skirt and underside soffit.
	if thick > 0 {
		m.addBox(cx, baseY-thick*0.5, cz, sx, thick, sz)
	}
}

// addTorusRing appends a horizontal circular ring (e.g., holographic scanner ring).
func (m *mwtwSubmesh) addTorusRing(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 6 {
		minSegs = 6
	}
	for i := 0; i < majSegs; i++ {
		u0 := 2 * math.Pi * float64(i) / float64(majSegs)
		u1 := 2 * math.Pi * float64(i+1) / float64(majSegs)
		cu0, su0 := math.Cos(u0), math.Sin(u0)
		cu1, su1 := math.Cos(u1), math.Sin(u1)

		for j := 0; j < minSegs; j++ {
			v0 := 2 * math.Pi * float64(j) / float64(minSegs)
			v1 := 2 * math.Pi * float64(j+1) / float64(minSegs)
			cv0, sv0 := math.Cos(v0), math.Sin(v0)
			cv1, sv1 := math.Cos(v1), math.Sin(v1)

			pt := func(cu, su, cv, sv float64) (mwtwVec3, mwtwVec3) {
				r := majorR + minorR*cv
				p := mwtwV3(cx+r*cu, cy+minorR*sv, cz+r*su)
				n := mwtwV3(cv*cu, sv, cv*su)
				return p, n
			}

			p00, n00 := pt(cu0, su0, cv0, sv0)
			p10, n10 := pt(cu1, su1, cv0, sv0)
			p11, n11 := pt(cu1, su1, cv1, sv1)
			p01, n01 := pt(cu0, su0, cv1, sv1)

			i00 := m.addVertex(p00, n00, float64(i)/float64(majSegs), float64(j)/float64(minSegs))
			i10 := m.addVertex(p10, n10, float64(i+1)/float64(majSegs), float64(j)/float64(minSegs))
			i11 := m.addVertex(p11, n11, float64(i+1)/float64(majSegs), float64(j+1)/float64(minSegs))
			i01 := m.addVertex(p01, n01, float64(i)/float64(majSegs), float64(j+1)/float64(minSegs))

			m.addTri(i00, i11, i10)
			m.addTri(i00, i01, i11)
		}
	}
}

type mwtwSlots struct {
	structure *mwtwSubmesh // logs, stone masonry, steel stilts, concrete shaft, sci-fi armor
	deck      *mwtwSubmesh // planked deck, parapet walls, cab walls, battlements
	roof      *mwtwSubmesh // shingle roof, corrugated metal roof, roof slab, canopy
	glass     *mwtwSubmesh // lookout windows, tinted cab glass, sensor viewport
	emissive  *mwtwSubmesh // searchlight lens, lantern glow, brazier fire, holo scanner
	detail    *mwtwSubmesh // ladders, stairs, handrails, sandbags, loudspeaker, hardware
}

func mwtwNewSlots() *mwtwSlots {
	return &mwtwSlots{
		structure: &mwtwSubmesh{},
		deck:      &mwtwSubmesh{},
		roof:      &mwtwSubmesh{},
		glass:     &mwtwSubmesh{},
		emissive:  &mwtwSubmesh{},
		detail:    &mwtwSubmesh{},
	}
}

func (s *mwtwSlots) all() []*mwtwSubmesh {
	return []*mwtwSubmesh{s.structure, s.deck, s.roof, s.glass, s.emissive, s.detail}
}

type mwtwPalette struct {
	structureColor [3]float64
	structureRough float32
	structureMetal float32

	deckColor [3]float64
	deckRough float32
	deckMetal float32

	roofColor [3]float64
	roofRough float32
	roofMetal float32

	glassColor [3]float64
	glassRough float32
	glassMetal float32

	emissiveColor [3]float64
	emissiveBoost float64

	detailColor [3]float64
	detailRough float32
	detailMetal float32
}

func mwtwPaletteForFinish(finish, preset string) mwtwPalette {
	switch finish {
	case "stone":
		return mwtwPalette{
			structureColor: [3]float64{0.46, 0.45, 0.42},
			structureRough: 0.90,
			structureMetal: 0.02,
			deckColor:      [3]float64{0.38, 0.34, 0.29},
			deckRough:      0.86,
			deckMetal:      0.04,
			roofColor:      [3]float64{0.32, 0.27, 0.25},
			roofRough:      0.82,
			roofMetal:      0.05,
			glassColor:     [3]float64{0.18, 0.22, 0.26},
			glassRough:     0.16,
			glassMetal:     0.15,
			emissiveColor:  [3]float64{1.00, 0.52, 0.14},
			emissiveBoost:  2.2,
			detailColor:    [3]float64{0.24, 0.23, 0.22},
			detailRough:    0.68,
			detailMetal:    0.55,
		}
	case "olive":
		return mwtwPalette{
			structureColor: [3]float64{0.31, 0.34, 0.26},
			structureRough: 0.62,
			structureMetal: 0.65,
			deckColor:      [3]float64{0.27, 0.30, 0.23},
			deckRough:      0.66,
			deckMetal:      0.48,
			roofColor:      [3]float64{0.23, 0.25, 0.21},
			roofRough:      0.58,
			roofMetal:      0.70,
			glassColor:     [3]float64{0.16, 0.23, 0.24},
			glassRough:     0.14,
			glassMetal:     0.20,
			emissiveColor:  [3]float64{1.00, 0.94, 0.78},
			emissiveBoost:  2.4,
			detailColor:    [3]float64{0.58, 0.52, 0.39},
			detailRough:    0.88,
			detailMetal:    0.08,
		}
	case "concrete":
		return mwtwPalette{
			structureColor: [3]float64{0.56, 0.57, 0.56},
			structureRough: 0.88,
			structureMetal: 0.04,
			deckColor:      [3]float64{0.46, 0.48, 0.49},
			deckRough:      0.78,
			deckMetal:      0.12,
			roofColor:      [3]float64{0.34, 0.36, 0.38},
			roofRough:      0.72,
			roofMetal:      0.32,
			glassColor:     [3]float64{0.12, 0.17, 0.21},
			glassRough:     0.10,
			glassMetal:     0.25,
			emissiveColor:  [3]float64{0.96, 0.98, 1.00},
			emissiveBoost:  2.5,
			detailColor:    [3]float64{0.28, 0.30, 0.32},
			detailRough:    0.55,
			detailMetal:    0.72,
		}
	case "scifi":
		return mwtwPalette{
			structureColor: [3]float64{0.24, 0.27, 0.32},
			structureRough: 0.36,
			structureMetal: 0.78,
			deckColor:      [3]float64{0.18, 0.21, 0.26},
			deckRough:      0.42,
			deckMetal:      0.72,
			roofColor:      [3]float64{0.30, 0.34, 0.40},
			roofRough:      0.34,
			roofMetal:      0.82,
			glassColor:     [3]float64{0.14, 0.44, 0.58},
			glassRough:     0.08,
			glassMetal:     0.30,
			emissiveColor:  [3]float64{0.18, 0.86, 1.00},
			emissiveBoost:  2.6,
			detailColor:    [3]float64{0.38, 0.42, 0.48},
			detailRough:    0.40,
			detailMetal:    0.85,
		}
	default: // "wood"
		emissive := [3]float64{1.00, 0.76, 0.34}
		if preset == "firelookout" {
			emissive = [3]float64{1.00, 0.84, 0.50}
		}
		return mwtwPalette{
			structureColor: [3]float64{0.42, 0.29, 0.18},
			structureRough: 0.86,
			structureMetal: 0.03,
			deckColor:      [3]float64{0.52, 0.37, 0.23},
			deckRough:      0.82,
			deckMetal:      0.03,
			roofColor:      [3]float64{0.28, 0.21, 0.17},
			roofRough:      0.84,
			roofMetal:      0.08,
			glassColor:     [3]float64{0.42, 0.56, 0.64},
			glassRough:     0.12,
			glassMetal:     0.12,
			emissiveColor:  emissive,
			emissiveBoost:  2.1,
			detailColor:    [3]float64{0.34, 0.25, 0.17},
			detailRough:    0.80,
			detailMetal:    0.15,
		}
	}
}

// mwtwBuildWatchtower generates the multi-material watchtower scene and report.
func mwtwBuildWatchtower(opts mwtwOptions) (*scenemodel.Built, mwtwReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwtwDefaultPreset
	}
	if !mwtwValidPreset(preset) {
		return nil, mwtwReport{}, fmt.Errorf("gen mesh watchtower: invalid style %q", preset)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mwtwDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, mwtwReport{}, fmt.Errorf("gen mesh watchtower: invalid scale %v", scale)
	}
	towerH := opts.TowerHeight
	if towerH == 0 {
		towerH = mwtwDefaultHeightForPreset(preset)
	}
	if math.IsNaN(towerH) || math.IsInf(towerH, 0) || towerH <= 0 {
		return nil, mwtwReport{}, fmt.Errorf("gen mesh watchtower: invalid tower-height %v", towerH)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mwtwDefaultFinishForPreset(preset)
	}
	if !mwtwValidFinish(finish) {
		return nil, mwtwReport{}, fmt.Errorf("gen mesh watchtower: invalid finish %q", finish)
	}

	rng := mwtwNewRNG(opts.Seed)
	slots := mwtwNewSlots()

	switch preset {
	case "wooden":
		mwtwBuildWooden(slots, towerH, opts.Stairs, opts.Spotlight, rng)
	case "firelookout":
		mwtwBuildFireLookout(slots, towerH, opts.Stairs, opts.Spotlight, rng)
	case "military":
		mwtwBuildMilitary(slots, towerH, opts.Stairs, opts.Spotlight, rng)
	case "medieval":
		mwtwBuildMedieval(slots, towerH, opts.Stairs, opts.Spotlight, rng)
	case "prison":
		mwtwBuildPrison(slots, towerH, opts.Stairs, opts.Spotlight, rng)
	case "scifi":
		mwtwBuildSciFi(slots, towerH, opts.Stairs, opts.Spotlight, rng)
	}

	// Scale and ground cleanly on y=0.
	minY := math.Inf(1)
	for _, sub := range slots.all() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * scale)
			sub.positions[i].Y = float32(float64(sub.positions[i].Y) * scale)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * scale)
			if y := float64(sub.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range slots.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mwtwPaletteForFinish(finish, preset)
	matDefs := []struct {
		sub *mwtwSubmesh
		mat scenemodel.Material
	}{
		{
			sub: slots.structure,
			mat: scenemodel.Material{
				Name:      "watchtower_structure",
				BaseColor: math3d.Vec4{X: float32(pal.structureColor[0]), Y: float32(pal.structureColor[1]), Z: float32(pal.structureColor[2]), W: 1},
				Roughness: pal.structureRough,
				Metallic:  pal.structureMetal,
			},
		},
		{
			sub: slots.deck,
			mat: scenemodel.Material{
				Name:      "watchtower_deck",
				BaseColor: math3d.Vec4{X: float32(pal.deckColor[0]), Y: float32(pal.deckColor[1]), Z: float32(pal.deckColor[2]), W: 1},
				Roughness: pal.deckRough,
				Metallic:  pal.deckMetal,
			},
		},
		{
			sub: slots.roof,
			mat: scenemodel.Material{
				Name:      "watchtower_roof",
				BaseColor: math3d.Vec4{X: float32(pal.roofColor[0]), Y: float32(pal.roofColor[1]), Z: float32(pal.roofColor[2]), W: 1},
				Roughness: pal.roofRough,
				Metallic:  pal.roofMetal,
			},
		},
		{
			sub: slots.glass,
			mat: scenemodel.Material{
				Name:      "watchtower_glass",
				BaseColor: math3d.Vec4{X: float32(pal.glassColor[0]), Y: float32(pal.glassColor[1]), Z: float32(pal.glassColor[2]), W: 1},
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
			},
		},
		{
			sub: slots.emissive,
			mat: scenemodel.Material{
				Name:      "watchtower_emissive",
				BaseColor: math3d.Vec4{X: float32(pal.emissiveColor[0]), Y: float32(pal.emissiveColor[1]), Z: float32(pal.emissiveColor[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.emissiveColor[0] * pal.emissiveBoost),
					Y: float32(pal.emissiveColor[1] * pal.emissiveBoost),
					Z: float32(pal.emissiveColor[2] * pal.emissiveBoost),
				},
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: slots.detail,
			mat: scenemodel.Material{
				Name:      "watchtower_detail",
				BaseColor: math3d.Vec4{X: float32(pal.detailColor[0]), Y: float32(pal.detailColor[1]), Z: float32(pal.detailColor[2]), W: 1},
				Roughness: pal.detailRough,
				Metallic:  pal.detailMetal,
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
	node := scene3d.NewNode("watchtower")
	if err := root.AddChild(node); err != nil {
		return nil, mwtwReport{}, fmt.Errorf("gen mesh watchtower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"watchtower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "watchtower",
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

	rep := mwtwReport{
		Preset:      preset,
		Finish:      finish,
		Scale:       scale,
		TowerHeight: towerH,
		Stairs:      opts.Stairs,
		Spotlight:   opts.Spotlight,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mwtwCleanVec3(bMin),
		BoundsMax:   mwtwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwtwWriteGLB(outPath string, opts mwtwOptions) (mwtwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwtwReport{}, errors.New("gen mesh watchtower: output path is required")
	}
	built, rep, err := mwtwBuildWatchtower(opts)
	if err != nil {
		return mwtwReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwtwReport{}, fmt.Errorf("gen mesh watchtower: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwtwReport{}, fmt.Errorf("gen mesh watchtower: mkdir: %w", err)
	}
	if err := mwtwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwtwReport{}, fmt.Errorf("gen mesh watchtower: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwtwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwatchtower-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func mwtwCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

// --- Shared structural helpers ---

// mwtwAddInclinedLadder adds a two-rail ladder with rungs from ground to deckY.
func mwtwAddInclinedLadder(s *mwtwSubmesh, x0, z0, x1, z1, y0, y1, width float64) {
	dx := x1 - x0
	dz := z1 - z0
	horiz := math.Hypot(dx, dz)
	var px, pz float64
	if horiz > 1e-6 {
		px = -dz / horiz
		pz = dx / horiz
	} else {
		px, pz = 1, 0
	}
	hw := width * 0.5
	l0 := mwtwV3(x0-px*hw, y0, z0-pz*hw)
	l1 := mwtwV3(x1-px*hw, y1, z1-pz*hw)
	r0 := mwtwV3(x0+px*hw, y0, z0+pz*hw)
	r1 := mwtwV3(x1+px*hw, y1, z1+pz*hw)

	s.addBeam(l0, l1, 0.07, 0.09)
	s.addBeam(r0, r1, 0.07, 0.09)

	rungCount := int(math.Max(4, math.Round((y1-y0)/0.34)))
	for i := 1; i < rungCount; i++ {
		t := float64(i) / float64(rungCount)
		a := mwtwAdd(l0, mwtwMul(mwtwSub(l1, l0), t))
		b := mwtwAdd(r0, mwtwMul(mwtwSub(r1, r0), t))
		s.addOrientedCylinder(a, b, 0.024, 0.024, 8)
	}
}

// mwtwAddSearchlight adds a swivel searchlight housing and emissive lens.
func mwtwAddSearchlight(detail, emissive *mwtwSubmesh, pos mwtwVec3, yaw, pitch, scale float64) {
	// Pedestal & yoke.
	detail.addFrustum(pos.x, pos.y, pos.y+0.24*scale, pos.z, 0.14*scale, 0.10*scale, 10)
	pivot := mwtwV3(pos.x, pos.y+0.34*scale, pos.z)
	detail.addBox(pivot.x, pivot.y-0.06*scale, pivot.z, 0.28*scale, 0.06*scale, 0.08*scale)

	dir := mwtwV3(
		math.Sin(yaw)*math.Cos(pitch),
		math.Sin(pitch),
		math.Cos(yaw)*math.Cos(pitch),
	)
	back := mwtwSub(pivot, mwtwMul(dir, 0.22*scale))
	front := mwtwAdd(pivot, mwtwMul(dir, 0.22*scale))
	lensEnd := mwtwAdd(front, mwtwMul(dir, 0.04*scale))

	detail.addOrientedCylinder(back, front, 0.16*scale, 0.21*scale, 12)
	emissive.addOrientedCylinder(front, lensEnd, 0.18*scale, 0.17*scale, 12)
}

// --- Preset 1: Wooden frontier / bandit-camp watchtower ---

func mwtwBuildWooden(slots *mwtwSlots, towerH float64, stairs, spotlight bool, rng *mwtwRNG) {
	baseSpread := 1.85
	topSpread := 1.45
	postR := 0.13
	cabH := 2.35
	deckY := towerH

	// 4 battered log stilts from ground to roof eaves.
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	var basePts, deckPts, eavePts [4]mwtwVec3
	for i, c := range corners {
		jitterX := rng.rangeF(-0.03, 0.03)
		jitterZ := rng.rangeF(-0.03, 0.03)
		basePts[i] = mwtwV3(c[0]*baseSpread+jitterX, 0, c[1]*baseSpread+jitterZ)
		deckPts[i] = mwtwV3(c[0]*topSpread, deckY, c[1]*topSpread)
		eavePts[i] = mwtwV3(c[0]*topSpread, deckY+cabH, c[1]*topSpread)

		// Log stilt to deck, then vertical corner post to roof.
		slots.structure.addOrientedCylinder(basePts[i], deckPts[i], postR*1.12, postR, 10)
		slots.structure.addFrustum(deckPts[i].x, deckY, deckY+cabH, deckPts[i].z, postR*0.92, postR*0.88, 10)
		// Stone/timber footing pad.
		slots.detail.addBox(basePts[i].x, 0.09, basePts[i].z, 0.42, 0.18, 0.42)
	}

	// X-braced horizontal & diagonal cross timbers across bays.
	bays := int(math.Max(2, math.Round(towerH/2.4)))
	for b := 0; b < bays; b++ {
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			p00 := mwtwAdd(basePts[side], mwtwMul(mwtwSub(deckPts[side], basePts[side]), t0))
			p01 := mwtwAdd(basePts[next], mwtwMul(mwtwSub(deckPts[next], basePts[next]), t0))
			p10 := mwtwAdd(basePts[side], mwtwMul(mwtwSub(deckPts[side], basePts[side]), t1))
			p11 := mwtwAdd(basePts[next], mwtwMul(mwtwSub(deckPts[next], basePts[next]), t1))

			// Horizontal ledger at top of bay.
			slots.structure.addBeam(p10, p11, 0.11, 0.11)
			// X-braces.
			slots.structure.addBeam(p00, p11, 0.085, 0.085)
			slots.structure.addBeam(p01, p10, 0.085, 0.085)
		}
	}

	// Planked lookout deck with slight plank-to-plank variation.
	deckW := topSpread*2 + 0.55
	planks := 11
	plankStep := deckW / float64(planks)
	for i := 0; i < planks; i++ {
		px := -deckW*0.5 + (float64(i)+0.5)*plankStep
		lenVar := rng.rangeF(-0.04, 0.04)
		slots.deck.addBox(px, deckY+0.06, 0, plankStep-0.025, 0.10, deckW+lenVar)
	}

	// Timber parapet walls (leave narrow ladder opening on +Z if stairs enabled).
	parapetH := 1.05
	wallT := 0.12
	halfD := topSpread + 0.18
	// Back (-Z), Left (-X), Right (+X).
	slots.deck.addBox(0, deckY+0.11+parapetH*0.5, -halfD, deckW-0.1, parapetH, wallT)
	slots.deck.addBox(-halfD, deckY+0.11+parapetH*0.5, 0, wallT, parapetH, deckW-0.1)
	slots.deck.addBox(halfD, deckY+0.11+parapetH*0.5, 0, wallT, parapetH, deckW-0.1)
	if stairs {
		// Split front parapet around ladder gap.
		segW := (deckW - 0.95) * 0.5
		slots.deck.addBox(-halfD+segW*0.5, deckY+0.11+parapetH*0.5, halfD, segW, parapetH, wallT)
		slots.deck.addBox(halfD-segW*0.5, deckY+0.11+parapetH*0.5, halfD, segW, parapetH, wallT)
	} else {
		slots.deck.addBox(0, deckY+0.11+parapetH*0.5, halfD, deckW-0.1, parapetH, wallT)
	}

	// Top railing cap & roof header beams.
	for side := 0; side < 4; side++ {
		next := (side + 1) % 4
		slots.structure.addBeam(eavePts[side], eavePts[next], 0.14, 0.14)
	}

	// Pitched shingle roof with overhang and ridge finial.
	roofW := deckW + 0.75
	slots.roof.addPyramidRoof(0, deckY+cabH+0.05, 0, roofW, roofW, 1.35, 0.12)
	slots.detail.addFrustum(0, deckY+cabH+1.35, deckY+cabH+1.65, 0, 0.08, 0.02, 8)

	// Inclined wooden ladder on +Z face.
	if stairs {
		mwtwAddInclinedLadder(slots.detail, 0, baseSpread+0.75, 0, halfD+0.06, 0, deckY+0.18, 0.56)
	}

	// Hanging signal lantern on front timber bracket.
	if spotlight {
		bracketY := deckY + cabH - 0.12
		slots.detail.addBeam(mwtwV3(0, bracketY, topSpread), mwtwV3(0, bracketY, topSpread+0.72), 0.08, 0.08)
		slots.detail.addBeam(mwtwV3(0, bracketY-0.42, topSpread), mwtwV3(0, bracketY, topSpread+0.48), 0.06, 0.06)
		sway := rng.rangeF(-0.04, 0.04)
		lanPos := mwtwV3(sway, bracketY-0.36, topSpread+0.64)
		// Chain & iron cap.
		slots.detail.addOrientedCylinder(mwtwV3(0, bracketY, topSpread+0.64), mwtwV3(lanPos.x, lanPos.y+0.16, lanPos.z), 0.015, 0.015, 6)
		slots.detail.addFrustum(lanPos.x, lanPos.y+0.12, lanPos.y+0.20, lanPos.z, 0.16, 0.05, 8)
		slots.detail.addFrustum(lanPos.x, lanPos.y-0.16, lanPos.y-0.11, lanPos.z, 0.11, 0.14, 8)
		// Glowing lantern glass core.
		slots.emissive.addFrustum(lanPos.x, lanPos.y-0.11, lanPos.y+0.12, lanPos.z, 0.10, 0.11, 8)
	}
}

// --- Preset 2: Pacific-Northwest Fire Lookout Tower ---

func mwtwBuildFireLookout(slots *mwtwSlots, towerH float64, stairs, spotlight bool, rng *mwtwRNG) {
	baseSpread := 2.45
	topSpread := 1.75
	deckY := towerH
	cabSize := 2.90
	cabH := 2.45
	catwalkW := cabSize + 1.50

	// Tall cross-braced stilts (4 outer corner legs + 4 inner vertical stair-core columns).
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	var basePts, topPts [4]mwtwVec3
	for i, c := range corners {
		basePts[i] = mwtwV3(c[0]*baseSpread, 0, c[1]*baseSpread)
		topPts[i] = mwtwV3(c[0]*topSpread, deckY, c[1]*topSpread)
		slots.structure.addBeam(basePts[i], topPts[i], 0.18, 0.18)
		// Concrete footing pier.
		slots.detail.addBox(basePts[i].x, 0.16, basePts[i].z, 0.52, 0.32, 0.52)
	}

	bays := int(math.Max(3, math.Round(towerH/2.2)))
	for b := 0; b < bays; b++ {
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			p00 := mwtwAdd(basePts[side], mwtwMul(mwtwSub(topPts[side], basePts[side]), t0))
			p01 := mwtwAdd(basePts[next], mwtwMul(mwtwSub(topPts[next], basePts[next]), t0))
			p10 := mwtwAdd(basePts[side], mwtwMul(mwtwSub(topPts[side], basePts[side]), t1))
			p11 := mwtwAdd(basePts[next], mwtwMul(mwtwSub(topPts[next], basePts[next]), t1))
			slots.structure.addBeam(p10, p11, 0.12, 0.12)
			slots.structure.addBeam(p00, p11, 0.08, 0.08)
			slots.structure.addBeam(p01, p10, 0.08, 0.08)
		}
	}

	// Switchback stairs inside the stilt tower.
	if stairs {
		flights := bays
		flightH := deckY / float64(flights)
		for f := 0; f < flights; f++ {
			y0 := float64(f) * flightH
			y1 := float64(f+1) * flightH
			// Landing platform at top of each flight (except deck itself).
			dirSign := 1.0
			if f%2 == 1 {
				dirSign = -1.0
			}
			zLane := -0.45 * dirSign
			xStart := -0.95 * dirSign
			xEnd := 0.95 * dirSign
			if f > 0 {
				slots.detail.addBox(xStart, y0, 0, 0.85, 0.08, 1.75)
			}
			// Two stair stringers.
			slots.detail.addBeam(mwtwV3(xStart, y0, zLane-0.36), mwtwV3(xEnd, y1, zLane-0.36), 0.06, 0.14)
			slots.detail.addBeam(mwtwV3(xStart, y0, zLane+0.36), mwtwV3(xEnd, y1, zLane+0.36), 0.06, 0.14)
			// Stair treads.
			steps := int(math.Max(5, math.Round(flightH/0.24)))
			for s := 1; s < steps; s++ {
				t := float64(s) / float64(steps)
				sx := xStart + (xEnd-xStart)*t
				sy := y0 + (y1-y0)*t
				slots.deck.addBox(sx, sy, zLane, 0.24, 0.05, 0.72)
			}
		}
	}

	// Wraparound catwalk balcony + cantilevered knee braces.
	slots.deck.addBox(0, deckY+0.07, 0, catwalkW, 0.14, catwalkW)
	halfCW := catwalkW * 0.5
	for _, c := range corners {
		slots.structure.addBeam(
			mwtwV3(c[0]*topSpread, deckY-0.85, c[1]*topSpread),
			mwtwV3(c[0]*(halfCW-0.12), deckY, c[1]*(halfCW-0.12)),
			0.10, 0.10,
		)
	}

	// Catwalk railing posts & dual horizontal rails around perimeter.
	railH := 1.05
	for side := 0; side < 4; side++ {
		for k := 0; k <= 4; k++ {
			t := -halfCW + 0.08 + float64(k)*(catwalkW-0.16)/4.0
			var px, pz float64
			switch side {
			case 0:
				px, pz = t, halfCW-0.06
			case 1:
				px, pz = t, -halfCW+0.06
			case 2:
				px, pz = halfCW-0.06, t
			case 3:
				px, pz = -halfCW+0.06, t
			}
			slots.detail.addBox(px, deckY+0.14+railH*0.5, pz, 0.07, railH, 0.07)
		}
	}
	for _, rh := range []float64{0.52, railH} {
		y := deckY + 0.14 + rh
		slots.detail.addBox(0, y, halfCW-0.06, catwalkW-0.10, 0.06, 0.06)
		slots.detail.addBox(0, y, -halfCW+0.06, catwalkW-0.10, 0.06, 0.06)
		slots.detail.addBox(halfCW-0.06, y, 0, 0.06, 0.06, catwalkW-0.10)
		slots.detail.addBox(-halfCW+0.06, y, 0, 0.06, 0.06, catwalkW-0.10)
	}

	// Fire lookout cabin: lower wainscot wall + 360-degree panoramic windows + corner mullions.
	wainscotH := 0.92
	winH := 1.25
	cabBaseY := deckY + 0.14
	slots.deck.addBox(0, cabBaseY+wainscotH*0.5, 0, cabSize, wainscotH, cabSize)
	// 360-degree glass core recessed slightly inside corner posts.
	slots.glass.addBox(0, cabBaseY+wainscotH+winH*0.5, 0, cabSize-0.10, winH, cabSize-0.10)
	// Cabin corner posts and window mullions.
	hc := cabSize * 0.5
	for _, c := range corners {
		slots.structure.addBox(c[0]*hc, cabBaseY+cabH*0.5, c[1]*hc, 0.16, cabH, 0.16)
	}
	for _, mOff := range []float64{-0.48, 0.48} {
		slots.structure.addBox(mOff, cabBaseY+wainscotH+winH*0.5, hc-0.02, 0.07, winH, 0.07)
		slots.structure.addBox(mOff, cabBaseY+wainscotH+winH*0.5, -hc+0.02, 0.07, winH, 0.07)
		slots.structure.addBox(hc-0.02, cabBaseY+wainscotH+winH*0.5, mOff, 0.07, winH, 0.07)
		slots.structure.addBox(-hc+0.02, cabBaseY+wainscotH+winH*0.5, mOff, 0.07, winH, 0.07)
	}
	// Upper fascia header above windows.
	headerH := cabH - wainscotH - winH
	slots.deck.addBox(0, cabBaseY+wainscotH+winH+headerH*0.5, 0, cabSize+0.06, headerH, cabSize+0.06)

	// Wide overhanging pyramidal lookout roof + lightning rod.
	roofY := cabBaseY + cabH
	slots.roof.addPyramidRoof(0, roofY, 0, catwalkW+0.40, catwalkW+0.40, 1.45, 0.12)
	slots.detail.addFrustum(0, roofY+1.40, roofY+2.30, 0, 0.03, 0.012, 8)

	// Roof-mounted searchlight or lookout beacon.
	if spotlight {
		yaw := rng.rangeF(-0.4, 0.4)
		mwtwAddSearchlight(slots.detail, slots.emissive, mwtwV3(0, deckY+0.14+railH, halfCW-0.06), yaw, -0.18, 0.9)
		// Warm interior cabin glow lantern hanging under roof peak.
		slots.emissive.addFrustum(0, roofY-0.38, roofY-0.18, 0, 0.16, 0.12, 10)
	}
}

// --- Preset 3: Military steel-truss perimeter guard tower ---

func mwtwBuildMilitary(slots *mwtwSlots, towerH float64, stairs, spotlight bool, rng *mwtwRNG) {
	baseSpread := 2.05
	topSpread := 1.60
	deckY := towerH
	boothW := 2.60
	boothH := 2.35

	// 4 steel H-column legs + concrete anchor blocks.
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	var basePts, topPts [4]mwtwVec3
	for i, c := range corners {
		basePts[i] = mwtwV3(c[0]*baseSpread, 0, c[1]*baseSpread)
		topPts[i] = mwtwV3(c[0]*topSpread, deckY, c[1]*topSpread)
		slots.structure.addBeam(basePts[i], topPts[i], 0.18, 0.18)
		slots.detail.addBox(basePts[i].x, 0.18, basePts[i].z, 0.56, 0.36, 0.56)
	}

	// Steel truss bracing.
	bays := int(math.Max(3, math.Round(towerH/1.8)))
	for b := 0; b < bays; b++ {
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			p00 := mwtwAdd(basePts[side], mwtwMul(mwtwSub(topPts[side], basePts[side]), t0))
			p01 := mwtwAdd(basePts[next], mwtwMul(mwtwSub(topPts[next], basePts[next]), t0))
			p10 := mwtwAdd(basePts[side], mwtwMul(mwtwSub(topPts[side], basePts[side]), t1))
			p11 := mwtwAdd(basePts[next], mwtwMul(mwtwSub(topPts[next], basePts[next]), t1))
			slots.structure.addBeam(p10, p11, 0.11, 0.11)
			slots.structure.addBeam(p00, p11, 0.075, 0.075)
			slots.structure.addBeam(p01, p10, 0.075, 0.075)
		}
	}

	// Steel grate deck platform + perimeter apron.
	deckW := topSpread*2 + 0.70
	slots.deck.addBox(0, deckY+0.08, 0, deckW, 0.16, deckW)

	// Sandbagged parapet walls around deck perimeter (3 staggered courses).
	halfD := deckW*0.5 - 0.18
	for course := 0; course < 3; course++ {
		cy := deckY + 0.16 + (float64(course)+0.5)*0.24
		bagCount := 6
		step := (deckW - 0.32) / float64(bagCount)
		stagger := 0.0
		if course%2 == 1 {
			stagger = step * 0.22
		}
		for side := 0; side < 4; side++ {
			for k := 0; k < bagCount; k++ {
				if stairs && side == 0 && (k == 2 || k == 3) {
					continue
				}
				u := -halfD + (float64(k)+0.5)*step + stagger*0.35
				bulge := rng.rangeF(-0.015, 0.02)
				switch side {
				case 0:
					slots.detail.addBox(u, cy, halfD, step-0.04, 0.22+bulge, 0.34+bulge)
				case 1:
					slots.detail.addBox(u, cy, -halfD, step-0.04, 0.22+bulge, 0.34+bulge)
				case 2:
					slots.detail.addBox(halfD, cy, u, 0.34+bulge, 0.22+bulge, step-0.04)
				case 3:
					slots.detail.addBox(-halfD, cy, u, 0.34+bulge, 0.22+bulge, step-0.04)
				}
			}
		}
	}

	// Armored watch booth with bulletproof slit windows.
	boothBase := deckY + 0.16
	lowerH := 1.15
	slitH := 0.72
	upperH := boothH - lowerH - slitH
	slots.deck.addBox(0, boothBase+lowerH*0.5, 0, boothW, lowerH, boothW)
	slots.glass.addBox(0, boothBase+lowerH+slitH*0.5, 0, boothW-0.12, slitH, boothW-0.12)
	slots.deck.addBox(0, boothBase+lowerH+slitH+upperH*0.5, 0, boothW+0.06, upperH, boothW+0.06)
	// Armored corner pillars.
	hb := boothW * 0.5
	for _, c := range corners {
		slots.structure.addBox(c[0]*hb, boothBase+boothH*0.5, c[1]*hb, 0.24, boothH, 0.24)
	}

	// Corrugated steel roof slab with slight pitch + radio whip antenna + loudspeaker horn.
	roofY := boothBase + boothH
	slots.roof.addBox(0, roofY+0.09, 0, deckW+0.30, 0.18, deckW+0.30)
	// Corrugated ribs on roof.
	for i := -4; i <= 4; i++ {
		slots.roof.addBox(float64(i)*0.40, roofY+0.20, 0, 0.08, 0.06, deckW+0.26)
	}
	// Radio antenna mast.
	slots.detail.addFrustum(-hb+0.25, roofY+0.18, roofY+2.10, -hb+0.25, 0.035, 0.015, 8)
	// Loudspeaker horn mounted on front corner.
	hornBase := mwtwV3(hb-0.10, roofY-0.18, hb+0.08)
	hornTip := mwtwV3(hb+0.18, roofY-0.24, hb+0.44)
	slots.detail.addOrientedCylinder(hornBase, hornTip, 0.06, 0.18, 10)

	// Steel access ladder with safety cage rings.
	if stairs {
		mwtwAddInclinedLadder(slots.detail, 0, baseSpread+0.62, 0, halfD+0.18, 0, deckY+0.18, 0.54)
	}

	// Roof-mounted searchlight turret.
	if spotlight {
		yaw := rng.rangeF(-0.35, 0.35)
		mwtwAddSearchlight(slots.detail, slots.emissive, mwtwV3(0, roofY+0.22, hb*0.45), yaw, -0.22, 1.25)
	}
}

// --- Preset 4: Medieval stone border-wall watchtower ---

func mwtwBuildMedieval(slots *mwtwSlots, towerH float64, stairs, spotlight bool, rng *mwtwRNG) {
	baseR := 2.15
	topR := 1.85
	segs := 16
	deckY := towerH

	// Stepped stone plinth & battered cylindrical masonry shaft.
	slots.structure.addFrustum(0, 0, 0.55, 0, baseR+0.28, baseR+0.12, segs)
	slots.structure.addFrustum(0, 0.55, deckY-0.65, 0, baseR, topR, segs)

	// Subtle ashlar belt courses around shaft.
	courses := int(math.Max(2, math.Round(towerH/2.4)))
	for c := 1; c < courses; c++ {
		t := float64(c) / float64(courses)
		cy := 0.55 + t*(deckY-1.20)
		cr := baseR + t*(topR-baseR) + 0.06
		slots.structure.addFrustum(0, cy-0.07, cy+0.07, 0, cr, cr, segs)
	}

	// Arrow slits recessed around mid-shaft (dark recessed backing + flanking stone jambs).
	slitY := deckY * 0.58
	slitR := baseR + 0.58*(topR-baseR)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		slots.glass.addBox(ca*(slitR-0.02), slitY, sa*(slitR-0.02), 0.16, 0.85, 0.16)
	}

	// Corbelled machicolation overhang ring + stone parapet deck.
	overR := topR + 0.42
	slots.structure.addFrustum(0, deckY-0.65, deckY, 0, topR, overR, segs)
	// Corbel brackets under overhang.
	for i := 0; i < 12; i++ {
		ang := 2 * math.Pi * float64(i) / 12.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mwtwV3(ca*topR, deckY-0.75, sa*topR)
		p1 := mwtwV3(ca*(overR-0.05), deckY-0.05, sa*(overR-0.05))
		slots.structure.addBeam(p0, p1, 0.22, 0.28)
	}

	// Battlement floor slab.
	slots.deck.addFrustum(0, deckY, deckY+0.18, 0, overR-0.04, overR-0.04, segs)

	// Crenellated battlements (continuous lower breastwork + 10 merlons).
	breastH := 0.72
	merlonH := 0.58
	wallR := overR - 0.18
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		segW := 2 * wallR * math.Sin(math.Pi/float64(segs)) * 1.05
		p0 := mwtwV3(math.Cos(a0)*wallR, deckY+0.18+breastH*0.5, math.Sin(a0)*wallR)
		p1 := mwtwV3(math.Cos(a1)*wallR, deckY+0.18+breastH*0.5, math.Sin(a1)*wallR)
		slots.deck.addBeam(p0, p1, 0.34, breastH)

		if i%2 == 0 {
			jH := rng.rangeF(-0.03, 0.03)
			mx := math.Cos(am) * wallR
			mz := math.Sin(am) * wallR
			slots.structure.addBox(mx, deckY+0.18+breastH+merlonH*0.5+jH, mz, segW*0.82, merlonH, 0.36)
		}
	}

	// Timber conical turret roof shelter on one side or central watch canopy.
	canopyY := deckY + 0.18 + 2.15
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px, pz := math.Cos(ang)*1.05, math.Sin(ang)*1.05
		slots.detail.addFrustum(px, deckY+0.18, canopyY, pz, 0.09, 0.08, 8)
	}
	slots.roof.addFrustum(0, canopyY, canopyY+1.45, 0, 1.72, 0.06, 12)

	// Exterior stone-mounted wooden access stairs / ladder on +Z.
	if stairs {
		mwtwAddInclinedLadder(slots.detail, 0, baseR+0.85, 0, overR+0.05, 0, deckY+0.20, 0.62)
	}

	// Signal fire brazier mounted on battlement rim.
	if spotlight {
		bx, bz := 0.0, wallR-0.12
		by := deckY + 0.18 + breastH
		// Iron tripod & fire basket.
		slots.detail.addFrustum(bx, by, by+0.42, bz, 0.12, 0.38, 10)
		slots.detail.addFrustum(bx, by+0.42, by+0.68, bz, 0.38, 0.44, 10)
		// Glowing signal fire core.
		slots.emissive.addFrustum(bx, by+0.54, by+1.12, bz, 0.32, 0.06, 10)
	}
}

// --- Preset 5: Concrete-and-steel correctional prison guard tower ---

func mwtwBuildPrison(slots *mwtwSlots, towerH float64, stairs, spotlight bool, rng *mwtwRNG) {
	shaftW := 2.30
	deckY := towerH
	cabBaseW := 3.10
	cabTopW := 3.55
	cabH := 2.55

	// Heavy concrete base plinth & central concrete shaft with recessed pilaster ribs.
	slots.structure.addBox(0, 0.35, 0, shaftW+0.70, 0.70, shaftW+0.70)
	slots.structure.addBox(0, 0.70+(deckY-0.70)*0.5, 0, shaftW, deckY-0.70, shaftW)
	for _, s := range []float64{-1, 1} {
		slots.structure.addBox(s*(shaftW*0.5+0.06), deckY*0.5, 0, 0.14, deckY, 0.45)
		slots.structure.addBox(0, deckY*0.5, s*(shaftW*0.5+0.06), 0.45, deckY, 0.14)
	}

	// Flared concrete collar supporting guard cab + wraparound catwalk.
	slots.structure.addFrustum(0, deckY-0.85, deckY, 0, shaftW*0.68, cabBaseW*0.66, 4)
	catW := cabTopW + 0.90
	slots.deck.addBox(0, deckY+0.10, 0, catW, 0.20, catW)

	// Steel safety railing around catwalk.
	halfCat := catW * 0.5
	railH := 1.05
	for _, ry := range []float64{0.52, railH} {
		y := deckY + 0.20 + ry
		slots.detail.addBox(0, y, halfCat-0.06, catW-0.10, 0.05, 0.05)
		slots.detail.addBox(0, y, -halfCat+0.06, catW-0.10, 0.05, 0.05)
		slots.detail.addBox(halfCat-0.06, y, 0, 0.05, 0.05, catW-0.10)
		slots.detail.addBox(-halfCat+0.06, y, 0, 0.05, 0.05, catW-0.10)
	}
	for _, cx := range []float64{-halfCat + 0.06, 0, halfCat - 0.06} {
		for _, cz := range []float64{-halfCat + 0.06, halfCat - 0.06} {
			slots.detail.addBox(cx, deckY+0.20+railH*0.5, cz, 0.06, railH, 0.06)
		}
	}

	// Guard cab: armored concrete knee wall + outward-sloped tinted glass + heavy concrete roof.
	cabY := deckY + 0.20
	kneeH := 1.05
	glassH := 1.15
	slots.deck.addBox(0, cabY+kneeH*0.5, 0, cabBaseW, kneeH, cabBaseW)

	// Outward-sloped tinted glass (4-sided frustum rotated 45 deg via explicit corner quads).
	r0 := cabBaseW * 0.48
	r1 := cabTopW * 0.48
	gy0 := cabY + kneeH
	gy1 := gy0 + glassH
	gBot := [4]mwtwVec3{mwtwV3(-r0, gy0, r0), mwtwV3(r0, gy0, r0), mwtwV3(r0, gy0, -r0), mwtwV3(-r0, gy0, -r0)}
	gTop := [4]mwtwVec3{mwtwV3(-r1, gy1, r1), mwtwV3(r1, gy1, r1), mwtwV3(r1, gy1, -r1), mwtwV3(-r1, gy1, -r1)}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		n := mwtwNorm(mwtwCross(mwtwSub(gBot[j], gBot[i]), mwtwSub(gTop[i], gBot[i])))
		slots.glass.addQuad(gBot[i], gBot[j], gTop[j], gTop[i], n, 0, 0, cabTopW, glassH)
		// Angled steel corner mullion.
		slots.detail.addBeam(gBot[i], gTop[i], 0.14, 0.14)
	}

	// Overhanging flat concrete roof slab with parapet lip + HVAC box.
	roofY := cabY + cabH - 0.35
	slots.roof.addBox(0, roofY+0.16, 0, cabTopW+0.70, 0.32, cabTopW+0.70)
	slots.detail.addBox(-0.65, roofY+0.50, -0.55, 0.85, 0.38, 0.68)

	// Exterior caged steel access ladder on +Z shaft face.
	if stairs {
		mwtwAddInclinedLadder(slots.detail, 0, shaftW*0.5+0.42, 0, halfCat+0.04, 0, deckY+0.20, 0.50)
	}

	// Roof-mounted high-intensity yard searchlight.
	if spotlight {
		yaw := rng.rangeF(-0.3, 0.3)
		mwtwAddSearchlight(slots.detail, slots.emissive, mwtwV3(0.45, roofY+0.32, cabTopW*0.35), yaw, -0.28, 1.3)
	}
}

// --- Preset 6: Sleek armored sci-fi outpost sensor watchtower ---

func mwtwBuildSciFi(slots *mwtwSlots, towerH float64, stairs, spotlight bool, rng *mwtwRNG) {
	deckY := towerH

	// Hexagonal armored foundation & sleek tapered central pylon with 3 buttress fins.
	slots.structure.addFrustum(0, 0, 0.55, 0, 2.35, 2.05, 6)
	slots.structure.addFrustum(0, 0.55, deckY, 0, 1.15, 0.88, 6)

	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBase := mwtwV3(ca*2.25, 0.25, sa*2.25)
		pMid := mwtwV3(ca*1.10, deckY*0.72, sa*1.10)
		pTop := mwtwV3(ca*1.95, deckY-0.15, sa*1.95)
		slots.structure.addBeam(pBase, pMid, 0.32, 0.44)
		slots.structure.addBeam(pMid, pTop, 0.26, 0.34)
		// Footing pad.
		slots.detail.addBox(ca*2.32, 0.14, sa*2.32, 0.62, 0.28, 0.62)
	}

	// Hexagonal armored sensor pod + panoramic visor glass band.
	podY := deckY
	slots.deck.addFrustum(0, podY-0.28, podY+0.25, 0, 1.85, 2.45, 6)
	slots.deck.addFrustum(0, podY+0.25, podY+0.88, 0, 2.45, 2.55, 6)
	// Panoramic blue-tinted sensor visor.
	slots.glass.addFrustum(0, podY+0.88, podY+1.78, 0, 2.42, 2.26, 6)
	// Armored vertical rib struts around visor.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		slots.structure.addBeam(
			mwtwV3(ca*2.46, podY+0.78, sa*2.46),
			mwtwV3(ca*2.28, podY+1.90, sa*2.28),
			0.18, 0.22,
		)
	}

	// Sleek armored canopy cap + comms spire.
	roofY := podY + 1.78
	slots.roof.addFrustum(0, roofY, roofY+0.68, 0, 2.52, 1.48, 6)
	slots.roof.addFrustum(0, roofY+0.68, roofY+0.92, 0, 1.48, 0.95, 6)
	slots.detail.addFrustum(0, roofY+0.92, roofY+2.55, 0, 0.14, 0.04, 8)

	// Exterior service ladder along +Z pylon face.
	if stairs {
		mwtwAddInclinedLadder(slots.detail, 0, 1.48, 0, 1.98, 0, podY+0.15, 0.48)
	}

	// Glowing holographic perimeter scanner ring + dual spotlights.
	if spotlight {
		// Floating holographic scanner rings around comms spire.
		slots.emissive.addTorusRing(0, roofY+1.45, 0, 1.55, 0.045, 28, 8)
		slots.emissive.addTorusRing(0, roofY+1.95, 0, 1.05, 0.035, 24, 8)
		// Dual under-pod spotlights.
		yawOff := rng.rangeF(-0.2, 0.2)
		mwtwAddSearchlight(slots.detail, slots.emissive, mwtwV3(-1.35, podY+0.15, 1.65), -0.35+yawOff, -0.30, 0.95)
		mwtwAddSearchlight(slots.detail, slots.emissive, mwtwV3(1.35, podY+0.15, 1.65), 0.35+yawOff, -0.30, 0.95)
	}
}
