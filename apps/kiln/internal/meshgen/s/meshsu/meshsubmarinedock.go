package meshsu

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

var MeshsubmarinedockCommand = &clikit.Command{
	Name:    "meshsubmarinedock",
	Summary: "Generate procedural submarine pen drydock, deep-sea submersible moonpool, and harbor U-boat berth GLBs (pen, moonpool, berth)",
	Define:  msbdDefine,
}

const (
	msbdDefaultStyle  = "pen"
	msbdDefaultCrane  = true
	msbdDefaultLights = true
	msbdDefaultSeed   = int64(1)
)

type msbdOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Crane  bool
	Lights bool
	Seed   int64
}

type msbdReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Crane       bool       `json:"crane"`
	Lights      bool       `json:"lights"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msbdResult struct {
	clikit.Result
	msbdReport
}

func msbdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		crane   bool
		lights  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msbdDefaultStyle, "submarine dock `style`: pen, moonpool, or berth")
	fs.Float64Var(&width, "width", 0, "overall dock bay `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall dock bay `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "dock wall or gantry `height` in meters (0 uses style default)")
	fs.BoolVar(&crane, "crane", msbdDefaultCrane, "include overhead bridge crane, A-frame launch davits, or dockside jib crane")
	fs.BoolVar(&lights, "lit", msbdDefaultLights, "include emissive dock floodlights, moonpool glow, and navigation beacons")
	fs.Int64Var(&seed, "seed", msbdDefaultSeed, "deterministic PRNG `seed` for crane carriage and deck prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh submarinedock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh submarinedock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !msbdValidStyle(style) {
			return clikit.Usagef("-style must be pen, moonpool, or berth, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := msbdOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Crane:  crane,
			Lights: lights,
			Seed:   seed,
		}

		rep, err := msbdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msbdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsubmarinedock"},
			msbdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, crane=%t, lights=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Crane, rep.Lights, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msbdValidStyle(s string) bool {
	switch s {
	case "pen", "moonpool", "berth":
		return true
	default:
		return false
	}
}

func msbdDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "moonpool":
		return 14.0, 14.0, 6.2
	case "berth":
		return 12.0, 24.0, 4.8
	default: // pen
		return 16.0, 28.0, 8.5
	}
}

type msbdConfig struct {
	style  string
	width  float64
	depth  float64
	height float64
	crane  bool
	lights bool
	seed   int64
}

func msbdResolveConfig(opts msbdOptions) (msbdConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msbdDefaultStyle
	}
	if !msbdValidStyle(style) {
		return msbdConfig{}, fmt.Errorf("gen mesh submarinedock: unknown style %q", style)
	}
	dw, dd, dh := msbdDefaultDims(style)
	w := opts.Width
	if w == 0 {
		w = dw
	}
	d := opts.Depth
	if d == 0 {
		d = dd
	}
	h := opts.Height
	if h == 0 {
		h = dh
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
		return msbdConfig{}, fmt.Errorf("gen mesh submarinedock: invalid width %v", w)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d <= 0 {
		return msbdConfig{}, fmt.Errorf("gen mesh submarinedock: invalid depth %v", d)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h <= 0 {
		return msbdConfig{}, fmt.Errorf("gen mesh submarinedock: invalid height %v", h)
	}
	// Clamp minimum practical dimensions so sub-assemblies stay well-formed.
	if w < 6.0 {
		w = 6.0
	}
	if d < 8.0 {
		d = 8.0
	}
	if h < 3.0 {
		h = 3.0
	}
	return msbdConfig{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		crane:  opts.Crane,
		lights: opts.Lights,
		seed:   opts.Seed,
	}, nil
}

// msbdRNG is a deterministic SplitMix64 PRNG.
type msbdRNG struct {
	state uint64
}

func msbdNewRNG(seed int64) *msbdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msbdRNG{state: s}
}

func (r *msbdRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msbdRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *msbdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type msbdVec3 struct {
	x, y, z float64
}

func msbdAdd(a, b msbdVec3) msbdVec3              { return msbdVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msbdSub(a, b msbdVec3) msbdVec3              { return msbdVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msbdScaleVec(a msbdVec3, s float64) msbdVec3 { return msbdVec3{a.x * s, a.y * s, a.z * s} }

func msbdCross(a, b msbdVec3) msbdVec3 {
	return msbdVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func msbdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func msbdUnit(a msbdVec3) msbdVec3 {
	nx, ny, nz := msbdNormalize3(a.x, a.y, a.z)
	return msbdVec3{nx, ny, nz}
}

func msbdLen(a msbdVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func msbdOrthoBasis(axis msbdVec3) (msbdVec3, msbdVec3, msbdVec3) {
	w := msbdUnit(axis)
	ref := msbdVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = msbdVec3{1, 0, 0}
	}
	u := msbdUnit(msbdCross(ref, w))
	v := msbdUnit(msbdCross(w, u))
	return u, v, w
}

// msbdSubmesh accumulates indexed triangles with unit outward normals and UVs.
type msbdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msbdSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msbdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msbdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msbdSubmesh) addQuad(a, b, c, d, n msbdVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func (m *msbdSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(msbdVec3{x0, y0, z1}, msbdVec3{x1, y0, z1}, msbdVec3{x1, y1, z1}, msbdVec3{x0, y1, z1}, msbdVec3{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	m.addQuad(msbdVec3{x1, y0, z0}, msbdVec3{x0, y0, z0}, msbdVec3{x0, y1, z0}, msbdVec3{x1, y1, z0}, msbdVec3{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	m.addQuad(msbdVec3{x1, y0, z1}, msbdVec3{x1, y0, z0}, msbdVec3{x1, y1, z0}, msbdVec3{x1, y1, z1}, msbdVec3{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	m.addQuad(msbdVec3{x0, y0, z0}, msbdVec3{x0, y0, z1}, msbdVec3{x0, y1, z1}, msbdVec3{x0, y1, z0}, msbdVec3{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	m.addQuad(msbdVec3{x0, y1, z1}, msbdVec3{x1, y1, z1}, msbdVec3{x1, y1, z0}, msbdVec3{x0, y1, z0}, msbdVec3{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(msbdVec3{x0, y0, z0}, msbdVec3{x1, y0, z0}, msbdVec3{x1, y0, z1}, msbdVec3{x0, y0, z1}, msbdVec3{0, -1, 0}, 0, 0, sx, sz)
}

// addWaterPlane appends a subdivided horizontal water surface quad at height y.
func (m *msbdSubmesh) addWaterPlane(cx, y, cz, sx, sz float64, segX, segZ int) {
	if sx <= 1e-6 || sz <= 1e-6 || segX < 1 || segZ < 1 {
		return
	}
	x0, z0 := cx-sx*0.5, cz-sz*0.5
	dx, dz := sx/float64(segX), sz/float64(segZ)
	base := uint32(len(m.positions))
	stride := uint32(segX + 1)
	for iz := 0; iz <= segZ; iz++ {
		fz := z0 + float64(iz)*dz
		v := float64(iz) / float64(segZ) * sz * 0.25
		for ix := 0; ix <= segX; ix++ {
			fx := x0 + float64(ix)*dx
			u := float64(ix) / float64(segX) * sx * 0.25
			m.addVertex(fx, y, fz, 0, 1, 0, u, v)
		}
	}
	for iz := 0; iz < segZ; iz++ {
		for ix := 0; ix < segX; ix++ {
			i0 := base + uint32(iz)*stride + uint32(ix)
			i1 := i0 + 1
			i2 := i0 + stride + 1
			i3 := i0 + stride
			m.addTri(i0, i3, i2)
			m.addTri(i0, i2, i1)
		}
	}
}

// addBeam appends an oriented rectangular beam from p0 to p1 with cross-section (width, height).
func (m *msbdSubmesh) addBeam(p0, p1 msbdVec3, width, height float64) {
	axis := msbdSub(p1, p0)
	length := msbdLen(axis)
	if length < 1e-6 || width <= 1e-6 || height <= 1e-6 {
		return
	}
	u, v, w := msbdOrthoBasis(axis)
	hu := msbdScaleVec(u, width*0.5)
	hv := msbdScaleVec(v, height*0.5)

	c00 := msbdSub(msbdSub(p0, hu), hv)
	c10 := msbdSub(msbdAdd(p0, hu), hv)
	c11 := msbdAdd(msbdAdd(p0, hu), hv)
	c01 := msbdAdd(msbdSub(p0, hu), hv)

	d00 := msbdSub(msbdSub(p1, hu), hv)
	d10 := msbdSub(msbdAdd(p1, hu), hv)
	d11 := msbdAdd(msbdAdd(p1, hu), hv)
	d01 := msbdAdd(msbdSub(p1, hu), hv)

	negU := msbdScaleVec(u, -1)
	negV := msbdScaleVec(v, -1)
	negW := msbdScaleVec(w, -1)

	m.addQuad(c00, c10, d10, d00, negV, 0, 0, width, length)
	m.addQuad(c10, c11, d11, d10, u, 0, 0, height, length)
	m.addQuad(c11, c01, d01, d11, v, 0, 0, width, length)
	m.addQuad(c01, c00, d00, d01, negU, 0, 0, height, length)
	m.addQuad(c01, c11, c10, c00, negW, 0, 0, width, height)
	m.addQuad(d00, d10, d11, d01, w, 0, 0, width, height)
}

// addCylinder appends a closed cylinder or frustum along p0 -> p1.
func (m *msbdSubmesh) addCylinder(p0, p1 msbdVec3, r0, r1 float64, segs int) {
	axis := msbdSub(p1, p0)
	length := msbdLen(axis)
	if length < 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	u, v, w := msbdOrthoBasis(axis)
	negW := msbdScaleVec(w, -1)

	// Side wall
	dr := r0 - r1
	slopeLen := math.Sqrt(length*length + dr*dr)
	nRad := length / slopeLen
	nAx := dr / slopeLen

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		dir0 := msbdAdd(msbdScaleVec(u, c0), msbdScaleVec(v, s0))
		dir1 := msbdAdd(msbdScaleVec(u, c1), msbdScaleVec(v, s1))

		q0 := msbdAdd(p0, msbdScaleVec(dir0, r0))
		q1 := msbdAdd(p0, msbdScaleVec(dir1, r0))
		q2 := msbdAdd(p1, msbdScaleVec(dir1, r1))
		q3 := msbdAdd(p1, msbdScaleVec(dir0, r1))

		n0 := msbdUnit(msbdAdd(msbdScaleVec(dir0, nRad), msbdScaleVec(w, nAx)))
		n1 := msbdUnit(msbdAdd(msbdScaleVec(dir1, nRad), msbdScaleVec(w, nAx)))

		v0 := m.addVertex(q0.x, q0.y, q0.z, n0.x, n0.y, n0.z, t0, 0)
		v1 := m.addVertex(q1.x, q1.y, q1.z, n1.x, n1.y, n1.z, t1, 0)
		v2 := m.addVertex(q2.x, q2.y, q2.z, n1.x, n1.y, n1.z, t1, length)
		v3 := m.addVertex(q3.x, q3.y, q3.z, n0.x, n0.y, n0.z, t0, length)
		m.addTri(v0, v1, v2)
		m.addTri(v0, v2, v3)
	}

	// Bottom cap at p0
	if r0 > 1e-6 {
		center := m.addVertex(p0.x, p0.y, p0.z, negW.x, negW.y, negW.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			pt := msbdAdd(p0, msbdAdd(msbdScaleVec(u, c*r0), msbdScaleVec(v, s*r0)))
			ring[i] = m.addVertex(pt.x, pt.y, pt.z, negW.x, negW.y, negW.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}

	// Top cap at p1
	if r1 > 1e-6 {
		center := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			pt := msbdAdd(p1, msbdAdd(msbdScaleVec(u, c*r1), msbdScaleVec(v, s*r1)))
			ring[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

// addRingPolygon appends a vertical polygonal collar (e.g., octagonal moonpool deck collar)
// between y0 and y1 with inner radius rIn and outer radius rOut.
func (m *msbdSubmesh) addRingPolygon(cx, cz, y0, y1, rIn, rOut float64, sides int, angleOffset float64) {
	if sides < 3 || y1 <= y0+1e-6 || rOut <= rIn+1e-6 {
		return
	}
	h := y1 - y0
	for i := 0; i < sides; i++ {
		a0 := angleOffset + float64(i)/float64(sides)*2*math.Pi
		a1 := angleOffset + float64(i+1)/float64(sides)*2*math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0B := msbdVec3{cx + c0*rIn, y0, cz + s0*rIn}
		in1B := msbdVec3{cx + c1*rIn, y0, cz + s1*rIn}
		in0T := msbdVec3{cx + c0*rIn, y1, cz + s0*rIn}
		in1T := msbdVec3{cx + c1*rIn, y1, cz + s1*rIn}

		out0B := msbdVec3{cx + c0*rOut, y0, cz + s0*rOut}
		out1B := msbdVec3{cx + c1*rOut, y0, cz + s1*rOut}
		out0T := msbdVec3{cx + c0*rOut, y1, cz + s0*rOut}
		out1T := msbdVec3{cx + c1*rOut, y1, cz + s1*rOut}

		// Top face (+Y)
		m.addQuad(out0T, in0T, in1T, out1T, msbdVec3{0, 1, 0}, rOut-rIn, 0, 0, 1)
		// Bottom face (-Y)
		m.addQuad(out1B, in1B, in0B, out0B, msbdVec3{0, -1, 0}, rOut-rIn, 0, 0, 1)
		// Outer face
		nOut := msbdUnit(msbdCross(msbdSub(out0T, out0B), msbdSub(out1B, out0B)))
		m.addQuad(out0B, out0T, out1T, out1B, nOut, 0, 0, 1, h)
		// Inner face
		nIn := msbdUnit(msbdCross(msbdSub(in1B, in0B), msbdSub(in0T, in0B)))
		m.addQuad(in0B, in1B, in1T, in0T, nIn, 0, 0, 1, h)
	}
}

// addDiskPolygon appends a flat horizontal polygonal water surface at y.
func (m *msbdSubmesh) addDiskPolygon(cx, y, cz, radius float64, sides int, angleOffset float64) {
	if sides < 3 || radius <= 1e-6 {
		return
	}
	center := m.addVertex(cx, y, cz, 0, 1, 0, 0.5, 0.5)
	ring := make([]uint32, sides)
	for i := 0; i < sides; i++ {
		a := angleOffset + float64(i)/float64(sides)*2*math.Pi
		c, s := math.Cos(a), math.Sin(a)
		ring[i] = m.addVertex(cx+c*radius, y, cz+s*radius, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
	}
	for i := 0; i < sides; i++ {
		m.addTri(center, ring[(i+1)%sides], ring[i])
	}
}

type msbdMats struct {
	concrete   *msbdSubmesh
	steel      *msbdSubmesh
	steelLight *msbdSubmesh
	hazard     *msbdSubmesh
	rubber     *msbdSubmesh
	timber     *msbdSubmesh
	water      *msbdSubmesh
	lightAmber *msbdSubmesh
	lightCyan  *msbdSubmesh
}

func msbdNewMats() *msbdMats {
	return &msbdMats{
		concrete:   &msbdSubmesh{},
		steel:      &msbdSubmesh{},
		steelLight: &msbdSubmesh{},
		hazard:     &msbdSubmesh{},
		rubber:     &msbdSubmesh{},
		timber:     &msbdSubmesh{},
		water:      &msbdSubmesh{},
		lightAmber: &msbdSubmesh{},
		lightCyan:  &msbdSubmesh{},
	}
}

func (ms *msbdMats) allSubmeshes() []*msbdSubmesh {
	return []*msbdSubmesh{
		ms.concrete,
		ms.steel,
		ms.steelLight,
		ms.hazard,
		ms.rubber,
		ms.timber,
		ms.water,
		ms.lightAmber,
		ms.lightCyan,
	}
}

func (ms *msbdMats) ground() {
	minY := math.Inf(1)
	for _, s := range ms.allSubmeshes() {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, s := range ms.allSubmeshes() {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// Shared reusable dock hardware helpers.

func msbdAddDoubleBollard(ms *msbdMats, x, y, z float64, alongZ bool) {
	// Heavy cast-steel baseplate and twin flanged mooring bitts.
	if alongZ {
		ms.steel.addBox(x, y+0.04, z, 0.42, 0.08, 0.96)
		for _, dz := range []float64{-0.26, 0.26} {
			ms.steel.addCylinder(msbdVec3{x, y + 0.08, z + dz}, msbdVec3{x, y + 0.52, z + dz}, 0.12, 0.11, 10)
			ms.steel.addCylinder(msbdVec3{x, y + 0.50, z + dz}, msbdVec3{x, y + 0.58, z + dz}, 0.16, 0.15, 10)
		}
		ms.steel.addCylinder(msbdVec3{x, y + 0.30, z - 0.38}, msbdVec3{x, y + 0.30, z + 0.38}, 0.05, 0.05, 8)
	} else {
		ms.steel.addBox(x, y+0.04, z, 0.96, 0.08, 0.42)
		for _, dx := range []float64{-0.26, 0.26} {
			ms.steel.addCylinder(msbdVec3{x + dx, y + 0.08, z}, msbdVec3{x + dx, y + 0.52, z}, 0.12, 0.11, 10)
			ms.steel.addCylinder(msbdVec3{x + dx, y + 0.50, z}, msbdVec3{x + dx, y + 0.58, z}, 0.16, 0.15, 10)
		}
		ms.steel.addCylinder(msbdVec3{x - 0.38, y + 0.30, z}, msbdVec3{x + 0.38, y + 0.30, z}, 0.05, 0.05, 8)
	}
}

func msbdAddAccessLadder(ms *msbdMats, x, yBottom, yTop, z float64, faceDirX float64) {
	// Vertical steel ladder mounted against a wall facing faceDirX (+1 or -1).
	railOffX := faceDirX * 0.08
	for _, dz := range []float64{-0.22, 0.22} {
		ms.steelLight.addCylinder(msbdVec3{x + railOffX, yBottom, z + dz}, msbdVec3{x + railOffX, yTop + 0.85, z + dz}, 0.025, 0.025, 8)
		// Top grab return back toward deck
		ms.steelLight.addCylinder(msbdVec3{x + railOffX, yTop + 0.85, z + dz}, msbdVec3{x - faceDirX*0.25, yTop + 0.85, z + dz}, 0.025, 0.025, 8)
		ms.steelLight.addCylinder(msbdVec3{x - faceDirX*0.25, yTop, z + dz}, msbdVec3{x - faceDirX*0.25, yTop + 0.85, z + dz}, 0.025, 0.025, 8)
	}
	step := 0.32
	for ry := yBottom + 0.28; ry <= yTop-0.05; ry += step {
		ms.steelLight.addCylinder(msbdVec3{x + railOffX, ry, z - 0.22}, msbdVec3{x + railOffX, ry, z + 0.22}, 0.018, 0.018, 6)
	}
}

func msbdAddFloodlight(ms *msbdMats, x, y, z float64, dirX float64, amber bool) {
	// Steel mounting arm + angled lamp housing + emissive lens.
	ms.steel.addBox(x, y, z, 0.22, 0.14, 0.26)
	ms.steel.addBeam(msbdVec3{x, y, z}, msbdVec3{x + dirX*0.42, y - 0.10, z}, 0.07, 0.07)
	hx := x + dirX*0.48
	hy := y - 0.14
	ms.steel.addBox(hx, hy, z, 0.24, 0.18, 0.44)
	lensX := hx + dirX*0.13
	if amber {
		ms.lightAmber.addBox(lensX, hy-0.02, z, 0.05, 0.13, 0.36)
	} else {
		ms.lightCyan.addBox(lensX, hy-0.02, z, 0.05, 0.13, 0.36)
	}
}

// Style 1: Military Submarine Pen Concrete Drydock ("pen").
func msbdBuildPen(ms *msbdMats, cfg msbdConfig, rng *msbdRNG) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	basinW := w * 0.52
	if basinW < 3.6 {
		basinW = 3.6
	}
	quayW := (w - basinW) * 0.5
	floorThick := 0.70
	deckY := math.Min(h*0.36, 3.2)
	if deckY < 2.0 {
		deckY = 2.0
	}
	waterY := deckY - 0.85
	if waterY < floorThick+0.35 {
		waterY = floorThick + 0.35
	}
	rearWallThick := math.Max(1.6, d*0.07)
	basinZ0 := -d*0.5 + rearWallThick
	basinZ1 := d * 0.5
	basinLen := basinZ1 - basinZ0

	// 1. Concrete drydock floor slab (beneath basin and side quays).
	ms.concrete.addBox(0, floorThick*0.5, 0, w, floorThick, d)

	// 2. Stepped concrete quay decks & lower drydock altars on port (-X) and starboard (+X).
	for _, side := range []float64{-1, 1} {
		// Main quay mass
		qx := side * (basinW*0.5 + quayW*0.5)
		ms.concrete.addBox(qx, floorThick+(deckY-floorThick)*0.5, 0, quayW, deckY-floorThick, d)

		// Lower stepped altar ledges inside the drydock basin for keel/hull shoring
		stepH := (deckY - floorThick) * 0.42
		stepW := math.Min(0.55, basinW*0.08)
		sx := side * (basinW*0.5 - stepW*0.5)
		ms.concrete.addBox(sx, floorThick+stepH*0.5, (basinZ0+basinZ1)*0.5, stepW, stepH, basinLen)

		// Rear upper blast-wall outer concrete pen walls (leaving open sea entrance at +Z)
		wallThick := math.Min(1.05, quayW*0.34)
		wallX := side * (w*0.5 - wallThick*0.5)
		wallH := h - deckY
		ms.concrete.addBox(wallX, deckY+wallH*0.5, 0, wallThick, wallH, d)

		// Reinforced concrete pilasters / buttresses along interior pen walls
		numBays := int(math.Max(3, math.Round(d/5.0)))
		for i := 0; i <= numBays; i++ {
			pz := -d*0.5 + float64(i)/float64(numBays)*d
			// Clamp end pilasters slightly inward
			if i == 0 {
				pz += 0.45
			} else if i == numBays {
				pz -= 0.45
			}
			pilX := side * (w*0.5 - wallThick - 0.24)
			ms.concrete.addBox(pilX, deckY+wallH*0.5, pz, 0.48, wallH, 0.58)

			// Concrete corbel bracket near upper wall for crane runway beam
			corbelY := h - 1.35
			if corbelY > deckY+1.1 {
				ms.concrete.addBox(side*(w*0.5-wallThick-0.55), corbelY, pz, 0.70, 0.45, 0.52)
			}

			// Floodlights mounted on interior pilasters
			if cfg.lights && i > 0 && i < numBays {
				lightY := math.Min(h-1.85, deckY+wallH*0.62)
				msbdAddFloodlight(ms, side*(w*0.5-wallThick-0.48), lightY, pz, -side, true)
			}
		}

		// Yellow hazard safety curb along the basin edge
		curbX := side * (basinW*0.5 + 0.14)
		ms.hazard.addBox(curbX, deckY+0.07, (basinZ0+basinZ1)*0.5, 0.24, 0.14, basinLen-0.2)

		// Heavy rubber dock fenders recessed along basin edge wall
		fenderCount := int(math.Max(3, math.Floor(basinLen/4.2)))
		for i := 0; i < fenderCount; i++ {
			fz := basinZ0 + (float64(i)+0.5)/float64(fenderCount)*basinLen
			fx := side * (basinW*0.5 - 0.08)
			ms.rubber.addCylinder(msbdVec3{fx, waterY - 0.15, fz}, msbdVec3{fx, deckY - 0.12, fz}, 0.16, 0.16, 10)
		}

		// Heavy mooring bollards along quay edge
		bollardCount := int(math.Max(3, math.Floor(basinLen/5.5)))
		for i := 0; i < bollardCount; i++ {
			bz := basinZ0 + (float64(i)+0.5)/float64(bollardCount)*basinLen
			bx := side * (basinW*0.5 + 0.62)
			msbdAddDoubleBollard(ms, bx, deckY, bz, true)
		}

		// Access ladders descending from quay deck to lower basin altar
		for _, frac := range []float64{0.22, 0.78} {
			lz := basinZ0 + frac*basinLen
			msbdAddAccessLadder(ms, side*(basinW*0.5), floorThick+stepH, deckY, lz, -side)
		}

		// Torpedo-loading steel rail tracks along both quay decks
		railCenterX := side * (basinW*0.5 + quayW*0.50)
		railGauge := math.Min(0.95, quayW*0.32)
		if railGauge >= 0.45 {
			rZ0 := basinZ0 + 0.6
			rZ1 := basinZ1 - 0.8
			rLen := rZ1 - rZ0
			for _, off := range []float64{-railGauge * 0.5, railGauge * 0.5} {
				ms.steelLight.addBox(railCenterX+off, deckY+0.045, (rZ0+rZ1)*0.5, 0.06, 0.09, rLen)
			}
			// Steel sleepers / tie plates
			tieCount := int(math.Max(6, math.Floor(rLen/1.1)))
			for i := 0; i <= tieCount; i++ {
				tz := rZ0 + float64(i)/float64(tieCount)*rLen
				ms.steel.addBox(railCenterX, deckY+0.015, tz, railGauge+0.26, 0.03, 0.12)
			}
		}
	}

	// 3. Rear concrete blast bulkhead & bunker header beam.
	rearWallH := h - floorThick
	ms.concrete.addBox(0, floorThick+rearWallH*0.5, -d*0.5+rearWallThick*0.5, w, rearWallH, rearWallThick)
	// Concrete blast canopy / roof ribs across the top of the pen
	ribCount := int(math.Max(3, math.Round(d/5.0)))
	for i := 0; i <= ribCount; i++ {
		rz := -d*0.5 + float64(i)/float64(ribCount)*d
		if i == 0 {
			rz += 0.45
		} else if i == ribCount {
			rz -= 0.45
		}
		ms.concrete.addBox(0, h+0.32, rz, w, 0.64, 0.62)
	}
	// Rear armored blast door frame on the back wall
	doorW := math.Min(3.2, basinW*0.42)
	doorH := math.Min(3.4, (h-deckY)*0.65)
	doorZ := basinZ0 + 0.08
	ms.steel.addBox(0, deckY+doorH*0.5, doorZ, doorW, doorH, 0.18)
	ms.hazard.addBox(0, deckY+doorH+0.12, doorZ+0.04, doorW+0.36, 0.18, 0.22)
	if cfg.lights {
		ms.lightAmber.addBox(-doorW*0.5-0.25, deckY+doorH+0.12, doorZ+0.12, 0.18, 0.18, 0.12)
		ms.lightAmber.addBox(doorW*0.5+0.25, deckY+doorH+0.12, doorZ+0.12, 0.18, 0.18, 0.12)
	}

	// 4. Wheeled torpedo-loading trolley on the starboard quay rail.
	trolleyX := basinW*0.5 + quayW*0.50
	trolleyZ := basinZ0 + basinLen*rng.rangeF(0.28, 0.68)
	railGauge := math.Min(0.95, quayW*0.32)
	if railGauge >= 0.45 {
		ms.steel.addBox(trolleyX, deckY+0.32, trolleyZ, railGauge+0.24, 0.16, 2.4)
		for _, wx := range []float64{-railGauge * 0.5, railGauge * 0.5} {
			for _, wz := range []float64{-0.85, 0.85} {
				ms.steelLight.addCylinder(
					msbdVec3{trolleyX + wx - 0.04, deckY + 0.18, trolleyZ + wz},
					msbdVec3{trolleyX + wx + 0.04, deckY + 0.18, trolleyZ + wz},
					0.12, 0.12, 10,
				)
			}
		}
		// Twin U-cradle saddles and a stowed torpedo casing on the cart
		for _, cz := range []float64{-0.7, 0.7} {
			ms.hazard.addBox(trolleyX, deckY+0.48, trolleyZ+cz, railGauge*0.75, 0.18, 0.14)
		}
		ms.steel.addCylinder(msbdVec3{trolleyX, deckY + 0.72, trolleyZ - 1.35}, msbdVec3{trolleyX, deckY + 0.72, trolleyZ + 1.25}, 0.22, 0.22, 12)
		ms.hazard.addCylinder(msbdVec3{trolleyX, deckY + 0.72, trolleyZ + 1.25}, msbdVec3{trolleyX, deckY + 0.72, trolleyZ + 1.55}, 0.22, 0.04, 12)
	}

	// 5. Floodable water basin channel.
	ms.water.addWaterPlane(0, waterY, (basinZ0+basinZ1)*0.5, basinW-0.06, basinLen-0.06, 6, 12)

	// 6. Overhead traveling bridge crane gantry.
	if cfg.crane {
		wallThick := math.Min(1.05, quayW*0.34)
		runwayX := w*0.5 - wallThick - 0.62
		runwayY := h - 1.02
		if runwayY < deckY+1.4 {
			runwayY = deckY + 1.4
		}
		// Longitudinal runway I-beams along both pen walls
		for _, side := range []float64{-1, 1} {
			ms.steel.addBox(side*runwayX, runwayY, (basinZ0+basinZ1)*0.5, 0.34, 0.36, basinLen)
			ms.steelLight.addBox(side*runwayX, runwayY+0.21, (basinZ0+basinZ1)*0.5, 0.10, 0.08, basinLen)
		}

		// Traveling crane bridge positioned deterministically along the bay
		bridgeZ := basinZ0 + basinLen*rng.rangeF(0.32, 0.66)
		bridgeSpan := runwayX*2 + 0.4
		bridgeY := runwayY + 0.48
		// Twin yellow-painted industrial box girders
		for _, dz := range []float64{-0.55, 0.55} {
			ms.hazard.addBox(0, bridgeY, bridgeZ+dz, bridgeSpan, 0.52, 0.28)
		}
		// End trucks riding on the runway rails
		for _, side := range []float64{-1, 1} {
			ms.steel.addBox(side*runwayX, runwayY+0.36, bridgeZ, 0.44, 0.32, 1.85)
		}
		// Maintenance catwalk grating & handrail on one side of bridge
		ms.steel.addBox(0, bridgeY+0.28, bridgeZ-0.98, bridgeSpan-0.8, 0.06, 0.55)
		ms.steelLight.addBox(0, bridgeY+0.92, bridgeZ-1.22, bridgeSpan-0.8, 0.05, 0.05)

		// Traveling hoist trolley & cable hook suspended over the water basin
		trolleyPosX := rng.rangeF(-basinW*0.24, basinW*0.24)
		ms.steel.addBox(trolleyPosX, bridgeY+0.44, bridgeZ, 1.35, 0.42, 1.32)
		ms.steelLight.addCylinder(
			msbdVec3{trolleyPosX - 0.38, bridgeY + 0.55, bridgeZ},
			msbdVec3{trolleyPosX + 0.38, bridgeY + 0.55, bridgeZ},
			0.22, 0.22, 12,
		)
		hookY := math.Max(deckY+0.95, bridgeY-2.6)
		for _, dx := range []float64{-0.18, 0.18} {
			ms.steelLight.addCylinder(msbdVec3{trolleyPosX + dx, bridgeY + 0.35, bridgeZ}, msbdVec3{trolleyPosX + dx, hookY + 0.25, bridgeZ}, 0.025, 0.025, 6)
		}
		ms.hazard.addBox(trolleyPosX, hookY+0.12, bridgeZ, 0.54, 0.36, 0.26)
		ms.steel.addCylinder(msbdVec3{trolleyPosX, hookY - 0.06, bridgeZ}, msbdVec3{trolleyPosX, hookY - 0.38, bridgeZ}, 0.06, 0.05, 8)
		if cfg.lights {
			ms.lightAmber.addBox(trolleyPosX, bridgeY-0.28, bridgeZ+0.72, 0.22, 0.14, 0.08)
		}
	}
}

// Style 2: Deep-Sea Research Submersible Moonpool Bay ("moonpool").
func msbdBuildMoonpool(ms *msbdMats, cfg msbdConfig, rng *msbdRNG) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height
	minSpan := math.Min(w, d)

	baseThick := 0.65
	deckY := math.Min(h*0.34, 2.2)
	if deckY < 1.5 {
		deckY = 1.5
	}
	waterY := deckY - 0.48
	wellR := minSpan * 0.26
	if wellR < 1.8 {
		wellR = 1.8
	}
	collarOuterR := wellR + 0.72

	// 1. Thick outer pressure-bay foundation & four surrounding deck quadrants forming a central recessed well.
	ms.concrete.addBox(0, baseThick*0.5, 0, w, baseThick, d)

	// Four outer deck slabs surrounding the octagonal moonpool opening
	slabH := deckY - baseThick
	slabY := baseThick + slabH*0.5
	marginX := (w*0.5 - wellR)
	marginZ := (d*0.5 - wellR)
	if marginX > 0.2 {
		ms.concrete.addBox(-(wellR + marginX*0.5), slabY, 0, marginX, slabH, d)
		ms.concrete.addBox(wellR+marginX*0.5, slabY, 0, marginX, slabH, d)
	}
	if marginZ > 0.2 {
		ms.concrete.addBox(0, slabY, -(wellR + marginZ*0.5), wellR*2, slabH, marginZ)
		ms.concrete.addBox(0, slabY, wellR+marginZ*0.5, wellR*2, slabH, marginZ)
	}

	// 2. Octagonal heavy steel deck collar & submerged steel well lining.
	angleOff := math.Pi / 8.0
	ms.steel.addRingPolygon(0, 0, baseThick, deckY+0.14, wellR-0.12, collarOuterR, 8, angleOff)
	// Hazard yellow bevel trim ring atop the octagonal collar
	ms.hazard.addRingPolygon(0, 0, deckY+0.14, deckY+0.24, wellR-0.08, wellR+0.28, 8, angleOff)

	// Glowing recessed deep-sea water surface inside the octagonal moonpool
	ms.water.addDiskPolygon(0, waterY, 0, wellR-0.06, 8, angleOff)

	// Underwater recessed cyan perimeter floodlights inside the well wall
	if cfg.lights {
		for i := 0; i < 8; i++ {
			a := angleOff + (float64(i)+0.5)/8.0*2*math.Pi
			rL := wellR - 0.14
			lx := math.Cos(a) * rL
			lz := math.Sin(a) * rL
			ms.lightCyan.addBox(lx, waterY-0.22, lz, 0.42, 0.16, 0.42)
		}
	}

	// Safety guardrails around 6 of the 8 octagonal collar sides (leaving +Z and -Z open for launch/boarding)
	railR := collarOuterR - 0.12
	for i := 0; i < 8; i++ {
		a0 := angleOff + float64(i)/8.0*2*math.Pi
		a1 := angleOff + float64(i+1)/8.0*2*math.Pi
		midA := (a0 + a1) * 0.5
		// Leave +Z and -Z embarkation gaps open
		if math.Abs(math.Sin(midA)) > 0.85 {
			continue
		}
		p0 := msbdVec3{math.Cos(a0) * railR, deckY + 0.14, math.Sin(a0) * railR}
		p1 := msbdVec3{math.Cos(a1) * railR, deckY + 0.14, math.Sin(a1) * railR}
		ms.steelLight.addCylinder(p0, msbdAdd(p0, msbdVec3{0, 1.05, 0}), 0.032, 0.032, 8)
		ms.steelLight.addCylinder(p1, msbdAdd(p1, msbdVec3{0, 1.05, 0}), 0.032, 0.032, 8)
		ms.steelLight.addCylinder(msbdAdd(p0, msbdVec3{0, 1.02, 0}), msbdAdd(p1, msbdVec3{0, 1.02, 0}), 0.028, 0.028, 8)
		ms.steelLight.addCylinder(msbdAdd(p0, msbdVec3{0, 0.54, 0}), msbdAdd(p1, msbdVec3{0, 0.54, 0}), 0.022, 0.022, 8)
	}

	// Submerged diver access ladder inside the moonpool wall on +X
	msbdAddAccessLadder(ms, wellR-0.12, baseThick+0.15, deckY+0.14, 0, -1)

	// 3. Corner pressure-bulkhead structural columns & overhead ring frame.
	colOffX := w*0.5 - 0.65
	colOffZ := d*0.5 - 0.65
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * colOffX
			cz := sz * colOffZ
			ms.steel.addBox(cx, deckY+(h-deckY)*0.5, cz, 0.72, h-deckY, 0.72)
			// Bolted pressure flange collars
			for _, fy := range []float64{deckY + 0.22, deckY + (h-deckY)*0.52, h - 0.25} {
				ms.steelLight.addBox(cx, fy, cz, 0.88, 0.14, 0.88)
			}
			// Pressure bulkhead status lights facing inward
			if cfg.lights {
				msbdAddFloodlight(ms, cx-sx*0.36, h-0.95, cz-sz*0.18, -sx, false)
			}
		}
	}
	// Upper structural perimeter tie beams connecting the 4 corner columns
	ms.steel.addBox(0, h-0.25, -colOffZ, w-0.6, 0.45, 0.45)
	ms.steel.addBox(0, h-0.25, colOffZ, w-0.6, 0.45, 0.45)
	ms.steel.addBox(-colOffX, h-0.25, 0, 0.45, 0.45, d-0.6)
	ms.steel.addBox(colOffX, h-0.25, 0, 0.45, 0.45, d-0.6)

	// 4. Twin hydraulic A-frame launch davit cranes straddling the moonpool.
	if cfg.crane {
		davitFootX := collarOuterR + 0.55
		if davitFootX > colOffX-0.65 {
			davitFootX = colOffX - 0.65
		}
		davitSpreadZ := math.Min(wellR*0.95, 2.2)
		davitTopY := h - 0.55
		leanZ := rng.rangeF(-0.35, 0.35)

		for _, side := range []float64{-1, 1} {
			fx := side * davitFootX
			// Heavy steel deck pivot pedestals
			for _, fz := range []float64{-davitSpreadZ, davitSpreadZ} {
				ms.steel.addBox(fx, deckY+0.26, fz, 0.56, 0.52, 0.56)
				// A-frame angled legs converging toward top crosshead
				ms.hazard.addBeam(
					msbdVec3{fx, deckY + 0.45, fz},
					msbdVec3{side * (wellR * 0.58), davitTopY, leanZ},
					0.24, 0.24,
				)
			}
			// Hydraulic actuation cylinder & chrome piston rod on outer side
			ms.steel.addCylinder(
				msbdVec3{fx + side*0.45, deckY + 0.22, 0},
				msbdVec3{side * (davitFootX*0.72 + wellR*0.18), deckY + (davitTopY-deckY)*0.52, leanZ * 0.5},
				0.12, 0.12, 10,
			)
			ms.steelLight.addCylinder(
				msbdVec3{side * (davitFootX*0.72 + wellR*0.18), deckY + (davitTopY-deckY)*0.52, leanZ * 0.5},
				msbdVec3{side * (wellR * 0.64), deckY + (davitTopY-deckY)*0.82, leanZ * 0.85},
				0.07, 0.07, 10,
			)
		}

		// Top A-frame cross-beam spanning above the moonpool center
		ms.hazard.addBeam(
			msbdVec3{-wellR * 0.62, davitTopY, leanZ},
			msbdVec3{wellR * 0.62, davitTopY, leanZ},
			0.34, 0.36,
		)
		// Central winch housing, sheave pulley, cable & submersible recovery harness
		ms.steel.addBox(0, davitTopY+0.32, leanZ, 1.15, 0.42, 0.68)
		ms.steelLight.addCylinder(msbdVec3{0, davitTopY - 0.18, leanZ}, msbdVec3{0, deckY + 1.15, leanZ}, 0.035, 0.035, 8)
		ms.hazard.addBox(0, deckY+1.05, leanZ, 0.65, 0.24, 0.42)
		if cfg.lights {
			ms.lightAmber.addBox(0, davitTopY+0.58, leanZ, 0.22, 0.16, 0.22)
		}
	}

	// 5. Diving gear rack (scuba/rebreather tanks + bench) on -X deck and telemetry control console on +X deck.
	rackX := -(wellR + marginX*0.58)
	if math.Abs(rackX) < colOffX-0.5 {
		rackZ := rng.rangeF(-1.2, 1.2)
		// Steel rack frame & timber gear bench
		ms.steel.addBox(rackX, deckY+0.68, rackZ, 0.62, 1.36, 2.4)
		ms.timber.addBox(rackX+0.42, deckY+0.45, rackZ, 0.48, 0.08, 2.2)
		ms.steel.addBox(rackX+0.42, deckY+0.22, rackZ-0.92, 0.42, 0.44, 0.08)
		ms.steel.addBox(rackX+0.42, deckY+0.22, rackZ+0.92, 0.42, 0.44, 0.08)
		// Row of pressurized diving cylinders
		for i := 0; i < 5; i++ {
			tz := rackZ - 0.88 + float64(i)*0.44
			ms.hazard.addCylinder(msbdVec3{rackX + 0.16, deckY + 0.52, tz}, msbdVec3{rackX + 0.16, deckY + 1.22, tz}, 0.11, 0.11, 10)
			ms.steelLight.addCylinder(msbdVec3{rackX + 0.16, deckY + 1.22, tz}, msbdVec3{rackX + 0.16, deckY + 1.36, tz}, 0.04, 0.03, 8)
		}
	}

	// Submersible launch control console on +X deck
	consX := wellR + marginX*0.58
	if math.Abs(consX) < colOffX-0.5 {
		consZ := rng.rangeF(-1.0, 1.0)
		ms.steel.addBox(consX, deckY+0.58, consZ, 0.72, 1.16, 1.55)
		ms.steelLight.addBox(consX-0.24, deckY+1.22, consZ, 0.45, 0.34, 1.35)
		if cfg.lights {
			ms.lightCyan.addBox(consX-0.48, deckY+1.24, consZ, 0.05, 0.24, 1.18)
		}
	}
}

// Style 3: Coastal Harbor Floating Submarine Pier Berth ("berth").
func msbdBuildBerth(ms *msbdMats, cfg msbdConfig, rng *msbdRNG) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	seabedY := 0.0
	waterY := 1.45
	pierDeckY := waterY + 0.82
	abutmentDeckY := pierDeckY + 0.95

	abutmentDepth := math.Max(3.0, d*0.14)
	abutZ0 := -d * 0.5
	abutZ1 := abutZ0 + abutmentDepth

	// 1. Harbor water surface spanning the entire berth footprint.
	ms.water.addWaterPlane(0, waterY, 0, w, d, 8, 12)

	// 2. Concrete shore abutment wall at -Z.
	ms.concrete.addBox(0, abutmentDeckY*0.5, (abutZ0+abutZ1)*0.5, w, abutmentDeckY, abutmentDepth)
	ms.hazard.addBox(0, abutmentDeckY+0.07, abutZ1-0.14, w, 0.14, 0.24)

	// 3. Floating steel/timber main submarine pontoon pier extending along +Z on the port (-X) side,
	//    leaving an open submarine mooring channel on the starboard (+X) side.
	pierW := math.Max(3.2, w*0.34)
	pierX := -w*0.5 + pierW*0.5 + 0.4
	pierZ0 := abutZ1 + 1.8
	pierZ1 := d*0.5 - 0.6
	pierLen := pierZ1 - pierZ0
	if pierLen < 4.0 {
		pierZ0 = abutZ1 + 0.6
		pierLen = pierZ1 - pierZ0
	}
	pierMidZ := (pierZ0 + pierZ1) * 0.5

	// Submerged steel pontoon float hulls
	ms.steel.addBox(pierX, waterY+0.20, pierMidZ, pierW-0.18, 0.96, pierLen)
	// Weathered timber decking planks along the floating pontoon
	plankCount := int(math.Max(12, math.Floor(pierLen/0.45)))
	plankPitch := pierLen / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := pierZ0 + (float64(i)+0.5)*plankPitch
		ms.timber.addBox(pierX, pierDeckY-0.05, pz, pierW, 0.10, plankPitch*0.86)
	}
	// Yellow hazard safety curbs along both edges of the pontoon
	ms.hazard.addBox(pierX+pierW*0.5-0.10, pierDeckY+0.06, pierMidZ, 0.18, 0.12, pierLen)
	ms.hazard.addBox(pierX-pierW*0.5+0.10, pierDeckY+0.06, pierMidZ, 0.18, 0.12, pierLen)

	// Cross-finger pier at the shoreward end forming an L-shaped submarine head-berth
	fingerW := w - pierW - 1.2
	if fingerW >= 2.2 {
		fingerDepth := 2.4
		fingerX := pierX + pierW*0.5 + fingerW*0.5
		fingerZ := pierZ0 + fingerDepth*0.5
		ms.steel.addBox(fingerX, waterY+0.20, fingerZ, fingerW, 0.94, fingerDepth)
		ms.timber.addBox(fingerX, pierDeckY-0.05, fingerZ, fingerW, 0.10, fingerDepth)
		ms.hazard.addBox(fingerX, pierDeckY+0.06, fingerZ+fingerDepth*0.5-0.10, fingerW, 0.12, 0.18)
	}

	// 4. Driven harbor guide pilings anchoring the floating pontoon.
	pilingCount := int(math.Max(4, math.Floor(pierLen/4.2)+1))
	for i := 0; i < pilingCount; i++ {
		pz := pierZ0 + 0.5 + float64(i)/float64(pilingCount-1)*(pierLen-1.0)
		// Outer guide piling with steel collar ring
		px := pierX - pierW*0.5 - 0.28
		ms.steel.addCylinder(msbdVec3{px, seabedY, pz}, msbdVec3{px, pierDeckY + 1.45, pz}, 0.22, 0.20, 10)
		ms.hazard.addCylinder(msbdVec3{px, pierDeckY + 1.15, pz}, msbdVec3{px, pierDeckY + 1.48, pz}, 0.23, 0.22, 10)
		ms.steelLight.addBox(px+0.24, pierDeckY+0.05, pz, 0.36, 0.22, 0.54)
	}

	// 5. Heavy dark rubber hull fenders along the submarine mooring face (+X side of pontoon).
	fenderCount := int(math.Max(4, math.Floor(pierLen/3.0)))
	fenderX := pierX + pierW*0.5 + 0.22
	for i := 0; i < fenderCount; i++ {
		fz := pierZ0 + (float64(i)+0.5)/float64(fenderCount)*pierLen
		// Cylindrical rubber fender bumper + horizontal rubbing timber strake
		ms.rubber.addCylinder(msbdVec3{fenderX, waterY - 0.15, fz}, msbdVec3{fenderX, pierDeckY - 0.05, fz}, 0.26, 0.26, 12)
		ms.steel.addBox(fenderX-0.18, pierDeckY-0.14, fz, 0.20, 0.14, 0.62)
	}
	ms.rubber.addBox(fenderX-0.06, waterY+0.32, pierMidZ, 0.16, 0.24, pierLen-0.4)

	// 6. Heavy mooring bollards & shore-power umbilical stanchions along the pier.
	stanchionCount := int(math.Max(3, math.Floor(pierLen/5.2)))
	for i := 0; i < stanchionCount; i++ {
		sz := pierZ0 + (float64(i)+0.5)/float64(stanchionCount)*pierLen
		// Mooring bollard near berth edge
		msbdAddDoubleBollard(ms, pierX+pierW*0.5-0.45, pierDeckY, sz-0.7, true)

		// Shore-power umbilical utility stanchion on outer edge
		ux := pierX - pierW*0.5 + 0.55
		ms.steel.addBox(ux, pierDeckY+0.68, sz, 0.56, 1.36, 0.72)
		ms.hazard.addBox(ux+0.29, pierDeckY+1.12, sz, 0.05, 0.22, 0.58)
		// Looped dark rubber umbilical power cable hanging from the stanchion
		ms.rubber.addCylinder(msbdVec3{ux + 0.34, pierDeckY + 0.72, sz - 0.14}, msbdVec3{ux + 0.34, pierDeckY + 0.72, sz + 0.14}, 0.22, 0.22, 10)
		ms.rubber.addBeam(msbdVec3{ux + 0.30, pierDeckY + 0.52, sz}, msbdVec3{pierX + pierW*0.35, pierDeckY + 0.08, sz + 0.28}, 0.07, 0.07)
		if cfg.lights {
			ms.lightAmber.addBox(ux, pierDeckY+1.44, sz, 0.18, 0.16, 0.18)
		}
	}

	// 7. Articulated steel gangway brow connecting the concrete shore abutment to the floating pier.
	gwW := math.Min(1.65, pierW*0.52)
	gwP0 := msbdVec3{pierX, abutmentDeckY + 0.05, abutZ1 - 0.25}
	gwP1 := msbdVec3{pierX, pierDeckY + 0.05, pierZ0 + 0.35}
	ms.steel.addBeam(gwP0, gwP1, gwW, 0.12)
	// Gangway side truss handrails
	for _, side := range []float64{-1, 1} {
		off := msbdVec3{side * gwW * 0.5, 0, 0}
		p0 := msbdAdd(gwP0, off)
		p1 := msbdAdd(gwP1, off)
		top0 := msbdAdd(p0, msbdVec3{0, 1.05, 0})
		top1 := msbdAdd(p1, msbdVec3{0, 1.05, 0})
		ms.steelLight.addBeam(top0, top1, 0.06, 0.06)
		ms.steelLight.addBeam(msbdAdd(p0, msbdVec3{0, 0.52, 0}), msbdAdd(p1, msbdVec3{0, 0.52, 0}), 0.04, 0.04)
		for k := 0; k <= 4; k++ {
			t := float64(k) / 4.0
			base := msbdAdd(msbdScaleVec(p0, 1-t), msbdScaleVec(p1, t))
			ms.steelLight.addCylinder(base, msbdAdd(base, msbdVec3{0, 1.05, 0}), 0.03, 0.03, 6)
		}
	}

	// Portable submarine boarding brow positioned along the berth edge
	browZ := pierZ0 + pierLen*rng.rangeF(0.38, 0.65)
	ms.steelLight.addBeam(
		msbdVec3{pierX + pierW*0.35, pierDeckY + 0.08, browZ},
		msbdVec3{pierX + pierW*0.5 + 1.85, pierDeckY + 0.45, browZ},
		1.05, 0.09,
	)
	for _, dz := range []float64{-0.52, 0.52} {
		ms.steelLight.addBeam(
			msbdVec3{pierX + pierW*0.35, pierDeckY + 1.02, browZ + dz},
			msbdVec3{pierX + pierW*0.5 + 1.85, pierDeckY + 1.38, browZ + dz},
			0.04, 0.04,
		)
	}

	// 8. Navigation beacon post at the seaward pierhead (+Z end).
	beaconX := pierX
	beaconZ := pierZ1 - 0.75
	beaconTopY := math.Max(pierDeckY+2.6, h)
	ms.steel.addBox(beaconX, pierDeckY+0.25, beaconZ, 0.76, 0.50, 0.76)
	ms.steel.addCylinder(msbdVec3{beaconX, pierDeckY + 0.50, beaconZ}, msbdVec3{beaconX, beaconTopY - 0.45, beaconZ}, 0.18, 0.11, 10)
	ms.hazard.addCylinder(msbdVec3{beaconX, beaconTopY - 1.15, beaconZ}, msbdVec3{beaconX, beaconTopY - 0.65, beaconZ}, 0.15, 0.13, 10)
	// Beacon lantern gallery & cap
	ms.steelLight.addCylinder(msbdVec3{beaconX, beaconTopY - 0.48, beaconZ}, msbdVec3{beaconX, beaconTopY - 0.36, beaconZ}, 0.34, 0.34, 12)
	ms.steel.addCylinder(msbdVec3{beaconX, beaconTopY - 0.04, beaconZ}, msbdVec3{beaconX, beaconTopY + 0.14, beaconZ}, 0.32, 0.06, 12)
	if cfg.lights {
		ms.lightCyan.addCylinder(msbdVec3{beaconX, beaconTopY - 0.36, beaconZ}, msbdVec3{beaconX, beaconTopY - 0.04, beaconZ}, 0.22, 0.22, 12)
	} else {
		ms.steelLight.addCylinder(msbdVec3{beaconX, beaconTopY - 0.36, beaconZ}, msbdVec3{beaconX, beaconTopY - 0.04, beaconZ}, 0.22, 0.22, 12)
	}

	// 9. Optional dockside slewing jib davit crane for stores/torpedo handling.
	if cfg.crane {
		craneX := pierX - pierW*0.12
		craneZ := pierZ0 + pierLen*rng.rangeF(0.22, 0.36)
		craneTopY := pierDeckY + math.Max(2.8, (h-pierDeckY)*0.85)
		ms.steel.addCylinder(msbdVec3{craneX, pierDeckY, craneZ}, msbdVec3{craneX, craneTopY, craneZ}, 0.26, 0.22, 12)
		boomTip := msbdVec3{craneX + 2.8, craneTopY + 1.15, craneZ + 0.35}
		ms.hazard.addBeam(msbdVec3{craneX, craneTopY - 0.25, craneZ}, boomTip, 0.24, 0.26)
		// Hydraulic luffing ram
		ms.steelLight.addCylinder(msbdVec3{craneX + 0.25, pierDeckY + 1.2, craneZ}, msbdVec3{craneX + 1.35, craneTopY + 0.35, craneZ + 0.15}, 0.07, 0.06, 8)
		// Hoist cable and hook over the submarine berth
		ms.steelLight.addCylinder(boomTip, msbdVec3{boomTip.x, pierDeckY + 1.4, boomTip.z}, 0.025, 0.025, 6)
		ms.hazard.addBox(boomTip.x, pierDeckY+1.30, boomTip.z, 0.36, 0.26, 0.22)
	}
}

func msbdBuild(opts msbdOptions) (*scenemodel.Built, msbdReport, error) {
	cfg, err := msbdResolveConfig(opts)
	if err != nil {
		return nil, msbdReport{}, err
	}

	ms := msbdNewMats()
	rng := msbdNewRNG(cfg.seed)

	switch cfg.style {
	case "pen":
		msbdBuildPen(ms, cfg, rng)
	case "moonpool":
		msbdBuildMoonpool(ms, cfg, rng)
	case "berth":
		msbdBuildBerth(ms, cfg, rng)
	default:
		return nil, msbdReport{}, fmt.Errorf("gen mesh submarinedock: unsupported style %q", cfg.style)
	}

	ms.ground()

	type msbdMatDef struct {
		sub      *msbdSubmesh
		mat      scenemodel.Material
		emissive bool
	}
	matDefs := []msbdMatDef{
		{
			sub: ms.concrete,
			mat: scenemodel.Material{
				Name:      "submarinedock_concrete",
				BaseColor: math3d.Vec4{X: 0.48, Y: 0.49, Z: 0.47, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.steel,
			mat: scenemodel.Material{
				Name:      "submarinedock_steel",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.30, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.82,
			},
		},
		{
			sub: ms.steelLight,
			mat: scenemodel.Material{
				Name:      "submarinedock_steel_light",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.72, Z: 0.75, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.90,
			},
		},
		{
			sub: ms.hazard,
			mat: scenemodel.Material{
				Name:      "submarinedock_hazard",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.68, Z: 0.12, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "submarinedock_rubber",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.timber,
			mat: scenemodel.Material{
				Name:      "submarinedock_timber",
				BaseColor: math3d.Vec4{X: 0.36, Y: 0.27, Z: 0.19, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.water,
			mat: scenemodel.Material{
				Name:        "submarinedock_water",
				BaseColor:   math3d.Vec4{X: 0.05, Y: 0.24, Z: 0.36, W: 0.74},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub:      ms.lightAmber,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "submarinedock_light_amber",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.76, Z: 0.28, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 2.4, Y: 1.5, Z: 0.35},
			},
		},
		{
			sub:      ms.lightCyan,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "submarinedock_light_cyan",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.92, Z: 1.0, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 0.35, Y: 2.1, Z: 2.6},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.emissive {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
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
	node := scene3d.NewNode("submarinedock")
	if err := root.AddChild(node); err != nil {
		return nil, msbdReport{}, fmt.Errorf("gen mesh submarinedock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"submarinedock": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "submarinedock",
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

	rep := msbdReport{
		Style:       cfg.style,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Crane:       cfg.crane,
		Lights:      cfg.lights,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   msbdCleanVec3(bMin),
		BoundsMax:   msbdCleanVec3(bMax),
	}
	return built, rep, nil
}

func msbdCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return out
}

func msbdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".msbd-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

func msbdWriteGLB(outPath string, opts msbdOptions) (msbdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msbdReport{}, errors.New("gen mesh submarinedock: output path is required")
	}

	built, rep, err := msbdBuild(opts)
	if err != nil {
		return msbdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msbdReport{}, fmt.Errorf("gen mesh submarinedock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msbdReport{}, fmt.Errorf("gen mesh submarinedock: mkdir: %w", err)
	}
	if err := msbdWriteFileAtomic(outPath, glbBytes); err != nil {
		return msbdReport{}, fmt.Errorf("gen mesh submarinedock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
