package meshch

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
	mchlfDefaultStyle  = "quad"
	mchlfDefaultWidth  = 2.4
	mchlfDefaultDepth  = 1.25
	mchlfDefaultHeight = 3.4
	mchlfDefaultSeats  = 4
	mchlfDefaultBar    = true
	mchlfDefaultSeed   = int64(1)
	mchlfMinSeats      = 2
	mchlfMaxSeats      = 6
	mchlfMaxDim        = 100.0
)

var MeshchairliftCommand = &clikit.Command{
	Name:    "meshchairlift",
	Summary: "Generate procedural alpine ski-resort chairlift carrier GLBs (quad, bubble, vintage) with hanger arm, cable grip, restraint bar, and ski footrests",
	Define:  mchlfDefine,
}

type mchlfOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Seats  int
	Bar    bool
	Seed   int64
}

type mchlfReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seats     int        `json:"seats"`
	Bar       bool       `json:"bar"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchlfResult struct {
	clikit.Result
	mchlfReport
}

func mchlfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		seats   int
		bar     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mchlfDefaultStyle, "chairlift `style`: quad, bubble, or vintage")
	fs.Float64Var(&width, "width", mchlfDefaultWidth, "overall seat bench `width` in meters (> 0, <= 100)")
	fs.Float64Var(&depth, "depth", mchlfDefaultDepth, "carrier seat and frame `depth` in meters (> 0, <= 100)")
	fs.Float64Var(&height, "height", mchlfDefaultHeight, "overall carrier `height` to cable grip in meters (> 0, <= 100)")
	fs.IntVar(&seats, "seats", mchlfDefaultSeats, "number of passenger `seats` (2..6)")
	fs.BoolVar(&bar, "bar", mchlfDefaultBar, "lower safety restraint bar and ski footrests (false raises bar for boarding)")
	fs.Int64Var(&seed, "seed", mchlfDefaultSeed, "deterministic PRNG `seed` for structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chairlift takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chairlift needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "quad", "bubble", "vintage":
		default:
			return clikit.Usagef("-style must be quad, bubble, or vintage, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 || width > mchlfMaxDim {
			return clikit.Usagef("-width must be finite and in (0, %.0f], got %v", mchlfMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 || depth > mchlfMaxDim {
			return clikit.Usagef("-depth must be finite and in (0, %.0f], got %v", mchlfMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 || height > mchlfMaxDim {
			return clikit.Usagef("-height must be finite and in (0, %.0f], got %v", mchlfMaxDim, height)
		}
		if seats < mchlfMinSeats || seats > mchlfMaxSeats {
			return clikit.Usagef("-seats must be in [%d, %d], got %d", mchlfMinSeats, mchlfMaxSeats, seats)
		}

		opts := mchlfOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seats:  seats,
			Bar:    bar,
			Seed:   seed,
		}

		rep, err := mchlfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchlfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshchairlift"},
			mchlfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, seats=%d, bar=%t, width=%.2f, depth=%.2f, height=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Seats, rep.Bar, rep.Width, rep.Depth, rep.Height,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Vector math & deterministic PRNG ---

type mchlfVec3 struct {
	x, y, z float64
}

func mchlfAdd(a, b mchlfVec3) mchlfVec3           { return mchlfVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mchlfSub(a, b mchlfVec3) mchlfVec3           { return mchlfVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mchlfScale(v mchlfVec3, s float64) mchlfVec3 { return mchlfVec3{v.x * s, v.y * s, v.z * s} }
func mchlfDot(a, b mchlfVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mchlfCross(a, b mchlfVec3) mchlfVec3 {
	return mchlfVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mchlfLen(v mchlfVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mchlfNorm(v mchlfVec3) mchlfVec3 {
	l := mchlfLen(v)
	if l < 1e-12 {
		return mchlfVec3{0, 1, 0}
	}
	return mchlfVec3{v.x / l, v.y / l, v.z / l}
}

func mchlfLerp(a, b mchlfVec3, t float64) mchlfVec3 {
	return mchlfVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

// mchlfSwingX rotates p around an X-parallel hinge axis at (pivotY, pivotZ).
// Positive angleRad swings the +Z front upward toward +Y.
func mchlfSwingX(p mchlfVec3, pivotY, pivotZ, angleRad float64) mchlfVec3 {
	if math.Abs(angleRad) < 1e-12 {
		return p
	}
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	dy := p.y - pivotY
	dz := p.z - pivotZ
	return mchlfVec3{
		x: p.x,
		y: pivotY + dy*c + dz*s,
		z: pivotZ - dy*s + dz*c,
	}
}

func mchlfSwingNormalX(n mchlfVec3, angleRad float64) mchlfVec3 {
	if math.Abs(angleRad) < 1e-12 {
		return n
	}
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	return mchlfNorm(mchlfVec3{
		x: n.x,
		y: n.y*c + n.z*s,
		z: -n.y*s + n.z*c,
	})
}

type mchlfRNG struct {
	state uint64
}

func mchlfNewRNG(seed int64) *mchlfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xd1b54a32d192ed03
	}
	return &mchlfRNG{state: s}
}

func (r *mchlfRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mchlfRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mchlfRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mchlfRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// --- Submesh & Geometry Primitives ---

type mchlfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mchlfSubmesh) addVert(p, n mchlfVec3, u, v float64) uint32 {
	nn := mchlfNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mchlfSubmesh) addTriIdx(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mchlfSubmesh) addQuadFlat(p0, p1, p2, p3 mchlfVec3, uScale, vScale float64) {
	n := mchlfNorm(mchlfCross(mchlfSub(p1, p0), mchlfSub(p3, p0)))
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, uScale, 0)
	i2 := s.addVert(p2, n, uScale, vScale)
	i3 := s.addVert(p3, n, 0, vScale)
	s.addTriIdx(i0, i1, i2)
	s.addTriIdx(i0, i2, i3)
}

// mergeSwungX appends all geometry from src into s after rotating around an X-axis hinge.
func (s *mchlfSubmesh) mergeSwungX(src *mchlfSubmesh, pivotY, pivotZ, angleRad float64) {
	if len(src.positions) == 0 || len(src.indices) == 0 {
		return
	}
	base := uint32(len(s.positions))
	for i := range src.positions {
		p := mchlfVec3{float64(src.positions[i].X), float64(src.positions[i].Y), float64(src.positions[i].Z)}
		n := mchlfVec3{float64(src.normals[i].X), float64(src.normals[i].Y), float64(src.normals[i].Z)}
		tp := mchlfSwingX(p, pivotY, pivotZ, angleRad)
		tn := mchlfSwingNormalX(n, angleRad)
		s.positions = append(s.positions, math3d.Vec3{X: float32(tp.x), Y: float32(tp.y), Z: float32(tp.z)})
		s.normals = append(s.normals, math3d.Vec3{X: float32(tn.x), Y: float32(tn.y), Z: float32(tn.z)})
		s.uvs = append(s.uvs, src.uvs[i])
	}
	for _, idx := range src.indices {
		s.indices = append(s.indices, base+idx)
	}
}

// addBox appends an axis-aligned box centered at c with full dimensions (sx, sy, sz).
func (s *mchlfSubmesh) addBox(c mchlfVec3, sx, sy, sz float64) {
	s.addOrientedBox(c, mchlfVec3{1, 0, 0}, mchlfVec3{0, 1, 0}, mchlfVec3{0, 0, 1}, sx, sy, sz)
}

// addOrientedBox appends a box with orthonormal axes (ax, ay, az) and full dimensions (sx, sy, sz).
func (s *mchlfSubmesh) addOrientedBox(c, ax, ay, az mchlfVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) mchlfVec3 {
		return mchlfAdd(c, mchlfAdd(mchlfScale(ax, lx), mchlfAdd(mchlfScale(ay, ly), mchlfScale(az, lz))))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	// +Z front
	s.addQuadFlat(p001, p101, p111, p011, sx, sy)
	// -Z back
	s.addQuadFlat(p100, p000, p010, p110, sx, sy)
	// +X right
	s.addQuadFlat(p101, p100, p110, p111, sz, sy)
	// -X left
	s.addQuadFlat(p000, p001, p011, p010, sz, sy)
	// +Y top
	s.addQuadFlat(p011, p111, p110, p010, sx, sz)
	// -Y bottom
	s.addQuadFlat(p000, p100, p101, p001, sx, sz)
}

// addBeveledBox appends a chamfered cushion/block centered at c with full size (sx, sy, sz) and chamfer bev.
func (s *mchlfSubmesh) addBeveledBox(c, ax, ay, az mchlfVec3, sx, sy, sz, bev float64) {
	maxB := math.Min(sx, math.Min(sy, sz)) * 0.35
	if bev <= 1e-6 {
		s.addOrientedBox(c, ax, ay, az, sx, sy, sz)
		return
	}
	if bev > maxB {
		bev = maxB
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iy, iz := hx-bev, hy-bev, hz-bev

	pt := func(lx, ly, lz float64) mchlfVec3 {
		return mchlfAdd(c, mchlfAdd(mchlfScale(ax, lx), mchlfAdd(mchlfScale(ay, ly), mchlfScale(az, lz))))
	}

	// Build 4 cross-sectional rings along Y: bottom cap, lower bevel, upper bevel, top cap.
	type mchlfLayer struct {
		y  float64
		rx float64
		rz float64
	}
	layers := []mchlfLayer{
		{-hy, ix, iz},
		{-iy, hx, hz},
		{iy, hx, hz},
		{hy, ix, iz},
	}

	// 8-corner octagon per layer (chamfered corners in XZ).
	ringPts := func(l mchlfLayer) [8]mchlfVec3 {
		bx := math.Min(bev, l.rx*0.35)
		bz := math.Min(bev, l.rz*0.35)
		return [8]mchlfVec3{
			pt(-l.rx+bx, l.y, l.rz),
			pt(l.rx-bx, l.y, l.rz),
			pt(l.rx, l.y, l.rz-bz),
			pt(l.rx, l.y, -l.rz+bz),
			pt(l.rx-bx, l.y, -l.rz),
			pt(-l.rx+bx, l.y, -l.rz),
			pt(-l.rx, l.y, -l.rz+bz),
			pt(-l.rx, l.y, l.rz-bz),
		}
	}

	var rings [4][8]mchlfVec3
	for i, l := range layers {
		rings[i] = ringPts(l)
	}

	for li := 0; li < 3; li++ {
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			s.addQuadFlat(rings[li][k], rings[li][kn], rings[li+1][kn], rings[li+1][k], 1, 1)
		}
	}

	// Top cap (+Y)
	topC := pt(0, hy, 0)
	topN := mchlfNorm(ay)
	tcIdx := s.addVert(topC, topN, 0.5, 0.5)
	var topIdx [8]uint32
	for k := 0; k < 8; k++ {
		topIdx[k] = s.addVert(rings[3][k], topN, float64(k)/8.0, 1.0)
	}
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		s.addTriIdx(tcIdx, topIdx[k], topIdx[kn])
	}

	// Bottom cap (-Y)
	botC := pt(0, -hy, 0)
	botN := mchlfScale(topN, -1)
	bcIdx := s.addVert(botC, botN, 0.5, 0.5)
	var botIdx [8]uint32
	for k := 0; k < 8; k++ {
		botIdx[k] = s.addVert(rings[0][k], botN, float64(k)/8.0, 0.0)
	}
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		s.addTriIdx(bcIdx, botIdx[kn], botIdx[k])
	}
}

// addCylinder appends a smooth cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func (s *mchlfSubmesh) addCylinder(p0, p1 mchlfVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	axis := mchlfSub(p1, p0)
	length := mchlfLen(axis)
	if length < 1e-7 {
		return
	}
	dir := mchlfScale(axis, 1.0/length)
	up := mchlfVec3{0, 1, 0}
	if math.Abs(mchlfDot(dir, up)) > 0.92 {
		up = mchlfVec3{1, 0, 0}
	}
	uAxis := mchlfNorm(mchlfCross(up, dir))
	vAxis := mchlfNorm(mchlfCross(dir, uAxis))

	dr := r0 - r1
	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mchlfAdd(mchlfScale(uAxis, ca), mchlfScale(vAxis, sa))
		n := mchlfNorm(mchlfAdd(mchlfScale(radial, length), mchlfScale(dir, dr)))
		q0 := mchlfAdd(p0, mchlfScale(radial, r0))
		q1 := mchlfAdd(p1, mchlfScale(radial, r1))
		s.addVert(q0, n, t, 0)
		s.addVert(q1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.addTriIdx(a, c, d)
		s.addTriIdx(a, d, b)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mchlfScale(dir, -1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mchlfAdd(mchlfScale(uAxis, ca), mchlfScale(vAxis, sa))
			s.addVert(mchlfAdd(p0, mchlfScale(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTriIdx(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mchlfAdd(mchlfScale(uAxis, ca), mchlfScale(vAxis, sa))
			s.addVert(mchlfAdd(p1, mchlfScale(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTriIdx(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addTubePath sweeps a circular tube of radius r along pts using parallel transport frames.
func (s *mchlfSubmesh) addTubePath(pts []mchlfVec3, r float64, segs int, capEnds bool) {
	if len(pts) < 2 || r <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}

	nPts := len(pts)
	tangents := make([]mchlfVec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = mchlfNorm(mchlfSub(pts[1], pts[0]))
		case i == nPts-1:
			tangents[i] = mchlfNorm(mchlfSub(pts[nPts-1], pts[nPts-2]))
		default:
			t0 := mchlfNorm(mchlfSub(pts[i], pts[i-1]))
			t1 := mchlfNorm(mchlfSub(pts[i+1], pts[i]))
			sum := mchlfAdd(t0, t1)
			if mchlfLen(sum) < 1e-6 {
				tangents[i] = t1
			} else {
				tangents[i] = mchlfNorm(sum)
			}
		}
	}

	uFrames := make([]mchlfVec3, nPts)
	vFrames := make([]mchlfVec3, nPts)
	ref := mchlfVec3{0, 1, 0}
	if math.Abs(mchlfDot(tangents[0], ref)) > 0.9 {
		ref = mchlfVec3{1, 0, 0}
	}
	uFrames[0] = mchlfNorm(mchlfCross(ref, tangents[0]))
	vFrames[0] = mchlfNorm(mchlfCross(tangents[0], uFrames[0]))

	for i := 1; i < nPts; i++ {
		prevU := uFrames[i-1]
		t := tangents[i]
		// Project previous U orthogonal to new tangent to prevent twist.
		proj := mchlfSub(prevU, mchlfScale(t, mchlfDot(prevU, t)))
		if mchlfLen(proj) < 1e-6 {
			alt := mchlfVec3{0, 1, 0}
			if math.Abs(mchlfDot(t, alt)) > 0.9 {
				alt = mchlfVec3{1, 0, 0}
			}
			proj = mchlfCross(alt, t)
		}
		uFrames[i] = mchlfNorm(proj)
		vFrames[i] = mchlfNorm(mchlfCross(t, uFrames[i]))
	}

	stride := segs + 1
	base := uint32(len(s.positions))
	arc := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			arc += mchlfLen(mchlfSub(pts[i], pts[i-1]))
		}
		for k := 0; k <= segs; k++ {
			u := float64(k) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mchlfAdd(mchlfScale(uFrames[i], ca), mchlfScale(vFrames[i], sa))
			p := mchlfAdd(pts[i], mchlfScale(radial, r))
			s.addVert(p, radial, u, arc)
		}
	}

	for i := 0; i < nPts-1; i++ {
		r0 := base + uint32(i*stride)
		r1 := base + uint32((i+1)*stride)
		for k := 0; k < segs; k++ {
			a := r0 + uint32(k)
			b := r0 + uint32(k+1)
			c := r1 + uint32(k)
			d := r1 + uint32(k+1)
			s.addTriIdx(a, b, d)
			s.addTriIdx(a, d, c)
		}
	}

	if capEnds {
		// Start cap
		n0 := mchlfScale(tangents[0], -1)
		c0 := s.addVert(pts[0], n0, 0.5, 0.5)
		rs0 := uint32(len(s.positions))
		for k := 0; k <= segs; k++ {
			ang := float64(k) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mchlfAdd(mchlfScale(uFrames[0], ca), mchlfScale(vFrames[0], sa))
			s.addVert(mchlfAdd(pts[0], mchlfScale(radial, r)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for k := 0; k < segs; k++ {
			s.addTriIdx(c0, rs0+uint32(k+1), rs0+uint32(k))
		}
		// End cap
		last := nPts - 1
		n1 := tangents[last]
		c1 := s.addVert(pts[last], n1, 0.5, 0.5)
		rs1 := uint32(len(s.positions))
		for k := 0; k <= segs; k++ {
			ang := float64(k) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mchlfAdd(mchlfScale(uFrames[last], ca), mchlfScale(vFrames[last], sa))
			s.addVert(mchlfAdd(pts[last], mchlfScale(radial, r)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for k := 0; k < segs; k++ {
			s.addTriIdx(c1, rs1+uint32(k), rs1+uint32(k+1))
		}
	}
}

// addCoilSpring sweeps a helical coil spring from p0 to p1.
func (s *mchlfSubmesh) addCoilSpring(p0, p1 mchlfVec3, coilR, wireR float64, turns int) {
	axis := mchlfSub(p1, p0)
	length := mchlfLen(axis)
	if length < 1e-6 || turns < 1 {
		return
	}
	dir := mchlfScale(axis, 1.0/length)
	up := mchlfVec3{0, 1, 0}
	if math.Abs(mchlfDot(dir, up)) > 0.9 {
		up = mchlfVec3{1, 0, 0}
	}
	uAxis := mchlfNorm(mchlfCross(up, dir))
	vAxis := mchlfNorm(mchlfCross(dir, uAxis))

	steps := turns * 10
	pts := make([]mchlfVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := t * float64(turns) * 2.0 * math.Pi
		c := mchlfLerp(p0, p1, t)
		off := mchlfAdd(mchlfScale(uAxis, math.Cos(ang)*coilR), mchlfScale(vAxis, math.Sin(ang)*coilR))
		pts = append(pts, mchlfAdd(c, off))
	}
	s.addTubePath(pts, wireR, 6, true)
}

// addSurfaceGrid builds a smooth grid surface from a 2D array of points (rows x cols).
func (s *mchlfSubmesh) addSurfaceGrid(grid [][]mchlfVec3) {
	rows := len(grid)
	if rows < 2 {
		return
	}
	cols := len(grid[0])
	if cols < 2 {
		return
	}
	base := uint32(len(s.positions))
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			rPrev := r - 1
			if rPrev < 0 {
				rPrev = 0
			}
			rNext := r + 1
			if rNext >= rows {
				rNext = rows - 1
			}
			cPrev := c - 1
			if cPrev < 0 {
				cPrev = 0
			}
			cNext := c + 1
			if cNext >= cols {
				cNext = cols - 1
			}
			dr := mchlfSub(grid[rNext][c], grid[rPrev][c])
			dc := mchlfSub(grid[r][cNext], grid[r][cPrev])
			n := mchlfNorm(mchlfCross(dr, dc))
			u := float64(c) / float64(cols-1)
			v := float64(r) / float64(rows-1)
			s.addVert(grid[r][c], n, u, v)
		}
	}
	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			a := base + uint32(r*cols+c)
			b := a + 1
			d := base + uint32((r+1)*cols+c)
			e := d + 1
			s.addTriIdx(a, e, b)
			s.addTriIdx(a, d, e)
		}
	}
}

// --- Material Rig ---

type mchlfRig struct {
	frame    *mchlfSubmesh // steel tubular bail, backrest frame, curved hanger arm
	machined *mchlfSubmesh // machined cable grip, springs, lever, bolts, haul rope
	cushion  *mchlfSubmesh // padded leatherette seats/backrests or varnished wood slats
	accent   *mchlfSubmesh // high-vis foam restraint bar, number plaque face, trim
	footrest *mchlfSubmesh // rubberized ski footrest pegs, grip treads, roller tires
	bubble   *mchlfSubmesh // translucent tinted polycarbonate weather-bubble canopy
}

func mchlfNewRig() *mchlfRig {
	return &mchlfRig{
		frame:    &mchlfSubmesh{},
		machined: &mchlfSubmesh{},
		cushion:  &mchlfSubmesh{},
		accent:   &mchlfSubmesh{},
		footrest: &mchlfSubmesh{},
		bubble:   &mchlfSubmesh{},
	}
}

func (r *mchlfRig) allSubmeshes() []*mchlfSubmesh {
	return []*mchlfSubmesh{r.frame, r.machined, r.cushion, r.accent, r.footrest, r.bubble}
}

// --- Shared Chairlift Sub-Assemblies ---

func mchlfEvalCubicBezier(p0, p1, p2, p3 mchlfVec3, t float64) mchlfVec3 {
	u := 1.0 - t
	u2 := u * u
	t2 := t * t
	return mchlfAdd(
		mchlfAdd(mchlfScale(p0, u2*u), mchlfScale(p1, 3*u2*t)),
		mchlfAdd(mchlfScale(p2, 3*u*t2), mchlfScale(p3, t2*t)),
	)
}

// mchlfBuildNumberPlaque builds the rear carrier ID number plate with deterministic embossed bars.
func mchlfBuildNumberPlaque(rig *mchlfRig, cx, cy, zBack, plateW, plateH float64, rng *mchlfRNG) {
	// Outer metallic housing
	rig.frame.addBox(mchlfVec3{cx, cy, zBack - 0.012}, plateW, plateH, 0.024)
	// High-contrast face plate
	rig.accent.addBox(mchlfVec3{cx, cy, zBack - 0.026}, plateW*0.88, plateH*0.82, 0.010)

	// Deterministic 3-digit embossed bar motif driven by seed.
	digits := 3
	cellW := (plateW * 0.72) / float64(digits)
	barT := math.Min(cellW*0.18, plateH*0.10)
	zEmb := zBack - 0.033
	for d := 0; d < digits; d++ {
		dx := cx - (plateW*0.72)*0.5 + (float64(d)+0.5)*cellW
		mask := rng.intN(10)
		// Top, mid, bottom horizontal segments
		if mask != 1 && mask != 4 {
			rig.footrest.addBox(mchlfVec3{dx, cy + plateH*0.24, zEmb}, cellW*0.64, barT, 0.008)
		}
		if mask != 0 && mask != 1 && mask != 7 {
			rig.footrest.addBox(mchlfVec3{dx, cy, zEmb}, cellW*0.64, barT, 0.008)
		}
		if mask != 1 && mask != 4 && mask != 7 {
			rig.footrest.addBox(mchlfVec3{dx, cy - plateH*0.24, zEmb}, cellW*0.64, barT, 0.008)
		}
		// Vertical side bars
		if mask != 5 && mask != 6 {
			rig.footrest.addBox(mchlfVec3{dx + cellW*0.28, cy + plateH*0.12, zEmb}, barT, plateH*0.24, 0.008)
		}
		if mask != 2 {
			rig.footrest.addBox(mchlfVec3{dx + cellW*0.28, cy - plateH*0.12, zEmb}, barT, plateH*0.24, 0.008)
		}
		if mask == 0 || mask == 4 || mask == 5 || mask == 6 || mask == 8 || mask == 9 {
			rig.footrest.addBox(mchlfVec3{dx - cellW*0.28, cy + plateH*0.12, zEmb}, barT, plateH*0.24, 0.008)
		}
		if mask == 0 || mask == 2 || mask == 6 || mask == 8 {
			rig.footrest.addBox(mchlfVec3{dx - cellW*0.28, cy - plateH*0.12, zEmb}, barT, plateH*0.24, 0.008)
		}
	}
}

// mchlfBuildDetachableGrip builds a modern machined spring-loaded detachable haul-rope cable grip.
func mchlfBuildDetachableGrip(rig *mchlfRig, gripY, scale float64, heavy bool) {
	// Main clevis head connecting hanger arm to grip body
	rig.machined.addCylinder(
		mchlfVec3{0, gripY - 0.22*scale, 0},
		mchlfVec3{0, gripY - 0.06*scale, 0},
		0.055*scale, 0.062*scale, 12, true, true,
	)
	// Pivot pin & oscillation damper shock absorber
	rig.machined.addCylinder(
		mchlfVec3{-0.10 * scale, gripY - 0.14*scale, 0},
		mchlfVec3{0.10 * scale, gripY - 0.14*scale, 0},
		0.026*scale, 0.026*scale, 10, true, true,
	)
	rig.footrest.addCylinder(
		mchlfVec3{0.08 * scale, gripY - 0.22*scale, -0.05 * scale},
		mchlfVec3{0.08 * scale, gripY - 0.05*scale, -0.05 * scale},
		0.024*scale, 0.024*scale, 10, true, true,
	)

	// Cast grip housing block
	bodyW := 0.22 * scale
	bodyH := 0.14 * scale
	bodyL := 0.42 * scale
	if heavy {
		bodyW = 0.26 * scale
		bodyL = 0.50 * scale
	}
	rig.machined.addBeveledBox(
		mchlfVec3{0, gripY, 0},
		mchlfVec3{1, 0, 0}, mchlfVec3{0, 1, 0}, mchlfVec3{0, 0, 1},
		bodyW, bodyH, bodyL, 0.02*scale,
	)

	// Dual spring-loaded compression barrels + internal helical springs
	for _, side := range []float64{-1, 1} {
		sz := side * bodyL * 0.26
		rig.machined.addCylinder(
			mchlfVec3{-bodyW*0.5 - 0.14*scale, gripY + 0.01*scale, sz},
			mchlfVec3{-bodyW * 0.42, gripY + 0.01*scale, sz},
			0.036*scale, 0.036*scale, 10, true, true,
		)
		rig.machined.addCoilSpring(
			mchlfVec3{-bodyW*0.5 - 0.13*scale, gripY + 0.01*scale, sz},
			mchlfVec3{-bodyW * 0.45, gripY + 0.01*scale, sz},
			0.042*scale, 0.008*scale, 5,
		)
	}

	// Operating lever arm + opening roller on +X side
	rig.machined.addBox(mchlfVec3{bodyW*0.5 + 0.09*scale, gripY + 0.02*scale, 0}, 0.18*scale, 0.032*scale, 0.06*scale)
	rig.footrest.addCylinder(
		mchlfVec3{bodyW*0.5 + 0.17*scale, gripY + 0.02*scale, -0.045 * scale},
		mchlfVec3{bodyW*0.5 + 0.17*scale, gripY + 0.02*scale, 0.045 * scale},
		0.042*scale, 0.042*scale, 12, true, true,
	)

	// Terminal guide / conveyance rollers (rubber-rimmed wheels)
	rollerOffsets := []float64{-0.16 * scale, 0.16 * scale}
	if heavy {
		rollerOffsets = []float64{-0.20 * scale, 0, 0.20 * scale}
	}
	for _, rz := range rollerOffsets {
		// Hub
		rig.machined.addCylinder(
			mchlfVec3{-bodyW*0.5 - 0.05*scale, gripY + 0.11*scale, rz},
			mchlfVec3{bodyW*0.5 + 0.05*scale, gripY + 0.11*scale, rz},
			0.022*scale, 0.022*scale, 10, true, true,
		)
		// Rubber tires on both sides of the rail
		for _, sx := range []float64{-1, 1} {
			cx := sx * (bodyW*0.5 + 0.025*scale)
			rig.footrest.addCylinder(
				mchlfVec3{cx - 0.018*scale, gripY + 0.11*scale, rz},
				mchlfVec3{cx + 0.018*scale, gripY + 0.11*scale, rz},
				0.052*scale, 0.052*scale, 14, true, true,
			)
		}
	}

	// Clamping jaws gripping the overhead haul rope along Z
	ropeY := gripY + 0.13*scale
	for _, sx := range []float64{-1, 1} {
		rig.machined.addBox(
			mchlfVec3{sx * 0.032 * scale, gripY + 0.09*scale, 0},
			0.028*scale, 0.09*scale, bodyL*0.72,
		)
	}
	// Short haul-rope steel cable stub aligned along Z
	rig.footrest.addCylinder(
		mchlfVec3{0, ropeY, -bodyL * 0.78},
		mchlfVec3{0, ropeY, bodyL * 0.78},
		0.024*scale, 0.024*scale, 12, true, true,
	)
}

// mchlfBuildFixedGrip builds a vintage bolted fixed-grip cable clamp.
func mchlfBuildFixedGrip(rig *mchlfRig, gripY, scale float64) {
	// Collar & saddle neck
	rig.machined.addCylinder(
		mchlfVec3{0, gripY - 0.14*scale, 0},
		mchlfVec3{0, gripY + 0.02*scale, 0},
		0.042*scale, 0.048*scale, 12, true, true,
	)
	// Compact cast jaw saddle
	rig.machined.addBeveledBox(
		mchlfVec3{0, gripY + 0.04*scale, 0},
		mchlfVec3{1, 0, 0}, mchlfVec3{0, 1, 0}, mchlfVec3{0, 0, 1},
		0.13*scale, 0.10*scale, 0.28*scale, 0.014*scale,
	)
	// Twin clamping bolts
	for _, sz := range []float64{-0.075 * scale, 0.075 * scale} {
		rig.machined.addCylinder(
			mchlfVec3{-0.085 * scale, gripY + 0.04*scale, sz},
			mchlfVec3{0.085 * scale, gripY + 0.04*scale, sz},
			0.014*scale, 0.014*scale, 8, true, true,
		)
	}
	// Haul-rope cable stub along Z
	rig.footrest.addCylinder(
		mchlfVec3{0, gripY + 0.095*scale, -0.26 * scale},
		mchlfVec3{0, gripY + 0.095*scale, 0.26 * scale},
		0.020*scale, 0.020*scale, 12, true, true,
	)
}

// mchlfBuildRestraintBar builds the pivoting pull-down safety restraint bar & tubular ski footrests.
// When barDown is false, the entire assembly pivots upward around the hinge axis (hingeY, hingeZ).
func mchlfBuildRestraintBar(
	rig *mchlfRig,
	width, seatY, seatFrontZ, hingeY, hingeZ float64,
	seats int,
	barDown bool,
	vintage bool,
) {
	tmpFrame := &mchlfSubmesh{}
	tmpAccent := &mchlfSubmesh{}
	tmpFoot := &mchlfSubmesh{}

	armSpanX := width*0.5 - 0.04
	barY := seatY + 0.34
	barZ := seatFrontZ + 0.14
	tubeR := 0.020
	if vintage {
		tubeR = 0.016
	}

	// Left & right pivot arms from side hinge brackets forward and down to lap bar
	for _, side := range []float64{-1, 1} {
		x := side * armSpanX
		armPts := []mchlfVec3{
			{x, hingeY, hingeZ},
			{x, hingeY + 0.05, hingeZ + (barZ-hingeZ)*0.38},
			{x, barY + 0.24, barZ + 0.02},
			{x, barY, barZ},
		}
		tmpFrame.addTubePath(armPts, tubeR, 10, true)
		// Pivot collar ring at hinge
		rig.machined.addCylinder(
			mchlfVec3{x - 0.03*side, hingeY, hingeZ},
			mchlfVec3{x + 0.03*side, hingeY, hingeZ},
			tubeR*1.8, tubeR*1.8, 12, true, true,
		)
	}

	// Main horizontal safety lap bar
	tmpFrame.addCylinder(
		mchlfVec3{-armSpanX, barY, barZ},
		mchlfVec3{armSpanX, barY, barZ},
		tubeR, tubeR, 12, true, true,
	)

	// High-vis foam-wrapped padded grip sections along the lap bar
	if !vintage {
		segW := (armSpanX * 1.84) / float64(seats)
		for i := 0; i < seats; i++ {
			cx := -armSpanX*0.92 + (float64(i)+0.5)*segW
			tmpAccent.addCylinder(
				mchlfVec3{cx - segW*0.36, barY, barZ},
				mchlfVec3{cx + segW*0.36, barY, barZ},
				tubeR*1.65, tubeR*1.65, 12, true, true,
			)
		}
	} else {
		// Vintage: single central painted grip sleeve + pull handle loop
		tmpAccent.addCylinder(
			mchlfVec3{-armSpanX * 0.72, barY, barZ},
			mchlfVec3{armSpanX * 0.72, barY, barZ},
			tubeR*1.35, tubeR*1.35, 10, true, true,
		)
	}

	// Vertical rider-divider stems and tubular ski footrest pegs
	footY := seatY - 0.44
	footZ := seatFrontZ + 0.16
	if vintage {
		// Vintage: simple center stirrup footrest hanging from the bar
		stemX := 0.0
		tmpFrame.addCylinder(
			mchlfVec3{stemX, barY, barZ},
			mchlfVec3{stemX, footY, footZ},
			tubeR*0.85, tubeR*0.85, 10, true, true,
		)
		pegW := math.Min(width*0.62, 0.95)
		tmpFoot.addCylinder(
			mchlfVec3{-pegW * 0.5, footY, footZ},
			mchlfVec3{pegW * 0.5, footY, footZ},
			0.020, 0.020, 12, true, true,
		)
		// End caps
		for _, sx := range []float64{-1, 1} {
			tmpFoot.addCylinder(
				mchlfVec3{sx * pegW * 0.5, footY, footZ - 0.04},
				mchlfVec3{sx * pegW * 0.5, footY, footZ + 0.04},
				0.018, 0.018, 10, true, true,
			)
		}
	} else {
		// Modern quad / bubble: vertical stems descending between rider leg lanes with winged ski footrests
		stemCount := seats - 1
		if stemCount < 1 {
			stemCount = 1
		}
		seatPitch := (width * 0.88) / float64(seats)
		for i := 0; i < stemCount; i++ {
			sx := -width*0.44 + float64(i+1)*seatPitch
			stemPts := []mchlfVec3{
				{sx, barY, barZ},
				{sx, (barY + footY) * 0.5, barZ + 0.02},
				{sx, footY, footZ},
			}
			tmpFrame.addTubePath(stemPts, tubeR*0.85, 10, true)

			// Winged ski footrest T-pegs extending left/right for neighboring skiers
			pegHalf := seatPitch * 0.34
			tmpFoot.addCylinder(
				mchlfVec3{sx - pegHalf, footY, footZ},
				mchlfVec3{sx + pegHalf, footY, footZ},
				0.022, 0.022, 12, true, true,
			)
			// Anti-slip ribbed collars on footrest pegs
			for _, side := range []float64{-1, 1} {
				px := sx + side*pegHalf*0.65
				tmpFoot.addCylinder(
					mchlfVec3{px - 0.03, footY, footZ},
					mchlfVec3{px + 0.03, footY, footZ},
					0.028, 0.028, 12, true, true,
				)
			}
		}
	}

	angleRad := 0.0
	if !barDown {
		angleRad = 68.0 * math.Pi / 180.0
	}
	rig.frame.mergeSwungX(tmpFrame, hingeY, hingeZ, angleRad)
	rig.accent.mergeSwungX(tmpAccent, hingeY, hingeZ, angleRad)
	rig.footrest.mergeSwungX(tmpFoot, hingeY, hingeZ, angleRad)
}

// mchlfBuildSwanNeckHanger builds the curved overhead steel hanger arm from behind the backrest
// up and forward to the cable grip centered at (0, gripY, 0).
func mchlfBuildSwanNeckHanger(
	rig *mchlfRig,
	width, seatY, backTopY, backZ, gripY, tubeR float64,
	twinTube bool,
) {
	p0 := mchlfVec3{0, seatY + 0.04, backZ - 0.08}
	p1 := mchlfVec3{0, backTopY + (gripY-backTopY)*0.55, backZ - 0.24}
	p2 := mchlfVec3{0, gripY - (gripY-backTopY)*0.18, backZ * 0.42}
	p3 := mchlfVec3{0, gripY - 0.20, 0}

	steps := 22
	buildCurve := func(xOff, r float64) {
		pts := make([]mchlfVec3, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			p := mchlfEvalCubicBezier(p0, p1, p2, p3, t)
			// Converge twin tubes cleanly near the grip clevis.
			p.x = xOff * (1.0 - t*0.82)
			pts[i] = p
		}
		rig.frame.addTubePath(pts, r, 14, true)
	}

	if twinTube {
		buildCurve(-0.075, tubeR*0.78)
		buildCurve(0.075, tubeR*0.78)
		// Cross tie collars between twin hanger tubes
		for _, t := range []float64{0.25, 0.55, 0.80} {
			p := mchlfEvalCubicBezier(p0, p1, p2, p3, t)
			hw := 0.075 * (1.0 - t*0.82)
			rig.frame.addCylinder(
				mchlfVec3{-hw, p.y, p.z},
				mchlfVec3{hw, p.y, p.z},
				tubeR*0.55, tubeR*0.55, 10, true, true,
			)
		}
	} else {
		buildCurve(0, tubeR)
	}

	// Diagonal V-braces fanning from the mid-hanger spine out to the backrest top bar
	braceAnchor := mchlfEvalCubicBezier(p0, p1, p2, p3, 0.42)
	braceSpan := width * 0.34
	for _, side := range []float64{-1, 1} {
		rig.frame.addCylinder(
			braceAnchor,
			mchlfVec3{side * braceSpan, backTopY - 0.02, backZ - 0.02},
			tubeR*0.52, tubeR*0.48, 10, true, true,
		)
		// Lower gusset strut to rear seat beam
		rig.frame.addCylinder(
			mchlfVec3{0, seatY + 0.05, backZ - 0.08},
			mchlfVec3{side * braceSpan * 0.85, seatY - 0.04, backZ + 0.04},
			tubeR*0.48, tubeR*0.44, 10, true, true,
		)
	}
	// Spine reinforcement collar plate
	rig.frame.addBox(mchlfVec3{0, (seatY + backTopY) * 0.5, backZ - 0.08}, 0.14, (backTopY-seatY)*0.82, 0.05)
}

// --- Style 1: Modern Quad Express Chairlift ---

func mchlfBuildQuad(rig *mchlfRig, opts mchlfOptions, rng *mchlfRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	seatY := h * 0.24
	seatDepth := d * 0.46
	seatFrontZ := seatDepth * 0.52
	seatBackZ := -seatDepth * 0.48
	backH := math.Min(h*0.20, 0.68)
	backTopY := seatY + backH
	gripY := h - 0.16
	frameR := math.Max(0.022, math.Min(w, h)*0.012)

	// Under-seat tubular frame (front rail, rear rail, side rails, cross ribs)
	rig.frame.addCylinder(mchlfVec3{-w * 0.5, seatY - 0.05, seatFrontZ - 0.04}, mchlfVec3{w * 0.5, seatY - 0.05, seatFrontZ - 0.04}, frameR, frameR, 12, true, true)
	rig.frame.addCylinder(mchlfVec3{-w * 0.5, seatY - 0.05, seatBackZ}, mchlfVec3{w * 0.5, seatY - 0.05, seatBackZ}, frameR*1.15, frameR*1.15, 12, true, true)
	// Rear backrest top bar & mid bar
	rig.frame.addCylinder(mchlfVec3{-w * 0.5, backTopY, seatBackZ - 0.04}, mchlfVec3{w * 0.5, backTopY, seatBackZ - 0.04}, frameR, frameR, 12, true, true)
	rig.frame.addCylinder(mchlfVec3{-w * 0.48, seatY + backH*0.48, seatBackZ - 0.03}, mchlfVec3{w * 0.48, seatY + backH*0.48, seatBackZ - 0.03}, frameR*0.8, frameR*0.8, 10, true, true)

	// Curved side bail / armrest loops on left and right
	for _, side := range []float64{-1, 1} {
		x := side * w * 0.5
		bailPts := []mchlfVec3{
			{x, seatY - 0.05, seatFrontZ - 0.04},
			{x, seatY - 0.05, seatBackZ},
			{x, backTopY, seatBackZ - 0.04},
			{x, seatY + backH*0.58, seatBackZ + 0.02},
			{x, seatY + 0.24, seatFrontZ - 0.10},
			{x, seatY - 0.05, seatFrontZ - 0.04},
		}
		rig.frame.addTubePath(bailPts, frameR, 12, false)
	}

	// Individual contoured padded seats & backrest cushions
	seatPitch := (w * 0.92) / float64(opts.Seats)
	seatGap := math.Min(0.035, seatPitch*0.08)
	cushW := seatPitch - seatGap
	bolsterJitter := rng.rangeF(-0.004, 0.004)
	for i := 0; i < opts.Seats; i++ {
		cx := -w*0.46 + (float64(i)+0.5)*seatPitch
		// Under-seat support rib
		rig.frame.addBox(mchlfVec3{cx, seatY - 0.055, (seatFrontZ + seatBackZ) * 0.5}, 0.04, 0.035, seatDepth*0.92)

		// Seat bottom cushion (slight ergonomic backward tilt)
		rig.cushion.addBeveledBox(
			mchlfVec3{cx, seatY + 0.025 + bolsterJitter, (seatFrontZ + seatBackZ) * 0.5},
			mchlfVec3{1, 0, 0},
			mchlfNorm(mchlfVec3{0, 1, -0.08}),
			mchlfNorm(mchlfVec3{0, 0.08, 1}),
			cushW, 0.085, seatDepth*0.95, 0.024,
		)
		// Ergonomic backrest cushion (slight backward recline)
		rig.cushion.addBeveledBox(
			mchlfVec3{cx, seatY + backH*0.52, seatBackZ + 0.02},
			mchlfVec3{1, 0, 0},
			mchlfNorm(mchlfVec3{0, 0.98, -0.14}),
			mchlfNorm(mchlfVec3{0, 0.14, 0.98}),
			cushW*0.96, backH*0.80, 0.085, 0.024,
		)
		// Subtle accent trim stripe on top of backrest
		rig.accent.addBox(mchlfVec3{cx, backTopY - 0.04, seatBackZ + 0.055}, cushW*0.72, 0.022, 0.018)
	}

	// Rear carrier number plaque
	mchlfBuildNumberPlaque(rig, 0, seatY+backH*0.52, seatBackZ-0.05, math.Min(w*0.26, 0.54), backH*0.36, rng)

	// Curved overhead swan-neck hanger arm
	mchlfBuildSwanNeckHanger(rig, w, seatY, backTopY, seatBackZ-0.02, gripY, frameR*1.45, false)

	// Detachable express cable grip
	gripScale := math.Max(0.75, math.Min(1.35, h/3.4))
	mchlfBuildDetachableGrip(rig, gripY, gripScale, false)

	// Pivoting pull-down safety restraint bar & ski footrests
	hingeY := backTopY - 0.04
	hingeZ := seatBackZ + 0.02
	mchlfBuildRestraintBar(rig, w, seatY, seatFrontZ, hingeY, hingeZ, opts.Seats, opts.Bar, false)
}

// --- Style 2: Detachable Weather-Bubble Chairlift ---

func mchlfBuildBubble(rig *mchlfRig, opts mchlfOptions, rng *mchlfRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	seatY := h * 0.23
	seatDepth := d * 0.48
	seatFrontZ := seatDepth * 0.52
	seatBackZ := -seatDepth * 0.48
	backH := math.Min(h*0.23, 0.78)
	backTopY := seatY + backH
	gripY := h - 0.17
	frameR := math.Max(0.024, math.Min(w, h)*0.0125)

	// Heavy anodized box-section under-seat girder & perimeter rails
	rig.frame.addBeveledBox(
		mchlfVec3{0, seatY - 0.06, (seatFrontZ + seatBackZ) * 0.45},
		mchlfVec3{1, 0, 0}, mchlfVec3{0, 1, 0}, mchlfVec3{0, 0, 1},
		w*0.98, 0.065, seatDepth*0.72, 0.015,
	)
	rig.frame.addCylinder(mchlfVec3{-w * 0.5, seatY - 0.05, seatFrontZ - 0.02}, mchlfVec3{w * 0.5, seatY - 0.05, seatFrontZ - 0.02}, frameR, frameR, 12, true, true)
	rig.frame.addCylinder(mchlfVec3{-w * 0.5, backTopY, seatBackZ - 0.04}, mchlfVec3{w * 0.5, backTopY, seatBackZ - 0.04}, frameR*1.1, frameR*1.1, 12, true, true)

	// Contoured side armrests & bubble hinge drums
	hingeY := backTopY - 0.06
	hingeZ := seatBackZ + 0.03
	for _, side := range []float64{-1, 1} {
		x := side * w * 0.5
		bailPts := []mchlfVec3{
			{x, seatY - 0.05, seatFrontZ - 0.02},
			{x, seatY - 0.05, seatBackZ - 0.02},
			{x, backTopY, seatBackZ - 0.04},
			{x, seatY + 0.28, seatFrontZ - 0.14},
			{x, seatY - 0.05, seatFrontZ - 0.02},
		}
		rig.frame.addTubePath(bailPts, frameR, 12, false)

		// Heavy bubble canopy hinge drum housing
		rig.machined.addCylinder(
			mchlfVec3{x - 0.04*side, hingeY, hingeZ},
			mchlfVec3{x + 0.06*side, hingeY, hingeZ},
			0.068, 0.068, 16, true, true,
		)
	}

	// Individual luxury heated/quilted seats with tall headrests
	seatPitch := (w * 0.92) / float64(opts.Seats)
	seatGap := math.Min(0.030, seatPitch*0.07)
	cushW := seatPitch - seatGap
	for i := 0; i < opts.Seats; i++ {
		cx := -w*0.46 + (float64(i)+0.5)*seatPitch
		// Plush seat cushion
		rig.cushion.addBeveledBox(
			mchlfVec3{cx, seatY + 0.03, (seatFrontZ + seatBackZ) * 0.5},
			mchlfVec3{1, 0, 0},
			mchlfNorm(mchlfVec3{0, 1, -0.09}),
			mchlfNorm(mchlfVec3{0, 0.09, 1}),
			cushW, 0.095, seatDepth*0.96, 0.028,
		)
		// Tall contoured backrest
		rig.cushion.addBeveledBox(
			mchlfVec3{cx, seatY + backH*0.44, seatBackZ + 0.025},
			mchlfVec3{1, 0, 0},
			mchlfNorm(mchlfVec3{0, 0.98, -0.15}),
			mchlfNorm(mchlfVec3{0, 0.15, 0.98}),
			cushW*0.96, backH*0.64, 0.092, 0.026,
		)
		// Sculpted upper headrest pad
		rig.cushion.addBeveledBox(
			mchlfVec3{cx, backTopY - 0.09, seatBackZ + 0.005},
			mchlfVec3{1, 0, 0},
			mchlfNorm(mchlfVec3{0, 0.99, -0.10}),
			mchlfNorm(mchlfVec3{0, 0.10, 0.99}),
			cushW*0.76, backH*0.24, 0.082, 0.024,
		)
		// Subtle accent piping bar across headrest
		rig.accent.addBox(mchlfVec3{cx, backTopY - 0.18, seatBackZ + 0.06}, cushW*0.64, 0.018, 0.016)
	}

	// Rear number plaque
	mchlfBuildNumberPlaque(rig, 0, seatY+backH*0.48, seatBackZ-0.06, math.Min(w*0.24, 0.56), backH*0.32, rng)

	// Twin-tube heavy swan-neck hanger arm
	mchlfBuildSwanNeckHanger(rig, w, seatY, backTopY, seatBackZ-0.03, gripY, frameR*1.45, true)

	// Heavy detachable cable grip with 3 guide rollers
	gripScale := math.Max(0.80, math.Min(1.40, h/3.4))
	mchlfBuildDetachableGrip(rig, gripY, gripScale, true)

	// Pivoting safety restraint bar & ski footrests
	mchlfBuildRestraintBar(rig, w, seatY, seatFrontZ, hingeY-0.06, hingeZ+0.02, opts.Seats, opts.Bar, false)

	// Curved translucent tinted polycarbonate weather-bubble dome canopy
	mchlfBuildWeatherBubble(rig, w, seatY, backTopY, seatFrontZ, hingeY, hingeZ, opts.Bar)
}

// mchlfBuildWeatherBubble generates the double-curved aerodynamic polycarbonate dome canopy
// and its anodized aluminum perimeter frame & internal ribs.
func mchlfBuildWeatherBubble(
	rig *mchlfRig,
	width, seatY, backTopY, seatFrontZ, hingeY, hingeZ float64,
	barDown bool,
) {
	tmpBubble := &mchlfSubmesh{}
	tmpFrame := &mchlfSubmesh{}
	tmpAccent := &mchlfSubmesh{}

	// Dome center sits slightly forward of the hinge so it wraps smoothly over riders' heads.
	centerY := seatY + (backTopY-seatY)*0.55
	centerZ := hingeZ + 0.06
	radY := (backTopY - seatY) + 0.56
	radZ := (seatFrontZ - hingeZ) + 0.50
	halfW := width*0.5 + 0.05

	const uSteps = 20 // across X
	const vSteps = 16 // arc from rear-top over crown down to front visor lip

	// Arc angle phi: 0.18*pi (behind headrest top) -> 0.50*pi (crown) -> 1.06*pi (front knee visor)
	phiStart := 0.14 * math.Pi
	phiEnd := 1.04 * math.Pi

	grid := make([][]mchlfVec3, vSteps+1)
	for iv := 0; iv <= vSteps; iv++ {
		tv := float64(iv) / float64(vSteps)
		phi := phiStart + (phiEnd-phiStart)*tv
		// Spherical/elliptical crown taper along X so the bubble looks sleek and molded
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		grid[iv] = make([]mchlfVec3, uSteps+1)
		for iu := 0; iu <= uSteps; iu++ {
			tu := float64(iu)/float64(uSteps)*2.0 - 1.0 // -1 .. +1
			// Gentle aerodynamic dome bulge across X (fuller in center, tucked at edges)
			edgeBulge := 1.0 - 0.11*tu*tu
			// Slightly wrap side cheeks inward at the outer ends
			x := tu * halfW
			y := centerY + radY*sinPhi*edgeBulge
			z := centerZ - radZ*cosPhi*edgeBulge
			grid[iv][iu] = mchlfVec3{x, y, z}
		}
	}
	tmpBubble.addSurfaceGrid(grid)

	// Side cheek panels closing the left & right profile of the bubble
	for _, sideIdx := range []int{0, uSteps} {
		cheekPts := make([]mchlfVec3, vSteps+1)
		for iv := 0; iv <= vSteps; iv++ {
			cheekPts[iv] = grid[iv][sideIdx]
		}
		// Perimeter side arch frame tube
		tmpFrame.addTubePath(cheekPts, 0.022, 10, true)

		// Connect hinge drum to front visor edge with side pivot strut
		hingePt := mchlfVec3{cheekPts[0].x, hingeY, hingeZ}
		tmpFrame.addCylinder(hingePt, cheekPts[vSteps], 0.020, 0.018, 10, true, true)
		tmpFrame.addCylinder(hingePt, cheekPts[0], 0.020, 0.018, 10, true, true)

		// Translucent side cheek fan triangles
		cx := cheekPts[0].x
		n := mchlfVec3{1, 0, 0}
		if sideIdx == 0 {
			n = mchlfVec3{-1, 0, 0}
		}
		cIdx := tmpBubble.addVert(mchlfVec3{cx, hingeY, hingeZ}, n, 0.5, 0.5)
		ring := make([]uint32, vSteps+1)
		for iv := 0; iv <= vSteps; iv++ {
			ring[iv] = tmpBubble.addVert(cheekPts[iv], n, float64(iv)/float64(vSteps), 1.0)
		}
		for iv := 0; iv < vSteps; iv++ {
			if sideIdx == uSteps {
				tmpBubble.addTriIdx(cIdx, ring[iv], ring[iv+1])
			} else {
				tmpBubble.addTriIdx(cIdx, ring[iv+1], ring[iv])
			}
		}
	}

	// Front lower visor bezel rib & rear top bezel rib
	frontEdge := make([]mchlfVec3, uSteps+1)
	rearEdge := make([]mchlfVec3, uSteps+1)
	for iu := 0; iu <= uSteps; iu++ {
		frontEdge[iu] = grid[vSteps][iu]
		rearEdge[iu] = grid[0][iu]
	}
	tmpFrame.addTubePath(frontEdge, 0.022, 10, true)
	tmpFrame.addTubePath(rearEdge, 0.020, 10, true)

	// Twin internal structural canopy arch ribs
	for _, ribCol := range []int{uSteps / 3, (2 * uSteps) / 3} {
		ribPts := make([]mchlfVec3, vSteps+1)
		for iv := 0; iv <= vSteps; iv++ {
			ribPts[iv] = grid[iv][ribCol]
		}
		tmpFrame.addTubePath(ribPts, 0.014, 8, false)
	}

	// High-vis pull-down handle mounted on the front lip of the bubble
	midLip := grid[vSteps][uSteps/2]
	tmpAccent.addCylinder(
		mchlfVec3{-0.18, midLip.y - 0.03, midLip.z + 0.04},
		mchlfVec3{0.18, midLip.y - 0.03, midLip.z + 0.04},
		0.016, 0.016, 10, true, true,
	)

	// When bar is raised (boarding mode), tilt the weather bubble open ~50 degrees
	bubbleAngle := 0.0
	if !barDown {
		bubbleAngle = 50.0 * math.Pi / 180.0
	}
	rig.bubble.mergeSwungX(tmpBubble, hingeY, hingeZ, bubbleAngle)
	rig.frame.mergeSwungX(tmpFrame, hingeY, hingeZ, bubbleAngle)
	rig.accent.mergeSwungX(tmpAccent, hingeY, hingeZ, bubbleAngle)
}

// --- Style 3: Vintage 1970s Timber-Slat Chairlift ---

func mchlfBuildVintage(rig *mchlfRig, opts mchlfOptions, rng *mchlfRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	seatY := h * 0.24
	seatDepth := d * 0.44
	seatFrontZ := seatDepth * 0.50
	seatBackZ := -seatDepth * 0.50
	backH := math.Min(h*0.18, 0.60)
	backTopY := seatY + backH
	gripY := h - 0.14
	frameR := math.Max(0.018, math.Min(w, h)*0.010)

	// Tubular steel perimeter bench & backrest bail frame
	rig.frame.addCylinder(mchlfVec3{-w * 0.5, seatY - 0.035, seatFrontZ}, mchlfVec3{w * 0.5, seatY - 0.035, seatFrontZ}, frameR, frameR, 10, true, true)
	rig.frame.addCylinder(mchlfVec3{-w * 0.5, seatY - 0.035, seatBackZ}, mchlfVec3{w * 0.5, seatY - 0.035, seatBackZ}, frameR, frameR, 10, true, true)
	rig.frame.addCylinder(mchlfVec3{-w * 0.5, backTopY, seatBackZ - 0.03}, mchlfVec3{w * 0.5, backTopY, seatBackZ - 0.03}, frameR, frameR, 10, true, true)

	// Side armrest loops
	for _, side := range []float64{-1, 1} {
		x := side * w * 0.5
		sidePts := []mchlfVec3{
			{x, seatY - 0.035, seatFrontZ},
			{x, seatY - 0.035, seatBackZ},
			{x, backTopY, seatBackZ - 0.03},
			{x, seatY + 0.22, seatFrontZ - 0.06},
			{x, seatY - 0.035, seatFrontZ},
		}
		rig.frame.addTubePath(sidePts, frameR, 10, false)
	}

	// Under-seat flat-bar steel ribs supporting the timber slats
	ribCount := opts.Seats + 1
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		rx := -w*0.44 + t*(w*0.88)
		rig.frame.addBox(mchlfVec3{rx, seatY - 0.035, (seatFrontZ + seatBackZ) * 0.5}, 0.028, 0.028, seatDepth)
		rig.frame.addBox(mchlfVec3{rx, seatY + backH*0.5, seatBackZ - 0.02}, 0.028, backH, 0.026)
	}

	// Varnished hardwood bench slats (5 seat slats + 4 backrest slats) with carriage bolts
	seatSlats := 5
	slatDepth := (seatDepth * 0.86) / float64(seatSlats)
	slatThick := 0.026
	for i := 0; i < seatSlats; i++ {
		t := (float64(i) + 0.5) / float64(seatSlats)
		sz := seatBackZ + 0.03 + t*(seatDepth-0.06)
		jitter := rng.rangeF(-0.002, 0.002)
		rig.cushion.addBeveledBox(
			mchlfVec3{0, seatY + jitter, sz},
			mchlfVec3{1, 0, 0}, mchlfVec3{0, 1, 0}, mchlfVec3{0, 0, 1},
			w*0.95, slatThick, slatDepth*0.84, 0.006,
		)
		// Carriage bolt heads at outer steel ribs
		for _, bx := range []float64{-w * 0.44, 0, w * 0.44} {
			rig.machined.addCylinder(
				mchlfVec3{bx, seatY + slatThick*0.5, sz},
				mchlfVec3{bx, seatY + slatThick*0.5 + 0.008, sz},
				0.010, 0.008, 8, false, true,
			)
		}
	}

	backSlats := 4
	backSlatH := (backH * 0.78) / float64(backSlats)
	for i := 0; i < backSlats; i++ {
		t := (float64(i) + 0.5) / float64(backSlats)
		sy := seatY + 0.12 + t*(backH-0.16)
		rig.cushion.addBeveledBox(
			mchlfVec3{0, sy, seatBackZ + 0.012},
			mchlfVec3{1, 0, 0}, mchlfVec3{0, 1, 0}, mchlfVec3{0, 0, 1},
			w*0.95, backSlatH*0.80, slatThick, 0.006,
		)
	}

	// Classic vintage center vertical divider pole rising through the bench up into the hanger arm
	centerPolePts := []mchlfVec3{
		{0, seatY - 0.06, 0.02},
		{0, seatY + 0.35, 0.02},
		{0, backTopY + (gripY-backTopY)*0.35, -0.06},
		{0, gripY - 0.14, 0},
	}
	rig.frame.addTubePath(centerPolePts, frameR*1.35, 12, true)

	// Rear diagonal support brace from backrest top bar up to the center hanger pole
	rig.frame.addCylinder(
		mchlfVec3{0, backTopY, seatBackZ - 0.03},
		mchlfVec3{0, backTopY + (gripY-backTopY)*0.42, -0.05},
		frameR*1.1, frameR*1.1, 10, true, true,
	)
	for _, side := range []float64{-1, 1} {
		rig.frame.addCylinder(
			mchlfVec3{side * w * 0.32, backTopY, seatBackZ - 0.03},
			mchlfVec3{0, backTopY + (gripY-backTopY)*0.38, -0.05},
			frameR*0.75, frameR*0.75, 10, true, true,
		)
	}

	// Classic enamel carrier number plate on the backrest rear
	mchlfBuildNumberPlaque(rig, 0, seatY+backH*0.52, seatBackZ-0.04, math.Min(w*0.28, 0.44), backH*0.36, rng)

	// Compact bolted fixed-grip clamp on haul rope
	gripScale := math.Max(0.75, math.Min(1.30, h/3.2))
	mchlfBuildFixedGrip(rig, gripY, gripScale)

	// Simple side-pivoting vintage safety bar & compact footrest
	hingeY := backTopY - 0.05
	hingeZ := seatBackZ + 0.01
	mchlfBuildRestraintBar(rig, w, seatY, seatFrontZ, hingeY, hingeZ, opts.Seats, opts.Bar, true)
}

// --- Materials ---

func mchlfBuildMaterials(style string) (frame, machined, cushion, accent, footrest, bubble scenemodel.Material) {
	machined = scenemodel.Material{
		Name:      style + "_machined_steel",
		BaseColor: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1.0},
		Roughness: 0.24,
		Metallic:  0.92,
	}
	footrest = scenemodel.Material{
		Name:      style + "_rubber_footrest",
		BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
		Roughness: 0.74,
		Metallic:  0.22,
	}

	switch style {
	case "bubble":
		frame = scenemodel.Material{
			Name:      "bubble_anodized_frame",
			BaseColor: math3d.Vec4{X: 0.64, Y: 0.68, Z: 0.73, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.86,
		}
		cushion = scenemodel.Material{
			Name:      "bubble_leatherette",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.09, Z: 0.11, W: 1.0},
			Roughness: 0.54,
			Metallic:  0.04,
		}
		accent = scenemodel.Material{
			Name:      "bubble_safety_amber",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.58, Z: 0.08, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.08,
		}
		bubble = scenemodel.Material{
			Name:        "bubble_polycarbonate_hood",
			BaseColor:   math3d.Vec4{X: 0.22, Y: 0.42, Z: 0.62, W: 0.36},
			Roughness:   0.08,
			Metallic:    0.05,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
	case "vintage":
		frame = scenemodel.Material{
			Name:      "vintage_painted_steel",
			BaseColor: math3d.Vec4{X: 0.58, Y: 0.14, Z: 0.12, W: 1.0},
			Roughness: 0.48,
			Metallic:  0.34,
		}
		cushion = scenemodel.Material{
			Name:      "vintage_varnished_wood",
			BaseColor: math3d.Vec4{X: 0.54, Y: 0.32, Z: 0.15, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.02,
		}
		accent = scenemodel.Material{
			Name:      "vintage_enamel_cream",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.84, Z: 0.58, W: 1.0},
			Roughness: 0.50,
			Metallic:  0.08,
		}
	default: // quad
		frame = scenemodel.Material{
			Name:      "quad_powdercoat_steel",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.29, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.74,
		}
		cushion = scenemodel.Material{
			Name:      "quad_padded_leatherette",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.04,
		}
		accent = scenemodel.Material{
			Name:      "quad_safety_yellow",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.76, Z: 0.08, W: 1.0},
			Roughness: 0.52,
			Metallic:  0.05,
		}
	}
	return
}

// --- Build & GLB Export ---

func mchlfBuild(opts mchlfOptions) (*scenemodel.Built, mchlfReport, error) {
	rng := mchlfNewRNG(opts.Seed)
	rig := mchlfNewRig()

	switch opts.Style {
	case "quad":
		mchlfBuildQuad(rig, opts, rng)
	case "bubble":
		mchlfBuildBubble(rig, opts, rng)
	case "vintage":
		mchlfBuildVintage(rig, opts, rng)
	default:
		return nil, mchlfReport{}, fmt.Errorf("gen mesh chairlift: unknown style %q", opts.Style)
	}

	// Ground cleanly so lowest footrest or seat frame rests at Y = 0.
	minY := math.Inf(1)
	for _, sm := range rig.allSubmeshes() {
		for _, p := range sm.positions {
			if y := float64(p.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(-minY)
		for _, sm := range rig.allSubmeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shiftY
			}
		}
	}

	frameMat, machinedMat, cushionMat, accentMat, footrestMat, bubbleMat := mchlfBuildMaterials(opts.Style)
	type mchlfGroup struct {
		mesh *mchlfSubmesh
		mat  scenemodel.Material
	}
	groups := []mchlfGroup{
		{rig.frame, frameMat},
		{rig.machined, machinedMat},
		{rig.cushion, cushionMat},
		{rig.accent, accentMat},
		{rig.footrest, footrestMat},
		{rig.bubble, bubbleMat},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("chairlift")
	if err := root.AddChild(node); err != nil {
		return nil, mchlfReport{}, fmt.Errorf("gen mesh chairlift: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"chairlift": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "chairlift",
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

	rep := mchlfReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Seats:     opts.Seats,
		Bar:       opts.Bar,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mchlfCleanVec3(bMin),
		BoundsMax: mchlfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mchlfCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mchlfWriteGLB(outPath string, opts mchlfOptions) (mchlfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mchlfReport{}, errors.New("gen mesh chairlift: output path is required")
	}
	built, rep, err := mchlfBuild(opts)
	if err != nil {
		return mchlfReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mchlfReport{}, fmt.Errorf("gen mesh chairlift: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mchlfReport{}, fmt.Errorf("gen mesh chairlift: mkdir: %w", err)
	}
	if err := mchlfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mchlfReport{}, fmt.Errorf("gen mesh chairlift: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mchlfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshchairlift-*.tmp")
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
