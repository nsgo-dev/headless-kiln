package meshmi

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

var MeshmissiletruckCommand = &clikit.Command{
	Name:    "meshmissiletruck",
	Summary: "Generate procedural 8x8 mobile missile launcher truck GLBs (mlrs, sam, scifi)",
	Define:  mmstkDefine,
}

const (
	mmstkDefaultStyle  = "mlrs"
	mmstkDefaultWidth  = 3.0
	mmstkDefaultDepth  = 9.6
	mmstkDefaultHeight = 3.4
	mmstkDefaultElev   = 28.0
	mmstkDefaultSlew   = 0.0
	mmstkDefaultLit    = true
	mmstkDefaultSeed   = int64(42)

	mmstkMinElev = 0.0
	mmstkMaxElev = 75.0
	mmstkMinSlew = -90.0
	mmstkMaxSlew = 90.0

	// Reference design envelope (metres) used to scale the truck before elevation/slew.
	mmstkRefWidth  = 3.0
	mmstkRefDepth  = 9.6
	mmstkRefHeight = 3.4
)

type mmstkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Elev   float64
	Slew   float64
	Lit    bool
	Seed   int64
}

type mmstkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Elev      float64    `json:"elev"`
	Slew      float64    `json:"slew"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmstkResult struct {
	clikit.Result
	mmstkReport
}

func mmstkDefaultOptions() mmstkOptions {
	return mmstkOptions{
		Style:  mmstkDefaultStyle,
		Width:  mmstkDefaultWidth,
		Depth:  mmstkDefaultDepth,
		Height: mmstkDefaultHeight,
		Elev:   mmstkDefaultElev,
		Slew:   mmstkDefaultSlew,
		Lit:    mmstkDefaultLit,
		Seed:   mmstkDefaultSeed,
	}
}

func mmstkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mmstkDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		elev    float64
		slew    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "missile truck `style`: mlrs, sam, or scifi")
	fs.Float64Var(&width, "width", defaults.Width, "nominal chassis width in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "nominal chassis length in `metres` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "nominal stowed height in `metres` (> 0)")
	fs.Float64Var(&elev, "elev", defaults.Elev, "launcher pod elevation `angle` in degrees (0..75)")
	fs.Float64Var(&slew, "yaw", defaults.Slew, "launcher turntable yaw `angle` in degrees (-90..90)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "enable glowing headlights, warning beacons, and targeting LEDs")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for stowage and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh missiletruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh missiletruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "mlrs", "sam", "scifi":
		default:
			return clikit.Usagef("-style must be mlrs, sam, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < mmstkMinElev || elev > mmstkMaxElev {
			return clikit.Usagef("-elev must be in [%.0f, %.0f], got %v", mmstkMinElev, mmstkMaxElev, elev)
		}
		if math.IsNaN(slew) || math.IsInf(slew, 0) || slew < mmstkMinSlew || slew > mmstkMaxSlew {
			return clikit.Usagef("-yaw must be in [%.0f, %.0f], got %v", mmstkMinSlew, mmstkMaxSlew, slew)
		}

		opts := mmstkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Elev:   elev,
			Slew:   slew,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mmstkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmstkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshmissiletruck"},
			mmstkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, elev=%.1f, slew=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Elev, rep.Slew, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mmstkRNG is a deterministic SplitMix64 PRNG for repeatable stowage and detail variation.
type mmstkRNG struct {
	state uint64
}

func mmstkNewRNG(seed int64) *mmstkRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mmstkRNG{state: s}
}

func (r *mmstkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmstkRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mmstkRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mmstkVec3 struct {
	x, y, z float64
}

func mmstkV(x, y, z float64) mmstkVec3 { return mmstkVec3{x: x, y: y, z: z} }

func (v mmstkVec3) add(o mmstkVec3) mmstkVec3 { return mmstkVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mmstkVec3) sub(o mmstkVec3) mmstkVec3 { return mmstkVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mmstkVec3) scale(s float64) mmstkVec3 { return mmstkVec3{v.x * s, v.y * s, v.z * s} }
func (v mmstkVec3) dot(o mmstkVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mmstkVec3) cross(o mmstkVec3) mmstkVec3 {
	return mmstkVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mmstkVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mmstkVec3) norm() mmstkVec3 {
	l := v.length()
	if l < 1e-12 {
		return mmstkVec3{0, 1, 0}
	}
	return mmstkVec3{v.x / l, v.y / l, v.z / l}
}

// mmstkMat3 stores an orthonormal 3x3 basis as three columns (right, up, forward).
type mmstkMat3 struct {
	c0, c1, c2 mmstkVec3
}

func mmstkMatIdentity() mmstkMat3 {
	return mmstkMat3{
		c0: mmstkV(1, 0, 0),
		c1: mmstkV(0, 1, 0),
		c2: mmstkV(0, 0, 1),
	}
}

func mmstkMatRotX(rad float64) mmstkMat3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mmstkMat3{
		c0: mmstkV(1, 0, 0),
		c1: mmstkV(0, c, s),
		c2: mmstkV(0, -s, c),
	}
}

func mmstkMatRotY(rad float64) mmstkMat3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mmstkMat3{
		c0: mmstkV(c, 0, -s),
		c1: mmstkV(0, 1, 0),
		c2: mmstkV(s, 0, c),
	}
}

func mmstkMatRotZ(rad float64) mmstkMat3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mmstkMat3{
		c0: mmstkV(c, s, 0),
		c1: mmstkV(-s, c, 0),
		c2: mmstkV(0, 0, 1),
	}
}

func (m mmstkMat3) mulVec(v mmstkVec3) mmstkVec3 {
	return mmstkVec3{
		x: m.c0.x*v.x + m.c1.x*v.y + m.c2.x*v.z,
		y: m.c0.y*v.x + m.c1.y*v.y + m.c2.y*v.z,
		z: m.c0.z*v.x + m.c1.z*v.y + m.c2.z*v.z,
	}
}

func (m mmstkMat3) mul(o mmstkMat3) mmstkMat3 {
	return mmstkMat3{
		c0: m.mulVec(o.c0),
		c1: m.mulVec(o.c1),
		c2: m.mulVec(o.c2),
	}
}

func mmstkBasisFromY(up mmstkVec3) mmstkMat3 {
	y := up.norm()
	ref := mmstkV(0, 0, 1)
	if math.Abs(y.dot(ref)) > 0.95 {
		ref = mmstkV(1, 0, 0)
	}
	x := ref.cross(y).norm()
	z := x.cross(y).norm()
	return mmstkMat3{c0: x, c1: y, c2: z}
}

// mmstkMesh accumulates indexed triangle geometry for a single PBR material bucket.
type mmstkMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mmstkBuckets struct {
	armor       *mmstkMesh
	armorDark   *mmstkMesh
	launcher    *mmstkMesh
	missileBody *mmstkMesh
	warheadRed  *mmstkMesh
	chrome      *mmstkMesh
	rubber      *mmstkMesh
	glass       *mmstkMesh
	headlight   *mmstkMesh
	beacon      *mmstkMesh
	accent      *mmstkMesh
}

func mmstkNewBuckets() *mmstkBuckets {
	return &mmstkBuckets{
		armor:       &mmstkMesh{},
		armorDark:   &mmstkMesh{},
		launcher:    &mmstkMesh{},
		missileBody: &mmstkMesh{},
		warheadRed:  &mmstkMesh{},
		chrome:      &mmstkMesh{},
		rubber:      &mmstkMesh{},
		glass:       &mmstkMesh{},
		headlight:   &mmstkMesh{},
		beacon:      &mmstkMesh{},
		accent:      &mmstkMesh{},
	}
}

func (b *mmstkBuckets) all() []*mmstkMesh {
	return []*mmstkMesh{
		b.armor, b.armorDark, b.launcher, b.missileBody, b.warheadRed,
		b.chrome, b.rubber, b.glass, b.headlight, b.beacon, b.accent,
	}
}

func (m *mmstkMesh) addVert(p, n mmstkVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmstkMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmstkMesh) addQuad(p0, p1, p2, p3, n mmstkVec3, u0, v0, u1, v1 float64) {
	i0 := m.addVert(p0, n, u0, v0)
	i1 := m.addVert(p1, n, u1, v0)
	i2 := m.addVert(p2, n, u1, v1)
	i3 := m.addVert(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

// mmstkAddQuadAuto adds a quad computing its geometric outward normal from (p1-p0) x (p2-p0).
func (m *mmstkMesh) addQuadAuto(p0, p1, p2, p3 mmstkVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	m.addQuad(p0, p1, p2, p3, n, u0, v0, u1, v1)
}

// mmstkAddBox adds an oriented rectangular box centered at center with full extents (wx, wy, wz).
func mmstkAddBox(m *mmstkMesh, center mmstkVec3, rot mmstkMat3, wx, wy, wz float64) {
	hx, hy, hz := wx*0.5, wy*0.5, wz*0.5
	pt := func(lx, ly, lz float64) mmstkVec3 {
		return center.add(rot.mulVec(mmstkV(lx, ly, lz)))
	}
	dir := func(lx, ly, lz float64) mmstkVec3 {
		return rot.mulVec(mmstkV(lx, ly, lz)).norm()
	}

	// +Z front
	m.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), dir(0, 0, 1), 0, 0, wx, wy)
	// -Z back
	m.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), dir(0, 0, -1), 0, 0, wx, wy)
	// +X right
	m.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), dir(1, 0, 0), 0, 0, wz, wy)
	// -X left
	m.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), dir(-1, 0, 0), 0, 0, wz, wy)
	// +Y top
	m.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), dir(0, 1, 0), 0, 0, wx, wz)
	// -Y bottom
	m.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), dir(0, -1, 0), 0, 0, wx, wz)
}

// mmstkAddPrism8 adds a general convex hexahedron given 4 bottom corners (b0..b3) and 4 top corners (t0..t3).
// Bottom corners are ordered CCW when viewed from +Y: (-x,+z), (+x,+z), (+x,-z), (-x,-z).
func mmstkAddPrism8(m *mmstkMesh, b0, b1, b2, b3, t0, t1, t2, t3 mmstkVec3) {
	// Front (+Z): b0, b1, t1, t0
	m.addQuadAuto(b0, b1, t1, t0, 0, 0, 1, 1)
	// Right (+X): b1, b2, t2, t1
	m.addQuadAuto(b1, b2, t2, t1, 0, 0, 1, 1)
	// Back (-Z): b2, b3, t3, t2
	m.addQuadAuto(b2, b3, t3, t2, 0, 0, 1, 1)
	// Left (-X): b3, b0, t0, t3
	m.addQuadAuto(b3, b0, t0, t3, 0, 0, 1, 1)
	// Top (+Y): t0, t1, t2, t3
	m.addQuadAuto(t0, t1, t2, t3, 0, 0, 1, 1)
	// Bottom (-Y): b3, b2, b1, b0
	m.addQuadAuto(b3, b2, b1, b0, 0, 0, 1, 1)
}

// mmstkAddSlopedBox adds a tapered/sloped armor block centered at center, with independent bottom and top extents and top Z shift.
func mmstkAddSlopedBox(m *mmstkMesh, center mmstkVec3, rot mmstkMat3, botW, botD, topW, topD, height, topZShift float64) {
	hbw, hbd := botW*0.5, botD*0.5
	htw, htd := topW*0.5, topD*0.5
	hy := height * 0.5
	pt := func(lx, ly, lz float64) mmstkVec3 {
		return center.add(rot.mulVec(mmstkV(lx, ly, lz)))
	}
	b0 := pt(-hbw, -hy, hbd)
	b1 := pt(hbw, -hy, hbd)
	b2 := pt(hbw, -hy, -hbd)
	b3 := pt(-hbw, -hy, -hbd)
	t0 := pt(-htw, hy, htd+topZShift)
	t1 := pt(htw, hy, htd+topZShift)
	t2 := pt(htw, hy, -htd+topZShift)
	t3 := pt(-htw, hy, -htd+topZShift)
	mmstkAddPrism8(m, b0, b1, b2, b3, t0, t1, t2, t3)
}

// mmstkAddCylinder adds an oriented frustum/cylinder along local +Y from -length/2 to +length/2.
func mmstkAddCylinder(m *mmstkMesh, center mmstkVec3, rot mmstkMat3, rBot, rTop, length float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	hy := length * 0.5
	slope := (rBot - rTop) / math.Max(length, 1e-6)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := center.add(rot.mulVec(mmstkV(rBot*c0, -hy, rBot*s0)))
		p1 := center.add(rot.mulVec(mmstkV(rBot*c1, -hy, rBot*s1)))
		p2 := center.add(rot.mulVec(mmstkV(rTop*c1, hy, rTop*s1)))
		p3 := center.add(rot.mulVec(mmstkV(rTop*c0, hy, rTop*s0)))

		n0 := rot.mulVec(mmstkV(c0, slope, s0)).norm()
		n1 := rot.mulVec(mmstkV(c1, slope, s1)).norm()

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outward winding: looking from outside (+radial), a0 -> a1 goes clockwise around +Y (since +X x +Z = -Y),
		// so (p0, p3, p2, p1) has outward normal.
		v0 := m.addVert(p0, n0, u0, 0)
		v3 := m.addVert(p3, n0, u0, 1)
		v2 := m.addVert(p2, n1, u1, 1)
		v1 := m.addVert(p1, n1, u1, 0)
		m.addTri(v0, v3, v2)
		m.addTri(v0, v2, v1)
	}

	if capTop && rTop > 1e-6 {
		topN := rot.mulVec(mmstkV(0, 1, 0)).norm()
		topC := center.add(rot.mulVec(mmstkV(0, hy, 0)))
		ic := m.addVert(topC, topN, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			p := center.add(rot.mulVec(mmstkV(rTop*c, hy, rTop*s)))
			ring[i] = m.addVert(p, topN, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(ic, ring[j], ring[i])
		}
	}

	if capBot && rBot > 1e-6 {
		botN := rot.mulVec(mmstkV(0, -1, 0)).norm()
		botC := center.add(rot.mulVec(mmstkV(0, -hy, 0)))
		ic := m.addVert(botC, botN, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			p := center.add(rot.mulVec(mmstkV(rBot*c, -hy, rBot*s)))
			ring[i] = m.addVert(p, botN, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(ic, ring[i], ring[j])
		}
	}
}

// mmstkAddSegmentCylinder adds a cylinder spanning from point p0 to point p1.
func mmstkAddSegmentCylinder(m *mmstkMesh, p0, p1 mmstkVec3, rBot, rTop float64, segs int, capBot, capTop bool) {
	diff := p1.sub(p0)
	length := diff.length()
	if length < 1e-6 {
		return
	}
	mid := p0.add(p1).scale(0.5)
	rot := mmstkBasisFromY(diff)
	mmstkAddCylinder(m, mid, rot, rBot, rTop, length, segs, capBot, capTop)
}

// mmstkAddLuggedWheel builds a detailed military off-road tire with raised tread lugs and armored rim hub.
// Wheel axle runs along X; bottom of the outer lugs rests at y = 0.
func mmstkAddLuggedWheel(b *mmstkBuckets, centerX, centerZ, outerRadius, width float64, isLeft bool) {
	lugHeight := 0.032
	tireR := outerRadius - lugHeight
	cy := outerRadius // outer lug radius touches y = 0
	center := mmstkV(centerX, cy, centerZ)
	// Rotate cylinder local +Y onto +X (wheel axle).
	axleRot := mmstkMatRotZ(-math.Pi * 0.5)

	// Main rubber tire carcass.
	mmstkAddCylinder(b.rubber, center, axleRot, tireR, tireR, width, 18, true, true)
	// Sidewall bevel shoulders.
	mmstkAddCylinder(b.rubber, center.add(mmstkV(-width*0.46, 0, 0)), axleRot, tireR*0.92, tireR, width*0.10, 18, true, false)
	mmstkAddCylinder(b.rubber, center.add(mmstkV(width*0.46, 0, 0)), axleRot, tireR, tireR*0.92, width*0.10, 18, false, true)

	// 16 raised off-road tread lugs around the tire circumference.
	const numLugs = 16
	lugArcW := (2.0 * math.Pi * outerRadius / float64(numLugs)) * 0.44
	for i := 0; i < numLugs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(numLugs)
		// Staggered dual tread blocks across tire width.
		for side := -1; side <= 1; side += 2 {
			a := ang + float64(side)*0.08
			ly := math.Cos(a) * (tireR + lugHeight*0.45)
			lz := math.Sin(a) * (tireR + lugHeight*0.45)
			lx := float64(side) * width * 0.23
			lugCenter := mmstkV(centerX+lx, cy+ly, centerZ+lz)
			lugRot := mmstkMatRotX(a)
			mmstkAddBox(b.rubber, lugCenter, lugRot, width*0.42, lugHeight, lugArcW)
		}
	}

	// Heavy steel wheel rim & recessed hub on the outward side.
	outSign := 1.0
	if isLeft {
		outSign = -1.0
	}
	rimR := tireR * 0.54
	mmstkAddCylinder(b.armorDark, center, axleRot, rimR, rimR, width+0.03, 14, true, true)
	// Outer CTIS armored hub cap.
	hubOffset := outSign * (width*0.5 + 0.035)
	mmstkAddCylinder(b.armor, center.add(mmstkV(hubOffset, 0, 0)), axleRot, rimR*0.48, rimR*0.42, 0.07, 12, true, true)
	// 8 lug nuts around hub.
	boltR := rimR * 0.72
	boltX := centerX + outSign*(width*0.5+0.025)
	for i := 0; i < 8; i++ {
		a := 2.0 * math.Pi * float64(i) / 8.0
		bx := boltX
		by := cy + math.Cos(a)*boltR
		bz := centerZ + math.Sin(a)*boltR
		mmstkAddCylinder(b.chrome, mmstkV(bx, by, bz), axleRot, 0.022, 0.022, 0.03, 6, true, true)
	}
}

// mmstkAddStabilizerJack adds a deployed hydraulic outrigger stabilizer leg resting strictly at y = 0.
func mmstkAddStabilizerJack(b *mmstkBuckets, anchorX, anchorY, anchorZ, sideSign, reach float64) {
	outX := anchorX + sideSign*reach
	// Horizontal outrigger arm extending from chassis rail.
	armMidX := anchorX + sideSign*(reach*0.5)
	mmstkAddBox(b.armorDark, mmstkV(armMidX, anchorY, anchorZ), mmstkMatIdentity(), reach+0.18, 0.20, 0.22)
	// Diagonal gusset brace.
	mmstkAddSegmentCylinder(b.armorDark, mmstkV(anchorX, anchorY+0.22, anchorZ), mmstkV(outX-sideSign*0.08, anchorY+0.04, anchorZ), 0.045, 0.045, 8, true, true)

	// Vertical outer hydraulic jack cylinder housing.
	cylTopY := anchorY + 0.28
	cylBotY := anchorY - 0.34
	mmstkAddCylinder(b.armor, mmstkV(outX, 0.5*(cylTopY+cylBotY), anchorZ), mmstkMatIdentity(), 0.11, 0.11, cylTopY-cylBotY, 12, true, true)
	// Collar flange.
	mmstkAddCylinder(b.armorDark, mmstkV(outX, cylBotY, anchorZ), mmstkMatIdentity(), 0.135, 0.135, 0.06, 12, true, true)

	// Shiny chrome hydraulic piston descending to the foot pad.
	padH := 0.09
	pistonTop := cylBotY
	pistonBot := padH
	if pistonTop > pistonBot {
		mmstkAddCylinder(b.chrome, mmstkV(outX, 0.5*(pistonTop+pistonBot), anchorZ), mmstkMatIdentity(), 0.065, 0.065, pistonTop-pistonBot, 12, true, true)
	}

	// Grounded steel foot plate + rubber grip pad resting strictly at y = 0.
	mmstkAddBox(b.rubber, mmstkV(outX, 0.02, anchorZ), mmstkMatIdentity(), 0.44, 0.04, 0.44)
	mmstkAddBox(b.armorDark, mmstkV(outX, 0.065, anchorZ), mmstkMatIdentity(), 0.38, 0.05, 0.38)
}

// mmstkAddMissileTip adds a white missile body section, red ogive warhead nose cone, and 4 cruciform fins
// aligned along local +Z of the given frame, centered at pos.
func mmstkAddMissileTip(b *mmstkBuckets, pos mmstkVec3, frame mmstkMat3, radius, bodyLen, noseLen float64) {
	// Cylinder local +Y aligned to frame +Z via RotX(+pi/2).
	zRot := frame.mul(mmstkMatRotX(math.Pi * 0.5))

	// Exposed cylindrical white missile body peeking inside/out of the tube.
	bodyCenter := pos.add(frame.mulVec(mmstkV(0, 0, bodyLen*0.5)))
	mmstkAddCylinder(b.missileBody, bodyCenter, zRot, radius, radius, bodyLen, 12, true, true)

	// Two-stage red ogive warhead tip.
	n1Len := noseLen * 0.55
	n2Len := noseLen * 0.45
	n1Center := pos.add(frame.mulVec(mmstkV(0, 0, bodyLen+n1Len*0.5)))
	mmstkAddCylinder(b.warheadRed, n1Center, zRot, radius, radius*0.52, n1Len, 12, false, false)
	n2Center := pos.add(frame.mulVec(mmstkV(0, 0, bodyLen+n1Len+n2Len*0.5)))
	mmstkAddCylinder(b.warheadRed, n2Center, zRot, radius*0.52, 0.012, n2Len, 12, false, true)

	// 4 cruciform guidance fins near the collar.
	finZ := bodyLen * 0.62
	finLen := bodyLen * 0.46
	finSpan := radius * 0.42
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		finRot := frame.mul(mmstkMatRotZ(ang))
		finPos := pos.add(finRot.mulVec(mmstkV(radius+finSpan*0.42, 0, finZ)))
		mmstkAddBox(b.warheadRed, finPos, finRot, finSpan, 0.018, finLen)
	}
}

// mmstkAddHydraulicLiftRam adds a telescopic hydraulic actuator from basePt to podPt.
func mmstkAddHydraulicLiftRam(b *mmstkBuckets, basePt, podPt mmstkVec3, outerR, rodR float64) {
	diff := podPt.sub(basePt)
	dist := diff.length()
	if dist < 1e-4 {
		return
	}
	dir := diff.norm()
	// Outer painted hydraulic cylinder covers lower 56% of span.
	sleeveEnd := basePt.add(dir.scale(dist * 0.56))
	mmstkAddSegmentCylinder(b.armorDark, basePt, sleeveEnd, outerR, outerR, 12, true, true)
	// Collar ring at gland seal.
	collarStart := basePt.add(dir.scale(dist * 0.52))
	collarEnd := basePt.add(dir.scale(dist * 0.58))
	mmstkAddSegmentCylinder(b.armor, collarStart, collarEnd, outerR*1.22, outerR*1.22, 12, true, true)
	// Shiny chrome piston rod spanning from gland seal to pod clevis.
	mmstkAddSegmentCylinder(b.chrome, sleeveEnd, podPt, rodR, rodR, 12, true, true)
	// Clevis pivot knuckles at both ends.
	mmstkAddCylinder(b.armorDark, basePt, mmstkMatRotZ(-math.Pi*0.5), outerR*1.25, outerR*1.25, 0.14, 10, true, true)
	mmstkAddCylinder(b.armorDark, podPt, mmstkMatRotZ(-math.Pi*0.5), outerR*1.15, outerR*1.15, 0.14, 10, true, true)
}

// mmstkAddChassis8x8 builds the shared heavy 8x8 military chassis rails, axles, suspension,
// 8 oversized lugged off-road tires, fenders, bumpers, and 4 deployed outrigger jacks.
func mmstkAddChassis8x8(b *mmstkBuckets, rng *mmstkRNG, axleZs [4]float64, wheelR, wheelW, trackHalfX float64, deckY float64, jackZs [2]float64) {
	// Main twin steel C-channel chassis frame rails.
	railY := deckY - 0.16
	for _, sx := range []float64{-0.52, 0.52} {
		mmstkAddBox(b.armorDark, mmstkV(sx, railY, -0.05), mmstkMatIdentity(), 0.18, 0.28, 9.0)
	}
	// Transverse frame crossmembers.
	for _, cz := range []float64{-4.3, -3.0, -1.6, 0.0, 1.4, 2.8, 4.2} {
		mmstkAddBox(b.armorDark, mmstkV(0, railY, cz), mmstkMatIdentity(), 1.18, 0.22, 0.16)
	}
	// Main armored flatbed deck plate over rails.
	mmstkAddBox(b.armorDark, mmstkV(0, deckY, -0.10), mmstkMatIdentity(), 2.34, 0.12, 8.95)

	// 4 axles + differentials + suspension struts + 8 oversized lugged wheels.
	axleRot := mmstkMatRotZ(-math.Pi * 0.5)
	for _, az := range axleZs {
		// Solid axle housing.
		mmstkAddCylinder(b.armorDark, mmstkV(0, wheelR, az), axleRot, 0.095, 0.095, trackHalfX*2.0-0.16, 10, true, true)
		// Central differential pumpkin.
		mmstkAddCylinder(b.armorDark, mmstkV(0, wheelR, az), mmstkMatIdentity(), 0.20, 0.18, 0.28, 10, true, true)
		// Twin vertical suspension struts + chrome dampers.
		for _, sx := range []float64{-0.68, 0.68} {
			mmstkAddCylinder(b.armorDark, mmstkV(sx, 0.5*(wheelR+railY), az), mmstkMatIdentity(), 0.065, 0.065, railY-wheelR, 8, true, true)
			mmstkAddCylinder(b.chrome, mmstkV(sx*0.86, 0.5*(wheelR+railY), az+0.12), mmstkMatIdentity(), 0.032, 0.032, railY-wheelR-0.04, 8, true, true)
		}
		// Left and right lugged off-road tires.
		mmstkAddLuggedWheel(b, -trackHalfX, az, wheelR, wheelW, true)
		mmstkAddLuggedWheel(b, trackHalfX, az, wheelR, wheelW, false)
	}

	// Longitudinal driveshaft connecting transfer case to axles.
	mmstkAddCylinder(b.armorDark, mmstkV(0, wheelR+0.12, 0.0), mmstkMatRotX(math.Pi*0.5), 0.055, 0.055, 6.8, 8, true, true)
	mmstkAddBox(b.armorDark, mmstkV(0, wheelR+0.18, 0.25), mmstkMatIdentity(), 0.62, 0.44, 0.78)

	// Inter-axle fuel tanks, air reservoirs, and tactical stowage lockers (with minor seed variation).
	lockerOffset := rng.rangeFloat(-0.08, 0.08)
	for _, side := range []float64{-1.0, 1.0} {
		// Large armored fuel tank between front and rear axle pairs.
		mmstkAddBox(b.armor, mmstkV(side*1.04, wheelR+0.26, 0.10+lockerOffset), mmstkMatIdentity(), 0.56, 0.52, 1.65)
		// Tank straps.
		for _, sz := range []float64{-0.45, 0.45} {
			mmstkAddBox(b.armorDark, mmstkV(side*1.04, wheelR+0.26, 0.10+lockerOffset+sz), mmstkMatIdentity(), 0.59, 0.55, 0.07)
		}
		// Compressed air cylinders.
		mmstkAddCylinder(b.armorDark, mmstkV(side*0.88, wheelR+0.02, -0.92), mmstkMatRotX(math.Pi*0.5), 0.11, 0.11, 0.68, 10, true, true)
	}

	// Heavy armored front & rear bumpers with tow shackles.
	mmstkAddBox(b.armorDark, mmstkV(0, deckY-0.14, 4.58), mmstkMatIdentity(), 2.68, 0.36, 0.30)
	mmstkAddBox(b.armorDark, mmstkV(0, deckY-0.16, -4.58), mmstkMatIdentity(), 2.58, 0.32, 0.28)
	for _, sx := range []float64{-0.76, 0.76} {
		mmstkAddBox(b.accent, mmstkV(sx, deckY-0.14, 4.76), mmstkMatIdentity(), 0.12, 0.18, 0.14)
		mmstkAddBox(b.accent, mmstkV(sx, deckY-0.16, -4.74), mmstkMatIdentity(), 0.12, 0.16, 0.12)
	}

	// Rear taillights.
	for _, sx := range []float64{-1.06, 1.06} {
		mmstkAddBox(b.beacon, mmstkV(sx, deckY-0.14, -4.73), mmstkMatIdentity(), 0.26, 0.11, 0.04)
	}

	// 4 deployed hydraulic stabilizer outrigger jacks grounded strictly at y = 0.
	for _, jz := range jackZs {
		mmstkAddStabilizerJack(b, -1.04, deckY-0.14, jz, -1.0, 0.32)
		mmstkAddStabilizerJack(b, 1.04, deckY-0.14, jz, 1.0, 0.32)
	}
}

// mmstkBuildMLRS builds the 8x8 tactical HIMARS/MLRS wheeled rocket artillery launcher truck.
func mmstkBuildMLRS(b *mmstkBuckets, rng *mmstkRNG, opts mmstkOptions) {
	wheelR := 0.62
	wheelW := 0.42
	trackHalfX := 1.24
	deckY := 1.38
	axleZs := [4]float64{3.25, 1.75, -1.65, -3.15}
	jackZs := [2]float64{-0.45, -4.15}

	mmstkAddChassis8x8(b, rng, axleZs, wheelR, wheelW, trackHalfX, deckY, jackZs)

	// Wheel-arch armored fenders over front and rear axle pairs.
	for _, side := range []float64{-1.0, 1.0} {
		mmstkAddBox(b.armor, mmstkV(side*1.24, deckY+0.04, 2.50), mmstkMatIdentity(), 0.48, 0.08, 3.05)
		mmstkAddBox(b.armor, mmstkV(side*1.24, deckY+0.04, -2.40), mmstkMatIdentity(), 0.48, 0.08, 3.05)
		// Rubber mudflaps behind rear tires.
		mmstkAddBox(b.rubber, mmstkV(side*1.24, wheelR*0.65, -3.96), mmstkMatIdentity(), 0.44, 0.56, 0.04)
	}

	// Armored flat tactical cab (front +Z).
	cabBaseY := deckY + 0.06
	// Lower cab hull.
	mmstkAddBox(b.armor, mmstkV(0, cabBaseY+0.55, 3.12), mmstkMatIdentity(), 2.52, 1.10, 2.68)
	// Upper cab armored cabin (slightly raked front).
	mmstkAddSlopedBox(b.armor, mmstkV(0, cabBaseY+1.45, 3.02), mmstkMatIdentity(), 2.48, 2.48, 2.36, 2.12, 0.78, -0.14)
	// Armored cab roof cap + commander hatch cupola.
	mmstkAddBox(b.armorDark, mmstkV(0, cabBaseY+1.87, 2.88), mmstkMatIdentity(), 2.20, 0.08, 1.90)
	mmstkAddCylinder(b.armor, mmstkV(0.54, cabBaseY+1.98, 2.90), mmstkMatIdentity(), 0.36, 0.34, 0.14, 12, true, true)

	// Front armored grille & cooling louvers.
	mmstkAddBox(b.armorDark, mmstkV(0, cabBaseY+0.42, 4.48), mmstkMatIdentity(), 1.62, 0.56, 0.06)
	for i := 0; i < 5; i++ {
		ly := cabBaseY + 0.22 + float64(i)*0.10
		mmstkAddBox(b.armor, mmstkV(0, ly, 4.52), mmstkMatIdentity(), 1.52, 0.035, 0.05)
	}

	// Dual recessed headlights with steel brush guards.
	for _, sx := range []float64{-0.96, 0.96} {
		mmstkAddBox(b.armorDark, mmstkV(sx, cabBaseY+0.34, 4.48), mmstkMatIdentity(), 0.34, 0.20, 0.08)
		mmstkAddBox(b.headlight, mmstkV(sx, cabBaseY+0.34, 4.53), mmstkMatIdentity(), 0.26, 0.14, 0.04)
		// Brush guard bars.
		mmstkAddBox(b.armorDark, mmstkV(sx, cabBaseY+0.34, 4.57), mmstkMatIdentity(), 0.36, 0.025, 0.025)
	}

	// Split armored windshield glass + blast-shield cab louvers protecting cab during rocket launch.
	wsTilt := mmstkMatRotX(-0.24)
	for _, sx := range []float64{-0.56, 0.56} {
		mmstkAddBox(b.glass, mmstkV(sx, cabBaseY+1.44, 4.18), wsTilt, 0.92, 0.48, 0.06)
		// Blast-shield louver slats over the windshield.
		for k := 0; k < 4; k++ {
			ly := cabBaseY + 1.28 + float64(k)*0.11
			lz := 4.24 - float64(k)*0.025
			mmstkAddBox(b.armorDark, mmstkV(sx, ly, lz), mmstkMatRotX(0.35), 0.94, 0.025, 0.08)
		}
	}
	// Side armored doors, slit windows, and side mirrors.
	for _, side := range []float64{-1.0, 1.0} {
		mmstkAddBox(b.glass, mmstkV(side*1.23, cabBaseY+1.44, 3.16), mmstkMatIdentity(), 0.06, 0.42, 0.86)
		mmstkAddBox(b.armorDark, mmstkV(side*1.28, cabBaseY+0.55, 3.16), mmstkMatIdentity(), 0.04, 0.92, 0.96)
		// Side mirror bracket & glass.
		mmstkAddBox(b.armorDark, mmstkV(side*1.40, cabBaseY+1.44, 3.76), mmstkMatIdentity(), 0.24, 0.04, 0.04)
		mmstkAddBox(b.armorDark, mmstkV(side*1.48, cabBaseY+1.36, 3.76), mmstkMatIdentity(), 0.05, 0.34, 0.16)
	}

	// Vertical exhaust stack with chrome tip behind cab + spare tire & comm antennas.
	mmstkAddCylinder(b.armorDark, mmstkV(-1.12, cabBaseY+1.10, 1.62), mmstkMatIdentity(), 0.08, 0.08, 1.85, 10, true, true)
	mmstkAddCylinder(b.chrome, mmstkV(-1.12, cabBaseY+2.10, 1.62), mmstkMatIdentity(), 0.075, 0.075, 0.22, 10, true, true)
	// Roof warning beacon + whip antenna.
	mmstkAddCylinder(b.beacon, mmstkV(-0.74, cabBaseY+1.98, 3.45), mmstkMatIdentity(), 0.09, 0.08, 0.16, 10, true, true)
	antH := 1.15 + rng.rangeFloat(-0.08, 0.12)
	mmstkAddCylinder(b.armorDark, mmstkV(1.06, cabBaseY+1.88+antH*0.5, 2.15), mmstkMatIdentity(), 0.018, 0.008, antH, 6, true, true)

	// Rear slewing turntable pedestal & elevating 6-tube MLRS rocket pod.
	turntableCenter := mmstkV(0, deckY+0.12, -2.25)
	slewRad := opts.Slew * math.Pi / 180.0
	elevRad := opts.Elev * math.Pi / 180.0

	// Fixed lower slewing bearing ring.
	mmstkAddCylinder(b.armorDark, turntableCenter, mmstkMatIdentity(), 1.04, 1.00, 0.18, 20, true, true)

	// Rotating turntable frame.
	slewRot := mmstkMatRotY(slewRad)
	turretBase := turntableCenter.add(mmstkV(0, 0.14, 0))
	mmstkAddCylinder(b.armor, turretBase, slewRot, 0.96, 0.94, 0.16, 20, true, true)
	mmstkAddBox(b.armorDark, turretBase.add(slewRot.mulVec(mmstkV(0, 0.14, -0.25))), slewRot, 1.56, 0.16, 1.75)

	// Trunnion elevation pivot is near the rear of the turntable so elevating lifts the forward muzzle high
	// without the rear exhaust end dipping below the deck.
	pivotLocal := mmstkV(0, 0.42, -1.15)
	pivotWorld := turretBase.add(slewRot.mulVec(pivotLocal))
	for _, sx := range []float64{-0.86, 0.86} {
		cheekPos := turretBase.add(slewRot.mulVec(mmstkV(sx, 0.34, -0.95)))
		mmstkAddBox(b.armor, cheekPos, slewRot, 0.18, 0.56, 0.72)
		pinPos := pivotWorld.add(slewRot.mulVec(mmstkV(sx, 0, 0)))
		mmstkAddCylinder(b.chrome, pinPos, slewRot.mul(mmstkMatRotZ(-math.Pi*0.5)), 0.075, 0.075, 0.24, 10, true, true)
	}

	// Pod rotation: slew around Y, then pitch muzzle (+Z) up around local X by -elevRad.
	// Note: mmstkMatRotX(-elevRad) maps local +Z (0,0,1) -> (0, sin(elev), cos(elev)).
	podRot := slewRot.mul(mmstkMatRotX(-elevRad))

	// MLRS armored box launcher pod extending from z=-0.65 (rear) to z=+3.45 (front muzzle) in pivot frame.
	podLen := 4.10
	podW := 2.08
	podH := 1.24
	podCenterLocal := mmstkV(0, 0.56, 1.40)
	podCenter := pivotWorld.add(podRot.mulVec(podCenterLocal))

	// Main outer box housing + side armor stiffener ribs.
	mmstkAddBox(b.launcher, podCenter, podRot, podW, podH, podLen)
	for _, sx := range []float64{-podW*0.5 - 0.04, podW*0.5 + 0.04} {
		for _, rz := range []float64{-1.45, -0.35, 0.75, 1.75} {
			ribPos := podCenter.add(podRot.mulVec(mmstkV(sx, 0, rz)))
			mmstkAddBox(b.armor, ribPos, podRot, 0.08, podH+0.06, 0.16)
		}
	}
	// Top hoist rails and launch-status warning beacon.
	for _, sx := range []float64{-0.76, 0.76} {
		railPos := podCenter.add(podRot.mulVec(mmstkV(sx, podH*0.5+0.06, 0)))
		mmstkAddBox(b.armorDark, railPos, podRot, 0.10, 0.10, podLen-0.30)
	}
	beaconPos := podCenter.add(podRot.mulVec(mmstkV(0, podH*0.5+0.12, -podLen*0.35)))
	mmstkAddCylinder(b.beacon, beaconPos, podRot, 0.085, 0.075, 0.16, 10, true, true)

	// Rear blast-deflector cage frame.
	rearFaceZ := podCenterLocal.z - podLen*0.5 - 0.08
	mmstkAddBox(b.armorDark, pivotWorld.add(podRot.mulVec(mmstkV(0, podCenterLocal.y, rearFaceZ))), podRot, podW*0.96, podH*0.92, 0.12)

	// 3x2 array of 6 rocket launch tube muzzles + peeking white/red warhead nose cones & fins.
	frontFaceZ := podCenterLocal.z + podLen*0.5
	tubeColXs := [3]float64{-0.62, 0.0, 0.62}
	tubeRowYs := [2]float64{podCenterLocal.y - 0.28, podCenterLocal.y + 0.28}
	tubeRot := podRot.mul(mmstkMatRotX(math.Pi * 0.5))
	for _, tx := range tubeColXs {
		for _, ty := range tubeRowYs {
			// Muzzle collar ring.
			muzzlePos := pivotWorld.add(podRot.mulVec(mmstkV(tx, ty, frontFaceZ+0.04)))
			mmstkAddCylinder(b.armorDark, muzzlePos, tubeRot, 0.22, 0.22, 0.14, 14, true, true)
			// Missile body + red warhead tip + fins peeking from muzzle.
			missileOrigin := pivotWorld.add(podRot.mulVec(mmstkV(tx, ty, frontFaceZ-0.12)))
			mmstkAddMissileTip(b, missileOrigin, podRot, 0.155, 0.34, 0.34)
		}
	}

	// Twin shiny chrome hydraulic elevation lift rams bridging turntable to pod underside.
	for _, sx := range []float64{-0.62, 0.62} {
		ramBase := turretBase.add(slewRot.mulVec(mmstkV(sx, 0.22, 0.55)))
		ramPod := pivotWorld.add(podRot.mulVec(mmstkV(sx, 0.02, 1.85)))
		mmstkAddHydraulicLiftRam(b, ramBase, ramPod, 0.085, 0.052)
	}
}

// mmstkBuildSAM builds the heavy 8x8 mobile SAM air-defense quad-canister TEL launcher truck.
func mmstkBuildSAM(b *mmstkBuckets, rng *mmstkRNG, opts mmstkOptions) {
	wheelR := 0.64
	wheelW := 0.44
	trackHalfX := 1.26
	deckY := 1.42
	axleZs := [4]float64{3.35, 1.80, -1.60, -3.20}
	jackZs := [2]float64{-0.35, -4.15}

	mmstkAddChassis8x8(b, rng, axleZs, wheelR, wheelW, trackHalfX, deckY, jackZs)

	// Heavy flat-top wheel arches.
	for _, side := range []float64{-1.0, 1.0} {
		mmstkAddBox(b.armor, mmstkV(side*1.26, deckY+0.05, 2.58), mmstkMatIdentity(), 0.50, 0.09, 3.18)
		mmstkAddBox(b.armor, mmstkV(side*1.26, deckY+0.05, -2.40), mmstkMatIdentity(), 0.50, 0.09, 3.18)
		mmstkAddBox(b.rubber, mmstkV(side*1.26, wheelR*0.64, -4.02), mmstkMatIdentity(), 0.46, 0.58, 0.04)
	}

	// Low-slung wide forward command cab (SAM TEL style).
	cabBaseY := deckY + 0.06
	mmstkAddSlopedBox(b.armor, mmstkV(0, cabBaseY+0.52, 3.45), mmstkMatIdentity(), 2.66, 2.15, 2.54, 1.92, 1.04, -0.10)
	mmstkAddSlopedBox(b.armor, mmstkV(0, cabBaseY+1.30, 3.32), mmstkMatIdentity(), 2.52, 1.92, 2.34, 1.56, 0.56, -0.16)

	// Twin angled armored windshields + armored sun brow.
	wsRot := mmstkMatRotX(-0.30)
	for _, sx := range []float64{-0.60, 0.60} {
		mmstkAddBox(b.glass, mmstkV(sx, cabBaseY+1.26, 4.18), wsRot, 0.96, 0.42, 0.06)
	}
	mmstkAddBox(b.armorDark, mmstkV(0, cabBaseY+1.52, 4.22), mmstkMatRotX(0.18), 2.38, 0.06, 0.24)
	// Side vision windows & headlights.
	for _, side := range []float64{-1.0, 1.0} {
		mmstkAddBox(b.glass, mmstkV(side*1.24, cabBaseY+1.26, 3.35), mmstkMatIdentity(), 0.06, 0.36, 0.72)
		mmstkAddBox(b.headlight, mmstkV(side*1.02, cabBaseY+0.34, 4.54), mmstkMatIdentity(), 0.28, 0.14, 0.05)
	}
	// Cab roof hatch & amber warning beacon.
	mmstkAddCylinder(b.armorDark, mmstkV(0.58, cabBaseY+1.62, 3.25), mmstkMatIdentity(), 0.34, 0.32, 0.10, 12, true, true)
	mmstkAddCylinder(b.beacon, mmstkV(-0.78, cabBaseY+1.65, 3.62), mmstkMatIdentity(), 0.09, 0.08, 0.16, 10, true, true)

	// Mid-chassis fire-control generator cabinet & phased-array target acquisition radar mast.
	bayCenter := mmstkV(0, cabBaseY+0.68, 1.48)
	mmstkAddBox(b.armor, bayCenter, mmstkMatIdentity(), 2.32, 1.36, 1.52)
	// Radiator louver panels on both sides of equipment bay.
	for _, side := range []float64{-1.0, 1.0} {
		mmstkAddBox(b.armorDark, mmstkV(side*1.17, cabBaseY+0.72, 1.48), mmstkMatIdentity(), 0.05, 0.84, 1.08)
	}
	// Radar mast + angled phased-array radar panel.
	radarYaw := mmstkMatRotY(rng.rangeFloat(-0.35, 0.35))
	mmstkAddCylinder(b.armorDark, mmstkV(0, cabBaseY+1.68, 1.48), mmstkMatIdentity(), 0.14, 0.12, 0.68, 12, true, true)
	radarPos := mmstkV(0, cabBaseY+2.22, 1.48)
	radarRot := radarYaw.mul(mmstkMatRotX(-0.22))
	mmstkAddBox(b.armorDark, radarPos, radarRot, 1.44, 0.62, 0.14)
	mmstkAddBox(b.accent, radarPos.add(radarRot.mulVec(mmstkV(0, 0, 0.08))), radarRot, 1.30, 0.50, 0.04)

	// Rear slewing turntable & elevating quad-canister SAM erector cradle.
	turntableCenter := mmstkV(0, deckY+0.12, -2.35)
	slewRad := opts.Slew * math.Pi / 180.0
	elevRad := opts.Elev * math.Pi / 180.0

	mmstkAddCylinder(b.armorDark, turntableCenter, mmstkMatIdentity(), 1.08, 1.04, 0.18, 20, true, true)
	slewRot := mmstkMatRotY(slewRad)
	turretBase := turntableCenter.add(mmstkV(0, 0.14, 0))
	mmstkAddCylinder(b.armor, turretBase, slewRot, 1.00, 0.96, 0.16, 20, true, true)

	// Rear erector trunnion pivot.
	pivotLocal := mmstkV(0, 0.44, -1.35)
	pivotWorld := turretBase.add(slewRot.mulVec(pivotLocal))
	for _, sx := range []float64{-0.92, 0.92} {
		cheekPos := turretBase.add(slewRot.mulVec(mmstkV(sx, 0.36, -1.10)))
		mmstkAddBox(b.armorDark, cheekPos, slewRot, 0.20, 0.60, 0.78)
		pinPos := pivotWorld.add(slewRot.mulVec(mmstkV(sx, 0, 0)))
		mmstkAddCylinder(b.chrome, pinPos, slewRot.mul(mmstkMatRotZ(-math.Pi*0.5)), 0.08, 0.08, 0.26, 10, true, true)
	}

	podRot := slewRot.mul(mmstkMatRotX(-elevRad))

	// Heavy erector steel cradle frame supporting 4 long ribbed cylindrical SAM canisters (2x2 quad cluster).
	canLen := 4.85
	canR := 0.36
	cradleZ := 1.80
	// Central longitudinal erector spine & transverse clamping bulkheads.
	mmstkAddBox(b.armorDark, pivotWorld.add(podRot.mulVec(mmstkV(0, 0.66, cradleZ))), podRot, 0.44, 0.44, canLen-0.55)
	for _, bz := range []float64{-0.25, 1.15, 2.55, 3.85} {
		mmstkAddBox(b.armor, pivotWorld.add(podRot.mulVec(mmstkV(0, 0.66, bz))), podRot, 1.88, 1.56, 0.16)
	}

	// 4 long cylindrical ribbed SAM missile canisters in a 2x2 quad cluster.
	tubeRot := podRot.mul(mmstkMatRotX(math.Pi * 0.5))
	canOffsets := [4][2]float64{
		{-0.48, 0.32},
		{0.48, 0.32},
		{-0.48, 1.12},
		{0.48, 1.12},
	}
	for _, off := range canOffsets {
		cx, cy := off[0], off[1]
		canCenter := pivotWorld.add(podRot.mulVec(mmstkV(cx, cy, cradleZ)))
		// Main cylindrical canister body.
		mmstkAddCylinder(b.launcher, canCenter, tubeRot, canR, canR, canLen, 16, true, true)
		// Circumferential stiffening rings along canister length.
		for k := 0; k < 5; k++ {
			rz := cradleZ - canLen*0.42 + float64(k)*(canLen*0.21)
			ringPos := pivotWorld.add(podRot.mulVec(mmstkV(cx, cy, rz)))
			mmstkAddCylinder(b.armorDark, ringPos, tubeRot, canR+0.035, canR+0.035, 0.09, 16, true, true)
		}
		// Rear exhaust blow-out cap.
		rearPos := pivotWorld.add(podRot.mulVec(mmstkV(cx, cy, cradleZ-canLen*0.5-0.06)))
		mmstkAddCylinder(b.armorDark, rearPos, tubeRot, canR*0.92, canR*0.78, 0.14, 14, true, true)
		// Front muzzle collar & peeking white/red SAM warhead nose cone + fins.
		frontZ := cradleZ + canLen*0.5
		frontPos := pivotWorld.add(podRot.mulVec(mmstkV(cx, cy, frontZ+0.04)))
		mmstkAddCylinder(b.armorDark, frontPos, tubeRot, canR+0.04, canR+0.04, 0.12, 16, true, true)
		missileOrigin := pivotWorld.add(podRot.mulVec(mmstkV(cx, cy, frontZ-0.14)))
		mmstkAddMissileTip(b, missileOrigin, podRot, canR*0.64, 0.38, 0.48)
	}

	// Launch-status warning beacon on erector spine.
	mmstkAddCylinder(b.beacon, pivotWorld.add(podRot.mulVec(mmstkV(0, 1.56, 0.35))), podRot, 0.09, 0.08, 0.18, 10, true, true)

	// Twin heavy chrome hydraulic erector rams.
	for _, sx := range []float64{-0.68, 0.68} {
		ramBase := turretBase.add(slewRot.mulVec(mmstkV(sx, 0.22, 0.68)))
		ramPod := pivotWorld.add(podRot.mulVec(mmstkV(sx, 0.08, 2.25)))
		mmstkAddHydraulicLiftRam(b, ramBase, ramPod, 0.095, 0.058)
	}
}

// mmstkBuildSciFi builds the futuristic armored 8x8 orbital-defense rail-missile carrier.
func mmstkBuildSciFi(b *mmstkBuckets, rng *mmstkRNG, opts mmstkOptions) {
	wheelR := 0.64
	wheelW := 0.46
	trackHalfX := 1.25
	deckY := 1.40
	axleZs := [4]float64{3.25, 1.75, -1.60, -3.15}
	jackZs := [2]float64{-0.40, -4.15}

	mmstkAddChassis8x8(b, rng, axleZs, wheelR, wheelW, trackHalfX, deckY, jackZs)

	// Faceted stealth side skirts & angular prow bumper.
	for _, side := range []float64{-1.0, 1.0} {
		mmstkAddSlopedBox(b.armor, mmstkV(side*1.32, deckY+0.12, 0.0), mmstkMatIdentity(), 0.34, 8.60, 0.22, 8.10, 0.36, 0.0)
		// Glowing cyan/amber status strips along lower stealth hull flanks.
		mmstkAddBox(b.accent, mmstkV(side*1.46, deckY+0.08, 0.15), mmstkMatIdentity(), 0.04, 0.08, 3.20)
	}
	// Angled front stealth prow ram.
	mmstkAddSlopedBox(b.armorDark, mmstkV(0, deckY-0.06, 4.62), mmstkMatIdentity(), 2.56, 0.48, 2.24, 0.24, 0.42, -0.14)

	// Faceted low-profile stealth cab (front +Z).
	cabBaseY := deckY + 0.06
	mmstkAddSlopedBox(b.armor, mmstkV(0, cabBaseY+0.46, 3.18), mmstkMatIdentity(), 2.62, 2.68, 2.30, 2.24, 0.92, -0.18)
	mmstkAddSlopedBox(b.armorDark, mmstkV(0, cabBaseY+1.16, 2.98), mmstkMatIdentity(), 2.26, 2.18, 1.72, 1.48, 0.56, -0.24)

	// Recessed ballistic slit visor glass wrapping the stealth cab brow.
	visorRot := mmstkMatRotX(-0.38)
	mmstkAddBox(b.glass, mmstkV(0, cabBaseY+1.12, 3.96), visorRot, 1.88, 0.32, 0.08)
	for _, side := range []float64{-1.0, 1.0} {
		mmstkAddBox(b.glass, mmstkV(side*1.06, cabBaseY+1.10, 3.26), mmstkMatRotZ(side*0.26), 0.08, 0.28, 0.96)
		// Recessed LED bar headlights.
		mmstkAddBox(b.headlight, mmstkV(side*0.92, cabBaseY+0.42, 4.46), mmstkMatRotX(-0.18), 0.42, 0.10, 0.05)
		// Dorsal angular stealth sensor fins.
		mmstkAddSlopedBox(b.armorDark, mmstkV(side*0.64, cabBaseY+1.66, 2.58), mmstkMatIdentity(), 0.10, 0.72, 0.06, 0.36, 0.48, -0.16)
	}
	// Central glowing targeting optic pod on cab roof.
	mmstkAddBox(b.armorDark, mmstkV(0, cabBaseY+1.58, 3.16), mmstkMatIdentity(), 0.54, 0.24, 0.48)
	mmstkAddBox(b.accent, mmstkV(0, cabBaseY+1.58, 3.41), mmstkMatIdentity(), 0.38, 0.12, 0.04)

	// Rear octagonal stealth slewing turret ring & twin multi-cell VLS/rail-missile pods.
	turntableCenter := mmstkV(0, deckY+0.14, -2.15)
	slewRad := opts.Slew * math.Pi / 180.0
	elevRad := opts.Elev * math.Pi / 180.0

	mmstkAddCylinder(b.armorDark, turntableCenter, mmstkMatIdentity(), 1.12, 1.06, 0.20, 8, true, true)
	slewRot := mmstkMatRotY(slewRad)
	turretBase := turntableCenter.add(mmstkV(0, 0.16, 0))
	mmstkAddCylinder(b.armor, turretBase, slewRot, 1.02, 0.96, 0.18, 8, true, true)

	// Heavy central trunnion spine.
	pivotLocal := mmstkV(0, 0.48, -1.15)
	pivotWorld := turretBase.add(slewRot.mulVec(pivotLocal))
	for _, sx := range []float64{-0.42, 0.42} {
		cheekPos := turretBase.add(slewRot.mulVec(mmstkV(sx, 0.38, -0.95)))
		mmstkAddBox(b.armorDark, cheekPos, slewRot, 0.22, 0.62, 0.86)
	}
	mmstkAddCylinder(b.chrome, pivotWorld, slewRot.mul(mmstkMatRotZ(-math.Pi*0.5)), 0.09, 0.09, 1.18, 12, true, true)

	podRot := slewRot.mul(mmstkMatRotX(-elevRad))

	// Central armored rail-spine with rear heat-sink louvers and status beacon.
	spineLen := 3.90
	spineCenterLocal := mmstkV(0, 0.58, 1.35)
	mmstkAddSlopedBox(b.armorDark, pivotWorld.add(podRot.mulVec(spineCenterLocal)), podRot, 0.68, spineLen, 0.48, spineLen-0.40, 0.96, -0.10)
	mmstkAddBox(b.beacon, pivotWorld.add(podRot.mulVec(mmstkV(0, 1.12, 0.15))), podRot, 0.34, 0.12, 0.62)

	// Twin flanking multi-cell angular VLS / rail-missile pods (2x2 cells per pod = 8 missiles total).
	podLen := 4.35
	podW := 0.86
	podH := 1.18
	tubeRot := podRot.mul(mmstkMatRotX(math.Pi * 0.5))
	for _, side := range []float64{-1.0, 1.0} {
		px := side * 0.88
		py := 0.62
		pz := 1.45
		pCenter := pivotWorld.add(podRot.mulVec(mmstkV(px, py, pz)))
		// Faceted stealth pod shroud.
		mmstkAddSlopedBox(b.launcher, pCenter, podRot, podW, podLen, podW*0.86, podLen-0.24, podH, -0.06)
		// Glowing cyan/amber targeting status strip along outer pod flank.
		stripPos := pivotWorld.add(podRot.mulVec(mmstkV(px+side*(podW*0.48), py+0.04, pz+0.20)))
		mmstkAddBox(b.accent, stripPos, podRot, 0.05, 0.12, podLen*0.72)
		// Amber warning beacon on pod upper rear.
		mmstkAddBox(b.beacon, pivotWorld.add(podRot.mulVec(mmstkV(px, py+podH*0.52, pz-podLen*0.32))), podRot, 0.24, 0.08, 0.36)

		// 2x2 missile launch cells per flanking pod.
		frontZ := pz + podLen*0.5
		cellXs := [2]float64{px - 0.20, px + 0.20}
		cellYs := [2]float64{py - 0.24, py + 0.24}
		for _, cx := range cellXs {
			for _, cy := range cellYs {
				collarPos := pivotWorld.add(podRot.mulVec(mmstkV(cx, cy, frontZ+0.03)))
				mmstkAddCylinder(b.armorDark, collarPos, tubeRot, 0.17, 0.17, 0.12, 12, true, true)
				mOrigin := pivotWorld.add(podRot.mulVec(mmstkV(cx, cy, frontZ-0.12)))
				mmstkAddMissileTip(b, mOrigin, podRot, 0.125, 0.30, 0.32)
			}
		}
	}

	// Dual heavy chrome hydraulic elevation rams.
	for _, sx := range []float64{-0.56, 0.56} {
		ramBase := turretBase.add(slewRot.mulVec(mmstkV(sx, 0.24, 0.58)))
		ramPod := pivotWorld.add(podRot.mulVec(mmstkV(sx, 0.04, 1.95)))
		mmstkAddHydraulicLiftRam(b, ramBase, ramPod, 0.09, 0.055)
	}
}

type mmstkMaterials struct {
	armor       scenemodel.Material
	armorDark   scenemodel.Material
	launcher    scenemodel.Material
	missileBody scenemodel.Material
	warheadRed  scenemodel.Material
	chrome      scenemodel.Material
	rubber      scenemodel.Material
	glass       scenemodel.Material
	headlight   scenemodel.Material
	beacon      scenemodel.Material
	accent      scenemodel.Material
}

func mmstkBuildMaterials(style string, lit bool) mmstkMaterials {
	headlightEmissive := math3d.Vec3{}
	beaconEmissive := math3d.Vec3{}
	accentEmissive := math3d.Vec3{}

	if lit {
		headlightEmissive = math3d.Vec3{X: 1.40, Y: 1.32, Z: 1.05}
		beaconEmissive = math3d.Vec3{X: 1.35, Y: 0.42, Z: 0.08}
	}

	rubberMat := scenemodel.Material{
		Name:      "missiletruck_rubber_tire",
		BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	chromeMat := scenemodel.Material{
		Name:      "missiletruck_hydraulic_chrome",
		BaseColor: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0},
		Roughness: 0.14,
		Metallic:  0.96,
	}
	glassMat := scenemodel.Material{
		Name:      "missiletruck_armored_glass",
		BaseColor: math3d.Vec4{X: 0.12, Y: 0.18, Z: 0.22, W: 1.0},
		Roughness: 0.08,
		Metallic:  0.15,
	}
	missileBodyMat := scenemodel.Material{
		Name:      "missiletruck_missile_body",
		BaseColor: math3d.Vec4{X: 0.86, Y: 0.86, Z: 0.83, W: 1.0},
		Roughness: 0.36,
		Metallic:  0.18,
	}
	warheadRedMat := scenemodel.Material{
		Name:      "missiletruck_warhead_red",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.14, Z: 0.12, W: 1.0},
		Roughness: 0.34,
		Metallic:  0.12,
	}
	headlightMat := scenemodel.Material{
		Name:      "missiletruck_headlight",
		BaseColor: math3d.Vec4{X: 0.95, Y: 0.92, Z: 0.82, W: 1.0},
		Roughness: 0.12,
		Metallic:  0.05,
		Emissive:  headlightEmissive,
	}
	beaconMat := scenemodel.Material{
		Name:      "missiletruck_warning_beacon",
		BaseColor: math3d.Vec4{X: 0.92, Y: 0.36, Z: 0.08, W: 1.0},
		Roughness: 0.18,
		Metallic:  0.05,
		Emissive:  beaconEmissive,
	}

	switch style {
	case "sam":
		return mmstkMaterials{
			armor: scenemodel.Material{
				Name:      "missiletruck_desert_tan",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.56, Z: 0.42, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.08,
			},
			armorDark: scenemodel.Material{
				Name:      "missiletruck_weathered_steel",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.22, W: 1.0},
				Roughness: 0.58,
				Metallic:  0.74,
			},
			launcher: scenemodel.Material{
				Name:      "missiletruck_sam_canister",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.41, Z: 0.34, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.34,
			},
			missileBody: missileBodyMat,
			warheadRed:  warheadRedMat,
			chrome:      chromeMat,
			rubber:      rubberMat,
			glass:       glassMat,
			headlight:   headlightMat,
			beacon:      beaconMat,
			accent: scenemodel.Material{
				Name:      "missiletruck_radar_array",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.46, Z: 0.32, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.42,
			},
		}
	case "scifi":
		if lit {
			accentEmissive = math3d.Vec3{X: 0.12, Y: 1.15, Z: 1.45}
			beaconEmissive = math3d.Vec3{X: 1.40, Y: 0.78, Z: 0.12}
		}
		beaconMat.Emissive = beaconEmissive
		return mmstkMaterials{
			armor: scenemodel.Material{
				Name:      "missiletruck_stealth_gunmetal",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.30, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.62,
			},
			armorDark: scenemodel.Material{
				Name:      "missiletruck_carbon_frame",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.15, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.78,
			},
			launcher: scenemodel.Material{
				Name:      "missiletruck_vls_alloy",
				BaseColor: math3d.Vec4{X: 0.17, Y: 0.20, Z: 0.24, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.74,
			},
			missileBody: missileBodyMat,
			warheadRed:  warheadRedMat,
			chrome:      chromeMat,
			rubber:      rubberMat,
			glass:       glassMat,
			headlight:   headlightMat,
			beacon:      beaconMat,
			accent: scenemodel.Material{
				Name:      "missiletruck_targeting_cyan",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.84, Z: 0.96, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.10,
				Emissive:  accentEmissive,
			},
		}
	default: // mlrs
		return mmstkMaterials{
			armor: scenemodel.Material{
				Name:      "missiletruck_olive_drab",
				BaseColor: math3d.Vec4{X: 0.29, Y: 0.33, Z: 0.22, W: 1.0},
				Roughness: 0.74,
				Metallic:  0.08,
			},
			armorDark: scenemodel.Material{
				Name:      "missiletruck_chassis_steel",
				BaseColor: math3d.Vec4{X: 0.17, Y: 0.18, Z: 0.19, W: 1.0},
				Roughness: 0.60,
				Metallic:  0.76,
			},
			launcher: scenemodel.Material{
				Name:      "missiletruck_pod_steel",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.21, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.38,
			},
			missileBody: missileBodyMat,
			warheadRed:  warheadRedMat,
			chrome:      chromeMat,
			rubber:      rubberMat,
			glass:       glassMat,
			headlight:   headlightMat,
			beacon:      beaconMat,
			accent: scenemodel.Material{
				Name:      "missiletruck_tactical_trim",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.44, Z: 0.18, W: 1.0},
				Roughness: 0.50,
				Metallic:  0.54,
			},
		}
	}
}

// mmstkScaleAndGround scales the truck relative to its nominal reference dimensions and grounds minY strictly to 0.
func mmstkScaleAndGround(buckets *mmstkBuckets, targetW, targetD, targetH float64) ([3]float64, [3]float64) {
	sx := targetW / mmstkRefWidth
	sy := targetH / mmstkRefHeight
	sz := targetD / mmstkRefDepth
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	rawMinY := math.Inf(1)
	for _, m := range buckets.all() {
		for _, p := range m.positions {
			if float64(p.Y) < rawMinY {
				rawMinY = float64(p.Y)
			}
		}
	}
	if math.IsInf(rawMinY, 1) {
		return [3]float64{}, [3]float64{}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range buckets.all() {
		for i := range m.positions {
			px := float64(m.positions[i].X) * sx
			py := (float64(m.positions[i].Y) - rawMinY) * sy
			pz := float64(m.positions[i].Z) * sz
			m.positions[i] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}

			nx := float64(m.normals[i].X) * invX
			ny := float64(m.normals[i].Y) * invY
			nz := float64(m.normals[i].Z) * invZ
			n := mmstkV(nx, ny, nz).norm()
			m.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}

			fx, fy, fz := float64(m.positions[i].X), float64(m.positions[i].Y), float64(m.positions[i].Z)
			if fx < bMin[0] {
				bMin[0] = fx
			}
			if fy < bMin[1] {
				bMin[1] = fy
			}
			if fz < bMin[2] {
				bMin[2] = fz
			}
			if fx > bMax[0] {
				bMax[0] = fx
			}
			if fy > bMax[1] {
				bMax[1] = fy
			}
			if fz > bMax[2] {
				bMax[2] = fz
			}
		}
	}
	return mmstkCleanVec3(bMin), mmstkCleanVec3(bMax)
}

func mmstkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mmstkBuild(opts mmstkOptions) (*scenemodel.Built, mmstkReport, error) {
	buckets := mmstkNewBuckets()
	rng := mmstkNewRNG(opts.Seed)

	switch opts.Style {
	case "mlrs":
		mmstkBuildMLRS(buckets, rng, opts)
	case "sam":
		mmstkBuildSAM(buckets, rng, opts)
	case "scifi":
		mmstkBuildSciFi(buckets, rng, opts)
	default:
		return nil, mmstkReport{}, fmt.Errorf("gen mesh missiletruck: unsupported style %q", opts.Style)
	}

	bMin, bMax := mmstkScaleAndGround(buckets, opts.Width, opts.Depth, opts.Height)
	mats := mmstkBuildMaterials(opts.Style, opts.Lit)

	entries := []struct {
		mesh *mmstkMesh
		mat  scenemodel.Material
	}{
		{buckets.armor, mats.armor},
		{buckets.armorDark, mats.armorDark},
		{buckets.launcher, mats.launcher},
		{buckets.missileBody, mats.missileBody},
		{buckets.warheadRed, mats.warheadRed},
		{buckets.chrome, mats.chrome},
		{buckets.rubber, mats.rubber},
		{buckets.glass, mats.glass},
		{buckets.headlight, mats.headlight},
		{buckets.beacon, mats.beacon},
		{buckets.accent, mats.accent},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	totalVerts := 0
	totalTris := 0
	for _, e := range entries {
		if len(e.mesh.positions) == 0 || len(e.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   e.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(e.mesh.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("missiletruck")
	if err := root.AddChild(node); err != nil {
		return nil, mmstkReport{}, fmt.Errorf("gen mesh missiletruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"missiletruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "missiletruck",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mmstkReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Elev:      opts.Elev,
		Slew:      opts.Slew,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mmstkWriteGLB(outPath string, opts mmstkOptions) (mmstkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmstkReport{}, errors.New("gen mesh missiletruck: output path is required")
	}
	built, rep, err := mmstkBuild(opts)
	if err != nil {
		return mmstkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmstkReport{}, fmt.Errorf("gen mesh missiletruck: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmstkReport{}, fmt.Errorf("gen mesh missiletruck: mkdir: %w", err)
	}
	if err := mmstkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmstkReport{}, fmt.Errorf("gen mesh missiletruck: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mmstkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmissiletruck-*.tmp")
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
