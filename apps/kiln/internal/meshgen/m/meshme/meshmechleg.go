package meshme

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	mmlgDefaultStyle    = "chicken"
	mmlgDefaultSide     = "right"
	mmlgDefaultSegments = 16
	mmlgDefaultSeed     = int64(1)
	mmlgMinSegments     = 8
	mmlgMaxSegments     = 32
)

var MeshmechlegCommand = &clikit.Command{
	Name:    "meshmechleg",
	Summary: "Generate procedural giant mech leg assembly GLBs (chicken, heavy, spider)",
	Define:  mmlgDefine,
}

type mmlgOptions struct {
	style      string
	side       string
	finish     string
	width      float64
	depth      float64
	height     float64
	segments   int
	armor      bool
	hydraulics bool
	seed       int64
}

type mmlgReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Side       string     `json:"side"`
	Finish     string     `json:"finish"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Segments   int        `json:"segments"`
	Armor      bool       `json:"armor"`
	Hydraulics bool       `json:"hydraulics"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mmlgResult struct {
	clikit.Result
	mmlgReport
}

func mmlgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		side       string
		finish     string
		width      float64
		depth      float64
		height     float64
		segments   int
		armor      bool
		hydraulics bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmlgDefaultStyle, "mech leg `style`: chicken (reverse-joint), heavy (assault walker), or spider (quadruped strut)")
	fs.StringVar(&side, "side", mmlgDefaultSide, "leg `side`: right or left (mirrors geometry across X)")
	fs.StringVar(&finish, "finish", "", "armor paint `finish`: olive, gunmetal, desert, arctic, or industrial (empty uses style default)")
	fs.Float64Var(&width, "width", 0, "optional target width along X in `meters` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "optional target depth along Z in `meters` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "optional target height along Y in `meters` (0 uses style default)")
	fs.IntVar(&segments, "segments", mmlgDefaultSegments, "radial `segments` for cylindrical drums, pistons, and cables (8..32)")
	fs.BoolVar(&armor, "armor", true, "include outer chamfered armor plates, kneecap shields, and thigh shrouds")
	fs.BoolVar(&hydraulics, "hydraulics", true, "include hydraulic shock pistons and rubber cable conduits")
	fs.Int64Var(&seed, "seed", mmlgDefaultSeed, "deterministic PRNG `seed` for mechanical bolt phase and conduit variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mechleg takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mechleg needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "chicken", "heavy", "spider":
		default:
			return clikit.Usagef("-style must be chicken, heavy, or spider, got %q", style)
		}

		side = strings.ToLower(strings.TrimSpace(side))
		switch side {
		case "right", "left":
		default:
			return clikit.Usagef("-side must be right or left, got %q", side)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mmlgDefaultFinishForStyle(style)
		} else {
			switch finish {
			case "olive", "gunmetal", "desert", "arctic", "industrial":
			default:
				return clikit.Usagef("-finish must be olive, gunmetal, desert, arctic, or industrial, got %q", finish)
			}
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if segments < mmlgMinSegments || segments > mmlgMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mmlgMinSegments, mmlgMaxSegments, segments)
		}

		opts := mmlgOptions{
			style:      style,
			side:       side,
			finish:     finish,
			width:      width,
			depth:      depth,
			height:     height,
			segments:   segments,
			armor:      armor,
			hydraulics: hydraulics,
			seed:       seed,
		}

		rep, err := mmlgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmlgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmechleg"},
			mmlgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, side=%s, finish=%s, size=%.2fx%.2fx%.2fm, armor=%t, hydraulics=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Side, rep.Finish, rep.Width, rep.Height, rep.Depth, rep.Armor, rep.Hydraulics, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmlgDefaultFinishForStyle(style string) string {
	switch style {
	case "heavy":
		return "gunmetal"
	case "spider":
		return "industrial"
	default:
		return "olive"
	}
}

type mmlgVec3 struct {
	x, y, z float64
}

func mmlgAdd3(a, b mmlgVec3) mmlgVec3 {
	return mmlgVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mmlgSub3(a, b mmlgVec3) mmlgVec3 {
	return mmlgVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mmlgScale3(v mmlgVec3, s float64) mmlgVec3 {
	return mmlgVec3{v.x * s, v.y * s, v.z * s}
}

func mmlgDot3(a, b mmlgVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mmlgCross3(a, b mmlgVec3) mmlgVec3 {
	return mmlgVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mmlgLen3(v mmlgVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mmlgNormalize3(v mmlgVec3) mmlgVec3 {
	l := mmlgLen3(v)
	if l < 1e-12 {
		return mmlgVec3{0, 1, 0}
	}
	return mmlgVec3{v.x / l, v.y / l, v.z / l}
}

func mmlgLerp3(a, b mmlgVec3, t float64) mmlgVec3 {
	return mmlgVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

// mmlgBasisFromDir builds a right-handed orthonormal frame (u, v, dir) from dir and a hint vector.
func mmlgBasisFromDir(dir, hint mmlgVec3) (mmlgVec3, mmlgVec3, mmlgVec3) {
	d := mmlgNormalize3(dir)
	h := hint
	if math.Abs(mmlgDot3(d, mmlgNormalize3(h))) > 0.94 {
		h = mmlgVec3{1, 0, 0}
		if math.Abs(d.x) > 0.94 {
			h = mmlgVec3{0, 0, 1}
		}
	}
	u := mmlgNormalize3(mmlgCross3(h, d))
	v := mmlgNormalize3(mmlgCross3(d, u))
	return u, v, d
}

// mmlgRNG is a deterministic splitmix64 PRNG so geometry is identical across architectures.
type mmlgRNG struct {
	state uint64
}

func mmlgNewRNG(seed int64) *mmlgRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mmlgRNG{state: s}
}

func (r *mmlgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmlgRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mmlgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// mmlgSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mmlgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmlgSubmesh) addVertex(p, n mmlgVec3, u, v float64) uint32 {
	n = mmlgNormalize3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmlgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmlgSubmesh) addQuad(p0, p1, p2, p3, n mmlgVec3, uScale, vScale float64) {
	e1 := mmlgSub3(p1, p0)
	e2 := mmlgSub3(p2, p0)
	cr := mmlgCross3(e1, e2)
	if mmlgDot3(cr, n) < 0 {
		p1, p3 = p3, p1
	}
	v0 := m.addVertex(p0, n, 0, 0)
	v1 := m.addVertex(p1, n, uScale, 0)
	v2 := m.addVertex(p2, n, uScale, vScale)
	v3 := m.addVertex(p3, n, 0, vScale)
	m.addTri(v0, v1, v2)
	m.addTri(v0, v2, v3)
}

func (m *mmlgSubmesh) translateY(dy float64) {
	fdy := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += fdy
	}
}

func (m *mmlgSubmesh) mirrorX() {
	for i := range m.positions {
		m.positions[i].X = -m.positions[i].X
		m.normals[i].X = -m.normals[i].X
	}
	for i := 0; i+2 < len(m.indices); i += 3 {
		m.indices[i+1], m.indices[i+2] = m.indices[i+2], m.indices[i+1]
	}
}

func (m *mmlgSubmesh) scaleAxes(sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range m.positions {
		m.positions[i].X = float32(float64(m.positions[i].X) * sx)
		m.positions[i].Y = float32(float64(m.positions[i].Y) * sy)
		m.positions[i].Z = float32(float64(m.positions[i].Z) * sz)

		n := mmlgNormalize3(mmlgVec3{
			x: float64(m.normals[i].X) * invX,
			y: float64(m.normals[i].Y) * invY,
			z: float64(m.normals[i].Z) * invZ,
		})
		m.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

type mmlgMaterials struct {
	armor  *mmlgSubmesh
	steel  *mmlgSubmesh
	chrome *mmlgSubmesh
	hazard *mmlgSubmesh
	rubber *mmlgSubmesh
}

func mmlgNewMaterials() *mmlgMaterials {
	return &mmlgMaterials{
		armor:  &mmlgSubmesh{},
		steel:  &mmlgSubmesh{},
		chrome: &mmlgSubmesh{},
		hazard: &mmlgSubmesh{},
		rubber: &mmlgSubmesh{},
	}
}

func (m *mmlgMaterials) all() []*mmlgSubmesh {
	return []*mmlgSubmesh{m.armor, m.steel, m.chrome, m.hazard, m.rubber}
}

func (m *mmlgMaterials) bounds() ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, s := range m.all() {
		for _, v := range s.positions {
			hasVerts = true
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
	if !hasVerts {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

// mmlgAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mmlgAddBox(sub *mmlgSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	sub.addQuad(mmlgVec3{x1, y0, z1}, mmlgVec3{x1, y0, z0}, mmlgVec3{x1, y1, z0}, mmlgVec3{x1, y1, z1}, mmlgVec3{1, 0, 0}, sz, sy)
	sub.addQuad(mmlgVec3{x0, y0, z0}, mmlgVec3{x0, y0, z1}, mmlgVec3{x0, y1, z1}, mmlgVec3{x0, y1, z0}, mmlgVec3{-1, 0, 0}, sz, sy)
	sub.addQuad(mmlgVec3{x0, y1, z1}, mmlgVec3{x1, y1, z1}, mmlgVec3{x1, y1, z0}, mmlgVec3{x0, y1, z0}, mmlgVec3{0, 1, 0}, sx, sz)
	sub.addQuad(mmlgVec3{x0, y0, z0}, mmlgVec3{x1, y0, z0}, mmlgVec3{x1, y0, z1}, mmlgVec3{x0, y0, z1}, mmlgVec3{0, -1, 0}, sx, sz)
	sub.addQuad(mmlgVec3{x0, y0, z1}, mmlgVec3{x1, y0, z1}, mmlgVec3{x1, y1, z1}, mmlgVec3{x0, y1, z1}, mmlgVec3{0, 0, 1}, sx, sy)
	sub.addQuad(mmlgVec3{x1, y0, z0}, mmlgVec3{x0, y0, z0}, mmlgVec3{x0, y1, z0}, mmlgVec3{x1, y1, z0}, mmlgVec3{0, 0, -1}, sx, sy)
}

// mmlgAddOrientedBox appends an oriented box centered at c with local orthonormal basis (ax, ay, az).
func mmlgAddOrientedBox(sub *mmlgSubmesh, c, ax, ay, az mmlgVec3, sx, sy, sz float64) {
	ax = mmlgNormalize3(ax)
	ay = mmlgNormalize3(ay)
	az = mmlgNormalize3(az)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	pt := func(ux, uy, uz float64) mmlgVec3 {
		return mmlgVec3{
			x: c.x + ax.x*ux + ay.x*uy + az.x*uz,
			y: c.y + ax.y*ux + ay.y*uy + az.y*uz,
			z: c.z + ax.z*ux + ay.z*uy + az.z*uz,
		}
	}

	sub.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ax, sz, sy)
	sub.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mmlgScale3(ax, -1), sz, sy)
	sub.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), ay, sx, sz)
	sub.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mmlgScale3(ay, -1), sx, sz)
	sub.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), az, sx, sy)
	sub.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mmlgScale3(az, -1), sx, sy)
}

// mmlgAddTaperedBeam appends a 6-face tapered rectangular strut from p0 to p1.
// Width (w0->w1) runs along uAxis, depth (d0->d1) runs along vAxis.
func mmlgAddTaperedBeam(sub *mmlgSubmesh, p0, p1, hint mmlgVec3, w0, d0, w1, d1 float64) {
	axis := mmlgSub3(p1, p0)
	length := mmlgLen3(axis)
	if length < 1e-7 {
		return
	}
	uAxis, vAxis, dir := mmlgBasisFromDir(axis, hint)

	corner := func(base mmlgVec3, wu, dv float64) mmlgVec3 {
		return mmlgAdd3(base, mmlgAdd3(mmlgScale3(uAxis, wu), mmlgScale3(vAxis, dv)))
	}

	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5

	a0 := corner(p0, -hw0, -hd0)
	a1 := corner(p0, hw0, -hd0)
	a2 := corner(p0, hw0, hd0)
	a3 := corner(p0, -hw0, hd0)

	b0 := corner(p1, -hw1, -hd1)
	b1 := corner(p1, hw1, -hd1)
	b2 := corner(p1, hw1, hd1)
	b3 := corner(p1, -hw1, hd1)

	// Start and end caps
	sub.addQuad(a0, a3, a2, a1, mmlgScale3(dir, -1), w0, d0)
	sub.addQuad(b0, b1, b2, b3, dir, w1, d1)

	// Four side faces with exact face normals
	addSide := func(q0, q1, q2, q3 mmlgVec3, uLen, vLen float64, fallback mmlgVec3) {
		n := mmlgCross3(mmlgSub3(q1, q0), mmlgSub3(q3, q0))
		if mmlgLen3(n) < 1e-9 {
			n = fallback
		} else {
			n = mmlgNormalize3(n)
			if mmlgDot3(n, fallback) < 0 {
				n = mmlgScale3(n, -1)
			}
		}
		sub.addQuad(q0, q1, q2, q3, n, uLen, vLen)
	}

	avgW := (w0 + w1) * 0.5
	avgD := (d0 + d1) * 0.5
	addSide(a1, b1, b2, a2, length, avgD, uAxis)
	addSide(a3, b3, b0, a0, length, avgD, mmlgScale3(uAxis, -1))
	addSide(a2, b2, b3, a3, length, avgW, vAxis)
	addSide(a0, b0, b1, a1, length, avgW, mmlgScale3(vAxis, -1))
}

// mmlgAddChamferPrism appends an octagonal-section chamfered armor prism from p0 to p1.
func mmlgAddChamferPrism(sub *mmlgSubmesh, p0, p1, hint mmlgVec3, w0, d0, w1, d1, bevel float64) {
	axis := mmlgSub3(p1, p0)
	length := mmlgLen3(axis)
	if length < 1e-7 {
		return
	}
	uAxis, vAxis, dir := mmlgBasisFromDir(axis, hint)

	makeOct := func(base mmlgVec3, w, d float64) [8]mmlgVec3 {
		hw, hd := w*0.5, d*0.5
		b := bevel
		maxB := math.Min(hw, hd) * 0.45
		if b > maxB {
			b = maxB
		}
		if b < 1e-4 {
			b = 1e-4
		}
		coords := [8][2]float64{
			{hw - b, -hd},
			{hw, -hd + b},
			{hw, hd - b},
			{hw - b, hd},
			{-hw + b, hd},
			{-hw, hd - b},
			{-hw, -hd + b},
			{-hw + b, -hd},
		}
		var pts [8]mmlgVec3
		for i, c := range coords {
			pts[i] = mmlgAdd3(base, mmlgAdd3(mmlgScale3(uAxis, c[0]), mmlgScale3(vAxis, c[1])))
		}
		return pts
	}

	r0 := makeOct(p0, w0, d0)
	r1 := makeOct(p1, w1, d1)

	for i := 0; i < 8; i++ {
		ni := (i + 1) % 8
		edgeU := mmlgSub3(r0[ni], r0[i])
		edgeV := mmlgSub3(r1[i], r0[i])
		n := mmlgNormalize3(mmlgCross3(edgeU, edgeV))
		mid := mmlgScale3(mmlgAdd3(mmlgAdd3(r0[i], r0[ni]), mmlgAdd3(r1[i], r1[ni])), 0.25)
		center := mmlgLerp3(p0, p1, 0.5)
		if mmlgDot3(n, mmlgSub3(mid, center)) < 0 {
			n = mmlgScale3(n, -1)
		}
		sub.addQuad(r0[i], r0[ni], r1[ni], r1[i], n, mmlgLen3(edgeU), length)
	}

	// End caps as fans around p0 and p1
	n0 := mmlgScale3(dir, -1)
	c0 := sub.addVertex(p0, n0, 0.5, 0.5)
	cap0 := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi / 4.0)
		cap0[i] = sub.addVertex(r0[i], n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < 8; i++ {
		sub.addTri(c0, cap0[(i+1)%8], cap0[i])
	}

	n1 := dir
	c1 := sub.addVertex(p1, n1, 0.5, 0.5)
	cap1 := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi / 4.0)
		cap1[i] = sub.addVertex(r1[i], n1, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < 8; i++ {
		sub.addTri(c1, cap1[i], cap1[(i+1)%8])
	}
}

// mmlgAddCylinderAxis appends a tapered or straight cylinder from p0 to p1.
func mmlgAddCylinderAxis(sub *mmlgSubmesh, p0, p1 mmlgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	axis := mmlgSub3(p1, p0)
	length := mmlgLen3(axis)
	if length < 1e-8 {
		return
	}
	uAxis, vAxis, dir := mmlgBasisFromDir(axis, mmlgVec3{0, 1, 0})

	dr := r0 - r1
	slopeLen := math.Sqrt(length*length + dr*dr)
	nRad := length / slopeLen
	nAx := dr / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mmlgAdd3(mmlgScale3(uAxis, ca), mmlgScale3(vAxis, sa))
		n := mmlgAdd3(mmlgScale3(radDir, nRad), mmlgScale3(dir, nAx))
		q0 := mmlgAdd3(p0, mmlgScale3(radDir, r0))
		q1 := mmlgAdd3(p1, mmlgScale3(radDir, r1))
		ring0[i] = sub.addVertex(q0, n, t, 0)
		ring1[i] = sub.addVertex(q1, n, t, length)
	}

	for i := 0; i < segs; i++ {
		sub.addTri(ring0[i], ring1[i], ring1[i+1])
		sub.addTri(ring0[i], ring1[i+1], ring0[i+1])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mmlgScale3(dir, -1)
		cIdx := sub.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mmlgAdd3(mmlgScale3(uAxis, ca), mmlgScale3(vAxis, sa))
			q := mmlgAdd3(p0, mmlgScale3(radDir, r0))
			capVerts[i] = sub.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capVerts[i], capVerts[(i+1)%segs])
		}
	}

	if cap1 && r1 > 1e-7 {
		n1 := dir
		cIdx := sub.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mmlgAdd3(mmlgScale3(uAxis, ca), mmlgScale3(vAxis, sa))
			q := mmlgAdd3(p1, mmlgScale3(radDir, r1))
			capVerts[i] = sub.addVertex(q, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capVerts[(i+1)%segs], capVerts[i])
		}
	}
}

// mmlgAddDrumJoint adds a mechanical servo drum actuator with bearing rings, bolt circle, and end hubs.
func mmlgAddDrumJoint(mats *mmlgMaterials, p0, p1 mmlgVec3, radius float64, segs int, boltPhase float64, withArmorCap bool) {
	axis := mmlgSub3(p1, p0)
	length := mmlgLen3(axis)
	if length < 1e-6 {
		return
	}
	uAxis, vAxis, dir := mmlgBasisFromDir(axis, mmlgVec3{0, 1, 0})

	// Primary structural drum
	mmlgAddCylinderAxis(mats.steel, p0, p1, radius, radius, segs, true, true)

	// Dual chrome bearing rings near the ends
	ringW := math.Min(length*0.14, 0.05)
	mmlgAddCylinderAxis(mats.chrome,
		mmlgAdd3(p0, mmlgScale3(dir, ringW*0.4)),
		mmlgAdd3(p0, mmlgScale3(dir, ringW*1.4)),
		radius*1.045, radius*1.045, segs, true, true)
	mmlgAddCylinderAxis(mats.chrome,
		mmlgSub3(p1, mmlgScale3(dir, ringW*1.4)),
		mmlgSub3(p1, mmlgScale3(dir, ringW*0.4)),
		radius*1.045, radius*1.045, segs, true, true)

	// Center raised hub caps on both ends
	hubR := radius * 0.56
	hubOut := math.Min(length*0.12, 0.045)
	capMat := mats.steel
	if withArmorCap {
		capMat = mats.armor
	}
	mmlgAddCylinderAxis(capMat, mmlgSub3(p0, mmlgScale3(dir, hubOut)), p0, hubR*0.86, hubR, segs, true, false)
	mmlgAddCylinderAxis(capMat, p1, mmlgAdd3(p1, mmlgScale3(dir, hubOut)), hubR, hubR*0.86, segs, false, true)

	// Circumferential bolt ring on both faces
	boltCount := 8
	boltRingR := radius * 0.78
	boltR := math.Max(radius*0.065, 0.012)
	boltH := math.Max(hubOut*0.55, 0.014)
	for i := 0; i < boltCount; i++ {
		ang := boltPhase + float64(i)*2.0*math.Pi/float64(boltCount)
		off := mmlgAdd3(mmlgScale3(uAxis, math.Cos(ang)*boltRingR), mmlgScale3(vAxis, math.Sin(ang)*boltRingR))
		b0 := mmlgAdd3(p0, off)
		mmlgAddCylinderAxis(mats.chrome, mmlgSub3(b0, mmlgScale3(dir, boltH)), b0, boltR, boltR, 6, true, false)
		b1 := mmlgAdd3(p1, off)
		mmlgAddCylinderAxis(mats.chrome, b1, mmlgAdd3(b1, mmlgScale3(dir, boltH)), boltR, boltR, 6, false, true)
	}
}

// mmlgAddHydraulicPiston adds a two-stage hydraulic actuator (steel barrel, chrome rod, hazard band, clevis eyes).
func mmlgAddHydraulicPiston(mats *mmlgMaterials, p0, p1 mmlgVec3, barrelR float64, segs int, withHazard bool) {
	axis := mmlgSub3(p1, p0)
	length := mmlgLen3(axis)
	if length < 1e-5 {
		return
	}
	uAxis, _, dir := mmlgBasisFromDir(axis, mmlgVec3{1, 0, 0})

	clevisLen := math.Min(length*0.10, barrelR*1.6)
	barrelStart := mmlgAdd3(p0, mmlgScale3(dir, clevisLen))
	barrelEnd := mmlgLerp3(p0, p1, 0.58)
	rodEnd := mmlgSub3(p1, mmlgScale3(dir, clevisLen))

	// Clevis knuckles at p0 and p1
	mmlgAddCylinderAxis(mats.steel,
		mmlgSub3(p0, mmlgScale3(uAxis, barrelR*1.2)),
		mmlgAdd3(p0, mmlgScale3(uAxis, barrelR*1.2)),
		barrelR*0.95, barrelR*0.95, 10, true, true)
	mmlgAddCylinderAxis(mats.steel,
		mmlgSub3(p1, mmlgScale3(uAxis, barrelR*1.1)),
		mmlgAdd3(p1, mmlgScale3(uAxis, barrelR*1.1)),
		barrelR*0.85, barrelR*0.85, 10, true, true)

	// Outer hydraulic cylinder sleeve
	mmlgAddCylinderAxis(mats.steel, barrelStart, barrelEnd, barrelR, barrelR, segs, true, true)

	// Seal collar at barrel exit
	collarStart := mmlgSub3(barrelEnd, mmlgScale3(dir, barrelR*0.55))
	collarEnd := mmlgAdd3(barrelEnd, mmlgScale3(dir, barrelR*0.45))
	mmlgAddCylinderAxis(mats.chrome, collarStart, collarEnd, barrelR*1.12, barrelR*1.04, segs, true, true)

	// Optional hazard warning band on sleeve
	if withHazard {
		h0 := mmlgLerp3(barrelStart, barrelEnd, 0.62)
		h1 := mmlgLerp3(barrelStart, barrelEnd, 0.80)
		mmlgAddCylinderAxis(mats.hazard, h0, h1, barrelR*1.04, barrelR*1.04, segs, true, true)
	}

	// Gleaming chrome piston rod
	mmlgAddCylinderAxis(mats.chrome, barrelEnd, rodEnd, barrelR*0.54, barrelR*0.54, segs, false, true)
}

// mmlgAddCableArc adds a curved rubber hydraulic hose/cable conduit along a quadratic Bezier curve with steel collars.
func mmlgAddCableArc(mats *mmlgMaterials, p0, pc, p1 mmlgVec3, radius float64, steps, segs int) {
	if steps < 4 {
		steps = 4
	}
	if segs < 6 {
		segs = 6
	}
	pts := make([]mmlgVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		mt := 1.0 - t
		pts[i] = mmlgVec3{
			x: mt*mt*p0.x + 2*mt*t*pc.x + t*t*p1.x,
			y: mt*mt*p0.y + 2*mt*t*pc.y + t*t*p1.y,
			z: mt*mt*p0.z + 2*mt*t*pc.z + t*t*p1.z,
		}
	}

	rings := make([][]uint32, steps+1)
	cumLen := 0.0
	for i := 0; i <= steps; i++ {
		var tangent mmlgVec3
		switch {
		case i == 0:
			tangent = mmlgSub3(pts[1], pts[0])
		case i == steps:
			tangent = mmlgSub3(pts[steps], pts[steps-1])
		default:
			tangent = mmlgSub3(pts[i+1], pts[i-1])
		}
		if i > 0 {
			cumLen += mmlgLen3(mmlgSub3(pts[i], pts[i-1]))
		}
		uAxis, vAxis, _ := mmlgBasisFromDir(tangent, mmlgVec3{1, 0, 0})
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2.0 * math.Pi
			radDir := mmlgAdd3(mmlgScale3(uAxis, math.Cos(ang)), mmlgScale3(vAxis, math.Sin(ang)))
			q := mmlgAdd3(pts[i], mmlgScale3(radDir, radius))
			ring[j] = mats.rubber.addVertex(q, radDir, u, cumLen)
		}
		rings[i] = ring
	}

	for i := 0; i < steps; i++ {
		for j := 0; j < segs; j++ {
			mats.rubber.addTri(rings[i][j], rings[i+1][j], rings[i+1][j+1])
			mats.rubber.addTri(rings[i][j], rings[i+1][j+1], rings[i][j+1])
		}
	}

	// Steel end fittings
	mmlgAddCylinderAxis(mats.steel, pts[0], pts[1], radius*1.32, radius*1.28, 8, true, true)
	mmlgAddCylinderAxis(mats.steel, pts[steps-1], pts[steps], radius*1.28, radius*1.32, 8, true, true)
}

// mmlgAddVentBank adds a recessed steel vent housing with angled louver slats.
func mmlgAddVentBank(mats *mmlgMaterials, center, ax, ay, az mmlgVec3, width, height, depth float64, slats int) {
	// Outer steel frame
	mmlgAddOrientedBox(mats.steel, center, ax, ay, az, width, height, depth)
	if slats < 2 {
		slats = 2
	}
	step := (height * 0.78) / float64(slats)
	yStart := -height*0.39 + step*0.5
	for i := 0; i < slats; i++ {
		offY := yStart + float64(i)*step
		slatCenter := mmlgAdd3(center, mmlgAdd3(mmlgScale3(ay, offY), mmlgScale3(az, depth*0.32)))
		slatAy := mmlgNormalize3(mmlgAdd3(mmlgScale3(ay, 0.80), mmlgScale3(az, 0.60)))
		slatAz := mmlgNormalize3(mmlgCross3(ax, slatAy))
		mmlgAddOrientedBox(mats.chrome, slatCenter, ax, slatAy, slatAz, width*0.84, step*0.32, depth*0.52)
	}
}

// mmlgBuildChicken constructs a reverse-jointed (digitigrade) battlemech leg assembly.
func mmlgBuildChicken(mats *mmlgMaterials, opts mmlgOptions, rng *mmlgRNG) {
	segs := opts.segments
	boltPhase := rng.rangeF(0, math.Pi*0.5)
	toeSplay := rng.rangeF(0.42, 0.50) // radians (~24-29 deg)
	cableSag := rng.rangeF(0.08, 0.14)

	hip := mmlgVec3{0.0, 3.22, 0.14}
	knee := mmlgVec3{0.0, 1.88, -0.52}
	ankle := mmlgVec3{0.0, 0.40, 0.10}

	// 1. Heavy circular hip drum actuator & pelvic axle (-X)
	mmlgAddDrumJoint(mats, mmlgVec3{-0.30, hip.y, hip.z}, mmlgVec3{0.34, hip.y, hip.z}, 0.34, segs, boltPhase, opts.armor)
	// Inner pelvic shaft mounting to mech torso (-X)
	mmlgAddCylinderAxis(mats.steel, mmlgVec3{-0.58, hip.y, hip.z}, mmlgVec3{-0.28, hip.y, hip.z}, 0.17, 0.20, segs, true, true)
	mmlgAddCylinderAxis(mats.chrome, mmlgVec3{-0.56, hip.y, hip.z}, mmlgVec3{-0.50, hip.y, hip.z}, 0.23, 0.23, segs, true, true)
	// Hazard stripe collar on hip drum
	mmlgAddCylinderAxis(mats.hazard, mmlgVec3{0.18, hip.y, hip.z}, mmlgVec3{0.26, hip.y, hip.z}, 0.352, 0.352, segs, true, true)

	// 2. Angled thigh structural femur beam & armored housing
	mmlgAddTaperedBeam(mats.steel, hip, knee, mmlgVec3{1, 0, 0}, 0.36, 0.28, 0.30, 0.22)
	// Upper hip clevis yoke clamping thigh
	mmlgAddTaperedBeam(mats.steel, mmlgVec3{0.0, hip.y - 0.10, hip.z + 0.16}, mmlgLerp3(hip, knee, 0.32), mmlgVec3{1, 0, 0}, 0.44, 0.18, 0.36, 0.16)

	if opts.armor {
		// Chamfered armored thigh cowling wrapping upper/front/outer sides
		thighStart := mmlgLerp3(hip, knee, 0.06)
		thighEnd := mmlgLerp3(hip, knee, 0.88)
		mmlgAddChamferPrism(mats.armor,
			mmlgAdd3(thighStart, mmlgVec3{0.03, 0.04, 0.08}),
			mmlgAdd3(thighEnd, mmlgVec3{0.02, 0.02, 0.05}),
			mmlgVec3{1, 0, 0}, 0.48, 0.44, 0.38, 0.34, 0.065)

		// Outer reactive armor cheek plate (+X)
		outerMid := mmlgLerp3(hip, knee, 0.48)
		uT, vT, dT := mmlgBasisFromDir(mmlgSub3(knee, hip), mmlgVec3{1, 0, 0})
		_ = uT
		mmlgAddOrientedBox(mats.armor, mmlgAdd3(outerMid, mmlgVec3{0.26, 0.0, 0.04}), mmlgVec3{1, 0, 0}, vT, dT, 0.07, 0.34, 0.92)
		// Hazard warning accent strip along outer thigh plate
		mmlgAddOrientedBox(mats.hazard, mmlgAdd3(outerMid, mmlgVec3{0.30, 0.12, 0.04}), mmlgVec3{1, 0, 0}, vT, dT, 0.025, 0.06, 0.62)

		// Upper thigh louver vent on front glacis
		ventPos := mmlgAdd3(mmlgLerp3(hip, knee, 0.34), mmlgVec3{0.02, 0.05, 0.25})
		mmlgAddVentBank(mats, ventPos, mmlgVec3{1, 0, 0}, mmlgScale3(dT, -1), vT, 0.26, 0.22, 0.05, 4)
	}

	// 3. Backward knee servo joint
	mmlgAddDrumJoint(mats, mmlgVec3{-0.30, knee.y, knee.z}, mmlgVec3{0.30, knee.y, knee.z}, 0.26, segs, boltPhase+0.3, opts.armor)
	// Rear knee lever arm (for rear hydraulic attachment)
	kneeLever := mmlgVec3{0.0, knee.y - 0.14, knee.z - 0.28}
	mmlgAddTaperedBeam(mats.steel, knee, kneeLever, mmlgVec3{1, 0, 0}, 0.22, 0.20, 0.18, 0.14)
	if opts.armor {
		// Backward knee-cap aerodynamic fairing fin
		mmlgAddChamferPrism(mats.armor,
			mmlgVec3{0.0, knee.y + 0.18, knee.z - 0.10},
			mmlgVec3{0.0, knee.y - 0.18, knee.z - 0.34},
			mmlgVec3{1, 0, 0}, 0.38, 0.26, 0.26, 0.14, 0.045)
	}

	// 4. Slender reinforced shin strut (backward knee -> ankle)
	mmlgAddTaperedBeam(mats.steel, knee, ankle, mmlgVec3{1, 0, 0}, 0.24, 0.20, 0.18, 0.16)
	// Twin reinforcing side gusset ribs along shin
	for _, side := range []float64{-1, 1} {
		mmlgAddTaperedBeam(mats.steel,
			mmlgAdd3(mmlgLerp3(knee, ankle, 0.12), mmlgVec3{side * 0.14, 0, 0}),
			mmlgAdd3(mmlgLerp3(knee, ankle, 0.88), mmlgVec3{side * 0.11, 0, 0}),
			mmlgVec3{1, 0, 0}, 0.045, 0.16, 0.04, 0.12)
	}
	if opts.armor {
		// Front armored shin-guard plate
		shinStart := mmlgAdd3(mmlgLerp3(knee, ankle, 0.10), mmlgVec3{0.0, 0.04, 0.11})
		shinEnd := mmlgAdd3(mmlgLerp3(knee, ankle, 0.82), mmlgVec3{0.0, 0.02, 0.10})
		mmlgAddChamferPrism(mats.armor, shinStart, shinEnd, mmlgVec3{1, 0, 0}, 0.28, 0.14, 0.22, 0.12, 0.035)
		// Hazard accent badge on front shin
		sMid := mmlgLerp3(shinStart, shinEnd, 0.25)
		_, vS, dS := mmlgBasisFromDir(mmlgSub3(shinEnd, shinStart), mmlgVec3{1, 0, 0})
		mmlgAddOrientedBox(mats.hazard, mmlgAdd3(sMid, mmlgScale3(vS, 0.075)), mmlgVec3{1, 0, 0}, vS, dS, 0.18, 0.02, 0.12)
	}

	// 5. Twin hydraulic shock pistons & rubber cable conduits
	if opts.hydraulics {
		// Twin front hip-to-thigh shock pistons
		for _, side := range []float64{-1, 1} {
			pTop := mmlgVec3{side * 0.24, hip.y - 0.18, hip.z + 0.26}
			pBot := mmlgAdd3(mmlgLerp3(hip, knee, 0.68), mmlgVec3{side * 0.22, -0.04, 0.22})
			mmlgAddHydraulicPiston(mats, pTop, pBot, 0.052, segs/2+4, side > 0)
		}
		// Twin rear thigh-to-shin knee actuator pistons
		for _, side := range []float64{-1, 1} {
			pTop := mmlgAdd3(mmlgLerp3(hip, knee, 0.35), mmlgVec3{side * 0.20, -0.05, -0.22})
			pBot := mmlgVec3{side * 0.18, kneeLever.y, kneeLever.z - 0.04}
			mmlgAddHydraulicPiston(mats, pTop, pBot, 0.048, segs/2+4, false)
		}
		// Twin lower shin-to-ankle recoil dampers
		for _, side := range []float64{-1, 1} {
			pTop := mmlgAdd3(mmlgLerp3(knee, ankle, 0.30), mmlgVec3{side * 0.17, -0.02, -0.10})
			pBot := mmlgVec3{side * 0.15, ankle.y + 0.04, ankle.z - 0.14}
			mmlgAddHydraulicPiston(mats, pTop, pBot, 0.038, segs/2+4, side < 0)
		}
		// Exposed flexible rubber hydraulic hoses looping around the backward knee
		for _, side := range []float64{-1, 1} {
			c0 := mmlgAdd3(mmlgLerp3(hip, knee, 0.62), mmlgVec3{side * 0.24, 0.0, -0.05})
			c1 := mmlgAdd3(mmlgLerp3(knee, ankle, 0.38), mmlgVec3{side * 0.16, 0.0, -0.02})
			ctrl := mmlgVec3{side * (0.34 + cableSag*0.3), knee.y - 0.08, knee.z - 0.26 - cableSag}
			mmlgAddCableArc(mats, c0, ctrl, c1, 0.026, 10, 8)
		}
	}

	// 6. Ankle universal gimbal joint
	mmlgAddDrumJoint(mats, mmlgVec3{-0.22, ankle.y, ankle.z}, mmlgVec3{0.22, ankle.y, ankle.z}, 0.16, segs, boltPhase+0.6, false)
	// Central foot hub pedestal
	mmlgAddTaperedBeam(mats.steel, ankle, mmlgVec3{0.0, 0.14, ankle.z + 0.04}, mmlgVec3{1, 0, 0}, 0.28, 0.26, 0.34, 0.32)

	// 7. 3-toed splayed armored talon foot (2 forward splayed toes + 1 rear heel spur)
	toeSpecs := []struct {
		ang    float64
		length float64
		width  float64
	}{
		{ang: -toeSplay, length: 0.78, width: 0.22},
		{ang: toeSplay, length: 0.78, width: 0.22},
		{ang: math.Pi, length: 0.64, width: 0.24}, // rear stabilizing heel spur
	}

	for _, ts := range toeSpecs {
		dirXZ := mmlgVec3{math.Sin(ts.ang), 0, math.Cos(ts.ang)}
		sideXZ := mmlgVec3{math.Cos(ts.ang), 0, -math.Sin(ts.ang)}

		rootPt := mmlgAdd3(mmlgVec3{0.0, 0.24, ankle.z + 0.04}, mmlgScale3(dirXZ, 0.16))
		knucklePt := mmlgAdd3(mmlgVec3{0.0, 0.16, ankle.z + 0.04}, mmlgScale3(dirXZ, ts.length*0.54))
		tipPt := mmlgAdd3(mmlgVec3{0.0, 0.08, ankle.z + 0.04}, mmlgScale3(dirXZ, ts.length))

		// Proximal steel toe strut
		mmlgAddTaperedBeam(mats.steel, rootPt, knucklePt, sideXZ, ts.width*0.72, 0.14, ts.width*0.64, 0.12)
		// Knuckle hinge drum
		mmlgAddCylinderAxis(mats.chrome,
			mmlgSub3(knucklePt, mmlgScale3(sideXZ, ts.width*0.48)),
			mmlgAdd3(knucklePt, mmlgScale3(sideXZ, ts.width*0.48)),
			0.055, 0.055, 10, true, true)
		// Distal talon claw core
		mmlgAddTaperedBeam(mats.steel, knucklePt, tipPt, sideXZ, ts.width*0.66, 0.13, ts.width*0.36, 0.07)

		if opts.armor {
			// Armored toe-cap shield over distal segment
			capStart := mmlgAdd3(knucklePt, mmlgVec3{0, 0.055, 0})
			capEnd := mmlgAdd3(tipPt, mmlgVec3{0, 0.025, 0})
			mmlgAddChamferPrism(mats.armor, capStart, capEnd, sideXZ, ts.width*0.92, 0.11, ts.width*0.52, 0.06, 0.025)
		}

		// Grounded rubber tread pad (bottom cleanly at Y = 0.0)
		padMid := mmlgAdd3(mmlgVec3{0.0, 0.035, ankle.z + 0.04}, mmlgScale3(dirXZ, ts.length*0.72))
		mmlgAddOrientedBox(mats.rubber, padMid, sideXZ, mmlgVec3{0, 1, 0}, dirXZ, ts.width*0.86, 0.07, ts.length*0.52)
	}
	// Central sole rubber pad under ankle hub
	mmlgAddBox(mats.rubber, 0.0, 0.04, ankle.z+0.04, 0.34, 0.08, 0.32)
}

// mmlgBuildHeavy constructs a towering humanoid assault mech leg with flared shin greave and twin-toe stomper boot.
func mmlgBuildHeavy(mats *mmlgMaterials, opts mmlgOptions, rng *mmlgRNG) {
	segs := opts.segments
	boltPhase := rng.rangeF(0, math.Pi*0.5)
	cableSag := rng.rangeF(0.06, 0.12)

	hip := mmlgVec3{0.0, 3.38, 0.0}
	knee := mmlgVec3{0.0, 1.94, 0.14}
	ankle := mmlgVec3{0.0, 0.50, -0.02}

	// 1. Massive hip drum actuator & pelvic axle
	mmlgAddDrumJoint(mats, mmlgVec3{-0.36, hip.y, hip.z}, mmlgVec3{0.38, hip.y, hip.z}, 0.36, segs, boltPhase, opts.armor)
	mmlgAddCylinderAxis(mats.steel, mmlgVec3{-0.66, hip.y, hip.z}, mmlgVec3{-0.34, hip.y, hip.z}, 0.20, 0.22, segs, true, true)
	mmlgAddCylinderAxis(mats.chrome, mmlgVec3{-0.62, hip.y, hip.z}, mmlgVec3{-0.54, hip.y, hip.z}, 0.26, 0.26, segs, true, true)

	// Sloped heavy hip-skirt armor guard on outer side (+X)
	if opts.armor {
		mmlgAddChamferPrism(mats.armor,
			mmlgVec3{0.28, hip.y + 0.34, hip.z},
			mmlgVec3{0.52, hip.y - 0.22, hip.z},
			mmlgVec3{0, 0, 1}, 0.68, 0.14, 0.76, 0.12, 0.04)
		mmlgAddBox(mats.hazard, 0.47, hip.y-0.14, hip.z, 0.08, 0.09, 0.62)
	}

	// 2. Heavy thigh core & thick chamfered thigh armor plates
	mmlgAddTaperedBeam(mats.steel, hip, knee, mmlgVec3{1, 0, 0}, 0.44, 0.42, 0.40, 0.38)
	if opts.armor {
		tStart := mmlgLerp3(hip, knee, 0.08)
		tEnd := mmlgLerp3(hip, knee, 0.88)
		// Main octagonal chamfered thigh casing
		mmlgAddChamferPrism(mats.armor, tStart, tEnd, mmlgVec3{1, 0, 0}, 0.72, 0.70, 0.64, 0.60, 0.10)
		// Layered outer & front reactive armor slabs
		tMid := mmlgLerp3(hip, knee, 0.48)
		_, vT, dT := mmlgBasisFromDir(mmlgSub3(knee, hip), mmlgVec3{1, 0, 0})
		mmlgAddOrientedBox(mats.armor, mmlgAdd3(tMid, mmlgVec3{0.37, 0, 0}), mmlgVec3{1, 0, 0}, vT, dT, 0.09, 0.48, 0.96)
		mmlgAddOrientedBox(mats.armor, mmlgAdd3(tMid, mmlgVec3{0, 0.02, 0.35}), mmlgVec3{1, 0, 0}, vT, dT, 0.50, 0.09, 0.92)
		// Hazard stripe trim on front thigh glacis
		mmlgAddOrientedBox(mats.hazard, mmlgAdd3(mmlgLerp3(hip, knee, 0.28), mmlgVec3{0, 0.02, 0.40}), mmlgVec3{1, 0, 0}, vT, dT, 0.44, 0.025, 0.12)
	}

	// 3. Heavy knee drum & prominent armored kneecap shield
	mmlgAddDrumJoint(mats, mmlgVec3{-0.38, knee.y, knee.z}, mmlgVec3{0.38, knee.y, knee.z}, 0.30, segs, boltPhase+0.4, opts.armor)
	if opts.armor {
		// Prominent multi-faceted chevron kneecap shield jutting forward (+Z)
		mmlgAddChamferPrism(mats.armor,
			mmlgVec3{0.0, knee.y + 0.32, knee.z + 0.28},
			mmlgVec3{0.0, knee.y - 0.28, knee.z + 0.36},
			mmlgVec3{1, 0, 0}, 0.54, 0.22, 0.62, 0.26, 0.065)
		// Upper knee brow plate
		mmlgAddBox(mats.armor, 0.0, knee.y+0.30, knee.z+0.34, 0.46, 0.10, 0.20)
		// Hazard warning chevron band across kneecap
		mmlgAddBox(mats.hazard, 0.0, knee.y+0.12, knee.z+0.46, 0.42, 0.08, 0.04)
	}

	// 4. Bulky flared shin greave & rear calf thruster vents
	mmlgAddTaperedBeam(mats.steel, knee, ankle, mmlgVec3{1, 0, 0}, 0.42, 0.38, 0.46, 0.42)
	if opts.armor {
		sStart := mmlgLerp3(knee, ankle, 0.08)
		sEnd := mmlgLerp3(knee, ankle, 0.94)
		// Flared octagonal shin greave widening downward toward ankle
		mmlgAddChamferPrism(mats.armor, sStart, sEnd, mmlgVec3{1, 0, 0}, 0.64, 0.62, 0.88, 0.82, 0.11)
		// Raised front shin crest ridge
		mmlgAddChamferPrism(mats.armor,
			mmlgAdd3(sStart, mmlgVec3{0, 0, 0.26}),
			mmlgAdd3(sEnd, mmlgVec3{0, 0, 0.34}),
			mmlgVec3{1, 0, 0}, 0.34, 0.18, 0.44, 0.22, 0.045)
		// Side flare skirt plates
		for _, side := range []float64{-1, 1} {
			mmlgAddChamferPrism(mats.armor,
				mmlgVec3{side * 0.34, knee.y - 0.32, knee.z - 0.04},
				mmlgVec3{side * 0.48, ankle.y + 0.04, ankle.z - 0.02},
				mmlgVec3{0, 0, 1}, 0.56, 0.12, 0.72, 0.14, 0.03)
		}
		// Hazard trim strip near bottom of greave
		mmlgAddBox(mats.hazard, 0.0, ankle.y+0.18, ankle.z+0.45, 0.40, 0.07, 0.04)
	}

	// Twin rear calf thruster vents & exhaust nozzles
	for _, side := range []float64{-1, 1} {
		thrusterTop := mmlgVec3{side * 0.22, knee.y - 0.36, -0.34}
		thrusterBot := mmlgVec3{side * 0.24, ankle.y + 0.32, -0.46}
		mmlgAddChamferPrism(mats.steel, thrusterTop, thrusterBot, mmlgVec3{1, 0, 0}, 0.24, 0.22, 0.28, 0.26, 0.03)
		// Flared thruster exhaust bell nozzle
		mmlgAddCylinderAxis(mats.steel, thrusterBot, mmlgAdd3(thrusterBot, mmlgVec3{0, -0.18, -0.08}), 0.09, 0.135, segs, true, true)
		mmlgAddCylinderAxis(mats.chrome, mmlgAdd3(thrusterBot, mmlgVec3{0, -0.02, -0.01}), mmlgAdd3(thrusterBot, mmlgVec3{0, -0.07, -0.03}), 0.11, 0.115, segs, false, false)
		// Louvered intake vent on rear face of thruster pod
		vCenter := mmlgLerp3(thrusterTop, thrusterBot, 0.42)
		mmlgAddVentBank(mats, mmlgAdd3(vCenter, mmlgVec3{0, 0, -0.12}), mmlgVec3{1, 0, 0}, mmlgVec3{0, 1, 0}, mmlgVec3{0, 0, -1}, 0.18, 0.32, 0.05, 5)
	}

	// 5. Hydraulic shock pistons & rear knee rubber cable bundles
	if opts.hydraulics {
		// Upper hip-to-thigh actuators
		for _, side := range []float64{-1, 1} {
			pTop := mmlgVec3{side * 0.34, hip.y - 0.12, hip.z - 0.22}
			pBot := mmlgVec3{side * 0.32, knee.y + 0.36, knee.z - 0.28}
			mmlgAddHydraulicPiston(mats, pTop, pBot, 0.056, segs/2+4, side > 0)
		}
		// Side knee-to-ankle heavy shock pistons
		for _, side := range []float64{-1, 1} {
			pTop := mmlgVec3{side * 0.42, knee.y - 0.10, knee.z + 0.04}
			pBot := mmlgVec3{side * 0.44, ankle.y + 0.06, ankle.z + 0.10}
			mmlgAddHydraulicPiston(mats, pTop, pBot, 0.054, segs/2+4, side < 0)
		}
		// Rear knee flexible rubber cable bundle (3 parallel hoses)
		for i := -1; i <= 1; i++ {
			ox := float64(i) * 0.10
			c0 := mmlgVec3{ox, knee.y + 0.42, knee.z - 0.34}
			c1 := mmlgVec3{ox, knee.y - 0.42, knee.z - 0.36}
			ctrl := mmlgVec3{ox, knee.y, knee.z - 0.56 - cableSag}
			mmlgAddCableArc(mats, c0, ctrl, c1, 0.032, 10, 8)
		}
		// Rear ankle stabilizer piston
		mmlgAddHydraulicPiston(mats,
			mmlgVec3{0.0, ankle.y + 0.42, ankle.z - 0.36},
			mmlgVec3{0.0, 0.22, -0.48},
			0.050, segs/2+4, true)
	}

	// 6. Broad twin-toe stomper boot (grounded cleanly at Y = 0)
	mmlgAddDrumJoint(mats, mmlgVec3{-0.36, ankle.y, ankle.z}, mmlgVec3{0.36, ankle.y, ankle.z}, 0.22, segs, boltPhase+0.7, false)
	// Central armored foot chassis block
	mmlgAddBox(mats.steel, 0.0, 0.26, 0.02, 0.72, 0.34, 0.68)
	if opts.armor {
		// Sloped instep bridge armor
		mmlgAddChamferPrism(mats.armor,
			mmlgVec3{0.0, 0.46, 0.04},
			mmlgVec3{0.0, 0.26, 0.42},
			mmlgVec3{1, 0, 0}, 0.78, 0.24, 0.84, 0.18, 0.05)
	}

	// Twin massive front stomper toes (+Z)
	for _, side := range []float64{-1, 1} {
		tx := side * 0.24
		// Knuckle hinge pin
		mmlgAddCylinderAxis(mats.chrome, mmlgVec3{tx - 0.16, 0.20, 0.34}, mmlgVec3{tx + 0.16, 0.20, 0.34}, 0.055, 0.055, 10, true, true)
		// Toe steel base
		mmlgAddBox(mats.steel, tx, 0.18, 0.54, 0.34, 0.20, 0.48)
		if opts.armor {
			// Beveled toe armor cap
			mmlgAddChamferPrism(mats.armor,
				mmlgVec3{tx, 0.28, 0.32},
				mmlgVec3{tx, 0.16, 0.80},
				mmlgVec3{1, 0, 0}, 0.36, 0.22, 0.30, 0.14, 0.04)
		}
		// Thick rubber tread sole (bottom at Y = 0)
		mmlgAddBox(mats.rubber, tx, 0.045, 0.56, 0.35, 0.09, 0.52)
	}

	// Broad rear heel counterweight block (-Z)
	mmlgAddBox(mats.steel, 0.0, 0.20, -0.38, 0.68, 0.24, 0.36)
	if opts.armor {
		mmlgAddChamferPrism(mats.armor,
			mmlgVec3{0.0, 0.34, -0.24},
			mmlgVec3{0.0, 0.18, -0.56},
			mmlgVec3{1, 0, 0}, 0.72, 0.20, 0.64, 0.16, 0.045)
	}
	// Heel & midfoot rubber tread soles (bottom at Y = 0)
	mmlgAddBox(mats.rubber, 0.0, 0.045, -0.36, 0.70, 0.09, 0.42)
	mmlgAddBox(mats.rubber, 0.0, 0.045, 0.06, 0.72, 0.09, 0.42)
}

// mmlgBuildSpider constructs an articulated hexapod/quadruped walker leg strut with swivel turret and spiked footpad.
func mmlgBuildSpider(mats *mmlgMaterials, opts mmlgOptions, rng *mmlgRNG) {
	segs := opts.segments
	boltPhase := rng.rangeF(0, math.Pi*0.5)
	cableSag := rng.rangeF(0.08, 0.15)

	turret := mmlgVec3{0.0, 1.72, -0.96}
	shoulder := mmlgVec3{0.0, 1.78, -0.60}
	elbow := mmlgVec3{0.0, 2.42, 0.36}
	ankle := mmlgVec3{0.0, 0.54, 0.94}
	foot := mmlgVec3{0.0, 0.0, 0.94}

	// 1. Swivel shoulder turret (vertical yaw cylinder + bolted chassis flange + elevation drum)
	// Chassis mounting flange plate (-Z)
	mmlgAddBox(mats.steel, 0.0, turret.y, turret.z-0.28, 0.62, 0.64, 0.10)
	// 4 corner chassis mounting bolts
	for _, bx := range []float64{-0.23, 0.23} {
		for _, by := range []float64{-0.24, 0.24} {
			mmlgAddCylinderAxis(mats.chrome,
				mmlgVec3{bx, turret.y + by, turret.z - 0.36},
				mmlgVec3{bx, turret.y + by, turret.z - 0.22},
				0.032, 0.032, 8, true, true)
		}
	}
	// Vertical yaw swivel drum
	mmlgAddDrumJoint(mats, mmlgVec3{0.0, turret.y - 0.32, turret.z}, mmlgVec3{0.0, turret.y + 0.32, turret.z}, 0.28, segs, boltPhase, opts.armor)
	// Turret bridge fork extending from yaw turret to horizontal elevation drum
	mmlgAddTaperedBeam(mats.steel, turret, shoulder, mmlgVec3{0, 1, 0}, 0.38, 0.34, 0.44, 0.30)
	if opts.armor {
		// Armored turret hood cowl
		mmlgAddChamferPrism(mats.armor,
			mmlgVec3{0.0, turret.y + 0.26, turret.z - 0.18},
			mmlgVec3{0.0, shoulder.y + 0.22, shoulder.z + 0.10},
			mmlgVec3{1, 0, 0}, 0.56, 0.24, 0.52, 0.22, 0.05)
		mmlgAddBox(mats.hazard, 0.0, turret.y+0.36, turret.z+0.02, 0.40, 0.03, 0.14)
	}
	// Horizontal elevation drum at shoulder
	mmlgAddDrumJoint(mats, mmlgVec3{-0.30, shoulder.y, shoulder.z}, mmlgVec3{0.30, shoulder.y, shoulder.z}, 0.24, segs, boltPhase+0.25, opts.armor)

	// 2. Dual hydraulic upper boom (shoulder -> high-arched elbow)
	for _, side := range []float64{-1, 1} {
		p0 := mmlgAdd3(shoulder, mmlgVec3{side * 0.16, 0.02, 0})
		p1 := mmlgAdd3(elbow, mmlgVec3{side * 0.14, 0.0, 0})
		mmlgAddTaperedBeam(mats.steel, p0, p1, mmlgVec3{1, 0, 0}, 0.12, 0.20, 0.10, 0.16)
	}
	// Cross-bracing steel webs between twin upper booms
	for _, frac := range []float64{0.28, 0.56, 0.80} {
		mid := mmlgLerp3(shoulder, elbow, frac)
		mmlgAddBox(mats.steel, 0.0, mid.y, mid.z, 0.30, 0.10, 0.12)
	}
	if opts.armor {
		// Sloped top armored carapace shell over upper boom
		mmlgAddChamferPrism(mats.armor,
			mmlgAdd3(mmlgLerp3(shoulder, elbow, 0.08), mmlgVec3{0, 0.16, -0.02}),
			mmlgAdd3(mmlgLerp3(shoulder, elbow, 0.90), mmlgVec3{0, 0.14, -0.02}),
			mmlgVec3{1, 0, 0}, 0.46, 0.18, 0.38, 0.15, 0.045)
		// Hazard stripe warning band across top carapace
		cMid := mmlgAdd3(mmlgLerp3(shoulder, elbow, 0.48), mmlgVec3{0, 0.23, -0.04})
		_, vU, dU := mmlgBasisFromDir(mmlgSub3(elbow, shoulder), mmlgVec3{1, 0, 0})
		mmlgAddOrientedBox(mats.hazard, cMid, mmlgVec3{1, 0, 0}, vU, dU, 0.36, 0.03, 0.18)
	}

	// 3. Articulated elbow knuckle drum
	mmlgAddDrumJoint(mats, mmlgVec3{-0.28, elbow.y, elbow.z}, mmlgVec3{0.28, elbow.y, elbow.z}, 0.25, segs, boltPhase+0.55, opts.armor)
	if opts.armor {
		// Protective elbow crown cap
		mmlgAddChamferPrism(mats.armor,
			mmlgVec3{0.0, elbow.y + 0.24, elbow.z - 0.14},
			mmlgVec3{0.0, elbow.y + 0.16, elbow.z + 0.26},
			mmlgVec3{1, 0, 0}, 0.42, 0.16, 0.34, 0.14, 0.04)
	}

	// 4. Lower articulated boom (elbow -> ankle)
	mmlgAddTaperedBeam(mats.steel, elbow, ankle, mmlgVec3{1, 0, 0}, 0.26, 0.22, 0.16, 0.16)
	// Side structural reinforcing flanges
	for _, side := range []float64{-1, 1} {
		mmlgAddTaperedBeam(mats.steel,
			mmlgAdd3(mmlgLerp3(elbow, ankle, 0.08), mmlgVec3{side * 0.15, 0, 0}),
			mmlgAdd3(mmlgLerp3(elbow, ankle, 0.90), mmlgVec3{side * 0.10, 0, 0}),
			mmlgVec3{1, 0, 0}, 0.045, 0.18, 0.038, 0.11)
	}
	if opts.armor {
		// Front armored shin fairing on lower boom
		mmlgAddChamferPrism(mats.armor,
			mmlgAdd3(mmlgLerp3(elbow, ankle, 0.10), mmlgVec3{0, 0.04, 0.14}),
			mmlgAdd3(mmlgLerp3(elbow, ankle, 0.78), mmlgVec3{0, 0.02, 0.11}),
			mmlgVec3{1, 0, 0}, 0.34, 0.14, 0.22, 0.11, 0.035)
		// Hazard stripe near lower fairing
		fPos := mmlgAdd3(mmlgLerp3(elbow, ankle, 0.26), mmlgVec3{0, 0.05, 0.21})
		_, vL, dL := mmlgBasisFromDir(mmlgSub3(ankle, elbow), mmlgVec3{1, 0, 0})
		mmlgAddOrientedBox(mats.hazard, fPos, mmlgVec3{1, 0, 0}, vL, dL, 0.24, 0.025, 0.14)
	}

	// 5. Dual hydraulic booms & exposed cable conduits
	if opts.hydraulics {
		// Twin heavy hydraulic elevation cylinders beneath upper boom
		for _, side := range []float64{-1, 1} {
			p0 := mmlgVec3{side * 0.20, shoulder.y - 0.22, shoulder.z + 0.06}
			p1 := mmlgAdd3(mmlgLerp3(shoulder, elbow, 0.74), mmlgVec3{side * 0.18, -0.14, 0.08})
			mmlgAddHydraulicPiston(mats, p0, p1, 0.052, segs/2+4, side > 0)
		}
		// Twin hydraulic flexion pistons bridging upper boom to lower boom inside the elbow
		for _, side := range []float64{-1, 1} {
			p0 := mmlgAdd3(mmlgLerp3(shoulder, elbow, 0.56), mmlgVec3{side * 0.20, -0.10, 0.04})
			p1 := mmlgAdd3(mmlgLerp3(elbow, ankle, 0.42), mmlgVec3{side * 0.18, -0.04, -0.14})
			mmlgAddHydraulicPiston(mats, p0, p1, 0.048, segs/2+4, side < 0)
		}
		// Rear lower-boom recoil shock damper
		mmlgAddHydraulicPiston(mats,
			mmlgAdd3(mmlgLerp3(elbow, ankle, 0.48), mmlgVec3{0, 0, -0.14}),
			mmlgVec3{0, ankle.y + 0.06, ankle.z - 0.16},
			0.044, segs/2+4, true)

		// Exposed curved rubber cable conduits looping across shoulder and elbow
		for _, side := range []float64{-1, 1} {
			// Shoulder-to-boom hose
			mmlgAddCableArc(mats,
				mmlgVec3{side * 0.24, turret.y + 0.08, turret.z + 0.12},
				mmlgVec3{side * (0.36 + cableSag*0.3), shoulder.y - 0.18 - cableSag, shoulder.z + 0.06},
				mmlgAdd3(mmlgLerp3(shoulder, elbow, 0.34), mmlgVec3{side * 0.22, -0.06, 0.0}),
				0.026, 10, 8)
			// Elbow-to-shin hose
			mmlgAddCableArc(mats,
				mmlgAdd3(mmlgLerp3(shoulder, elbow, 0.72), mmlgVec3{side * 0.22, 0.08, 0.0}),
				mmlgVec3{side * (0.34 + cableSag*0.25), elbow.y + 0.20 + cableSag, elbow.z + 0.18},
				mmlgAdd3(mmlgLerp3(elbow, ankle, 0.28), mmlgVec3{side * 0.18, 0.02, 0.04}),
				0.026, 10, 8)
		}
	}

	// 6. Spiked terrain footpad (grounded cleanly at Y = 0)
	// Ankle shock absorber collar & chrome piston shaft
	mmlgAddDrumJoint(mats, mmlgVec3{-0.16, ankle.y, ankle.z}, mmlgVec3{0.16, ankle.y, ankle.z}, 0.13, segs, boltPhase+0.8, false)
	mmlgAddCylinderAxis(mats.chrome, mmlgVec3{foot.x, 0.26, foot.z}, ankle, 0.075, 0.075, segs, true, true)
	// Stabilizer collar flange
	mmlgAddCylinderAxis(mats.steel, mmlgVec3{foot.x, 0.18, foot.z}, mmlgVec3{foot.x, 0.30, foot.z}, 0.22, 0.18, segs, true, true)
	if opts.armor {
		mmlgAddCylinderAxis(mats.armor, mmlgVec3{foot.x, 0.24, foot.z}, mmlgVec3{foot.x, 0.34, foot.z}, 0.25, 0.20, 8, true, true)
		mmlgAddCylinderAxis(mats.hazard, mmlgVec3{foot.x, 0.22, foot.z}, mmlgVec3{foot.x, 0.25, foot.z}, 0.255, 0.255, 8, true, true)
	}
	// Central heavy steel terrain spike (tip cleanly at Y = 0.0)
	mmlgAddCylinderAxis(mats.steel, mmlgVec3{foot.x, 0.0, foot.z}, mmlgVec3{foot.x, 0.20, foot.z}, 0.032, 0.13, segs, true, true)

	// Three splayed terrain claw cleats with rubber shock pads grounded at Y = 0.0
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		radDir := mmlgVec3{math.Cos(ang), 0, math.Sin(ang)}
		sideDir := mmlgVec3{-math.Sin(ang), 0, math.Cos(ang)}
		pIn := mmlgAdd3(mmlgVec3{foot.x, 0.23, foot.z}, mmlgScale3(radDir, 0.16))
		pOut := mmlgAdd3(mmlgVec3{foot.x, 0.08, foot.z}, mmlgScale3(radDir, 0.42))
		mmlgAddTaperedBeam(mats.steel, pIn, pOut, sideDir, 0.10, 0.09, 0.08, 0.06)
		if opts.armor {
			mmlgAddChamferPrism(mats.armor,
				mmlgAdd3(pIn, mmlgVec3{0, 0.04, 0}),
				mmlgAdd3(pOut, mmlgVec3{0, 0.03, 0}),
				sideDir, 0.12, 0.06, 0.09, 0.04, 0.015)
		}
		// Grounded rubber pad under each claw cleat (bottom at Y = 0.0)
		padCenter := mmlgAdd3(mmlgVec3{foot.x, 0.035, foot.z}, mmlgScale3(radDir, 0.40))
		mmlgAddOrientedBox(mats.rubber, padCenter, sideDir, mmlgVec3{0, 1, 0}, radDir, 0.14, 0.07, 0.16)
	}
}

type mmlgPalette struct {
	armorColor  [3]float32
	steelColor  [3]float32
	chromeColor [3]float32
	hazardColor [3]float32
	rubberColor [3]float32
}

func mmlgPaletteForFinish(finish string) mmlgPalette {
	switch finish {
	case "gunmetal":
		return mmlgPalette{
			armorColor:  [3]float32{0.23, 0.25, 0.28},
			steelColor:  [3]float32{0.14, 0.15, 0.17},
			chromeColor: [3]float32{0.82, 0.84, 0.87},
			hazardColor: [3]float32{0.88, 0.64, 0.08},
			rubberColor: [3]float32{0.08, 0.08, 0.09},
		}
	case "desert":
		return mmlgPalette{
			armorColor:  [3]float32{0.58, 0.50, 0.36},
			steelColor:  [3]float32{0.17, 0.16, 0.15},
			chromeColor: [3]float32{0.80, 0.80, 0.78},
			hazardColor: [3]float32{0.84, 0.44, 0.10},
			rubberColor: [3]float32{0.10, 0.09, 0.08},
		}
	case "arctic":
		return mmlgPalette{
			armorColor:  [3]float32{0.74, 0.77, 0.80},
			steelColor:  [3]float32{0.19, 0.21, 0.24},
			chromeColor: [3]float32{0.85, 0.87, 0.90},
			hazardColor: [3]float32{0.86, 0.34, 0.08},
			rubberColor: [3]float32{0.10, 0.11, 0.12},
		}
	case "industrial":
		return mmlgPalette{
			armorColor:  [3]float32{0.68, 0.46, 0.12},
			steelColor:  [3]float32{0.16, 0.17, 0.19},
			chromeColor: [3]float32{0.84, 0.85, 0.88},
			hazardColor: [3]float32{0.92, 0.72, 0.08},
			rubberColor: [3]float32{0.07, 0.07, 0.08},
		}
	default: // "olive"
		return mmlgPalette{
			armorColor:  [3]float32{0.27, 0.32, 0.22},
			steelColor:  [3]float32{0.15, 0.16, 0.18},
			chromeColor: [3]float32{0.83, 0.85, 0.88},
			hazardColor: [3]float32{0.90, 0.68, 0.08},
			rubberColor: [3]float32{0.08, 0.08, 0.09},
		}
	}
}

func mmlgBuild(opts mmlgOptions) (*scenemodel.Built, mmlgReport, error) {
	if opts.finish == "" {
		opts.finish = mmlgDefaultFinishForStyle(opts.style)
	}
	rng := mmlgNewRNG(opts.seed)
	mats := mmlgNewMaterials()

	switch opts.style {
	case "chicken":
		mmlgBuildChicken(mats, opts, rng)
	case "heavy":
		mmlgBuildHeavy(mats, opts, rng)
	case "spider":
		mmlgBuildSpider(mats, opts, rng)
	default:
		return nil, mmlgReport{}, fmt.Errorf("gen mesh mechleg: unknown style %q", opts.style)
	}

	if opts.side == "left" {
		for _, s := range mats.all() {
			s.mirrorX()
		}
	}

	// Ground at Y=0 before applying optional dimension targets.
	bMin, bMax, ok := mats.bounds()
	if !ok {
		return nil, mmlgReport{}, errors.New("gen mesh mechleg: generated empty geometry")
	}
	if math.Abs(bMin[1]) > 1e-9 {
		for _, s := range mats.all() {
			s.translateY(-bMin[1])
		}
		bMax[1] -= bMin[1]
		bMin[1] = 0
	}

	// Scale to requested target dimensions (uniform if only one axis is specified, per-axis otherwise).
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.height > 0 && opts.width == 0 && opts.depth == 0 {
		s := opts.height / curH
		sx, sy, sz = s, s, s
	} else if opts.width > 0 && opts.height == 0 && opts.depth == 0 {
		s := opts.width / curW
		sx, sy, sz = s, s, s
	} else if opts.depth > 0 && opts.height == 0 && opts.width == 0 {
		s := opts.depth / curD
		sx, sy, sz = s, s, s
	} else {
		if opts.width > 0 && curW > 1e-7 {
			sx = opts.width / curW
		}
		if opts.height > 0 && curH > 1e-7 {
			sy = opts.height / curH
		}
		if opts.depth > 0 && curD > 1e-7 {
			sz = opts.depth / curD
		}
	}

	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		for _, s := range mats.all() {
			s.scaleAxes(sx, sy, sz)
		}
		bMin, bMax, _ = mats.bounds()
		if math.Abs(bMin[1]) > 1e-9 {
			for _, s := range mats.all() {
				s.translateY(-bMin[1])
			}
			bMax[1] -= bMin[1]
			bMin[1] = 0
		}
	}

	pal := mmlgPaletteForFinish(opts.finish)
	matDefs := []struct {
		sub *mmlgSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.armor,
			mat: scenemodel.Material{
				Name:      "mechleg_armor",
				BaseColor: math3d.Vec4{X: pal.armorColor[0], Y: pal.armorColor[1], Z: pal.armorColor[2], W: 1.0},
				Roughness: 0.58,
				Metallic:  0.32,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "mechleg_steel",
				BaseColor: math3d.Vec4{X: pal.steelColor[0], Y: pal.steelColor[1], Z: pal.steelColor[2], W: 1.0},
				Roughness: 0.42,
				Metallic:  0.78,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "mechleg_chrome",
				BaseColor: math3d.Vec4{X: pal.chromeColor[0], Y: pal.chromeColor[1], Z: pal.chromeColor[2], W: 1.0},
				Roughness: 0.14,
				Metallic:  0.95,
			},
		},
		{
			sub: mats.hazard,
			mat: scenemodel.Material{
				Name:      "mechleg_hazard",
				BaseColor: math3d.Vec4{X: pal.hazardColor[0], Y: pal.hazardColor[1], Z: pal.hazardColor[2], W: 1.0},
				Roughness: 0.45,
				Metallic:  0.12,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "mechleg_rubber",
				BaseColor: math3d.Vec4{X: pal.rubberColor[0], Y: pal.rubberColor[1], Z: pal.rubberColor[2], W: 1.0},
				Roughness: 0.84,
				Metallic:  0.04,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	totalVerts := 0
	totalTris := 0
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
		totalVerts += len(def.sub.positions)
		totalTris += len(def.sub.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mechleg")
	if err := root.AddChild(node); err != nil {
		return nil, mmlgReport{}, fmt.Errorf("gen mesh mechleg: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mechleg": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mechleg",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cMin := mmlgCleanVec3(bMin)
	cMax := mmlgCleanVec3(bMax)
	rep := mmlgReport{
		Style:      opts.style,
		Side:       opts.side,
		Finish:     opts.finish,
		Width:      mmlgRound5(cMax[0] - cMin[0]),
		Depth:      mmlgRound5(cMax[2] - cMin[2]),
		Height:     mmlgRound5(cMax[1] - cMin[1]),
		Segments:   opts.segments,
		Armor:      opts.armor,
		Hydraulics: opts.hydraulics,
		Seed:       opts.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  cMin,
		BoundsMax:  cMax,
	}
	return built, rep, nil
}

func mmlgRound5(v float64) float64 {
	r := math.Round(v*1e5) / 1e5
	if r == 0 {
		return 0
	}
	return r
}

func mmlgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmlgRound5(v[0]), mmlgRound5(v[1]), mmlgRound5(v[2])}
}

func mmlgWriteGLB(outPath string, opts mmlgOptions) (mmlgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmlgReport{}, errors.New("gen mesh mechleg: output path is required")
	}

	built, rep, err := mmlgBuild(opts)
	if err != nil {
		return mmlgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmlgReport{}, fmt.Errorf("gen mesh mechleg: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmlgReport{}, fmt.Errorf("gen mesh mechleg: mkdir: %w", err)
	}
	if err := mmlgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmlgReport{}, fmt.Errorf("gen mesh mechleg: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmlgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshmechleg-*.tmp")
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
