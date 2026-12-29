package meshz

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
	mzphgStyleAirdock   = "airdock"
	mzphgStyleBarn      = "barn"
	mzphgStyleSteampunk = "steampunk"

	mzphgDefaultStyle  = mzphgStyleAirdock
	mzphgDefaultWidth  = 36.0
	mzphgDefaultDepth  = 72.0
	mzphgDefaultHeight = 26.0
	mzphgDefaultOpen   = 0.35
	mzphgDefaultLit    = true
	mzphgDefaultSeed   = int64(1)

	mzphgMinWidth  = 14.0
	mzphgMaxWidth  = 120.0
	mzphgMinDepth  = 24.0
	mzphgMaxDepth  = 260.0
	mzphgMinHeight = 10.0
	mzphgMaxHeight = 80.0
)

var MeshzeppelinhangarCommand = &clikit.Command{
	Name:    "meshzeppelinhangar",
	Summary: "Generate procedural zeppelin airship hangar GLBs (airdock, barn, steampunk)",
	Define:  mzphgDefine,
}

type mzphgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type mzphgReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mzphgResult struct {
	clikit.Result
	mzphgReport
}

func mzphgValidStyle(s string) bool {
	switch s {
	case mzphgStyleAirdock, mzphgStyleBarn, mzphgStyleSteampunk:
		return true
	default:
		return false
	}
}

func mzphgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mzphgDefaultStyle, "zeppelin hangar `style`: airdock, barn, or steampunk")
	fs.Float64Var(&width, "width", mzphgDefaultWidth, "overall hangar span `width` in meters (14.0..120.0)")
	fs.Float64Var(&depth, "depth", mzphgDefaultDepth, "overall hangar bay `depth` in meters (24.0..260.0)")
	fs.Float64Var(&height, "height", mzphgDefaultHeight, "overall hangar arch or ridge `height` in meters (10.0..80.0)")
	fs.Float64Var(&open, "open", mzphgDefaultOpen, "hangar door opening `fraction` in [0.0, 1.0] (0 = sealed, 1 = fully open)")
	fs.BoolVar(&lit, "lit", mzphgDefaultLit, "enable glowing rooftop aviation warning beacons and warm interior bay lights")
	fs.Int64Var(&seed, "seed", mzphgDefaultSeed, "deterministic PRNG `seed` for structural bay and fixture variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh zeppelinhangar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh zeppelinhangar needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mzphgValidStyle(styleNorm) {
			return clikit.Usagef("-style must be airdock, barn, or steampunk, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mzphgMinWidth || width > mzphgMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mzphgMinWidth, mzphgMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mzphgMinDepth || depth > mzphgMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mzphgMinDepth, mzphgMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mzphgMinHeight || height > mzphgMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mzphgMinHeight, mzphgMaxHeight, height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0.0 || open > 1.0 {
			return clikit.Usagef("-open must be finite and in [0.0, 1.0], got %v", open)
		}

		opts := mzphgOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mzphgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mzphgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshzeppelinhangar"},
			mzphgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mzphgRNG struct {
	state uint64
}

func mzphgNewRNG(seed int64) *mzphgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mzphgRNG{state: s}
}

func (r *mzphgRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mzphgRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mzphgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mzphgTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mzphgIdentity() mzphgTransform {
	return mzphgTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mzphgTranslate(x, y, z float64) mzphgTransform {
	t := mzphgIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mzphgRotX(rad float64) mzphgTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mzphgTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mzphgRotY(rad float64) mzphgTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mzphgTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mzphgRotZ(rad float64) mzphgTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mzphgTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mzphgTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mzphgTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mzphgTransform) then(local mzphgTransform) mzphgTransform {
	return mzphgTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mzphgTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mzphgTransform) normal(x, y, z float64) math3d.Vec3 {
	v := t.vec(x, y, z)
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / n
	return math3d.Vec3{X: float32(v[0] * inv), Y: float32(v[1] * inv), Z: float32(v[2] * inv)}
}

// -----------------------------------------------------------------------------
// Submesh accumulator & primitive builders
// -----------------------------------------------------------------------------

type mzphgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mzphgBuckets struct {
	cladding   *mzphgSubmesh
	steel      *mzphgSubmesh
	door       *mzphgSubmesh
	trim       *mzphgSubmesh
	glazing    *mzphgSubmesh
	concrete   *mzphgSubmesh
	beacon     *mzphgSubmesh
	floodlight *mzphgSubmesh
}

func mzphgNewBuckets() *mzphgBuckets {
	return &mzphgBuckets{
		cladding:   &mzphgSubmesh{},
		steel:      &mzphgSubmesh{},
		door:       &mzphgSubmesh{},
		trim:       &mzphgSubmesh{},
		glazing:    &mzphgSubmesh{},
		concrete:   &mzphgSubmesh{},
		beacon:     &mzphgSubmesh{},
		floodlight: &mzphgSubmesh{},
	}
}

func (b *mzphgBuckets) all() []*mzphgSubmesh {
	return []*mzphgSubmesh{
		b.cladding, b.steel, b.door, b.trim,
		b.glazing, b.concrete, b.beacon, b.floodlight,
	}
}

func (m *mzphgSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mzphgFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
	ux, uy, uz := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
	vx, vy, vz := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / l
	return math3d.Vec3{X: float32(nx * inv), Y: float32(ny * inv), Z: float32(nz * inv)}
}

func (m *mzphgSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mzphgSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mzphgFaceNormal(p0, p1, p2)
	m.addQuad(p0, p1, p2, p3, n, u0, v0, u1, v1)
}

func (m *mzphgSubmesh) addTriAuto(p0, p1, p2 math3d.Vec3, u0, v0, u1, v1, u2, v2 float32) {
	n := mzphgFaceNormal(p0, p1, p2)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mzphgSubmesh) addBox(t mzphgTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	uX, uY, uZ := float32(sx), float32(sy), float32(sz)

	// +Z face
	m.addQuad(
		t.point(-hx, -hy, hz), t.point(hx, -hy, hz),
		t.point(hx, hy, hz), t.point(-hx, hy, hz),
		t.normal(0, 0, 1), 0, 0, uX, uY,
	)
	// -Z face
	m.addQuad(
		t.point(hx, -hy, -hz), t.point(-hx, -hy, -hz),
		t.point(-hx, hy, -hz), t.point(hx, hy, -hz),
		t.normal(0, 0, -1), 0, 0, uX, uY,
	)
	// +X face
	m.addQuad(
		t.point(hx, -hy, hz), t.point(hx, -hy, -hz),
		t.point(hx, hy, -hz), t.point(hx, hy, hz),
		t.normal(1, 0, 0), 0, 0, uZ, uY,
	)
	// -X face
	m.addQuad(
		t.point(-hx, -hy, -hz), t.point(-hx, -hy, hz),
		t.point(-hx, hy, hz), t.point(-hx, hy, -hz),
		t.normal(-1, 0, 0), 0, 0, uZ, uY,
	)
	// +Y face
	m.addQuad(
		t.point(-hx, hy, hz), t.point(hx, hy, hz),
		t.point(hx, hy, -hz), t.point(-hx, hy, -hz),
		t.normal(0, 1, 0), 0, 0, uX, uZ,
	)
	// -Y face
	m.addQuad(
		t.point(-hx, -hy, -hz), t.point(hx, -hy, -hz),
		t.point(hx, -hy, hz), t.point(-hx, -hy, hz),
		t.normal(0, -1, 0), 0, 0, uX, uZ,
	)
}

// addBeam creates a rectangular strut connecting p0 to p1 with cross-section w x h.
func (m *mzphgSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	invL := 1.0 / length
	fwd := [3]float64{dx * invL, dy * invL, dz * invL}

	ref := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	// right = normalize(ref x fwd)
	rx := ref[1]*fwd[2] - ref[2]*fwd[1]
	ry := ref[2]*fwd[0] - ref[0]*fwd[2]
	rz := ref[0]*fwd[1] - ref[1]*fwd[0]
	rLen := math.Sqrt(rx*rx + ry*ry + rz*rz)
	if rLen < 1e-12 {
		return
	}
	right := [3]float64{rx / rLen, ry / rLen, rz / rLen}
	// up = fwd x right
	up := [3]float64{
		fwd[1]*right[2] - fwd[2]*right[1],
		fwd[2]*right[0] - fwd[0]*right[2],
		fwd[0]*right[1] - fwd[1]*right[0],
	}
	mid := [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5}
	t := mzphgTransform{pos: mid, right: right, up: up, fwd: fwd}
	m.addBox(t, w, h, length)
}

func (m *mzphgSubmesh) addCylinder(t mzphgTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	slope := (rBot - rTop) / height
	nLen := math.Sqrt(1.0 + slope*slope)
	ny := slope / nLen
	nr := 1.0 / nLen

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := t.normal(ca*nr, ny, sa*nr)
		m.addVertex(t.point(ca*rBot, -hy, sa*rBot), n, float32(u), 0)
		m.addVertex(t.point(ca*rTop, hy, sa*rTop), n, float32(u), float32(height))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i1, i3, i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		nTop := t.normal(0, 1, 0)
		center := m.addVertex(t.point(0, hy, 0), nTop, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rTop, hy, sa*rTop), nTop, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capBot && rBot > 1e-6 {
		nBot := t.normal(0, -1, 0)
		center := m.addVertex(t.point(0, -hy, 0), nBot, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rBot, -hy, sa*rBot), nBot, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (m *mzphgSubmesh) addDome(t mzphgTransform, radius, height float64, rings, segs int) {
	if radius <= 1e-6 || height <= 1e-6 {
		return
	}
	if rings < 3 {
		rings = 3
	}
	if segs < 6 {
		segs = 6
	}
	for r := 0; r < rings; r++ {
		phi0 := (float64(r) / float64(rings)) * (math.Pi * 0.5)
		phi1 := (float64(r+1) / float64(rings)) * (math.Pi * 0.5)
		r0, y0 := radius*math.Cos(phi0), height*math.Sin(phi0)
		r1, y1 := radius*math.Cos(phi1), height*math.Sin(phi1)
		for s := 0; s < segs; s++ {
			th0 := (float64(s) / float64(segs)) * 2.0 * math.Pi
			th1 := (float64(s+1) / float64(segs)) * 2.0 * math.Pi
			p00 := t.point(r0*math.Cos(th0), y0, r0*math.Sin(th0))
			p10 := t.point(r0*math.Cos(th1), y0, r0*math.Sin(th1))
			p11 := t.point(r1*math.Cos(th1), y1, r1*math.Sin(th1))
			p01 := t.point(r1*math.Cos(th0), y1, r1*math.Sin(th0))
			if r == rings-1 {
				m.addTriAuto(p00, p01, p10, float32(s)/float32(segs), float32(r)/float32(rings), float32(s)/float32(segs), 1, float32(s+1)/float32(segs), float32(r)/float32(rings))
			} else {
				m.addQuadAuto(p00, p01, p11, p10, float32(s)/float32(segs), float32(r)/float32(rings), float32(s+1)/float32(segs), float32(r+1)/float32(rings))
			}
		}
	}
}

// addExtrudedProfileShell extrudes a 2D open arch profile (ordered from -X base over the top to +X base)
// along Z from z0 to z1 with wall thickness `thick`, producing a closed solid shell.
func (m *mzphgSubmesh) addExtrudedProfileShell(pts [][2]float64, z0, z1, thick float64, capEnds bool) {
	n := len(pts)
	if n < 2 || z1 <= z0+1e-6 || thick <= 1e-6 {
		return
	}
	// Compute outward normals in XY plane for each profile point.
	// Profile runs from (-X, y0) up over (0, H) down to (+X, y0), so tangent is (+dx, +dy)
	// and outward normal is (-dy, +dx) normalized.
	outer := make([][2]float64, n)
	inner := make([][2]float64, n)
	for i := 0; i < n; i++ {
		var tx, ty float64
		if i == 0 {
			tx, ty = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1]
		} else if i == n-1 {
			tx, ty = pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1]
		} else {
			tx, ty = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1]
		}
		nx, ny := -ty, tx
		l := math.Sqrt(nx*nx + ny*ny)
		if l < 1e-12 {
			nx, ny = 0, 1
		} else {
			nx /= l
			ny /= l
		}
		outer[i] = [2]float64{pts[i][0] + nx*thick*0.5, pts[i][1] + ny*thick*0.5}
		inner[i] = [2]float64{pts[i][0] - nx*thick*0.5, pts[i][1] - ny*thick*0.5}
	}

	uZ := float32(z1 - z0)
	for i := 0; i < n-1; i++ {
		v0, v1 := float32(i), float32(i+1)
		// Outer face (outward normal)
		po0 := math3d.Vec3{X: float32(outer[i][0]), Y: float32(outer[i][1]), Z: float32(z0)}
		po1 := math3d.Vec3{X: float32(outer[i][0]), Y: float32(outer[i][1]), Z: float32(z1)}
		po2 := math3d.Vec3{X: float32(outer[i+1][0]), Y: float32(outer[i+1][1]), Z: float32(z1)}
		po3 := math3d.Vec3{X: float32(outer[i+1][0]), Y: float32(outer[i+1][1]), Z: float32(z0)}
		m.addQuadAuto(po0, po1, po2, po3, 0, v0, uZ, v1)

		// Inner face (inward normal, reversed winding)
		pi0 := math3d.Vec3{X: float32(inner[i][0]), Y: float32(inner[i][1]), Z: float32(z0)}
		pi1 := math3d.Vec3{X: float32(inner[i+1][0]), Y: float32(inner[i+1][1]), Z: float32(z0)}
		pi2 := math3d.Vec3{X: float32(inner[i+1][0]), Y: float32(inner[i+1][1]), Z: float32(z1)}
		pi3 := math3d.Vec3{X: float32(inner[i][0]), Y: float32(inner[i][1]), Z: float32(z1)}
		m.addQuadAuto(pi0, pi1, pi2, pi3, 0, v0, uZ, v1)

		if capEnds {
			// +Z front rim
			m.addQuadAuto(po1, pi3, pi2, po2, 0, v0, float32(thick), v1)
			// -Z rear rim
			m.addQuadAuto(po0, po3, pi1, pi0, 0, v0, float32(thick), v1)
		}
	}

	// Base caps at start (i=0) and end (i=n-1)
	b0o0 := math3d.Vec3{X: float32(outer[0][0]), Y: float32(outer[0][1]), Z: float32(z0)}
	b0o1 := math3d.Vec3{X: float32(outer[0][0]), Y: float32(outer[0][1]), Z: float32(z1)}
	b0i1 := math3d.Vec3{X: float32(inner[0][0]), Y: float32(inner[0][1]), Z: float32(z1)}
	b0i0 := math3d.Vec3{X: float32(inner[0][0]), Y: float32(inner[0][1]), Z: float32(z0)}
	m.addQuadAuto(b0o0, b0i0, b0i1, b0o1, 0, 0, float32(thick), uZ)

	b1o0 := math3d.Vec3{X: float32(outer[n-1][0]), Y: float32(outer[n-1][1]), Z: float32(z0)}
	b1o1 := math3d.Vec3{X: float32(outer[n-1][0]), Y: float32(outer[n-1][1]), Z: float32(z1)}
	b1i1 := math3d.Vec3{X: float32(inner[n-1][0]), Y: float32(inner[n-1][1]), Z: float32(z1)}
	b1i0 := math3d.Vec3{X: float32(inner[n-1][0]), Y: float32(inner[n-1][1]), Z: float32(z0)}
	m.addQuadAuto(b1o0, b1o1, b1i1, b1i0, 0, 0, float32(thick), uZ)
}

// -----------------------------------------------------------------------------
// Shared hangar infrastructure (apron, mooring rails, beacons, catwalks, lights)
// -----------------------------------------------------------------------------

func mzphgAddConcreteApronAndRails(b *mzphgBuckets, w, d, slabH, apronExtFront, apronExtBack, sideMargin float64) {
	totalW := w + sideMargin*2.0
	zMin := -d*0.5 - apronExtBack
	zMax := d*0.5 + apronExtFront
	totalD := zMax - zMin
	zCenter := (zMin + zMax) * 0.5

	// Main concrete runway apron slab resting strictly at y = 0.
	b.concrete.addBox(mzphgTranslate(0, slabH*0.5, zCenter), totalW, slabH, totalD)

	// Perimeter expansion joint curb edging along left/right apron edges.
	curbW := 0.55
	curbH := 0.14
	for _, sx := range []float64{-1, 1} {
		b.concrete.addBox(mzphgTranslate(sx*(totalW*0.5-curbW*0.5), slabH+curbH*0.5, zCenter), curbW, curbH, totalD)
	}

	// Twin steel mooring rail tracks running through the hangar and onto the front/rear apron.
	railSpan := math.Min(w*0.24, 9.0)
	railH := 0.16
	railW := 0.14
	railLen := totalD - 2.4
	for _, sx := range []float64{-1, 1} {
		rx := sx * railSpan
		// Steel I-rail channel
		b.steel.addBox(mzphgTranslate(rx, slabH+railH*0.5, zCenter), railW, railH, railLen)
		// Concrete sleeper flange beside rail
		b.concrete.addBox(mzphgTranslate(rx, slabH+0.04, zCenter), railW*3.2, 0.08, railLen)
		// Front and rear steel bumper stops
		for _, bz := range []float64{zMin + 1.3, zMax - 1.3} {
			b.trim.addBox(mzphgTranslate(rx, slabH+0.42, bz), 0.58, 0.62, 0.52)
		}
	}

	// Cross-ties / mooring anchor plates along the central docking runway.
	tieStep := 4.5
	tieCount := int(railLen / tieStep)
	if tieCount < 4 {
		tieCount = 4
	}
	for i := 0; i <= tieCount; i++ {
		z := (zMin + 1.5) + float64(i)*((railLen-0.6)/float64(tieCount))
		b.steel.addBox(mzphgTranslate(0, slabH+0.03, z), railSpan*2.0+0.6, 0.06, 0.24)
		// Centerline taxiway marker plate
		if i%2 == 0 {
			b.trim.addBox(mzphgTranslate(0, slabH+0.045, z), 0.36, 0.04, 1.4)
		}
	}
}

func mzphgAddAviationBeacon(b *mzphgBuckets, x, y, z float64, lit bool) {
	// Steel mast pedestal & flange
	b.steel.addCylinder(mzphgTranslate(x, y+0.12, z), 0.32, 0.24, 0.24, 10, true, true)
	b.steel.addCylinder(mzphgTranslate(x, y+0.65, z), 0.10, 0.08, 0.90, 8, true, true)
	// Protective metal cage collar
	b.trim.addCylinder(mzphgTranslate(x, y+1.16, z), 0.26, 0.26, 0.10, 10, true, true)
	// Red glass dome beacon lens
	b.beacon.addDome(mzphgTranslate(x, y+1.21, z), 0.22, 0.34, 5, 10)
	if lit {
		// Inner glowing filament pillar for extra visibility
		b.beacon.addCylinder(mzphgTranslate(x, y+1.34, z), 0.12, 0.06, 0.22, 8, true, true)
	}
}

func mzphgAddInteriorFloodlight(b *mzphgBuckets, x, y, z float64, lit bool) {
	// Ceiling suspension stem + reflector hood
	b.steel.addCylinder(mzphgTranslate(x, y+0.42, z), 0.06, 0.06, 0.72, 8, true, true)
	b.steel.addCylinder(mzphgTranslate(x, y+0.08, z), 0.52, 0.24, 0.26, 10, true, true)
	// Warm luminous diffuser lens on underside
	b.floodlight.addCylinder(mzphgTranslate(x, y-0.06, z), 0.44, 0.44, 0.10, 10, true, true)
	if lit {
		b.floodlight.addDome(mzphgTranslate(x, y-0.11, z).then(mzphgRotX(math.Pi)), 0.38, 0.16, 4, 10)
	}
}

func mzphgAddRailing(b *mzphgBuckets, x0, z0, x1, z1, baseY, railH float64, postMesh, railMesh *mzphgSubmesh) {
	dx, dz := x1-x0, z1-z0
	length := math.Sqrt(dx*dx + dz*dz)
	if length < 0.25 {
		return
	}
	// Top and mid rails
	railMesh.addBeam([3]float64{x0, baseY + railH, z0}, [3]float64{x1, baseY + railH, z1}, 0.07, 0.07)
	railMesh.addBeam([3]float64{x0, baseY + railH*0.52, z0}, [3]float64{x1, baseY + railH*0.52, z1}, 0.05, 0.05)

	posts := int(math.Ceil(length / 3.2))
	if posts < 2 {
		posts = 2
	}
	for i := 0; i <= posts; i++ {
		f := float64(i) / float64(posts)
		px := x0 + dx*f
		pz := z0 + dz*f
		postMesh.addBox(mzphgTranslate(px, baseY+railH*0.5, pz), 0.08, railH, 0.08)
	}
}

func mzphgAddInteriorCatwalks(b *mzphgBuckets, innerHalfW, d, deckY, deckW float64, isSteampunk bool) {
	zLen := d * 0.88
	railMesh := b.steel
	if isSteampunk {
		railMesh = b.trim
	}
	for _, sx := range []float64{-1, 1} {
		cx := sx * (innerHalfW - deckW*0.5)
		// Grated steel walkway deck
		b.steel.addBox(mzphgTranslate(cx, deckY, 0), deckW, 0.22, zLen)
		// Support brackets into outer wall
		brackets := int(math.Max(4, math.Round(zLen/6.5)))
		for i := 0; i <= brackets; i++ {
			z := -zLen*0.5 + float64(i)*(zLen/float64(brackets))
			wallX := sx * (innerHalfW + 0.15)
			edgeX := sx * (innerHalfW - deckW + 0.1)
			b.steel.addBeam([3]float64{wallX, deckY - 1.4, z}, [3]float64{edgeX, deckY - 0.1, z}, 0.18, 0.18)
		}
		// Inner edge safety railing
		railX := sx * (innerHalfW - deckW + 0.08)
		mzphgAddRailing(b, railX, -zLen*0.5, railX, zLen*0.5, deckY+0.11, 1.15, b.steel, railMesh)
	}
}

// -----------------------------------------------------------------------------
// Style 1: airdock (Akron / Moffett-style Semi-Parabolic Dirigible Airdock)
// -----------------------------------------------------------------------------

func mzphgAirdockProfile(halfW, baseY, archH float64, segs int) [][2]float64 {
	pts := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		// Angle runs from Pi (-X base) to 0 (+X base)
		ang := math.Pi * (1.0 - float64(i)/float64(segs))
		x := halfW * math.Cos(ang)
		s := math.Sin(ang)
		if s < 0 {
			s = 0
		}
		// Iconic semi-parabolic Akron/Moffett aerodynamic arch curve
		y := baseY + archH*math.Pow(s, 0.86)
		pts[i] = [2]float64{x, y}
	}
	return pts
}

func mzphgAddClamshellDoorLeaf(
	b *mzphgBuckets,
	halfW, baseY, archH, endZ, domeDepth float64,
	side float64, // -1 for left leaf, +1 for right leaf
	openAngle float64, // radians rotated outward around vertical pivot at (0, *, endZ)
	frontSign float64, // +1 for front (+Z), -1 for rear (-Z)
	lit bool,
) {
	// Pivot at (0, 0, endZ); when openAngle = 0 the two leaves meet seamlessly at X = 0.
	// Left leaf (side = -1) swings counter-clockwise when viewed from above (negative or positive Y rot depending on frontSign).
	rotY := -side * frontSign * openAngle
	pivot := mzphgTranslate(0, 0, endZ).then(mzphgRotY(rotY))

	const latSteps = 12
	const lonSteps = 7
	thick := 0.42

	// Sample a 2D grid on the curved spherical/parabolic orange-peel quadrant.
	// lat u in [0..1] from base (y=baseY) to crown (y=baseY+archH).
	// lon v in [0..1] from center seam (phi=0) to side flank (phi=Pi/2).
	pointAt := func(u, v, radialOffset float64) [3]float64 {
		theta := u * (math.Pi * 0.5)
		ct := math.Cos(theta)
		st := math.Sin(theta)
		phi := v * (math.Pi * 0.5)
		rx := (halfW + radialOffset) * ct
		rz := (domeDepth + radialOffset) * ct
		x := side * rx * math.Sin(phi)
		z := frontSign * rz * math.Cos(phi)
		y := baseY + (archH+radialOffset)*math.Pow(st, 0.86)
		return [3]float64{x, y, z}
	}

	for iu := 0; iu < latSteps; iu++ {
		u0 := float64(iu) / float64(latSteps)
		u1 := float64(iu+1) / float64(latSteps)
		for iv := 0; iv < lonSteps; iv++ {
			v0 := float64(iv) / float64(lonSteps)
			v1 := float64(iv+1) / float64(lonSteps)

			// Outer shell quad
			po00 := pivot.point(mzphgUnpack(pointAt(u0, v0, thick*0.5)))
			po10 := pivot.point(mzphgUnpack(pointAt(u0, v1, thick*0.5)))
			po11 := pivot.point(mzphgUnpack(pointAt(u1, v1, thick*0.5)))
			po01 := pivot.point(mzphgUnpack(pointAt(u1, v0, thick*0.5)))

			// Inner shell quad
			pi00 := pivot.point(mzphgUnpack(pointAt(u0, v0, -thick*0.5)))
			pi10 := pivot.point(mzphgUnpack(pointAt(u0, v1, -thick*0.5)))
			pi11 := pivot.point(mzphgUnpack(pointAt(u1, v1, -thick*0.5)))
			pi01 := pivot.point(mzphgUnpack(pointAt(u1, v0, -thick*0.5)))

			// Ensure outward winding based on side*frontSign
			if side*frontSign > 0 {
				b.door.addQuadAuto(po00, po10, po11, po01, float32(v0*6), float32(u0*6), float32(v1*6), float32(u1*6))
				b.door.addQuadAuto(pi00, pi01, pi11, pi10, float32(v0*6), float32(u0*6), float32(v1*6), float32(u1*6))
			} else {
				b.door.addQuadAuto(po00, po01, po11, po10, float32(v0*6), float32(u0*6), float32(v1*6), float32(u1*6))
				b.door.addQuadAuto(pi00, pi10, pi11, pi01, float32(v0*6), float32(u0*6), float32(v1*6), float32(u1*6))
			}

			// Edge thickness closure along center meeting seam (iv == 0)
			if iv == 0 {
				if side*frontSign > 0 {
					b.steel.addQuadAuto(po00, po01, pi01, pi00, 0, float32(u0), 1, float32(u1))
				} else {
					b.steel.addQuadAuto(po00, pi00, pi01, po01, 0, float32(u0), 1, float32(u1))
				}
			}
		}
	}

	// External steel stiffening ribs along the clamshell leaf meridians
	for _, vRib := range []float64{0.05, 0.35, 0.68, 0.96} {
		for iu := 0; iu < latSteps; iu++ {
			u0 := float64(iu) / float64(latSteps)
			u1 := float64(iu+1) / float64(latSteps)
			p0 := pivot.point3(mzphgUnpack(pointAt(u0, vRib, thick*0.5+0.14)))
			p1 := pivot.point3(mzphgUnpack(pointAt(u1, vRib, thick*0.5+0.14)))
			b.steel.addBeam(p0, p1, 0.24, 0.28)
		}
	}

	// Horizontal steel belt girders across the leaf
	for _, uBelt := range []float64{0.08, 0.36, 0.64} {
		for iv := 0; iv < lonSteps; iv++ {
			v0 := float64(iv) / float64(lonSteps)
			v1 := float64(iv+1) / float64(lonSteps)
			p0 := pivot.point3(mzphgUnpack(pointAt(uBelt, v0, thick*0.5+0.12)))
			p1 := pivot.point3(mzphgUnpack(pointAt(uBelt, v1, thick*0.5+0.12)))
			b.steel.addBeam(p0, p1, 0.20, 0.22)
		}
	}

	// Wheeled bogie trucks riding along the bottom curved steel track
	for _, vTruck := range []float64{0.18, 0.52, 0.84} {
		bp := pivot.point3(mzphgUnpack(pointAt(0.0, vTruck, 0.0)))
		b.trim.addBox(mzphgTranslate(bp[0], baseY+0.42, bp[2]), 0.85, 0.65, 0.85)
		b.steel.addCylinder(mzphgTranslate(bp[0], baseY+0.20, bp[2]).then(mzphgRotZ(math.Pi*0.5)), 0.24, 0.24, 0.95, 10, true, true)
	}

	// Doorway clearance warning beacon on leading lower edge
	if frontSign > 0 {
		lead := pivot.point3(mzphgUnpack(pointAt(0.12, 0.02, thick*0.5+0.22)))
		b.beacon.addBox(mzphgTranslate(lead[0], lead[1], lead[2]), 0.28, 0.42, 0.28)
		if lit {
			b.trim.addBox(mzphgTranslate(lead[0], lead[1]-0.28, lead[2]), 0.34, 0.14, 0.34)
		}
	}
}

func mzphgUnpack(p [3]float64) (float64, float64, float64) {
	return p[0], p[1], p[2]
}

func mzphgBuildAirdock(b *mzphgBuckets, opts mzphgOptions, rng *mzphgRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	slabH := 0.38
	archH := h - slabH
	halfW := w * 0.5
	domeDepth := math.Min(halfW*0.62, d*0.20)
	barrelD := d - domeDepth*2.0
	if barrelD < d*0.45 {
		barrelD = d * 0.45
		domeDepth = (d - barrelD) * 0.5
	}
	zStart := -barrelD * 0.5
	zEnd := barrelD * 0.5

	// Concrete apron extending forward for airship rollout and mooring rails.
	apronFront := math.Max(14.0, domeDepth+8.0)
	apronBack := math.Max(8.0, domeDepth+4.0)
	mzphgAddConcreteApronAndRails(b, w, barrelD, slabH, apronFront, apronBack, 5.0)

	// Main semi-parabolic corrugated barrel vault shell.
	const archSegs = 28
	shellThick := 0.52
	profile := mzphgAirdockProfile(halfW, slabH, archH, archSegs)
	b.cladding.addExtrudedProfileShell(profile, zStart, zEnd, shellThick, true)

	// Longitudinal standing-seam corrugation ribs running down the barrel exterior.
	for i := 2; i < archSegs-1; i += 2 {
		px, py := profile[i][0], profile[i][1]
		// Push slightly outside the cladding skin
		dx, dy := px, py-slabH
		l := math.Sqrt(dx*dx + dy*dy)
		if l > 1e-6 {
			ox := px + (dx/l)*(shellThick*0.5+0.08)
			oy := py + (dy/l)*(shellThick*0.5+0.08)
			b.cladding.addBeam([3]float64{ox, oy, zStart}, [3]float64{ox, oy, zEnd}, 0.16, 0.18)
		}
	}

	// External riveted steel parabolic arch truss ribs + sloped flank buttresses.
	nRibs := int(math.Max(5, math.Round(barrelD/8.5))) + 1
	ribOffset := shellThick*0.5 + 0.55
	outerProfile := mzphgAirdockProfile(halfW+ribOffset, slabH, archH+ribOffset*0.85, archSegs)
	innerRibProfile := mzphgAirdockProfile(halfW+shellThick*0.5+0.08, slabH, archH+shellThick*0.5+0.05, archSegs)

	for r := 0; r < nRibs; r++ {
		z := zStart + float64(r)*(barrelD/float64(nRibs-1))
		for i := 0; i < archSegs; i++ {
			p0Out := [3]float64{outerProfile[i][0], outerProfile[i][1], z}
			p1Out := [3]float64{outerProfile[i+1][0], outerProfile[i+1][1], z}
			p0In := [3]float64{innerRibProfile[i][0], innerRibProfile[i][1], z}
			p1In := [3]float64{innerRibProfile[i+1][0], innerRibProfile[i+1][1], z}
			// Outer & inner chords of the external arch truss
			b.steel.addBeam(p0Out, p1Out, 0.36, 0.42)
			b.steel.addBeam(p0In, p1In, 0.28, 0.32)
			// Diagonal web bracing
			b.steel.addBeam(p0In, p1Out, 0.16, 0.16)
			if i%2 == 0 {
				b.steel.addBeam(p0Out, p1In, 0.14, 0.14)
			}
		}
		// Massive concrete-and-steel external buttress footings at both flanks
		for _, sx := range []float64{-1, 1} {
			bx := sx * (halfW + 1.45)
			b.concrete.addBox(mzphgTranslate(bx, slabH+1.25, z), 2.2, 2.5, 1.35)
			b.steel.addBeam(
				[3]float64{sx * (halfW + 2.15), slabH + 0.4, z},
				[3]float64{sx * (halfW + 0.35), slabH + archH*0.24, z},
				0.55, 0.55,
			)
		}
	}

	// Side workshop annexes tucked along lower flanks between buttresses.
	annexW := 2.4
	annexH := math.Min(4.2, archH*0.20)
	annexD := barrelD * 0.72
	for _, sx := range []float64{-1, 1} {
		ax := sx * (halfW + annexW*0.5 + 0.25)
		b.cladding.addBox(mzphgTranslate(ax, slabH+annexH*0.5, 0), annexW, annexH, annexD)
		b.steel.addBox(mzphgTranslate(ax, slabH+annexH+0.12, 0), annexW+0.25, 0.22, annexD+0.3)
		// Workshop windows
		winCount := int(math.Max(4, math.Round(annexD/5.0)))
		for i := 0; i < winCount; i++ {
			wz := -annexD*0.44 + float64(i)*(annexD*0.88/float64(winCount-1))
			b.glazing.addBox(mzphgTranslate(sx*(halfW+annexW+0.28), slabH+annexH*0.58, wz), 0.12, annexH*0.42, 2.4)
		}
	}

	// Longitudinal clerestory skylight glazing bands along both upper-middle shoulders.
	for _, bandIdx := range []int{6, 8, 10} {
		for _, sideIdx := range []int{bandIdx, archSegs - bandIdx} {
			p0 := profile[sideIdx]
			p1 := profile[sideIdx-1]
			if sideIdx == bandIdx {
				p1 = profile[sideIdx+1]
			}
			mx, my := (p0[0]+p1[0])*0.5, (p0[1]+p1[1])*0.5
			dx, dy := mx, my-slabH
			l := math.Sqrt(dx*dx + dy*dy)
			if l < 1e-6 {
				continue
			}
			// Position glazing band proud of the cladding skin
			gx := mx + (dx/l)*(shellThick*0.5+0.06)
			gy := my + (dy/l)*(shellThick*0.5+0.06)
			segLen := math.Hypot(p1[0]-p0[0], p1[1]-p0[1]) * 0.78
			ang := math.Atan2(p1[1]-p0[1], p1[0]-p0[0])
			t := mzphgTranslate(gx, gy, 0).then(mzphgRotZ(ang))
			b.glazing.addBox(t, segLen, 0.16, barrelD*0.86)
			// Frame mullions along skylight band
			mullions := int(math.Max(6, math.Round(barrelD/5.5)))
			for m := 0; m <= mullions; m++ {
				mz := -barrelD*0.43 + float64(m)*(barrelD*0.86/float64(mullions))
				tm := mzphgTranslate(gx, gy, mz).then(mzphgRotZ(ang))
				b.steel.addBox(tm, segLen+0.12, 0.24, 0.16)
			}
		}
	}

	// Curved semicircular ground rails for the orange-peel clamshell doors at both ends.
	for _, endSign := range []float64{1, -1} {
		endZ := endSign * (barrelD * 0.5)
		const trackSegs = 24
		for i := 0; i < trackSegs; i++ {
			a0 := -math.Pi*0.55 + float64(i)*(math.Pi*1.10/float64(trackSegs))
			a1 := -math.Pi*0.55 + float64(i+1)*(math.Pi*1.10/float64(trackSegs))
			p0 := [3]float64{halfW * math.Sin(a0), slabH + 0.10, endZ + endSign*domeDepth*math.Cos(a0)}
			p1 := [3]float64{halfW * math.Sin(a1), slabH + 0.10, endZ + endSign*domeDepth*math.Cos(a1)}
			b.steel.addBeam(p0, p1, 0.42, 0.18)
		}
		// Crown steel pivot pin housing
		b.trim.addCylinder(mzphgTranslate(0, slabH+archH+0.45, endZ), 0.72, 0.52, 1.1, 12, true, true)
	}

	// Front (+Z) clamshell doors open dynamically with -open (0..1 -> 0..86 degrees).
	frontOpenRad := opts.Open * (86.0 * math.Pi / 180.0)
	mzphgAddClamshellDoorLeaf(b, halfW, slabH, archH, zEnd, domeDepth, -1, frontOpenRad, 1, opts.Lit)
	mzphgAddClamshellDoorLeaf(b, halfW, slabH, archH, zEnd, domeDepth, +1, frontOpenRad, 1, opts.Lit)

	// Rear (-Z) clamshell doors closed (or subtly cracked on high open) to frame the monumental silhouette.
	rearOpenRad := opts.Open * (18.0 * math.Pi / 180.0)
	mzphgAddClamshellDoorLeaf(b, halfW, slabH, archH, zStart, domeDepth, -1, rearOpenRad, -1, false)
	mzphgAddClamshellDoorLeaf(b, halfW, slabH, archH, zStart, domeDepth, +1, rearOpenRad, -1, false)

	// Rooftop ridge inspection catwalk, anemometer mast & red aviation warning beacons.
	ridgeY := slabH + archH + ribOffset*0.85 + 0.25
	b.steel.addBox(mzphgTranslate(0, ridgeY, 0), 1.5, 0.18, barrelD*0.92)
	mzphgAddRailing(b, -0.70, -barrelD*0.46, -0.70, barrelD*0.46, ridgeY+0.09, 1.05, b.steel, b.steel)
	mzphgAddRailing(b, 0.70, -barrelD*0.46, 0.70, barrelD*0.46, ridgeY+0.09, 1.05, b.steel, b.steel)

	nBeacons := int(math.Max(3, math.Round(barrelD/18.0)))
	for i := 0; i < nBeacons; i++ {
		bz := -barrelD*0.42 + float64(i)*(barrelD*0.84/float64(nBeacons-1))
		mzphgAddAviationBeacon(b, 0, ridgeY+0.08, bz, opts.Lit)
	}

	// Interior side catwalks & overhead hangar bay floodlights.
	mzphgAddInteriorCatwalks(b, halfW*0.86, barrelD, slabH+archH*0.32, 1.85, false)
	nLights := int(math.Max(4, math.Round(barrelD/12.0)))
	for i := 0; i < nLights; i++ {
		lz := -barrelD*0.40 + float64(i)*(barrelD*0.80/float64(nLights-1))
		jitter := rng.rangeF(-0.15, 0.15)
		mzphgAddInteriorFloodlight(b, -halfW*0.32, slabH+archH*0.80, lz+jitter, opts.Lit)
		mzphgAddInteriorFloodlight(b, halfW*0.32, slabH+archH*0.80, lz-jitter, opts.Lit)
	}
}

// -----------------------------------------------------------------------------
// Style 2: barn (Classic 1910s-1930s Pitched-Gambrel Steel-Truss Zeppelin Shed)
// -----------------------------------------------------------------------------

func mzphgBarnProfile(halfW, baseY, wallH, midH, ridgeH float64) [][2]float64 {
	// Gambrel profile from -X base -> -X eave -> -X knuckle -> crown -> +X knuckle -> +X eave -> +X base.
	knuckleX := halfW * 0.56
	return [][2]float64{
		{-halfW, baseY},
		{-halfW, baseY + wallH},
		{-knuckleX, baseY + midH},
		{0, baseY + ridgeH},
		{knuckleX, baseY + midH},
		{halfW, baseY + wallH},
		{halfW, baseY},
	}
}

func mzphgBuildBarn(b *mzphgBuckets, opts mzphgOptions, rng *mzphgRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	slabH := 0.40
	bodyH := h - slabH
	halfW := w * 0.5

	// Monitor clerestory occupies the top 10% of overall height.
	monitorH := math.Max(1.8, bodyH*0.11)
	ridgeH := bodyH - monitorH
	wallH := ridgeH * 0.64
	midH := ridgeH * 0.87

	// Wide apron to accommodate outboard rolling hangar door tracks.
	outboardExt := halfW * 0.96
	mzphgAddConcreteApronAndRails(b, w, d, slabH, math.Max(14.0, d*0.20), 6.0, outboardExt*0.55)

	// Main gambrel corrugated steel shell.
	profile := mzphgBarnProfile(halfW, slabH, wallH, midH, ridgeH)
	shellThick := 0.46
	b.cladding.addExtrudedProfileShell(profile, -d*0.5, d*0.5, shellThick, true)

	// Exposed external steel truss columns, gambrel rafters, and side X-bracing bays.
	nBays := int(math.Max(5, math.Round(d/9.0)))
	bayD := d / float64(nBays)
	for i := 0; i <= nBays; i++ {
		z := -d*0.5 + float64(i)*bayD
		for j := 0; j < len(profile)-1; j++ {
			p0 := [3]float64{profile[j][0], profile[j][1], z}
			p1 := [3]float64{profile[j+1][0], profile[j+1][1], z}
			// Push vertical/sloped external ribs slightly outside cladding
			signX0 := 0.0
			if p0[0] < -1e-3 {
				signX0 = -1
			} else if p0[0] > 1e-3 {
				signX0 = 1
			}
			signX1 := 0.0
			if p1[0] < -1e-3 {
				signX1 = -1
			} else if p1[0] > 1e-3 {
				signX1 = 1
			}
			q0 := [3]float64{p0[0] + signX0*0.42, p0[1] + 0.20, z}
			q1 := [3]float64{p1[0] + signX1*0.42, p1[1] + 0.20, z}
			b.steel.addBeam(q0, q1, 0.44, 0.48)
		}
		// Concrete foundation plinths under each side column
		for _, sx := range []float64{-1, 1} {
			b.concrete.addBox(mzphgTranslate(sx*(halfW+0.55), slabH+0.75, z), 1.4, 1.5, 1.2)
		}
		// Side-wall X-bracing & clerestory industrial windows between columns
		if i < nBays {
			zMid := z + bayD*0.5
			zNext := z + bayD
			for _, sx := range []float64{-1, 1} {
				wx := sx * (halfW + 0.36)
				// Lower wall X-brace
				b.steel.addBeam([3]float64{wx, slabH + 0.4, z}, [3]float64{wx, slabH + wallH*0.46, zNext}, 0.16, 0.16)
				b.steel.addBeam([3]float64{wx, slabH + wallH*0.46, z}, [3]float64{wx, slabH + 0.4, zNext}, 0.16, 0.16)
				// Upper wall industrial multi-pane glazing band
				winY := slabH + wallH*0.72
				winH := wallH * 0.34
				b.glazing.addBox(mzphgTranslate(sx*(halfW+0.26), winY, zMid), 0.14, winH, bayD*0.76)
				// Horizontal steel transom bar
				b.steel.addBox(mzphgTranslate(sx*(halfW+0.32), winY, zMid), 0.18, 0.16, bayD*0.80)
			}
		}
	}

	// Longitudinal steel roof purlins.
	for _, pIdx := range []int{1, 2, 4, 5} {
		px, py := profile[pIdx][0], profile[pIdx][1]
		b.steel.addBeam([3]float64{px, py + 0.36, -d * 0.5}, [3]float64{px, py + 0.36, d * 0.5}, 0.34, 0.34)
	}

	// Full-length raised clerestory monitor skylight along the roof ridge.
	monW := math.Max(3.6, w*0.16)
	monD := d * 0.90
	monBaseY := slabH + ridgeH - 0.15
	// Monitor glazing sidewalls
	for _, sx := range []float64{-1, 1} {
		b.glazing.addBox(mzphgTranslate(sx*(monW*0.5-0.08), monBaseY+monitorH*0.45, 0), 0.16, monitorH*0.75, monD)
		// Vertical steel mullions along monitor
		for i := 0; i <= nBays; i++ {
			mz := -monD*0.5 + float64(i)*(monD/float64(nBays))
			b.steel.addBox(mzphgTranslate(sx*(monW*0.5), monBaseY+monitorH*0.45, mz), 0.22, monitorH*0.85, 0.22)
		}
	}
	// Monitor pitched roof cap
	b.cladding.addBox(mzphgTranslate(0, monBaseY+monitorH*0.92, 0), monW+0.9, 0.32, monD+0.8)
	// Monitor end gables
	for _, sz := range []float64{-1, 1} {
		b.cladding.addBox(mzphgTranslate(0, monBaseY+monitorH*0.48, sz*(monD*0.5)), monW, monitorH*0.88, 0.24)
	}

	// Rear (-Z) solid corrugated gable end wall with high arched/rectangular bay windows.
	rearZ := -d * 0.5
	b.cladding.addBox(mzphgTranslate(0, slabH+wallH*0.5, rearZ), w-0.3, wallH, 0.42)
	// Upper gable fill under gambrel roof
	b.cladding.addBox(mzphgTranslate(0, slabH+wallH+(midH-wallH)*0.5, rearZ), w*0.78, midH-wallH, 0.42)
	b.cladding.addBox(mzphgTranslate(0, slabH+midH+(ridgeH-midH)*0.48, rearZ), w*0.46, ridgeH-midH, 0.42)
	// Rear high glazing window band
	b.glazing.addBox(mzphgTranslate(0, slabH+wallH*0.74, rearZ-0.22), w*0.64, wallH*0.24, 0.14)
	// Rear vertical structural columns
	for _, fx := range []float64{-0.32, 0.0, 0.32} {
		b.steel.addBox(mzphgTranslate(fx*w, slabH+wallH*0.5, rearZ-0.28), 0.44, wallH, 0.44)
	}

	// Front (+Z) upper gable apron above the sliding hangar door header.
	frontZ := d * 0.5
	doorH := wallH * 0.96
	b.cladding.addBox(mzphgTranslate(0, slabH+wallH+(midH-wallH)*0.5, frontZ), w*0.78, midH-wallH, 0.46)
	b.cladding.addBox(mzphgTranslate(0, slabH+midH+(ridgeH-midH)*0.48, frontZ), w*0.46, ridgeH-midH, 0.46)
	// Heavy steel front portal header box girder spanning the full width plus outboard tracks
	trackTotalW := w + outboardExt*2.0
	b.steel.addBox(mzphgTranslate(0, slabH+doorH+0.65, frontZ+0.72), trackTotalW, 1.15, 1.25)
	// Outboard A-frame steel guide towers supporting the cantilevered door tracks
	for _, sx := range []float64{-1, 1} {
		for _, frac := range []float64{0.52, 0.96} {
			tx := sx * (halfW + outboardExt*frac)
			b.steel.addBox(mzphgTranslate(tx, slabH+(doorH+0.65)*0.5, frontZ+0.72), 0.65, doorH+0.65, 0.65)
			b.concrete.addBox(mzphgTranslate(tx, slabH+0.55, frontZ+0.72), 1.45, 1.1, 1.45)
			// Diagonal bracing strut back to the hangar flank
			b.steel.addBeam(
				[3]float64{tx, slabH + doorH*0.92, frontZ + 0.72},
				[3]float64{sx * (halfW + outboardExt*(frac-0.38)), slabH + 0.5, frontZ + 0.72},
				0.26, 0.26,
			)
		}
		// Ground rolling rail for the outboard doors
		b.steel.addBox(mzphgTranslate(sx*(halfW*0.5+outboardExt*0.5), slabH+0.10, frontZ+0.72), halfW+outboardExt, 0.20, 0.55)
	}

	// Massive rolling flat-panel hangar doors (2 telescoping leaves per side) driven by -open.
	leafW := halfW * 0.52
	doorThick := 0.58
	for _, sx := range []float64{-1, 1} {
		// Inner leaf slides furthest; outer leaf slides half as far onto the outboard wing.
		innerClosedX := sx * (leafW * 0.5)
		outerClosedX := sx * (leafW * 1.48)
		innerX := innerClosedX + sx*opts.Open*(halfW+outboardExt*0.42-leafW*0.5)
		outerX := outerClosedX + sx*opts.Open*(outboardExt*0.86-leafW*0.46)

		for leafIdx, lx := range []float64{innerX, outerX} {
			lz := frontZ + 0.42 + float64(leafIdx)*0.68
			// Main corrugated steel door panel
			b.door.addBox(mzphgTranslate(lx, slabH+doorH*0.5+0.20, lz), leafW, doorH-0.25, doorThick)
			// External steel truss perimeter frame & horizontal stiffening girders
			b.steel.addBox(mzphgTranslate(lx, slabH+doorH+0.02, lz), leafW+0.12, 0.36, doorThick+0.18)
			b.steel.addBox(mzphgTranslate(lx, slabH+0.34, lz), leafW+0.12, 0.42, doorThick+0.20)
			for _, hFrac := range []float64{0.28, 0.54, 0.78} {
				b.steel.addBox(mzphgTranslate(lx, slabH+doorH*hFrac, lz), leafW+0.08, 0.26, doorThick+0.16)
			}
			// Vertical door edge stiles
			for _, ex := range []float64{-1, 1} {
				b.steel.addBox(mzphgTranslate(lx+ex*(leafW*0.5-0.16), slabH+doorH*0.5+0.20, lz), 0.32, doorH-0.2, doorThick+0.18)
			}
			// High glass inspection window band in each rolling door leaf
			b.glazing.addBox(mzphgTranslate(lx, slabH+doorH*0.66, lz), leafW*0.72, doorH*0.14, doorThick+0.08)
			// Bottom steel rolling wheel bogies
			for _, wx := range []float64{-0.34, 0.34} {
				b.trim.addBox(mzphgTranslate(lx+wx*leafW, slabH+0.26, lz), 0.72, 0.38, 0.78)
			}
		}
	}

	// Aviation warning beacons along the monitor ridge and front corners.
	beaconY := monBaseY + monitorH + 0.08
	for _, bz := range []float64{-monD * 0.44, 0.0, monD * 0.44} {
		mzphgAddAviationBeacon(b, 0, beaconY, bz, opts.Lit)
	}
	for _, sx := range []float64{-1, 1} {
		mzphgAddAviationBeacon(b, sx*(halfW+0.2), slabH+wallH+0.4, frontZ+0.2, opts.Lit)
	}

	// Interior side catwalks & high-bay overhead floodlights.
	mzphgAddInteriorCatwalks(b, halfW-0.5, d, slabH+wallH*0.52, 1.75, false)
	nLights := int(math.Max(4, math.Round(d/11.0)))
	for i := 0; i < nLights; i++ {
		lz := -d*0.42 + float64(i)*(d*0.84/float64(nLights-1))
		j := rng.rangeF(-0.18, 0.18)
		mzphgAddInteriorFloodlight(b, -halfW*0.34, slabH+ridgeH*0.84, lz+j, opts.Lit)
		mzphgAddInteriorFloodlight(b, halfW*0.34, slabH+ridgeH*0.84, lz-j, opts.Lit)
	}
}

// -----------------------------------------------------------------------------
// Style 3: steampunk (Ornate Victorian Brass-and-Iron Airship Terminal Hangar)
// -----------------------------------------------------------------------------

func mzphgSteampunkProfile(halfW, baseY, wallH, archH float64, segs int) [][2]float64 {
	// Vertical Victorian iron-and-brick lower walls + pointed Gothic/ogival glass-and-iron cathedral vault.
	pts := make([][2]float64, 0, segs+3)
	pts = append(pts, [2]float64{-halfW, baseY})
	for i := 0; i <= segs; i++ {
		ang := math.Pi * (1.0 - float64(i)/float64(segs))
		c := math.Cos(ang)
		s := math.Sin(ang)
		if s < 0 {
			s = 0
		}
		// Subtle pointed cathedral crown pinch
		x := halfW * c * (1.0 - 0.08*math.Pow(s, 2.2))
		y := baseY + wallH + archH*math.Pow(s, 0.78)
		pts = append(pts, [2]float64{x, y})
	}
	pts = append(pts, [2]float64{halfW, baseY})
	return pts
}

func mzphgAddCopperCupola(b *mzphgBuckets, x, y, z, radius, height float64, lit bool) {
	// Octagonal iron base curb
	b.steel.addCylinder(mzphgTranslate(x, y+height*0.14, z), radius*1.12, radius*1.06, height*0.28, 8, true, true)
	// Louvered brass lantern drum
	b.trim.addCylinder(mzphgTranslate(x, y+height*0.42, z), radius*0.92, radius*0.92, height*0.32, 12, true, true)
	// Illuminated glass drum core
	b.floodlight.addCylinder(mzphgTranslate(x, y+height*0.42, z), radius*0.82, radius*0.82, height*0.24, 12, true, true)
	// Ribbed copper cupola dome
	b.trim.addDome(mzphgTranslate(x, y+height*0.58, z), radius*1.04, height*0.42, 6, 12)
	// Brass finial spire
	b.trim.addCylinder(mzphgTranslate(x, y+height*1.18, z), 0.14, 0.03, height*0.44, 8, true, true)
	if lit {
		b.beacon.addDome(mzphgTranslate(x, y+height*1.38, z), 0.22, 0.28, 4, 8)
	}
}

func mzphgAddCornerTurret(b *mzphgBuckets, x, baseY, z, radius, towerH float64, lit bool) {
	// Stone/concrete plinth
	b.concrete.addCylinder(mzphgTranslate(x, baseY+1.1, z), radius*1.16, radius*1.08, 2.2, 8, true, true)
	// Riveted iron octagonal tower shaft
	b.steel.addCylinder(mzphgTranslate(x, baseY+2.2+towerH*0.5, z), radius, radius*0.94, towerH, 8, true, true)
	// Decorative brass belt cornices
	for _, frac := range []float64{0.35, 0.70, 0.98} {
		b.trim.addCylinder(mzphgTranslate(x, baseY+2.2+towerH*frac, z), radius*1.08, radius*1.08, 0.42, 8, true, true)
	}
	// Glazed observation lantern belfry
	topY := baseY + 2.2 + towerH
	b.glazing.addCylinder(mzphgTranslate(x, topY+1.1, z), radius*0.76, radius*0.76, 2.0, 8, true, true)
	// Brass corner columns around belfry
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2.0 * math.Pi / 8.0)
		b.trim.addBox(mzphgTranslate(x+math.Cos(ang)*radius*0.86, topY+1.1, z+math.Sin(ang)*radius*0.86), 0.22, 2.1, 0.22)
	}
	// Copper dome & spire
	b.trim.addDome(mzphgTranslate(x, topY+2.1, z), radius*1.08, radius*1.35, 6, 12)
	b.trim.addCylinder(mzphgTranslate(x, topY+2.1+radius*1.35+0.9, z), 0.16, 0.03, 1.9, 8, true, true)
	mzphgAddAviationBeacon(b, x, topY+2.1+radius*1.35+1.75, z, lit)
}

func mzphgBuildSteampunk(b *mzphgBuckets, opts mzphgOptions, rng *mzphgRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	slabH := 0.42
	bodyH := h - slabH
	halfW := w * 0.5
	wallH := bodyH * 0.34
	archH := bodyH * 0.66

	// Stone-edged concrete mooring apron & brass-accented mooring tracks.
	mzphgAddConcreteApronAndRails(b, w, d, slabH, math.Max(14.0, d*0.20), 6.0, 5.5)

	// Main arched cathedral vault shell: lower iron walls + upper arched glazing cathedral roof.
	const vaultSegs = 22
	profile := mzphgSteampunkProfile(halfW, slabH, wallH, archH, vaultSegs)
	// Lower solid riveted iron wall sections (segments 0..4 and end-4..end)
	b.cladding.addExtrudedProfileShell(profile[:5], -d*0.5, d*0.5, 0.54, true)
	b.cladding.addExtrudedProfileShell(profile[len(profile)-5:], -d*0.5, d*0.5, 0.54, true)
	// Upper arched glass-and-iron cathedral vault glazing
	b.glazing.addExtrudedProfileShell(profile[4:len(profile)-4], -d*0.5, d*0.5, 0.24, true)

	// Ornate riveted double-chord wrought-iron cathedral arch ribs + brass purlins.
	nRibs := int(math.Max(6, math.Round(d/8.0))) + 1
	outerProfile := mzphgSteampunkProfile(halfW+0.68, slabH, wallH, archH+0.68, vaultSegs)
	for r := 0; r < nRibs; r++ {
		z := -d*0.5 + float64(r)*(d/float64(nRibs-1))
		for i := 0; i < len(profile)-1; i++ {
			p0In := [3]float64{profile[i][0], profile[i][1], z}
			p1In := [3]float64{profile[i+1][0], profile[i+1][1], z}
			p0Out := [3]float64{outerProfile[i][0], outerProfile[i][1], z}
			p1Out := [3]float64{outerProfile[i+1][0], outerProfile[i+1][1], z}
			b.steel.addBeam(p0Out, p1Out, 0.42, 0.46)
			b.steel.addBeam(p0In, p1In, 0.34, 0.36)
			b.trim.addBeam(p0In, p1Out, 0.16, 0.16)
		}
		// Victorian stone & brass-capped flank pilasters
		for _, sx := range []float64{-1, 1} {
			b.concrete.addBox(mzphgTranslate(sx*(halfW+0.95), slabH+1.6, z), 1.5, 3.2, 1.35)
			b.trim.addBox(mzphgTranslate(sx*(halfW+0.95), slabH+3.35, z), 1.65, 0.36, 1.5)
		}
	}

	// Longitudinal brass cornice bands & cathedral roof purlins.
	for i := 2; i < len(profile)-2; i += 3 {
		px, py := outerProfile[i][0], outerProfile[i][1]
		b.trim.addBeam([3]float64{px, py, -d * 0.5}, [3]float64{px, py, d * 0.5}, 0.24, 0.26)
	}

	// Twin octagonal Victorian corner turret pylons flanking the grand front (+Z) portal.
	turretR := math.Max(1.9, math.Min(3.6, w*0.085))
	turretH := wallH + archH*0.52
	for _, sx := range []float64{-1, 1} {
		mzphgAddCornerTurret(b, sx*(halfW+turretR*0.65), slabH, d*0.5+0.45, turretR, turretH, opts.Lit)
	}

	// Grand front (+Z) semicircular radial-mullion fanlight transom arch above the bi-parting gates.
	frontZ := d * 0.5
	gateH := wallH + archH*0.42
	// Heavy brass-trimmed portal arch lintel
	b.steel.addBox(mzphgTranslate(0, slabH+gateH+0.45, frontZ+0.15), w*0.96, 0.90, 0.85)
	b.trim.addBox(mzphgTranslate(0, slabH+gateH+0.96, frontZ+0.25), w*0.98, 0.32, 0.98)
	// Fanlight glazing & radial brass spokes above the lintel
	fanR := halfW * 0.78
	fanBaseY := slabH + gateH + 0.90
	fanH := (slabH + wallH + archH) - fanBaseY - 0.35
	if fanH > 1.2 {
		const spokes = 10
		for i := 0; i < spokes; i++ {
			a0 := math.Pi * (1.0 - float64(i)/float64(spokes))
			a1 := math.Pi * (1.0 - float64(i+1)/float64(spokes))
			p0 := math3d.Vec3{X: 0, Y: float32(fanBaseY), Z: float32(frontZ)}
			p1 := math3d.Vec3{X: float32(fanR * math.Cos(a0)), Y: float32(fanBaseY + fanH*math.Sin(a0)), Z: float32(frontZ)}
			p2 := math3d.Vec3{X: float32(fanR * math.Cos(a1)), Y: float32(fanBaseY + fanH*math.Sin(a1)), Z: float32(frontZ)}
			b.glazing.addTriAuto(p0, p2, p1, 0.5, 0, float32(i+1)/spokes, 1, float32(i)/spokes, 1)
			b.trim.addBeam([3]float64{0, fanBaseY, frontZ + 0.12}, [3]float64{float64(p1.X), float64(p1.Y), frontZ + 0.12}, 0.18, 0.18)
		}
	}

	// Ornate bi-parting Victorian iron-and-brass hangar gates swinging outward with -open.
	gateW := halfW * 0.94
	swingRad := opts.Open * (98.0 * math.Pi / 180.0)
	for _, sx := range []float64{-1, 1} {
		hingeX := sx * gateW
		rotY := sx * swingRad
		pivot := mzphgTranslate(hingeX, slabH, frontZ+0.15).then(mzphgRotY(rotY))
		leafCenterX := -sx * (gateW * 0.5)
		// Main wrought-iron gate panel
		b.door.addBox(pivot.then(mzphgTranslate(leafCenterX, gateH*0.5, 0)), gateW-0.16, gateH, 0.48)
		// Brass perimeter frame & ornate crossbars
		b.trim.addBox(pivot.then(mzphgTranslate(leafCenterX, gateH-0.25, 0)), gateW, 0.46, 0.62)
		b.trim.addBox(pivot.then(mzphgTranslate(leafCenterX, 0.35, 0)), gateW, 0.52, 0.64)
		b.trim.addBox(pivot.then(mzphgTranslate(leafCenterX, gateH*0.5, 0)), gateW, 0.34, 0.60)
		// Vertical iron & brass decorative pilasters + boss medallions
		for _, frac := range []float64{0.2, 0.5, 0.8} {
			bx := -sx * (gateW * frac)
			b.trim.addBox(pivot.then(mzphgTranslate(bx, gateH*0.5, 0)), 0.24, gateH-0.2, 0.62)
			b.trim.addCylinder(pivot.then(mzphgTranslate(bx, gateH*0.5, 0.32)).then(mzphgRotX(math.Pi*0.5)), 0.42, 0.42, 0.18, 10, true, true)
		}
		// Upper glazed transom windows inside the gate leaf
		b.glazing.addBox(pivot.then(mzphgTranslate(leafCenterX, gateH*0.76, 0)), gateW*0.74, gateH*0.22, 0.54)
	}

	// Rear (-Z) cathedral end wall with tall arched stained/leaded glass rose window.
	rearZ := -d * 0.5
	b.cladding.addBox(mzphgTranslate(0, slabH+wallH*0.5, rearZ), w-0.4, wallH, 0.52)
	b.glazing.addBox(mzphgTranslate(0, slabH+wallH+archH*0.42, rearZ), w*0.72, archH*0.74, 0.26)
	b.trim.addCylinder(mzphgTranslate(0, slabH+wallH+archH*0.48, rearZ-0.18).then(mzphgRotX(math.Pi*0.5)), math.Min(halfW*0.36, archH*0.32), math.Min(halfW*0.36, archH*0.32), 0.28, 16, true, true)

	// Copper cupola vents spaced along the cathedral roof spine.
	crownY := slabH + wallH + archH + 0.52
	nCupolas := int(math.Max(3, math.Round(d/20.0)))
	cupolaR := math.Max(1.5, math.Min(3.0, w*0.068))
	cupolaH := math.Max(3.0, math.Min(5.2, h*0.16))
	for i := 0; i < nCupolas; i++ {
		cz := -d*0.36 + float64(i)*(d*0.72/float64(nCupolas-1))
		mzphgAddCopperCupola(b, 0, crownY, cz, cupolaR, cupolaH, opts.Lit)
	}

	// Two-tier interior docking gantry catwalks with brass railings & boarding gangways.
	mzphgAddInteriorCatwalks(b, halfW-0.55, d, slabH+wallH*0.82, 2.2, true)
	mzphgAddInteriorCatwalks(b, halfW*0.86, d, slabH+wallH+archH*0.32, 1.8, true)

	// Warm glowing Victorian brass mooring lanterns along the gantries and central spine.
	nLanterns := int(math.Max(5, math.Round(d/10.5)))
	for i := 0; i < nLanterns; i++ {
		lz := -d*0.42 + float64(i)*(d*0.84/float64(nLanterns-1))
		j := rng.rangeF(-0.12, 0.12)
		for _, sx := range []float64{-1, 1} {
			lx := sx * (halfW - 2.65)
			ly := slabH + wallH*0.82 + 2.35
			b.trim.addBox(mzphgTranslate(lx, ly-0.65, lz+j), 0.16, 1.3, 0.16)
			b.trim.addDome(mzphgTranslate(lx, ly+0.22, lz+j), 0.34, 0.26, 4, 8)
			b.floodlight.addCylinder(mzphgTranslate(lx, ly, lz+j), 0.24, 0.22, 0.44, 8, true, true)
		}
		mzphgAddInteriorFloodlight(b, 0, slabH+wallH+archH*0.84, lz, opts.Lit)
	}
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

type mzphgPalette struct {
	cladding  [3]float32
	claddingR float32
	claddingM float32
	steel     [3]float32
	steelR    float32
	steelM    float32
	door      [3]float32
	doorR     float32
	doorM     float32
	trim      [3]float32
	trimR     float32
	trimM     float32
	glazing   [3]float32
	concrete  [3]float32
	beaconCol [3]float32
	beaconEm  math3d.Vec3
	floodCol  [3]float32
	floodEm   math3d.Vec3
}

func mzphgStylePalette(style string, lit bool) mzphgPalette {
	p := mzphgPalette{
		cladding:  [3]float32{0.58, 0.61, 0.64},
		claddingR: 0.46,
		claddingM: 0.72,
		steel:     [3]float32{0.19, 0.22, 0.26},
		steelR:    0.44,
		steelM:    0.84,
		door:      [3]float32{0.34, 0.40, 0.46},
		doorR:     0.48,
		doorM:     0.68,
		trim:      [3]float32{0.76, 0.62, 0.18},
		trimR:     0.38,
		trimM:     0.52,
		glazing:   [3]float32{0.54, 0.70, 0.82},
		concrete:  [3]float32{0.46, 0.47, 0.46},
		beaconCol: [3]float32{0.52, 0.08, 0.08},
		floodCol:  [3]float32{0.68, 0.64, 0.56},
	}

	switch style {
	case mzphgStyleBarn:
		p.cladding = [3]float32{0.46, 0.49, 0.51}
		p.claddingR = 0.54
		p.claddingM = 0.64
		p.steel = [3]float32{0.16, 0.18, 0.20}
		p.door = [3]float32{0.38, 0.42, 0.44}
		p.trim = [3]float32{0.82, 0.58, 0.12}
	case mzphgStyleSteampunk:
		p.cladding = [3]float32{0.26, 0.23, 0.21}
		p.claddingR = 0.50
		p.claddingM = 0.76
		p.steel = [3]float32{0.15, 0.14, 0.15}
		p.steelR = 0.42
		p.steelM = 0.86
		p.door = [3]float32{0.30, 0.24, 0.19}
		p.doorR = 0.44
		p.doorM = 0.78
		p.trim = [3]float32{0.78, 0.56, 0.24}
		p.trimR = 0.28
		p.trimM = 0.92
		p.glazing = [3]float32{0.66, 0.74, 0.72}
		p.concrete = [3]float32{0.42, 0.40, 0.37}
	}

	if lit {
		p.beaconCol = [3]float32{0.98, 0.14, 0.10}
		p.beaconEm = math3d.Vec3{X: 2.60, Y: 0.22, Z: 0.12}
		p.floodCol = [3]float32{1.0, 0.88, 0.64}
		p.floodEm = math3d.Vec3{X: 1.85, Y: 1.38, Z: 0.72}
		if style == mzphgStyleSteampunk {
			p.floodCol = [3]float32{1.0, 0.78, 0.42}
			p.floodEm = math3d.Vec3{X: 2.10, Y: 1.24, Z: 0.42}
		}
	}
	return p
}

func mzphgBuildScene(opts mzphgOptions) (*scenemodel.Built, mzphgReport, error) {
	b := mzphgNewBuckets()
	rng := mzphgNewRNG(opts.Seed)

	switch opts.Style {
	case mzphgStyleAirdock:
		mzphgBuildAirdock(b, opts, rng)
	case mzphgStyleBarn:
		mzphgBuildBarn(b, opts, rng)
	case mzphgStyleSteampunk:
		mzphgBuildSteampunk(b, opts, rng)
	default:
		return nil, mzphgReport{}, fmt.Errorf("gen mesh zeppelinhangar: unknown style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mzphgStylePalette(opts.Style, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:        name,
			DoubleSided: name == "hangar_clamshell_door", // seen from both sides
			BaseColor:   math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness:   rough,
			Metallic:    metal,
			Emissive:    emissive,
		}
	}

	type mzphgSpecMat struct {
		mesh *mzphgSubmesh
		mat  scenemodel.Material
	}
	specs := []mzphgSpecMat{
		{b.cladding, makeMat("hangar_corrugated_cladding", pal.cladding, pal.claddingR, pal.claddingM, math3d.Vec3{})},
		{b.steel, makeMat("hangar_structural_steel", pal.steel, pal.steelR, pal.steelM, math3d.Vec3{})},
		{b.door, makeMat("hangar_clamshell_door", pal.door, pal.doorR, pal.doorM, math3d.Vec3{})},
		{b.trim, makeMat("hangar_accent_trim", pal.trim, pal.trimR, pal.trimM, math3d.Vec3{})},
		{b.glazing, makeMat("hangar_skylight_glazing", pal.glazing, 0.14, 0.08, math3d.Vec3{})},
		{b.concrete, makeMat("hangar_concrete_apron", pal.concrete, 0.88, 0.04, math3d.Vec3{})},
		{b.beacon, makeMat("hangar_aviation_beacon", pal.beaconCol, 0.18, 0.05, pal.beaconEm)},
		{b.floodlight, makeMat("hangar_interior_light", pal.floodCol, 0.20, 0.04, pal.floodEm)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.WithArea(s.mesh.positions, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("zeppelin_hangar")
	if err := root.AddChild(node); err != nil {
		return nil, mzphgReport{}, fmt.Errorf("gen mesh zeppelinhangar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"zeppelin_hangar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "zeppelin_hangar",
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

	rep := mzphgReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Open:        opts.Open,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mzphgCleanVec3(bMin),
		BoundsMax:   mzphgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mzphgWriteGLB(outPath string, opts mzphgOptions) (mzphgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mzphgReport{}, errors.New("gen mesh zeppelinhangar: output path is required")
	}
	built, rep, err := mzphgBuildScene(opts)
	if err != nil {
		return mzphgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mzphgReport{}, fmt.Errorf("gen mesh zeppelinhangar: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mzphgReport{}, fmt.Errorf("gen mesh zeppelinhangar: mkdir: %w", err)
	}
	if err := mzphgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mzphgReport{}, fmt.Errorf("gen mesh zeppelinhangar: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mzphgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshzeppelinhangar-*.tmp")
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

func mzphgCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
