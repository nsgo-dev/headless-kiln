package meshst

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshstarfighterCommand = &clikit.Command{
	Name:    "meshstarfighter",
	Summary: "Generate procedural sci-fi space interceptor, twin-engine heavy bomber, and stealth delta-wing recon starfighter GLBs",
	Define:  mstfStarfighterDefine,
}

const (
	mstfDefaultStyle  = "interceptor"
	mstfDefaultLivery = "vanguard"
	mstfDefaultSeed   = int64(1)
)

type mstfOptions struct {
	Style  string
	Livery string
	Width  float64
	Depth  float64
	Height float64
	Skids  bool
	Seed   int64
}

type mstfReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Livery    string     `json:"livery"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Skids     bool       `json:"skids"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mstfStarfighterResult struct {
	clikit.Result
	mstfReport
}

func mstfStarfighterDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		livery  string
		width   float64
		depth   float64
		height  float64
		skids   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstfDefaultStyle, "starfighter `style`: interceptor, bomber, or recon")
	fs.StringVar(&livery, "livery", mstfDefaultLivery, "squadron paint `livery`: vanguard, obsidian, cobalt, or desert")
	fs.Float64Var(&width, "width", 0, "wingspan `width` along X in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "fuselage `depth` along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` along Y in meters (0 uses style default)")
	fs.BoolVar(&skids, "skids", false, "extend retractable landing skids underneath the hull")
	fs.Int64Var(&seed, "seed", mstfDefaultSeed, "deterministic PRNG `seed` for hull greeble and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh starfighter takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh starfighter needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mstfValidStyle(style) {
			return clikit.Usagef("-style must be interceptor, bomber, or recon, got %q", style)
		}

		livery = strings.ToLower(strings.TrimSpace(livery))
		if !mstfValidLivery(livery) {
			return clikit.Usagef("-livery must be vanguard, obsidian, cobalt, or desert, got %q", livery)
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

		opts := mstfOptions{
			Style:  style,
			Livery: livery,
			Width:  width,
			Depth:  depth,
			Height: height,
			Skids:  skids,
			Seed:   seed,
		}

		rep, err := mstfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstfStarfighterResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshstarfighter"},
			mstfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, livery=%s, size=%.2fx%.2fx%.2fm, skids=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Livery, rep.Width, rep.Height, rep.Depth, rep.Skids, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mstfValidStyle(s string) bool {
	switch s {
	case "interceptor", "bomber", "recon":
		return true
	default:
		return false
	}
}

func mstfValidLivery(l string) bool {
	switch l {
	case "vanguard", "obsidian", "cobalt", "desert":
		return true
	default:
		return false
	}
}

func mstfDefaultDims(style string) (width, height, depth float64) {
	switch style {
	case "bomber":
		return 14.4, 4.2, 15.6
	case "recon":
		return 12.6, 2.8, 14.0
	default: // interceptor
		return 10.8, 3.4, 13.2
	}
}

// mstfVec3 is an internal float64 3D vector for deterministic geometry construction.
type mstfVec3 struct {
	x, y, z float64
}

func mstfV(x, y, z float64) mstfVec3         { return mstfVec3{x: x, y: y, z: z} }
func mstfAdd(a, b mstfVec3) mstfVec3         { return mstfVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mstfSub(a, b mstfVec3) mstfVec3         { return mstfVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mstfMul(a mstfVec3, s float64) mstfVec3 { return mstfVec3{a.x * s, a.y * s, a.z * s} }
func mstfDot(a, b mstfVec3) float64          { return a.x*b.x + a.y*b.y + a.z*b.z }
func mstfLen(a mstfVec3) float64             { return math.Sqrt(mstfDot(a, a)) }
func mstfCross(a, b mstfVec3) mstfVec3 {
	return mstfVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mstfNorm(a mstfVec3) mstfVec3 {
	l := mstfLen(a)
	if l < 1e-12 {
		return mstfVec3{0, 1, 0}
	}
	return mstfVec3{a.x / l, a.y / l, a.z / l}
}

func mstfRotX(v mstfVec3, rad float64) mstfVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mstfVec3{x: v.x, y: v.y*c - v.z*s, z: v.y*s + v.z*c}
}

func mstfRotY(v mstfVec3, rad float64) mstfVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mstfVec3{x: v.x*c + v.z*s, y: v.y, z: -v.x*s + v.z*c}
}

func mstfRotZ(v mstfVec3, rad float64) mstfVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mstfVec3{x: v.x*c - v.y*s, y: v.x*s + v.y*c, z: v.z}
}

type mstfXform struct {
	pos  mstfVec3
	rotX float64
	rotY float64
	rotZ float64
}

func (xf mstfXform) applyPoint(p mstfVec3) mstfVec3 {
	v := p
	if xf.rotZ != 0 {
		v = mstfRotZ(v, xf.rotZ)
	}
	if xf.rotX != 0 {
		v = mstfRotX(v, xf.rotX)
	}
	if xf.rotY != 0 {
		v = mstfRotY(v, xf.rotY)
	}
	return mstfAdd(v, xf.pos)
}

// mstfRNG is a deterministic SplitMix64-based PRNG.
type mstfRNG struct {
	state uint64
}

func mstfNewRNG(seed int64) *mstfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mstfRNG{state: s}
}

func (r *mstfRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstfRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mstfRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mstfSubmesh accumulates indexed triangles for a single PBR material slot.
type mstfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mstfSubmesh) addVertex(p, n mstfVec3, u, v float64) uint32 {
	nn := mstfNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mstfSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mstfSubmesh) addFlatQuad(p0, p1, p2, p3 mstfVec3, u0, v0, u1, v1 float64) {
	n := mstfCross(mstfSub(p1, p0), mstfSub(p2, p0))
	if mstfLen(n) < 1e-12 {
		n = mstfCross(mstfSub(p2, p0), mstfSub(p3, p0))
	}
	if mstfLen(n) < 1e-12 {
		return
	}
	n = mstfNorm(n)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	if mstfLen(mstfCross(mstfSub(p1, p0), mstfSub(p2, p0))) > 1e-12 {
		m.addTri(i0, i1, i2)
	}
	if mstfLen(mstfCross(mstfSub(p2, p0), mstfSub(p3, p0))) > 1e-12 {
		m.addTri(i0, i2, i3)
	}
}

func (m *mstfSubmesh) addFlatTri(p0, p1, p2 mstfVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := mstfCross(mstfSub(p1, p0), mstfSub(p2, p0))
	if mstfLen(n) < 1e-12 {
		return
	}
	n = mstfNorm(n)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.addTri(i0, i1, i2)
}

// mstfMatSlots holds the five PBR material submeshes for a starfighter.
type mstfMatSlots struct {
	hull     *mstfSubmesh
	accent   *mstfSubmesh
	titanium *mstfSubmesh
	canopy   *mstfSubmesh
	glow     *mstfSubmesh
}

func mstfNewMatSlots() *mstfMatSlots {
	return &mstfMatSlots{
		hull:     &mstfSubmesh{},
		accent:   &mstfSubmesh{},
		titanium: &mstfSubmesh{},
		canopy:   &mstfSubmesh{},
		glow:     &mstfSubmesh{},
	}
}

func (s *mstfMatSlots) all() []*mstfSubmesh {
	return []*mstfSubmesh{s.hull, s.accent, s.titanium, s.canopy, s.glow}
}

func mstfCapRing(sub *mstfSubmesh, ring []mstfVec3, reverse bool) {
	n := len(ring)
	if n < 3 {
		return
	}
	var c mstfVec3
	for _, p := range ring {
		c = mstfAdd(c, p)
	}
	c = mstfMul(c, 1.0/float64(n))
	for j := 0; j < n; j++ {
		jn := (j + 1) % n
		if reverse {
			sub.addFlatTri(c, ring[jn], ring[j], 0.5, 0.5, 1, 0, 0, 0)
		} else {
			sub.addFlatTri(c, ring[j], ring[jn], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
}

// mstfAddLoftFaceted lofts a sequence of rings with crisp faceted shading.
func mstfAddLoftFaceted(sub *mstfSubmesh, xf mstfXform, rings [][]mstfVec3, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	nSeg := len(rings[0])
	if nSeg < 3 {
		return
	}
	worldRings := make([][]mstfVec3, len(rings))
	for i, r := range rings {
		wr := make([]mstfVec3, nSeg)
		for j := 0; j < nSeg; j++ {
			wr[j] = xf.applyPoint(r[j])
		}
		worldRings[i] = wr
	}
	for i := 0; i < len(worldRings)-1; i++ {
		v0 := float64(i) / float64(len(worldRings)-1)
		v1 := float64(i+1) / float64(len(worldRings)-1)
		r0, r1 := worldRings[i], worldRings[i+1]
		for j := 0; j < nSeg; j++ {
			jn := (j + 1) % nSeg
			u0 := float64(j) / float64(nSeg)
			u1 := float64(j+1) / float64(nSeg)
			sub.addFlatQuad(r0[j], r1[j], r1[jn], r0[jn], u0, v0, u1, v1)
		}
	}
	if capStart {
		mstfCapRing(sub, worldRings[0], true)
	}
	if capEnd {
		mstfCapRing(sub, worldRings[len(worldRings)-1], false)
	}
}

// mstfAddLoftSmooth lofts a sequence of rings with smooth vertex normals.
func mstfAddLoftSmooth(sub *mstfSubmesh, xf mstfXform, rings [][]mstfVec3, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	nSeg := len(rings[0])
	if nSeg < 3 {
		return
	}
	worldRings := make([][]mstfVec3, len(rings))
	centers := make([]mstfVec3, len(rings))
	for i, r := range rings {
		wr := make([]mstfVec3, nSeg)
		var c mstfVec3
		for j := 0; j < nSeg; j++ {
			wr[j] = xf.applyPoint(r[j])
			c = mstfAdd(c, wr[j])
		}
		worldRings[i] = wr
		centers[i] = mstfMul(c, 1.0/float64(nSeg))
	}

	ringIdx := make([][]uint32, len(worldRings))
	for i, wr := range worldRings {
		v := float64(i) / float64(len(worldRings)-1)
		var tangent mstfVec3
		if i == 0 {
			tangent = mstfSub(centers[1], centers[0])
		} else if i == len(worldRings)-1 {
			tangent = mstfSub(centers[i], centers[i-1])
		} else {
			tangent = mstfSub(centers[i+1], centers[i-1])
		}
		ringIdx[i] = make([]uint32, nSeg+1)
		for j := 0; j <= nSeg; j++ {
			jj := j % nSeg
			prev := (jj + nSeg - 1) % nSeg
			next := (jj + 1) % nSeg
			edgeCirc := mstfSub(wr[next], wr[prev])
			n := mstfCross(tangent, edgeCirc)
			if mstfLen(n) < 1e-12 {
				n = mstfSub(wr[jj], centers[i])
			}
			u := float64(j) / float64(nSeg)
			ringIdx[i][j] = sub.addVertex(wr[jj], n, u, v)
		}
	}

	for i := 0; i < len(worldRings)-1; i++ {
		for j := 0; j < nSeg; j++ {
			a := ringIdx[i][j]
			b := ringIdx[i+1][j]
			c := ringIdx[i+1][j+1]
			d := ringIdx[i][j+1]
			sub.addTri(a, b, c)
			sub.addTri(a, c, d)
		}
	}
	if capStart {
		mstfCapRing(sub, worldRings[0], true)
	}
	if capEnd {
		mstfCapRing(sub, worldRings[len(worldRings)-1], false)
	}
}

func mstfAddBox(sub *mstfSubmesh, xf mstfXform, center, size mstfVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	c := center
	p := [8]mstfVec3{
		xf.applyPoint(mstfV(c.x-hx, c.y-hy, c.z-hz)),
		xf.applyPoint(mstfV(c.x+hx, c.y-hy, c.z-hz)),
		xf.applyPoint(mstfV(c.x+hx, c.y+hy, c.z-hz)),
		xf.applyPoint(mstfV(c.x-hx, c.y+hy, c.z-hz)),
		xf.applyPoint(mstfV(c.x-hx, c.y-hy, c.z+hz)),
		xf.applyPoint(mstfV(c.x+hx, c.y-hy, c.z+hz)),
		xf.applyPoint(mstfV(c.x+hx, c.y+hy, c.z+hz)),
		xf.applyPoint(mstfV(c.x-hx, c.y+hy, c.z+hz)),
	}
	sub.addFlatQuad(p[4], p[5], p[6], p[7], 0, 0, 1, 1) // +Z
	sub.addFlatQuad(p[1], p[0], p[3], p[2], 0, 0, 1, 1) // -Z
	sub.addFlatQuad(p[5], p[1], p[2], p[6], 0, 0, 1, 1) // +X
	sub.addFlatQuad(p[0], p[4], p[7], p[3], 0, 0, 1, 1) // -X
	sub.addFlatQuad(p[3], p[7], p[6], p[2], 0, 0, 1, 1) // +Y
	sub.addFlatQuad(p[0], p[1], p[5], p[4], 0, 0, 1, 1) // -Y
}

func mstfBasisFromAxis(axis mstfVec3) (u, v mstfVec3) {
	ax := mstfNorm(axis)
	ref := mstfV(0, 1, 0)
	if math.Abs(mstfDot(ax, ref)) > 0.92 {
		ref = mstfV(0, 0, 1)
	}
	u = mstfNorm(mstfCross(ref, ax))
	v = mstfNorm(mstfCross(ax, u))
	return u, v
}

func mstfAddCylinder(sub *mstfSubmesh, xf mstfXform, p0, p1 mstfVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mstfSub(p1, p0)
	if mstfLen(axis) < 1e-9 || segs < 3 {
		return
	}
	u, v := mstfBasisFromAxis(axis)
	ring0 := make([]mstfVec3, segs)
	ring1 := make([]mstfVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mstfAdd(mstfMul(u, ca), mstfMul(v, sa))
		ring0[i] = mstfAdd(p0, mstfMul(dir, r0))
		ring1[i] = mstfAdd(p1, mstfMul(dir, r1))
	}
	mstfAddLoftSmooth(sub, xf, [][]mstfVec3{ring0, ring1}, cap0, cap1)
}

// mstfOctRing creates an 8-point chamfered octagonal fuselage cross-section at station z.
// Ring order is CCW when viewed from +Z looking toward -Z, matching mstfAddLoftFaceted along -Z -> +Z.
func mstfOctRing(cx, cy, z, halfW, topH, botH, chineRatio float64) []mstfVec3 {
	hw := math.Max(halfW, 0.02)
	th := math.Max(topH, 0.02)
	bh := math.Max(botH, 0.02)
	cr := math.Max(0.25, math.Min(0.85, chineRatio))
	return []mstfVec3{
		mstfV(cx-hw*cr, cy+th, z),
		mstfV(cx+hw*cr, cy+th, z),
		mstfV(cx+hw, cy+th*0.28, z),
		mstfV(cx+hw, cy-bh*0.28, z),
		mstfV(cx+hw*cr, cy-bh, z),
		mstfV(cx-hw*cr, cy-bh, z),
		mstfV(cx-hw, cy-bh*0.28, z),
		mstfV(cx-hw, cy+th*0.28, z),
	}
}

// mstfWingSection creates a 6-point supersonic airfoil cross-section at a given X station.
func mstfWingSection(x, y, zLead, zTrail, thick float64) []mstfVec3 {
	ht := math.Max(thick*0.5, 0.015)
	if zLead <= zTrail+0.05 {
		zLead = zTrail + 0.05
	}
	chord := zLead - zTrail
	zPeak := zTrail + chord*0.64
	zBack := zTrail + chord*0.22
	return []mstfVec3{
		mstfV(x, y, zLead),
		mstfV(x, y+ht, zPeak),
		mstfV(x, y+ht*0.65, zBack),
		mstfV(x, y, zTrail),
		mstfV(x, y-ht*0.55, zBack),
		mstfV(x, y-ht*0.85, zPeak),
	}
}

// mstfAddWingPanel lofts a symmetrical wing panel on side (+1 starboard or -1 port).
func mstfAddWingPanel(sub *mstfSubmesh, xf mstfXform, side float64, stations [][5]float64) {
	// Each station is {absX, y, zLead, zTrail, thick}.
	rings := make([][]mstfVec3, len(stations))
	for i, st := range stations {
		ring := mstfWingSection(side*st[0], st[1], st[2], st[3], st[4])
		if side < 0 {
			// Reverse ring winding for mirrored -X side so outward normals remain CCW.
			for l, r := 0, len(ring)-1; l < r; l, r = l+1, r-1 {
				ring[l], ring[r] = ring[r], ring[l]
			}
		}
		rings[i] = ring
	}
	mstfAddLoftFaceted(sub, xf, rings, true, true)
}

// mstfAddFinPanel builds a vertical/canted stabilizer fin from root to tip.
func mstfAddFinPanel(sub *mstfSubmesh, xf mstfXform, stations [][5]float64) {
	// Each station is {x, y, zLead, zTrail, thickX}.
	rings := make([][]mstfVec3, len(stations))
	for i, st := range stations {
		ht := math.Max(st[4]*0.5, 0.015)
		zL, zT := st[2], st[3]
		if zL <= zT+0.05 {
			zL = zT + 0.05
		}
		zMid := zT + (zL-zT)*0.60
		rings[i] = []mstfVec3{
			mstfV(st[0], st[1], zL),
			mstfV(st[0]+ht, st[1], zMid),
			mstfV(st[0], st[1], zT),
			mstfV(st[0]-ht, st[1], zMid),
		}
	}
	mstfAddLoftFaceted(sub, xf, rings, true, true)
}

// mstfAddCanopy builds a streamlined tinted cockpit canopy dome and titanium frame.
func mstfAddCanopy(slots *mstfMatSlots, xf mstfXform, zRear, zFront, baseY, maxW, maxH float64, faceted bool) {
	steps := 8
	rings := make([][]mstfVec3, 0, steps+1)
	segs := 10
	if faceted {
		segs = 6
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		z := zRear + t*(zFront-zRear)
		// Teardrop longitudinal arch profile: steepest in front, sleek taper aft.
		arch := math.Sin(math.Pow(t, 0.78) * math.Pi)
		w := math.Max(0.06, maxW*math.Pow(arch, 0.65))
		h := math.Max(0.04, maxH*arch)
		ring := make([]mstfVec3, segs)
		for j := 0; j < segs; j++ {
			// Full closed ellipse slightly flattened at base.
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca := math.Cos(ang)
			sa := math.Sin(ang)
			yy := baseY + h*sa
			if sa < 0 {
				yy = baseY + h*0.18*sa
			}
			ring[j] = mstfV(w*ca, yy, z)
		}
		rings = append(rings, ring)
	}
	if faceted {
		mstfAddLoftFaceted(slots.canopy, xf, rings, true, true)
	} else {
		mstfAddLoftSmooth(slots.canopy, xf, rings, true, true)
	}

	// Titanium coaming collar and canopy bow ribs.
	frameZ := []float64{zRear + (zFront-zRear)*0.18, zRear + (zFront-zRear)*0.55, zRear + (zFront-zRear)*0.82}
	for _, fz := range frameZ {
		t := (fz - zRear) / (zFront - zRear)
		arch := math.Sin(math.Pow(t, 0.78) * math.Pi)
		w := maxW*math.Pow(arch, 0.65) + 0.035
		h := maxH*arch + 0.03
		mstfAddBox(slots.titanium, xf, mstfV(0, baseY+h*0.92, fz), mstfV(w*1.35, 0.055, 0.09))
		mstfAddBox(slots.titanium, xf, mstfV(w*0.92, baseY+h*0.42, fz), mstfV(0.06, h*0.85, 0.09))
		mstfAddBox(slots.titanium, xf, mstfV(-w*0.92, baseY+h*0.42, fz), mstfV(0.06, h*0.85, 0.09))
	}
	// Base cockpit coaming rails.
	lenZ := zFront - zRear
	midZ := (zRear + zFront) * 0.5
	mstfAddBox(slots.titanium, xf, mstfV(maxW*0.95, baseY, midZ), mstfV(0.11, 0.12, lenZ*0.84))
	mstfAddBox(slots.titanium, xf, mstfV(-maxW*0.95, baseY, midZ), mstfV(0.11, 0.12, lenZ*0.84))
}

// mstfAddThrusterPod adds a circular engine nacelle with intake cowling, exhaust nozzle, and emissive core.
func mstfAddThrusterPod(slots *mstfMatSlots, xf mstfXform, center mstfVec3, length, radius float64, segs int) {
	zRear := center.z - length*0.5
	zFront := center.z + length*0.5
	// Outer armored cowling.
	mstfAddCylinder(slots.titanium, xf, mstfV(center.x, center.y, zRear+0.35), mstfV(center.x, center.y, zFront), radius*1.02, radius*0.92, segs, true, true)
	// Forward intake lip ring.
	mstfAddCylinder(slots.hull, xf, mstfV(center.x, center.y, zFront-0.32), mstfV(center.x, center.y, zFront+0.12), radius*1.08, radius*0.96, segs, true, true)
	// Tapered exhaust bell.
	mstfAddCylinder(slots.titanium, xf, mstfV(center.x, center.y, zRear-0.25), mstfV(center.x, center.y, zRear+0.38), radius*0.78, radius*0.98, segs, true, true)
	// Recessed glowing plasma core.
	mstfAddCylinder(slots.glow, xf, mstfV(center.x, center.y, zRear-0.29), mstfV(center.x, center.y, zRear+0.10), radius*0.64, radius*0.58, segs, true, true)
}

// mstfAddLaserCannon builds a long wingtip laser cannon with barrel shroud, cooling collar, and muzzle tip.
func mstfAddLaserCannon(slots *mstfMatSlots, xf mstfXform, base mstfVec3, length float64) {
	// Mounting breech block.
	mstfAddBox(slots.titanium, xf, mstfV(base.x, base.y, base.z+length*0.12), mstfV(0.24, 0.24, length*0.36))
	// Main barrel tube.
	mstfAddCylinder(slots.titanium, xf, mstfV(base.x, base.y, base.z+length*0.25), mstfV(base.x, base.y, base.z+length*0.92), 0.085, 0.062, 10, true, true)
	// Cooling collar ring.
	mstfAddCylinder(slots.accent, xf, mstfV(base.x, base.y, base.z+length*0.42), mstfV(base.x, base.y, base.z+length*0.56), 0.115, 0.115, 10, true, true)
	// Flash suppressor and emitter ring.
	mstfAddCylinder(slots.titanium, xf, mstfV(base.x, base.y, base.z+length*0.90), mstfV(base.x, base.y, base.z+length), 0.092, 0.072, 10, true, true)
	mstfAddCylinder(slots.glow, xf, mstfV(base.x, base.y, base.z+length*0.96), mstfV(base.x, base.y, base.z+length+0.04), 0.048, 0.036, 8, true, true)
}

// mstfAddMissile adds an under-wing proton torpedo / missile with nose cone and tail fins.
func mstfAddMissile(slots *mstfMatSlots, xf mstfXform, pos mstfVec3, length, radius float64) {
	zRear := pos.z - length*0.5
	zMid := pos.z + length*0.32
	zTip := pos.z + length*0.5
	mstfAddCylinder(slots.hull, xf, mstfV(pos.x, pos.y, zRear), mstfV(pos.x, pos.y, zMid), radius, radius, 10, true, true)
	mstfAddCylinder(slots.accent, xf, mstfV(pos.x, pos.y, zMid), mstfV(pos.x, pos.y, zTip), radius, 0.018, 10, true, true)
	// Rear thruster glow.
	mstfAddCylinder(slots.glow, xf, mstfV(pos.x, pos.y, zRear-0.06), mstfV(pos.x, pos.y, zRear+0.02), radius*0.65, radius*0.65, 8, true, true)
	// Cruciform tail fins.
	mstfAddBox(slots.titanium, xf, mstfV(pos.x, pos.y, zRear+length*0.12), mstfV(radius*3.4, 0.035, length*0.18))
	mstfAddBox(slots.titanium, xf, mstfV(pos.x, pos.y, zRear+length*0.12), mstfV(0.035, radius*3.4, length*0.18))
}

// mstfAddLandingSkid adds an articulated strut with beveled landing ski pad.
func mstfAddLandingSkid(slots *mstfMatSlots, xf mstfXform, attach mstfVec3, drop, skidLen, skidW float64) {
	foot := mstfV(attach.x, attach.y-drop, attach.z)
	// Main shock strut.
	mstfAddCylinder(slots.titanium, xf, foot, attach, 0.09, 0.11, 8, true, true)
	// Angled diagonal brace.
	braceTop := mstfV(attach.x, attach.y, attach.z-0.55)
	braceMid := mstfV(attach.x, attach.y-drop*0.65, attach.z-0.05)
	mstfAddCylinder(slots.titanium, xf, braceMid, braceTop, 0.055, 0.065, 8, true, true)
	// Beveled landing ski pad.
	mstfAddBox(slots.titanium, xf, mstfV(foot.x, foot.y-0.07, foot.z), mstfV(skidW, 0.14, skidLen))
	// Upturned front toe of ski.
	mstfAddBox(slots.accent, xf, mstfV(foot.x, foot.y-0.02, foot.z+skidLen*0.5+0.12), mstfV(skidW*0.92, 0.09, 0.28))
}

// mstfBuildInterceptor constructs a sleek space superiority starfighter with faceted dart nose,
// bubble canopy, split X-wing laser-tipped wings, and quad rear thrusters.
func mstfBuildInterceptor(slots *mstfMatSlots, rng *mstfRNG, skids bool) {
	id := mstfXform{}
	// Multi-station octagonal fuselage from rear (-5.8) to dart nose (+7.4).
	hullRings := [][]mstfVec3{
		mstfOctRing(0, 0.05, -5.80, 0.88, 0.62, 0.56, 0.65),
		mstfOctRing(0, 0.08, -3.60, 1.18, 0.78, 0.64, 0.62),
		mstfOctRing(0, 0.12, -1.20, 1.24, 0.86, 0.66, 0.58),
		mstfOctRing(0, 0.10, 1.40, 1.02, 0.72, 0.58, 0.55),
		mstfOctRing(0, 0.02, 4.10, 0.66, 0.48, 0.42, 0.50),
		mstfOctRing(0, -0.04, 6.20, 0.30, 0.24, 0.22, 0.45),
		mstfOctRing(0, -0.06, 7.40, 0.05, 0.05, 0.05, 0.40),
	}
	mstfAddLoftFaceted(slots.hull, id, hullRings, true, true)

	// Nose accent chevron band and ventral chin target-lock sensor pod.
	mstfAddBox(slots.accent, id, mstfV(0, 0.48, 3.25), mstfV(0.76, 0.12, 1.35))
	mstfAddBox(slots.titanium, id, mstfV(0, -0.44, 4.55), mstfV(0.38, 0.24, 1.20))
	mstfAddCylinder(slots.glow, id, mstfV(0, -0.44, 5.10), mstfV(0, -0.44, 5.24), 0.10, 0.08, 10, true, true)

	// Swept forward canard winglets.
	for _, side := range []float64{-1, 1} {
		canard := [][5]float64{
			{0.58, 0.02, 4.45, 3.10, 0.14},
			{1.65, -0.04, 3.65, 2.85, 0.08},
		}
		mstfAddWingPanel(slots.accent, id, side, canard)
	}

	// Streamlined bubble cockpit canopy.
	mstfAddCanopy(slots, id, -1.65, 2.15, 0.72, 0.72, 0.84, false)

	// Dorsal spine fairing & comms mast.
	mstfAddBox(slots.hull, id, mstfV(0, 0.92, -3.20), mstfV(0.74, 0.46, 3.40))
	mstfAddBox(slots.accent, id, mstfV(0, 1.16, -3.10), mstfV(0.32, 0.08, 2.80))
	mstfFin := [][5]float64{
		{0, 1.05, -2.50, -5.20, 0.18},
		{0, 2.05, -3.85, -5.55, 0.08},
	}
	mstfAddFinPanel(slots.hull, id, mstfFin)
	mstfAddBox(slots.accent, id, mstfV(0, 1.72, -4.70), mstfV(0.14, 0.24, 1.35))

	// Split X-wing twin-level swept wings (upper +14 deg, lower -14 deg) with wingtip laser cannons.
	splayDeg := 13.5 + rng.rangeF(-1.5, 1.5)
	splayRad := splayDeg * math.Pi / 180.0
	for _, side := range []float64{-1, 1} {
		for _, level := range []float64{-1, 1} {
			wingXF := mstfXform{
				pos:  mstfV(side*1.05, level*0.18, -1.80),
				rotZ: side * level * splayRad,
			}
			// Main swept airfoil wing.
			wingStations := [][5]float64{
				{0.00, 0.0, 1.55, -2.20, 0.26},
				{2.30, 0.0, 0.55, -2.35, 0.19},
				{4.35, 0.0, -0.55, -2.45, 0.13},
			}
			mstfAddWingPanel(slots.hull, wingXF, side, wingStations)

			// Squadron accent stripe panel along mid-wing.
			mstfAddBox(slots.accent, wingXF, mstfV(side*2.15, level*0.09, -0.95), mstfV(1.15, 0.08, 2.10))

			// Wingtip laser cannon pointing forward (+Z).
			mstfAddLaserCannon(slots, wingXF, mstfV(side*4.38, 0.0, -2.05), 3.45)
		}
	}

	// Quad rear thruster nacelles clustered around the aft fuselage.
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			podCenter := mstfV(sx*1.12, sy*0.58+0.06, -4.45)
			mstfAddThrusterPod(slots, id, podCenter, 2.95, 0.44, 14)
		}
	}

	// Subtle seed-driven dorsal hull greeble plates & radiator vents.
	greebleCount := 3
	for i := 0; i < greebleCount; i++ {
		gz := -1.8 + float64(i)*1.4 + rng.rangeF(-0.18, 0.18)
		gw := 0.34 + rng.rangeF(-0.05, 0.08)
		mstfAddBox(slots.titanium, id, mstfV(0.82, 0.52, gz), mstfV(gw, 0.08, 0.52))
		mstfAddBox(slots.titanium, id, mstfV(-0.82, 0.52, gz), mstfV(gw, 0.08, 0.52))
	}

	// Retractable three-point landing skids.
	if skids {
		mstfAddLandingSkid(slots, id, mstfV(0, -0.45, 3.60), 0.95, 1.35, 0.36)
		mstfAddLandingSkid(slots, id, mstfV(-1.65, -0.55, -2.60), 0.95, 1.55, 0.42)
		mstfAddLandingSkid(slots, id, mstfV(1.65, -0.55, -2.60), 0.95, 1.55, 0.42)
	}
}

// mstfBuildBomber constructs a heavy twin-hull strike starfighter with armored nose turret,
// under-wing torpedo/missile pylons, wide twin rectangular ion engine nacelles, and rear dorsal fins.
func mstfBuildBomber(slots *mstfMatSlots, rng *mstfRNG, skids bool) {
	id := mstfXform{}

	// Twin parallel armored hull booms at X = ±1.85.
	for _, side := range []float64{-1, 1} {
		cx := side * 1.85
		boomRings := [][]mstfVec3{
			mstfOctRing(cx, 0.10, -7.20, 1.12, 0.86, 0.74, 0.72),
			mstfOctRing(cx, 0.14, -4.00, 1.24, 0.96, 0.80, 0.70),
			mstfOctRing(cx, 0.16, 0.60, 1.22, 0.94, 0.80, 0.68),
			mstfOctRing(cx, 0.10, 4.40, 1.02, 0.76, 0.68, 0.65),
			mstfOctRing(cx, 0.00, 6.80, 0.68, 0.50, 0.48, 0.60),
			mstfOctRing(cx, -0.05, 7.80, 0.24, 0.22, 0.20, 0.50),
		}
		mstfAddLoftFaceted(slots.hull, id, boomRings, true, true)

		// Squadron accent shoulder stripe on each boom.
		mstfAddBox(slots.accent, id, mstfV(cx, 1.06, 1.20), mstfV(0.86, 0.12, 5.80))
		// Forward boom intake louver grille.
		mstfAddBox(slots.titanium, id, mstfV(cx, 0.15, 5.80), mstfV(0.74, 0.46, 0.85))
		mstfAddBox(slots.glow, id, mstfV(cx, 0.15, 6.24), mstfV(0.46, 0.14, 0.08))
	}

	// Central armored bridge / bomb-bay wing box linking the twin hulls.
	mstfAddBox(slots.hull, id, mstfV(0, 0.18, -0.60), mstfV(3.80, 1.22, 7.60))
	mstfAddBox(slots.titanium, id, mstfV(0, -0.52, -0.80), mstfV(2.30, 0.36, 5.20)) // Ventral bomb-bay doors
	mstfAddBox(slots.accent, id, mstfV(0, 0.82, 0.40), mstfV(1.60, 0.10, 4.40))

	// Armored multi-crew canopy perched on the central bridge.
	mstfAddCanopy(slots, id, -1.40, 3.10, 0.76, 1.16, 0.92, true)

	// Forward armored chin turret with twin rotary autocannons.
	mstfAddCylinder(slots.titanium, id, mstfV(0, -0.86, 3.15), mstfV(0, -0.35, 3.15), 0.62, 0.68, 12, true, true)
	mstfAddBox(slots.hull, id, mstfV(0, -0.64, 3.45), mstfV(0.92, 0.44, 0.86))
	mstfAddCylinder(slots.titanium, id, mstfV(-0.24, -0.64, 3.80), mstfV(-0.24, -0.64, 5.45), 0.09, 0.075, 8, true, true)
	mstfAddCylinder(slots.titanium, id, mstfV(0.24, -0.64, 3.80), mstfV(0.24, -0.64, 5.45), 0.09, 0.075, 8, true, true)
	mstfAddCylinder(slots.glow, id, mstfV(-0.24, -0.64, 5.42), mstfV(-0.24, -0.64, 5.50), 0.05, 0.04, 8, true, true)
	mstfAddCylinder(slots.glow, id, mstfV(0.24, -0.64, 5.42), mstfV(0.24, -0.64, 5.50), 0.05, 0.04, 8, true, true)

	// Heavy swept outer strike wings + under-wing torpedo/missile pylons.
	for _, side := range []float64{-1, 1} {
		wingStations := [][5]float64{
			{2.85, 0.18, 2.30, -3.10, 0.56},
			{4.85, 0.05, 1.25, -3.40, 0.40},
			{7.20, -0.22, -0.30, -3.65, 0.24},
		}
		mstfAddWingPanel(slots.hull, id, side, wingStations)
		mstfAddBox(slots.accent, id, mstfV(side*5.10, 0.22, -1.45), mstfV(1.45, 0.12, 2.60))

		// Wingtip nav strobe & armored fairing.
		mstfAddBox(slots.titanium, id, mstfV(side*7.20, -0.22, -1.95), mstfV(0.26, 0.34, 3.40))
		mstfAddBox(slots.glow, id, mstfV(side*7.35, -0.22, -0.35), mstfV(0.08, 0.12, 0.36))

		// Two under-wing ordnance hardpoints per wing with proton torpedoes.
		for pIdx, px := range []float64{3.95, 5.55} {
			pz := -0.45 - float64(pIdx)*0.65
			pylonY := -0.18 - float64(pIdx)*0.10
			mstfAddBox(slots.titanium, id, mstfV(side*px, pylonY-0.24, pz), mstfV(0.18, 0.48, 1.55))
			mstfAddMissile(slots, id, mstfV(side*px, pylonY-0.60, pz+0.20), 2.55, 0.19)
		}
	}

	// Wide twin rectangular ion engine nacelles at rear of each boom.
	for _, side := range []float64{-1, 1} {
		cx := side * 1.85
		// Armored rectangular shroud.
		mstfAddBox(slots.titanium, id, mstfV(cx, 0.14, -7.25), mstfV(2.35, 1.48, 1.65))
		// Top & bottom vectoring thrust vanes.
		mstfAddBox(slots.titanium, id, mstfV(cx, 0.94, -7.85), mstfV(2.15, 0.14, 0.72))
		mstfAddBox(slots.titanium, id, mstfV(cx, -0.66, -7.85), mstfV(2.15, 0.14, 0.72))
		// Wide rectangular emissive ion core slot.
		mstfAddBox(slots.glow, id, mstfV(cx, 0.14, -8.08), mstfV(1.88, 0.88, 0.16))

		// Rear dorsal canted stabilizer fins rising from each boom.
		cant := side * (0.42 + rng.rangeF(-0.06, 0.06))
		fin := [][5]float64{
			{cx, 0.95, -3.20, -7.10, 0.28},
			{cx + cant, 2.75, -5.20, -7.55, 0.12},
		}
		mstfAddFinPanel(slots.hull, id, fin)
		mstfAddBox(slots.accent, id, mstfV(cx+cant*0.65, 2.10, -6.35), mstfV(0.22, 0.36, 1.65))
	}

	// Four-point heavy landing skids.
	if skids {
		for _, side := range []float64{-1, 1} {
			mstfAddLandingSkid(slots, id, mstfV(side*1.85, -0.62, 4.10), 1.05, 1.65, 0.52)
			mstfAddLandingSkid(slots, id, mstfV(side*1.85, -0.68, -4.60), 1.05, 1.85, 0.56)
		}
	}
}

// mstfBuildRecon constructs a stealth delta-wing planetary/orbital scout craft with blended
// lifting-body chine, forward-swept wingtip sensor booms, recessed dorsal dish, and twin vectored exhausts.
func mstfBuildRecon(slots *mstfMatSlots, rng *mstfRNG, skids bool) {
	id := mstfXform{}

	// Blended lifting-body stealth chine fuselage (low profile, wide chine).
	hullRings := [][]mstfVec3{
		mstfOctRing(0, 0.05, -6.20, 1.85, 0.60, 0.36, 0.74),
		mstfOctRing(0, 0.08, -3.40, 2.25, 0.78, 0.42, 0.72),
		mstfOctRing(0, 0.10, 0.20, 1.95, 0.82, 0.42, 0.68),
		mstfOctRing(0, 0.06, 3.60, 1.25, 0.56, 0.34, 0.62),
		mstfOctRing(0, 0.00, 6.20, 0.52, 0.26, 0.20, 0.52),
		mstfOctRing(0, -0.02, 7.60, 0.06, 0.05, 0.05, 0.45),
	}
	mstfAddLoftFaceted(slots.hull, id, hullRings, true, true)

	// Flush faceted stealth cockpit canopy.
	mstfAddCanopy(slots, id, 0.40, 4.10, 0.54, 0.78, 0.62, true)

	// Recessed dorsal AWACS / phased-array sensor dish bay.
	dishZ := -2.35 + rng.rangeF(-0.20, 0.20)
	mstfAddCylinder(slots.titanium, id, mstfV(0, 0.66, dishZ), mstfV(0, 0.88, dishZ), 1.28, 1.22, 16, true, true)
	mstfAddCylinder(slots.glow, id, mstfV(0, 0.85, dishZ), mstfV(0, 0.91, dishZ), 1.12, 1.06, 16, true, true)
	// Tilted stealth radome saucer + central feed horn.
	dishXF := mstfXform{pos: mstfV(0, 1.08, dishZ), rotX: -0.10}
	mstfAddCylinder(slots.hull, dishXF, mstfV(0, -0.08, 0), mstfV(0, 0.10, 0), 1.02, 0.68, 16, true, true)
	mstfAddCylinder(slots.accent, dishXF, mstfV(0, 0.08, 0), mstfV(0, 0.18, 0), 0.42, 0.14, 12, true, true)
	mstfAddCylinder(slots.titanium, dishXF, mstfV(0, 0.16, 0), mstfV(0, 0.44, 0), 0.06, 0.025, 8, true, true)

	// Stealth cranked-arrow delta wings + forward-swept wingtip sensor booms.
	for _, side := range []float64{-1, 1} {
		deltaStations := [][5]float64{
			{1.65, 0.06, 3.10, -5.60, 0.46},
			{3.85, 0.02, 0.40, -5.85, 0.28},
			{6.10, -0.04, -2.50, -5.50, 0.14},
		}
		mstfAddWingPanel(slots.hull, id, side, deltaStations)

		// Stealth accent chevron trim along mid-wing.
		mstfAddBox(slots.accent, id, mstfV(side*3.60, 0.19, -2.85), mstfV(1.55, 0.07, 2.40))

		// Low-observable canted twin tail rudders.
		rudder := [][5]float64{
			{side * 1.95, 0.46, -3.50, -6.10, 0.18},
			{side * 2.95, 1.55, -5.10, -6.45, 0.08},
		}
		mstfAddFinPanel(slots.hull, id, rudder)
		mstfAddBox(slots.accent, id, mstfV(side*2.65, 1.20, -5.85), mstfV(0.14, 0.22, 1.15))

		// Forward-swept wingtip sensor/EW booms.
		bx := side * 6.18
		mstfAddCylinder(slots.titanium, id, mstfV(bx, -0.04, -5.40), mstfV(bx, -0.04, 0.45), 0.22, 0.16, 10, true, true)
		mstfAddCylinder(slots.hull, id, mstfV(bx, -0.04, 0.45), mstfV(bx, -0.04, 1.95), 0.16, 0.03, 10, true, true)
		// Sensor boom side scanner array & telemetry beacon.
		mstfAddBox(slots.accent, id, mstfV(bx, 0.12, -2.40), mstfV(0.14, 0.12, 2.20))
		mstfAddCylinder(slots.glow, id, mstfV(bx, -0.04, 1.88), mstfV(bx, -0.04, 2.08), 0.045, 0.02, 8, true, true)
	}

	// Twin vectored flat-wedge stealth exhausts.
	for _, side := range []float64{-1, 1} {
		ex := side * 0.92
		mstfAddBox(slots.titanium, id, mstfV(ex, 0.06, -6.45), mstfV(1.38, 0.62, 1.15))
		// Serrated chevron upper/lower baffles.
		mstfAddBox(slots.hull, id, mstfV(ex, 0.40, -6.85), mstfV(1.26, 0.10, 0.58))
		mstfAddBox(slots.hull, id, mstfV(ex, -0.28, -6.85), mstfV(1.26, 0.10, 0.58))
		// Recessed emissive vectored exhaust slit.
		mstfAddBox(slots.glow, id, mstfV(ex, 0.06, -7.04), mstfV(1.06, 0.24, 0.12))
	}

	// Compact stealth tri-gear landing skids.
	if skids {
		mstfAddLandingSkid(slots, id, mstfV(0, -0.26, 4.10), 0.85, 1.25, 0.34)
		mstfAddLandingSkid(slots, id, mstfV(-2.25, -0.30, -3.20), 0.85, 1.45, 0.38)
		mstfAddLandingSkid(slots, id, mstfV(2.25, -0.30, -3.20), 0.85, 1.45, 0.38)
	}
}

func mstfMaterialPalette(livery string) [5]scenemodel.Material {
	type matSpec struct {
		hullColor   [3]float32
		hullMetal   float32
		hullRough   float32
		accentColor [3]float32
		titColor    [3]float32
		canopyColor [3]float32
		glowColor   [3]float32
		glowEmit    float32
	}

	var sp matSpec
	switch livery {
	case "obsidian":
		sp = matSpec{
			hullColor: [3]float32{0.16, 0.17, 0.20}, hullMetal: 0.34, hullRough: 0.36,
			accentColor: [3]float32{0.92, 0.48, 0.10},
			titColor:    [3]float32{0.10, 0.11, 0.13},
			canopyColor: [3]float32{0.18, 0.11, 0.05},
			glowColor:   [3]float32{1.00, 0.46, 0.12}, glowEmit: 2.4,
		}
	case "cobalt":
		sp = matSpec{
			hullColor: [3]float32{0.26, 0.36, 0.50}, hullMetal: 0.28, hullRough: 0.38,
			accentColor: [3]float32{0.90, 0.72, 0.18},
			titColor:    [3]float32{0.20, 0.23, 0.28},
			canopyColor: [3]float32{0.05, 0.12, 0.22},
			glowColor:   [3]float32{0.22, 0.82, 1.00}, glowEmit: 2.3,
		}
	case "desert":
		sp = matSpec{
			hullColor: [3]float32{0.76, 0.67, 0.52}, hullMetal: 0.18, hullRough: 0.48,
			accentColor: [3]float32{0.74, 0.26, 0.12},
			titColor:    [3]float32{0.24, 0.22, 0.20},
			canopyColor: [3]float32{0.10, 0.14, 0.16},
			glowColor:   [3]float32{1.00, 0.62, 0.18}, glowEmit: 2.2,
		}
	default: // vanguard (ceramic white/gray + crimson squadron stripes + cyan plasma)
		sp = matSpec{
			hullColor: [3]float32{0.84, 0.86, 0.89}, hullMetal: 0.22, hullRough: 0.36,
			accentColor: [3]float32{0.78, 0.16, 0.18},
			titColor:    [3]float32{0.22, 0.24, 0.28},
			canopyColor: [3]float32{0.06, 0.14, 0.20},
			glowColor:   [3]float32{0.18, 0.88, 1.00}, glowEmit: 2.5,
		}
	}

	return [5]scenemodel.Material{
		{
			Name:      "starfighter_hull",
			BaseColor: math3d.Vec4{X: sp.hullColor[0], Y: sp.hullColor[1], Z: sp.hullColor[2], W: 1.0},
			Metallic:  sp.hullMetal,
			Roughness: sp.hullRough,
		},
		{
			Name:      "starfighter_accent",
			BaseColor: math3d.Vec4{X: sp.accentColor[0], Y: sp.accentColor[1], Z: sp.accentColor[2], W: 1.0},
			Metallic:  0.25,
			Roughness: 0.35,
		},
		{
			Name:      "starfighter_titanium",
			BaseColor: math3d.Vec4{X: sp.titColor[0], Y: sp.titColor[1], Z: sp.titColor[2], W: 1.0},
			Metallic:  0.84,
			Roughness: 0.30,
		},
		{
			Name:      "starfighter_canopy",
			BaseColor: math3d.Vec4{X: sp.canopyColor[0], Y: sp.canopyColor[1], Z: sp.canopyColor[2], W: 1.0},
			Metallic:  0.15,
			Roughness: 0.08,
		},
		{
			Name:      "starfighter_glow",
			BaseColor: math3d.Vec4{X: sp.glowColor[0], Y: sp.glowColor[1], Z: sp.glowColor[2], W: 1.0},
			Emissive: math3d.Vec3{
				X: sp.glowColor[0] * sp.glowEmit,
				Y: sp.glowColor[1] * sp.glowEmit,
				Z: sp.glowColor[2] * sp.glowEmit,
			},
			Metallic:  0.05,
			Roughness: 0.15,
		},
	}
}

// mstfBuildScene constructs the procedural starfighter scene, scales to requested dimensions,
// and grounds the mesh cleanly at y = 0.
func mstfBuildScene(opts mstfOptions) (*scenemodel.Built, mstfReport, error) {
	rng := mstfNewRNG(opts.Seed)
	slots := mstfNewMatSlots()

	switch opts.Style {
	case "bomber":
		mstfBuildBomber(slots, rng, opts.Skids)
	case "recon":
		mstfBuildRecon(slots, rng, opts.Skids)
	default:
		mstfBuildInterceptor(slots, rng, opts.Skids)
	}

	// Measure raw canonical bounds.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range slots.all() {
		for _, v := range sub.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	defW, defH, defD := mstfDefaultDims(opts.Style)
	targetW := defW
	targetH := defH
	targetD := defD
	if opts.Width > 0 {
		targetW = opts.Width
	}
	if opts.Height > 0 {
		targetH = opts.Height
	}
	if opts.Depth > 0 {
		targetD = opts.Depth
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-6)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-6)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-6)

	sx := targetW / rawW
	sy := targetH / rawH
	sz := targetD / rawD

	// Center X and Z around 0, scale to exact target dimensions, transform normals cleanly, and ground minY = 0.
	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sub := range slots.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - rawMin[1]) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nn := mstfNorm(mstfV(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ))
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}

	palette := mstfMaterialPalette(opts.Livery)
	subs := slots.all()
	parts := make([]scenemodel.Part, 0, len(subs))
	matNames := make([]string, 0, len(subs))
	for i, sub := range subs {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   palette[i],
		})
		matNames = append(matNames, palette[i].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("starfighter")
	if err := root.AddChild(node); err != nil {
		return nil, mstfReport{}, fmt.Errorf("gen mesh starfighter: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"starfighter": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "starfighter",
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

	rep := mstfReport{
		Style:     opts.Style,
		Livery:    opts.Livery,
		Width:     mstfRound6(bMax[0] - bMin[0]),
		Height:    mstfRound6(bMax[1] - bMin[1]),
		Depth:     mstfRound6(bMax[2] - bMin[2]),
		Skids:     opts.Skids,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mstfCleanVec3(bMin),
		BoundsMax: mstfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstfRound6(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mstfCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = mstfRound6(v[i])
	}
	return v
}

func mstfWriteGLB(outPath string, opts mstfOptions) (mstfReport, error) {
	built, rep, err := mstfBuildScene(opts)
	if err != nil {
		return mstfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstfReport{}, fmt.Errorf("gen mesh starfighter: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstfReport{}, fmt.Errorf("gen mesh starfighter: mkdir: %w", err)
	}
	if err := mstfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstfReport{}, fmt.Errorf("gen mesh starfighter: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mstfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshstarfighter-*.tmp")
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
