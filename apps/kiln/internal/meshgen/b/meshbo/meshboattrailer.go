package meshbo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshboattrailerCommand = &clikit.Command{
	Name:    "meshboattrailer",
	Summary: "Generate procedural marina boat-trailer GLBs (bunk, tandem, jetski)",
	Define:  mbtlDefine,
}

const (
	mbtlDefaultStyle = "bunk"
	mbtlDefaultSeed  = int64(1)
)

type mbtlOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Spare  *bool
	Guides *bool
	Seed   int64
}

type mbtlReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Spare     bool       `json:"spare"`
	Guides    bool       `json:"guides"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbtlResult struct {
	clikit.Result
	mbtlReport
}

func mbtlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		spare   bool
		guides  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbtlDefaultStyle, "boat trailer `style`: bunk, tandem, or jetski")
	fs.Float64Var(&width, "width", 0, "overall trailer `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall trailer `depth` (length) in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "winch-tower / guide-post `height` in meters (0 uses style default)")
	fs.BoolVar(&spare, "spare", false, "include tongue-mounted spare wheel and bracket (defaults true for tandem)")
	fs.BoolVar(&guides, "guides", false, "include twin rear guide-on posts (defaults true for tandem)")
	fs.Int64Var(&seed, "seed", mbtlDefaultSeed, "deterministic PRNG `seed` for minor hardware pose variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boattrailer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boattrailer needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbtlValidStyle(style) {
			return clikit.Usagef("-style must be bunk, tandem, or jetski, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mbtlOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		if visited["spare"] {
			v := spare
			opts.Spare = &v
		}
		if visited["guides"] {
			v := guides
			opts.Guides = &v
		}

		rep, err := mbtlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbtlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshboattrailer"},
			mbtlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, spare=%t, guides=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Spare, rep.Guides, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbtlValidStyle(s string) bool {
	switch s {
	case "bunk", "tandem", "jetski":
		return true
	default:
		return false
	}
}

func mbtlDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "tandem":
		return 2.55, 7.60, 1.65
	case "jetski":
		return 1.45, 3.70, 1.05
	default: // "bunk"
		return 2.15, 5.80, 1.35
	}
}

// --- Vector math & deterministic PRNG ---

type mbtlVec3 struct {
	x, y, z float64
}

func mbtlV3(x, y, z float64) mbtlVec3 {
	return mbtlVec3{x: x, y: y, z: z}
}

func mbtlAdd(a, b mbtlVec3) mbtlVec3 {
	return mbtlVec3{x: a.x + b.x, y: a.y + b.y, z: a.z + b.z}
}

func mbtlSub(a, b mbtlVec3) mbtlVec3 {
	return mbtlVec3{x: a.x - b.x, y: a.y - b.y, z: a.z - b.z}
}

func mbtlMul(a mbtlVec3, s float64) mbtlVec3 {
	return mbtlVec3{x: a.x * s, y: a.y * s, z: a.z * s}
}

func mbtlCross(a, b mbtlVec3) mbtlVec3 {
	return mbtlVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbtlDot(a, b mbtlVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mbtlLen(a mbtlVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mbtlNorm(a mbtlVec3) mbtlVec3 {
	l := mbtlLen(a)
	if l < 1e-12 {
		return mbtlVec3{x: 0, y: 1, z: 0}
	}
	return mbtlVec3{x: a.x / l, y: a.y / l, z: a.z / l}
}

func mbtlBasis(dir mbtlVec3) (t, u, v mbtlVec3) {
	t = mbtlNorm(dir)
	ref := mbtlV3(0, 1, 0)
	if math.Abs(mbtlDot(t, ref)) > 0.95 {
		ref = mbtlV3(1, 0, 0)
	}
	u = mbtlNorm(mbtlCross(ref, t))
	v = mbtlNorm(mbtlCross(t, u))
	return t, u, v
}

// mbtlRNG is a deterministic splitmix64 PRNG.
type mbtlRNG struct {
	state uint64
}

func mbtlNewRNG(seed int64) *mbtlRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbtlRNG{state: s}
}

func (r *mbtlRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbtlRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mbtlRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

// --- Submesh & procedural geometry builders ---

type mbtlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbtlSubmesh) addVertex(p, n mbtlVec3, u, v float64) uint32 {
	nn := mbtlNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbtlSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbtlSubmesh) addQuad(a, b, c, d, n mbtlVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (m *mbtlSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mbtlV3(x0, y0, z1), mbtlV3(x1, y0, z1), mbtlV3(x1, y1, z1), mbtlV3(x0, y1, z1), mbtlV3(0, 0, 1), 0, 0, sx, sy)
	// -Z back
	m.addQuad(mbtlV3(x1, y0, z0), mbtlV3(x0, y0, z0), mbtlV3(x0, y1, z0), mbtlV3(x1, y1, z0), mbtlV3(0, 0, -1), 0, 0, sx, sy)
	// +X right
	m.addQuad(mbtlV3(x1, y0, z1), mbtlV3(x1, y0, z0), mbtlV3(x1, y1, z0), mbtlV3(x1, y1, z1), mbtlV3(1, 0, 0), 0, 0, sz, sy)
	// -X left
	m.addQuad(mbtlV3(x0, y0, z0), mbtlV3(x0, y0, z1), mbtlV3(x0, y1, z1), mbtlV3(x0, y1, z0), mbtlV3(-1, 0, 0), 0, 0, sz, sy)
	// +Y top
	m.addQuad(mbtlV3(x0, y1, z1), mbtlV3(x1, y1, z1), mbtlV3(x1, y1, z0), mbtlV3(x0, y1, z0), mbtlV3(0, 1, 0), 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mbtlV3(x0, y0, z0), mbtlV3(x1, y0, z0), mbtlV3(x1, y0, z1), mbtlV3(x0, y0, z1), mbtlV3(0, -1, 0), 0, 0, sx, sz)
}

// addOrientedBox appends a rectangular beam from p0 to p1 with width w (perpendicular to up) and height h (along up).
func (m *mbtlSubmesh) addOrientedBox(p0, p1 mbtlVec3, w, h float64, upHint mbtlVec3) {
	seg := mbtlSub(p1, p0)
	length := mbtlLen(seg)
	if length < 1e-6 || w <= 0 || h <= 0 {
		return
	}
	fwd := mbtlMul(seg, 1.0/length)
	up := mbtlNorm(upHint)
	if math.Abs(mbtlDot(fwd, up)) > 0.96 {
		up = mbtlV3(1, 0, 0)
		if math.Abs(mbtlDot(fwd, up)) > 0.96 {
			up = mbtlV3(0, 0, 1)
		}
	}
	right := mbtlNorm(mbtlCross(up, fwd))
	trueUp := mbtlNorm(mbtlCross(fwd, right))

	rw := mbtlMul(right, w*0.5)
	uh := mbtlMul(trueUp, h*0.5)

	c000 := mbtlSub(mbtlSub(p0, rw), uh)
	c010 := mbtlAdd(mbtlSub(p0, rw), uh)
	c011 := mbtlAdd(mbtlAdd(p0, rw), uh)
	c001 := mbtlSub(mbtlAdd(p0, rw), uh)

	c100 := mbtlSub(mbtlSub(p1, rw), uh)
	c110 := mbtlAdd(mbtlSub(p1, rw), uh)
	c111 := mbtlAdd(mbtlAdd(p1, rw), uh)
	c101 := mbtlSub(mbtlAdd(p1, rw), uh)

	// +right side
	m.addQuad(c101, c001, c011, c111, right, length, 0, 0, h)
	// -right side
	m.addQuad(c000, c100, c110, c010, mbtlMul(right, -1), length, 0, 0, h)
	// +up top
	m.addQuad(c011, c010, c110, c111, trueUp, w, 0, 0, length)
	// -up bottom
	m.addQuad(c001, c000, c100, c101, mbtlMul(trueUp, -1), 0, 0, w, length)
	// +fwd cap
	m.addQuad(c100, c101, c111, c110, fwd, w, 0, 0, h)
	// -fwd cap
	m.addQuad(c001, c000, c010, c011, mbtlMul(fwd, -1), w, 0, 0, h)
}

// addCylinderAlong appends a frustum/cylinder from p0 (radius r0) to p1 (radius r1).
func (m *mbtlSubmesh) addCylinderAlong(p0, p1 mbtlVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	seg := mbtlSub(p1, p0)
	length := mbtlLen(seg)
	if length < 1e-6 || segs < 3 {
		return
	}
	t, u, v := mbtlBasis(seg)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbtlAdd(mbtlMul(u, ca), mbtlMul(v, sa))
		n := mbtlNorm(mbtlAdd(radial, mbtlMul(t, slope)))

		v0 := mbtlAdd(p0, mbtlMul(radial, r0))
		v1 := mbtlAdd(p1, mbtlMul(radial, r1))
		ring0[i] = m.addVertex(v0, n, frac, 0)
		ring1[i] = m.addVertex(v1, n, frac, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mbtlMul(t, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbtlAdd(mbtlMul(u, ca), mbtlMul(v, sa))
			capVerts[i] = m.addVertex(mbtlAdd(p0, mbtlMul(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capVerts[j], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := t
		cIdx := m.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbtlAdd(mbtlMul(u, ca), mbtlMul(v, sa))
			capVerts[i] = m.addVertex(mbtlAdd(p1, mbtlMul(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capVerts[i], capVerts[j])
		}
	}
}

// addTorus appends a closed torus centered at center with symmetry axis axisDir.
func (m *mbtlSubmesh) addTorus(center, axisDir mbtlVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	t, u, v := mbtlBasis(axisDir)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		uf := float64(i) / float64(majorSegs)
		phi := uf * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mbtlAdd(mbtlMul(u, cp), mbtlMul(v, sp))
		ringCenter := mbtlAdd(center, mbtlMul(radDir, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			vf := float64(j) / float64(minorSegs)
			theta := vf * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mbtlNorm(mbtlAdd(mbtlMul(radDir, ct), mbtlMul(t, st)))
			p := mbtlAdd(ringCenter, mbtlMul(n, minorR))
			grid[i][j] = m.addVertex(p, n, uf, vf)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// addFenderArch appends a curved galvanized mudguard arch spanning an arc in the YZ plane at X=cx.
func (m *mbtlSubmesh) addFenderArch(cx, cy, cz, radius, width, thickness, startAng, endAng float64, segs int) {
	if segs < 4 || width <= 0 || thickness <= 0 {
		return
	}
	x0 := cx - width*0.5
	x1 := cx + width*0.5
	rIn := radius
	rOut := radius + thickness

	for i := 0; i < segs; i++ {
		f0 := float64(i) / float64(segs)
		f1 := float64(i+1) / float64(segs)
		a0 := startAng + f0*(endAng-startAng)
		a1 := startAng + f1*(endAng-startAng)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Angle 0 is +Z, pi/2 is +Y.
		o0L := mbtlV3(x0, cy+s0*rOut, cz+c0*rOut)
		o0R := mbtlV3(x1, cy+s0*rOut, cz+c0*rOut)
		o1L := mbtlV3(x0, cy+s1*rOut, cz+c1*rOut)
		o1R := mbtlV3(x1, cy+s1*rOut, cz+c1*rOut)

		i0L := mbtlV3(x0, cy+s0*rIn, cz+c0*rIn)
		i0R := mbtlV3(x1, cy+s0*rIn, cz+c0*rIn)
		i1L := mbtlV3(x0, cy+s1*rIn, cz+c1*rIn)
		i1R := mbtlV3(x1, cy+s1*rIn, cz+c1*rIn)

		midA := 0.5 * (a0 + a1)
		nOut := mbtlV3(0, math.Sin(midA), math.Cos(midA))
		nIn := mbtlMul(nOut, -1)

		// Outer curved skin
		m.addQuad(o0L, o0R, o1R, o1L, nOut, 0, f0, width, f1)
		// Inner curved skin
		m.addQuad(i0R, i0L, i1L, i1R, nIn, 0, f0, width, f1)
		// -X side skirt rim
		m.addQuad(i0L, o0L, o1L, i1L, mbtlV3(-1, 0, 0), f0, 0, f1, thickness)
		// +X side skirt rim
		m.addQuad(o0R, i0R, i1R, o1R, mbtlV3(1, 0, 0), f0, 0, f1, thickness)

		if i == 0 {
			tCap := mbtlV3(0, -c0, s0)
			m.addQuad(i0L, i0R, o0R, o0L, tCap, 0, 0, width, thickness)
		}
		if i == segs-1 {
			tCap := mbtlV3(0, c1, -s1)
			m.addQuad(o1L, o1R, i1R, i1L, tCap, 0, 0, width, thickness)
		}
	}
}

// --- Material slots ---

type mbtlSlots struct {
	steel     *mbtlSubmesh // galvanized steel frame, crossmembers, fenders, winch post
	carpet    *mbtlSubmesh // dark marine carpet bunk rails
	rubber    *mbtlSubmesh // matte black rubber tires & jack wheel
	roller    *mbtlSubmesh // yellow polyurethane keel/wobble/bow rollers
	chrome    *mbtlSubmesh // alloy rims, chrome hubcaps, winch handle, hitch coupler
	hardware  *mbtlSubmesh // dark winch housing, leaf springs, axle hubs, strap, light bezels
	taillight *mbtlSubmesh // emissive red rear brake taillights
	marker    *mbtlSubmesh // emissive amber side-marker clearance lights
}

func mbtlNewSlots() *mbtlSlots {
	return &mbtlSlots{
		steel:     &mbtlSubmesh{},
		carpet:    &mbtlSubmesh{},
		rubber:    &mbtlSubmesh{},
		roller:    &mbtlSubmesh{},
		chrome:    &mbtlSubmesh{},
		hardware:  &mbtlSubmesh{},
		taillight: &mbtlSubmesh{},
		marker:    &mbtlSubmesh{},
	}
}

func (s *mbtlSlots) all() []*mbtlSubmesh {
	return []*mbtlSubmesh{
		s.steel, s.carpet, s.rubber, s.roller,
		s.chrome, s.hardware, s.taillight, s.marker,
	}
}

// --- Shared boat-trailer component builders ---

// mbtlAddWheel adds a sculpted rubber tire, alloy rim, 5 spokes, chrome hubcap, and lug bolts.
// axisDir points outward from the trailer chassis (e.g. +X on right side, -X on left side).
func mbtlAddWheel(slots *mbtlSlots, center, axisDir mbtlVec3, outerR, width float64, segs int, rotPhase float64) {
	t, u, v := mbtlBasis(axisDir)
	rimR := outerR * 0.56
	hw := width * 0.5
	shoulderR := outerR * 0.94
	shoulderW := hw * 0.80

	// Sculpted tire profile: 6-station lathe along axisDir for beveled tread and sidewalls.
	type station struct {
		offset float64
		radius float64
	}
	profile := []station{
		{-hw * 0.90, rimR},
		{-hw, rimR + (outerR-rimR)*0.45},
		{-shoulderW, shoulderR},
		{-shoulderW * 0.65, outerR},
		{shoulderW * 0.65, outerR},
		{shoulderW, shoulderR},
		{hw, rimR + (outerR-rimR)*0.45},
		{hw * 0.90, rimR},
	}

	rings := make([][]uint32, len(profile))
	for sIdx, st := range profile {
		rings[sIdx] = make([]uint32, segs+1)
		// Compute profile tangent to derive smooth outward normal.
		var dr, do float64
		if sIdx == 0 {
			dr = profile[1].radius - profile[0].radius
			do = profile[1].offset - profile[0].offset
		} else if sIdx == len(profile)-1 {
			dr = profile[sIdx].radius - profile[sIdx-1].radius
			do = profile[sIdx].offset - profile[sIdx-1].offset
		} else {
			dr = profile[sIdx+1].radius - profile[sIdx-1].radius
			do = profile[sIdx+1].offset - profile[sIdx-1].offset
		}
		// Outward normal in (offset, radius) plane is (-dr, do) normalized.
		nOff := -dr
		nRad := do
		if sIdx == 0 {
			nOff = -1
			nRad = 0
		} else if sIdx == len(profile)-1 {
			nOff = 1
			nRad = 0
		}

		for i := 0; i <= segs; i++ {
			frac := float64(i) / float64(segs)
			ang := frac*2*math.Pi + rotPhase
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mbtlAdd(mbtlMul(u, ca), mbtlMul(v, sa))
			p := mbtlAdd(mbtlAdd(center, mbtlMul(t, st.offset)), mbtlMul(radDir, st.radius))
			n := mbtlNorm(mbtlAdd(mbtlMul(radDir, nRad), mbtlMul(t, nOff)))
			rings[sIdx][i] = slots.rubber.addVertex(p, n, frac*4.0, float64(sIdx)/float64(len(profile)-1))
		}
	}
	for sIdx := 0; sIdx < len(profile)-1; sIdx++ {
		for i := 0; i < segs; i++ {
			a := rings[sIdx][i]
			b := rings[sIdx][i+1]
			c := rings[sIdx+1][i+1]
			d := rings[sIdx+1][i]
			slots.rubber.addTri(a, b, c)
			slots.rubber.addTri(a, c, d)
		}
	}

	// Alloy rim barrel & recessed face.
	pIn := mbtlAdd(center, mbtlMul(t, -hw*0.85))
	pOut := mbtlAdd(center, mbtlMul(t, hw*0.72))
	slots.chrome.addCylinderAlong(pIn, pOut, rimR*0.98, rimR*0.98, segs, true, true)

	// Rim lip ring on outward face.
	slots.chrome.addTorus(mbtlAdd(center, mbtlMul(t, hw*0.70)), t, rimR*0.92, rimR*0.09, segs, 6)

	// 5 recessed alloy spokes.
	spokeBase := mbtlAdd(center, mbtlMul(t, hw*0.73))
	for i := 0; i < 5; i++ {
		ang := rotPhase + float64(i)*2*math.Pi/5.0
		dir := mbtlAdd(mbtlMul(u, math.Cos(ang)), mbtlMul(v, math.Sin(ang)))
		p0 := mbtlAdd(spokeBase, mbtlMul(dir, rimR*0.28))
		p1 := mbtlAdd(spokeBase, mbtlMul(dir, rimR*0.88))
		slots.hardware.addOrientedBox(p0, p1, rimR*0.18, hw*0.14, t)
	}

	// Chrome center grease hubcap + 5 lug bolts.
	hubP0 := mbtlAdd(center, mbtlMul(t, hw*0.70))
	hubP1 := mbtlAdd(center, mbtlMul(t, hw*0.98))
	slots.chrome.addCylinderAlong(hubP0, hubP1, rimR*0.26, rimR*0.20, 12, false, true)
	for i := 0; i < 5; i++ {
		ang := rotPhase + float64(i)*2*math.Pi/5.0 + math.Pi/5.0
		dir := mbtlAdd(mbtlMul(u, math.Cos(ang)), mbtlMul(v, math.Sin(ang)))
		lug0 := mbtlAdd(mbtlAdd(center, mbtlMul(t, hw*0.70)), mbtlMul(dir, rimR*0.42))
		lug1 := mbtlAdd(lug0, mbtlMul(t, hw*0.14))
		slots.chrome.addCylinderAlong(lug0, lug1, rimR*0.055, rimR*0.050, 6, false, true)
	}
}

// mbtlAddKeelRoller adds a yellow polyurethane V-profiled keel roller mounted in a galvanized bracket.
func mbtlAddKeelRoller(slots *mbtlSlots, cx, cy, cz, rollerLen, outerR float64) {
	halfL := rollerLen * 0.5
	midR := outerR * 0.68
	// Left & right tapered halves forming a V-groove for the boat keel.
	slots.roller.addCylinderAlong(mbtlV3(cx-halfL, cy, cz), mbtlV3(cx, cy, cz), outerR, midR, 14, true, false)
	slots.roller.addCylinderAlong(mbtlV3(cx, cy, cz), mbtlV3(cx+halfL, cy, cz), midR, outerR, 14, false, true)
	// Steel spindle shaft & side bracket cheeks.
	slots.chrome.addCylinderAlong(mbtlV3(cx-halfL-0.025, cy, cz), mbtlV3(cx+halfL+0.025, cy, cz), outerR*0.18, outerR*0.18, 8, true, true)
	for _, s := range []float64{-1, 1} {
		slots.steel.addBox(cx+s*(halfL+0.012), cy-outerR*0.48, cz, 0.014, outerR*1.15, outerR*0.85)
	}
}

// mbtlAddWobbleRollerPair adds a rocker arm holding two ribbed yellow polyurethane hull rollers.
func mbtlAddWobbleRollerPair(slots *mbtlSlots, cx, cy, cz, spacing, rollerR, rollerW float64) {
	// Galvanized rocker bar + vertical mount stem.
	slots.steel.addBox(cx, cy-rollerR*0.55, cz, spacing+0.06, 0.036, 0.045)
	slots.steel.addBox(cx, cy-rollerR*1.05, cz, 0.042, rollerR*1.05, 0.042)
	for _, s := range []float64{-1, 1} {
		rx := cx + s*spacing*0.5
		p0 := mbtlV3(rx-rollerW*0.5, cy, cz)
		p1 := mbtlV3(rx+rollerW*0.5, cy, cz)
		slots.roller.addCylinderAlong(p0, p1, rollerR, rollerR, 14, true, true)
		// Subtle center rib on wobble roller.
		slots.roller.addTorus(mbtlV3(rx, cy, cz), mbtlV3(1, 0, 0), rollerR*0.92, rollerR*0.14, 14, 6)
		slots.chrome.addCylinderAlong(mbtlV3(rx-rollerW*0.62, cy, cz), mbtlV3(rx+rollerW*0.62, cy, cz), rollerR*0.20, rollerR*0.20, 8, true, true)
	}
}

// mbtlAddCouplerAndChains adds the forward ball coupler hitch, latch handle, and safety chain loops.
func mbtlAddCouplerAndChains(slots *mbtlSlots, tongueY, frontZ, beamW, beamH float64) {
	// Coupler sleeve over tongue tip.
	slots.chrome.addBox(0, tongueY+0.008, frontZ+0.07, beamW+0.018, beamH+0.018, 0.18)
	// Rounded ball socket dome at very front.
	slots.chrome.addCylinderAlong(mbtlV3(0, tongueY-beamH*0.35, frontZ+0.19), mbtlV3(0, tongueY+beamH*0.52, frontZ+0.19), 0.044, 0.034, 12, true, true)
	// Top coupler latch lever.
	slots.chrome.addOrientedBox(
		mbtlV3(0, tongueY+beamH*0.55, frontZ+0.16),
		mbtlV3(0, tongueY+beamH*0.85, frontZ+0.05),
		0.034, 0.014, mbtlV3(0, 1, 0),
	)
	// Safety chain loops hanging from tongue underside.
	for _, s := range []float64{-1, 1} {
		for k := 0; k < 3; k++ {
			cy := tongueY - beamH*0.55 - float64(k)*0.038
			cz := frontZ + 0.06 - float64(k)*0.025
			axis := mbtlV3(1, 0, 0)
			if k%2 == 1 {
				axis = mbtlV3(0, 0, 1)
			}
			slots.chrome.addTorus(mbtlV3(s*(beamW*0.48), cy, cz), axis, 0.022, 0.006, 10, 5)
		}
	}
}

// mbtlAddTongueJack adds a swivel marine tongue jack with telescoping post, side crank, and caster wheel.
func mbtlAddTongueJack(slots *mbtlSlots, sideX, tongueY, jackZ, groundY, crankAngle float64) {
	// Mounting bracket plate clamped to tongue rail.
	slots.steel.addBox(sideX*0.72, tongueY, jackZ, math.Abs(sideX)*0.65+0.05, 0.11, 0.12)
	// Outer upper jack tube.
	topY := tongueY + 0.24
	midY := groundY + 0.22
	slots.steel.addCylinderAlong(mbtlV3(sideX, midY, jackZ), mbtlV3(sideX, topY, jackZ), 0.028, 0.028, 12, true, true)
	// Inner telescoping zinc leg.
	slots.chrome.addCylinderAlong(mbtlV3(sideX, groundY+0.12, jackZ), mbtlV3(sideX, midY+0.02, jackZ), 0.021, 0.021, 10, true, false)
	// Caster fork & small hard-rubber wheel resting near ground.
	slots.steel.addBox(sideX, groundY+0.10, jackZ, 0.055, 0.06, 0.04)
	wheelR := 0.075
	wheelY := groundY + wheelR
	if wheelY > midY-0.04 {
		wheelY = midY - 0.04
	}
	slots.rubber.addCylinderAlong(mbtlV3(sideX-0.022, wheelY, jackZ), mbtlV3(sideX+0.022, wheelY, jackZ), wheelR, wheelR, 14, true, true)
	slots.chrome.addCylinderAlong(mbtlV3(sideX-0.026, wheelY, jackZ), mbtlV3(sideX+0.026, wheelY, jackZ), wheelR*0.38, wheelR*0.38, 10, true, true)

	// Top hand-crank handle.
	crankOut := mbtlV3(sideX+math.Cos(crankAngle)*0.12, topY+0.03, jackZ+math.Sin(crankAngle)*0.12)
	slots.chrome.addOrientedBox(mbtlV3(sideX, topY+0.03, jackZ), crankOut, 0.014, 0.014, mbtlV3(0, 1, 0))
	slots.hardware.addCylinderAlong(crankOut, mbtlAdd(crankOut, mbtlV3(0, 0.075, 0)), 0.014, 0.014, 8, true, true)
}

// mbtlAddWinchTower adds an angled forward bow-stop winch post, V-roller, geared winch drum, strap, and crank.
func mbtlAddWinchTower(slots *mbtlSlots, tongueY, baseZ, targetHeight, scale, crankAngle float64) {
	topY := targetHeight
	if topY < tongueY+0.42 {
		topY = tongueY + 0.42
	}
	// Angled main galvanized steel post leaning slightly rearward toward the bow.
	pBase := mbtlV3(0, tongueY+0.02, baseZ)
	pTop := mbtlV3(0, topY-0.06, baseZ-0.22*scale)
	postW := 0.072 * scale
	slots.steel.addOrientedBox(pBase, pTop, postW, postW, mbtlV3(0, 0, 1))
	// Diagonal gusset brace to tongue.
	pBrace0 := mbtlV3(0, tongueY+0.02, baseZ-0.36*scale)
	pBrace1 := mbtlV3(0, tongueY+(topY-tongueY)*0.52, baseZ-0.11*scale)
	slots.steel.addOrientedBox(pBrace0, pBrace1, postW*0.75, postW*0.75, mbtlV3(0, 0, 1))
	// U-bolt base clamp plate.
	slots.steel.addBox(0, tongueY+0.02, baseZ, postW*1.65, 0.04, postW*1.85)

	// Bow-stop Y-bracket & yellow polyurethane V-roller at top rear of post.
	rollerY := topY - 0.04
	rollerZ := baseZ - 0.34*scale
	slots.steel.addOrientedBox(pTop, mbtlV3(0, rollerY, rollerZ+0.03), postW*0.8, postW*0.6, mbtlV3(0, 1, 0))
	mbtlAddKeelRoller(slots, 0, rollerY, rollerZ, 0.16*scale, 0.055*scale)

	// Geared hand-crank winch mounted on front face of winch stand.
	winchY := topY - 0.18*scale
	winchZ := baseZ - 0.12*scale
	slots.hardware.addBox(0, winchY, winchZ, 0.13*scale, 0.14*scale, 0.15*scale)
	// Wound webbing strap spool drum.
	slots.hardware.addCylinderAlong(
		mbtlV3(-0.048*scale, winchY+0.01, winchZ+0.01),
		mbtlV3(0.048*scale, winchY+0.01, winchZ+0.01),
		0.052*scale, 0.052*scale, 14, true, true,
	)
	// Strap leader extending back toward bow stop with chrome hook.
	slots.hardware.addOrientedBox(
		mbtlV3(0, winchY+0.04*scale, winchZ),
		mbtlV3(0, rollerY-0.02, rollerZ-0.03),
		0.042*scale, 0.008, mbtlV3(0, 1, 0),
	)
	slots.chrome.addTorus(mbtlV3(0, rollerY-0.02, rollerZ-0.055), mbtlV3(1, 0, 0), 0.022*scale, 0.006*scale, 10, 5)

	// Side crank arm & grip handle.
	crankX := 0.085 * scale
	armEnd := mbtlV3(crankX, winchY+math.Sin(crankAngle)*0.16*scale, winchZ+math.Cos(crankAngle)*0.16*scale)
	slots.chrome.addOrientedBox(mbtlV3(crankX, winchY, winchZ), armEnd, 0.016*scale, 0.014*scale, mbtlV3(1, 0, 0))
	slots.hardware.addCylinderAlong(armEnd, mbtlAdd(armEnd, mbtlV3(0.085*scale, 0, 0)), 0.015*scale, 0.015*scale, 8, true, true)
}

// mbtlAddRearLights adds submersible red brake taillights, license bracket, and amber side markers.
func mbtlAddRearLights(slots *mbtlSlots, halfFrameW, frameY, rearZ, midZ float64) {
	for _, s := range []float64{-1, 1} {
		lx := s * (halfFrameW - 0.06)
		// Submersible taillight housing & red emissive lens.
		slots.hardware.addBox(lx, frameY, rearZ-0.045, 0.16, 0.095, 0.06)
		slots.taillight.addBox(lx, frameY, rearZ-0.078, 0.14, 0.075, 0.016)
		// Side amber clearance marker light near fender/mid rail.
		slots.hardware.addBox(s*(halfFrameW+0.022), frameY, midZ, 0.022, 0.036, 0.085)
		slots.marker.addBox(s*(halfFrameW+0.035), frameY, midZ, 0.010, 0.028, 0.072)
	}
	// Rear license plate holder on port side.
	slots.steel.addBox(-halfFrameW*0.42, frameY-0.09, rearZ-0.02, 0.28, 0.15, 0.012)
}

// mbtlAddGuidePosts adds twin rear vertical marine guide-on posts with chrome/light sleeves & amber top caps.
func mbtlAddGuidePosts(slots *mbtlSlots, halfW, frameY, rearZ, targetHeight float64) {
	postTop := targetHeight
	if postTop < frameY+0.75 {
		postTop = frameY + 0.75
	}
	for _, s := range []float64{-1, 1} {
		gx := s * (halfW - 0.04)
		// Horizontal L-bracket out from frame rail.
		slots.steel.addBox(s*(halfW-0.14), frameY, rearZ+0.12, 0.22, 0.045, 0.045)
		// Vertical galvanized steel core + outer guide sleeve.
		slots.steel.addCylinderAlong(mbtlV3(gx, frameY-0.02, rearZ+0.12), mbtlV3(gx, frameY+0.35, rearZ+0.12), 0.024, 0.024, 10, true, true)
		slots.chrome.addCylinderAlong(mbtlV3(gx, frameY+0.28, rearZ+0.12), mbtlV3(gx, postTop-0.05, rearZ+0.12), 0.032, 0.032, 12, true, true)
		// Top amber marker cap for dark boat-ramp backing.
		slots.marker.addCylinderAlong(mbtlV3(gx, postTop-0.05, rearZ+0.12), mbtlV3(gx, postTop, rearZ+0.12), 0.033, 0.028, 12, false, true)
	}
}

// mbtlAddSpareWheel adds a tongue-mounted spare tire and galvanized U-carrier bracket.
func mbtlAddSpareWheel(slots *mbtlSlots, sideX, frameY, spareZ, wheelR, wheelW, rotPhase float64) {
	// Carrier bracket welded/bolted to side of A-frame rail.
	slots.steel.addOrientedBox(
		mbtlV3(sideX*0.60, frameY, spareZ),
		mbtlV3(sideX, frameY+wheelR*0.62, spareZ),
		0.055, 0.045, mbtlV3(0, 0, 1),
	)
	center := mbtlV3(sideX+math.Copysign(wheelW*0.48, sideX), frameY+wheelR*0.65, spareZ)
	axis := mbtlV3(math.Copysign(1, sideX), 0.22, 0)
	mbtlAddWheel(slots, center, axis, wheelR*0.92, wheelW*0.90, 20, rotPhase)
}

// mbtlAddCarpetedBunk adds a canted longitudinal timber bunk wrapped in marine carpet with galvanized stanchions.
func mbtlAddCarpetedBunk(slots *mbtlSlots, x, frameY, bunkY, zStart, zEnd, bunkW, bunkH, cantAngle float64, numBrackets int) {
	// Compute canted cross-section via oriented box along Z with rotated up hint.
	upHint := mbtlV3(math.Sin(cantAngle), math.Cos(cantAngle), 0)
	slots.carpet.addOrientedBox(mbtlV3(x, bunkY, zStart), mbtlV3(x, bunkY, zEnd), bunkW, bunkH, upHint)
	// Galvanized steel support stanchions & swivel brackets down to crossmembers.
	if numBrackets < 2 {
		numBrackets = 2
	}
	for i := 0; i < numBrackets; i++ {
		frac := float64(i) / float64(numBrackets-1)
		bz := zStart + frac*(zEnd-zStart)
		stH := bunkY - frameY
		if stH > 0.02 {
			slots.steel.addBox(x, frameY+stH*0.5, bz, 0.045, stH, 0.055)
		}
		slots.steel.addBox(x, bunkY-bunkH*0.55, bz, bunkW*0.85, 0.018, 0.075)
	}
}

// --- Style 1: Classic Galvanized Single-Axle Boat Bunk Trailer ---

func mbtlBuildBunk(slots *mbtlSlots, width, depth, height float64, spare, guides bool, rng *mbtlRNG) {
	wheelR := math.Min(0.32, math.Max(0.24, width*0.145))
	wheelW := wheelR * 0.62
	axleY := wheelR
	frameY := axleY + 0.14
	beamW := 0.075
	beamH := 0.115

	halfW := width * 0.5
	// Wheels sit at outermost width; main A-frame rails sit inside the tires.
	wheelX := halfW - wheelW*0.5
	frameHalfW := wheelX - wheelW*0.5 - 0.12
	if frameHalfW < 0.35 {
		frameHalfW = 0.35
	}

	rearZ := -depth * 0.5
	frontZ := depth * 0.5
	// A-frame bends inward starting forward of the axle.
	axleZ := rearZ + depth*0.33
	bendZ := rearZ + depth*0.58
	tongueJoinZ := frontZ - depth*0.15

	// Main longitudinal side rails (rear straight section) + converging A-frame rails.
	for _, s := range []float64{-1, 1} {
		rx := s * frameHalfW
		slots.steel.addOrientedBox(mbtlV3(rx, frameY, rearZ), mbtlV3(rx, frameY, bendZ), beamW, beamH, mbtlV3(0, 1, 0))
		slots.steel.addOrientedBox(mbtlV3(rx, frameY, bendZ), mbtlV3(s*beamW*0.45, frameY, tongueJoinZ), beamW, beamH, mbtlV3(0, 1, 0))
	}
	// Forward central tongue box beam extending to ball coupler.
	slots.steel.addOrientedBox(mbtlV3(0, frameY, tongueJoinZ-0.18), mbtlV3(0, frameY, frontZ-0.18), beamW*1.15, beamH*1.05, mbtlV3(0, 1, 0))

	// 4 V-drop crossmembers connecting side rails.
	crossZs := []float64{rearZ + 0.06, axleZ - 0.55, axleZ + 0.55, bendZ - 0.05}
	for _, cz := range crossZs {
		dropY := frameY - 0.07
		slots.steel.addOrientedBox(mbtlV3(-frameHalfW, frameY, cz), mbtlV3(0, dropY, cz), 0.065, 0.075, mbtlV3(0, 1, 0))
		slots.steel.addOrientedBox(mbtlV3(0, dropY, cz), mbtlV3(frameHalfW, frameY, cz), 0.065, 0.075, mbtlV3(0, 1, 0))
		// Centerline keel roller on forward & rear crossmembers.
		mbtlAddKeelRoller(slots, 0, dropY+0.09, cz, 0.22, 0.052)
	}

	// Single square galvanized axle + dual leaf springs + U-bolts.
	slots.hardware.addBox(0, axleY, axleZ, wheelX*2.0-wheelW*0.35, 0.058, 0.058)
	for _, s := range []float64{-1, 1} {
		sx := s * frameHalfW
		// Leaf spring pack under frame rail.
		slots.hardware.addBox(sx, axleY+0.05, axleZ, 0.052, 0.042, 0.68)
		slots.steel.addBox(sx, frameY-0.06, axleZ-0.34, 0.065, 0.10, 0.055)
		slots.steel.addBox(sx, frameY-0.06, axleZ+0.34, 0.065, 0.10, 0.055)
		// Wheel + tire.
		mbtlAddWheel(slots, mbtlV3(s*wheelX, axleY, axleZ), mbtlV3(s, 0, 0), wheelR, wheelW, 24, rng.rangeF(0, 2*math.Pi))
		// Arched galvanized steel mudguard fender + inner splash plate + rear step pad.
		fenderR := wheelR + 0.065
		slots.steel.addFenderArch(s*wheelX, axleY, axleZ, fenderR, wheelW+0.05, 0.018, 0.12*math.Pi, 0.88*math.Pi, 18)
		slots.steel.addBox(s*(wheelX-wheelW*0.5-0.012), axleY+fenderR*0.42, axleZ, 0.014, fenderR*0.85, fenderR*1.65)
		slots.steel.addBox(s*wheelX, frameY+0.01, axleZ-fenderR-0.10, wheelW+0.04, 0.025, 0.18)
	}

	// Main outer carpeted hull bunks (canted inward 14 deg) + forward inner centering bunks.
	bunkStartZ := rearZ - 0.08
	bunkEndZ := bendZ + 0.10
	for _, s := range []float64{-1, 1} {
		mbtlAddCarpetedBunk(slots, s*frameHalfW*0.64, frameY-0.03, frameY+0.19, bunkStartZ, bunkEndZ, 0.14, 0.065, -s*0.24, 3)
		// Forward inner bow-cradle bunks.
		mbtlAddCarpetedBunk(slots, s*frameHalfW*0.28, frameY-0.04, frameY+0.12, bendZ-0.65, tongueJoinZ-0.35, 0.11, 0.055, -s*0.30, 2)
	}

	// Bow-stop winch tower on forward tongue.
	mbtlAddWinchTower(slots, frameY, tongueJoinZ+0.05, height, 1.0, rng.rangeF(-0.4, 0.8))

	// Swivel tongue jack + ball coupler hitch & safety chains.
	mbtlAddTongueJack(slots, -0.15, frameY, frontZ-0.62, 0.0, rng.rangeF(0, 2*math.Pi))
	mbtlAddCouplerAndChains(slots, frameY, frontZ-0.18, beamW*1.15, beamH*1.05)

	// Submersible rear taillights & side clearance markers.
	mbtlAddRearLights(slots, frameHalfW, frameY, rearZ, axleZ+0.48)

	if spare {
		mbtlAddSpareWheel(slots, frameHalfW*0.58, frameY, bendZ+0.42, wheelR, wheelW, rng.rangeF(0, 2*math.Pi))
	}
	if guides {
		mbtlAddGuidePosts(slots, halfW, frameY, rearZ, height)
	}
}

// --- Style 2: Heavy Tandem-Axle Offshore Yacht Roller Trailer ---

func mbtlBuildTandem(slots *mbtlSlots, width, depth, height float64, spare, guides bool, rng *mbtlRNG) {
	wheelR := math.Min(0.36, math.Max(0.28, width*0.138))
	wheelW := wheelR * 0.64
	axleY := wheelR
	frameY := axleY + 0.16
	beamW := 0.092
	beamH := 0.145

	halfW := width * 0.5
	wheelX := halfW - wheelW*0.5
	frameHalfW := wheelX - wheelW*0.5 - 0.13
	if frameHalfW < 0.45 {
		frameHalfW = 0.45
	}

	rearZ := -depth * 0.5
	frontZ := depth * 0.5
	axleCenterZ := rearZ + depth*0.34
	axleSpread := wheelR*2.28 + 0.08
	axleZ1 := axleCenterZ - axleSpread*0.5
	axleZ2 := axleCenterZ + axleSpread*0.5
	bendZ := rearZ + depth*0.62
	tongueJoinZ := frontZ - depth*0.14

	// Heavy-duty galvanized I-beam / box-tube A-frame rails with double-web flange ribs.
	for _, s := range []float64{-1, 1} {
		rx := s * frameHalfW
		slots.steel.addOrientedBox(mbtlV3(rx, frameY, rearZ), mbtlV3(rx, frameY, bendZ), beamW, beamH, mbtlV3(0, 1, 0))
		slots.steel.addOrientedBox(mbtlV3(rx, frameY, bendZ), mbtlV3(s*beamW*0.48, frameY, tongueJoinZ), beamW, beamH, mbtlV3(0, 1, 0))
	}
	// Reinforced central tongue beam.
	slots.steel.addOrientedBox(mbtlV3(0, frameY, tongueJoinZ-0.25), mbtlV3(0, frameY, frontZ-0.20), beamW*1.25, beamH*1.12, mbtlV3(0, 1, 0))

	// 5 V-drop crossmembers with centerline yellow polyurethane keel rollers.
	crossZs := []float64{
		rearZ + 0.10,
		axleZ1 - 0.55,
		axleCenterZ,
		axleZ2 + 0.55,
		bendZ - 0.05,
	}
	for _, cz := range crossZs {
		dropY := frameY - 0.09
		slots.steel.addOrientedBox(mbtlV3(-frameHalfW, frameY, cz), mbtlV3(0, dropY, cz), 0.075, 0.088, mbtlV3(0, 1, 0))
		slots.steel.addOrientedBox(mbtlV3(0, dropY, cz), mbtlV3(frameHalfW, frameY, cz), 0.075, 0.088, mbtlV3(0, 1, 0))
		mbtlAddKeelRoller(slots, 0, dropY+0.10, cz, 0.26, 0.060)
	}

	// Dual tandem axles, equalizer leaf springs, 4 wheels, and long tandem teardrop fenders.
	for _, az := range []float64{axleZ1, axleZ2} {
		slots.hardware.addBox(0, axleY, az, wheelX*2.0-wheelW*0.32, 0.068, 0.068)
		for _, s := range []float64{-1, 1} {
			mbtlAddWheel(slots, mbtlV3(s*wheelX, axleY, az), mbtlV3(s, 0, 0), wheelR, wheelW, 24, rng.rangeF(0, 2*math.Pi))
		}
	}
	fenderR := wheelR + 0.07
	for _, s := range []float64{-1, 1} {
		sx := s * frameHalfW
		// Tandem leaf spring + central equalizer bar.
		slots.hardware.addBox(sx, axleY+0.055, axleZ1, 0.058, 0.048, 0.62)
		slots.hardware.addBox(sx, axleY+0.055, axleZ2, 0.058, 0.048, 0.62)
		slots.steel.addBox(sx, axleY+0.09, axleCenterZ, 0.075, 0.09, 0.24)

		// Tandem fender: front & rear quarter-arches joined by a flat top deck + inner splash shield.
		slots.steel.addFenderArch(s*wheelX, axleY, axleZ2, fenderR, wheelW+0.06, 0.020, 0.10*math.Pi, 0.50*math.Pi, 10)
		slots.steel.addFenderArch(s*wheelX, axleY, axleZ1, fenderR, wheelW+0.06, 0.020, 0.50*math.Pi, 0.90*math.Pi, 10)
		// Flat top bridge between the two wheel arches.
		slots.steel.addBox(s*wheelX, axleY+fenderR+0.010, axleCenterZ, wheelW+0.06, 0.020, axleSpread+0.02)
		// Inner fender splash wall.
		slots.steel.addBox(s*(wheelX-wheelW*0.5-0.014), axleY+fenderR*0.44, axleCenterZ, 0.016, fenderR*0.88, axleSpread+fenderR*1.75)
		// Front & rear fender step pads.
		slots.steel.addBox(s*wheelX, frameY+0.01, axleZ1-fenderR-0.11, wheelW+0.05, 0.028, 0.20)
		slots.steel.addBox(s*wheelX, frameY+0.01, axleZ2+fenderR+0.11, wheelW+0.05, 0.028, 0.20)
	}

	// Rows of articulated yellow polyurethane wobble hull rollers (4 banks per side).
	rollerBankZs := []float64{rearZ + 0.35, axleZ1 - 0.15, axleZ2 + 0.15, bendZ - 0.35}
	for idx, rz := range rollerBankZs {
		// Taper inward slightly near the forward bow section.
		latFrac := 0.62
		if idx == len(rollerBankZs)-1 {
			latFrac = 0.44
		}
		for _, s := range []float64{-1, 1} {
			mbtlAddWobbleRollerPair(slots, s*frameHalfW*latFrac, frameY+0.21, rz, 0.22, 0.068, 0.085)
		}
	}
	// Longitudinal galvanized roller carrier rails beneath the outer wobble banks.
	for _, s := range []float64{-1, 1} {
		slots.steel.addOrientedBox(
			mbtlV3(s*frameHalfW*0.62, frameY+0.09, rearZ+0.22),
			mbtlV3(s*frameHalfW*0.62, frameY+0.09, axleZ2+0.30),
			0.055, 0.055, mbtlV3(0, 1, 0),
		)
	}

	// Heavy-duty bow-stop winch tower + boarding step on tongue.
	mbtlAddWinchTower(slots, frameY, tongueJoinZ+0.08, height, 1.18, rng.rangeF(-0.4, 0.8))
	slots.steel.addBox(0, frameY+0.06, tongueJoinZ+0.42, 0.32, 0.03, 0.18)

	// Heavy tongue jack + coupler & chains.
	mbtlAddTongueJack(slots, -0.17, frameY, frontZ-0.68, 0.0, rng.rangeF(0, 2*math.Pi))
	mbtlAddCouplerAndChains(slots, frameY, frontZ-0.20, beamW*1.25, beamH*1.12)

	// Rear submersible taillights & amber clearance markers.
	mbtlAddRearLights(slots, frameHalfW, frameY, rearZ, axleCenterZ)

	if spare {
		mbtlAddSpareWheel(slots, frameHalfW*0.56, frameY, bendZ+0.55, wheelR, wheelW, rng.rangeF(0, 2*math.Pi))
	}
	if guides {
		mbtlAddGuidePosts(slots, halfW, frameY, rearZ, height)
	}
}

// --- Style 3: Compact Jet-Ski / PWC Single-Rail Galvanized Dolly Trailer ---

func mbtlBuildJetski(slots *mbtlSlots, width, depth, height float64, spare, guides bool, rng *mbtlRNG) {
	wheelR := math.Min(0.24, math.Max(0.17, width*0.145))
	wheelW := wheelR * 0.78 // wider balloon tires for soft boat-ramp sand/gravel
	axleY := wheelR
	frameY := axleY + 0.11
	beamW := 0.060
	beamH := 0.082

	halfW := width * 0.5
	wheelX := halfW - wheelW*0.5
	subHalfW := wheelX - wheelW*0.5 - 0.09
	if subHalfW < 0.24 {
		subHalfW = 0.24
	}

	rearZ := -depth * 0.5
	frontZ := depth * 0.5
	axleZ := rearZ + depth*0.36
	yForkZ := rearZ + depth*0.56

	// Central single-rail galvanized spine beam running full length.
	slots.steel.addOrientedBox(mbtlV3(0, frameY, rearZ+0.06), mbtlV3(0, frameY, frontZ-0.16), beamW, beamH, mbtlV3(0, 1, 0))
	// Compact Y-fork rear subframe rails framing the PWC bunk cradle.
	for _, s := range []float64{-1, 1} {
		slots.steel.addOrientedBox(mbtlV3(s*subHalfW, frameY, rearZ), mbtlV3(s*subHalfW, frameY, axleZ+0.25), beamW*0.85, beamH*0.85, mbtlV3(0, 1, 0))
		slots.steel.addOrientedBox(mbtlV3(s*subHalfW, frameY, axleZ+0.25), mbtlV3(0, frameY, yForkZ), beamW*0.85, beamH*0.85, mbtlV3(0, 1, 0))
	}
	// 2 straight rear crossmembers.
	for _, cz := range []float64{rearZ + 0.05, axleZ + 0.22} {
		slots.steel.addBox(0, frameY-0.015, cz, subHalfW*2.0, 0.055, 0.055)
	}

	// Single compact axle, leaf springs, balloon tires & mini fenders.
	slots.hardware.addBox(0, axleY, axleZ, wheelX*2.0-wheelW*0.35, 0.045, 0.045)
	for _, s := range []float64{-1, 1} {
		slots.hardware.addBox(s*subHalfW, axleY+0.04, axleZ, 0.040, 0.032, 0.48)
		mbtlAddWheel(slots, mbtlV3(s*wheelX, axleY, axleZ), mbtlV3(s, 0, 0), wheelR, wheelW, 20, rng.rangeF(0, 2*math.Pi))
		fenderR := wheelR + 0.048
		slots.steel.addFenderArch(s*wheelX, axleY, axleZ, fenderR, wheelW+0.04, 0.014, 0.14*math.Pi, 0.86*math.Pi, 14)
	}

	// Low-profile carpeted longitudinal twin PWC hull bunks.
	for _, s := range []float64{-1, 1} {
		mbtlAddCarpetedBunk(slots, s*subHalfW*0.58, frameY, frameY+0.13, rearZ-0.04, yForkZ-0.08, 0.105, 0.050, -s*0.18, 2)
	}

	// Compact bow winch tower with polyurethane bow stop & mini winch.
	mbtlAddWinchTower(slots, frameY, yForkZ+0.28, height, 0.78, rng.rangeF(-0.4, 0.8))

	// Compact tongue jack stand + ball coupler & chains.
	mbtlAddTongueJack(slots, -0.11, frameY, frontZ-0.46, 0.0, rng.rangeF(0, 2*math.Pi))
	mbtlAddCouplerAndChains(slots, frameY, frontZ-0.16, beamW, beamH)

	// Compact rear submersible taillights & amber markers.
	mbtlAddRearLights(slots, subHalfW, frameY, rearZ, axleZ+0.28)

	if spare {
		mbtlAddSpareWheel(slots, subHalfW*0.72, frameY, yForkZ+0.08, wheelR, wheelW, rng.rangeF(0, 2*math.Pi))
	}
	if guides {
		mbtlAddGuidePosts(slots, halfW, frameY, rearZ, height)
	}
}

// --- Scene assembly & GLB export ---

func mbtlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbtlBuildBoatTrailer(opts mbtlOptions) (*scenemodel.Built, mbtlReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbtlDefaultStyle
	}
	if !mbtlValidStyle(style) {
		return nil, mbtlReport{}, fmt.Errorf("gen mesh boattrailer: invalid style %q", style)
	}

	defW, defD, defH := mbtlDefaultDims(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return nil, mbtlReport{}, fmt.Errorf("gen mesh boattrailer: invalid width %v", width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return nil, mbtlReport{}, fmt.Errorf("gen mesh boattrailer: invalid depth %v", depth)
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return nil, mbtlReport{}, fmt.Errorf("gen mesh boattrailer: invalid height %v", height)
	}

	spare := style == "tandem"
	if opts.Spare != nil {
		spare = *opts.Spare
	}
	guides := style == "tandem"
	if opts.Guides != nil {
		guides = *opts.Guides
	}

	rng := mbtlNewRNG(opts.Seed)
	slots := mbtlNewSlots()

	switch style {
	case "bunk":
		mbtlBuildBunk(slots, width, depth, height, spare, guides, rng)
	case "tandem":
		mbtlBuildTandem(slots, width, depth, height, spare, guides, rng)
	case "jetski":
		mbtlBuildJetski(slots, width, depth, height, spare, guides, rng)
	}

	// Ground cleanly on y=0.
	minY := math.Inf(1)
	for _, sub := range slots.all() {
		for _, pos := range sub.positions {
			if y := float64(pos.Y); y < minY {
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

	matDefs := []struct {
		sub *mbtlSubmesh
		mat scenemodel.Material
	}{
		{
			sub: slots.steel,
			mat: scenemodel.Material{
				Name:      "boattrailer_galvanized_steel",
				BaseColor: math3d.Vec4{X: 0.71, Y: 0.74, Z: 0.76, W: 1},
				Roughness: 0.36,
				Metallic:  0.86,
			},
		},
		{
			sub: slots.carpet,
			mat: scenemodel.Material{
				Name:      "boattrailer_marine_carpet",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.21, W: 1},
				Roughness: 0.92,
				Metallic:  0.02,
			},
		},
		{
			sub: slots.rubber,
			mat: scenemodel.Material{
				Name:        "boattrailer_rubber_tire",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.10, Y: 0.105, Z: 0.11, W: 1},
				Roughness:   0.88,
				Metallic:    0.02,
			},
		},
		{
			sub: slots.roller,
			mat: scenemodel.Material{
				Name:      "boattrailer_poly_roller",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.69, Z: 0.09, W: 1},
				Roughness: 0.42,
				Metallic:  0.04,
			},
		},
		{
			sub: slots.chrome,
			mat: scenemodel.Material{
				Name:      "boattrailer_chrome_rim",
				BaseColor: math3d.Vec4{X: 0.85, Y: 0.87, Z: 0.90, W: 1},
				Roughness: 0.16,
				Metallic:  0.94,
			},
		},
		{
			sub: slots.hardware,
			mat: scenemodel.Material{
				Name:      "boattrailer_dark_hardware",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1},
				Roughness: 0.52,
				Metallic:  0.55,
			},
		},
		{
			sub: slots.taillight,
			mat: scenemodel.Material{
				Name:      "boattrailer_red_taillight",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.12, Z: 0.12, W: 1},
				Emissive:  math3d.Vec3{X: 1.80, Y: 0.18, Z: 0.14},
				Roughness: 0.14,
				Metallic:  0.06,
			},
		},
		{
			sub: slots.marker,
			mat: scenemodel.Material{
				Name:      "boattrailer_amber_marker",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.61, Z: 0.08, W: 1},
				Emissive:  math3d.Vec3{X: 1.65, Y: 0.95, Z: 0.12},
				Roughness: 0.16,
				Metallic:  0.06,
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("boattrailer")
	if err := root.AddChild(node); err != nil {
		return nil, mbtlReport{}, fmt.Errorf("gen mesh boattrailer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"boattrailer": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "boattrailer",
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

	rep := mbtlReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Spare:     spare,
		Guides:    guides,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbtlCleanVec3(bMin),
		BoundsMax: mbtlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbtlWriteGLB(outPath string, opts mbtlOptions) (mbtlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbtlReport{}, errors.New("gen mesh boattrailer: output path is required")
	}
	built, rep, err := mbtlBuildBoatTrailer(opts)
	if err != nil {
		return mbtlReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbtlReport{}, fmt.Errorf("gen mesh boattrailer: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbtlReport{}, fmt.Errorf("gen mesh boattrailer: mkdir: %w", err)
	}
	if err := mbtlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbtlReport{}, fmt.Errorf("gen mesh boattrailer: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbtlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshboattrailer-*.tmp")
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
