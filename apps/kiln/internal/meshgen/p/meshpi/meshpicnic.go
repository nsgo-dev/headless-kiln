package meshpi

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
	mpcnDefaultPreset = "wood"
	mpcnDefaultScale  = 1.0
	mpcnDefaultSeed   = int64(1)
)

var MeshpicnicCommand = &clikit.Command{
	Name:    "meshpicnic",
	Summary: "Generate procedural park picnic table, patio umbrella table, concrete rest-stop table, octagon beer-garden bench, steel park table, and meadow blanket picnic setpiece GLBs",
	Define:  mpcnDefine,
}

type mpcnOptions struct {
	preset   string
	scale    float64
	umbrella bool
	basket   bool
	cloth    bool
	finish   string
	seed     int64
}

type mpcnReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Umbrella  bool       `json:"umbrella"`
	Basket    bool       `json:"basket"`
	Cloth     bool       `json:"cloth"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpcnResult struct {
	clikit.Result
	mpcnReport
}

func mpcnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		umbrella bool
		basket   bool
		cloth    bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpcnDefaultPreset, "picnic `style`: wood, umbrella, concrete, octagon, blanket, or steel")
	fs.Float64Var(&scale, "scale", mpcnDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&umbrella, "umbrella", false, "include tall octagonal patio sun umbrella (enabled by default for umbrella style)")
	fs.BoolVar(&basket, "basket", false, "include woven wicker picnic basket and tableware props (enabled by default for blanket style)")
	fs.BoolVar(&cloth, "cloth", false, "include draped red-and-white checkered picnic cloth")
	fs.StringVar(&finish, "finish", "", "surface `finish`: cedar, weathered, concrete, green, or painted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mpcnDefaultSeed, "deterministic PRNG `seed` for plank, umbrella, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh picnic takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh picnic needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "wood", "umbrella", "concrete", "octagon", "blanket", "steel":
		default:
			return clikit.Usagef("-style must be wood, umbrella, concrete, octagon, blanket, or steel, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mpcnDefaultFinish(preset)
		}
		switch finish {
		case "cedar", "weathered", "concrete", "green", "painted":
		default:
			return clikit.Usagef("-finish must be cedar, weathered, concrete, green, or painted, got %q", finish)
		}

		var umbrellaSet, basketSet, clothSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "umbrella":
				umbrellaSet = true
			case "basket":
				basketSet = true
			case "cloth":
				clothSet = true
			}
		})

		effUmbrella := umbrella
		if !umbrellaSet && preset == "umbrella" {
			effUmbrella = true
		}
		effBasket := basket
		if !basketSet && preset == "blanket" {
			effBasket = true
		}
		effCloth := cloth
		if !clothSet && preset == "blanket" {
			effCloth = true
		}

		opts := mpcnOptions{
			preset:   preset,
			scale:    scale,
			umbrella: effUmbrella,
			basket:   effBasket,
			cloth:    effCloth,
			finish:   finish,
			seed:     seed,
		}

		rep, err := mpcnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpcnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpicnic"},
			mpcnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, umbrella=%t, basket=%t, cloth=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Umbrella, rep.Basket, rep.Cloth, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mpcnDefaultFinish(preset string) string {
	switch preset {
	case "concrete":
		return "concrete"
	case "steel":
		return "green"
	default:
		return "cedar"
	}
}

// mpcnRNG is a deterministic splitmix64 PRNG so CPU output is identical across platforms.
type mpcnRNG struct {
	state uint64
}

func mpcnNewRNG(seed int64) *mpcnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpcnRNG{state: s}
}

func (r *mpcnRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpcnRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mpcnRNG) rangeFloat(minVal, maxVal float64) float64 {
	return minVal + (maxVal-minVal)*r.float64()
}

type mpcnVec3 struct {
	x, y, z float64
}

func mpcnSub(a, b mpcnVec3) mpcnVec3 {
	return mpcnVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mpcnAdd(a, b mpcnVec3) mpcnVec3 {
	return mpcnVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mpcnScale3(a mpcnVec3, s float64) mpcnVec3 {
	return mpcnVec3{a.x * s, a.y * s, a.z * s}
}

func mpcnCross(a, b mpcnVec3) mpcnVec3 {
	return mpcnVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mpcnNormalize(v mpcnVec3) mpcnVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return mpcnVec3{0, 1, 0}
	}
	return mpcnVec3{v.x / l, v.y / l, v.z / l}
}

func mpcnRotateY(v mpcnVec3, ang float64) mpcnVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mpcnVec3{
		x: v.x*c + v.z*s,
		y: v.y,
		z: -v.x*s + v.z*c,
	}
}

type mpcnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpcnSubmesh) addVertex(p, n mpcnVec3, u, v float64) uint32 {
	n = mpcnNormalize(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpcnSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuad emits a counter-clockwise quad (a, b, c, d) with normal n.
func (m *mpcnSubmesh) addQuad(a, b, c, d, n mpcnVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mpcnSubmesh) addTriFace(a, b, c mpcnVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := mpcnNormalize(mpcnCross(mpcnSub(b, a), mpcnSub(c, a)))
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v1)
	ic := m.addVertex(c, n, u2, v2)
	m.addTri(ia, ib, ic)
}

func (m *mpcnSubmesh) addQuadAuto(a, b, c, d mpcnVec3, u0, v0, u1, v1 float64) {
	n := mpcnNormalize(mpcnCross(mpcnSub(b, a), mpcnSub(c, a)))
	m.addQuad(a, b, c, d, n, u0, v0, u1, v1)
}

// addBox appends an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (m *mpcnSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	// +Y top
	m.addQuad(
		mpcnVec3{x0, y1, z1}, mpcnVec3{x1, y1, z1}, mpcnVec3{x1, y1, z0}, mpcnVec3{x0, y1, z0},
		mpcnVec3{0, 1, 0}, 0, 0, dx, dz,
	)
	// -Y bottom
	m.addQuad(
		mpcnVec3{x0, y0, z0}, mpcnVec3{x1, y0, z0}, mpcnVec3{x1, y0, z1}, mpcnVec3{x0, y0, z1},
		mpcnVec3{0, -1, 0}, 0, 0, dx, dz,
	)
	// +Z front
	m.addQuad(
		mpcnVec3{x0, y0, z1}, mpcnVec3{x1, y0, z1}, mpcnVec3{x1, y1, z1}, mpcnVec3{x0, y1, z1},
		mpcnVec3{0, 0, 1}, 0, 0, dx, dy,
	)
	// -Z back
	m.addQuad(
		mpcnVec3{x1, y0, z0}, mpcnVec3{x0, y0, z0}, mpcnVec3{x0, y1, z0}, mpcnVec3{x1, y1, z0},
		mpcnVec3{0, 0, -1}, 0, 0, dx, dy,
	)
	// +X right
	m.addQuad(
		mpcnVec3{x1, y0, z1}, mpcnVec3{x1, y0, z0}, mpcnVec3{x1, y1, z0}, mpcnVec3{x1, y1, z1},
		mpcnVec3{1, 0, 0}, 0, 0, dz, dy,
	)
	// -X left
	m.addQuad(
		mpcnVec3{x0, y0, z0}, mpcnVec3{x0, y0, z1}, mpcnVec3{x0, y1, z1}, mpcnVec3{x0, y1, z0},
		mpcnVec3{-1, 0, 0}, 0, 0, dz, dy,
	)
}

// addRotatedBox appends a box of size (sx, sy, sz) centered at (cx, cy, cz) rotated around Y by yaw.
func (m *mpcnSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8]mpcnVec3{
		{-hx, -hy, -hz}, // 0
		{hx, -hy, -hz},  // 1
		{hx, -hy, hz},   // 2
		{-hx, -hy, hz},  // 3
		{-hx, hy, -hz},  // 4
		{hx, hy, -hz},   // 5
		{hx, hy, hz},    // 6
		{-hx, hy, hz},   // 7
	}
	var w [8]mpcnVec3
	for i, p := range local {
		r := mpcnRotateY(p, yaw)
		w[i] = mpcnVec3{r.x + cx, r.y + cy, r.z + cz}
	}
	m.addQuadAuto(w[7], w[6], w[5], w[4], 0, 0, sx, sz) // +Y
	m.addQuadAuto(w[0], w[1], w[2], w[3], 0, 0, sx, sz) // -Y
	m.addQuadAuto(w[3], w[2], w[6], w[7], 0, 0, sx, sy) // +Z
	m.addQuadAuto(w[1], w[0], w[4], w[5], 0, 0, sx, sy) // -Z
	m.addQuadAuto(w[2], w[1], w[5], w[6], 0, 0, sz, sy) // +X
	m.addQuadAuto(w[0], w[3], w[7], w[4], 0, 0, sz, sy) // -X
}

// addBeam appends a rectangular prism strut connecting p0 to p1 with cross-section (width x thickness).
func (m *mpcnSubmesh) addBeam(p0, p1 mpcnVec3, width, thickness float64) {
	dir := mpcnSub(p1, p0)
	length := math.Sqrt(dir.x*dir.x + dir.y*dir.y + dir.z*dir.z)
	if length < 1e-6 {
		return
	}
	fwd := mpcnScale3(dir, 1.0/length)
	ref := mpcnVec3{0, 1, 0}
	if math.Abs(fwd.y) > 0.92 {
		ref = mpcnVec3{1, 0, 0}
	}
	side := mpcnNormalize(mpcnCross(ref, fwd))
	up := mpcnNormalize(mpcnCross(fwd, side))

	sw := mpcnScale3(side, width*0.5)
	tu := mpcnScale3(up, thickness*0.5)

	c0 := [4]mpcnVec3{
		mpcnAdd(mpcnSub(p0, sw), mpcnScale3(tu, -1)),
		mpcnAdd(mpcnAdd(p0, sw), mpcnScale3(tu, -1)),
		mpcnAdd(mpcnAdd(p0, sw), tu),
		mpcnAdd(mpcnSub(p0, sw), tu),
	}
	c1 := [4]mpcnVec3{
		mpcnAdd(mpcnSub(p1, sw), mpcnScale3(tu, -1)),
		mpcnAdd(mpcnAdd(p1, sw), mpcnScale3(tu, -1)),
		mpcnAdd(mpcnAdd(p1, sw), tu),
		mpcnAdd(mpcnSub(p1, sw), tu),
	}
	// 4 sides
	m.addQuadAuto(c0[0], c0[1], c1[1], c1[0], 0, 0, width, length)
	m.addQuadAuto(c0[1], c0[2], c1[2], c1[1], 0, 0, thickness, length)
	m.addQuadAuto(c0[2], c0[3], c1[3], c1[2], 0, 0, width, length)
	m.addQuadAuto(c0[3], c0[0], c1[0], c1[3], 0, 0, thickness, length)
	// Caps
	m.addQuadAuto(c0[3], c0[2], c0[1], c0[0], 0, 0, width, thickness)
	m.addQuadAuto(c1[0], c1[1], c1[2], c1[3], 0, 0, width, thickness)
}

// addFlatGroundedLeg adds a rectangular leg sloping in the YZ plane from (x, y0, z0) to (x, y1, z1)
// with horizontal cut faces at y0 and y1 so the foot rests flat on the ground.
func (m *mpcnSubmesh) addFlatGroundedLeg(x, widthX, thickZ, y0, z0, y1, z1 float64) {
	x0, x1 := x-widthX*0.5, x+widthX*0.5
	hz := thickZ * 0.5
	b := [4]mpcnVec3{
		{x0, y0, z0 - hz},
		{x1, y0, z0 - hz},
		{x1, y0, z0 + hz},
		{x0, y0, z0 + hz},
	}
	t := [4]mpcnVec3{
		{x0, y1, z1 - hz},
		{x1, y1, z1 - hz},
		{x1, y1, z1 + hz},
		{x0, y1, z1 + hz},
	}
	m.addQuadAuto(b[3], b[2], t[2], t[3], 0, 0, widthX, y1-y0)
	m.addQuadAuto(b[1], b[0], t[0], t[1], 0, 0, widthX, y1-y0)
	m.addQuadAuto(b[2], b[1], t[1], t[2], 0, 0, thickZ, y1-y0)
	m.addQuadAuto(b[0], b[3], t[3], t[0], 0, 0, thickZ, y1-y0)
	m.addQuadAuto(t[3], t[2], t[1], t[0], 0, 0, widthX, thickZ)
	m.addQuadAuto(b[0], b[1], b[2], b[3], 0, 0, widthX, thickZ)
}

// addCylinder appends a vertical cylinder/frustum along Y from y0 to y1 centered at (cx, cz).
func (m *mpcnSubmesh) addCylinder(cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	ring0 := make([]mpcnVec3, segs)
	ring1 := make([]mpcnVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = mpcnVec3{cx + r0*ca, y0, cz + r0*sa}
		ring1[i] = mpcnVec3{cx + r1*ca, y1, cz + r1*sa}
	}
	h := y1 - y0
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuadAuto(ring0[j], ring0[i], ring1[i], ring1[j], u0, 0, u1, h)
	}
	if capBot && r0 > 1e-6 {
		center := mpcnVec3{cx, y0, cz}
		ic := m.addVertex(center, mpcnVec3{0, -1, 0}, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			ia := m.addVertex(ring0[i], mpcnVec3{0, -1, 0}, 0.5+0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))
			ib := m.addVertex(ring0[j], mpcnVec3{0, -1, 0}, 0.5+0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))
			m.addTri(ic, ia, ib)
		}
	}
	if capTop && r1 > 1e-6 {
		center := mpcnVec3{cx, y1, cz}
		ic := m.addVertex(center, mpcnVec3{0, 1, 0}, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			ia := m.addVertex(ring1[i], mpcnVec3{0, 1, 0}, 0.5+0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))
			ib := m.addVertex(ring1[j], mpcnVec3{0, 1, 0}, 0.5+0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))
			m.addTri(ic, ib, ia)
		}
	}
}

// addTube connects p0 to p1 with a cylindrical tube of radius r.
func (m *mpcnSubmesh) addTube(p0, p1 mpcnVec3, r float64, segs int) {
	dir := mpcnSub(p1, p0)
	length := math.Sqrt(dir.x*dir.x + dir.y*dir.y + dir.z*dir.z)
	if length < 1e-6 {
		return
	}
	fwd := mpcnScale3(dir, 1.0/length)
	ref := mpcnVec3{0, 1, 0}
	if math.Abs(fwd.y) > 0.92 {
		ref = mpcnVec3{1, 0, 0}
	}
	uAxis := mpcnNormalize(mpcnCross(ref, fwd))
	vAxis := mpcnNormalize(mpcnCross(fwd, uAxis))

	ring0 := make([]mpcnVec3, segs)
	ring1 := make([]mpcnVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		off := mpcnAdd(mpcnScale3(uAxis, r*math.Cos(ang)), mpcnScale3(vAxis, r*math.Sin(ang)))
		ring0[i] = mpcnAdd(p0, off)
		ring1[i] = mpcnAdd(p1, off)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		m.addQuadAuto(ring0[i], ring0[j], ring1[j], ring1[i], float64(i)/float64(segs), 0, float64(i+1)/float64(segs), length)
	}
	// End caps
	ic0 := m.addVertex(p0, mpcnScale3(fwd, -1), 0.5, 0.5)
	ic1 := m.addVertex(p1, fwd, 0.5, 0.5)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		ia0 := m.addVertex(ring0[i], mpcnScale3(fwd, -1), 0, 0)
		ib0 := m.addVertex(ring0[j], mpcnScale3(fwd, -1), 1, 0)
		m.addTri(ic0, ib0, ia0)
		ia1 := m.addVertex(ring1[i], fwd, 0, 0)
		ib1 := m.addVertex(ring1[j], fwd, 1, 0)
		m.addTri(ic1, ia1, ib1)
	}
}

// addSphere appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mpcnSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 4 {
		segs = 4
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mpcnVec3{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			n := mpcnVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)}
			grid[r][s] = m.addVertex(p, n, float64(s)/float64(segs), float64(r)/float64(rings))
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r != 0 {
				m.addTri(a, d, b)
			}
			if r != rings-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

type mpcnParts struct {
	primary    mpcnSubmesh
	frame      mpcnSubmesh
	hardware   mpcnSubmesh
	clothRed   mpcnSubmesh
	clothWhite mpcnSubmesh
	wicker     mpcnSubmesh
	canopy     mpcnSubmesh
	glass      mpcnSubmesh
	accent     mpcnSubmesh
}

func (p *mpcnParts) all() []*mpcnSubmesh {
	return []*mpcnSubmesh{
		&p.primary,
		&p.frame,
		&p.hardware,
		&p.clothRed,
		&p.clothWhite,
		&p.wicker,
		&p.canopy,
		&p.glass,
		&p.accent,
	}
}

type mpcnMaterialDef struct {
	sub *mpcnSubmesh
	mat scenemodel.Material
}

func mpcnFinishPalette(finish, preset string) (primary, frame, canopy scenemodel.Material) {
	switch finish {
	case "weathered":
		primary = mpcnMat(0.52, 0.49, 0.45, 0.85, 0.0)
		frame = mpcnMat(0.42, 0.40, 0.36, 0.88, 0.0)
		canopy = mpcnMat(0.28, 0.42, 0.48, 0.82, 0.0)
	case "concrete":
		primary = mpcnMat(0.65, 0.64, 0.62, 0.88, 0.0)
		frame = mpcnMat(0.55, 0.54, 0.52, 0.90, 0.0)
		canopy = mpcnMat(0.22, 0.40, 0.52, 0.80, 0.0)
	case "green":
		primary = mpcnMat(0.18, 0.36, 0.24, 0.42, 0.14)
		frame = mpcnMat(0.14, 0.28, 0.19, 0.48, 0.12)
		canopy = mpcnMat(0.17, 0.37, 0.26, 0.82, 0.0)
	case "painted":
		primary = mpcnMat(0.30, 0.42, 0.48, 0.50, 0.05)
		frame = mpcnMat(0.24, 0.33, 0.39, 0.56, 0.05)
		canopy = mpcnMat(0.76, 0.30, 0.22, 0.82, 0.0)
	default: // cedar
		primary = mpcnMat(0.61, 0.39, 0.24, 0.72, 0.0)
		frame = mpcnMat(0.49, 0.30, 0.18, 0.78, 0.0)
		canopy = mpcnMat(0.78, 0.30, 0.20, 0.82, 0.0)
	}
	if preset == "steel" {
		// Galvanized tubular J-frame legs on steel park tables.
		frame = mpcnMat(0.62, 0.65, 0.68, 0.34, 0.78)
	}
	return primary, frame, canopy
}

func mpcnMat(r, g, b, roughness, metallic float32) scenemodel.Material {
	return scenemodel.Material{
		BaseColor: math3d.Vec4{X: r, Y: g, Z: b, W: 1.0},
		Roughness: roughness,
		Metallic:  metallic,
	}
}

func mpcnBuild(opts mpcnOptions) (*scenemodel.Built, mpcnReport, error) {
	rng := mpcnNewRNG(opts.seed)
	var parts mpcnParts

	var tableTopY, tableLenX, tableWidZ float64
	isOctagon := false

	switch opts.preset {
	case "wood", "umbrella":
		tableTopY, tableLenX, tableWidZ = mpcnBuildWoodTable(&parts, rng, opts.umbrella)
	case "concrete":
		tableTopY, tableLenX, tableWidZ = mpcnBuildConcreteTable(&parts, rng)
	case "octagon":
		tableTopY = mpcnBuildOctagonTable(&parts, rng)
		isOctagon = true
	case "steel":
		tableTopY, tableLenX, tableWidZ = mpcnBuildSteelTable(&parts, rng)
	case "blanket":
		mpcnBuildBlanket(&parts, rng)
		if opts.basket {
			mpcnBuildPicnicProps(&parts, rng, 0.0, 0.012, 0.0, true)
		}
		if opts.umbrella {
			mpcnBuildUmbrella(&parts, rng, -1.16, -0.72, 0.0, false)
		}
	default:
		return nil, mpcnReport{}, fmt.Errorf("gen mesh picnic: unknown style %q", opts.preset)
	}

	if opts.preset != "blanket" {
		propSurfaceY := tableTopY
		if opts.cloth {
			if isOctagon {
				mpcnBuildOctagonCloth(&parts, tableTopY)
			} else {
				mpcnBuildTableCloth(&parts, tableLenX, tableWidZ, tableTopY)
			}
			propSurfaceY = tableTopY + 0.008
		}
		if opts.umbrella {
			mpcnBuildUmbrella(&parts, rng, 0.0, 0.0, tableTopY, true)
		}
		if opts.basket {
			offX := 0.36
			if isOctagon {
				offX = 0.28
			}
			if !opts.umbrella {
				offX = 0.14
			}
			mpcnBuildPicnicProps(&parts, rng, offX, propSurfaceY, 0.02, false)
		}
	}

	// Apply uniform scale and ground cleanly at Y=0.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	for _, sub := range parts.all() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * opts.scale)
			sub.positions[i].Y = float32(float64(sub.positions[i].Y) * opts.scale)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * opts.scale)
			if y := float64(sub.positions[i].Y); y < bMin[1] {
				bMin[1] = y
			}
		}
	}
	if !math.IsInf(bMin[1], 1) && math.Abs(bMin[1]) > 0 {
		shiftY := float32(-bMin[1])
		for _, sub := range parts.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	primaryMat, frameMat, canopyMat := mpcnFinishPalette(opts.finish, opts.preset)
	matDefs := []mpcnMaterialDef{
		{sub: &parts.primary, mat: primaryMat},
		{sub: &parts.frame, mat: frameMat},
		{sub: &parts.hardware, mat: mpcnMat(0.71, 0.74, 0.77, 0.28, 0.82)},
		{sub: &parts.clothRed, mat: mpcnMat(0.72, 0.16, 0.18, 0.86, 0.0)},
		{sub: &parts.clothWhite, mat: mpcnMat(0.93, 0.90, 0.85, 0.84, 0.0)},
		{sub: &parts.wicker, mat: mpcnMat(0.71, 0.52, 0.27, 0.78, 0.0)},
		{sub: &parts.canopy, mat: canopyMat},
		{sub: &parts.glass, mat: mpcnMat(0.14, 0.30, 0.19, 0.14, 0.05)},
		{sub: &parts.accent, mat: mpcnMat(0.83, 0.35, 0.22, 0.35, 0.05)},
	}

	builtParts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(builtParts))
		builtParts = append(builtParts, scenemodel.Part{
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
	node := scene3d.NewNode("picnic")
	if err := root.AddChild(node); err != nil {
		return nil, mpcnReport{}, fmt.Errorf("gen mesh picnic: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"picnic": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "picnic",
			Parts:  builtParts,
		}},
		Meshes:    len(builtParts),
		Materials: len(builtParts),
	}

	totalVerts := 0
	totalTris := 0
	boundsMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range builtParts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < boundsMin[0] {
				boundsMin[0] = x
			}
			if y < boundsMin[1] {
				boundsMin[1] = y
			}
			if z < boundsMin[2] {
				boundsMin[2] = z
			}
			if x > boundsMax[0] {
				boundsMax[0] = x
			}
			if y > boundsMax[1] {
				boundsMax[1] = y
			}
			if z > boundsMax[2] {
				boundsMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		boundsMin = [3]float64{}
		boundsMax = [3]float64{}
	}

	rep := mpcnReport{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Umbrella:  opts.umbrella,
		Basket:    opts.basket,
		Cloth:     opts.cloth,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(builtParts),
		BoundsMin: mpcnCleanVec3(boundsMin),
		BoundsMax: mpcnCleanVec3(boundsMax),
	}
	return built, rep, nil
}

func mpcnWriteGLB(outPath string, opts mpcnOptions) (mpcnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpcnReport{}, errors.New("gen mesh picnic: output path is required")
	}
	built, rep, err := mpcnBuild(opts)
	if err != nil {
		return mpcnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpcnReport{}, fmt.Errorf("gen mesh picnic: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpcnReport{}, fmt.Errorf("gen mesh picnic: mkdir: %w", err)
	}
	if err := mpcnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpcnReport{}, fmt.Errorf("gen mesh picnic: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mpcnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpicnic-*.tmp")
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

func mpcnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// mpcnBuildWoodTable builds a classic A-frame bolted wooden park picnic table.
func mpcnBuildWoodTable(parts *mpcnParts, rng *mpcnRNG, withGrommet bool) (topY, lenX, widZ float64) {
	lenX = 1.84
	plankThick := 0.042
	topY = 0.74
	topBotY := topY - plankThick
	plankCount := 5
	plankW := 0.140
	plankGap := 0.015
	widZ = float64(plankCount)*plankW + float64(plankCount-1)*plankGap

	// 5 slatted tabletop planks.
	zStart := -widZ * 0.5
	for i := 0; i < plankCount; i++ {
		z0 := zStart + float64(i)*(plankW+plankGap)
		z1 := z0 + plankW
		jitter := rng.rangeFloat(-0.0012, 0.0012)
		parts.primary.addBox(-lenX*0.5, topBotY+jitter, z0, lenX*0.5, topY+jitter, z1)
	}

	// Underside tabletop cleats and longitudinal spine.
	legXs := []float64{-0.58, 0.58}
	cleatH := 0.052
	cleatW := 0.048
	for _, lx := range legXs {
		parts.frame.addBox(lx-cleatW*0.5, topBotY-cleatH, -widZ*0.47, lx+cleatW*0.5, topBotY, widZ*0.47)
	}
	parts.frame.addBox(-0.56, topBotY-cleatH*0.85, -0.025, 0.56, topBotY, 0.025)

	// Twin A-frame legs, bench crossbars, diagonal underside braces, and bolts.
	benchSupportTopY := 0.405
	benchSupportBotY := 0.345
	benchSpanZ := 0.73
	for _, lx := range legXs {
		// Left and right sloped A-frame legs resting flat on Y=0.
		parts.frame.addFlatGroundedLeg(lx, 0.048, 0.095, 0.0, -0.64, topBotY, -0.25)
		parts.frame.addFlatGroundedLeg(lx, 0.048, 0.095, 0.0, 0.64, topBotY, 0.25)
		// Horizontal bench crossbar tying the two A-frame legs together.
		parts.frame.addBox(lx-0.056, benchSupportBotY, -benchSpanZ, lx-0.024, benchSupportTopY, benchSpanZ)
		// Diagonal underside brace from crossbar center up to tabletop spine.
		spineX := 0.06
		if lx < 0 {
			spineX = -0.06
		}
		parts.frame.addBeam(
			mpcnVec3{lx, benchSupportBotY + 0.03, 0},
			mpcnVec3{spineX, topBotY - 0.02, 0},
			0.042, 0.042,
		)
		// Galvanized carriage bolts at leg-to-crossbar and leg-to-cleat joints.
		for _, bz := range []float64{-0.46, 0.46} {
			parts.hardware.addCylinder(lx-0.064, bz, benchSupportBotY+0.02, benchSupportTopY-0.02, 0.011, 0.011, 8, true, true)
			parts.hardware.addBox(lx-0.066, benchSupportBotY+0.022, bz-0.012, lx+0.034, benchSupportBotY+0.040, bz+0.012)
		}
		for _, bz := range []float64{-0.27, 0.27} {
			parts.hardware.addBox(lx-0.036, topBotY-0.036, bz-0.011, lx+0.036, topBotY-0.018, bz+0.011)
		}
	}

	// Twin integrated side benches (2 planks per bench).
	benchPlankW := 0.135
	benchGap := 0.015
	benchTopY := benchSupportTopY + plankThick
	for _, side := range []float64{-1.0, 1.0} {
		centerZ := side * 0.59
		for p := 0; p < 2; p++ {
			off := (float64(p) - 0.5) * (benchPlankW + benchGap)
			z0 := centerZ + off - benchPlankW*0.5
			z1 := z0 + benchPlankW
			jitter := rng.rangeFloat(-0.001, 0.001)
			parts.primary.addBox(-lenX*0.5, benchSupportTopY+jitter, z0, lenX*0.5, benchTopY+jitter, z1)
		}
	}

	// Optional umbrella center grommet collar on tabletop.
	if withGrommet {
		parts.hardware.addCylinder(0, 0, topBotY-0.004, topY+0.006, 0.042, 0.042, 12, true, true)
	}
	return topY, lenX, widZ
}

// mpcnBuildConcreteTable builds a heavy public rest-stop poured-concrete picnic table.
func mpcnBuildConcreteTable(parts *mpcnParts, rng *mpcnRNG) (topY, lenX, widZ float64) {
	lenX = 2.00
	widZ = 0.86
	topY = 0.76
	slabThick := 0.095
	chamfer := 0.018

	// Chamfered poured-concrete tabletop slab (lower core + beveled upper cap).
	parts.primary.addBox(-lenX*0.5, topY-slabThick, -widZ*0.5, lenX*0.5, topY-chamfer, widZ*0.5)
	parts.primary.addBox(-lenX*0.5+chamfer, topY-chamfer, -widZ*0.5+chamfer, lenX*0.5-chamfer, topY, widZ*0.5-chamfer)
	// Beveled perimeter strips connecting core to top cap.
	x0, x1 := -lenX*0.5, lenX*0.5
	z0, z1 := -widZ*0.5, widZ*0.5
	y0, y1 := topY-chamfer, topY
	parts.primary.addQuadAuto(mpcnVec3{x0, y0, z1}, mpcnVec3{x1, y0, z1}, mpcnVec3{x1 - chamfer, y1, z1 - chamfer}, mpcnVec3{x0 + chamfer, y1, z1 - chamfer}, 0, 0, lenX, chamfer)
	parts.primary.addQuadAuto(mpcnVec3{x1, y0, z0}, mpcnVec3{x0, y0, z0}, mpcnVec3{x0 + chamfer, y1, z0 + chamfer}, mpcnVec3{x1 - chamfer, y1, z0 + chamfer}, 0, 0, lenX, chamfer)
	parts.primary.addQuadAuto(mpcnVec3{x1, y0, z1}, mpcnVec3{x1, y0, z0}, mpcnVec3{x1 - chamfer, y1, z0 + chamfer}, mpcnVec3{x1 - chamfer, y1, z1 - chamfer}, 0, 0, widZ, chamfer)
	parts.primary.addQuadAuto(mpcnVec3{x0, y0, z0}, mpcnVec3{x0, y0, z1}, mpcnVec3{x0 + chamfer, y1, z1 - chamfer}, mpcnVec3{x0 + chamfer, y1, z0 + chamfer}, 0, 0, widZ, chamfer)

	// Twin monolithic concrete pedestals with stepped bench arms.
	pedXs := []float64{-0.56, 0.56}
	pedW := 0.14
	benchBotY := 0.365
	benchTopY := 0.45
	benchW := 0.32
	for _, px := range pedXs {
		// Ground footing beam spanning across benches.
		parts.frame.addBox(px-pedW*0.5, 0.0, -0.74, px+pedW*0.5, 0.14, 0.74)
		// Central upright column rising to tabletop underside.
		parts.frame.addBox(px-pedW*0.5, 0.14, -0.34, px+pedW*0.5, topY-slabThick, 0.34)
		// Twin cantilevered bench support piers.
		parts.frame.addBox(px-pedW*0.5, 0.14, -0.72, px+pedW*0.5, benchBotY, -0.46)
		parts.frame.addBox(px-pedW*0.5, 0.14, 0.46, px+pedW*0.5, benchBotY, 0.72)
		// Galvanized steel anchor plates bolted under tabletop & benches.
		parts.hardware.addBox(px-pedW*0.56, topY-slabThick-0.02, -0.36, px+pedW*0.56, topY-slabThick, 0.36)
		parts.hardware.addBox(px-pedW*0.56, benchBotY-0.016, -0.73, px+pedW*0.56, benchBotY, -0.45)
		parts.hardware.addBox(px-pedW*0.56, benchBotY-0.016, 0.45, px+pedW*0.56, benchBotY, 0.73)
	}
	// Longitudinal concrete tie-beam linking both pedestals near the ground.
	parts.frame.addBox(-0.50, 0.08, -0.075, 0.50, 0.21, 0.075)

	// Twin heavy poured-concrete bench slabs.
	for _, side := range []float64{-1.0, 1.0} {
		cz := side * 0.60
		jitter := rng.rangeFloat(-0.001, 0.001)
		parts.primary.addBox(-lenX*0.5, benchBotY+jitter, cz-benchW*0.5, lenX*0.5, benchTopY-0.012+jitter, cz+benchW*0.5)
		parts.primary.addBox(-lenX*0.5+0.012, benchTopY-0.012+jitter, cz-benchW*0.5+0.012, lenX*0.5-0.012, benchTopY+jitter, cz+benchW*0.5-0.012)
	}
	return topY, lenX, widZ
}

// mpcnBuildOctagonTable builds a large 4-bench octagonal beer-garden / campus quad wooden picnic table.
func mpcnBuildOctagonTable(parts *mpcnParts, rng *mpcnRNG) (topY float64) {
	topY = 0.75
	plankThick := 0.044
	topBotY := topY - plankThick
	outerR := 0.78

	// Octagonal tabletop built from 8 perimeter rim planks + slatted interior planks + central hub.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		midR := outerR * math.Cos(math.Pi/8.0)
		sideLen := 2.0 * outerR * math.Sin(math.Pi/8.0)
		cx := math.Sin(ang) * (midR - 0.065)
		cz := math.Cos(ang) * (midR - 0.065)
		jitter := rng.rangeFloat(-0.001, 0.001)
		parts.primary.addRotatedBox(cx, topBotY+plankThick*0.5+jitter, cz, sideLen*0.97, plankThick, 0.13, ang)
	}
	// Interior parallel cedar slats trimmed to fit inside the octagonal rim.
	slatW := 0.135
	slatGap := 0.014
	for i := -3; i <= 3; i++ {
		z := float64(i) * (slatW + slatGap)
		maxHalfX := math.Sqrt(math.Max(0.01, (outerR-0.13)*(outerR-0.13)-z*z))
		if maxHalfX < 0.08 {
			continue
		}
		jitter := rng.rangeFloat(-0.001, 0.001)
		parts.primary.addBox(-maxHalfX, topBotY+jitter, z-slatW*0.5, maxHalfX, topY+jitter, z+slatW*0.5)
	}

	// Underside octagonal frame ring and 4-way radial bench arms.
	benchBotY := 0.405
	parts.frame.addCylinder(0, 0, topBotY-0.065, topBotY, 0.20, 0.20, 8, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Radial bench support arm extending from center out to bench outer edge.
		parts.frame.addRotatedBox(0, benchBotY-0.032, 0, 2.42, 0.064, 0.068, ang)
		// Radial tabletop cleat underneath.
		parts.frame.addRotatedBox(0, topBotY-0.035, 0, 1.32, 0.056, 0.056, ang)

		// Angled leg pair supporting each radial arm from ground Y=0 up to tabletop cleat.
		for _, dir := range []float64{-1.0, 1.0} {
			pBot := mpcnVec3{dir * ca * 0.86, 0.025, dir * sa * 0.86}
			pTop := mpcnVec3{dir * ca * 0.34, topBotY - 0.02, dir * sa * 0.34}
			parts.frame.addBeam(pBot, pTop, 0.068, 0.068)
			// Flat ground foot block at Y=0.
			parts.frame.addRotatedBox(dir*ca*0.86, 0.022, dir*sa*0.86, 0.10, 0.044, 0.10, ang)
			// Diagonal knee brace from center column to radial bench arm.
			parts.frame.addBeam(
				mpcnVec3{dir * ca * 0.12, topBotY - 0.04, dir * sa * 0.12},
				mpcnVec3{dir * ca * 0.56, benchBotY - 0.03, dir * sa * 0.56},
				0.044, 0.044,
			)
			// Galvanized bolt head at leg-to-arm joint.
			parts.hardware.addCylinder(dir*ca*0.64, dir*sa*0.64, benchBotY-0.066, benchBotY+0.004, 0.012, 0.012, 8, true, true)
		}
	}

	// 4 integrated outer benches positioned at 0, 90, 180, 270 degrees.
	benchRadius := 1.08
	benchLen := 0.94
	benchPlankW := 0.135
	benchGap := 0.014
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		sa, ca := math.Sin(ang), math.Cos(ang)
		for p := 0; p < 2; p++ {
			r := benchRadius + (float64(p)-0.5)*(benchPlankW+benchGap)
			cx := sa * r
			cz := ca * r
			jitter := rng.rangeFloat(-0.001, 0.001)
			parts.primary.addRotatedBox(cx, benchBotY+plankThick*0.5+jitter, cz, benchLen, plankThick, benchPlankW, ang)
		}
	}

	return topY
}

// mpcnBuildSteelTable builds a modern thermoplastic-coated perforated metal park picnic table
// on galvanized tubular J-frame legs.
func mpcnBuildSteelTable(parts *mpcnParts, rng *mpcnRNG) (topY, lenX, widZ float64) {
	lenX = 1.88
	widZ = 0.78
	topY = 0.75
	deckThick := 0.018
	lipDrop := 0.046
	lipThick := 0.016

	// Rolled-edge coated steel tabletop deck with downturned perimeter lip.
	parts.primary.addBox(-lenX*0.5, topY-deckThick, -widZ*0.5, lenX*0.5, topY, widZ*0.5)
	// Perimeter downturned skirts.
	parts.primary.addBox(-lenX*0.5, topY-lipDrop, widZ*0.5-lipThick, lenX*0.5, topY-deckThick, widZ*0.5)
	parts.primary.addBox(-lenX*0.5, topY-lipDrop, -widZ*0.5, lenX*0.5, topY-deckThick, -widZ*0.5+lipThick)
	parts.primary.addBox(-lenX*0.5, topY-lipDrop, -widZ*0.5, -lenX*0.5+lipThick, topY-deckThick, widZ*0.5)
	parts.primary.addBox(lenX*0.5-lipThick, topY-lipDrop, -widZ*0.5, lenX*0.5, topY-deckThick, widZ*0.5)
	// Subtle embossed grid ribs on top to evoke perforated diamond-mesh coated steel.
	for i := -3; i <= 3; i++ {
		x := float64(i) * 0.24
		parts.primary.addBox(x-0.008, topY-lipDrop+0.006, -widZ*0.46, x+0.008, topY-deckThick, widZ*0.46)
	}

	// Twin coated steel rolled-edge benches.
	benchTopY := 0.45
	benchW := 0.30
	benchLipDrop := 0.038
	for _, side := range []float64{-1.0, 1.0} {
		cz := side * 0.61
		jitter := rng.rangeFloat(-0.0008, 0.0008)
		parts.primary.addBox(-lenX*0.5, benchTopY-deckThick+jitter, cz-benchW*0.5, lenX*0.5, benchTopY+jitter, cz+benchW*0.5)
		parts.primary.addBox(-lenX*0.5, benchTopY-benchLipDrop+jitter, cz+benchW*0.5-lipThick, lenX*0.5, benchTopY-deckThick+jitter, cz+benchW*0.5)
		parts.primary.addBox(-lenX*0.5, benchTopY-benchLipDrop+jitter, cz-benchW*0.5, lenX*0.5, benchTopY-deckThick+jitter, cz-benchW*0.5+lipThick)
		parts.primary.addBox(-lenX*0.5, benchTopY-benchLipDrop+jitter, cz-benchW*0.5, -lenX*0.5+lipThick, benchTopY-deckThick+jitter, cz+benchW*0.5)
		parts.primary.addBox(lenX*0.5-lipThick, benchTopY-benchLipDrop+jitter, cz-benchW*0.5, lenX*0.5, benchTopY-deckThick+jitter, cz+benchW*0.5)
	}

	// Galvanized tubular J-frame legs at X = ±0.62.
	tubeR := 0.024
	frameXs := []float64{-0.62, 0.62}
	for _, fx := range frameXs {
		// Ground-level sled rail resting on flat foot pads at Y=0.
		parts.frame.addTube(mpcnVec3{fx, tubeR, -0.58}, mpcnVec3{fx, tubeR, 0.58}, tubeR, 10)
		parts.hardware.addBox(fx-0.04, 0.0, -0.60, fx+0.04, 0.012, -0.50)
		parts.hardware.addBox(fx-0.04, 0.0, 0.50, fx+0.04, 0.012, 0.60)
		// Sweeping J-frame uprights rising from ground rail to tabletop underside.
		for _, side := range []float64{-1.0, 1.0} {
			// Lower riser to bench height.
			parts.frame.addTube(
				mpcnVec3{fx, tubeR, side * 0.44},
				mpcnVec3{fx, benchTopY - benchLipDrop, side * 0.36},
				tubeR, 10,
			)
			// Upper riser to tabletop.
			parts.frame.addTube(
				mpcnVec3{fx, benchTopY - benchLipDrop, side * 0.36},
				mpcnVec3{fx, topY - lipDrop, side * 0.24},
				tubeR, 10,
			)
			// Outward J-frame cantilever arm supporting the bench.
			parts.frame.addTube(
				mpcnVec3{fx, benchTopY - benchLipDrop, side * 0.36},
				mpcnVec3{fx, benchTopY - benchLipDrop, side * 0.64},
				tubeR, 10,
			)
			// Bench mounting bracket plate.
			parts.hardware.addBox(fx-0.04, benchTopY-benchLipDrop, side*0.61-0.12, fx+0.04, benchTopY-deckThick, side*0.61+0.12)
		}
		// Top cross-tube under tabletop.
		parts.frame.addTube(
			mpcnVec3{fx, topY - lipDrop, -0.32},
			mpcnVec3{fx, topY - lipDrop, 0.32},
			tubeR, 10,
		)
	}

	// Central galvanized diagonal X-brace torque tubes linking both J-frames.
	parts.hardware.addTube(mpcnVec3{-0.62, 0.16, 0.0}, mpcnVec3{0.0, topY - lipDrop, 0.0}, 0.016, 8)
	parts.hardware.addTube(mpcnVec3{0.62, 0.16, 0.0}, mpcnVec3{0.0, topY - lipDrop, 0.0}, 0.016, 8)
	parts.hardware.addTube(mpcnVec3{-0.62, 0.16, 0.0}, mpcnVec3{0.62, 0.16, 0.0}, 0.018, 8)

	return topY, lenX, widZ
}

// mpcnBuildBlanket builds a flat red-and-white checkered gingham picnic blanket on Y=0
// with subtle cloth undulation and hemmed fringe edges.
func mpcnBuildBlanket(parts *mpcnParts, rng *mpcnRNG) {
	lenX := 2.10
	widZ := 1.75
	nx, nz := 10, 8
	thick := 0.011
	dx := lenX / float64(nx)
	dz := widZ / float64(nz)
	phase := rng.rangeFloat(0, math.Pi*2)

	ripple := func(x, z float64) float64 {
		edgeDist := math.Min(lenX*0.5-math.Abs(x), widZ*0.5-math.Abs(z))
		edgeCurl := 0.0
		if edgeDist < 0.12 {
			t := (0.12 - edgeDist) / 0.12
			edgeCurl = 0.005 * t * t
		}
		wave := 0.003 * (math.Sin(x*4.2+phase)*math.Cos(z*3.6-phase) + 1.0)
		return wave + edgeCurl
	}

	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			x0 := -lenX*0.5 + float64(ix)*dx
			x1 := x0 + dx
			z0 := -widZ*0.5 + float64(iz)*dz
			z1 := z0 + dz

			h00 := ripple(x0, z0)
			h10 := ripple(x1, z0)
			h11 := ripple(x1, z1)
			h01 := ripple(x0, z1)

			target := &parts.clothRed
			if (ix+iz)%2 == 1 {
				target = &parts.clothWhite
			}

			// Top surface
			t00 := mpcnVec3{x0, thick + h00, z0}
			t10 := mpcnVec3{x1, thick + h10, z0}
			t11 := mpcnVec3{x1, thick + h11, z1}
			t01 := mpcnVec3{x0, thick + h01, z1}
			target.addQuadAuto(t01, t11, t10, t00, float64(ix)/float64(nx), float64(iz)/float64(nz), float64(ix+1)/float64(nx), float64(iz+1)/float64(nz))

			// Bottom surface resting on Y=0
			b00 := mpcnVec3{x0, 0.0, z0}
			b10 := mpcnVec3{x1, 0.0, z0}
			b11 := mpcnVec3{x1, 0.0, z1}
			b01 := mpcnVec3{x0, 0.0, z1}
			target.addQuad(b00, b10, b11, b01, mpcnVec3{0, -1, 0}, 0, 0, 1, 1)

			// Outer perimeter thickness hems
			if iz == 0 {
				target.addQuadAuto(b10, b00, t00, t10, 0, 0, dx, thick)
			}
			if iz == nz-1 {
				target.addQuadAuto(b01, b11, t11, t01, 0, 0, dx, thick)
			}
			if ix == 0 {
				target.addQuadAuto(b00, b01, t01, t00, 0, 0, dz, thick)
			}
			if ix == nx-1 {
				target.addQuadAuto(b11, b10, t10, t11, 0, 0, dz, thick)
			}
		}
	}
}

// mpcnBuildTableCloth drapes a red-and-white checkered gingham tablecloth over a rectangular tabletop.
func mpcnBuildTableCloth(parts *mpcnParts, lenX, widZ, topY float64) {
	clothLenX := lenX * 0.86
	clothWidZ := widZ + 0.02
	drop := 0.20
	liftY := topY + 0.005
	nx, nz := 8, 4
	dx := clothLenX / float64(nx)
	dz := clothWidZ / float64(nz)

	// Top checkered grid
	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			x0 := -clothLenX*0.5 + float64(ix)*dx
			x1 := x0 + dx
			z0 := -clothWidZ*0.5 + float64(iz)*dz
			z1 := z0 + dz
			target := &parts.clothRed
			if (ix+iz)%2 == 1 {
				target = &parts.clothWhite
			}
			target.addBox(x0, topY+0.001, z0, x1, liftY, z1)
		}
	}

	// Front (+Z) and back (-Z) hanging checkered skirts
	for ix := 0; ix < nx; ix++ {
		x0 := -clothLenX*0.5 + float64(ix)*dx
		x1 := x0 + dx
		for row := 0; row < 2; row++ {
			yTop := liftY - float64(row)*(drop*0.5)
			yBot := yTop - drop*0.5
			target := &parts.clothRed
			if (ix+row)%2 == 1 {
				target = &parts.clothWhite
			}
			target.addBox(x0, yBot, clothWidZ*0.5-0.005, x1, yTop, clothWidZ*0.5+0.005)
			target.addBox(x0, yBot, -clothWidZ*0.5-0.005, x1, yTop, -clothWidZ*0.5+0.005)
		}
	}
	// Left (-X) and right (+X) hanging checkered skirts
	for iz := 0; iz < nz; iz++ {
		z0 := -clothWidZ*0.5 + float64(iz)*dz
		z1 := z0 + dz
		for row := 0; row < 2; row++ {
			yTop := liftY - float64(row)*(drop*0.5)
			yBot := yTop - drop*0.5
			target := &parts.clothRed
			if (iz+row)%2 == 1 {
				target = &parts.clothWhite
			}
			target.addBox(clothLenX*0.5-0.005, yBot, z0, clothLenX*0.5+0.005, yTop, z1)
			target.addBox(-clothLenX*0.5-0.005, yBot, z0, -clothLenX*0.5+0.005, yTop, z1)
		}
	}
}

// mpcnBuildOctagonCloth drapes an alternating red-and-white checkered cloth over the octagonal table.
func mpcnBuildOctagonCloth(parts *mpcnParts, topY float64) {
	rOuter := 0.80
	drop := 0.19
	liftY := topY + 0.006
	for i := 0; i < 8; i++ {
		a0 := float64(i) * math.Pi / 4.0
		a1 := float64(i+1) * math.Pi / 4.0
		for ring := 0; ring < 2; ring++ {
			r0 := float64(ring) * rOuter * 0.5
			r1 := float64(ring+1) * rOuter * 0.5
			target := &parts.clothRed
			if (i+ring)%2 == 1 {
				target = &parts.clothWhite
			}
			p00 := mpcnVec3{r0 * math.Cos(a0), liftY, r0 * math.Sin(a0)}
			p10 := mpcnVec3{r1 * math.Cos(a0), liftY, r1 * math.Sin(a0)}
			p11 := mpcnVec3{r1 * math.Cos(a1), liftY, r1 * math.Sin(a1)}
			p01 := mpcnVec3{r0 * math.Cos(a1), liftY, r0 * math.Sin(a1)}
			if ring == 0 {
				target.addTriFace(mpcnVec3{0, liftY, 0}, p11, p10, 0.5, 0.5, 1, 0, 0, 1)
			} else {
				target.addQuadAuto(p00, p01, p11, p10, 0, 0, 1, 1)
			}
		}
		// Hanging skirt panel for each octagon edge
		target := &parts.clothRed
		if i%2 == 1 {
			target = &parts.clothWhite
		}
		t0 := mpcnVec3{rOuter * math.Cos(a0), liftY, rOuter * math.Sin(a0)}
		t1 := mpcnVec3{rOuter * math.Cos(a1), liftY, rOuter * math.Sin(a1)}
		b0 := mpcnVec3{rOuter * math.Cos(a0), liftY - drop, rOuter * math.Sin(a0)}
		b1 := mpcnVec3{rOuter * math.Cos(a1), liftY - drop, rOuter * math.Sin(a1)}
		target.addQuadAuto(b1, b0, t0, t1, 0, 0, 1, 1)
		target.addQuadAuto(b0, b1, t1, t0, 0, 0, 1, 1)
	}
}

// mpcnBuildUmbrella builds a tall octagonal canvas sun umbrella on a central pole with base,
// tilt knuckle, crank housing, 8 stretcher ribs, alternating canopy panels, valance skirt, and finial.
func mpcnBuildUmbrella(parts *mpcnParts, rng *mpcnRNG, cx, cz, tableY float64, throughTable bool) {
	// Weighted circular umbrella stand resting on Y=0.
	parts.hardware.addCylinder(cx, cz, 0.0, 0.045, 0.24, 0.21, 16, true, true)
	parts.hardware.addCylinder(cx, cz, 0.045, 0.22, 0.038, 0.032, 12, false, true)

	// Lower vertical pole up to tilt knuckle.
	knuckleY := 1.84
	if !throughTable {
		knuckleY = 1.66
	}
	parts.hardware.addCylinder(cx, cz, 0.045, knuckleY, 0.022, 0.022, 12, false, true)

	// Crank handle housing mounted on the pole.
	crankY := 1.24
	if !throughTable {
		crankY = 1.08
	}
	parts.hardware.addBox(cx+0.018, crankY-0.045, cz-0.024, cx+0.068, crankY+0.045, cz+0.024)
	parts.hardware.addTube(mpcnVec3{cx + 0.068, crankY, cz}, mpcnVec3{cx + 0.135, crankY - 0.04, cz}, 0.008, 6)

	// Tilt knuckle joint and upper tilted pole section.
	parts.hardware.addSphere(cx, knuckleY, cz, 0.032, 0.036, 0.032, 6, 10)
	tiltRad := rng.rangeFloat(0.05, 0.10) // ~3 to 6 degrees natural sun tilt
	tiltDir := rng.rangeFloat(0, math.Pi*2)
	tx, tz := math.Cos(tiltDir), math.Sin(tiltDir)
	upperLen := 0.58

	tiltPoint := func(localX, localY, localZ float64) mpcnVec3 {
		// Tilt local +Y toward (tx, tz) by tiltRad.
		st, ct := math.Sin(tiltRad), math.Cos(tiltRad)
		proj := localX*tx + localZ*tz
		perpX := localX - proj*tx
		perpZ := localZ - proj*tz
		newProj := proj*ct + localY*st
		newY := -proj*st + localY*ct
		return mpcnVec3{
			x: cx + perpX + newProj*tx,
			y: knuckleY + newY,
			z: cz + perpZ + newProj*tz,
		}
	}

	apex := tiltPoint(0, upperLen, 0)
	runner := tiltPoint(0, 0.10, 0)
	parts.hardware.addTube(mpcnVec3{cx, knuckleY, cz}, apex, 0.020, 10)
	// Decorative finial at canopy peak.
	finialTop := tiltPoint(0, upperLen+0.09, 0)
	parts.hardware.addTube(apex, finialTop, 0.018, 8)
	parts.hardware.addSphere(finialTop.x, finialTop.y, finialTop.z, 0.026, 0.026, 0.026, 6, 8)

	// 8-sided octagonal canvas canopy + stretcher ribs + hanging scalloped valance.
	canopyR := 1.26
	if !throughTable {
		canopyR = 1.12
	}
	rimLocalY := 0.18
	valanceDrop := 0.12
	rotOff := rng.rangeFloat(0, math.Pi/4)

	rimPts := make([]mpcnVec3, 8)
	valPts := make([]mpcnVec3, 8)
	for i := 0; i < 8; i++ {
		ang := rotOff + float64(i)*math.Pi/4.0
		lx := canopyR * math.Cos(ang)
		lz := canopyR * math.Sin(ang)
		rimPts[i] = tiltPoint(lx, rimLocalY, lz)
		valPts[i] = tiltPoint(lx*1.01, rimLocalY-valanceDrop, lz*1.01)
		// Radial metal stretcher rib from runner to canopy rim.
		parts.hardware.addTube(runner, rimPts[i], 0.009, 6)
	}

	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		target := &parts.canopy
		if i%2 == 1 {
			target = &parts.clothWhite
		}
		// Outer top slope and underside of each octagonal panel.
		target.addTriFace(apex, rimPts[j], rimPts[i], 0.5, 1.0, 1.0, 0.0, 0.0, 0.0)
		target.addTriFace(apex, rimPts[i], rimPts[j], 0.5, 1.0, 0.0, 0.0, 1.0, 0.0)
		// Hanging perimeter valance skirt (both sides).
		target.addQuadAuto(valPts[j], valPts[i], rimPts[i], rimPts[j], 0, 0, 1, 1)
		target.addQuadAuto(valPts[i], valPts[j], rimPts[j], rimPts[i], 0, 0, 1, 1)
	}

	// Small wind-vent cap near apex.
	ventR := 0.24
	ventTop := tiltPoint(0, upperLen+0.035, 0)
	for i := 0; i < 8; i++ {
		a0 := rotOff + float64(i)*math.Pi/4.0
		a1 := rotOff + float64(i+1)*math.Pi/4.0
		p0 := tiltPoint(ventR*math.Cos(a0), upperLen-0.06, ventR*math.Sin(a0))
		p1 := tiltPoint(ventR*math.Cos(a1), upperLen-0.06, ventR*math.Sin(a1))
		parts.canopy.addTriFace(ventTop, p1, p0, 0.5, 1, 1, 0, 0, 0)
	}
	_ = tableY
}

// mpcnBuildPicnicProps builds a woven wicker picnic basket, ceramic plates, emerald wine bottle,
// stemmed wine glasses, rustic baguette, and fruit resting cleanly on surfaceY.
func mpcnBuildPicnicProps(parts *mpcnParts, rng *mpcnRNG, originX, surfaceY, originZ float64, spreadOut bool) {
	yaw := rng.rangeFloat(-0.22, 0.22)
	bLen, bWid, bH := 0.44, 0.30, 0.22

	bx, bz := originX, originZ
	if spreadOut {
		bx = originX - 0.46
		bz = originZ - 0.34
	}

	// Woven wicker basket body with horizontal weave ribs.
	parts.wicker.addRotatedBox(bx, surfaceY+bH*0.5, bz, bLen, bH, bWid, yaw)
	for r := 0; r < 4; r++ {
		ry := surfaceY + 0.035 + float64(r)*0.052
		parts.wicker.addRotatedBox(bx, ry, bz, bLen+0.014, 0.018, bWid+0.014, yaw)
	}
	// Split double-hinged wicker lid.
	lidY := surfaceY + bH + 0.014
	offA := mpcnRotateY(mpcnVec3{-bLen * 0.255, 0, 0}, yaw)
	offB := mpcnRotateY(mpcnVec3{bLen * 0.255, 0, 0}, yaw)
	parts.wicker.addRotatedBox(bx+offA.x, lidY, bz+offA.z, bLen*0.49, 0.024, bWid+0.022, yaw)
	parts.wicker.addRotatedBox(bx+offB.x, lidY, bz+offB.z, bLen*0.49, 0.024, bWid+0.022, yaw)

	// Metal/leather lid clasp straps on front side.
	for _, sx := range []float64{-0.11, 0.11} {
		claspOff := mpcnRotateY(mpcnVec3{sx, 0, bWid*0.5 + 0.012}, yaw)
		parts.hardware.addRotatedBox(bx+claspOff.x, surfaceY+bH-0.01, bz+claspOff.z, 0.026, 0.058, 0.012, yaw)
	}

	// Arched woven carrying handle rising above the basket.
	handleSegs := 10
	handleSpan := bWid * 0.48
	handleHeight := 0.17
	var prev mpcnVec3
	for i := 0; i <= handleSegs; i++ {
		t := float64(i) / float64(handleSegs)
		ang := math.Pi * t
		local := mpcnVec3{0, handleHeight * math.Sin(ang), -handleSpan * math.Cos(ang)}
		rot := mpcnRotateY(local, yaw)
		cur := mpcnVec3{bx + rot.x, lidY + rot.y, bz + rot.z}
		if i > 0 {
			parts.wicker.addTube(prev, cur, 0.014, 6)
		}
		prev = cur
	}

	// Tableware placement offsets (wider spread on blanket, tighter on table).
	plate1X, plate1Z := bx+0.36, bz+0.12
	plate2X, plate2Z := bx+0.32, bz-0.16
	bottleX, bottleZ := bx+0.16, bz-0.22
	glass1X, glass1Z := bx+0.26, bz-0.02
	glass2X, glass2Z := bx+0.42, bz-0.05
	baguetteX, baguetteZ := bx+0.36, bz+0.12
	fruitBaseX, fruitBaseZ := bx-0.06, bz+0.24

	if spreadOut {
		plate1X, plate1Z = originX+0.28, originZ+0.24
		plate2X, plate2Z = originX+0.34, originZ-0.26
		bottleX, bottleZ = originX-0.04, originZ-0.10
		glass1X, glass1Z = originX+0.10, originZ+0.04
		glass2X, glass2Z = originX+0.12, originZ-0.22
		baguetteX, baguetteZ = originX+0.28, originZ+0.24
		fruitBaseX, fruitBaseZ = originX-0.18, originZ+0.28
	}

	// 2 ceramic picnic plates.
	for _, pt := range [][2]float64{{plate1X, plate1Z}, {plate2X, plate2Z}} {
		parts.clothWhite.addCylinder(pt[0], pt[1], surfaceY, surfaceY+0.012, 0.085, 0.115, 14, true, true)
		parts.clothWhite.addCylinder(pt[0], pt[1], surfaceY+0.012, surfaceY+0.018, 0.115, 0.118, 14, false, true)
	}

	// Emerald wine bottle (body, tapered shoulder, neck, lip ring).
	parts.glass.addCylinder(bottleX, bottleZ, surfaceY, surfaceY+0.17, 0.038, 0.038, 12, true, false)
	parts.glass.addCylinder(bottleX, bottleZ, surfaceY+0.17, surfaceY+0.23, 0.038, 0.015, 12, false, false)
	parts.glass.addCylinder(bottleX, bottleZ, surfaceY+0.23, surfaceY+0.30, 0.015, 0.014, 10, false, true)
	parts.hardware.addCylinder(bottleX, bottleZ, surfaceY+0.285, surfaceY+0.305, 0.016, 0.016, 10, false, true)

	// 2 stemmed wine glasses.
	for _, gp := range [][2]float64{{glass1X, glass1Z}, {glass2X, glass2Z}} {
		parts.hardware.addCylinder(gp[0], gp[1], surfaceY, surfaceY+0.008, 0.032, 0.024, 10, true, true)
		parts.hardware.addCylinder(gp[0], gp[1], surfaceY+0.008, surfaceY+0.075, 0.005, 0.005, 8, false, false)
		parts.glass.addCylinder(gp[0], gp[1], surfaceY+0.075, surfaceY+0.135, 0.016, 0.034, 10, true, true)
	}

	// Rustic baguette resting across the first plate.
	bagYaw := rng.rangeFloat(0.2, 0.7)
	bagStart := mpcnVec3{baguetteX - 0.14*math.Cos(bagYaw), surfaceY + 0.042, baguetteZ - 0.14*math.Sin(bagYaw)}
	bagEnd := mpcnVec3{baguetteX + 0.14*math.Cos(bagYaw), surfaceY + 0.042, baguetteZ + 0.14*math.Sin(bagYaw)}
	parts.wicker.addTube(bagStart, bagEnd, 0.028, 10)
	parts.wicker.addSphere(bagStart.x, bagStart.y, bagStart.z, 0.028, 0.026, 0.028, 5, 8)
	parts.wicker.addSphere(bagEnd.x, bagEnd.y, bagEnd.z, 0.028, 0.026, 0.028, 5, 8)

	// 3 pieces of fruit (apples/oranges) clustered cleanly on the surface.
	fruitOffsets := [][3]float64{
		{0.0, 0.0, 0.036},
		{0.078, 0.032, 0.034},
		{0.028, 0.076, 0.038},
	}
	for _, fo := range fruitOffsets {
		r := fo[2]
		fx, fz := fruitBaseX+fo[0], fruitBaseZ+fo[1]
		parts.accent.addSphere(fx, surfaceY+r*0.92, fz, r, r*0.92, r, 6, 10)
		parts.frame.addCylinder(fx, fz, surfaceY+r*1.75, surfaceY+r*2.10, 0.004, 0.003, 5, false, true)
	}
}
