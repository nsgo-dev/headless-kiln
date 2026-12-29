package meshcl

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

const (
	mckgDefaultStyle  = "train"
	mckgDefaultWidth  = 2.4
	mckgDefaultDepth  = 0.72
	mckgDefaultHeight = 1.85
	mckgDefaultSeed   = int64(1)
)

var MeshclockworkgearCommand = &clikit.Command{
	Name:    "meshclockworkgear",
	Summary: "Generate procedural steampunk clockwork gearwork GLBs (train, escapement, planetary)",
	Define:  mckgDefine,
}

type mckgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Seed   int64
}

type mckgReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mckgResult struct {
	clikit.Result
	mckgReport
}

func mckgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mckgDefaultStyle, "clockwork `style`: train, escapement, or planetary")
	fs.Float64Var(&width, "width", mckgDefaultWidth, "overall assembly `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mckgDefaultDepth, "overall assembly `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mckgDefaultHeight, "overall assembly `height` in meters (> 0)")
	fs.Int64Var(&seed, "seed", mckgDefaultSeed, "deterministic PRNG `seed` for gear phasing and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh clockworkgear takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh clockworkgear needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mckgValidStyle(styleNorm) {
			return clikit.Usagef("-style must be train, escapement, or planetary, got %q", style)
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

		opts := mckgOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		rep, err := mckgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mckgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshclockworkgear"},
			mckgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mckgValidStyle(s string) bool {
	switch s {
	case "train", "escapement", "planetary":
		return true
	default:
		return false
	}
}

// mckgRNG is a deterministic splitmix64 PRNG for repeatable clockwork phasing and detail jitter.
type mckgRNG struct {
	state uint64
}

func mckgNewRNG(seed int64) *mckgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mckgRNG{state: s}
}

func (r *mckgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mckgRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mckgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mckgVec3 struct {
	x, y, z float64
}

func mckgAdd(a, b mckgVec3) mckgVec3           { return mckgVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mckgSub(a, b mckgVec3) mckgVec3           { return mckgVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mckgScale(a mckgVec3, s float64) mckgVec3 { return mckgVec3{a.x * s, a.y * s, a.z * s} }
func mckgDot(a, b mckgVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }
func mckgCross(a, b mckgVec3) mckgVec3 {
	return mckgVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mckgLen(a mckgVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mckgNorm(a mckgVec3) mckgVec3 {
	l := mckgLen(a)
	if l <= 1e-12 {
		return mckgVec3{0, 1, 0}
	}
	return mckgVec3{a.x / l, a.y / l, a.z / l}
}

func mckgBasisFromAxis(axis mckgVec3) (mckgVec3, mckgVec3, mckgVec3) {
	w := mckgNorm(axis)
	ref := mckgVec3{0, 1, 0}
	if math.Abs(mckgDot(w, ref)) > 0.92 {
		ref = mckgVec3{1, 0, 0}
	}
	u := mckgNorm(mckgCross(ref, w))
	v := mckgCross(w, u)
	return u, v, w
}

func mckgHexColor(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(r) / 255.0,
		Y: float32(g) / 255.0,
		Z: float32(b) / 255.0,
		W: 1.0,
	}
}

// mckgSubmesh accumulates indexed triangles with unit normals and UVs.
type mckgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mckgSubmesh) addVertex(p, n mckgVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := mckgNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mckgSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mckgSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mckgSubmesh) translateY(dy float64) {
	for i := range s.positions {
		s.positions[i].Y += float32(dy)
	}
}

type mckgMaterials struct {
	brass  *mckgSubmesh
	bronze *mckgSubmesh
	steel  *mckgSubmesh
	iron   *mckgSubmesh
	copper *mckgSubmesh
}

func mckgNewMaterials() *mckgMaterials {
	return &mckgMaterials{
		brass:  &mckgSubmesh{},
		bronze: &mckgSubmesh{},
		steel:  &mckgSubmesh{},
		iron:   &mckgSubmesh{},
		copper: &mckgSubmesh{},
	}
}

func (m *mckgMaterials) all() []*mckgSubmesh {
	return []*mckgSubmesh{m.brass, m.bronze, m.steel, m.iron, m.copper}
}

// mckgAddBox adds an axis-aligned box with clean per-face outward normals and metric UVs.
func mckgAddBox(sub *mckgSubmesh, center, size mckgVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	x0, x1 := center.x-hx, center.x+hx
	y0, y1 := center.y-hy, center.y+hy
	z0, z1 := center.z-hz, center.z+hz

	type face struct {
		pts [4]mckgVec3
		n   mckgVec3
		su  float64
		sv  float64
	}
	faces := []face{
		// +Z front
		{[4]mckgVec3{{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1}}, mckgVec3{0, 0, 1}, size.x, size.y},
		// -Z back
		{[4]mckgVec3{{x1, y0, z0}, {x0, y0, z0}, {x0, y1, z0}, {x1, y1, z0}}, mckgVec3{0, 0, -1}, size.x, size.y},
		// +X right
		{[4]mckgVec3{{x1, y0, z1}, {x1, y0, z0}, {x1, y1, z0}, {x1, y1, z1}}, mckgVec3{1, 0, 0}, size.z, size.y},
		// -X left
		{[4]mckgVec3{{x0, y0, z0}, {x0, y0, z1}, {x0, y1, z1}, {x0, y1, z0}}, mckgVec3{-1, 0, 0}, size.z, size.y},
		// +Y top
		{[4]mckgVec3{{x0, y1, z1}, {x1, y1, z1}, {x1, y1, z0}, {x0, y1, z0}}, mckgVec3{0, 1, 0}, size.x, size.z},
		// -Y bottom
		{[4]mckgVec3{{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1}}, mckgVec3{0, -1, 0}, size.x, size.z},
	}

	for _, f := range faces {
		i0 := sub.addVertex(f.pts[0], f.n, 0, 0)
		i1 := sub.addVertex(f.pts[1], f.n, f.su, 0)
		i2 := sub.addVertex(f.pts[2], f.n, f.su, f.sv)
		i3 := sub.addVertex(f.pts[3], f.n, 0, f.sv)
		sub.addQuad(i0, i1, i2, i3)
	}
}

// mckgAddOrientedBeam adds a rectangular strut from point a to b with local width (in XY-perp) and depth (along Z-like).
func mckgAddOrientedBeam(sub *mckgSubmesh, a, b mckgVec3, width, thick float64) {
	axis := mckgSub(b, a)
	length := mckgLen(axis)
	if length <= 1e-8 {
		return
	}
	u, v, w := mckgBasisFromAxis(axis)
	hw := width * 0.5
	ht := thick * 0.5

	corner := func(base mckgVec3, su, sv float64) mckgVec3 {
		return mckgAdd(mckgAdd(base, mckgScale(u, su*hw)), mckgScale(v, sv*ht))
	}

	a00 := corner(a, -1, -1)
	a10 := corner(a, 1, -1)
	a11 := corner(a, 1, 1)
	a01 := corner(a, -1, 1)

	b00 := corner(b, -1, -1)
	b10 := corner(b, 1, -1)
	b11 := corner(b, 1, 1)
	b01 := corner(b, -1, 1)

	addFace := func(p0, p1, p2, p3, n mckgVec3, us, vs float64) {
		i0 := sub.addVertex(p0, n, 0, 0)
		i1 := sub.addVertex(p1, n, us, 0)
		i2 := sub.addVertex(p2, n, us, vs)
		i3 := sub.addVertex(p3, n, 0, vs)
		sub.addQuad(i0, i1, i2, i3)
	}

	// Side faces
	addFace(a00, a10, b10, b00, mckgScale(v, -1), width, length)
	addFace(a10, a11, b11, b10, u, thick, length)
	addFace(a11, a01, b01, b11, v, width, length)
	addFace(a01, a00, b00, b01, mckgScale(u, -1), thick, length)
	// End caps
	addFace(a01, a11, a10, a00, mckgScale(w, -1), width, thick)
	addFace(b00, b10, b11, b01, w, width, thick)
}

// mckgAddCylinder adds a cylinder or frustum along a->b with smooth radial normals and flat end caps.
func mckgAddCylinder(sub *mckgSubmesh, a, b mckgVec3, r0, r1 float64, segs int, capA, capB bool) {
	axis := mckgSub(b, a)
	length := mckgLen(axis)
	if length <= 1e-8 || segs < 3 {
		return
	}
	u, v, w := mckgBasisFromAxis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mckgAdd(mckgScale(u, ca), mckgScale(v, sa))
		n := mckgNorm(mckgAdd(radDir, mckgScale(w, slope)))
		p0 := mckgAdd(a, mckgScale(radDir, r0))
		p1 := mckgAdd(b, mckgScale(radDir, r1))
		sub.addVertex(p0, n, t, 0)
		sub.addVertex(p1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		k := baseIdx + uint32(i*2)
		sub.addQuad(k, k+2, k+3, k+1)
	}

	if capA && r0 > 1e-8 {
		nA := mckgScale(w, -1)
		cIdx := sub.addVertex(a, nA, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mckgAdd(mckgScale(u, ca), mckgScale(v, sa))
			p := mckgAdd(a, mckgScale(radDir, r0))
			sub.addVertex(p, nA, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if capB && r1 > 1e-8 {
		nB := w
		cIdx := sub.addVertex(b, nB, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mckgAdd(mckgScale(u, ca), mckgScale(v, sa))
			p := mckgAdd(b, mckgScale(radDir, r1))
			sub.addVertex(p, nB, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// mckgAddTube adds a hollow cylinder (ring/sleeve) from a to b with outer radius rOut and inner radius rIn.
func mckgAddTube(sub *mckgSubmesh, a, b mckgVec3, rOut, rIn float64, segs int) {
	axis := mckgSub(b, a)
	length := mckgLen(axis)
	if length <= 1e-8 || segs < 3 || rOut <= rIn {
		return
	}
	u, v, w := mckgBasisFromAxis(axis)

	// Outer cylindrical wall
	outStart := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := mckgAdd(mckgScale(u, ca), mckgScale(v, sa))
		sub.addVertex(mckgAdd(a, mckgScale(rd, rOut)), rd, t, 0)
		sub.addVertex(mckgAdd(b, mckgScale(rd, rOut)), rd, t, length)
	}
	for i := 0; i < segs; i++ {
		k := outStart + uint32(i*2)
		sub.addQuad(k, k+2, k+3, k+1)
	}

	// Inner cylindrical wall (inward normals)
	inStart := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := mckgAdd(mckgScale(u, ca), mckgScale(v, sa))
		ni := mckgScale(rd, -1)
		sub.addVertex(mckgAdd(a, mckgScale(rd, rIn)), ni, t, 0)
		sub.addVertex(mckgAdd(b, mckgScale(rd, rIn)), ni, t, length)
	}
	for i := 0; i < segs; i++ {
		k := inStart + uint32(i*2)
		sub.addQuad(k, k+1, k+3, k+2)
	}

	// Annular cap at a (-w)
	nA := mckgScale(w, -1)
	capAStart := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := mckgAdd(mckgScale(u, ca), mckgScale(v, sa))
		sub.addVertex(mckgAdd(a, mckgScale(rd, rIn)), nA, t, 0)
		sub.addVertex(mckgAdd(a, mckgScale(rd, rOut)), nA, t, 1)
	}
	for i := 0; i < segs; i++ {
		k := capAStart + uint32(i*2)
		sub.addQuad(k, k+2, k+3, k+1)
	}

	// Annular cap at b (+w)
	nB := w
	capBStart := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := mckgAdd(mckgScale(u, ca), mckgScale(v, sa))
		sub.addVertex(mckgAdd(b, mckgScale(rd, rIn)), nB, t, 0)
		sub.addVertex(mckgAdd(b, mckgScale(rd, rOut)), nB, t, 1)
	}
	for i := 0; i < segs; i++ {
		k := capBStart + uint32(i*2)
		sub.addQuad(k, k+1, k+3, k+2)
	}
}

// mckgAddDome adds a hemispherical dome (rivet head, hub cap, oil cup, pendulum bob face).
func mckgAddDome(sub *mckgSubmesh, center, normal mckgVec3, radius float64, latSegs, lonSegs int) {
	if radius <= 1e-8 || latSegs < 2 || lonSegs < 4 {
		return
	}
	u, v, w := mckgBasisFromAxis(normal)
	ringStride := uint32(lonSegs + 1)
	base := uint32(len(sub.positions))

	for lat := 0; lat <= latSegs; lat++ {
		phi := float64(lat) / float64(latSegs) * (math.Pi * 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			theta := float64(lon) / float64(lonSegs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dir := mckgAdd(mckgAdd(mckgScale(u, cp*ct), mckgScale(v, cp*st)), mckgScale(w, sp))
			p := mckgAdd(center, mckgScale(dir, radius))
			sub.addVertex(p, dir, float64(lon)/float64(lonSegs), float64(lat)/float64(latSegs))
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			r0 := base + uint32(lat)*ringStride + uint32(lon)
			r1 := r0 + ringStride
			sub.addQuad(r0, r0+1, r1+1, r1)
		}
	}
}

// mckgAddTorus adds a torus ring around center with symmetry axis.
func mckgAddTorus(sub *mckgSubmesh, center, axis mckgVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-8 || minorR <= 1e-8 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	u, v, w := mckgBasisFromAxis(axis)
	stride := uint32(minorSegs + 1)
	base := uint32(len(sub.positions))

	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mckgAdd(mckgScale(u, ct), mckgScale(v, st))
		ringCenter := mckgAdd(center, mckgScale(radDir, majorR))
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mckgAdd(mckgScale(radDir, cp), mckgScale(w, sp))
			p := mckgAdd(ringCenter, mckgScale(n, minorR))
			sub.addVertex(p, n, tu*4.0, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			k0 := base + uint32(i)*stride + uint32(j)
			k1 := k0 + stride
			sub.addQuad(k0, k1, k1+1, k0+1)
		}
	}
}

// mckgAddHexBolt adds a hexagonal bolt head and circular washer along axis starting at base.
func mckgAddHexBolt(sub *mckgSubmesh, base, axis mckgVec3, headR, headH float64) {
	w := mckgNorm(axis)
	washerH := headH * 0.25
	mckgAddCylinder(sub, base, mckgAdd(base, mckgScale(w, washerH)), headR*1.25, headR*1.25, 12, true, true)
	mckgAddCylinder(sub, mckgAdd(base, mckgScale(w, washerH)), mckgAdd(base, mckgScale(w, headH)), headR, headR*0.95, 6, false, true)
}

// mckgAddArchBeam adds a curved rectangular arch beam in the XY plane extruded along Z.
func mckgAddArchBeam(sub *mckgSubmesh, center mckgVec3, radius, radialThick, depthZ, startAng, endAng float64, segs int) {
	if segs < 2 || radialThick <= 1e-8 || depthZ <= 1e-8 {
		return
	}
	rIn := radius - radialThick*0.5
	rOut := radius + radialThick*0.5
	z0 := center.z - depthZ*0.5
	z1 := center.z + depthZ*0.5

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + (endAng-startAng)*t0
		a1 := startAng + (endAng-startAng)*t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pIn0F := mckgVec3{center.x + rIn*c0, center.y + rIn*s0, z1}
		pOut0F := mckgVec3{center.x + rOut*c0, center.y + rOut*s0, z1}
		pOut1F := mckgVec3{center.x + rOut*c1, center.y + rOut*s1, z1}
		pIn1F := mckgVec3{center.x + rIn*c1, center.y + rIn*s1, z1}

		pIn0B := mckgVec3{center.x + rIn*c0, center.y + rIn*s0, z0}
		pOut0B := mckgVec3{center.x + rOut*c0, center.y + rOut*s0, z0}
		pOut1B := mckgVec3{center.x + rOut*c1, center.y + rOut*s1, z0}
		pIn1B := mckgVec3{center.x + rIn*c1, center.y + rIn*s1, z0}

		addQuad := func(q0, q1, q2, q3, n mckgVec3) {
			i0 := sub.addVertex(q0, n, t0, 0)
			i1 := sub.addVertex(q1, n, t1, 0)
			i2 := sub.addVertex(q2, n, t1, 1)
			i3 := sub.addVertex(q3, n, t0, 1)
			sub.addQuad(i0, i1, i2, i3)
		}

		// Front (+Z) and Back (-Z)
		addQuad(pIn0F, pOut0F, pOut1F, pIn1F, mckgVec3{0, 0, 1})
		addQuad(pOut0B, pIn0B, pIn1B, pOut1B, mckgVec3{0, 0, -1})

		// Outer curved rim
		nOut := mckgNorm(mckgVec3{(c0 + c1) * 0.5, (s0 + s1) * 0.5, 0})
		addQuad(pOut0B, pOut1B, pOut1F, pOut0F, nOut)

		// Inner curved rim
		nIn := mckgScale(nOut, -1)
		addQuad(pIn0F, pIn1F, pIn1B, pIn0B, nIn)
	}
}

// mckgAddExtrudedQuadTooth adds one 3D extruded involute-style tooth prism in XY plane from z0 to z1.
// Points p0..p3 are ordered CCW in XY: root-right, tip-right, tip-left, root-left.
func mckgAddExtrudedQuadTooth(sub *mckgSubmesh, p0, p1, p2, p3 [2]float64, z0, z1 float64) {
	f0 := mckgVec3{p0[0], p0[1], z1}
	f1 := mckgVec3{p1[0], p1[1], z1}
	f2 := mckgVec3{p2[0], p2[1], z1}
	f3 := mckgVec3{p3[0], p3[1], z1}

	b0 := mckgVec3{p0[0], p0[1], z0}
	b1 := mckgVec3{p1[0], p1[1], z0}
	b2 := mckgVec3{p2[0], p2[1], z0}
	b3 := mckgVec3{p3[0], p3[1], z0}

	// Front face (+Z)
	i0 := sub.addVertex(f0, mckgVec3{0, 0, 1}, 0, 0)
	i1 := sub.addVertex(f1, mckgVec3{0, 0, 1}, 1, 0)
	i2 := sub.addVertex(f2, mckgVec3{0, 0, 1}, 1, 1)
	i3 := sub.addVertex(f3, mckgVec3{0, 0, 1}, 0, 1)
	sub.addQuad(i0, i1, i2, i3)

	// Back face (-Z)
	j0 := sub.addVertex(b3, mckgVec3{0, 0, -1}, 0, 0)
	j1 := sub.addVertex(b2, mckgVec3{0, 0, -1}, 1, 0)
	j2 := sub.addVertex(b1, mckgVec3{0, 0, -1}, 1, 1)
	j3 := sub.addVertex(b0, mckgVec3{0, 0, -1}, 0, 1)
	sub.addQuad(j0, j1, j2, j3)

	addSide := func(aF, bF, bB, aB mckgVec3) {
		e1 := mckgSub(bF, aF)
		e2 := mckgSub(aB, aF)
		n := mckgNorm(mckgCross(e2, e1))
		k0 := sub.addVertex(aF, n, 0, 0)
		k1 := sub.addVertex(bF, n, 1, 0)
		k2 := sub.addVertex(bB, n, 1, 1)
		k3 := sub.addVertex(aB, n, 0, 1)
		sub.addQuad(k0, k3, k2, k1)
	}

	// Right flank (p0 -> p1), Tip land (p1 -> p2), Left flank (p2 -> p3)
	addSide(f0, f1, b1, b0)
	addSide(f1, f2, b2, b1)
	addSide(f2, f3, b3, b2)
}

// mckgAddSpokedGear builds an authentic involute-style toothed spoked gear in the XY plane centered at center.
func mckgAddSpokedGear(
	mats *mckgMaterials,
	center mckgVec3,
	pitchR, faceW float64,
	teeth, spokes int,
	boreR, phaseRad float64,
	gearMat, hubMat, rivetMat *mckgSubmesh,
) {
	if teeth < 6 || pitchR <= 1e-6 || faceW <= 1e-6 {
		return
	}
	mod := 2.0 * pitchR / float64(teeth)
	rTip := pitchR + 0.85*mod
	rRoot := pitchR - 1.05*mod
	if rRoot < boreR*1.45 {
		rRoot = boreR * 1.45
	}

	z0 := center.z - faceW*0.5
	z1 := center.z + faceW*0.5
	pitchAng := 2.0 * math.Pi / float64(teeth)
	rootHalf := pitchAng * 0.30
	tipHalf := pitchAng * 0.15

	// Involute-style tapered teeth around perimeter
	for i := 0; i < teeth; i++ {
		ang := phaseRad + float64(i)*pitchAng
		aR0 := ang - rootHalf
		aT0 := ang - tipHalf
		aT1 := ang + tipHalf
		aR1 := ang + rootHalf

		// Embed root slightly inside rim (0.985*rRoot) to avoid hairline gaps
		rBase := rRoot * 0.985
		p0 := [2]float64{center.x + rBase*math.Cos(aR0), center.y + rBase*math.Sin(aR0)}
		p1 := [2]float64{center.x + rTip*math.Cos(aT0), center.y + rTip*math.Sin(aT0)}
		p2 := [2]float64{center.x + rTip*math.Cos(aT1), center.y + rTip*math.Sin(aT1)}
		p3 := [2]float64{center.x + rBase*math.Cos(aR1), center.y + rBase*math.Sin(aR1)}
		mckgAddExtrudedQuadTooth(gearMat, p0, p1, p2, p3, z0, z1)
	}

	rimSegs := teeth * 2
	if rimSegs < 24 {
		rimSegs = 24
	}
	if rimSegs > 72 {
		rimSegs = 72
	}

	hubR := math.Max(boreR*1.75, pitchR*0.24)
	if hubR > rRoot*0.55 {
		hubR = rRoot * 0.55
	}
	rimThick := math.Max(mod*1.35, pitchR*0.14)
	rRimIn := rRoot - rimThick

	if spokes <= 0 || rRimIn <= hubR*1.25 {
		// Solid web gear (pinion)
		mckgAddTube(gearMat, mckgVec3{center.x, center.y, z0}, mckgVec3{center.x, center.y, z1}, rRoot, boreR, rimSegs)
	} else {
		// Outer rim tube
		mckgAddTube(gearMat, mckgVec3{center.x, center.y, z0}, mckgVec3{center.x, center.y, z1}, rRoot, rRimIn, rimSegs)
		// Recessed decorative inner bevel step on rim
		stepZ0 := center.z - faceW*0.36
		stepZ1 := center.z + faceW*0.36
		mckgAddTube(hubMat, mckgVec3{center.x, center.y, stepZ0}, mckgVec3{center.x, center.y, stepZ1}, rRimIn+rimThick*0.22, rRimIn-rimThick*0.12, rimSegs)

		// Radial spokes
		spokeW := math.Max(mod*0.95, pitchR*0.10)
		spokeT := faceW * 0.62
		for s := 0; s < spokes; s++ {
			sa := phaseRad + float64(s)*2.0*math.Pi/float64(spokes)
			ca, saSin := math.Cos(sa), math.Sin(sa)
			pIn := mckgVec3{center.x + (hubR*0.92)*ca, center.y + (hubR*0.92)*saSin, center.z}
			pOut := mckgVec3{center.x + (rRimIn*1.03)*ca, center.y + (rRimIn*1.03)*saSin, center.z}
			mckgAddOrientedBeam(gearMat, pIn, pOut, spokeW, spokeT)

			// Copper rivet stud at each spoke-rim junction on front and back
			if rivetMat != nil {
				rr := (rRimIn + rRoot) * 0.5
				rivR := math.Min(rimThick*0.28, faceW*0.24)
				mckgAddDome(rivetMat, mckgVec3{center.x + rr*ca, center.y + rr*saSin, z1}, mckgVec3{0, 0, 1}, rivR, 4, 8)
				mckgAddDome(rivetMat, mckgVec3{center.x + rr*ca, center.y + rr*saSin, z0}, mckgVec3{0, 0, -1}, rivR, 4, 8)
			}
		}
	}

	// Raised central hub boss (wider than faceW for mechanical realism)
	hubZ0 := center.z - faceW*0.72
	hubZ1 := center.z + faceW*0.72
	mckgAddTube(hubMat, mckgVec3{center.x, center.y, hubZ0}, mckgVec3{center.x, center.y, hubZ1}, hubR, boreR, 20)

	// Steel inner bushing sleeve
	mckgAddTube(mats.steel, mckgVec3{center.x, center.y, hubZ0 - faceW*0.06}, mckgVec3{center.x, center.y, hubZ1 + faceW*0.06}, boreR*1.16, boreR*0.96, 16)
}

// mckgAddEscapeWheel builds an asymmetric sawtooth/ratchet cathedral clockwork escape wheel.
func mckgAddEscapeWheel(
	mats *mckgMaterials,
	center mckgVec3,
	pitchR, faceW float64,
	teeth, spokes int,
	boreR, phaseRad float64,
) {
	mod := 2.0 * pitchR / float64(teeth)
	rTip := pitchR + 1.15*mod
	rRoot := pitchR - 0.85*mod
	rRimIn := rRoot - math.Max(mod*1.1, pitchR*0.09)
	hubR := math.Max(boreR*1.8, pitchR*0.20)
	z0 := center.z - faceW*0.5
	z1 := center.z + faceW*0.5
	pitchAng := 2.0 * math.Pi / float64(teeth)

	for i := 0; i < teeth; i++ {
		ang := phaseRad + float64(i)*pitchAng
		// Asymmetric angled impulse teeth characteristic of anchor escapements
		aR0 := ang - pitchAng*0.18
		aT0 := ang + pitchAng*0.22
		aT1 := ang + pitchAng*0.30
		aR1 := ang + pitchAng*0.18

		rBase := rRoot * 0.985
		p0 := [2]float64{center.x + rBase*math.Cos(aR0), center.y + rBase*math.Sin(aR0)}
		p1 := [2]float64{center.x + rTip*math.Cos(aT0), center.y + rTip*math.Sin(aT0)}
		p2 := [2]float64{center.x + rTip*math.Cos(aT1), center.y + rTip*math.Sin(aT1)}
		p3 := [2]float64{center.x + rBase*math.Cos(aR1), center.y + rBase*math.Sin(aR1)}
		mckgAddExtrudedQuadTooth(mats.brass, p0, p1, p2, p3, z0, z1)
	}

	mckgAddTube(mats.brass, mckgVec3{center.x, center.y, z0}, mckgVec3{center.x, center.y, z1}, rRoot, rRimIn, 48)
	mckgAddTube(mats.bronze, mckgVec3{center.x, center.y, center.z - faceW*0.75}, mckgVec3{center.x, center.y, center.z + faceW*0.75}, hubR, boreR, 20)

	spokeW := math.Max(mod*0.75, pitchR*0.065)
	spokeT := faceW * 0.65
	for s := 0; s < spokes; s++ {
		sa := phaseRad + float64(s)*2.0*math.Pi/float64(spokes)
		ca, ss := math.Cos(sa), math.Sin(sa)
		pIn := mckgVec3{center.x + hubR*0.92*ca, center.y + hubR*0.92*ss, center.z}
		pOut := mckgVec3{center.x + rRimIn*1.03*ca, center.y + rRimIn*1.03*ss, center.z}
		mckgAddOrientedBeam(mats.brass, pIn, pOut, spokeW, spokeT)
	}
}

// mckgAddInternalRingGear builds an outer bronze housing with inward-pointing involute-style teeth.
func mckgAddInternalRingGear(
	mats *mckgMaterials,
	center mckgVec3,
	pitchR, outerR, faceW float64,
	teeth int,
	phaseRad float64,
) {
	mod := 2.0 * pitchR / float64(teeth)
	rRoot := pitchR + 1.05*mod
	rTip := pitchR - 0.85*mod
	if outerR < rRoot+mod*1.8 {
		outerR = rRoot + mod*1.8
	}

	z0 := center.z - faceW*0.5
	z1 := center.z + faceW*0.5
	pitchAng := 2.0 * math.Pi / float64(teeth)
	rootHalf := pitchAng * 0.28
	tipHalf := pitchAng * 0.14

	// Outer bronze housing ring
	mckgAddTube(mats.bronze, mckgVec3{center.x, center.y, z0}, mckgVec3{center.x, center.y, z1}, outerR, rRoot, 64)

	// Decorative burnished brass front & back bezel lips
	bezelIn := (rRoot + outerR) * 0.5
	mckgAddTorus(mats.brass, mckgVec3{center.x, center.y, z1}, mckgVec3{0, 0, 1}, (bezelIn+outerR)*0.5, (outerR-bezelIn)*0.35, 48, 10)
	mckgAddTorus(mats.brass, mckgVec3{center.x, center.y, z0}, mckgVec3{0, 0, 1}, (bezelIn+outerR)*0.5, (outerR-bezelIn)*0.30, 48, 8)

	// Inward-pointing teeth (ordered CCW in XY: root-left, tip-left, tip-right, root-right)
	rBase := rRoot * 1.01
	for i := 0; i < teeth; i++ {
		ang := phaseRad + float64(i)*pitchAng
		aR0 := ang + rootHalf
		aT0 := ang + tipHalf
		aT1 := ang - tipHalf
		aR1 := ang - rootHalf

		p0 := [2]float64{center.x + rBase*math.Cos(aR0), center.y + rBase*math.Sin(aR0)}
		p1 := [2]float64{center.x + rTip*math.Cos(aT0), center.y + rTip*math.Sin(aT0)}
		p2 := [2]float64{center.x + rTip*math.Cos(aT1), center.y + rTip*math.Sin(aT1)}
		p3 := [2]float64{center.x + rBase*math.Cos(aR1), center.y + rBase*math.Sin(aR1)}
		mckgAddExtrudedQuadTooth(mats.bronze, p0, p1, p2, p3, z0, z1)
	}
}

// mckgAddPillowBlock adds a bronze pillow-block bearing housing with steel inner race, hex bolts, and copper oil cup.
func mckgAddPillowBlock(mats *mckgMaterials, center mckgVec3, shaftR, depthZ float64) {
	outerR := shaftR * 2.15
	z0 := center.z - depthZ*0.5
	z1 := center.z + depthZ*0.5

	// Bronze circular bearing housing
	mckgAddTube(mats.bronze, mckgVec3{center.x, center.y, z0}, mckgVec3{center.x, center.y, z1}, outerR, shaftR*1.12, 18)
	// Steel inner bearing race
	mckgAddTube(mats.steel, mckgVec3{center.x, center.y, z0 - depthZ*0.08}, mckgVec3{center.x, center.y, z1 + depthZ*0.08}, shaftR*1.15, shaftR*0.98, 16)

	// Mounting flange base plate
	footW := outerR * 3.2
	footH := outerR * 0.55
	footY := center.y - outerR*0.85
	mckgAddBox(mats.bronze, mckgVec3{center.x, footY, center.z}, mckgVec3{footW, footH, depthZ * 0.92})

	// Two steel hex mounting bolts on left and right flange ears
	boltOff := outerR * 1.25
	mckgAddHexBolt(mats.steel, mckgVec3{center.x - boltOff, footY + footH*0.5, center.z}, mckgVec3{0, 1, 0}, shaftR*0.38, shaftR*0.42)
	mckgAddHexBolt(mats.steel, mckgVec3{center.x + boltOff, footY + footH*0.5, center.z}, mckgVec3{0, 1, 0}, shaftR*0.38, shaftR*0.42)

	// Copper brass-style oiler cup on top of bearing cap
	cupBase := mckgVec3{center.x, center.y + outerR*0.95, center.z}
	cupTop := mckgVec3{center.x, center.y + outerR*1.38, center.z}
	mckgAddCylinder(mats.copper, cupBase, cupTop, shaftR*0.24, shaftR*0.38, 10, true, true)
	mckgAddDome(mats.copper, cupTop, mckgVec3{0, 1, 0}, shaftR*0.38, 4, 10)
}

// mckgAddCoilSpring adds a flat spiral steel mainspring coil in the XY plane extruded along Z.
func mckgAddCoilSpring(sub *mckgSubmesh, center mckgVec3, rStart, rEnd, turns, stripW, stripT float64, segsPerTurn int) {
	totalSegs := int(math.Ceil(turns * float64(segsPerTurn)))
	if totalSegs < 8 {
		totalSegs = 8
	}
	z0 := center.z - stripW*0.5
	z1 := center.z + stripW*0.5
	ht := stripT * 0.5

	for i := 0; i < totalSegs; i++ {
		t0 := float64(i) / float64(totalSegs)
		t1 := float64(i+1) / float64(totalSegs)
		a0 := t0 * turns * 2.0 * math.Pi
		a1 := t1 * turns * 2.0 * math.Pi
		r0 := rStart + (rEnd-rStart)*t0
		r1 := rStart + (rEnd-rStart)*t1

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := [2]float64{center.x + (r0-ht)*c0, center.y + (r0-ht)*s0}
		p1 := [2]float64{center.x + (r0+ht)*c0, center.y + (r0+ht)*s0}
		p2 := [2]float64{center.x + (r1+ht)*c1, center.y + (r1+ht)*s1}
		p3 := [2]float64{center.x + (r1-ht)*c1, center.y + (r1-ht)*s1}
		mckgAddExtrudedQuadTooth(sub, p0, p1, p2, p3, z0, z1)
	}
}

// mckgBuildTrain generates a heavy riveted iron-and-brass clocktower gear train mounted in a cast-iron gantry frame.
func mckgBuildTrain(mats *mckgMaterials, opts mckgOptions, rng *mckgRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Stepped bolted cast-iron plinth
	plinthH := H * 0.10
	plinthSubH := plinthH * 0.55
	plinthTopH := plinthH * 0.45
	mckgAddBox(mats.iron, mckgVec3{0, plinthSubH * 0.5, 0}, mckgVec3{W, plinthSubH, D})
	mckgAddBox(mats.iron, mckgVec3{0, plinthSubH + plinthTopH*0.5, 0}, mckgVec3{W * 0.94, plinthTopH, D * 0.88})

	// Corner anchor bolts on plinth
	boltR := math.Min(W, D) * 0.025
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * W * 0.45
			bz := sz * D * 0.40
			mckgAddHexBolt(mats.steel, mckgVec3{bx, plinthSubH, bz}, mckgVec3{0, 1, 0}, boltR, boltR*1.2)
		}
	}

	// Twin front/back cast-iron gantry side frames
	frameZOff := D * 0.34
	frameThick := math.Max(D*0.09, 0.035)
	beamW := math.Max(math.Min(W, H)*0.052, 0.04)
	postX := W * 0.43
	frameBotY := plinthH
	frameTopY := H * 0.93
	midRailY := frameBotY + (frameTopY-frameBotY)*0.48

	for _, side := range []float64{-1, 1} {
		fz := side * frameZOff
		// Left and right main vertical posts (tapered A-frame inclination)
		mckgAddOrientedBeam(mats.iron, mckgVec3{-postX, frameBotY, fz}, mckgVec3{-postX * 0.86, frameTopY, fz}, beamW, frameThick)
		mckgAddOrientedBeam(mats.iron, mckgVec3{postX, frameBotY, fz}, mckgVec3{postX * 0.86, frameTopY, fz}, beamW, frameThick)
		// Top header beam and middle horizontal bearing rail
		mckgAddBox(mats.iron, mckgVec3{0, frameTopY, fz}, mckgVec3{postX * 1.84, beamW * 1.15, frameThick * 1.15})
		mckgAddBox(mats.iron, mckgVec3{0, midRailY, fz}, mckgVec3{postX * 1.88, beamW * 0.90, frameThick})
		// Lower base flange rail
		mckgAddBox(mats.iron, mckgVec3{0, frameBotY + beamW*0.45, fz}, mckgVec3{postX * 2.02, beamW * 0.90, frameThick * 1.1})
		// Diagonal bracing struts
		mckgAddOrientedBeam(mats.iron, mckgVec3{-postX * 0.95, frameBotY + beamW*0.5, fz}, mckgVec3{-postX * 0.42, midRailY, fz}, beamW*0.65, frameThick*0.8)
		mckgAddOrientedBeam(mats.iron, mckgVec3{postX * 0.95, frameBotY + beamW*0.5, fz}, mckgVec3{postX * 0.42, midRailY, fz}, beamW*0.65, frameThick*0.8)
		// Central decorative arch under top header
		archR := math.Min(postX*0.55, (frameTopY-midRailY)*0.48)
		mckgAddArchBeam(mats.iron, mckgVec3{0, frameTopY - archR*0.65, fz}, archR, beamW*0.62, frameThick*0.9, 0.15*math.Pi, 0.85*math.Pi, 16)

		// Copper rivets along top header and lower rail
		rivR := beamW * 0.18
		rivZ := fz + side*(frameThick*0.58)
		rivN := mckgVec3{0, 0, side}
		for i := -4; i <= 4; i++ {
			rx := float64(i) * (postX * 0.20)
			mckgAddDome(mats.copper, mckgVec3{rx, frameTopY, rivZ}, rivN, rivR, 4, 8)
			mckgAddDome(mats.copper, mckgVec3{rx, frameBotY + beamW*0.45, rivZ}, rivN, rivR, 4, 8)
		}
	}

	// Horizontal steel cross-tie rods with bronze end nuts spanning front-to-back gantry frames
	tieR := beamW * 0.26
	tieCoords := [][2]float64{
		{-postX * 0.84, frameTopY},
		{postX * 0.84, frameTopY},
		{-postX * 0.92, midRailY},
		{postX * 0.92, midRailY},
	}
	for _, tc := range tieCoords {
		a := mckgVec3{tc[0], tc[1], -frameZOff - frameThick*0.85}
		b := mckgVec3{tc[0], tc[1], frameZOff + frameThick*0.85}
		mckgAddCylinder(mats.steel, a, b, tieR, tieR, 12, true, true)
		mckgAddHexBolt(mats.bronze, mckgVec3{tc[0], tc[1], frameZOff + frameThick*0.55}, mckgVec3{0, 0, 1}, tieR*1.6, tieR*1.3)
		mckgAddHexBolt(mats.bronze, mckgVec3{tc[0], tc[1], -frameZOff - frameThick*0.55}, mckgVec3{0, 0, -1}, tieR*1.6, tieR*1.3)
	}

	// Compute gear train module so 5 accurately meshing gears fit cleanly inside the gantry envelope
	availW := W * 0.74
	availH := (frameTopY - frameBotY) * 0.76
	// Tooth counts for meshing chain:
	// Plane A (front-center): G0(28) meshes with G1a(14)
	// Plane B (rear-center):  G1b(24) on G1's shaft meshes with G2(18), which meshes with G3(20), which meshes with G4(12)
	z0, z1a, z1b, z2, z3, z4 := 28, 14, 24, 18, 20, 12
	// Estimate span in module units along X (~62m) and Y (~34m)
	mod := math.Min(availW/62.0, availH/34.0)
	if mod < 0.006 {
		mod = 0.006
	}

	r0 := mod * float64(z0) * 0.5
	r1a := mod * float64(z1a) * 0.5
	r1b := mod * float64(z1b) * 0.5
	r2 := mod * float64(z2) * 0.5
	r3 := mod * float64(z3) * 0.5
	r4 := mod * float64(z4) * 0.5

	// Exact center-to-center meshing positions
	ang01 := 0.34  // rising right
	ang12 := -0.26 // dipping slightly toward center
	ang23 := 0.42  // rising right
	ang34 := -0.30 // high-speed output right

	p0 := [2]float64{0, 0}
	p1 := [2]float64{p0[0] + (r0+r1a)*math.Cos(ang01), p0[1] + (r0+r1a)*math.Sin(ang01)}
	p2 := [2]float64{p1[0] + (r1b+r2)*math.Cos(ang12), p1[1] + (r1b+r2)*math.Sin(ang12)}
	p3 := [2]float64{p2[0] + (r2+r3)*math.Cos(ang23), p2[1] + (r2+r3)*math.Sin(ang23)}
	p4 := [2]float64{p3[0] + (r3+r4)*math.Cos(ang34), p3[1] + (r3+r4)*math.Sin(ang34)}

	// Center the gear train inside the gantry window
	minX := p0[0] - r0
	maxX := p4[0] + r4
	minY := math.Min(p0[1]-r0, math.Min(p2[1]-r2, p4[1]-r4))
	maxY := math.Max(p1[1]+r1b, math.Max(p3[1]+r3, p0[1]+r0))
	shiftX := -0.5 * (minX + maxX)
	shiftY := frameBotY + (frameTopY-frameBotY)*0.50 - 0.5*(minY+maxY)

	pts := [][2]float64{p0, p1, p2, p3, p4}
	for i := range pts {
		pts[i][0] += shiftX
		pts[i][1] += shiftY
	}

	// Deterministic angular phase chain so every meshing pair aligns tooth-into-valley
	phase0 := rng.rangeF(0, 2.0*math.Pi/float64(z0))
	phase1 := ang01 + math.Pi - (ang01-phase0)*float64(z0)/float64(z1a) + math.Pi/float64(z1a)
	phase2 := ang12 + math.Pi - (ang12-phase1)*float64(z1b)/float64(z2) + math.Pi/float64(z2)
	phase3 := ang23 + math.Pi - (ang23-phase2)*float64(z2)/float64(z3) + math.Pi/float64(z3)
	phase4 := ang34 + math.Pi - (ang34-phase3)*float64(z3)/float64(z4) + math.Pi/float64(z4)

	faceW := math.Min(D*0.18, mod*4.5)
	planeA := D * 0.08
	planeB := -D * 0.08
	shaftR := math.Max(mod*1.45, 0.014)
	shaftZ0 := -frameZOff - frameThick*0.95
	shaftZ1 := frameZOff + frameThick*0.95

	// Place meshing gears
	mckgAddSpokedGear(mats, mckgVec3{pts[0][0], pts[0][1], planeA}, r0, faceW, z0, 6, shaftR, phase0, mats.brass, mats.bronze, mats.copper)
	mckgAddSpokedGear(mats, mckgVec3{pts[1][0], pts[1][1], planeA}, r1a, faceW, z1a, 0, shaftR, phase1, mats.bronze, mats.brass, mats.copper)
	mckgAddSpokedGear(mats, mckgVec3{pts[1][0], pts[1][1], planeB}, r1b, faceW, z1b, 6, shaftR, phase1, mats.brass, mats.bronze, mats.copper)
	mckgAddSpokedGear(mats, mckgVec3{pts[2][0], pts[2][1], planeB}, r2, faceW, z2, 5, shaftR, phase2, mats.bronze, mats.brass, mats.copper)
	mckgAddSpokedGear(mats, mckgVec3{pts[3][0], pts[3][1], planeB}, r3, faceW, z3, 5, shaftR, phase3, mats.brass, mats.bronze, mats.copper)
	mckgAddSpokedGear(mats, mckgVec3{pts[4][0], pts[4][1], planeB}, r4, faceW, z4, 0, shaftR*0.85, phase4, mats.bronze, mats.brass, mats.copper)

	// Balance flywheel on high-speed output shaft (planeA)
	flyR := r3 * 0.82
	mckgAddTube(mats.brass, mckgVec3{pts[4][0], pts[4][1], planeA - faceW*0.45}, mckgVec3{pts[4][0], pts[4][1], planeA + faceW*0.45}, flyR, flyR*0.76, 36)
	for s := 0; s < 5; s++ {
		sa := phase4 + float64(s)*2.0*math.Pi/5.0
		pIn := mckgVec3{pts[4][0] + shaftR*1.4*math.Cos(sa), pts[4][1] + shaftR*1.4*math.Sin(sa), planeA}
		pOut := mckgVec3{pts[4][0] + flyR*0.80*math.Cos(sa), pts[4][1] + flyR*0.80*math.Sin(sa), planeA}
		mckgAddOrientedBeam(mats.bronze, pIn, pOut, mod*1.1, faceW*0.55)
		// Copper rim poise weight
		mckgAddDome(mats.copper, mckgVec3{pts[4][0] + flyR*0.88*math.Cos(sa), pts[4][1] + flyR*0.88*math.Sin(sa), planeA + faceW*0.45}, mckgVec3{0, 0, 1}, mod*0.75, 4, 8)
	}

	// Steel drive shafts & bronze pillow-block bearings on front and rear gantry frames
	for i, pt := range pts {
		sr := shaftR
		if i == 4 {
			sr = shaftR * 0.85
		}
		zEndF := shaftZ1
		if i == 0 {
			// Extended main input drive shaft with coupling flange
			zEndF = shaftZ1 + D*0.14
			mckgAddCylinder(mats.bronze, mckgVec3{pt[0], pt[1], shaftZ1 + D*0.03}, mckgVec3{pt[0], pt[1], shaftZ1 + D*0.11}, sr*2.1, sr*2.1, 16, true, true)
			mckgAddDome(mats.copper, mckgVec3{pt[0], pt[1], zEndF}, mckgVec3{0, 0, 1}, sr*0.95, 4, 10)
		}
		mckgAddCylinder(mats.steel, mckgVec3{pt[0], pt[1], shaftZ0}, mckgVec3{pt[0], pt[1], zEndF}, sr, sr, 14, true, true)

		// Front and back pillow-block bearings
		mckgAddPillowBlock(mats, mckgVec3{pt[0], pt[1], frameZOff}, sr, frameThick*1.25)
		mckgAddPillowBlock(mats, mckgVec3{pt[0], pt[1], -frameZOff}, sr, frameThick*1.25)

		// Vertical cast-iron bearing support pedestals connecting pillow blocks down to lower rail
		pedH := pt[1] - sr*2.0 - (frameBotY + beamW*0.45)
		if pedH > 0.02 {
			for _, side := range []float64{-1, 1} {
				mckgAddBox(mats.iron, mckgVec3{pt[0], frameBotY + beamW*0.45 + pedH*0.5, side * frameZOff}, mckgVec3{sr * 2.2, pedH, frameThick * 0.75})
			}
		}
	}
}

// mckgBuildEscapement generates a monumental cathedral clockwork anchor-escapement & weighted pendulum mechanism.
func mckgBuildEscapement(mats *mckgMaterials, opts mckgOptions, rng *mckgRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Cathedral stepped cast-iron plinth
	plinthH := H * 0.08
	mckgAddBox(mats.iron, mckgVec3{0, plinthH * 0.30, 0}, mckgVec3{W, plinthH * 0.60, D})
	mckgAddBox(mats.iron, mckgVec3{0, plinthH * 0.80, 0}, mckgVec3{W * 0.90, plinthH * 0.40, D * 0.84})

	frameZOff := D * 0.30
	frameThick := math.Max(D*0.09, 0.032)
	colW := math.Max(math.Min(W, H)*0.048, 0.036)
	colX := W * 0.38
	archSpringY := H * 0.72
	bridgeMidY := H * 0.46
	bridgeTopY := H * 0.86

	// Front and rear Gothic cathedral cast-iron arch frames
	for _, side := range []float64{-1, 1} {
		fz := side * frameZOff
		// Twin vertical columns
		mckgAddBox(mats.iron, mckgVec3{-colX, plinthH + (archSpringY-plinthH)*0.5, fz}, mckgVec3{colW, archSpringY - plinthH, frameThick})
		mckgAddBox(mats.iron, mckgVec3{colX, plinthH + (archSpringY-plinthH)*0.5, fz}, mckgVec3{colW, archSpringY - plinthH, frameThick})

		// Gothic pointed crown arch (two intersecting circular arcs)
		archR := colX * 1.15
		mckgAddArchBeam(mats.iron, mckgVec3{colX - archR, archSpringY, fz}, archR, colW*0.95, frameThick, 0.0, 0.38*math.Pi, 14)
		mckgAddArchBeam(mats.iron, mckgVec3{-colX + archR, archSpringY, fz}, archR, colW*0.95, frameThick, 0.62*math.Pi, math.Pi, 14)

		// Mid and upper horizontal bridge bars
		mckgAddBox(mats.iron, mckgVec3{0, bridgeMidY, fz}, mckgVec3{colX*2.0 + colW, colW * 0.85, frameThick})
		mckgAddBox(mats.iron, mckgVec3{0, bridgeTopY, fz}, mckgVec3{colX * 1.25, colW * 0.85, frameThick})

		// Decorative bronze finial cap at apex
		apexY := archSpringY + archR*math.Sin(0.38*math.Pi)
		mckgAddCylinder(mats.bronze, mckgVec3{0, apexY - colW*0.2, fz}, mckgVec3{0, apexY + colW*1.6, fz}, colW*0.42, colW*0.14, 12, true, true)
		mckgAddDome(mats.copper, mckgVec3{0, apexY + colW*1.6, fz}, mckgVec3{0, 1, 0}, colW*0.26, 4, 10)

		// Copper rivets along columns
		rivR := colW * 0.19
		for i := 0; i < 6; i++ {
			ry := plinthH + (archSpringY-plinthH)*float64(i+1)/7.0
			mckgAddDome(mats.copper, mckgVec3{-colX, ry, fz + side*frameThick*0.52}, mckgVec3{0, 0, side}, rivR, 4, 8)
			mckgAddDome(mats.copper, mckgVec3{colX, ry, fz + side*frameThick*0.52}, mckgVec3{0, 0, side}, rivR, 4, 8)
		}
	}

	// Cross-tie steel rods between front & rear frames
	tieR := colW * 0.25
	for _, y := range []float64{plinthH + colW, bridgeMidY, archSpringY} {
		for _, sx := range []float64{-1, 1} {
			mckgAddCylinder(mats.steel, mckgVec3{sx * colX, y, -frameZOff - frameThick*0.7}, mckgVec3{sx * colX, y, frameZOff + frameThick*0.7}, tieR, tieR, 12, true, true)
		}
	}

	// Monumental escape wheel centered in upper chamber
	escR := math.Min(W*0.19, H*0.16)
	escCenter := mckgVec3{0, H * 0.64, 0}
	escFaceW := math.Min(D*0.14, escR*0.22)
	shaftR := math.Max(escR*0.09, 0.015)
	escPhase := rng.rangeF(0, 2.0*math.Pi/24.0)

	mckgAddEscapeWheel(mats, escCenter, escR, escFaceW, 24, 6, shaftR, escPhase)
	mckgAddCylinder(mats.steel, mckgVec3{0, escCenter.y, -frameZOff - frameThick*0.8}, mckgVec3{0, escCenter.y, frameZOff + frameThick*0.8}, shaftR, shaftR, 14, true, true)
	mckgAddPillowBlock(mats, mckgVec3{0, escCenter.y, frameZOff}, shaftR, frameThick*1.2)
	mckgAddPillowBlock(mats, mckgVec3{0, escCenter.y, -frameZOff}, shaftR, frameThick*1.2)

	// Rocking anchor pallet fork pivoted above the escape wheel
	swingDeg := rng.rangeF(-5.5, 5.5)
	swingRad := swingDeg * math.Pi / 180.0
	anchorPivot := mckgVec3{0, escCenter.y + escR*1.48, 0}
	mckgAddCylinder(mats.steel, mckgVec3{0, anchorPivot.y, -frameZOff - frameThick*0.8}, mckgVec3{0, anchorPivot.y, frameZOff + frameThick*0.8}, shaftR*0.85, shaftR*0.85, 14, true, true)
	mckgAddTube(mats.bronze, mckgVec3{0, anchorPivot.y, -escFaceW * 0.8}, mckgVec3{0, anchorPivot.y, escFaceW * 0.8}, shaftR*1.9, shaftR*0.88, 16)

	rotAnchor := func(dx, dy float64) mckgVec3 {
		c, s := math.Cos(swingRad), math.Sin(swingRad)
		return mckgVec3{anchorPivot.x + dx*c - dy*s, anchorPivot.y + dx*s + dy*c, 0}
	}

	// Left and right curved/angled bronze anchor arms straddling the escape wheel
	armSpanX := escR * 0.92
	armDropY := -escR * 0.78
	palletTipY := -escR * 1.05
	armW := escR * 0.14
	armT := escFaceW * 0.90

	leftElbow := rotAnchor(-armSpanX, armDropY*0.42)
	leftTip := rotAnchor(-armSpanX*0.86, palletTipY)
	rightElbow := rotAnchor(armSpanX, armDropY*0.42)
	rightTip := rotAnchor(armSpanX*0.86, palletTipY)

	mckgAddOrientedBeam(mats.bronze, anchorPivot, leftElbow, armW, armT)
	mckgAddOrientedBeam(mats.bronze, leftElbow, leftTip, armW*0.82, armT)
	mckgAddOrientedBeam(mats.bronze, anchorPivot, rightElbow, armW, armT)
	mckgAddOrientedBeam(mats.bronze, rightElbow, rightTip, armW*0.82, armT)

	// Copper jewel pallet nibs engaging escape wheel teeth
	mckgAddOrientedBeam(mats.copper, leftTip, rotAnchor(-armSpanX*0.64, palletTipY+escR*0.14), armW*0.58, armT*1.08)
	mckgAddOrientedBeam(mats.copper, rightTip, rotAnchor(armSpanX*0.64, palletTipY+escR*0.14), armW*0.58, armT*1.08)

	// Weighted pendulum suspended from anchor pivot along rear plane
	pendZ := -D * 0.14
	pendLen := H * 0.56
	pendBobCenter := mckgVec3{
		anchorPivot.x + math.Sin(swingRad)*pendLen,
		anchorPivot.y - math.Cos(swingRad)*pendLen,
		pendZ,
	}
	pendRodR := math.Max(shaftR*0.42, 0.009)
	mckgAddCylinder(mats.steel, mckgVec3{anchorPivot.x, anchorPivot.y, pendZ}, pendBobCenter, pendRodR, pendRodR, 12, true, true)
	// Crutch link coupling anchor arbor to pendulum rod
	mckgAddOrientedBeam(mats.bronze, mckgVec3{anchorPivot.x, anchorPivot.y, 0}, mckgVec3{anchorPivot.x, anchorPivot.y, pendZ}, shaftR*1.1, shaftR*0.9)

	// Lenticular double-domed burnished brass pendulum bob ringed in aged bronze
	bobR := math.Min(W*0.12, H*0.105)
	bobT := math.Min(D*0.14, bobR*0.42)
	mckgAddTorus(mats.bronze, pendBobCenter, mckgVec3{0, 0, 1}, bobR, bobT*0.48, 32, 12)
	mckgAddCylinder(mats.brass, mckgVec3{pendBobCenter.x, pendBobCenter.y, pendZ - bobT*0.35}, mckgVec3{pendBobCenter.x, pendBobCenter.y, pendZ + bobT*0.35}, bobR*0.95, bobR*0.95, 32, true, true)
	mckgAddDome(mats.brass, mckgVec3{pendBobCenter.x, pendBobCenter.y, pendZ + bobT*0.25}, mckgVec3{0, 0, 1}, bobR*0.68, 6, 20)
	mckgAddDome(mats.brass, mckgVec3{pendBobCenter.x, pendBobCenter.y, pendZ - bobT*0.25}, mckgVec3{0, 0, -1}, bobR*0.68, 6, 20)
	// Bottom brass rating nut
	bobTip := mckgVec3{
		pendBobCenter.x + math.Sin(swingRad)*(bobR*1.32),
		pendBobCenter.y - math.Cos(swingRad)*(bobR*1.32),
		pendZ,
	}
	mckgAddCylinder(mats.steel, pendBobCenter, bobTip, pendRodR*0.85, pendRodR*0.85, 10, false, true)
	mckgAddCylinder(mats.copper, mckgAdd(bobTip, mckgVec3{0, bobR * 0.14, 0}), bobTip, pendRodR*2.2, pendRodR*1.4, 10, true, true)

	// Coiled brass mainspring drum & meshing drive gear in lower-left bay
	drumR := math.Min(W*0.16, H*0.13)
	drumCenter := mckgVec3{-colX * 0.50, H * 0.34, D * 0.06}
	drumW := math.Min(D*0.24, drumR*0.55)
	// Open-faced brass spring barrel
	mckgAddTube(mats.brass, mckgVec3{drumCenter.x, drumCenter.y, drumCenter.z - drumW*0.5}, mckgVec3{drumCenter.x, drumCenter.y, drumCenter.z + drumW*0.5}, drumR, drumR*0.84, 36)
	mckgAddCylinder(mats.bronze, mckgVec3{drumCenter.x, drumCenter.y, drumCenter.z - drumW*0.5}, mckgVec3{drumCenter.x, drumCenter.y, drumCenter.z - drumW*0.38}, drumR*0.90, drumR*0.90, 32, true, true)
	// Exposed spiral steel mainspring coil inside barrel
	mckgAddCoilSpring(mats.steel, mckgVec3{drumCenter.x, drumCenter.y, drumCenter.z + drumW*0.04}, shaftR*1.4, drumR*0.78, 4.2, drumW*0.68, drumR*0.036, 20)
	// Mainspring arbor shaft + great wheel on rear plane
	mckgAddCylinder(mats.steel, mckgVec3{drumCenter.x, drumCenter.y, -frameZOff - frameThick*0.8}, mckgVec3{drumCenter.x, drumCenter.y, frameZOff + frameThick*0.8}, shaftR, shaftR, 14, true, true)
	mckgAddSpokedGear(mats, mckgVec3{drumCenter.x, drumCenter.y, drumCenter.z - drumW*0.65}, drumR*1.05, escFaceW, 24, 6, shaftR, escPhase*0.5, mats.bronze, mats.brass, mats.copper)

	// Dual hanging cast-iron counterweights on taut steel cables from brass winding pulleys
	for i, sx := range []float64{-1, 1} {
		pulleyX := sx * colX * 0.72
		pulleyY := bridgeMidY + colW*0.95
		pulleyR := math.Min(W*0.055, H*0.048)
		mckgAddTube(mats.brass, mckgVec3{pulleyX, pulleyY, -frameZOff * 0.35}, mckgVec3{pulleyX, pulleyY, frameZOff * 0.35}, pulleyR, shaftR*0.8, 20)
		mckgAddCylinder(mats.steel, mckgVec3{pulleyX, pulleyY, -frameZOff - frameThick*0.5}, mckgVec3{pulleyX, pulleyY, frameZOff + frameThick*0.5}, shaftR*0.75, shaftR*0.75, 12, true, true)

		weightH := H * (0.16 + 0.03*float64(i))
		weightR := math.Min(W*0.048, D*0.18)
		weightBotY := plinthH + H*(0.06+0.07*float64(i))
		weightTopY := weightBotY + weightH
		cableX := pulleyX + sx*pulleyR*0.72

		// Taut steel cable
		mckgAddCylinder(mats.steel, mckgVec3{cableX, pulleyY, 0}, mckgVec3{cableX, weightTopY, 0}, pendRodR*0.52, pendRodR*0.52, 8, true, true)
		// Heavy cast-iron cylindrical weight with bronze caps & copper hook collar
		mckgAddCylinder(mats.iron, mckgVec3{cableX, weightBotY, 0}, mckgVec3{cableX, weightTopY, 0}, weightR, weightR, 18, true, true)
		mckgAddCylinder(mats.bronze, mckgVec3{cableX, weightTopY - weightH*0.12, 0}, mckgVec3{cableX, weightTopY + weightH*0.04, 0}, weightR*1.06, weightR*0.92, 18, true, true)
		mckgAddCylinder(mats.bronze, mckgVec3{cableX, weightBotY - weightH*0.03, 0}, mckgVec3{cableX, weightBotY + weightH*0.10, 0}, weightR*1.06, weightR*1.06, 18, true, true)
		mckgAddTorus(mats.copper, mckgVec3{cableX, weightTopY + weightR*0.32, 0}, mckgVec3{0, 0, 1}, weightR*0.30, weightR*0.10, 14, 8)
	}
}

// mckgBuildPlanetary generates an ornate wall-mounted steampunk epicyclic planetary gear assembly.
func mckgBuildPlanetary(mats *mckgMaterials, opts mckgOptions, rng *mckgRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	// Grounded cast-iron corbel/pedestal base supporting the wall-mounted planetary housing
	baseH := H * 0.14
	baseW := W * 0.68
	mckgAddBox(mats.iron, mckgVec3{0, baseH * 0.28, 0}, mckgVec3{baseW, baseH * 0.56, D})
	mckgAddBox(mats.iron, mckgVec3{0, baseH * 0.72, -D * 0.14}, mckgVec3{baseW * 0.74, baseH * 0.44, D * 0.66})

	// Outer epicyclic dimensions keeping gears strictly circular
	availDia := math.Min(W*0.86, (H-baseH)*0.94)
	outerHousingR := availDia * 0.50
	centerY := baseH + outerHousingR*0.96
	center := mckgVec3{0, centerY, 0}

	// Exact epicyclic tooth counts: Z_ring = Z_sun + 2*Z_planet = 12 + 2*12 = 36
	// (Z_sun + Z_ring)/4 = 12 (exact integer => 4 equally spaced planets mesh simultaneously)
	zSun, zPlanet, zRing := 12, 12, 36
	mod := (outerHousingR * 0.80) / (float64(zRing) * 0.5)
	rSun := mod * float64(zSun) * 0.5
	rPlanet := mod * float64(zPlanet) * 0.5
	rOrbit := rSun + rPlanet
	rRing := mod * float64(zRing) * 0.5

	backPlateZ := -D * 0.28
	backPlateT := math.Max(D*0.14, 0.04)
	gearZ := D * 0.04
	gearFaceW := math.Min(D*0.26, mod*4.2)

	// Heavy cast-iron circular backing plate with 8 perimeter bolted mounting lugs
	mckgAddCylinder(mats.iron, mckgVec3{0, centerY, backPlateZ - backPlateT*0.5}, mckgVec3{0, centerY, backPlateZ + backPlateT*0.5}, outerHousingR*1.04, outerHousingR*1.04, 48, true, true)

	// Cast-iron corbel struts linking backing plate down to pedestal base
	for _, sx := range []float64{-1, 1} {
		mckgAddOrientedBeam(mats.iron,
			mckgVec3{sx * baseW * 0.30, baseH * 0.56, -D * 0.16},
			mckgVec3{sx * outerHousingR * 0.52, centerY - outerHousingR*0.55, backPlateZ},
			outerHousingR*0.16, backPlateT*1.1)
	}

	// 8 perimeter mounting lugs with steel hex bolts and copper rivets
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		lugR := outerHousingR * 1.07
		lugCenter := mckgVec3{lugR * ca, centerY + lugR*sa, backPlateZ}
		mckgAddCylinder(mats.iron, mckgVec3{lugCenter.x, lugCenter.y, backPlateZ - backPlateT*0.55}, mckgVec3{lugCenter.x, lugCenter.y, backPlateZ + backPlateT*0.65}, outerHousingR*0.10, outerHousingR*0.10, 12, true, true)
		mckgAddHexBolt(mats.steel, mckgVec3{lugCenter.x, lugCenter.y, backPlateZ + backPlateT*0.65}, mckgVec3{0, 0, 1}, outerHousingR*0.045, backPlateT*0.55)

		// Copper stud rivets on outer bronze ring housing front face
		rivR := (rRing + outerHousingR) * 0.52
		mckgAddDome(mats.copper, mckgVec3{rivR * ca, centerY + rivR*sa, gearZ + gearFaceW*0.52}, mckgVec3{0, 0, 1}, mod*0.55, 4, 8)
	}

	// Deterministic phase coupling for sun, 4 planets, and internal ring gear
	carrierPhase := rng.rangeF(0, math.Pi*0.5)
	sunPhase := rng.rangeF(0, 2.0*math.Pi/float64(zSun))

	// Compute ring phase from planet 0 so all 4 planets mesh cleanly with both sun and ring
	theta0 := carrierPhase
	planetPhase0 := theta0 + math.Pi - (theta0-sunPhase)*float64(zSun)/float64(zPlanet) + math.Pi/float64(zPlanet)
	ringPhase := theta0 + (planetPhase0-theta0)*float64(zPlanet)/float64(zRing)

	// Outer toothed internal ring gear & aged bronze housing
	mckgAddInternalRingGear(mats, mckgVec3{0, centerY, gearZ}, rRing, outerHousingR, gearFaceW*1.12, zRing, ringPhase)

	// Central burnished brass sun gear & machined steel input shaft
	shaftR := math.Max(rSun*0.36, 0.018)
	mckgAddSpokedGear(mats, mckgVec3{0, centerY, gearZ}, rSun, gearFaceW, zSun, 0, shaftR, sunPhase, mats.brass, mats.bronze, mats.copper)
	mckgAddCylinder(mats.steel, mckgVec3{0, centerY, backPlateZ - backPlateT*0.7}, mckgVec3{0, centerY, gearZ + gearFaceW*1.35}, shaftR, shaftR, 18, true, true)
	mckgAddTube(mats.bronze, mckgVec3{0, centerY, gearZ + gearFaceW*0.65}, mckgVec3{0, centerY, gearZ + gearFaceW*1.18}, shaftR*1.65, shaftR*1.02, 18)
	mckgAddDome(mats.copper, mckgVec3{0, centerY, gearZ + gearFaceW*1.35}, mckgVec3{0, 0, 1}, shaftR*1.08, 5, 12)

	// 4 orbiting spoked planet gears + brass retaining spider (planet carrier)
	spiderZ := gearZ + gearFaceW*0.78
	spiderT := gearFaceW * 0.26
	spiderHubR := rSun * 0.72
	// Central spider hub ring riding around sun shaft
	mckgAddTube(mats.brass, mckgVec3{0, centerY, spiderZ - spiderT*0.5}, mckgVec3{0, centerY, spiderZ + spiderT*0.5}, spiderHubR, shaftR*1.68, 24)
	// Outer spider stabilizing ring
	mckgAddTube(mats.bronze, mckgVec3{0, centerY, spiderZ - spiderT*0.38}, mckgVec3{0, centerY, spiderZ + spiderT*0.38}, rOrbit+shaftR*0.65, rOrbit-shaftR*0.65, 36)

	planetShaftR := shaftR * 0.62
	for k := 0; k < 4; k++ {
		theta := carrierPhase + float64(k)*math.Pi*0.5
		ca, sa := math.Cos(theta), math.Sin(theta)
		px := rOrbit * ca
		py := centerY + rOrbit*sa

		pPhase := theta + math.Pi - (theta-sunPhase)*float64(zSun)/float64(zPlanet) + math.Pi/float64(zPlanet)

		// Alternate brass & bronze planet gears for rich visual contrast
		pGearMat := mats.brass
		pHubMat := mats.bronze
		if k%2 == 1 {
			pGearMat = mats.bronze
			pHubMat = mats.brass
		}
		mckgAddSpokedGear(mats, mckgVec3{px, py, gearZ}, rPlanet, gearFaceW*0.95, zPlanet, 4, planetShaftR, pPhase, pGearMat, pHubMat, mats.copper)

		// Machined steel planet axle pin anchored to rear backing plate and front retaining spider
		mckgAddCylinder(mats.steel, mckgVec3{px, py, backPlateZ}, mckgVec3{px, py, spiderZ + spiderT*0.85}, planetShaftR, planetShaftR, 14, true, true)
		mckgAddDome(mats.copper, mckgVec3{px, py, spiderZ + spiderT*0.85}, mckgVec3{0, 0, 1}, planetShaftR*1.25, 4, 10)

		// Brass retaining spider arm from central hub to planet pin
		armStart := mckgVec3{spiderHubR * 0.90 * ca, centerY + spiderHubR*0.90*sa, spiderZ}
		armEnd := mckgVec3{px, py, spiderZ}
		mckgAddOrientedBeam(mats.brass, armStart, armEnd, planetShaftR*2.2, spiderT)
		mckgAddTube(mats.brass, mckgVec3{px, py, spiderZ - spiderT*0.6}, mckgVec3{px, py, spiderZ + spiderT*0.6}, planetShaftR*1.85, planetShaftR*1.02, 16)
	}

	_ = center
}

func mckgBuild(opts mckgOptions) (*scenemodel.Built, mckgReport, error) {
	mats := mckgNewMaterials()
	rng := mckgNewRNG(opts.Seed)

	switch opts.Style {
	case "train":
		mckgBuildTrain(mats, opts, rng)
	case "escapement":
		mckgBuildEscapement(mats, opts, rng)
	case "planetary":
		mckgBuildPlanetary(mats, opts, rng)
	default:
		return nil, mckgReport{}, fmt.Errorf("gen mesh clockworkgear: unsupported style %q", opts.Style)
	}

	// Ground assembly cleanly at Y = 0
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		for _, sub := range mats.all() {
			sub.translateY(-minY)
		}
	}

	type matDef struct {
		sub *mckgSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "clockwork_burnished_brass",
				BaseColor: mckgHexColor(0xc8, 0x9b, 0x45),
				Metallic:  0.90,
				Roughness: 0.26,
			},
		},
		{
			sub: mats.bronze,
			mat: scenemodel.Material{
				Name:      "clockwork_aged_bronze",
				BaseColor: mckgHexColor(0x8a, 0x62, 0x38),
				Metallic:  0.85,
				Roughness: 0.38,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "clockwork_machined_steel",
				BaseColor: mckgHexColor(0x9d, 0xa5, 0xae),
				Metallic:  0.92,
				Roughness: 0.24,
			},
		},
		{
			sub: mats.iron,
			mat: scenemodel.Material{
				Name:      "clockwork_cast_iron",
				BaseColor: mckgHexColor(0x2e, 0x32, 0x38),
				Metallic:  0.68,
				Roughness: 0.58,
			},
		},
		{
			sub: mats.copper,
			mat: scenemodel.Material{
				Name:      "clockwork_copper_rivet",
				BaseColor: mckgHexColor(0xb8, 0x64, 0x3a),
				Metallic:  0.88,
				Roughness: 0.30,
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
	node := scene3d.NewNode("clockwork_gear")
	if err := root.AddChild(node); err != nil {
		return nil, mckgReport{}, fmt.Errorf("gen mesh clockworkgear: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"clockwork_gear": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "clockwork_gear",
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

	rep := mckgReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mckgCleanVec3(bMin),
		BoundsMax: mckgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mckgWriteGLB(outPath string, opts mckgOptions) (mckgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mckgReport{}, errors.New("gen mesh clockworkgear: output path is required")
	}

	built, rep, err := mckgBuild(opts)
	if err != nil {
		return mckgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mckgReport{}, fmt.Errorf("gen mesh clockworkgear: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mckgReport{}, fmt.Errorf("gen mesh clockworkgear: mkdir: %w", err)
	}
	if err := mckgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mckgReport{}, fmt.Errorf("gen mesh clockworkgear: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mckgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mckgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mckgCleanZero(v[0]), mckgCleanZero(v[1]), mckgCleanZero(v[2])}
}

func mckgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshclockworkgear-*.tmp")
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
