package meshgo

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

var MeshgondolaboatCommand = &clikit.Command{
	Name:    "meshgondolaboat",
	Summary: "Generate procedural Venetian canal gondola GLBs (classic, felze, festival, venetian)",
	Define:  mgndbDefine,
}

const (
	mgndbStyleClassic  = "classic"
	mgndbStyleFelze    = "felze"
	mgndbStyleFestival = "festival"

	mgndbDefaultStyle = mgndbStyleClassic
	mgndbDefaultLit   = true
	mgndbDefaultSeed  = int64(1)
)

type mgndbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mgndbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgndbResult struct {
	clikit.Result
	mgndbReport
}

func mgndbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
		canal   mgondFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgndbDefaultStyle, "Venetian gondola `style`: classic, felze, or festival, or venetian for the black lacquered canal boat that takes -seats, -segments and the color flags instead of -lit")
	fs.Float64Var(&width, "width", 0, "overall hull beam `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall hull `depth` (length) in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall gondola `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", mgndbDefaultLit, "illuminate ornate bow brass lantern and festival lamps with emissive glow")
	fs.Int64Var(&seed, "seed", mgndbDefaultSeed, "deterministic PRNG `seed` for plank, tuft, and tassel micro-variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	canal.define(fs, mgondBoatStyle, false)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gondolaboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gondolaboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})
		if style == mgondBoatStyle {
			if visited["lit"] {
				return clikit.Usagef("-lit does not apply to -style %s", style)
			}
			return mgondRun(a, mgondArgs{
				style: style, preset: mgondBoatStyle, command: "meshgondolaboat", lengthFlag: "depth", widthFlag: "width",
				length: mgondPick(visited, "depth", depth), width: mgondPick(visited, "width", width), height: mgondPick(visited, "height", height),
				seed: seed, out: outPath, asJSON: asJSON, flags: canal,
			})
		}
		if !mgndbValidStyle(style) {
			return clikit.Usagef("-style must be classic, felze, festival, or venetian, got %q", style)
		}
		for _, name := range mgondShared {
			if visited[name] {
				return clikit.Usagef("-%s applies to -style %s only", name, mgondBoatStyle)
			}
		}

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mgndbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mgndbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgndbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgondolaboat"},
			mgndbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgndbValidStyle(s string) bool {
	switch s {
	case mgndbStyleClassic, mgndbStyleFelze, mgndbStyleFestival:
		return true
	default:
		return false
	}
}

func mgndbDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case mgndbStyleFelze:
		return 1.48, 11.00, 2.05
	case mgndbStyleFestival:
		return 1.56, 11.40, 2.35
	default: // classic
		return 1.42, 10.80, 1.55
	}
}

// --- Vector math & deterministic PRNG ---

type mgndbVec3 struct {
	x, y, z float64
}

func mgndbV3(x, y, z float64) mgndbVec3 {
	return mgndbVec3{x: x, y: y, z: z}
}

func mgndbAdd(a, b mgndbVec3) mgndbVec3 {
	return mgndbVec3{x: a.x + b.x, y: a.y + b.y, z: a.z + b.z}
}

func mgndbSub(a, b mgndbVec3) mgndbVec3 {
	return mgndbVec3{x: a.x - b.x, y: a.y - b.y, z: a.z - b.z}
}

func mgndbMul(a mgndbVec3, s float64) mgndbVec3 {
	return mgndbVec3{x: a.x * s, y: a.y * s, z: a.z * s}
}

func mgndbCross(a, b mgndbVec3) mgndbVec3 {
	return mgndbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mgndbDot(a, b mgndbVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mgndbLen(a mgndbVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mgndbNorm(a mgndbVec3) mgndbVec3 {
	l := mgndbLen(a)
	if l < 1e-12 {
		return mgndbVec3{x: 0, y: 1, z: 0}
	}
	return mgndbVec3{x: a.x / l, y: a.y / l, z: a.z / l}
}

func mgndbBasis(dir mgndbVec3) (t, u, v mgndbVec3) {
	t = mgndbNorm(dir)
	ref := mgndbV3(0, 1, 0)
	if math.Abs(mgndbDot(t, ref)) > 0.95 {
		ref = mgndbV3(1, 0, 0)
	}
	u = mgndbNorm(mgndbCross(ref, t))
	v = mgndbNorm(mgndbCross(t, u))
	return t, u, v
}

func mgndbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mgndbLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mgndbCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mgndbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgndbCleanFloat(v[0]), mgndbCleanFloat(v[1]), mgndbCleanFloat(v[2])}
}

// mgndbRNG is a deterministic splitmix64 PRNG.
type mgndbRNG struct {
	state uint64
}

func mgndbNewRNG(seed int64) *mgndbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mgndbRNG{state: s}
}

func (r *mgndbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgndbRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mgndbRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

// --- Submesh & procedural geometry primitives ---

type mgndbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgndbSubmesh) addVertex(p, n mgndbVec3, u, v float64) uint32 {
	nn := mgndbNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgndbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgndbSubmesh) addQuad(a, b, c, d, n mgndbVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mgndbSubmesh) addQuadAuto(a, b, c, d mgndbVec3, u0, v0, u1, v1 float64) {
	n := mgndbCross(mgndbSub(b, a), mgndbSub(c, a))
	if mgndbLen(n) < 1e-12 {
		n = mgndbCross(mgndbSub(c, a), mgndbSub(d, a))
	}
	if mgndbLen(n) < 1e-12 {
		return
	}
	m.addQuad(a, b, c, d, mgndbNorm(n), u0, v0, u1, v1)
}

func (m *mgndbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	m.addQuad(mgndbV3(x0, y0, z1), mgndbV3(x1, y0, z1), mgndbV3(x1, y1, z1), mgndbV3(x0, y1, z1), mgndbV3(0, 0, 1), 0, 0, sx, sy)
	m.addQuad(mgndbV3(x1, y0, z0), mgndbV3(x0, y0, z0), mgndbV3(x0, y1, z0), mgndbV3(x1, y1, z0), mgndbV3(0, 0, -1), 0, 0, sx, sy)
	m.addQuad(mgndbV3(x1, y0, z1), mgndbV3(x1, y0, z0), mgndbV3(x1, y1, z0), mgndbV3(x1, y1, z1), mgndbV3(1, 0, 0), 0, 0, sz, sy)
	m.addQuad(mgndbV3(x0, y0, z0), mgndbV3(x0, y0, z1), mgndbV3(x0, y1, z1), mgndbV3(x0, y1, z0), mgndbV3(-1, 0, 0), 0, 0, sz, sy)
	m.addQuad(mgndbV3(x0, y1, z1), mgndbV3(x1, y1, z1), mgndbV3(x1, y1, z0), mgndbV3(x0, y1, z0), mgndbV3(0, 1, 0), 0, 0, sx, sz)
	m.addQuad(mgndbV3(x0, y0, z0), mgndbV3(x1, y0, z0), mgndbV3(x1, y0, z1), mgndbV3(x0, y0, z1), mgndbV3(0, -1, 0), 0, 0, sx, sz)
}

func (m *mgndbSubmesh) addOrientedBox(p0, p1 mgndbVec3, w, h float64, upHint mgndbVec3) {
	seg := mgndbSub(p1, p0)
	length := mgndbLen(seg)
	if length < 1e-6 || w <= 0 || h <= 0 {
		return
	}
	fwd := mgndbMul(seg, 1.0/length)
	up := mgndbNorm(upHint)
	if math.Abs(mgndbDot(fwd, up)) > 0.96 {
		up = mgndbV3(1, 0, 0)
		if math.Abs(mgndbDot(fwd, up)) > 0.96 {
			up = mgndbV3(0, 0, 1)
		}
	}
	right := mgndbNorm(mgndbCross(up, fwd))
	trueUp := mgndbNorm(mgndbCross(fwd, right))

	rw := mgndbMul(right, w*0.5)
	uh := mgndbMul(trueUp, h*0.5)

	c000 := mgndbSub(mgndbSub(p0, rw), uh)
	c010 := mgndbAdd(mgndbSub(p0, rw), uh)
	c011 := mgndbAdd(mgndbAdd(p0, rw), uh)
	c001 := mgndbSub(mgndbAdd(p0, rw), uh)

	c100 := mgndbSub(mgndbSub(p1, rw), uh)
	c110 := mgndbAdd(mgndbSub(p1, rw), uh)
	c111 := mgndbAdd(mgndbAdd(p1, rw), uh)
	c101 := mgndbSub(mgndbAdd(p1, rw), uh)

	m.addQuad(c101, c001, c011, c111, right, length, 0, 0, h)
	m.addQuad(c000, c100, c110, c010, mgndbMul(right, -1), length, 0, 0, h)
	m.addQuad(c011, c010, c110, c111, trueUp, w, 0, 0, length)
	m.addQuad(c001, c000, c100, c101, mgndbMul(trueUp, -1), 0, 0, w, length)
	m.addQuad(c100, c101, c111, c110, fwd, w, 0, 0, h)
	m.addQuad(c001, c000, c010, c011, mgndbMul(fwd, -1), w, 0, 0, h)
}

func (m *mgndbSubmesh) addCylinderAlong(p0, p1 mgndbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	seg := mgndbSub(p1, p0)
	length := mgndbLen(seg)
	if length < 1e-6 || segs < 3 {
		return
	}
	t, u, v := mgndbBasis(seg)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mgndbAdd(mgndbMul(u, ca), mgndbMul(v, sa))
		n := mgndbNorm(mgndbAdd(radial, mgndbMul(t, slope)))

		v0 := mgndbAdd(p0, mgndbMul(radial, r0))
		v1 := mgndbAdd(p1, mgndbMul(radial, r1))
		ring0[i] = m.addVertex(v0, n, frac, 0)
		ring1[i] = m.addVertex(v1, n, frac, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mgndbMul(t, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mgndbAdd(mgndbMul(u, ca), mgndbMul(v, sa))
			capVerts[i] = m.addVertex(mgndbAdd(p0, mgndbMul(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radial := mgndbAdd(mgndbMul(u, ca), mgndbMul(v, sa))
			capVerts[i] = m.addVertex(mgndbAdd(p1, mgndbMul(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capVerts[i], capVerts[j])
		}
	}
}

func (m *mgndbSubmesh) addSphere(center mgndbVec3, rx, ry, rz float64, stacks, slices int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || stacks < 3 || slices < 4 {
		return
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			p := mgndbV3(center.x+dx*rx, center.y+dy*ry, center.z+dz*rz)
			n := mgndbNorm(mgndbV3(dx/rx, dy/ry, dz/rz))
			grid[i][j] = m.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a, b := grid[i][j], grid[i+1][j]
			c, d := grid[i+1][j+1], grid[i][j+1]
			if i > 0 {
				m.addTri(a, d, b)
			}
			if i < stacks-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

func (m *mgndbSubmesh) addTubePath(pts []mgndbVec3, radii []float64, segs int, capEnds bool) {
	if len(pts) < 2 || len(pts) != len(radii) || segs < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		c0 := capEnds && i == 0
		c1 := capEnds && i == len(pts)-2
		m.addCylinderAlong(pts[i], pts[i+1], radii[i], radii[i+1], segs, c0, c1)
	}
}

// --- Material slots ---

type mgndbSlots struct {
	lacquer *mgndbSubmesh
	walnut  *mgndbSubmesh
	ferro   *mgndbSubmesh
	brass   *mgndbSubmesh
	velvet  *mgndbSubmesh
	drape   *mgndbSubmesh
	brocade *mgndbSubmesh
	glass   *mgndbSubmesh
}

func mgndbNewSlots() *mgndbSlots {
	return &mgndbSlots{
		lacquer: &mgndbSubmesh{},
		walnut:  &mgndbSubmesh{},
		ferro:   &mgndbSubmesh{},
		brass:   &mgndbSubmesh{},
		velvet:  &mgndbSubmesh{},
		drape:   &mgndbSubmesh{},
		brocade: &mgndbSubmesh{},
		glass:   &mgndbSubmesh{},
	}
}

func (s *mgndbSlots) all() []*mgndbSubmesh {
	return []*mgndbSubmesh{s.lacquer, s.walnut, s.ferro, s.brass, s.velvet, s.drape, s.brocade, s.glass}
}

// --- Venetian gondola hull profile helpers ---

type mgndbHullMetrics struct {
	width  float64
	depth  float64
	hullH  float64
	totalH float64
	halfD  float64
	wallT  float64
	floorY float64
	cockZ0 float64
	cockZ1 float64
}

func mgndbNewHullMetrics(style string, width, depth, height float64) mgndbHullMetrics {
	// Hull depth (gunwale height amidships) scales with overall height but keeps sleek Venetian proportions.
	hullRatio := 0.36
	if style == mgndbStyleFelze {
		hullRatio = 0.28
	} else if style == mgndbStyleFestival {
		hullRatio = 0.25
	}
	hullH := mgndbClamp(height*hullRatio, 0.38, 0.72)
	return mgndbHullMetrics{
		width:  width,
		depth:  depth,
		hullH:  hullH,
		totalH: height,
		halfD:  depth * 0.5,
		wallT:  mgndbClamp(width*0.032, 0.035, 0.06),
		floorY: 0.08,
		cockZ0: -depth * 0.23,
		cockZ1: depth * 0.22,
	}
}

// halfBeam returns half the hull width at normalized longitudinal station t in [0, 1] (0=stern, 1=bow).
func (hm mgndbHullMetrics) halfBeam(t float64) float64 {
	t = mgndbClamp(t, 0, 1)
	// Slightly fuller aft of midships, tapering cleanly to slender upturned bow and stern stems.
	s := math.Sin(math.Pi * t)
	fullness := math.Pow(math.Max(s, 0), 0.78)
	bias := 1.0 + 0.06*math.Sin(2*math.Pi*t)
	return math.Max(0.018, hm.width*0.5*fullness*bias)
}

// keelY returns the bottom keel height at normalized station t in [0, 1].
func (hm mgndbHullMetrics) keelY(t float64) float64 {
	t = mgndbClamp(t, 0, 1)
	// Flat-bottomed central third, sweeping smoothly up into bow and stern rocker.
	d := (t - 0.5) * 2.0 // [-1, 1]
	absD := math.Abs(d)
	if absD < 0.26 {
		return 0.0
	}
	u := (absD - 0.26) / 0.74
	rocker := u * u * u
	if d < 0 {
		// Stern rises slightly higher than bow.
		return rocker * hm.hullH * 1.12
	}
	return rocker * hm.hullH * 0.96
}

// sheerY returns the gunwale sheer height at normalized station t in [0, 1].
func (hm mgndbHullMetrics) sheerY(t float64) float64 {
	t = mgndbClamp(t, 0, 1)
	d := (t - 0.5) * 2.0
	u := d * d
	lift := u * u
	if d < 0 {
		return hm.hullH * (0.94 + 1.08*lift)
	}
	return hm.hullH * (0.92 + 0.94*lift)
}

// zAt converts normalized station t in [0, 1] to world Z coordinate.
func (hm mgndbHullMetrics) zAt(t float64) float64 {
	return (t - 0.5) * hm.depth
}

// tAt converts world Z coordinate to normalized station t in [0, 1].
func (hm mgndbHullMetrics) tAt(z float64) float64 {
	return mgndbClamp((z/hm.depth)+0.5, 0, 1)
}

// --- Hull & decking builder ---

func mgndbBuildHull(slots *mgndbSlots, hm mgndbHullMetrics, style string, rng *mgndbRNG) {
	const nZ = 36
	const nProf = 7 // cross-section points from port gunwale -> port chine -> keel -> stbd chine -> stbd gunwale

	outer := make([][]mgndbVec3, nZ+1)
	inner := make([][]mgndbVec3, nZ+1)

	for i := 0; i <= nZ; i++ {
		t := float64(i) / float64(nZ)
		z := hm.zAt(t)
		hb := hm.halfBeam(t)
		ky := hm.keelY(t)
		sy := hm.sheerY(t)
		if sy < ky+0.09 {
			sy = ky + 0.09
		}
		// Flat bottom width narrows near bow and stern.
		chineFrac := 0.56 * math.Sin(math.Pi*t)
		if chineFrac < 0.15 {
			chineFrac = 0.15
		}
		hbBot := hb * chineFrac
		midY := mgndbLerp(ky, sy, 0.45)
		hbMid := hb * 0.88

		// Outer cross-section (port top -> port mid -> port chine -> keel -> stbd chine -> stbd mid -> stbd top).
		outer[i] = []mgndbVec3{
			mgndbV3(-hb, sy, z),
			mgndbV3(-hbMid, midY, z),
			mgndbV3(-hbBot, ky+0.02, z),
			mgndbV3(0, ky, z),
			mgndbV3(hbBot, ky+0.02, z),
			mgndbV3(hbMid, midY, z),
			mgndbV3(hb, sy, z),
		}

		// Inner cross-section inset by wall thickness.
		wt := math.Min(hm.wallT, hb*0.42)
		inTop := math.Max(0.006, hb-wt)
		inMid := math.Max(0.005, hbMid-wt)
		inBot := math.Max(0.004, hbBot-wt*0.7)
		inKy := ky + wt*0.75
		inMidY := math.Max(inKy+0.02, midY+wt*0.25)

		inner[i] = []mgndbVec3{
			mgndbV3(-inTop, sy, z),
			mgndbV3(-inMid, inMidY, z),
			mgndbV3(-inBot, inKy+0.015, z),
			mgndbV3(0, inKy, z),
			mgndbV3(inBot, inKy+0.015, z),
			mgndbV3(inMid, inMidY, z),
			mgndbV3(inTop, sy, z),
		}
	}

	// Loft outer hull skin (outward normals) and inner hull skin (inward normals) plus gunwale cap strips.
	for i := 0; i < nZ; i++ {
		u0 := float64(i) / float64(nZ) * 4.0
		u1 := float64(i+1) / float64(nZ) * 4.0
		for j := 0; j < nProf-1; j++ {
			v0 := float64(j) / float64(nProf-1)
			v1 := float64(j+1) / float64(nProf-1)
			// Outer hull face
			slots.lacquer.addQuadAuto(outer[i][j], outer[i][j+1], outer[i+1][j+1], outer[i+1][j], u0, v0, u1, v1)
			// Inner hull face (reversed winding)
			slots.lacquer.addQuadAuto(inner[i][j+1], inner[i][j], inner[i+1][j], inner[i+1][j+1], u0, v0, u1, v1)
		}
		// Port gunwale top cap (index 0)
		slots.lacquer.addQuadAuto(outer[i][0], outer[i+1][0], inner[i+1][0], inner[i][0], u0, 0, u1, 1)
		// Starboard gunwale top cap (index nProf-1)
		last := nProf - 1
		slots.lacquer.addQuadAuto(inner[i][last], inner[i+1][last], outer[i+1][last], outer[i][last], u0, 0, u1, 1)
	}

	// Cap stern (i=0) and bow (i=nZ) stem ends cleanly.
	for j := 0; j < nProf-1; j++ {
		slots.lacquer.addQuadAuto(outer[0][j+1], outer[0][j], inner[0][j], inner[0][j+1], 0, 0, 1, 1)
		slots.lacquer.addQuadAuto(outer[nZ][j], outer[nZ][j+1], inner[nZ][j+1], inner[nZ][j], 0, 0, 1, 1)
	}

	// Raised sheer rubbing strake / gilded molding along port and starboard gunwales.
	for _, side := range []float64{-1, 1} {
		for i := 2; i < nZ-2; i++ {
			t0 := float64(i) / float64(nZ)
			t1 := float64(i+1) / float64(nZ)
			p0 := mgndbV3(side*(hm.halfBeam(t0)+0.008), hm.sheerY(t0)-0.025, hm.zAt(t0))
			p1 := mgndbV3(side*(hm.halfBeam(t1)+0.008), hm.sheerY(t1)-0.025, hm.zAt(t1))
			if style == mgndbStyleClassic || style == mgndbStyleFestival {
				slots.brass.addOrientedBox(p0, p1, 0.018, 0.022, mgndbV3(0, 1, 0))
			} else {
				slots.lacquer.addOrientedBox(p0, p1, 0.022, 0.028, mgndbV3(0, 1, 0))
			}
		}
	}

	// Internal transverse walnut hull ribs (corbe) along cockpit floor.
	for k := 0; k < 11; k++ {
		z := mgndbLerp(hm.cockZ0-hm.depth*0.04, hm.cockZ1+hm.depth*0.04, float64(k)/10.0)
		t := hm.tAt(z)
		hb := math.Max(0.18, hm.halfBeam(t)*0.72)
		ky := hm.keelY(t) + hm.wallT*0.75
		slots.walnut.addBox(0, ky+0.02, z, hb*2, 0.032, 0.042)
	}

	// Longitudinal walnut floorboards (paglioli) in cockpit.
	const numPlanks = 7
	plankLen := (hm.cockZ1 - hm.cockZ0) + hm.depth*0.08
	cockMidZ := (hm.cockZ0 + hm.cockZ1) * 0.5
	floorW := hm.width * 0.54
	plankW := floorW / float64(numPlanks)
	for p := 0; p < numPlanks; p++ {
		px := -floorW*0.5 + (float64(p)+0.5)*plankW
		jitterY := rng.rangeF(-0.002, 0.002)
		slots.walnut.addBox(px, hm.floorY+jitterY, cockMidZ, plankW*0.90, 0.024, plankLen)
	}

	// Forward covered foredeck (trasto) from cockpit front to bow.
	mgndbBuildDeckSection(slots, hm, hm.tAt(hm.cockZ1), 0.94, 12, true)
	// Aft covered deck leading to raised gondolier standing deck (poppa).
	mgndbBuildDeckSection(slots, hm, 0.06, hm.tAt(hm.cockZ0), 12, false)

	// Carved lacquered foredeck & aft-deck coaming arches (trasto & banda).
	for _, zCoam := range []float64{hm.cockZ1, hm.cockZ0} {
		t := hm.tAt(zCoam)
		hb := hm.halfBeam(t) - hm.wallT*0.5
		sy := hm.sheerY(t)
		slots.lacquer.addBox(0, sy+0.015, zCoam, hb*2.0, 0.055, 0.07)
		slots.brass.addBox(0, sy+0.045, zCoam, hb*1.85, 0.014, 0.022)
	}

	// Stern iron scroll ornament (risso) curving up from the stern tip.
	sternZ := hm.zAt(0.01)
	sternY := hm.sheerY(0.01)
	rissoPts := []mgndbVec3{
		mgndbV3(0, sternY-0.02, sternZ+0.06),
		mgndbV3(0, sternY+0.08, sternZ-0.04),
		mgndbV3(0, sternY+0.20, sternZ-0.10),
		mgndbV3(0, sternY+0.28, sternZ-0.05),
		mgndbV3(0, sternY+0.24, sternZ+0.02),
	}
	rissoRad := []float64{0.022, 0.020, 0.017, 0.014, 0.010}
	slots.ferro.addTubePath(rissoPts, rissoRad, 8, true)
}

func mgndbBuildDeckSection(slots *mgndbSlots, hm mgndbHullMetrics, tStart, tEnd float64, segs int, isBow bool) {
	for i := 0; i < segs; i++ {
		f0 := float64(i) / float64(segs)
		f1 := float64(i+1) / float64(segs)
		t0 := mgndbLerp(tStart, tEnd, f0)
		t1 := mgndbLerp(tStart, tEnd, f1)
		z0, z1 := hm.zAt(t0), hm.zAt(t1)
		w0 := math.Max(0.02, hm.halfBeam(t0)-hm.wallT*0.65)
		w1 := math.Max(0.02, hm.halfBeam(t1)-hm.wallT*0.65)
		y0 := hm.sheerY(t0) - 0.018
		y1 := hm.sheerY(t1) - 0.018
		crown0 := 0.032 * math.Min(1.0, w0/(hm.width*0.35))
		crown1 := 0.032 * math.Min(1.0, w1/(hm.width*0.35))

		// Cambered deck planks (port slope + starboard slope + underside) in lacquered timber / walnut trim.
		target := slots.lacquer
		if !isBow && f0 > 0.25 && f1 < 0.85 {
			target = slots.walnut
		}
		p0L := mgndbV3(-w0, y0, z0)
		p0C := mgndbV3(0, y0+crown0, z0)
		p0R := mgndbV3(w0, y0, z0)
		p1L := mgndbV3(-w1, y1, z1)
		p1C := mgndbV3(0, y1+crown1, z1)
		p1R := mgndbV3(w1, y1, z1)

		target.addQuadAuto(p0L, p1L, p1C, p0C, f0, 0, f1, 0.5)
		target.addQuadAuto(p0C, p1C, p1R, p0R, f0, 0.5, f1, 1.0)
		// Underside thickness
		thick := 0.025
		target.addQuadAuto(
			mgndbV3(w0, y0-thick, z0),
			mgndbV3(-w0, y0-thick, z0),
			mgndbV3(-w1, y1-thick, z1),
			mgndbV3(w1, y1-thick, z1),
			f1, 0, f0, 1,
		)
	}
}

// --- Iconic multi-pronged Venetian bow ornament (ferro da prua / dolfin) ---

func mgndbBuildFerro(slots *mgndbSlots, hm mgndbHullMetrics) {
	bowZ := hm.zAt(0.985)
	bowY := hm.sheerY(0.985)
	ferroH := mgndbClamp(hm.totalH*0.44, 0.62, 0.96)
	bladeT := 0.018

	// Brass mounting collar securing the ferro to the lacquered bow stem.
	slots.brass.addBox(0, bowY-0.02, bowZ-0.02, 0.075, 0.09, 0.14)

	// Sweeping S-curved main spine rising from the bow stem to the curved Doge's cap crest (corno ducale).
	const spineSteps = 14
	spinePts := make([]mgndbVec3, spineSteps+1)
	for i := 0; i <= spineSteps; i++ {
		f := float64(i) / float64(spineSteps)
		// Graceful S-curve: sweeps forward, curves slightly back, then hooks forward at the crest.
		y := bowY - 0.04 + f*ferroH
		z := bowZ + 0.03 + 0.16*math.Sin(f*math.Pi*1.15) - 0.07*f + 0.12*math.Pow(f, 3)
		spinePts[i] = mgndbV3(0, y, z)
	}
	for i := 0; i < spineSteps; i++ {
		f := float64(i) / float64(spineSteps)
		spineW := mgndbLerp(0.055, 0.036, f)
		slots.ferro.addOrientedBox(spinePts[i], spinePts[i+1], bladeT, spineW, mgndbV3(0, 0, 1))
	}

	// Curved Doge's cap crest blade (corno ducale) sweeping forward from the top of the spine.
	crestTop := spinePts[spineSteps]
	crestPts := []mgndbVec3{
		crestTop,
		mgndbV3(0, crestTop.y+0.07, crestTop.z+0.08),
		mgndbV3(0, crestTop.y+0.09, crestTop.z+0.20),
		mgndbV3(0, crestTop.y+0.03, crestTop.z+0.29),
		mgndbV3(0, crestTop.y-0.08, crestTop.z+0.30),
		mgndbV3(0, crestTop.y-0.14, crestTop.z+0.22),
	}
	for i := 0; i < len(crestPts)-1; i++ {
		h := mgndbLerp(0.11, 0.045, float64(i)/float64(len(crestPts)-1))
		slots.ferro.addOrientedBox(crestPts[i], crestPts[i+1], bladeT*0.95, h, mgndbV3(0, 1, 0))
	}

	// 6 forward-facing horizontal teeth (pettini) representing the 6 sestieri of Venice.
	for k := 0; k < 6; k++ {
		frac := 0.24 + float64(k)*0.105
		idx := int(math.Round(frac * float64(spineSteps)))
		if idx < 1 {
			idx = 1
		}
		if idx >= spineSteps {
			idx = spineSteps - 1
		}
		base := spinePts[idx]
		prongLen := mgndbLerp(0.21, 0.16, float64(k)/5.0)
		pEnd := mgndbV3(0, base.y+0.015, base.z+prongLen)
		slots.ferro.addOrientedBox(base, pEnd, bladeT*0.85, 0.026, mgndbV3(0, 1, 0))
		// Slight upturned tip on each prong.
		tip := mgndbV3(0, pEnd.y+0.018, pEnd.z+0.025)
		slots.ferro.addOrientedBox(pEnd, tip, bladeT*0.80, 0.020, mgndbV3(0, 1, 0))
	}

	// 1 aft-facing tooth (Giudecca) projecting backward from the lower spine.
	aftBase := spinePts[4]
	aftEnd := mgndbV3(0, aftBase.y+0.02, aftBase.z-0.15)
	slots.ferro.addOrientedBox(aftBase, aftEnd, bladeT*0.85, 0.028, mgndbV3(0, 1, 0))
}

// --- Carved brass seahorse side mounts (cavalli) ---

func mgndbBuildCavalli(slots *mgndbSlots, hm mgndbHullMetrics) {
	// Placed on both port (-1) and starboard (+1) gunwales flanking the passenger armchair.
	cavZ := hm.cockZ0 + (hm.cockZ1-hm.cockZ0)*0.36
	t := hm.tAt(cavZ)
	hb := hm.halfBeam(t)
	sy := hm.sheerY(t)

	for _, side := range []float64{-1, 1} {
		xBase := side * (hb - hm.wallT*0.35)
		// Base scroll mounting plate bolted to gunwale.
		slots.brass.addBox(xBase, sy+0.018, cavZ, 0.048, 0.028, 0.28)

		// S-curved sculpted seahorse body (curled tail -> arched belly -> neck -> crested head).
		pts := []mgndbVec3{
			mgndbV3(xBase, sy+0.04, cavZ-0.10),
			mgndbV3(xBase, sy+0.09, cavZ-0.12),
			mgndbV3(xBase, sy+0.12, cavZ-0.06),
			mgndbV3(xBase, sy+0.11, cavZ+0.01),
			mgndbV3(xBase, sy+0.17, cavZ+0.05),
			mgndbV3(xBase, sy+0.24, cavZ+0.03),
			mgndbV3(xBase, sy+0.27, cavZ+0.08),
			mgndbV3(xBase, sy+0.25, cavZ+0.14), // snout
		}
		rads := []float64{0.014, 0.018, 0.022, 0.026, 0.025, 0.022, 0.020, 0.010}
		slots.brass.addTubePath(pts, rads, 8, true)

		// Dorsal crest fin along the arched back.
		finStart := mgndbV3(xBase, sy+0.16, cavZ+0.01)
		finEnd := mgndbV3(xBase, sy+0.23, cavZ-0.02)
		slots.brass.addOrientedBox(finStart, finEnd, 0.012, 0.038, mgndbV3(0, 0, 1))

		// Mooring ring hanging beneath the scroll plate.
		slots.brass.addSphere(mgndbV3(xBase+side*0.02, sy+0.02, cavZ+0.12), 0.014, 0.014, 0.014, 6, 8)
	}
}

// --- Tufted crimson-velvet passenger armchair, side stools & footstool ---

func mgndbBuildPassengerSeating(slots *mgndbSlots, hm mgndbHullMetrics, style string, rng *mgndbRNG) {
	cockLen := hm.cockZ1 - hm.cockZ0
	chairZ := hm.cockZ0 + cockLen*0.30
	seatW := mgndbClamp(hm.width*0.64, 0.72, 1.08)
	seatD := mgndbClamp(cockLen*0.28, 0.56, 0.80)
	seatBaseY := hm.floorY + 0.02
	seatTopY := seatBaseY + 0.24
	backH := mgndbClamp(hm.hullH*0.92, 0.44, 0.62)

	// Crimson velvet carpet runner with gold brocade border along cockpit floor.
	runnerW := hm.width * 0.48
	runnerLen := cockLen * 0.88
	runnerZ := (hm.cockZ0 + hm.cockZ1) * 0.5
	slots.velvet.addBox(0, hm.floorY+0.018, runnerZ, runnerW, 0.014, runnerLen)
	slots.brocade.addBox(0, hm.floorY+0.020, runnerZ+runnerLen*0.48, runnerW, 0.014, 0.04)
	slots.brocade.addBox(0, hm.floorY+0.020, runnerZ-runnerLen*0.48, runnerW, 0.014, 0.04)

	// Walnut pedestal frame under main passenger armchair.
	slots.walnut.addBox(0, seatBaseY+0.08, chairZ, seatW*0.92, 0.16, seatD*0.88)

	// Tufted crimson-velvet main seat cushion (rounded multi-lobe cushion + gold button tufts).
	slots.velvet.addBox(0, seatTopY-0.04, chairZ+0.02, seatW, 0.11, seatD)
	slots.velvet.addCylinderAlong(
		mgndbV3(-seatW*0.48, seatTopY-0.04, chairZ+seatD*0.5+0.01),
		mgndbV3(seatW*0.48, seatTopY-0.04, chairZ+seatD*0.5+0.01),
		0.055, 0.055, 10, true, true,
	)
	for ix := -1; ix <= 1; ix++ {
		for iz := -1; iz <= 1; iz += 2 {
			tx := float64(ix) * seatW * 0.26
			tz := chairZ + float64(iz)*seatD*0.18 + rng.rangeF(-0.008, 0.008)
			slots.brass.addSphere(mgndbV3(tx, seatTopY+0.016, tz), 0.014, 0.008, 0.014, 5, 8)
		}
	}

	// Curved crimson-velvet tufted backrest with gilded crest rail and brocade piping.
	backZ := chairZ - seatD*0.44
	slots.velvet.addBox(0, seatTopY+backH*0.46, backZ, seatW*0.96, backH, 0.12)
	// Rounded top bolster of backrest.
	slots.velvet.addCylinderAlong(
		mgndbV3(-seatW*0.46, seatTopY+backH*0.94, backZ),
		mgndbV3(seatW*0.46, seatTopY+backH*0.94, backZ),
		0.068, 0.068, 10, true, true,
	)
	// Gilded brass backrest crest & scrollwork frame.
	slots.brass.addBox(0, seatTopY+backH+0.04, backZ, seatW*0.88, 0.032, 0.045)
	slots.brass.addSphere(mgndbV3(0, seatTopY+backH+0.085, backZ), 0.055, 0.038, 0.028, 6, 10)
	// Backrest tufting buttons.
	for ix := -1; ix <= 1; ix++ {
		for iy := 0; iy < 2; iy++ {
			tx := float64(ix) * seatW * 0.25
			ty := seatTopY + backH*(0.32+float64(iy)*0.34)
			slots.brass.addSphere(mgndbV3(tx, ty, backZ+0.064), 0.014, 0.014, 0.009, 5, 8)
		}
	}
	// Gold-brocade piping trim along seat base.
	slots.brocade.addBox(0, seatBaseY+0.15, chairZ+seatD*0.47, seatW*0.96, 0.025, 0.022)

	// Gilded scrolled armrests on both sides of the armchair.
	for _, side := range []float64{-1, 1} {
		ax := side * (seatW*0.5 + 0.02)
		armPts := []mgndbVec3{
			mgndbV3(ax, seatTopY+backH*0.62, backZ+0.02),
			mgndbV3(ax, seatTopY+0.24, chairZ+0.04),
			mgndbV3(ax, seatTopY+0.22, chairZ+seatD*0.42),
			mgndbV3(ax, seatTopY+0.14, chairZ+seatD*0.46),
			mgndbV3(ax, seatBaseY+0.12, chairZ+seatD*0.40),
		}
		armRads := []float64{0.022, 0.026, 0.028, 0.024, 0.020}
		slots.brass.addTubePath(armPts, armRads, 8, true)
		// Velvet arm pad.
		slots.velvet.addCylinderAlong(
			mgndbV3(ax, seatTopY+0.245, chairZ-0.02),
			mgndbV3(ax, seatTopY+0.235, chairZ+seatD*0.36),
			0.032, 0.030, 8, true, true,
		)
	}

	// Flanking velvet side seats (banchette) along port and starboard cockpit walls.
	sideZ := chairZ + seatD*0.82
	for _, side := range []float64{-1, 1} {
		t := hm.tAt(sideZ)
		sx := side * (hm.halfBeam(t) - hm.wallT - 0.14)
		slots.walnut.addBox(sx, seatBaseY+0.10, sideZ, 0.24, 0.18, 0.42)
		slots.velvet.addBox(sx, seatBaseY+0.22, sideZ, 0.26, 0.075, 0.44)
		slots.brocade.addBox(sx-side*0.12, seatBaseY+0.19, sideZ, 0.018, 0.024, 0.42)
	}

	// Matching tufted crimson-velvet passenger footstool (scagno) on turned gilded legs.
	stoolZ := chairZ + seatD*0.92
	stoolW := seatW * 0.42
	stoolD := 0.30
	stoolY := seatBaseY + 0.17
	slots.velvet.addBox(0, stoolY, stoolZ, stoolW, 0.085, stoolD)
	slots.brocade.addBox(0, stoolY-0.042, stoolZ, stoolW*1.02, 0.018, stoolD*1.02)
	slots.brass.addSphere(mgndbV3(0, stoolY+0.044, stoolZ), 0.014, 0.008, 0.014, 5, 8)
	for _, lx := range []float64{-stoolW * 0.38, stoolW * 0.38} {
		for _, lz := range []float64{-stoolD * 0.36, stoolD * 0.36} {
			slots.brass.addCylinderAlong(
				mgndbV3(lx, seatBaseY, stoolZ+lz),
				mgndbV3(lx, stoolY-0.04, stoolZ+lz),
				0.016, 0.013, 8, true, true,
			)
		}
	}

	// Classic & festival styles add decorative crimson/gold bolster pillows on the armchair.
	if style == mgndbStyleClassic || style == mgndbStyleFestival {
		for _, side := range []float64{-1, 1} {
			px := side * seatW * 0.30
			py := seatTopY + 0.09
			pz := backZ + 0.15
			slots.velvet.addSphere(mgndbV3(px, py, pz), 0.11, 0.075, 0.075, 7, 10)
			slots.brocade.addSphere(mgndbV3(px+side*0.10, py, pz), 0.022, 0.022, 0.022, 5, 8)
		}
	}
}

// --- Raised aft gondolier standing deck (poppa), walnut oarlock (forcola) & sweeping wooden oar ---

func mgndbBuildGondolierStation(slots *mgndbSlots, hm mgndbHullMetrics, rng *mgndbRNG) {
	// Raised slatted walnut standing deck (poppa) near the stern.
	poppaT := 0.18
	poppaZ := hm.zAt(poppaT)
	poppaLen := hm.depth * 0.15
	poppaW := hm.halfBeam(poppaT) * 1.48
	poppaY := hm.sheerY(poppaT) - 0.01

	// Slatted standing grating with anti-slip cross cleats.
	slots.walnut.addBox(0, poppaY+0.025, poppaZ, poppaW, 0.036, poppaLen)
	for k := 0; k < 5; k++ {
		cz := poppaZ - poppaLen*0.38 + float64(k)*poppaLen*0.19
		slots.walnut.addBox(0, poppaY+0.048, cz, poppaW*0.88, 0.014, 0.032)
	}
	// Brass aft safety rail bar behind poppa.
	slots.brass.addBox(0, poppaY+0.045, poppaZ-poppaLen*0.48, poppaW*0.76, 0.022, 0.022)

	// Sculpted walnut Venetian oarlock (forcola) mounted on starboard (+X) gunwale beside poppa.
	forcolaZ := poppaZ + poppaLen*0.42
	ft := hm.tAt(forcolaZ)
	fx := hm.halfBeam(ft) - hm.wallT*0.45
	fy := hm.sheerY(ft)

	// Brass socket collar in the gunwale.
	slots.brass.addCylinderAlong(
		mgndbV3(fx, fy-0.02, forcolaZ),
		mgndbV3(fx, fy+0.04, forcolaZ),
		0.032, 0.030, 8, true, true,
	)

	// Sculpted organic curved trunk of the forcola with upper and lower rowing notches (morsi).
	trunkPts := []mgndbVec3{
		mgndbV3(fx, fy+0.03, forcolaZ),
		mgndbV3(fx+0.02, fy+0.14, forcolaZ-0.01),
		mgndbV3(fx+0.05, fy+0.25, forcolaZ+0.02),
		mgndbV3(fx+0.02, fy+0.36, forcolaZ+0.06),
		mgndbV3(fx-0.03, fy+0.42, forcolaZ+0.04),
	}
	trunkRads := []float64{0.028, 0.032, 0.036, 0.030, 0.022}
	slots.walnut.addTubePath(trunkPts, trunkRads, 10, true)

	// Secondary curved horn forming the lower oarlock saddle.
	hornPts := []mgndbVec3{
		mgndbV3(fx+0.04, fy+0.20, forcolaZ+0.01),
		mgndbV3(fx+0.11, fy+0.24, forcolaZ-0.04),
		mgndbV3(fx+0.13, fy+0.31, forcolaZ-0.06),
	}
	hornRads := []float64{0.026, 0.022, 0.016}
	slots.walnut.addTubePath(hornPts, hornRads, 8, true)

	// Long sweeping wooden oar (remo) resting in the forcola notch.
	oarPivot := mgndbV3(fx+0.05, fy+0.29, forcolaZ)
	yawJitter := rng.rangeF(-0.025, 0.025)
	// Oar extends inward/upward toward the gondolier handle, and outward/downward/aft to the paddle blade.
	oarDir := mgndbNorm(mgndbV3(0.42+yawJitter, -0.34, -0.84))
	handleEnd := mgndbSub(oarPivot, mgndbMul(oarDir, hm.depth*0.13))
	bladeStart := mgndbAdd(oarPivot, mgndbMul(oarDir, hm.depth*0.16))
	bladeMid := mgndbAdd(oarPivot, mgndbMul(oarDir, hm.depth*0.21))
	bladeTip := mgndbAdd(oarPivot, mgndbMul(oarDir, hm.depth*0.26))

	// Cylindrical walnut loom & shaft.
	slots.walnut.addCylinderAlong(handleEnd, bladeStart, 0.019, 0.025, 10, true, false)
	// Brass wear sleeve where oar meets forcola.
	sleeve0 := mgndbSub(oarPivot, mgndbMul(oarDir, 0.14))
	sleeve1 := mgndbAdd(oarPivot, mgndbMul(oarDir, 0.14))
	slots.brass.addCylinderAlong(sleeve0, sleeve1, 0.028, 0.028, 10, true, true)
	// Flattened tapered wooden paddle blade.
	slots.walnut.addOrientedBox(bladeStart, bladeMid, 0.11, 0.018, mgndbV3(0, 1, 0))
	slots.walnut.addOrientedBox(bladeMid, bladeTip, 0.15, 0.014, mgndbV3(0, 1, 0))
	// Brass protective band at blade tip.
	bandStart := mgndbSub(bladeTip, mgndbMul(oarDir, 0.045))
	slots.brass.addOrientedBox(bandStart, bladeTip, 0.152, 0.018, mgndbV3(0, 1, 0))
}

// --- Ornate brass Venetian lantern (ferale) ---

func mgndbAddLantern(slots *mgndbSlots, base mgndbVec3, scale float64) {
	h := 0.24 * scale
	rBot := 0.055 * scale
	rTop := 0.072 * scale
	rCap := 0.095 * scale

	// Turned brass pedestal cup.
	slots.brass.addCylinderAlong(base, mgndbV3(base.x, base.y+0.04*scale, base.z), 0.026*scale, rBot, 8, true, true)

	// Glowing (or unlit) hexagonal glass core.
	glassBot := mgndbV3(base.x, base.y+0.04*scale, base.z)
	glassTop := mgndbV3(base.x, base.y+0.04*scale+h, base.z)
	slots.glass.addCylinderAlong(glassBot, glassTop, rBot*0.86, rTop*0.86, 6, true, true)

	// 6 vertical brass corner mullions framing the lantern panes.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mgndbV3(base.x+ca*rBot, glassBot.y, base.z+sa*rBot)
		p1 := mgndbV3(base.x+ca*rTop, glassTop.y, base.z+sa*rTop)
		slots.brass.addCylinderAlong(p0, p1, 0.008*scale, 0.008*scale, 6, true, true)
	}

	// Stepped brass pagoda roof cap & finial spire.
	capMid := mgndbV3(base.x, glassTop.y+0.07*scale, base.z)
	capPeak := mgndbV3(base.x, glassTop.y+0.13*scale, base.z)
	slots.brass.addCylinderAlong(glassTop, capMid, rCap, rTop*0.42, 6, true, true)
	slots.brass.addCylinderAlong(capMid, capPeak, rTop*0.42, 0.008*scale, 6, true, true)
	slots.brass.addSphere(mgndbV3(base.x, capPeak.y+0.018*scale, base.z), 0.018*scale, 0.022*scale, 0.018*scale, 6, 8)
}

func mgndbBuildBowLantern(slots *mgndbSlots, hm mgndbHullMetrics) {
	// Ornate curved brass stanchion mounted on the starboard foredeck near the bow.
	t := 0.84
	z := hm.zAt(t)
	x := hm.halfBeam(t) * 0.48
	y := hm.sheerY(t)
	postTop := mgndbV3(x, y+0.34, z+0.05)

	slots.brass.addTubePath([]mgndbVec3{
		mgndbV3(x, y-0.01, z),
		mgndbV3(x+0.02, y+0.18, z+0.02),
		postTop,
	}, []float64{0.016, 0.013, 0.012}, 8, true)
	mgndbAddLantern(slots, postTop, 1.0)
}

// --- Style-specific superstructure: classic, felze, festival ---

func mgndbBuildClassicDetails(slots *mgndbSlots, hm mgndbHullMetrics) {
	// Gilded mooring cleats fore and aft.
	for _, t := range []float64{0.26, 0.78} {
		z := hm.zAt(t)
		y := hm.sheerY(t) + 0.015
		slots.brass.addBox(0, y, z, 0.04, 0.032, 0.16)
		slots.brass.addCylinderAlong(
			mgndbV3(0, y+0.02, z-0.09),
			mgndbV3(0, y+0.02, z+0.09),
			0.012, 0.012, 8, true, true,
		)
	}
	mgndbBuildBowLantern(slots, hm)
}

func mgndbBuildFelzeCabin(slots *mgndbSlots, hm mgndbHullMetrics) {
	// Historic arched dark-draped enclosed wooden passenger cabin (felze) spanning the cockpit.
	z0 := hm.cockZ0 - hm.depth*0.01
	z1 := hm.cockZ1 - hm.depth*0.02
	cabinLen := z1 - z0
	midZ := (z0 + z1) * 0.5
	tMid := hm.tAt(midZ)
	halfW := hm.halfBeam(tMid) - hm.wallT*0.45
	baseY := hm.sheerY(tMid) - 0.01
	// Scale cabin headroom cleanly from requested total height.
	cabinH := mgndbClamp(hm.totalH-baseY-0.08, 0.78, 1.48)
	wallH := cabinH * 0.54
	archH := cabinH - wallH

	// Structured walnut lower sill & vertical corner posts.
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		slots.walnut.addBox(x, baseY+0.03, midZ, 0.05, 0.06, cabinLen)
		// Front, middle, and rear vertical timber stiles.
		for _, pz := range []float64{z0 + 0.04, midZ, z1 - 0.04} {
			slots.walnut.addBox(x, baseY+wallH*0.5, pz, 0.048, wallH, 0.055)
		}
		// Lower walnut wainscoting panel.
		slots.walnut.addBox(x, baseY+wallH*0.24, midZ, 0.032, wallH*0.46, cabinLen*0.96)
		// Upper eaves beam.
		slots.walnut.addBox(x, baseY+wallH, midZ, 0.052, 0.048, cabinLen+0.04)

		// Shuttered Venetian side windows (two bays per side) with angled walnut louvers & brass hinges.
		for _, bayOff := range []float64{-cabinLen * 0.24, cabinLen * 0.24} {
			wz := midZ + bayOff
			winW := cabinLen * 0.34
			winH := wallH * 0.44
			winY := baseY + wallH*0.70
			// Window frame surround.
			slots.walnut.addBox(x, winY-winH*0.5, wz, 0.046, 0.03, winW)
			slots.walnut.addBox(x, winY+winH*0.5, wz, 0.046, 0.03, winW)
			// Angled louver slats.
			const slats = 5
			for s := 0; s < slats; s++ {
				sy := winY - winH*0.38 + float64(s)*(winH*0.76/float64(slats-1))
				slots.walnut.addBox(x+side*0.008, sy, wz, 0.022, 0.018, winW*0.88)
			}
			// Brass window hinges & sill latch.
			slots.brass.addBox(x+side*0.022, winY, wz-winW*0.42, 0.012, 0.05, 0.022)
			slots.brass.addBox(x+side*0.022, winY, wz+winW*0.42, 0.012, 0.05, 0.022)
		}
	}

	// Enclosed rear bulkhead wall behind passenger armchair (dark-draped over timber).
	slots.drape.addBox(0, baseY+wallH*0.5, z0+0.02, halfW*1.96, wallH, 0.045)
	slots.walnut.addBox(0, baseY+wallH*0.5, z0+0.05, halfW*1.86, wallH*0.92, 0.028)

	// Arched barrel-vault roof of dark Venetian wool/drapery with internal walnut arch ribs.
	const archSegs = 12
	const lenSegs = 10
	roofThick := 0.042
	for i := 0; i < lenSegs; i++ {
		f0 := float64(i) / float64(lenSegs)
		f1 := float64(i+1) / float64(lenSegs)
		za := mgndbLerp(z0-0.05, z1+0.08, f0)
		zb := mgndbLerp(z0-0.05, z1+0.08, f1)
		for j := 0; j < archSegs; j++ {
			a0 := math.Pi * float64(j) / float64(archSegs)
			a1 := math.Pi * float64(j+1) / float64(archSegs)
			// Arch goes from starboard (+X, a=0) over top (a=pi/2) to port (-X, a=pi).
			x0Out, y0Out := math.Cos(a0)*(halfW+0.03), baseY+wallH+math.Sin(a0)*archH
			x1Out, y1Out := math.Cos(a1)*(halfW+0.03), baseY+wallH+math.Sin(a1)*archH
			x0In, y0In := math.Cos(a0)*(halfW+0.03-roofThick), baseY+wallH+math.Sin(a0)*(archH-roofThick)
			x1In, y1In := math.Cos(a1)*(halfW+0.03-roofThick), baseY+wallH+math.Sin(a1)*(archH-roofThick)

			// Outer arched drape surface
			slots.drape.addQuadAuto(
				mgndbV3(x0Out, y0Out, zb),
				mgndbV3(x0Out, y0Out, za),
				mgndbV3(x1Out, y1Out, za),
				mgndbV3(x1Out, y1Out, zb),
				f1, float64(j)/float64(archSegs), f0, float64(j+1)/float64(archSegs),
			)
			// Inner arched surface
			slots.walnut.addQuadAuto(
				mgndbV3(x1In, y1In, za),
				mgndbV3(x1In, y1In, zb),
				mgndbV3(x0In, y0In, zb),
				mgndbV3(x0In, y0In, za),
				f0, float64(j)/float64(archSegs), f1, float64(j+1)/float64(archSegs),
			)
		}
	}

	// Front and rear arched tympanum trim & brass ridge rail.
	ridgeY := baseY + wallH + archH + 0.02
	slots.brass.addCylinderAlong(mgndbV3(0, ridgeY, z0-0.06), mgndbV3(0, ridgeY, z1+0.09), 0.016, 0.016, 8, true, true)
	slots.brass.addSphere(mgndbV3(0, ridgeY+0.02, z1+0.10), 0.032, 0.032, 0.032, 6, 8)
	slots.brass.addSphere(mgndbV3(0, ridgeY+0.02, z0-0.07), 0.028, 0.028, 0.028, 6, 8)

	// Rear arched tympanum closure.
	for j := 0; j < archSegs; j++ {
		a0 := math.Pi * float64(j) / float64(archSegs)
		a1 := math.Pi * float64(j+1) / float64(archSegs)
		p0 := mgndbV3(math.Cos(a0)*halfW, baseY+wallH+math.Sin(a0)*archH, z0+0.01)
		p1 := mgndbV3(math.Cos(a1)*halfW, baseY+wallH+math.Sin(a1)*archH, z0+0.01)
		ctr := mgndbV3(0, baseY+wallH, z0+0.01)
		slots.drape.addQuadAuto(ctr, p0, p1, ctr, 0, 0, 1, 1)
	}

	// Parted forward entrance curtains tied back with gold-brocade cords.
	for _, side := range []float64{-1, 1} {
		curtainPts := []mgndbVec3{
			mgndbV3(side*halfW*0.32, baseY+wallH+archH*0.82, z1+0.04),
			mgndbV3(side*halfW*0.78, baseY+wallH*0.72, z1+0.05),
			mgndbV3(side*halfW*0.86, baseY+wallH*0.42, z1+0.04),
			mgndbV3(side*halfW*0.76, baseY+0.08, z1+0.03),
		}
		curtainRads := []float64{0.055, 0.068, 0.048, 0.075}
		slots.drape.addTubePath(curtainPts, curtainRads, 8, true)
		// Gold tie-back cord.
		slots.brocade.addSphere(mgndbV3(side*halfW*0.86, baseY+wallH*0.42, z1+0.05), 0.058, 0.022, 0.058, 6, 8)
	}

	mgndbBuildBowLantern(slots, hm)
}

func mgndbBuildFestivalCanopy(slots *mgndbSlots, hm mgndbHullMetrics, rng *mgndbRNG) {
	// Ornate ceremonial regatta gondola: gold-brocade canopy on 4 gilded posts, hanging silk tassels,
	// draped velvet/brocade gunwale banners, and glowing bow + stern + canopy-post brass lanterns.
	z0 := hm.cockZ0 - hm.depth*0.02
	z1 := hm.cockZ1 + hm.depth*0.02
	midZ := (z0 + z1) * 0.5
	tMid := hm.tAt(midZ)
	halfW := hm.halfBeam(tMid) - hm.wallT*0.4
	baseY := hm.sheerY(tMid)
	postH := mgndbClamp(hm.totalH-baseY-0.24, 0.92, 1.65)
	eaveY := baseY + postH
	peakY := eaveY + 0.24

	// Four turned gilded brass canopy posts with finials and scrolled brackets.
	for _, side := range []float64{-1, 1} {
		for _, pz := range []float64{z0, z1} {
			px := side * (hm.halfBeam(hm.tAt(pz)) - hm.wallT*0.4)
			py := hm.sheerY(hm.tAt(pz))
			slots.brass.addCylinderAlong(mgndbV3(px, py-0.02, pz), mgndbV3(px, eaveY, pz), 0.024, 0.018, 10, true, true)
			// Decorative turned ring collars along each post.
			slots.brass.addSphere(mgndbV3(px, py+0.06, pz), 0.036, 0.022, 0.036, 6, 8)
			slots.brass.addSphere(mgndbV3(px, eaveY+0.05, pz), 0.034, 0.042, 0.034, 6, 8)
		}
	}

	// Brass perimeter canopy frame & ridge beam.
	slots.brass.addCylinderAlong(mgndbV3(-halfW, eaveY, z0), mgndbV3(-halfW, eaveY, z1), 0.018, 0.018, 8, true, true)
	slots.brass.addCylinderAlong(mgndbV3(halfW, eaveY, z0), mgndbV3(halfW, eaveY, z1), 0.018, 0.018, 8, true, true)
	slots.brass.addCylinderAlong(mgndbV3(-halfW, eaveY, z0), mgndbV3(halfW, eaveY, z0), 0.018, 0.018, 8, true, true)
	slots.brass.addCylinderAlong(mgndbV3(-halfW, eaveY, z1), mgndbV3(halfW, eaveY, z1), 0.018, 0.018, 8, true, true)
	slots.brass.addCylinderAlong(mgndbV3(0, peakY, z0-0.04), mgndbV3(0, peakY, z1+0.04), 0.018, 0.018, 8, true, true)
	slots.brass.addSphere(mgndbV3(0, peakY+0.05, z0-0.04), 0.034, 0.042, 0.034, 6, 8)
	slots.brass.addSphere(mgndbV3(0, peakY+0.05, z1+0.04), 0.034, 0.042, 0.034, 6, 8)

	// Draped gold-brocade arched canopy roof with subtle swag curve and crimson underside lining.
	const roofSegs = 10
	const lenSegs = 8
	for i := 0; i < lenSegs; i++ {
		f0 := float64(i) / float64(lenSegs)
		f1 := float64(i+1) / float64(lenSegs)
		za := mgndbLerp(z0-0.06, z1+0.06, f0)
		zb := mgndbLerp(z0-0.06, z1+0.06, f1)
		sag0 := 0.025 * math.Sin(f0*math.Pi*2.0) * math.Sin(f0*math.Pi*2.0)
		sag1 := 0.025 * math.Sin(f1*math.Pi*2.0) * math.Sin(f1*math.Pi*2.0)

		for j := 0; j < roofSegs; j++ {
			g0 := float64(j)/float64(roofSegs)*2.0 - 1.0 // [-1, 1]
			g1 := float64(j+1)/float64(roofSegs)*2.0 - 1.0
			x0 := g0 * (halfW + 0.08)
			x1 := g1 * (halfW + 0.08)
			y0a := eaveY + (peakY-eaveY)*math.Cos(g0*math.Pi*0.5) - sag0
			y1a := eaveY + (peakY-eaveY)*math.Cos(g1*math.Pi*0.5) - sag0
			y0b := eaveY + (peakY-eaveY)*math.Cos(g0*math.Pi*0.5) - sag1
			y1b := eaveY + (peakY-eaveY)*math.Cos(g1*math.Pi*0.5) - sag1

			// Gold-brocade top canopy surface
			slots.brocade.addQuadAuto(
				mgndbV3(x1, y1a, za),
				mgndbV3(x0, y0a, za),
				mgndbV3(x0, y0b, zb),
				mgndbV3(x1, y1b, zb),
				f1, float64(j)/float64(roofSegs), f0, float64(j+1)/float64(roofSegs),
			)
			// Crimson velvet lining underneath
			slots.velvet.addQuadAuto(
				mgndbV3(x1, y1a-0.022, za),
				mgndbV3(x0, y0a-0.022, za),
				mgndbV3(x0, y0b-0.022, zb),
				mgndbV3(x1, y1b-0.022, zb),
				f0, float64(j)/float64(roofSegs), f1, float64(j+1)/float64(roofSegs),
			)
		}
	}

	// Scalloped crimson & gold valance fringe + hanging silk tassels (nappe) along both canopy sides.
	const sideTassels = 7
	for _, side := range []float64{-1, 1} {
		vx := side * (halfW + 0.07)
		slots.velvet.addBox(vx, eaveY-0.055, midZ, 0.022, 0.11, (z1-z0)+0.12)
		slots.brocade.addBox(vx+side*0.005, eaveY-0.115, midZ, 0.024, 0.022, (z1-z0)+0.12)

		for k := 0; k < sideTassels; k++ {
			tz := mgndbLerp(z0-0.02, z1+0.02, float64(k)/float64(sideTassels-1))
			sway := rng.rangeF(-0.012, 0.012)
			// Tassel cord, gold knot, and flared silk skirt.
			top := mgndbV3(vx, eaveY-0.12, tz)
			knot := mgndbV3(vx+sway, eaveY-0.17, tz)
			bot := mgndbV3(vx+sway*1.6, eaveY-0.26, tz)
			slots.brass.addCylinderAlong(top, knot, 0.006, 0.006, 6, true, true)
			slots.brass.addSphere(knot, 0.016, 0.016, 0.016, 5, 6)
			slots.brocade.addCylinderAlong(knot, bot, 0.012, 0.024, 8, true, true)
		}
	}

	// Draped ceremonial velvet & gold-brocade banners hanging over port and starboard gunwales.
	for _, side := range []float64{-1, 1} {
		bx := side * (halfW + 0.045)
		slots.velvet.addBox(bx, baseY-0.12, midZ, 0.028, 0.24, (z1-z0)*0.78)
		slots.brocade.addBox(bx+side*0.006, baseY-0.23, midZ, 0.030, 0.032, (z1-z0)*0.78)
	}

	// Glowing ceremonial lanterns: bow lantern, elevated stern lantern, and twin forward canopy-post mini-lanterns.
	mgndbBuildBowLantern(slots, hm)

	// Elevated stern ceremonial brass lantern.
	sternT := 0.09
	sternZ := hm.zAt(sternT)
	sternY := hm.sheerY(sternT)
	sternTop := mgndbV3(0, sternY+0.42, sternZ)
	slots.brass.addCylinderAlong(mgndbV3(0, sternY-0.02, sternZ), sternTop, 0.018, 0.013, 8, true, true)
	mgndbAddLantern(slots, sternTop, 1.05)

	// Twin forward canopy-post hanging mini-lanterns.
	for _, side := range []float64{-1, 1} {
		px := side * (hm.halfBeam(hm.tAt(z1)) + 0.06)
		slots.brass.addCylinderAlong(
			mgndbV3(side*(hm.halfBeam(hm.tAt(z1))-hm.wallT*0.4), eaveY-0.06, z1),
			mgndbV3(px, eaveY-0.06, z1),
			0.010, 0.010, 6, true, true,
		)
		mgndbAddLantern(slots, mgndbV3(px, eaveY-0.24, z1), 0.62)
	}
}

// --- Full assembly & GLB export ---

func mgndbBuildGondolaBoat(opts mgndbOptions) (*scenemodel.Built, mgndbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgndbDefaultStyle
	}
	if !mgndbValidStyle(style) {
		return nil, mgndbReport{}, fmt.Errorf("gen mesh gondolaboat: invalid style %q", style)
	}

	defW, defD, defH := mgndbDefaultDims(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return nil, mgndbReport{}, fmt.Errorf("gen mesh gondolaboat: invalid width %v", width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return nil, mgndbReport{}, fmt.Errorf("gen mesh gondolaboat: invalid depth %v", depth)
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return nil, mgndbReport{}, fmt.Errorf("gen mesh gondolaboat: invalid height %v", height)
	}

	rng := mgndbNewRNG(opts.Seed)
	slots := mgndbNewSlots()
	hm := mgndbNewHullMetrics(style, width, depth, height)

	mgndbBuildHull(slots, hm, style, rng)
	mgndbBuildFerro(slots, hm)
	mgndbBuildCavalli(slots, hm)
	mgndbBuildPassengerSeating(slots, hm, style, rng)
	mgndbBuildGondolierStation(slots, hm, rng)

	switch style {
	case mgndbStyleClassic:
		mgndbBuildClassicDetails(slots, hm)
	case mgndbStyleFelze:
		mgndbBuildFelzeCabin(slots, hm)
	case mgndbStyleFestival:
		mgndbBuildFestivalCanopy(slots, hm, rng)
	}

	// Ground cleanly on y = 0.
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

	lanternMat := scenemodel.Material{
		Name:      "gondolaboat_lantern_glass",
		BaseColor: math3d.Vec4{X: 0.42, Y: 0.38, Z: 0.32, W: 1},
		Roughness: 0.22,
		Metallic:  0.04,
	}
	if opts.Lit {
		lanternMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.86, Z: 0.52, W: 1}
		lanternMat.Emissive = math3d.Vec3{X: 2.60, Y: 1.55, Z: 0.45}
		lanternMat.Roughness = 0.14
	}

	matDefs := []struct {
		sub *mgndbSubmesh
		mat scenemodel.Material
	}{
		{
			sub: slots.lacquer,
			mat: scenemodel.Material{
				Name:      "gondolaboat_lacquer_hull",
				BaseColor: math3d.Vec4{X: 0.045, Y: 0.048, Z: 0.055, W: 1},
				Roughness: 0.14,
				Metallic:  0.08,
			},
		},
		{
			sub: slots.walnut,
			mat: scenemodel.Material{
				Name:        "gondolaboat_walnut_wood",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.28, Y: 0.16, Z: 0.09, W: 1},
				Roughness:   0.56,
				Metallic:    0.02,
			},
		},
		{
			sub: slots.ferro,
			mat: scenemodel.Material{
				Name:      "gondolaboat_ferro_steel",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.91, W: 1},
				Roughness: 0.16,
				Metallic:  0.95,
			},
		},
		{
			sub: slots.brass,
			mat: scenemodel.Material{
				Name:      "gondolaboat_gilded_brass",
				BaseColor: math3d.Vec4{X: 0.85, Y: 0.67, Z: 0.24, W: 1},
				Roughness: 0.24,
				Metallic:  0.90,
			},
		},
		{
			sub: slots.velvet,
			mat: scenemodel.Material{
				Name:      "gondolaboat_crimson_velvet",
				BaseColor: math3d.Vec4{X: 0.48, Y: 0.06, Z: 0.09, W: 1},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: slots.drape,
			mat: scenemodel.Material{
				Name:        "gondolaboat_dark_drape",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.08, Y: 0.075, Z: 0.09, W: 1},
				Roughness:   0.86,
				Metallic:    0.02,
			},
		},
		{
			sub: slots.brocade,
			mat: scenemodel.Material{
				Name:      "gondolaboat_gold_brocade",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.20, W: 1},
				Roughness: 0.62,
				Metallic:  0.25,
			},
		},
		{
			sub: slots.glass,
			mat: lanternMat,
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
	node := scene3d.NewNode("gondolaboat")
	if err := root.AddChild(node); err != nil {
		return nil, mgndbReport{}, fmt.Errorf("gen mesh gondolaboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gondolaboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gondolaboat",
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

	rep := mgndbReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgndbCleanVec3(bMin),
		BoundsMax: mgndbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgndbWriteGLB(outPath string, opts mgndbOptions) (mgndbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgndbReport{}, errors.New("gen mesh gondolaboat: output path is required")
	}
	built, rep, err := mgndbBuildGondolaBoat(opts)
	if err != nil {
		return mgndbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgndbReport{}, fmt.Errorf("gen mesh gondolaboat: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgndbReport{}, fmt.Errorf("gen mesh gondolaboat: mkdir: %w", err)
	}
	if err := mgndbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgndbReport{}, fmt.Errorf("gen mesh gondolaboat: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgndbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgondolaboat-*.tmp")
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
