package meshcr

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

const (
	mcrprStyleWallbank = "wallbank"
	mcrprStyleCarousel = "carousel"
	mcrprStyleColony   = "colony"

	mcrprMatStarship   = "starship"
	mcrprMatIndustrial = "industrial"
	mcrprMatColony     = "colony"
	mcrprMatDerelict   = "derelict"

	mcrprDefaultStyle    = mcrprStyleWallbank
	mcrprDefaultMaterial = mcrprMatStarship
	mcrprDefaultWidth    = 3.6
	mcrprDefaultDepth    = 2.4
	mcrprDefaultHeight   = 2.8
	mcrprDefaultBays     = 4
	mcrprDefaultOpen     = 0.35
	mcrprDefaultLit      = true
	mcrprDefaultSeed     = int64(1)

	mcrprMinWidth  = 1.4
	mcrprMaxWidth  = 12.0
	mcrprMinDepth  = 1.0
	mcrprMaxDepth  = 8.0
	mcrprMinHeight = 1.4
	mcrprMaxHeight = 8.0
	mcrprMinBays   = 2
	mcrprMaxBays   = 6
)

var MeshcryopodrackCommand = &clikit.Command{
	Name:    "meshcryopodrack",
	Summary: "Generate procedural multi-bay sci-fi cryo-storage rack and colony sleeper wall bank GLBs (wallbank, carousel, colony)",
	Define:  mcrprDefine,
}

type mcrprOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Bays     int
	Open     float64
	Lit      bool
	Seed     int64
}

type mcrprReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Bays        int        `json:"bays"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcrprResult struct {
	clikit.Result
	mcrprReport
}

func mcrprValidStyle(s string) bool {
	switch s {
	case mcrprStyleWallbank, mcrprStyleCarousel, mcrprStyleColony:
		return true
	default:
		return false
	}
}

func mcrprValidMaterial(m string) bool {
	switch m {
	case mcrprMatStarship, mcrprMatIndustrial, mcrprMatColony, mcrprMatDerelict:
		return true
	default:
		return false
	}
}

func mcrprDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		bays     int
		open     float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrprDefaultStyle, "cryo-rack `style`: wallbank, carousel, colony, or "+mcrprTubeRackStyle+", the stacked colony hibernation rack of cryo tubes")
	fs.StringVar(&material, "material", mcrprDefaultMaterial, "material `preset`: starship, industrial, colony, or derelict")
	fs.Float64Var(&width, "width", mcrprDefaultWidth, "overall rack `width` in meters (1.4..12.0; with -style "+mcrprTubeRackStyle+" >= 0, 0 or unset uses its default)")
	fs.Float64Var(&depth, "depth", mcrprDefaultDepth, "overall rack `depth` in meters (1.0..8.0; with -style "+mcrprTubeRackStyle+" >= 0, 0 or unset uses its default)")
	fs.Float64Var(&height, "height", mcrprDefaultHeight, "overall rack `height` in meters (1.4..8.0; with -style "+mcrprTubeRackStyle+" >= 0, 0 or unset uses its default)")
	fs.IntVar(&bays, "bays", mcrprDefaultBays, "number of cryo-pod `bays` (2..6), or stacked berth tiers (1..3, default 2) with -style "+mcrprTubeRackStyle)
	fs.Float64Var(&open, "open", mcrprDefaultOpen, "cryo-drawer pod extension or canopy opening `fraction` in [0.0, 1.0]; 0 or 1, default 0, with -style "+mcrprTubeRackStyle)
	fs.BoolVar(&lit, "lit", mcrprDefaultLit, "enable glowing biometric status strips and cryo-chamber frost lights")
	fs.Int64Var(&seed, "seed", mcrprDefaultSeed, "deterministic PRNG `seed` for active bay selection, gauge needles, and conduit variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cryopodrack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cryopodrack needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if styleNorm == mcrprTubeRackStyle {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) {
				set[f.Name] = true
			})
			return mcrprTubeRun(a, set, mcrprTubeArgs{width: width, depth: depth, height: height, open: open, bays: bays, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		if !mcrprValidStyle(styleNorm) {
			return clikit.Usagef("-style must be wallbank, carousel, colony, or %s, got %q", mcrprTubeRackStyle, style)
		}
		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mcrprValidMaterial(matNorm) {
			return clikit.Usagef("-material must be starship, industrial, colony, or derelict, got %q", material)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mcrprMinWidth || width > mcrprMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mcrprMinWidth, mcrprMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mcrprMinDepth || depth > mcrprMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mcrprMinDepth, mcrprMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mcrprMinHeight || height > mcrprMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mcrprMinHeight, mcrprMaxHeight, height)
		}
		if bays < mcrprMinBays || bays > mcrprMaxBays {
			return clikit.Usagef("-bays must be in [%d, %d], got %d", mcrprMinBays, mcrprMaxBays, bays)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0.0 || open > 1.0 {
			return clikit.Usagef("-open must be finite and in [0.0, 1.0], got %v", open)
		}

		opts := mcrprOptions{
			Style:    styleNorm,
			Material: matNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Bays:     bays,
			Open:     open,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mcrprWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrprResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcryopodrack"},
			mcrprReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, bays=%d, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Bays, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mcrprRNG struct {
	state uint64
}

func mcrprNewRNG(seed int64) *mcrprRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrprRNG{state: s}
}

func (r *mcrprRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrprRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcrprRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mcrprRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mcrprTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mcrprIdentity() mcrprTransform {
	return mcrprTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mcrprTranslate(x, y, z float64) mcrprTransform {
	t := mcrprIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mcrprRotX(rad float64) mcrprTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrprTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mcrprRotY(rad float64) mcrprTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrprTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mcrprRotZ(rad float64) mcrprTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrprTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mcrprTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mcrprTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mcrprTransform) then(local mcrprTransform) mcrprTransform {
	return mcrprTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mcrprTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mcrprTransform) normal(x, y, z float64) math3d.Vec3 {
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

type mcrprSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcrprBuckets struct {
	hull      *mcrprSubmesh
	frame     *mcrprSubmesh
	cryopipe  *mcrprSubmesh
	trim      *mcrprSubmesh
	liner     *mcrprSubmesh
	canopy    *mcrprSubmesh
	gaugeFace *mcrprSubmesh
	bioGlow   *mcrprSubmesh
	cryoGlow  *mcrprSubmesh
}

func mcrprNewBuckets() *mcrprBuckets {
	return &mcrprBuckets{
		hull:      &mcrprSubmesh{},
		frame:     &mcrprSubmesh{},
		cryopipe:  &mcrprSubmesh{},
		trim:      &mcrprSubmesh{},
		liner:     &mcrprSubmesh{},
		canopy:    &mcrprSubmesh{},
		gaugeFace: &mcrprSubmesh{},
		bioGlow:   &mcrprSubmesh{},
		cryoGlow:  &mcrprSubmesh{},
	}
}

func (b *mcrprBuckets) all() []*mcrprSubmesh {
	return []*mcrprSubmesh{
		b.hull, b.frame, b.cryopipe, b.trim, b.liner,
		b.canopy, b.gaugeFace, b.bioGlow, b.cryoGlow,
	}
}

func (m *mcrprSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mcrprFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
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

func (m *mcrprSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mcrprSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mcrprFaceNormal(p0, p1, p2)
	m.addQuad(p0, p1, p2, p3, n, u0, v0, u1, v1)
}

func (m *mcrprSubmesh) addTriAuto(p0, p1, p2 math3d.Vec3, u0, v0, u1, v1, u2, v2 float32) {
	n := mcrprFaceNormal(p0, p1, p2)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mcrprSubmesh) addBox(t mcrprTransform, sx, sy, sz float64) {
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

func (m *mcrprSubmesh) addCylinder(t mcrprTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

// addPipe connects p0 to p1 with a cylinder of the given radius.
func (m *mcrprSubmesh) addPipe(p0, p1 [3]float64, radius float64, segs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius <= 1e-6 {
		return
	}
	invL := 1.0 / length
	up := [3]float64{dx * invL, dy * invL, dz * invL}
	ref := [3]float64{0, 1, 0}
	if math.Abs(up[1]) > 0.94 {
		ref = [3]float64{1, 0, 0}
	}
	rx := ref[1]*up[2] - ref[2]*up[1]
	ry := ref[2]*up[0] - ref[0]*up[2]
	rz := ref[0]*up[1] - ref[1]*up[0]
	rLen := math.Sqrt(rx*rx + ry*ry + rz*rz)
	if rLen < 1e-12 {
		return
	}
	right := [3]float64{rx / rLen, ry / rLen, rz / rLen}
	fwd := [3]float64{
		right[1]*up[2] - right[2]*up[1],
		right[2]*up[0] - right[0]*up[2],
		right[0]*up[1] - right[1]*up[0],
	}
	mid := [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5}
	t := mcrprTransform{pos: mid, right: right, up: up, fwd: fwd}
	m.addCylinder(t, radius, radius, length, segs, true, true)
}

// addTorusRing generates a torus lying in the local XZ plane around the Y axis.
func (m *mcrprSubmesh) addTorusRing(t mcrprTransform, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	stride := minorSegs + 1
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px, py, pz := r*ct, minorR*sp, r*st
			nx, ny, nz := cp*ct, sp, cp*st
			m.addVertex(t.point(px, py, pz), t.normal(nx, ny, nz), float32(u), float32(v))
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := baseIdx + uint32(i*stride+j)
			i1 := i0 + 1
			i2 := baseIdx + uint32((i+1)*stride+j)
			i3 := i2 + 1
			m.indices = append(m.indices, i0, i3, i2, i0, i1, i3)
		}
	}
}

// addArchedCanopy builds a translucent half-elliptical vaulted canopy along local Z
// (spanning [-length/2, +length/2]), width along X ([-width/2, +width/2]), height along +Y ([0, height]).
func (m *mcrprSubmesh) addArchedCanopy(t mcrprTransform, width, height, length float64, segs int) {
	if width <= 1e-6 || height <= 1e-6 || length <= 1e-6 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	rx := width * 0.5
	hz := length * 0.5

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := math.Pi * (1.0 - u) // left (-X) over top (+Y) to right (+X)
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := rx * ca
		py := height * sa
		nx := ca / math.Max(rx, 1e-4)
		ny := sa / math.Max(height, 1e-4)
		n := t.normal(nx, ny, 0)
		m.addVertex(t.point(px, py, -hz), n, float32(u), 0)
		m.addVertex(t.point(px, py, hz), n, float32(u), float32(length))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i1, i3, i0, i3, i2)
	}

	// Front (+Z) and rear (-Z) semi-elliptical end caps.
	nFront := t.normal(0, 0, 1)
	cFront := m.addVertex(t.point(0, 0, hz), nFront, 0.5, 0)
	fStart := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := math.Pi * (1.0 - u)
		px := rx * math.Cos(ang)
		py := height * math.Sin(ang)
		m.addVertex(t.point(px, py, hz), nFront, float32(0.5+0.5*math.Cos(ang)), float32(math.Sin(ang)))
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices, cFront, fStart+uint32(i+1), fStart+uint32(i))
	}

	nRear := t.normal(0, 0, -1)
	cRear := m.addVertex(t.point(0, 0, -hz), nRear, 0.5, 0)
	rStart := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := math.Pi * (1.0 - u)
		px := rx * math.Cos(ang)
		py := height * math.Sin(ang)
		m.addVertex(t.point(px, py, -hz), nRear, float32(0.5+0.5*math.Cos(ang)), float32(math.Sin(ang)))
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices, cRear, rStart+uint32(i), rStart+uint32(i+1))
	}
}

// -----------------------------------------------------------------------------
// Reusable cryo-hardware sub-assemblies
// -----------------------------------------------------------------------------

// mcrprAddPressureGauge adds a circular pressure gauge facing local +Z, with stem going along -Y.
func mcrprAddPressureGauge(b *mcrprBuckets, t mcrprTransform, radius, needleAngle float64) {
	depth := radius * 0.55
	// Mounting stem down along -Y.
	b.cryopipe.addCylinder(t.then(mcrprTranslate(0, -radius*1.25, 0)), radius*0.24, radius*0.24, radius*0.8, 8, true, true)
	// Cylindrical outer casing (axis along Z -> rotate cylinder Y->Z via RotX(pi/2)).
	caseT := t.then(mcrprRotX(math.Pi * 0.5))
	b.trim.addCylinder(caseT, radius, radius, depth, 14, true, true)
	// Front bezel ring.
	b.trim.addTorusRing(caseT.then(mcrprTranslate(0, depth*0.48, 0)), radius*0.92, radius*0.12, 14, 6)
	// Bright gauge dial face slightly proud of front.
	b.gaugeFace.addCylinder(caseT.then(mcrprTranslate(0, depth*0.46, 0)), radius*0.84, radius*0.84, depth*0.08, 14, false, true)
	// Indicator needle bar rotated on dial face.
	needleT := t.then(mcrprTranslate(0, 0, depth*0.54)).then(mcrprRotZ(needleAngle))
	b.frame.addBox(needleT.then(mcrprTranslate(radius*0.24, 0, 0)), radius*0.62, radius*0.09, radius*0.06)
	// Center pin.
	b.trim.addCylinder(caseT.then(mcrprTranslate(0, depth*0.54, 0)), radius*0.12, radius*0.12, depth*0.12, 8, false, true)
}

// mcrprAddValveWheel adds a cryo shutoff valve wheel with its shaft along local Y.
func mcrprAddValveWheel(b *mcrprBuckets, t mcrprTransform, radius float64) {
	b.cryopipe.addCylinder(t.then(mcrprTranslate(0, -radius*0.45, 0)), radius*0.2, radius*0.2, radius*0.9, 8, true, true)
	b.trim.addTorusRing(t, radius, radius*0.14, 14, 6)
	b.trim.addCylinder(t, radius*0.24, radius*0.24, radius*0.24, 8, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		spokeT := t.then(mcrprRotY(ang)).then(mcrprTranslate(radius*0.5, 0, 0))
		b.trim.addBox(spokeT, radius, radius*0.12, radius*0.12)
	}
}

// mcrprAddBiometricStrip adds a framed vertical or horizontal biometric status bar facing +Z.
func mcrprAddBiometricStrip(b *mcrprBuckets, t mcrprTransform, width, height, depth float64, lit bool) {
	b.frame.addBox(t, width, height, depth)
	if !lit {
		return
	}
	// Three segmented biometric indicator bars proud of the bezel.
	segs := 3
	gap := height * 0.08
	segH := (height*0.82 - gap*float64(segs-1)) / float64(segs)
	startY := -height*0.41 + segH*0.5
	for i := 0; i < segs; i++ {
		cy := startY + float64(i)*(segH+gap)
		b.bioGlow.addBox(t.then(mcrprTranslate(0, cy, depth*0.45)), width*0.64, segH, depth*0.28)
	}
}

// mcrprAddOverheadManifold builds a horizontal twin-pipe cryo-coolant manifold spanning X in [-span/2, +span/2]
// at height yBase, centered at zCenter, with pressure gauges, valve wheels, and feeder drop points.
func mcrprAddOverheadManifold(b *mcrprBuckets, rng *mcrprRNG, span, yBase, zCenter, pipeR float64, dropXs []float64, dropBottomY float64) {
	halfSpan := span * 0.5
	zFront := zCenter + pipeR*2.4
	zRear := zCenter - pipeR*2.4

	// Main horizontal header pipes.
	b.cryopipe.addPipe([3]float64{-halfSpan, yBase, zFront}, [3]float64{halfSpan, yBase, zFront}, pipeR, 12)
	b.cryopipe.addPipe([3]float64{-halfSpan, yBase + pipeR*1.5, zRear}, [3]float64{halfSpan, yBase + pipeR*1.5, zRear}, pipeR*0.85, 12)

	// End caps & shutoff valve handwheels.
	for _, side := range []float64{-1, 1} {
		xEnd := side * halfSpan
		b.trim.addCylinder(mcrprTranslate(xEnd, yBase, zFront).then(mcrprRotZ(math.Pi*0.5)), pipeR*1.35, pipeR*1.35, pipeR*0.9, 10, true, true)
		b.trim.addCylinder(mcrprTranslate(xEnd, yBase+pipeR*1.5, zRear).then(mcrprRotZ(math.Pi*0.5)), pipeR*1.2, pipeR*1.2, pipeR*0.8, 10, true, true)
		// Cross-bridge between front and rear pipes at ends.
		b.cryopipe.addPipe([3]float64{xEnd, yBase, zFront}, [3]float64{xEnd, yBase + pipeR*1.5, zRear}, pipeR*0.7, 8)
		// Shutoff valve wheel facing outward along +/-X.
		wheelT := mcrprTranslate(xEnd+side*pipeR*2.2, yBase, zFront).then(mcrprRotZ(-side * math.Pi * 0.5))
		mcrprAddValveWheel(b, wheelT, pipeR*2.6)
	}

	// Support brackets and vertical feeder drops into bays.
	for _, xDrop := range dropXs {
		// Flange collar on front header.
		b.trim.addCylinder(mcrprTranslate(xDrop, yBase, zFront).then(mcrprRotZ(math.Pi*0.5)), pipeR*1.4, pipeR*1.4, pipeR*1.1, 10, true, true)
		// Vertical drop pipe down to rack crown.
		b.cryopipe.addPipe([3]float64{xDrop, yBase, zFront}, [3]float64{xDrop, dropBottomY, zFront}, pipeR*0.65, 10)
		b.trim.addCylinder(mcrprTranslate(xDrop, dropBottomY+pipeR*0.6, zFront), pipeR*1.1, pipeR*1.1, pipeR*0.7, 10, true, true)
		// Rear drop pipe.
		b.cryopipe.addPipe([3]float64{xDrop, yBase + pipeR*1.5, zRear}, [3]float64{xDrop, dropBottomY, zRear}, pipeR*0.55, 8)
	}

	// Overhead pressure gauges facing +Z along the front header.
	gaugeCount := 2
	if span >= 3.2 {
		gaugeCount = 3
	}
	gaugeR := math.Max(pipeR*1.85, 0.055)
	for i := 0; i < gaugeCount; i++ {
		frac := (float64(i) + 0.5) / float64(gaugeCount)
		gx := -halfSpan*0.68 + frac*(span*0.68)
		gy := yBase + pipeR + gaugeR*1.45
		needleAng := rng.rangeF(-math.Pi*0.65, math.Pi*0.65)
		mcrprAddPressureGauge(b, mcrprTranslate(gx, gy, zFront+pipeR*0.25), gaugeR, needleAng)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Starship Stacked Horizontal Cryo-Pod Wall Bank ("wallbank")
// -----------------------------------------------------------------------------

func mcrprBuildWallbank(b *mcrprBuckets, opts mcrprOptions, rng *mcrprRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	bays := opts.Bays

	plinthH := math.Min(H*0.09, 0.24)
	manifoldH := math.Min(H*0.14, 0.38)
	bodyBot := plinthH
	bodyTop := H - manifoldH
	bodyH := bodyTop - bodyBot

	// Side console strip on +X flank.
	consoleW := math.Min(W*0.11, 0.34)
	bankW := W - consoleW
	bankCenterX := -consoleW * 0.5
	bankLeft := bankCenterX - bankW*0.5
	bankRight := bankCenterX + bankW*0.5

	// Heavy floor plinth with front service bumper and recessed cable vents.
	b.frame.addBox(mcrprTranslate(0, plinthH*0.5, 0), W, plinthH, D)
	b.hull.addBox(mcrprTranslate(0, plinthH*0.75, D*0.5-0.04), W*0.96, plinthH*0.35, 0.08)

	// Rear structural bulkhead wall and outer side armor walls.
	rearWallT := math.Max(D*0.08, 0.10)
	sideWallT := math.Max(bankW*0.04, 0.09)
	b.hull.addBox(mcrprTranslate(0, bodyBot+bodyH*0.5-0.005, -D*0.5+rearWallT*0.5+0.005), W-0.02, bodyH-0.01, rearWallT-0.01)
	b.frame.addBox(mcrprTranslate(-W*0.5+sideWallT*0.5, bodyBot+bodyH*0.5, 0), sideWallT, bodyH, D)
	b.frame.addBox(mcrprTranslate(W*0.5-sideWallT*0.5, bodyBot+bodyH*0.5, 0), sideWallT, bodyH, D)

	// Top crown slab above bays.
	crownT := math.Max(bodyH*0.045, 0.08)
	b.hull.addBox(mcrprTranslate(0, bodyTop-crownT*0.5-0.005, 0), W-0.02, crownT-0.01, D-0.02)

	// Compute bay grid (cols x rows) based on bays (2..6).
	cols := 1
	rows := bays
	if bays >= 4 {
		cols = 2
		rows = (bays + 1) / 2
	}

	innerLeft := bankLeft + sideWallT
	innerRight := bankRight - sideWallT*0.5
	innerW := innerRight - innerLeft
	innerH := bodyH - crownT
	divT := math.Max(innerW*0.03, 0.06)
	shelfT := math.Max(innerH*0.035, 0.055)

	cellW := (innerW - divT*float64(cols-1)) / float64(cols)
	cellH := (innerH - shelfT*float64(rows-1)) / float64(rows)

	// Vertical dividers between columns.
	for c := 1; c < cols; c++ {
		dx := innerLeft + float64(c)*cellW + float64(c-1)*divT + divT*0.5
		b.frame.addBox(mcrprTranslate(dx, bodyBot+innerH*0.5, 0), divT, innerH, D*0.96)
	}
	// Divider between pod bank and side diagnostic console.
	b.frame.addBox(mcrprTranslate(bankRight, bodyBot+innerH*0.5, 0), sideWallT*0.9, innerH, D*0.98)

	// Horizontal shelves between rows.
	for r := 1; r < rows; r++ {
		sy := bodyBot + float64(r)*cellH + float64(r-1)*shelfT + shelfT*0.5
		b.frame.addBox(mcrprTranslate(bankCenterX, sy, 0), innerW, shelfT, D*0.94)
	}

	// Choose which bay is extended outward by -open.
	activeBay := rng.intn(bays)
	podDepth := D - rearWallT - 0.08
	maxSlide := podDepth * 0.56

	bayIndex := 0
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			cx := innerLeft + float64(c)*(cellW+divT) + cellW*0.5
			cyBot := bodyBot + float64(r)*(cellH+shelfT)
			cyMid := cyBot + cellH*0.5

			if bayIndex >= bays {
				// Auxiliary cryo-pump & diagnostic bay filler for odd bay counts (e.g. bays=5).
				b.hull.addBox(mcrprTranslate(cx, cyMid, 0), cellW*0.92, cellH*0.88, podDepth*0.82)
				b.gaugeFace.addBox(mcrprTranslate(cx, cyMid+cellH*0.12, D*0.42), cellW*0.56, cellH*0.32, 0.03)
				mcrprAddBiometricStrip(b, mcrprTranslate(cx-cellW*0.36, cyMid, D*0.44), 0.055, cellH*0.55, 0.04, opts.Lit)
				continue
			}

			// Fixed outer rail tracks inside the bay cavity.
			railY := cyBot + cellH*0.18
			railH := math.Max(cellH*0.07, 0.03)
			railW := math.Max(cellW*0.035, 0.03)
			for _, side := range []float64{-1, 1} {
				rx := cx + side*(cellW*0.46)
				b.frame.addBox(mcrprTranslate(rx, railY, 0.04), railW, railH, podDepth)
			}

			// Slide offset along +Z for the active drawer pod.
			slideZ := 0.0
			if bayIndex == activeBay {
				slideZ = opts.Open * maxSlide
			}

			podZCenter := -D*0.5 + rearWallT + podDepth*0.5 + slideZ
			podW := cellW * 0.86
			podBaseH := cellH * 0.34
			canopyH := cellH * 0.42

			// Telescopic inner slide rails connecting bay cavity to extended pod.
			if slideZ > 0.01 {
				for _, side := range []float64{-1, 1} {
					rx := cx + side*(podW*0.5+railW*0.4)
					b.trim.addBox(mcrprTranslate(rx, railY, -D*0.5+rearWallT+podDepth*0.5+slideZ*0.5), railW*0.75, railH*0.72, podDepth+slideZ*0.5)
				}
			}

			// Cryo-drawer lower chassis shell.
			b.hull.addBox(mcrprTranslate(cx, cyBot+podBaseH*0.5+0.02, podZCenter), podW, podBaseH, podDepth*0.94)
			// Insulated interior cryo-cradle liner & contoured headrest.
			linerY := cyBot + podBaseH + 0.025
			b.liner.addBox(mcrprTranslate(cx, linerY, podZCenter), podW*0.84, cellH*0.08, podDepth*0.84)
			b.liner.addBox(mcrprTranslate(cx, linerY+cellH*0.07, podZCenter-podDepth*0.30), podW*0.46, cellH*0.10, podDepth*0.18)
			// Side thermal ribs inside the drawer.
			for _, side := range []float64{-1, 1} {
				b.liner.addBox(mcrprTranslate(cx+side*podW*0.38, linerY+cellH*0.05, podZCenter), podW*0.08, cellH*0.11, podDepth*0.80)
			}

			// Translucent frosted arched viewport canopy over the cryo-cradle.
			canopyT := mcrprTranslate(cx, linerY+cellH*0.02, podZCenter)
			b.canopy.addArchedCanopy(canopyT, podW*0.88, canopyH, podDepth*0.86, 12)

			// Armored canopy framing ribs (front, mid, rear).
			for _, zFrac := range []float64{-0.40, 0.0, 0.40} {
				ribZ := podZCenter + zFrac*podDepth*0.86
				b.trim.addBox(mcrprTranslate(cx, linerY+canopyH*0.95, ribZ), podW*0.36, 0.025, 0.04)
			}

			// Front face plate, pull handle, and locking latches on the drawer front.
			frontZ := podZCenter + podDepth*0.47
			b.hull.addBox(mcrprTranslate(cx, cyBot+podBaseH*0.55+0.02, frontZ), podW*0.96, podBaseH*0.96, 0.05)
			// Pull bar handle.
			b.trim.addPipe(
				[3]float64{cx - podW*0.24, cyBot + podBaseH*0.58, frontZ + 0.065},
				[3]float64{cx + podW*0.24, cyBot + podBaseH*0.58, frontZ + 0.065},
				0.016, 8,
			)
			for _, side := range []float64{-1, 1} {
				b.trim.addBox(mcrprTranslate(cx+side*podW*0.22, cyBot+podBaseH*0.58, frontZ+0.035), 0.025, 0.03, 0.06)
				// Corner latch clamps.
				b.trim.addBox(mcrprTranslate(cx+side*podW*0.42, cyBot+podBaseH*0.85, frontZ+0.025), 0.05, 0.05, 0.04)
			}

			// Interior frost light strip along canopy spine when lit.
			if opts.Lit {
				b.cryoGlow.addBox(mcrprTranslate(cx, linerY+canopyH*0.84, podZCenter), podW*0.14, 0.018, podDepth*0.72)
			}

			// Bay-side biometric status strip mounted on the front bulkhead frame beside each bay.
			stripX := cx - cellW*0.47
			if c == cols-1 && cols > 1 {
				stripX = cx + cellW*0.47
			}
			mcrprAddBiometricStrip(b, mcrprTranslate(stripX, cyMid, D*0.5-0.02), 0.045, cellH*0.58, 0.035, opts.Lit)

			bayIndex++
		}
	}

	// Right-side master biometric diagnostic console.
	consoleX := bankRight + consoleW*0.5
	b.hull.addBox(mcrprTranslate(consoleX, bodyBot+innerH*0.5, 0.02), consoleW*0.88, innerH*0.96, D*0.90)
	// Console screen & biometric monitor.
	b.frame.addBox(mcrprTranslate(consoleX, bodyBot+innerH*0.64, D*0.47), consoleW*0.72, innerH*0.28, 0.04)
	b.gaugeFace.addBox(mcrprTranslate(consoleX, bodyBot+innerH*0.64, D*0.49), consoleW*0.60, innerH*0.22, 0.02)
	mcrprAddBiometricStrip(b, mcrprTranslate(consoleX, bodyBot+innerH*0.32, D*0.48), consoleW*0.52, innerH*0.20, 0.035, opts.Lit)
	if opts.Lit {
		b.bioGlow.addBox(mcrprTranslate(consoleX, bodyBot+innerH*0.64, D*0.505), consoleW*0.48, 0.02, 0.015)
	}

	// Overhead cryo-coolant manifold pipes & pressure gauges.
	pipeR := math.Min(manifoldH*0.16, 0.055)
	dropXs := make([]float64, cols)
	for c := 0; c < cols; c++ {
		dropXs[c] = innerLeft + float64(c)*(cellW+divT) + cellW*0.5
	}
	mcrprAddOverheadManifold(b, rng, W*0.88, bodyTop+pipeR*2.2, 0.05, pipeR, dropXs, bodyTop-crownT*0.4)
}

// -----------------------------------------------------------------------------
// Style 2: Industrial Vertical Liquid-Nitrogen Sample Tube Carousel ("carousel")
// -----------------------------------------------------------------------------

func mcrprBuildCarousel(b *mcrprBuckets, opts mcrprOptions, rng *mcrprRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	bays := opts.Bays

	outerR := math.Min(W, D) * 0.46
	plinthH := math.Min(H*0.10, 0.26)
	manifoldH := math.Min(H*0.16, 0.42)
	rotorBot := plinthH
	rotorTop := H - manifoldH
	rotorH := rotorTop - rotorBot

	// Heavy circular industrial turntable plinth with anchor bolts.
	b.frame.addCylinder(mcrprTranslate(0, plinthH*0.5, 0), outerR*1.04, outerR*0.98, plinthH, 24, true, true)
	b.hull.addCylinder(mcrprTranslate(0, plinthH*0.85, 0), outerR*0.92, outerR*0.92, plinthH*0.32, 24, false, true)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		bx, bz := math.Cos(ang)*outerR*0.96, math.Sin(ang)*outerR*0.96
		b.trim.addCylinder(mcrprTranslate(bx, plinthH+0.02, bz), 0.03, 0.03, 0.04, 6, true, true)
	}

	// Central liquid-nitrogen dewar core column.
	coreR := outerR * 0.26
	b.cryopipe.addCylinder(mcrprTranslate(0, rotorBot+rotorH*0.5, 0), coreR, coreR, rotorH, 18, true, true)
	// Insulated ribbed dewar jacket bands around central core.
	for _, yFrac := range []float64{0.2, 0.5, 0.8} {
		by := rotorBot + rotorH*yFrac
		b.hull.addCylinder(mcrprTranslate(0, by, 0), coreR*1.18, coreR*1.18, rotorH*0.10, 18, true, true)
		b.trim.addTorusRing(mcrprTranslate(0, by, 0), coreR*1.20, coreR*0.08, 18, 6)
	}

	// Lower and upper carousel rotor indexing discs.
	plateT := math.Max(rotorH*0.04, 0.07)
	b.frame.addCylinder(mcrprTranslate(0, rotorBot+plateT*0.5, 0), outerR*0.90, outerR*0.90, plateT, 24, true, true)
	b.frame.addCylinder(mcrprTranslate(0, rotorTop-plateT*0.5, 0), outerR*0.90, outerR*0.90, plateT, 24, true, true)

	// Radial cryo-sample tubes / vertical capsules.
	tubeOrbitR := outerR * 0.62
	maxTubeR := (2.0 * math.Pi * tubeOrbitR / float64(bays)) * 0.30
	tubeR := math.Min(maxTubeR, outerR*0.24)
	tubeH := rotorH - plateT*2.2
	tubeMidY := rotorBot + rotorH*0.5

	// Active bay faces +Z (angle = pi/2 so sin(ang)=1, cos(ang)=0) for clean inspection.
	baseAngle := math.Pi * 0.5
	activeBay := 0
	maxExtend := outerR * 0.44

	dropPts := make([][3]float64, bays)
	for i := 0; i < bays; i++ {
		ang := baseAngle + float64(i)*2.0*math.Pi/float64(bays)
		dirX, dirZ := math.Cos(ang), math.Sin(ang)

		// Radial structural stanchion arm from core to outer rim.
		armT := mcrprTranslate(dirX*outerR*0.5, rotorBot+plateT*0.9, dirZ*outerR*0.5).then(mcrprRotY(-ang))
		b.frame.addBox(armT, outerR*0.72, plateT*0.45, tubeR*0.45)

		ext := 0.0
		if i == activeBay {
			ext = opts.Open * maxExtend
		}
		radPos := tubeOrbitR + ext
		tx, tz := dirX*radPos, dirZ*radPos
		dropPts[i] = [3]float64{dirX * tubeOrbitR, rotorTop, dirZ * tubeOrbitR}

		// Extended radial slide rail when active bay is pulled out.
		if ext > 0.01 {
			railMid := tubeOrbitR + ext*0.5
			railT := mcrprTranslate(dirX*railMid, rotorBot+plateT*1.15, dirZ*railMid).then(mcrprRotY(-ang))
			b.trim.addBox(railT, ext+tubeR, 0.04, tubeR*0.35)
		}

		// Lower and upper cryogenic seal caps.
		capH := math.Max(tubeH*0.07, 0.08)
		b.hull.addCylinder(mcrprTranslate(tx, rotorBot+plateT+capH*0.5, tz), tubeR*1.12, tubeR*1.06, capH, 16, true, true)
		b.hull.addCylinder(mcrprTranslate(tx, rotorTop-plateT-capH*0.5, tz), tubeR*1.06, tubeR*1.12, capH, 16, true, true)
		b.trim.addTorusRing(mcrprTranslate(tx, rotorBot+plateT+capH, tz), tubeR*1.08, tubeR*0.09, 16, 6)
		b.trim.addTorusRing(mcrprTranslate(tx, rotorTop-plateT-capH, tz), tubeR*1.08, tubeR*0.09, 16, 6)

		// Translucent frosted cylindrical viewport shell.
		glassH := tubeH - capH*2.0
		b.canopy.addCylinder(mcrprTranslate(tx, tubeMidY, tz), tubeR, tubeR, glassH, 16, false, false)

		// Internal sample tube rack trays & central specimen stem visible inside frosted cylinder.
		b.liner.addCylinder(mcrprTranslate(tx, tubeMidY, tz), tubeR*0.18, tubeR*0.18, glassH*0.92, 10, true, true)
		trayLevels := 4
		for lv := 0; lv < trayLevels; lv++ {
			frac := (float64(lv) + 0.5) / float64(trayLevels)
			ly := (rotorBot + plateT + capH) + frac*glassH
			b.liner.addCylinder(mcrprTranslate(tx, ly, tz), tubeR*0.72, tubeR*0.72, 0.025, 12, true, true)
		}

		// Protective vertical cage bars around the frosted cylinder (3 bars).
		for k := 0; k < 3; k++ {
			barAng := ang + float64(k)*2.0*math.Pi/3.0 + math.Pi/3.0
			bx := tx + math.Cos(barAng)*tubeR*1.10
			bz := tz + math.Sin(barAng)*tubeR*1.10
			b.frame.addCylinder(mcrprTranslate(bx, tubeMidY, bz), 0.018, 0.018, glassH+capH, 6, true, true)
		}

		// Outer biometric status strip facing radially outward.
		stripR := radPos + tubeR*1.14
		// Local +Z should point radially outward along (dirX, 0, dirZ).
		// RotY(a) maps +Z (0,0,1) -> (sin(a), 0, cos(a)). So sin(a)=dirX, cos(a)=dirZ -> a = atan2(dirX, dirZ).
		outYaw := math.Atan2(dirX, dirZ)
		stripT := mcrprTranslate(dirX*stripR, tubeMidY, dirZ*stripR).then(mcrprRotY(outYaw))
		mcrprAddBiometricStrip(b, stripT, 0.055, glassH*0.42, 0.035, opts.Lit)

		// Interior frost glow core when lit.
		if opts.Lit {
			b.cryoGlow.addCylinder(mcrprTranslate(tx, tubeMidY, tz), tubeR*0.24, tubeR*0.24, glassH*0.82, 10, false, false)
		}
	}

	// Overhead radial cryo-coolant manifold ring, central regulator hub, pressure gauges & valves.
	pipeR := math.Min(manifoldH*0.14, 0.052)
	ringY := rotorTop + manifoldH*0.52
	ringR := tubeOrbitR

	// Central pressure dome & feed stack.
	b.hull.addCylinder(mcrprTranslate(0, rotorTop+manifoldH*0.42, 0), coreR*1.05, coreR*0.72, manifoldH*0.76, 16, true, true)
	b.trim.addTorusRing(mcrprTranslate(0, rotorTop+manifoldH*0.80, 0), coreR*0.72, pipeR*0.8, 16, 6)

	// Main circular overhead coolant manifold ring.
	b.cryopipe.addTorusRing(mcrprTranslate(0, ringY, 0), ringR, pipeR, 24, 8)
	// Radial spoke pipes from central dome to manifold ring + vertical drops to each bay.
	for i := 0; i < bays; i++ {
		p := dropPts[i]
		b.cryopipe.addPipe([3]float64{0, ringY, 0}, [3]float64{p[0], ringY, p[2]}, pipeR*0.78, 8)
		b.cryopipe.addPipe([3]float64{p[0], ringY, p[2]}, [3]float64{p[0], rotorTop - plateT*0.4, p[2]}, pipeR*0.68, 8)
		b.trim.addCylinder(mcrprTranslate(p[0], rotorTop+pipeR*0.5, p[2]), pipeR*1.15, pipeR*1.15, pipeR*0.8, 10, true, true)
	}

	// 3 radial overhead pressure gauges facing outward around the manifold ring.
	gaugeR := math.Max(pipeR*1.85, 0.055)
	for g := 0; g < 3; g++ {
		gAng := baseAngle + float64(g)*2.0*math.Pi/3.0
		gx, gz := math.Cos(gAng)*ringR, math.Sin(gAng)*ringR
		outYaw := math.Atan2(math.Cos(gAng), math.Sin(gAng))
		gT := mcrprTranslate(gx, ringY+pipeR+gaugeR*1.35, gz).then(mcrprRotY(outYaw))
		mcrprAddPressureGauge(b, gT, gaugeR, rng.rangeF(-math.Pi*0.65, math.Pi*0.65))
	}

	// 2 overhead shutoff valve handwheels on opposite flanks of the ring.
	for _, side := range []float64{-1, 1} {
		vT := mcrprTranslate(side*(ringR+pipeR*1.9), ringY, 0).then(mcrprRotZ(-side * math.Pi * 0.5))
		mcrprAddValveWheel(b, vT, pipeR*2.5)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Deep-Space Colony Pod Bay Array ("colony")
// -----------------------------------------------------------------------------

func mcrprBuildColony(b *mcrprBuckets, opts mcrprOptions, rng *mcrprRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	bays := opts.Bays

	plinthH := math.Min(H*0.09, 0.22)
	manifoldH := math.Min(H*0.16, 0.42)
	gantryTop := H - manifoldH
	podZoneH := gantryTop - plinthH

	// Modular deck catwalk plinth with front boarding step & floor coolant conduits.
	b.frame.addBox(mcrprTranslate(0, plinthH*0.5, 0), W, plinthH, D)
	b.hull.addBox(mcrprTranslate(0, plinthH*0.28, D*0.5+0.07), W*0.92, plinthH*0.52, 0.14)
	// Under-deck floor coolant conduit pipes running along X.
	b.cryopipe.addPipe([3]float64{-W * 0.46, plinthH + 0.03, -D * 0.36}, [3]float64{W * 0.46, plinthH + 0.03, -D * 0.36}, 0.032, 10)
	b.cryopipe.addPipe([3]float64{-W * 0.46, plinthH + 0.03, D * 0.38}, [3]float64{W * 0.46, plinthH + 0.03, D * 0.38}, 0.026, 10)

	// Rear structural gantry spine and end columns supporting the overhead service bridge.
	colW := math.Max(W*0.035, 0.10)
	rearZ := -D*0.5 + colW*0.8
	for _, side := range []float64{-1, 1} {
		cx := side * (W*0.5 - colW*0.55)
		b.frame.addBox(mcrprTranslate(cx, plinthH+podZoneH*0.5, rearZ), colW, podZoneH, colW*1.2)
		// Forward cantilevered gantry arm at top.
		b.frame.addBox(mcrprTranslate(cx, gantryTop-colW*0.45, -D*0.12), colW*0.9, colW*0.9, D*0.66)
	}
	// Rear utility spine bulkhead panel.
	b.hull.addBox(mcrprTranslate(0, plinthH+podZoneH*0.5, rearZ-colW*0.35), W-colW*1.6, podZoneH*0.94, colW*0.5)
	// Overhead gantry bridge beam.
	b.frame.addBox(mcrprTranslate(0, gantryTop-colW*0.45, -D*0.24), W, colW*0.9, colW*1.3)

	// Side-by-side reclined colony sleeper pods arrayed along X.
	usableW := W - colW*2.6
	baySpacing := usableW / float64(bays)
	podW := math.Min(baySpacing*0.82, 0.88)
	podLen := math.Min(D*0.76, podZoneH*0.96)
	podTilt := -0.36 // reclined back toward -Z (head higher at -Z, foot lower at +Z)

	activeBay := rng.intn(bays)
	dropXs := make([]float64, bays)

	for i := 0; i < bays; i++ {
		cx := -usableW*0.5 + (float64(i)+0.5)*baySpacing
		dropXs[i] = cx

		// Cantilevered hydraulic pedestal base.
		pedH := podZoneH * 0.28
		b.frame.addBox(mcrprTranslate(cx, plinthH+pedH*0.5, 0.02), podW*0.52, pedH, podLen*0.42)
		b.trim.addCylinder(mcrprTranslate(cx, plinthH+pedH*0.55, -podLen*0.18), 0.045, 0.045, pedH*0.95, 10, true, true)

		// Slide forward slightly if this is the active bay.
		cradleSlide := 0.0
		canopyOpenAng := 0.0
		if i == activeBay {
			cradleSlide = opts.Open * (D * 0.14)
			canopyOpenAng = opts.Open * (math.Pi * 0.32) // clamshell opens upward ~58 deg
		}

		// Local coordinate frame of the reclined sleeper pod.
		podCenterY := plinthH + pedH + podZoneH*0.22
		podT := mcrprTranslate(cx, podCenterY, 0.04+cradleSlide).then(mcrprRotX(podTilt))

		shellH := math.Min(podZoneH*0.18, 0.28)
		canopyH := math.Min(podZoneH*0.24, 0.36)

		// Sculpted lower sleeper hull coffin.
		b.hull.addBox(podT, podW, shellH, podLen)
		// Head and foot armored bulkheads.
		b.hull.addBox(podT.then(mcrprTranslate(0, shellH*0.55, -podLen*0.46)), podW*0.94, shellH*0.9, podLen*0.10)
		b.hull.addBox(podT.then(mcrprTranslate(0, shellH*0.35, podLen*0.46)), podW*0.88, shellH*0.7, podLen*0.09)

		// Ergonomic interior sleeper liner, headrest bolster, and torso cushion.
		b.liner.addBox(podT.then(mcrprTranslate(0, shellH*0.54, 0)), podW*0.82, shellH*0.24, podLen*0.84)
		b.liner.addBox(podT.then(mcrprTranslate(0, shellH*0.72, -podLen*0.30)), podW*0.44, shellH*0.30, podLen*0.18)
		for _, side := range []float64{-1, 1} {
			b.liner.addBox(podT.then(mcrprTranslate(side*podW*0.36, shellH*0.66, 0.02)), podW*0.10, shellH*0.28, podLen*0.76)
		}

		// Hinged clamshell translucent frosted viewport canopy pivoting at the head (-Z) end.
		hingeLocal := mcrprTranslate(0, shellH*0.56, -podLen*0.42)
		canopyPivot := podT.then(hingeLocal).then(mcrprRotX(-canopyOpenAng))
		canopyLocal := canopyPivot.then(mcrprTranslate(0, 0, podLen*0.42))
		b.canopy.addArchedCanopy(canopyLocal, podW*0.88, canopyH, podLen*0.84, 12)

		// Canopy structural arch ribs & front latch bar.
		for _, zFrac := range []float64{-0.36, 0.0, 0.36} {
			b.trim.addBox(canopyLocal.then(mcrprTranslate(0, canopyH*0.96, zFrac*podLen*0.82)), podW*0.34, 0.025, 0.04)
		}
		b.trim.addBox(canopyLocal.then(mcrprTranslate(0, 0.02, podLen*0.41)), podW*0.52, 0.035, 0.045)

		// Rear umbilical coolant hose from gantry down into pod head unit.
		headWorld := podT.point3(0, shellH*0.4, -podLen*0.48)
		b.cryopipe.addPipe([3]float64{cx, gantryTop - colW*0.45, -D * 0.24}, headWorld, 0.026, 8)

		// Foot-end biometric telemetry pedestal & glowing status strip.
		footZ := D*0.42 + cradleSlide*0.4
		b.frame.addBox(mcrprTranslate(cx, plinthH+0.34, footZ), podW*0.42, 0.68, 0.07)
		b.gaugeFace.addBox(mcrprTranslate(cx, plinthH+0.54, footZ+0.035), podW*0.34, 0.20, 0.02)
		mcrprAddBiometricStrip(b, mcrprTranslate(cx, plinthH+0.26, footZ+0.04), podW*0.30, 0.22, 0.03, opts.Lit)

		// Interior sleeper chamber frost light & overhead bay status bar when lit.
		if opts.Lit {
			b.cryoGlow.addBox(canopyLocal.then(mcrprTranslate(0, canopyH*0.84, 0)), podW*0.14, 0.018, podLen*0.66)
			b.cryoGlow.addBox(mcrprTranslate(cx, gantryTop-colW*0.95, -D*0.14), podW*0.62, 0.025, 0.06)
		}
	}

	// Overhead cryo-coolant manifold pipes & pressure gauges atop the gantry.
	pipeR := math.Min(manifoldH*0.15, 0.055)
	mcrprAddOverheadManifold(b, rng, W*0.90, gantryTop+pipeR*2.0, -D*0.24, pipeR, dropXs, gantryTop-colW*0.45)
}

// -----------------------------------------------------------------------------
// Material presets & scene construction
// -----------------------------------------------------------------------------

type mcrprPalette struct {
	hull      [3]float32
	hullR     float32
	hullM     float32
	frame     [3]float32
	frameR    float32
	frameM    float32
	pipe      [3]float32
	pipeR     float32
	pipeM     float32
	trim      [3]float32
	trimR     float32
	trimM     float32
	liner     [3]float32
	canopy    [3]float32
	canopyA   float32
	canopyR   float32
	gaugeFace [3]float32
	bioColor  [3]float32
	bioEm     math3d.Vec3
	cryoColor [3]float32
	cryoEm    math3d.Vec3
}

func mcrprMaterialPalette(preset string, lit bool) mcrprPalette {
	var p mcrprPalette
	switch preset {
	case mcrprMatIndustrial:
		p = mcrprPalette{
			hull:      [3]float32{0.34, 0.37, 0.39},
			hullR:     0.58,
			hullM:     0.42,
			frame:     [3]float32{0.15, 0.16, 0.18},
			frameR:    0.52,
			frameM:    0.72,
			pipe:      [3]float32{0.58, 0.66, 0.70},
			pipeR:     0.36,
			pipeM:     0.78,
			trim:      [3]float32{0.74, 0.56, 0.24},
			trimR:     0.32,
			trimM:     0.86,
			liner:     [3]float32{0.22, 0.24, 0.26},
			canopy:    [3]float32{0.72, 0.86, 0.90},
			canopyA:   0.44,
			canopyR:   0.26,
			gaugeFace: [3]float32{0.92, 0.90, 0.82},
			bioColor:  [3]float32{0.96, 0.68, 0.16},
			bioEm:     math3d.Vec3{X: 1.55, Y: 0.95, Z: 0.18},
			cryoColor: [3]float32{0.35, 0.88, 0.95},
			cryoEm:    math3d.Vec3{X: 0.32, Y: 1.15, Z: 1.45},
		}
	case mcrprMatColony:
		p = mcrprPalette{
			hull:      [3]float32{0.82, 0.85, 0.88},
			hullR:     0.38,
			hullM:     0.18,
			frame:     [3]float32{0.19, 0.24, 0.32},
			frameR:    0.44,
			frameM:    0.64,
			pipe:      [3]float32{0.64, 0.78, 0.86},
			pipeR:     0.30,
			pipeM:     0.76,
			trim:      [3]float32{0.70, 0.74, 0.78},
			trimR:     0.28,
			trimM:     0.88,
			liner:     [3]float32{0.26, 0.34, 0.42},
			canopy:    [3]float32{0.76, 0.92, 0.98},
			canopyA:   0.40,
			canopyR:   0.22,
			gaugeFace: [3]float32{0.90, 0.95, 0.98},
			bioColor:  [3]float32{0.18, 0.94, 0.64},
			bioEm:     math3d.Vec3{X: 0.16, Y: 1.45, Z: 0.82},
			cryoColor: [3]float32{0.44, 0.90, 1.00},
			cryoEm:    math3d.Vec3{X: 0.38, Y: 1.20, Z: 1.65},
		}
	case mcrprMatDerelict:
		p = mcrprPalette{
			hull:      [3]float32{0.28, 0.27, 0.25},
			hullR:     0.78,
			hullM:     0.38,
			frame:     [3]float32{0.16, 0.13, 0.12},
			frameR:    0.74,
			frameM:    0.58,
			pipe:      [3]float32{0.38, 0.42, 0.41},
			pipeR:     0.66,
			pipeM:     0.62,
			trim:      [3]float32{0.46, 0.34, 0.22},
			trimR:     0.58,
			trimM:     0.72,
			liner:     [3]float32{0.18, 0.19, 0.20},
			canopy:    [3]float32{0.62, 0.70, 0.72},
			canopyA:   0.52,
			canopyR:   0.38,
			gaugeFace: [3]float32{0.76, 0.72, 0.62},
			bioColor:  [3]float32{0.95, 0.34, 0.16},
			bioEm:     math3d.Vec3{X: 1.40, Y: 0.36, Z: 0.14},
			cryoColor: [3]float32{0.52, 0.76, 0.80},
			cryoEm:    math3d.Vec3{X: 0.30, Y: 0.68, Z: 0.82},
		}
	default: // mcrprMatStarship
		p = mcrprPalette{
			hull:      [3]float32{0.72, 0.76, 0.80},
			hullR:     0.42,
			hullM:     0.32,
			frame:     [3]float32{0.18, 0.20, 0.24},
			frameR:    0.46,
			frameM:    0.76,
			pipe:      [3]float32{0.68, 0.82, 0.88},
			pipeR:     0.30,
			pipeM:     0.82,
			trim:      [3]float32{0.78, 0.80, 0.84},
			trimR:     0.26,
			trimM:     0.90,
			liner:     [3]float32{0.20, 0.25, 0.30},
			canopy:    [3]float32{0.74, 0.90, 0.96},
			canopyA:   0.42,
			canopyR:   0.24,
			gaugeFace: [3]float32{0.92, 0.96, 0.98},
			bioColor:  [3]float32{0.14, 0.92, 0.86},
			bioEm:     math3d.Vec3{X: 0.14, Y: 1.45, Z: 1.35},
			cryoColor: [3]float32{0.42, 0.88, 1.00},
			cryoEm:    math3d.Vec3{X: 0.36, Y: 1.15, Z: 1.60},
		}
	}
	if !lit {
		p.bioEm = math3d.Vec3{}
		p.cryoEm = math3d.Vec3{}
	}
	return p
}

func mcrprBuildScene(opts mcrprOptions) (*scenemodel.Built, mcrprReport, error) {
	b := mcrprNewBuckets()
	rng := mcrprNewRNG(opts.Seed)

	switch opts.Style {
	case mcrprStyleWallbank:
		mcrprBuildWallbank(b, opts, rng)
	case mcrprStyleCarousel:
		mcrprBuildCarousel(b, opts, rng)
	case mcrprStyleColony:
		mcrprBuildColony(b, opts, rng)
	default:
		return nil, mcrprReport{}, fmt.Errorf("gen mesh cryopodrack: unsupported style %q", opts.Style)
	}

	// Ground all geometry cleanly on y = 0.
	minY := float32(math.Inf(1))
	for _, sub := range b.all() {
		for _, v := range sub.positions {
			if v.Y < minY {
				minY = v.Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && minY != 0 {
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	pal := mcrprMaterialPalette(opts.Material, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}
	canopyMat := scenemodel.Material{
		Name:         "cryorack_frosted_canopy",
		BaseColor:    math3d.Vec4{X: pal.canopy[0], Y: pal.canopy[1], Z: pal.canopy[2], W: pal.canopyA},
		Roughness:    pal.canopyR,
		Metallic:     0.04,
		Transmission: 0.62,
		IOR:          1.48,
		AlphaMode:    render3d.AlphaBlend,
		DoubleSided:  true,
	}

	type mcrprSpecMat struct {
		mesh *mcrprSubmesh
		mat  scenemodel.Material
	}
	specs := []mcrprSpecMat{
		{b.hull, makeMat("cryorack_hull_plating", pal.hull, pal.hullR, pal.hullM, math3d.Vec3{})},
		{b.frame, makeMat("cryorack_structural_frame", pal.frame, pal.frameR, pal.frameM, math3d.Vec3{})},
		{b.cryopipe, makeMat("cryorack_coolant_manifold", pal.pipe, pal.pipeR, pal.pipeM, math3d.Vec3{})},
		{b.trim, makeMat("cryorack_hardware_trim", pal.trim, pal.trimR, pal.trimM, math3d.Vec3{})},
		{b.liner, makeMat("cryorack_pod_liner", pal.liner, 0.72, 0.08, math3d.Vec3{})},
		{b.canopy, canopyMat},
		{b.gaugeFace, makeMat("cryorack_gauge_dial", pal.gaugeFace, 0.22, 0.05, math3d.Vec3{})},
		{b.bioGlow, makeMat("cryorack_biometric_strip", pal.bioColor, 0.18, 0.04, pal.bioEm)},
		{b.cryoGlow, makeMat("cryorack_coolant_glow", pal.cryoColor, 0.20, 0.04, pal.cryoEm)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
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
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cryo_pod_rack")
	if err := root.AddChild(node); err != nil {
		return nil, mcrprReport{}, fmt.Errorf("gen mesh cryopodrack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cryo_pod_rack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cryo_pod_rack",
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

	rep := mcrprReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Bays:        opts.Bays,
		Open:        opts.Open,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mcrprCleanVec3(bMin),
		BoundsMax:   mcrprCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrprWriteGLB(outPath string, opts mcrprOptions) (mcrprReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrprReport{}, errors.New("gen mesh cryopodrack: output path is required")
	}
	built, rep, err := mcrprBuildScene(opts)
	if err != nil {
		return mcrprReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrprReport{}, fmt.Errorf("gen mesh cryopodrack: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrprReport{}, fmt.Errorf("gen mesh cryopodrack: mkdir: %w", err)
	}
	if err := mcrprWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrprReport{}, fmt.Errorf("gen mesh cryopodrack: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mcrprWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcryopodrack-*.tmp")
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

func mcrprCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
