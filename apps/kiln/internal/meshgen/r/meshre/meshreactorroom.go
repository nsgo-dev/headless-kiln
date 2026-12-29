package meshre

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
	mrrkDefaultStyle    = "fusion"
	mrrkDefaultWidth    = 12.0
	mrrkDefaultDepth    = 12.0
	mrrkDefaultHeight   = 8.0
	mrrkDefaultRings    = 6
	mrrkDefaultCatwalks = true
	mrrkDefaultSeed     = int64(1)

	mrrkMinWidth  = 6.0
	mrrkMaxWidth  = 40.0
	mrrkMinDepth  = 6.0
	mrrkMaxDepth  = 40.0
	mrrkMinHeight = 4.0
	mrrkMaxHeight = 24.0
	mrrkMinRings  = 3
	mrrkMaxRings  = 16
)

var MeshreactorroomCommand = &clikit.Command{
	Name:    "meshreactorroom",
	Summary: "Generate procedural sci-fi reactor room GLBs (fusion, tokamak, fission)",
	Define:  mrrkDefine,
}

type mrrkOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Rings    int
	Catwalks bool
	Seed     int64
}

type mrrkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Rings     int        `json:"rings"`
	Catwalks  bool       `json:"catwalks"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrrkResult struct {
	clikit.Result
	mrrkReport
}

func mrrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		rings    int
		catwalks bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrrkDefaultStyle, "reactor room `style`: fusion, tokamak, or fission; kiln gen mesh reactorcore makes the reactor alone")
	fs.Float64Var(&width, "width", mrrkDefaultWidth, "chamber interior `width` in meters (6.0..40.0)")
	fs.Float64Var(&depth, "depth", mrrkDefaultDepth, "chamber interior `depth` in meters (6.0..40.0)")
	fs.Float64Var(&height, "height", mrrkDefaultHeight, "chamber interior `height` in meters (4.0..24.0)")
	fs.IntVar(&rings, "rings", mrrkDefaultRings, "containment rings, toroidal coils, or fuel-rod rows `count` (3..16)")
	fs.BoolVar(&catwalks, "catwalks", mrrkDefaultCatwalks, "include elevated grated catwalks, guardrails, and monitoring console")
	fs.Int64Var(&seed, "seed", mrrkDefaultSeed, "deterministic PRNG `seed` for structural and console variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh reactorroom takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh reactorroom needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "fusion", "tokamak", "fission":
		default:
			return clikit.Usagef("-style must be fusion, tokamak, or fission, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mrrkMinWidth || width > mrrkMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mrrkMinWidth, mrrkMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mrrkMinDepth || depth > mrrkMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mrrkMinDepth, mrrkMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mrrkMinHeight || height > mrrkMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mrrkMinHeight, mrrkMaxHeight, height)
		}
		if rings < mrrkMinRings || rings > mrrkMaxRings {
			return clikit.Usagef("-rings must be in [%d, %d], got %d", mrrkMinRings, mrrkMaxRings, rings)
		}

		opts := mrrkOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Rings:    rings,
			Catwalks: catwalks,
			Seed:     seed,
		}

		rep, err := mrrkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrrkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshreactorroom"},
			mrrkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, rings=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Rings, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mrrkRNG struct {
	state uint64
}

func mrrkNewRNG(seed int64) *mrrkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrrkRNG{state: s}
}

func (r *mrrkRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mrrkRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mrrkRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mrrkTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mrrkIdentity() mrrkTransform {
	return mrrkTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mrrkTranslate(x, y, z float64) mrrkTransform {
	t := mrrkIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mrrkRotX(rad float64) mrrkTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mrrkTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mrrkRotY(rad float64) mrrkTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mrrkTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mrrkRotZ(rad float64) mrrkTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mrrkTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mrrkTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mrrkTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mrrkTransform) then(local mrrkTransform) mrrkTransform {
	return mrrkTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mrrkTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mrrkTransform) normal(x, y, z float64) math3d.Vec3 {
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

type mrrkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrrkBuckets struct {
	steel     *mrrkSubmesh
	concrete  *mrrkSubmesh
	grating   *mrrkSubmesh
	copper    *mrrkSubmesh
	hazard    *mrrkSubmesh
	chrome    *mrrkSubmesh
	plasma    *mrrkSubmesh
	indicator *mrrkSubmesh
}

func mrrkNewBuckets() *mrrkBuckets {
	return &mrrkBuckets{
		steel:     &mrrkSubmesh{},
		concrete:  &mrrkSubmesh{},
		grating:   &mrrkSubmesh{},
		copper:    &mrrkSubmesh{},
		hazard:    &mrrkSubmesh{},
		chrome:    &mrrkSubmesh{},
		plasma:    &mrrkSubmesh{},
		indicator: &mrrkSubmesh{},
	}
}

func (b *mrrkBuckets) all() []*mrrkSubmesh {
	return []*mrrkSubmesh{
		b.steel, b.concrete, b.grating, b.copper,
		b.hazard, b.chrome, b.plasma, b.indicator,
	}
}

func (m *mrrkSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mrrkSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mrrkSubmesh) addBox(t mrrkTransform, sx, sy, sz float64) {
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

func (m *mrrkSubmesh) addCylinder(t mrrkTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

func (m *mrrkSubmesh) addRing(t mrrkTransform, innerR, outerR, height float64, segs int, arcStart, arcEnd float64) {
	if outerR <= innerR+1e-6 || height <= 1e-6 || arcEnd <= arcStart+1e-6 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	arc := arcEnd - arcStart
	full := math.Abs(arc-2.0*math.Pi) < 1e-4

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := arcStart + u0*arc
		a1 := arcStart + u1*arc
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Outer wall
		nOut := t.normal((c0+c1)*0.5, 0, (s0+s1)*0.5)
		m.addQuad(
			t.point(c0*outerR, -hy, s0*outerR), t.point(c0*outerR, hy, s0*outerR),
			t.point(c1*outerR, hy, s1*outerR), t.point(c1*outerR, -hy, s1*outerR),
			nOut, float32(u0), 0, float32(u1), float32(height),
		)
		// Inner wall
		nIn := t.normal(-(c0+c1)*0.5, 0, -(s0+s1)*0.5)
		m.addQuad(
			t.point(c1*innerR, -hy, s1*innerR), t.point(c1*innerR, hy, s1*innerR),
			t.point(c0*innerR, hy, s0*innerR), t.point(c0*innerR, -hy, s0*innerR),
			nIn, float32(u0), 0, float32(u1), float32(height),
		)
		// Top annular face
		nTop := t.normal(0, 1, 0)
		m.addQuad(
			t.point(c0*innerR, hy, s0*innerR), t.point(c1*innerR, hy, s1*innerR),
			t.point(c1*outerR, hy, s1*outerR), t.point(c0*outerR, hy, s0*outerR),
			nTop, float32(u0), 0, float32(u1), float32(outerR-innerR),
		)
		// Bottom annular face
		nBot := t.normal(0, -1, 0)
		m.addQuad(
			t.point(c0*outerR, -hy, s0*outerR), t.point(c1*outerR, -hy, s1*outerR),
			t.point(c1*innerR, -hy, s1*innerR), t.point(c0*innerR, -hy, s0*innerR),
			nBot, float32(u0), 0, float32(u1), float32(outerR-innerR),
		)
	}

	if !full {
		c0, s0 := math.Cos(arcStart), math.Sin(arcStart)
		nStart := t.normal(s0, 0, -c0)
		m.addQuad(
			t.point(c0*outerR, -hy, s0*outerR), t.point(c0*innerR, -hy, s0*innerR),
			t.point(c0*innerR, hy, s0*innerR), t.point(c0*outerR, hy, s0*outerR),
			nStart, float32(outerR-innerR), 0, 0, float32(height),
		)
		c1, s1 := math.Cos(arcEnd), math.Sin(arcEnd)
		nEnd := t.normal(-s1, 0, c1)
		m.addQuad(
			t.point(c1*innerR, -hy, s1*innerR), t.point(c1*outerR, -hy, s1*outerR),
			t.point(c1*outerR, hy, s1*outerR), t.point(c1*innerR, hy, s1*innerR),
			nEnd, float32(outerR-innerR), 0, 0, float32(height),
		)
	}
}

func (m *mrrkSubmesh) addTorus(t mrrkTransform, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	baseIdx := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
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
			m.addVertex(t.point(px, py, pz), t.normal(nx, ny, nz), float32(u*4.0), float32(v))
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := baseIdx + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.indices = append(m.indices, i0, i3, i2, i0, i1, i3)
		}
	}
}

func mrrkVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mrrkVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mrrkVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mrrkVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mrrkVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func (m *mrrkSubmesh) addTube(t mrrkTransform, pts [][3]float64, radius float64, radialSegs int, closed bool) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	if radialSegs < 4 {
		radialSegs = 4
	}
	path := pts
	if closed {
		path = make([][3]float64, len(pts)+1)
		copy(path, pts)
		path[len(pts)] = pts[0]
	}

	nPts := len(path)
	baseIdx := uint32(len(m.positions))
	stride := uint32(radialSegs + 1)

	for i := 0; i < nPts; i++ {
		var tan [3]float64
		switch {
		case closed && (i == 0 || i == nPts-1):
			tan = mrrkVecNorm(mrrkVecSub(path[1], path[nPts-2]))
		case i == 0:
			tan = mrrkVecNorm(mrrkVecSub(path[1], path[0]))
		case i == nPts-1:
			tan = mrrkVecNorm(mrrkVecSub(path[nPts-1], path[nPts-2]))
		default:
			tan = mrrkVecNorm(mrrkVecSub(path[i+1], path[i-1]))
		}
		ref := [3]float64{0, 1, 0}
		if math.Abs(tan[1]) > 0.92 {
			ref = [3]float64{1, 0, 0}
		}
		side := mrrkVecNorm(mrrkVecCross(tan, ref))
		up := mrrkVecNorm(mrrkVecCross(side, tan))
		vCoord := float32(i) / float32(nPts-1)

		for j := 0; j <= radialSegs; j++ {
			u := float64(j) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mrrkVecAdd(mrrkVecScale(side, ca), mrrkVecScale(up, sa))
			pos := mrrkVecAdd(path[i], mrrkVecScale(dir, radius))
			m.addVertex(t.point(pos[0], pos[1], pos[2]), t.normal(dir[0], dir[1], dir[2]), float32(u), vCoord)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			i0 := baseIdx + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.indices = append(m.indices, i0, i3, i1, i0, i2, i3)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared reactor room assemblies
// -----------------------------------------------------------------------------

func mrrkAddConsole(b *mrrkBuckets, t mrrkTransform, rng *mrrkRNG) {
	// Pedestal & angled desk body
	b.steel.addBox(t.then(mrrkTranslate(0, 0.48, 0)), 1.7, 0.96, 0.72)
	b.steel.addBox(t.then(mrrkTranslate(0, 0.98, 0.06)).then(mrrkRotX(-0.28)), 1.76, 0.14, 0.68)
	// Side trim brackets
	b.hazard.addBox(t.then(mrrkTranslate(-0.88, 0.50, 0)), 0.08, 0.98, 0.76)
	b.hazard.addBox(t.then(mrrkTranslate(0.88, 0.50, 0)), 0.08, 0.98, 0.76)
	// Raised monitor hood
	b.steel.addBox(t.then(mrrkTranslate(0, 1.32, -0.22)).then(mrrkRotX(0.18)), 1.66, 0.56, 0.14)
	// Twin glowing telemetry displays
	b.indicator.addBox(t.then(mrrkTranslate(-0.38, 1.32, -0.14)).then(mrrkRotX(0.18)), 0.66, 0.38, 0.04)
	b.indicator.addBox(t.then(mrrkTranslate(0.38, 1.32, -0.14)).then(mrrkRotX(0.18)), 0.66, 0.38, 0.04)
	// Desk keypad and status indicator cluster
	for i := 0; i < 5; i++ {
		x := -0.56 + float64(i)*0.28
		h := 0.04 + rng.rangeFloat(0.0, 0.03)
		b.indicator.addBox(t.then(mrrkTranslate(x, 1.07, 0.12)).then(mrrkRotX(-0.28)), 0.16, h, 0.12)
	}
}

func mrrkAddRailingSegment(b *mrrkBuckets, x0, z0, x1, z1, baseY, railH float64) {
	dx, dz := x1-x0, z1-z0
	length := math.Hypot(dx, dz)
	if length < 0.15 {
		return
	}
	ang := math.Atan2(-dz, dx)
	midX, midZ := (x0+x1)*0.5, (z0+z1)*0.5
	rt := mrrkTranslate(midX, baseY, midZ).then(mrrkRotY(ang))

	// Top rail, mid rail, kickplate
	b.hazard.addBox(rt.then(mrrkTranslate(0, railH, 0)), length, 0.055, 0.055)
	b.hazard.addBox(rt.then(mrrkTranslate(0, railH*0.52, 0)), length, 0.04, 0.04)
	b.steel.addBox(rt.then(mrrkTranslate(0, 0.07, 0)), length, 0.14, 0.04)

	// Vertical stanchion posts
	posts := int(math.Max(2, math.Ceil(length/1.35)+1))
	for i := 0; i < posts; i++ {
		u := float64(i) / float64(posts-1)
		px := -length*0.5 + u*length
		b.hazard.addBox(rt.then(mrrkTranslate(px, railH*0.5, 0)), 0.055, railH, 0.055)
	}
}

func mrrkAddCurvedRailing(b *mrrkBuckets, radius, baseY, railH, arcStart, arcEnd float64, segs int) {
	if segs < 3 || arcEnd <= arcStart+1e-4 {
		return
	}
	arc := arcEnd - arcStart
	for i := 0; i < segs; i++ {
		a0 := arcStart + float64(i)/float64(segs)*arc
		a1 := arcStart + float64(i+1)/float64(segs)*arc
		mrrkAddRailingSegment(b, math.Cos(a0)*radius, math.Sin(a0)*radius, math.Cos(a1)*radius, math.Sin(a1)*radius, baseY, railH)
	}
}

func mrrkAddStaircase(b *mrrkBuckets, t mrrkTransform, width, rise, run float64) {
	steps := int(math.Max(6, math.Round(rise/0.24)))
	stepH := rise / float64(steps)
	stepD := run / float64(steps)
	for i := 0; i < steps; i++ {
		y := stepH*0.5 + float64(i)*stepH
		z := stepD*0.5 + float64(i)*stepD
		b.grating.addBox(t.then(mrrkTranslate(0, y, z)), width, 0.05, stepD*0.92)
	}
	// Twin angled steel stringers and handrails
	diag := math.Hypot(rise, run)
	pitch := math.Atan2(rise, run)
	st := t.then(mrrkTranslate(0, rise*0.5, run*0.5)).then(mrrkRotX(-pitch))
	b.steel.addBox(st.then(mrrkTranslate(-width*0.5-0.04, 0, 0)), 0.08, 0.22, diag)
	b.steel.addBox(st.then(mrrkTranslate(width*0.5+0.04, 0, 0)), 0.08, 0.22, diag)
	b.hazard.addBox(st.then(mrrkTranslate(-width*0.5-0.04, 0.95, 0)), 0.05, 0.05, diag)
	b.hazard.addBox(st.then(mrrkTranslate(width*0.5+0.04, 0.95, 0)), 0.05, 0.05, diag)
}

// -----------------------------------------------------------------------------
// Style 1: Fusion — Starship Fusion Reactor Core Bay
// -----------------------------------------------------------------------------

func mrrkBuildFusion(b *mrrkBuckets, opts mrrkOptions, rng *mrrkRNG) {
	rad := math.Min(opts.Width, opts.Depth) * 0.5
	h := opts.Height
	pitR := rad * 0.38
	floorH := 0.36
	pitDepth := 0.55

	// Sub-floor concrete foundation + recessed circular pit floor
	b.concrete.addCylinder(mrrkTranslate(0, -pitDepth*0.5, 0), rad*1.02, rad*1.02, pitDepth, 24, true, true)
	// Main circular deck slab with central pit cutout
	b.steel.addRing(mrrkTranslate(0, floorH*0.5, 0), pitR, rad, floorH, 24, 0, 2*math.Pi)
	// Hazard curb ring around the reactor pit
	b.hazard.addRing(mrrkTranslate(0, floorH+0.06, 0), pitR-0.04, pitR+0.18, 0.12, 24, 0, 2*math.Pi)
	// Pit inner grate floor
	b.grating.addCylinder(mrrkTranslate(0, 0.04, 0), pitR*0.98, pitR*0.98, 0.08, 24, true, true)

	// Lower & upper plasma emitter pedestals
	coreR := math.Max(0.42, pitR*0.26)
	b.steel.addCylinder(mrrkTranslate(0, 0.45, 0), coreR*1.95, coreR*1.45, 0.85, 20, true, true)
	b.chrome.addCylinder(mrrkTranslate(0, 1.02, 0), coreR*1.45, coreR*1.12, 0.34, 20, true, true)

	b.steel.addCylinder(mrrkTranslate(0, h-0.48, 0), coreR*1.55, coreR*2.05, 0.96, 20, true, true)
	b.chrome.addCylinder(mrrkTranslate(0, h-1.08, 0), coreR*1.15, coreR*1.48, 0.32, 20, true, true)

	// Central glowing vertical plasma column + energy core rings
	colBot := 1.15
	colTop := h - 1.20
	colH := math.Max(1.0, colTop-colBot)
	colMid := (colBot + colTop) * 0.5
	b.plasma.addCylinder(mrrkTranslate(0, colMid, 0), coreR*0.72, coreR*0.72, colH, 24, true, true)
	b.plasma.addCylinder(mrrkTranslate(0, colMid, 0), coreR*0.95, coreR*0.95, colH*0.22, 24, true, true)

	// Stacked electromagnetic containment rings around the plasma column
	ringSpan := colH * 0.82
	ringStart := colMid - ringSpan*0.5
	for i := 0; i < opts.Rings; i++ {
		u := 0.5
		if opts.Rings > 1 {
			u = float64(i) / float64(opts.Rings-1)
		}
		ry := ringStart + u*ringSpan
		pulse := 1.0 + 0.14*math.Sin(u*math.Pi)
		majorR := coreR * 1.48 * pulse
		minorR := math.Max(0.08, coreR*0.18)
		b.copper.addTorus(mrrkTranslate(0, ry, 0), majorR, minorR, 28, 12)
		b.steel.addRing(mrrkTranslate(0, ry, 0), majorR+minorR*0.65, majorR+minorR*1.55, minorR*1.3, 24, 0, 2*math.Pi)
		if i%2 == 0 {
			b.plasma.addTorus(mrrkTranslate(0, ry, 0), majorR-minorR*0.75, minorR*0.28, 24, 8)
		}
	}

	// Four radial structural pylons bracing the containment stack
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		pt := mrrkRotY(ang)
		pylonR := coreR * 2.15
		b.steel.addBox(pt.then(mrrkTranslate(pylonR, h*0.5, 0)), 0.34, h-0.4, 0.42)
		b.chrome.addCylinder(pt.then(mrrkTranslate(pylonR-0.22, h*0.5, 0)), 0.08, 0.08, h-1.4, 12, true, true)
		// Base and crown gussets
		b.steel.addBox(pt.then(mrrkTranslate(pylonR+0.32, floorH+0.42, 0)).then(mrrkRotZ(-0.55)), 0.85, 0.24, 0.34)
		b.steel.addBox(pt.then(mrrkTranslate(pylonR+0.32, h-0.52, 0)).then(mrrkRotZ(0.55)), 0.85, 0.24, 0.34)
	}

	// Curved rear starship engineering bulkhead (220-degree arc so front stays open for inspection)
	wallStart := math.Pi * 0.88
	wallEnd := math.Pi * 2.12
	b.concrete.addRing(mrrkTranslate(0, h*0.5-0.01, 0), rad-0.38, rad+0.12, h-0.02, 20, wallStart, wallEnd)
	// Overhead ceiling collector ring
	b.steel.addRing(mrrkTranslate(0, h-0.22, 0), rad*0.52, rad+0.12, 0.44, 24, 0, 2*math.Pi)
	// Structural wall ribs & glowing vertical indicator strips
	ribCount := 7
	for i := 0; i < ribCount; i++ {
		u := float64(i) / float64(ribCount-1)
		ang := wallStart + u*(wallEnd-wallStart)
		rt := mrrkRotY(-ang)
		b.steel.addBox(rt.then(mrrkTranslate(rad-0.46, h*0.5, 0)), 0.42, h, 0.34)
		b.indicator.addBox(rt.then(mrrkTranslate(rad-0.68, h*0.56, 0)), 0.06, h*0.52, 0.08)
	}

	// Twin coolant manifold pillars on rear-left and rear-right
	for _, side := range []float64{-1, 1} {
		mx := side * rad * 0.64
		mz := -rad * 0.42
		b.steel.addCylinder(mrrkTranslate(mx, h*0.48, mz), 0.56, 0.52, h*0.92, 16, true, true)
		b.copper.addRing(mrrkTranslate(mx, h*0.28, mz), 0.52, 0.66, 0.22, 16, 0, 2*math.Pi)
		b.copper.addRing(mrrkTranslate(mx, h*0.68, mz), 0.52, 0.66, 0.22, 16, 0, 2*math.Pi)
		// Upper & lower curved coolant feed pipes to emitter housings
		upperPath := [][3]float64{
			{mx, h * 0.80, mz},
			{mx * 0.68, h * 0.88, mz * 0.65},
			{side * coreR * 1.45, h - 0.62, -coreR * 0.4},
		}
		lowerPath := [][3]float64{
			{mx, floorH + 0.55, mz},
			{mx * 0.68, floorH + 0.32, mz * 0.65},
			{side * coreR * 1.65, floorH + 0.45, -coreR * 0.4},
		}
		b.chrome.addTube(mrrkIdentity(), upperPath, 0.16, 10, false)
		b.copper.addTube(mrrkIdentity(), lowerPath, 0.14, 10, false)
	}

	// Elevated circular grated catwalk, radial bridges, railings, stairs, and monitoring console
	if opts.Catwalks {
		catY := h * 0.44
		catIn := pitR * 1.08
		catOut := math.Min(rad-0.55, catIn+1.45)
		if catOut > catIn+0.4 {
			b.grating.addRing(mrrkTranslate(0, catY, 0), catIn, catOut, 0.14, 24, 0, 2*math.Pi)
			b.steel.addRing(mrrkTranslate(0, catY-0.12, 0), catIn-0.06, catOut+0.06, 0.12, 24, 0, 2*math.Pi)
			// Inner safety railing overlooking the plasma column
			mrrkAddCurvedRailing(b, catIn+0.08, catY+0.07, 1.02, 0, 2*math.Pi, 16)
			// Outer safety railing with openings for radial bridges
			mrrkAddCurvedRailing(b, catOut-0.08, catY+0.07, 1.02, 0.25, math.Pi-0.25, 8)
			mrrkAddCurvedRailing(b, catOut-0.08, catY+0.07, 1.02, math.Pi+0.25, 2*math.Pi-0.25, 8)

			// Radial support struts & left/right access bridges
			for _, side := range []float64{-1, 1} {
				bridgeLen := math.Max(0.4, rad-0.4-catOut)
				bx := side * (catOut + bridgeLen*0.5)
				b.grating.addBox(mrrkTranslate(bx, catY, 0), bridgeLen, 0.14, 1.35)
				b.steel.addBox(mrrkTranslate(bx, catY-0.12, 0), bridgeLen, 0.14, 1.45)
				mrrkAddRailingSegment(b, side*catOut, -0.66, side*(catOut+bridgeLen), -0.66, catY+0.07, 1.02)
				mrrkAddRailingSegment(b, side*catOut, 0.66, side*(catOut+bridgeLen), 0.66, catY+0.07, 1.02)
			}

			// Support columns down to main deck
			for i := 0; i < 4; i++ {
				ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
				cx, cz := math.Cos(ang)*(catOut-0.12), math.Sin(ang)*(catOut-0.12)
				colLen := catY - floorH
				b.steel.addBox(mrrkTranslate(cx, floorH+colLen*0.5, cz), 0.22, colLen, 0.22)
			}

			// Front-left access staircase
			stairRun := math.Min(rad*0.42, (catY-floorH)*1.15)
			mrrkAddStaircase(b, mrrkTranslate(-rad*0.45, floorH, rad*0.20).then(mrrkRotY(0.25)), 1.05, catY-floorH, stairRun)
		}

		// Monitoring console facing the fusion core on the main deck
		mrrkAddConsole(b, mrrkTranslate(0, floorH, rad*0.74), rng)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Tokamak — Toroidal Magnetic Confinement Chamber
// -----------------------------------------------------------------------------

func mrrkBuildTokamak(b *mrrkBuckets, opts mrrkOptions, rng *mrrkRNG) {
	rad := math.Min(opts.Width, opts.Depth) * 0.5
	h := opts.Height
	floorH := 0.45

	// Heavy octagonal concrete biological shield floor & lower plinth
	b.concrete.addCylinder(mrrkTranslate(0, floorH*0.5, 0), rad*1.04, rad, floorH, 8, true, true)
	b.steel.addRing(mrrkTranslate(0, floorH+0.04, 0), rad*0.64, rad*0.86, 0.08, 8, 0, 2*math.Pi)
	b.hazard.addRing(mrrkTranslate(0, floorH+0.07, 0), rad*0.86, rad*0.92, 0.14, 8, 0, 2*math.Pi)

	// Central solenoid magnetic column
	torusY := floorH + (h-floorH)*0.46
	majorR := rad * 0.42
	minorR := math.Min(rad*0.14, (h-floorH)*0.20)
	solenoidR := math.Max(0.45, majorR-minorR*1.55)

	b.steel.addCylinder(mrrkTranslate(0, floorH+(h-floorH)*0.44, 0), solenoidR*1.08, solenoidR*0.98, (h-floorH)*0.84, 16, true, true)
	b.copper.addCylinder(mrrkTranslate(0, torusY, 0), solenoidR*1.12, solenoidR*1.12, minorR*2.1, 16, true, true)
	b.chrome.addCylinder(mrrkTranslate(0, floorH+(h-floorH)*0.88, 0), solenoidR*1.16, solenoidR*0.72, 0.45, 16, true, true)

	// Glowing violet-magenta plasma torus + inner vacuum vessel ribs
	b.plasma.addTorus(mrrkTranslate(0, torusY, 0), majorR, minorR*0.72, 36, 16)

	// D-shaped superconducting toroidal field coils arranged radially around the torus
	dInner := solenoidR + 0.12
	dOuter := majorR + minorR*1.48
	dHalfH := minorR * 1.65
	for i := 0; i < opts.Rings; i++ {
		ang := float64(i) / float64(opts.Rings) * 2.0 * math.Pi
		ct := mrrkTranslate(0, torusY, 0).then(mrrkRotY(ang))

		// Build closed D-shaped polyline in local XY plane
		pts := make([][3]float64, 0, 20)
		// Straight inner leg (bottom to top)
		pts = append(pts,
			[3]float64{dInner, -dHalfH * 0.85, 0},
			[3]float64{dInner, 0, 0},
			[3]float64{dInner, dHalfH * 0.85, 0},
		)
		// Curved outer D-arch (top to bottom)
		archSteps := 14
		for s := 0; s <= archSteps; s++ {
			t := float64(s) / float64(archSteps)
			phi := math.Pi*0.5 - t*math.Pi
			rx := dInner + (dOuter-dInner)*math.Pow(math.Cos(phi), 0.78)
			ry := dHalfH * math.Sin(phi)
			pts = append(pts, [3]float64{rx, ry, 0})
		}

		coilR := math.Max(0.11, minorR*0.20)
		b.copper.addTube(ct, pts, coilR, 10, true)
		// Outer steel structural casing collar on the outer equator of each D-coil
		b.steel.addBox(ct.then(mrrkTranslate(dOuter+0.06, 0, 0)), coilR*2.4, dHalfH*0.55, coilR*2.5)
		// Support pedestal foot connecting bottom of D-coil to floor
		footH := math.Max(0.25, torusY-dHalfH-floorH)
		b.steel.addBox(ct.then(mrrkTranslate(majorR, -dHalfH-footH*0.5, 0)), 0.36, footH, 0.34)
	}

	// Horizontal poloidal field rings bracing the D-coils (2 upper, 2 lower)
	for _, sign := range []float64{-1, 1} {
		b.copper.addTorus(mrrkTranslate(0, torusY+sign*dHalfH*0.92, 0), majorR*0.98, minorR*0.14, 32, 10)
		b.steel.addTorus(mrrkTranslate(0, torusY+sign*dHalfH*0.56, 0), dOuter+0.14, minorR*0.13, 32, 10)
	}

	// Cryogenic feed manifolds & arched transfer pipes
	for _, side := range []float64{-1, 1} {
		cx := side * rad * 0.74
		cz := -rad * 0.36
		b.chrome.addCylinder(mrrkTranslate(cx, floorH+1.15, cz), 0.44, 0.44, 2.3, 16, true, true)
		b.steel.addRing(mrrkTranslate(cx, floorH+0.45, cz), 0.44, 0.56, 0.24, 16, 0, 2*math.Pi)
		b.steel.addRing(mrrkTranslate(cx, floorH+1.85, cz), 0.44, 0.56, 0.24, 16, 0, 2*math.Pi)

		cryoPath := [][3]float64{
			{cx, floorH + 2.25, cz},
			{cx, torusY + dHalfH*0.75, cz},
			{side * dOuter * 0.85, torusY + dHalfH*0.95, -dOuter * 0.25},
			{side * majorR * 0.85, torusY + dHalfH*0.60, 0},
		}
		b.chrome.addTube(mrrkIdentity(), cryoPath, 0.14, 10, false)
	}

	// Overhead bridge crane & corner structural columns
	craneY := h - 0.65
	spanX := opts.Width * 0.88
	spanZ := opts.Depth * 0.78
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.steel.addBox(mrrkTranslate(sx*spanX*0.48, floorH+(craneY-floorH)*0.5, sz*spanZ*0.46), 0.42, craneY-floorH, 0.42)
		}
		// Longitudinal crane runway rails
		b.steel.addBox(mrrkTranslate(sx*spanX*0.48, craneY, 0), 0.34, 0.42, spanZ*0.98)
	}
	// Twin hazard-yellow overhead crane bridge girders
	bridgeZ := rng.rangeFloat(-spanZ*0.18, spanZ*0.18)
	b.hazard.addBox(mrrkTranslate(0, craneY+0.34, bridgeZ-0.36), spanX*0.96, 0.46, 0.24)
	b.hazard.addBox(mrrkTranslate(0, craneY+0.34, bridgeZ+0.36), spanX*0.96, 0.46, 0.24)
	// Hoist trolley carriage & hook block
	trolleyX := rng.rangeFloat(-spanX*0.16, spanX*0.16)
	b.steel.addBox(mrrkTranslate(trolleyX, craneY+0.12, bridgeZ), 1.15, 0.36, 1.05)
	b.chrome.addCylinder(mrrkTranslate(trolleyX, craneY-0.42, bridgeZ), 0.05, 0.05, 0.78, 8, true, true)
	b.hazard.addBox(mrrkTranslate(trolleyX, craneY-0.84, bridgeZ), 0.36, 0.26, 0.24)

	// Rear observation catwalk & diagnostic console
	if opts.Catwalks {
		deckY := floorH + (h-floorH)*0.32
		deckW := spanX * 0.82
		deckD := 1.65
		deckZ := -spanZ * 0.40
		b.grating.addBox(mrrkTranslate(0, deckY, deckZ), deckW, 0.14, deckD)
		b.steel.addBox(mrrkTranslate(0, deckY-0.12, deckZ), deckW+0.12, 0.14, deckD+0.12)
		// Front railing facing the tokamak
		mrrkAddRailingSegment(b, -deckW*0.5, deckZ+deckD*0.5-0.06, deckW*0.5, deckZ+deckD*0.5-0.06, deckY+0.07, 1.02)
		mrrkAddConsole(b, mrrkTranslate(0, deckY+0.07, deckZ-0.15).then(mrrkRotY(math.Pi)), rng)
		// Main-floor diagnostic console in front
		mrrkAddConsole(b, mrrkTranslate(0, floorH, rad*0.78), rng)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Fission — Industrial Underground Nuclear Fission Reactor Hall
// -----------------------------------------------------------------------------

func mrrkBuildFission(b *mrrkBuckets, opts mrrkOptions, rng *mrrkRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	floorH := 0.40
	poolW := w * 0.46
	poolD := d * 0.46
	rimH := 0.95
	rimThick := 0.65

	// Hall foundation concrete slab
	b.concrete.addBox(mrrkTranslate(0, floorH*0.5, 0), w, floorH, d)

	// Stepped concrete biological shield pool walls (4 sides around central Cherenkov pool)
	wallY := floorH + rimH*0.5
	b.concrete.addBox(mrrkTranslate(0, wallY, -(poolD*0.5+rimThick*0.5)), poolW+rimThick*2, rimH, rimThick)
	b.concrete.addBox(mrrkTranslate(0, wallY, poolD*0.5+rimThick*0.5), poolW+rimThick*2, rimH, rimThick)
	b.concrete.addBox(mrrkTranslate(-(poolW*0.5+rimThick*0.5), wallY, 0), rimThick, rimH, poolD)
	b.concrete.addBox(mrrkTranslate(poolW*0.5+rimThick*0.5, wallY, 0), rimThick, rimH, poolD)

	// Outer lower step collar + hazard yellow curb trim
	stepH := rimH * 0.46
	b.concrete.addBox(mrrkTranslate(0, floorH+stepH*0.5, -(poolD*0.5+rimThick+0.26)), poolW+rimThick*2+1.04, stepH, 0.52)
	b.concrete.addBox(mrrkTranslate(0, floorH+stepH*0.5, poolD*0.5+rimThick+0.26), poolW+rimThick*2+1.04, stepH, 0.52)
	b.concrete.addBox(mrrkTranslate(-(poolW*0.5+rimThick+0.26), floorH+stepH*0.5, 0), 0.52, stepH, poolD+rimThick*2)
	b.concrete.addBox(mrrkTranslate(poolW*0.5+rimThick+0.26, floorH+stepH*0.5, 0), 0.52, stepH, poolD+rimThick*2)

	// Steel pool liner lip
	lipY := floorH + rimH + 0.05
	b.hazard.addBox(mrrkTranslate(0, lipY, -(poolD*0.5+rimThick*0.5)), poolW+rimThick*2+0.06, 0.10, rimThick+0.06)
	b.hazard.addBox(mrrkTranslate(0, lipY, poolD*0.5+rimThick*0.5), poolW+rimThick*2+0.06, 0.10, rimThick+0.06)
	b.hazard.addBox(mrrkTranslate(-(poolW*0.5+rimThick*0.5), lipY, 0), rimThick+0.06, 0.10, poolD)
	b.hazard.addBox(mrrkTranslate(poolW*0.5+rimThick*0.5, lipY, 0), rimThick+0.06, 0.10, poolD)

	// Submerged glowing Cherenkov pool base & fuel rod array
	b.plasma.addBox(mrrkTranslate(0, floorH+0.22, 0), poolW*0.96, 0.18, poolD*0.96)
	b.steel.addBox(mrrkTranslate(0, floorH+0.34, 0), poolW*0.84, 0.08, poolD*0.84)

	gridN := opts.Rings
	if gridN > 8 {
		gridN = 8
	}
	spanX := poolW * 0.68
	spanZ := poolD * 0.68
	rodR := math.Min(0.14, math.Min(spanX, spanZ)/(float64(gridN)*3.2))
	rodH := rimH * 0.88
	for ix := 0; ix < gridN; ix++ {
		ux := 0.5
		if gridN > 1 {
			ux = float64(ix) / float64(gridN-1)
		}
		rx := -spanX*0.5 + ux*spanX
		for iz := 0; iz < gridN; iz++ {
			uz := 0.5
			if gridN > 1 {
				uz = float64(iz) / float64(gridN-1)
			}
			rz := -spanZ*0.5 + uz*spanZ
			// Glowing Cherenkov fuel assembly + stainless steel end-cap
			b.plasma.addCylinder(mrrkTranslate(rx, floorH+0.38+rodH*0.5, rz), rodR, rodR, rodH, 10, true, true)
			b.chrome.addCylinder(mrrkTranslate(rx, floorH+0.38+rodH+0.08, rz), rodR*1.25, rodR*0.95, 0.16, 10, true, true)
		}
	}

	// Overhead control-rod drive gantry straddling the reactor pool
	gantryY := floorH + rimH + (h-floorH-rimH)*0.62
	legX := poolW*0.5 + rimThick + 0.72
	for _, sx := range []float64{-1, 1} {
		// Twin vertical A-frame gantry legs & floor rail track
		b.steel.addBox(mrrkTranslate(sx*legX, floorH+0.08, 0), 0.24, 0.16, d*0.78)
		for _, sz := range []float64{-1, 1} {
			b.steel.addBox(mrrkTranslate(sx*legX, floorH+(gantryY-floorH)*0.5, sz*0.75), 0.28, gantryY-floorH, 0.28)
		}
		b.steel.addBox(mrrkTranslate(sx*legX, floorH+0.26, 0), 0.34, 0.32, 1.85)
	}
	// Main bridge girder & hazard bumper beams
	b.steel.addBox(mrrkTranslate(0, gantryY, 0), legX*2+0.5, 0.52, 1.65)
	b.hazard.addBox(mrrkTranslate(0, gantryY+0.28, -0.84), legX*2+0.56, 0.18, 0.12)
	b.hazard.addBox(mrrkTranslate(0, gantryY+0.28, 0.84), legX*2+0.56, 0.18, 0.12)

	// Control-rod drive housing cluster & vertical chrome drive shafts descending toward core
	b.steel.addBox(mrrkTranslate(0, gantryY+0.68, 0), poolW*0.52, 0.84, 1.15)
	b.copper.addBox(mrrkTranslate(0, gantryY+1.18, 0), poolW*0.44, 0.18, 0.65)
	driveCount := 5
	for i := 0; i < driveCount; i++ {
		u := float64(i)/float64(driveCount-1) - 0.5
		dx := u * poolW * 0.42
		shaftBot := floorH + rimH + 0.35 + rng.rangeFloat(0, 0.25)
		shaftTop := gantryY + 1.42
		shaftH := math.Max(0.6, shaftTop-shaftBot)
		b.chrome.addCylinder(mrrkTranslate(dx, (shaftBot+shaftTop)*0.5, 0), 0.065, 0.065, shaftH, 10, true, true)
		b.copper.addCylinder(mrrkTranslate(dx, gantryY+1.38, 0), 0.11, 0.11, 0.24, 10, true, true)
	}

	// Concrete bunker rear and side walls with structural pilasters & ceiling ribs
	wallT := 0.48
	b.concrete.addBox(mrrkTranslate(0, h*0.5, -d*0.5+wallT*0.5), w, h, wallT)
	b.concrete.addBox(mrrkTranslate(-w*0.5+wallT*0.5, h*0.5, 0), wallT, h, d)
	b.concrete.addBox(mrrkTranslate(w*0.5-wallT*0.5, h*0.5, 0), wallT, h, d)
	for i := 0; i < 4; i++ {
		z := -d*0.36 + float64(i)*(d*0.72/3.0)
		b.concrete.addBox(mrrkTranslate(-w*0.5+wallT+0.22, h*0.5, z), 0.44, h, 0.46)
		b.concrete.addBox(mrrkTranslate(w*0.5-wallT-0.22, h*0.5, z), 0.44, h, 0.46)
		// Overhead ceiling concrete beams
		b.steel.addBox(mrrkTranslate(0, h-0.24, z), w-wallT*2, 0.48, 0.38)
	}

	// Primary coolant loop pipes along the side walls with flanges
	for _, side := range []float64{-1, 1} {
		px := side * (w*0.5 - wallT - 0.65)
		pipePath := [][3]float64{
			{px, floorH + 0.65, -d * 0.38},
			{px, floorH + 0.65, d * 0.25},
			{side * (poolW*0.5 + rimThick), floorH + 0.65, d * 0.25},
		}
		b.chrome.addTube(mrrkIdentity(), pipePath, 0.22, 12, false)
		b.copper.addCylinder(mrrkTranslate(px, floorH+0.65, -d*0.10), 0.32, 0.32, 0.18, 12, true, true)
		b.copper.addCylinder(mrrkTranslate(px, floorH+0.65, d*0.12), 0.32, 0.32, 0.18, 12, true, true)
		// Wall warning beacon
		b.indicator.addBox(mrrkTranslate(side*(w*0.5-wallT-0.06), h*0.64, -d*0.12), 0.10, 0.34, 0.22)
	}

	// Hazard guardrails around the pool + rear elevated observation deck & nuclear console
	if opts.Catwalks {
		rX := poolW*0.5 + rimThick - 0.10
		rZ := poolD*0.5 + rimThick - 0.10
		railBase := floorH + rimH + 0.10
		mrrkAddRailingSegment(b, -rX, -rZ, rX, -rZ, railBase, 1.02)
		mrrkAddRailingSegment(b, -rX, rZ, rX, rZ, railBase, 1.02)
		mrrkAddRailingSegment(b, -rX, -rZ, -rX, rZ, railBase, 1.02)
		mrrkAddRailingSegment(b, rX, -rZ, rX, rZ, railBase, 1.02)

		// Rear elevated control gallery
		deckY := floorH + 1.45
		deckW := w - wallT*2 - 1.2
		deckD := 1.75
		deckZ := -d*0.5 + wallT + deckD*0.5 + 0.10
		b.grating.addBox(mrrkTranslate(0, deckY, deckZ), deckW, 0.14, deckD)
		b.steel.addBox(mrrkTranslate(0, deckY-0.12, deckZ), deckW, 0.14, deckD)
		mrrkAddRailingSegment(b, -deckW*0.5, deckZ+deckD*0.5-0.06, deckW*0.5, deckZ+deckD*0.5-0.06, deckY+0.07, 1.02)
		mrrkAddConsole(b, mrrkTranslate(-1.2, deckY+0.07, deckZ-0.12).then(mrrkRotY(math.Pi)), rng)
		mrrkAddConsole(b, mrrkTranslate(1.2, deckY+0.07, deckZ-0.12).then(mrrkRotY(math.Pi)), rng)
	}
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

func mrrkPlasmaColors(style string) ([3]float32, math3d.Vec3) {
	switch style {
	case "tokamak":
		return [3]float32{0.78, 0.28, 1.0}, math3d.Vec3{X: 1.55, Y: 0.42, Z: 2.30}
	case "fission":
		return [3]float32{0.12, 0.52, 1.0}, math3d.Vec3{X: 0.22, Y: 1.10, Z: 2.40}
	default: // fusion
		return [3]float32{0.18, 0.88, 1.0}, math3d.Vec3{X: 0.35, Y: 1.85, Z: 2.40}
	}
}

func mrrkBuildScene(opts mrrkOptions) (*scenemodel.Built, mrrkReport, error) {
	b := mrrkNewBuckets()
	rng := mrrkNewRNG(opts.Seed)

	switch opts.Style {
	case "fusion":
		mrrkBuildFusion(b, opts, rng)
	case "tokamak":
		mrrkBuildTokamak(b, opts, rng)
	case "fission":
		mrrkBuildFission(b, opts, rng)
	default:
		return nil, mrrkReport{}, fmt.Errorf("gen mesh reactorroom: unknown style %q", opts.Style)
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

	plasmaRGB, plasmaEmissive := mrrkPlasmaColors(opts.Style)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mrrkSpecMat struct {
		mesh *mrrkSubmesh
		mat  scenemodel.Material
	}
	specs := []mrrkSpecMat{
		{b.steel, makeMat("reactor_structural_steel", [3]float32{0.18, 0.21, 0.25}, 0.42, 0.84, math3d.Vec3{})},
		{b.concrete, makeMat("reactor_shield_concrete", [3]float32{0.36, 0.38, 0.40}, 0.86, 0.04, math3d.Vec3{})},
		{b.grating, makeMat("reactor_catwalk_grating", [3]float32{0.24, 0.27, 0.30}, 0.55, 0.72, math3d.Vec3{})},
		{b.copper, makeMat("reactor_copper_coils", [3]float32{0.78, 0.44, 0.24}, 0.28, 0.92, math3d.Vec3{})},
		{b.hazard, makeMat("reactor_hazard_yellow", [3]float32{0.90, 0.68, 0.08}, 0.44, 0.18, math3d.Vec3{})},
		{b.chrome, makeMat("reactor_chrome_trim", [3]float32{0.72, 0.76, 0.80}, 0.24, 0.94, math3d.Vec3{})},
		{b.plasma, makeMat("reactor_plasma_core", plasmaRGB, 0.12, 0.0, plasmaEmissive)},
		{b.indicator, makeMat("reactor_console_glow", [3]float32{0.15, 0.92, 0.62}, 0.18, 0.0, math3d.Vec3{X: 0.20, Y: 1.25, Z: 0.85})},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("reactor_room")
	if err := root.AddChild(node); err != nil {
		return nil, mrrkReport{}, fmt.Errorf("gen mesh reactorroom: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"reactor_room": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "reactor_room",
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

	rep := mrrkReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Rings:     opts.Rings,
		Catwalks:  opts.Catwalks,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mrrkCleanVec3(bMin),
		BoundsMax: mrrkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrrkWriteGLB(outPath string, opts mrrkOptions) (mrrkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrrkReport{}, errors.New("gen mesh reactorroom: output path is required")
	}
	built, rep, err := mrrkBuildScene(opts)
	if err != nil {
		return mrrkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrrkReport{}, fmt.Errorf("gen mesh reactorroom: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrrkReport{}, fmt.Errorf("gen mesh reactorroom: mkdir: %w", err)
	}
	if err := mrrkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrrkReport{}, fmt.Errorf("gen mesh reactorroom: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mrrkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshreactorroom-*.tmp")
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

func mrrkCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
