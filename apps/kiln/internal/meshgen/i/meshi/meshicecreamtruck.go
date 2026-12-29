package meshi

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

var MeshicecreamtruckCommand = &clikit.Command{
	Name:    "meshicecreamtruck",
	Summary: "Generate procedural neighborhood musical ice-cream van, vintage gelato step-van, and boardwalk soft-serve truck GLBs (retro, gelato, beach)",
	Define:  mictrDefine,
}

const (
	mictrDefaultStyle = "retro"
	mictrDefaultOpen  = true
	mictrDefaultLit   = true
	mictrDefaultSeed  = int64(1)
)

type mictrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   bool
	Lit    bool
	Seed   int64
}

type mictrReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        bool       `json:"open"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mictrResult struct {
	clikit.Result
	mictrReport
}

func mictrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mictrDefaultStyle, "ice-cream truck `style`: retro, gelato, or beach")
	fs.Float64Var(&width, "width", 0, "overall truck body `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall truck body `depth` (length) in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall truck body `height` in meters (0 uses style default)")
	clikit.OpenSwitchVar(fs, &open, "open", mictrDefaultOpen, "open `fraction`, 0 or 1: deploy striped awning, flip-down serving counter, and open serving window")
	fs.BoolVar(&lit, "lit", mictrDefaultLit, "enable glowing roof sign, serving counter lights, and headlights")
	fs.Int64Var(&seed, "seed", mictrDefaultSeed, "deterministic PRNG `seed` for menu tiles and counter props")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh icecreamtruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh icecreamtruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mictrValidStyle(style) {
			return clikit.Usagef("-style must be retro, gelato, or beach, got %q", style)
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

		opts := mictrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mictrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mictrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshicecreamtruck"},
			mictrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mictrValidStyle(s string) bool {
	switch s {
	case "retro", "gelato", "beach":
		return true
	default:
		return false
	}
}

func mictrDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "gelato":
		return 1.95, 4.65, 2.25
	case "beach":
		return 2.25, 5.25, 2.40
	default: // retro
		return 2.15, 5.40, 2.45
	}
}

type mictrConfig struct {
	style  string
	width  float64
	depth  float64
	height float64
	open   bool
	lit    bool
	seed   int64
}

func mictrResolveConfig(opts mictrOptions) (mictrConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mictrDefaultStyle
	}
	if !mictrValidStyle(style) {
		return mictrConfig{}, fmt.Errorf("gen mesh icecreamtruck: unknown style %q", style)
	}
	dw, dd, dh := mictrDefaultDims(style)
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
		return mictrConfig{}, fmt.Errorf("gen mesh icecreamtruck: invalid width %v", w)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d <= 0 {
		return mictrConfig{}, fmt.Errorf("gen mesh icecreamtruck: invalid depth %v", d)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h <= 0 {
		return mictrConfig{}, fmt.Errorf("gen mesh icecreamtruck: invalid height %v", h)
	}
	// Clamp minimum practical dimensions so vehicle sub-assemblies stay well-formed.
	if w < 1.45 {
		w = 1.45
	}
	if d < 3.40 {
		d = 3.40
	}
	if h < 1.85 {
		h = 1.85
	}
	return mictrConfig{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		open:   opts.Open,
		lit:    opts.Lit,
		seed:   opts.Seed,
	}, nil
}

// mictrRNG is a deterministic SplitMix64 PRNG.
type mictrRNG struct {
	state uint64
}

func mictrNewRNG(seed int64) *mictrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mictrRNG{state: s}
}

func (r *mictrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mictrRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mictrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mictrRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mictrVec3 struct {
	x, y, z float64
}

func mictrAdd(a, b mictrVec3) mictrVec3              { return mictrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mictrSub(a, b mictrVec3) mictrVec3              { return mictrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mictrScaleVec(a mictrVec3, s float64) mictrVec3 { return mictrVec3{a.x * s, a.y * s, a.z * s} }

func mictrCross(a, b mictrVec3) mictrVec3 {
	return mictrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mictrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mictrUnit(a mictrVec3) mictrVec3 {
	nx, ny, nz := mictrNormalize3(a.x, a.y, a.z)
	return mictrVec3{nx, ny, nz}
}

func mictrLen(a mictrVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mictrOrthoBasis(axis mictrVec3) (mictrVec3, mictrVec3, mictrVec3) {
	w := mictrUnit(axis)
	ref := mictrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mictrVec3{1, 0, 0}
	}
	u := mictrUnit(mictrCross(ref, w))
	v := mictrUnit(mictrCross(w, u))
	return u, v, w
}

// mictrSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mictrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mictrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mictrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mictrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mictrSubmesh) addQuad(a, b, c, d, n mictrVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func (m *mictrSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mictrVec3{x0, y0, z1}, mictrVec3{x1, y0, z1}, mictrVec3{x1, y1, z1}, mictrVec3{x0, y1, z1}, mictrVec3{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	m.addQuad(mictrVec3{x1, y0, z0}, mictrVec3{x0, y0, z0}, mictrVec3{x0, y1, z0}, mictrVec3{x1, y1, z0}, mictrVec3{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	m.addQuad(mictrVec3{x1, y0, z1}, mictrVec3{x1, y0, z0}, mictrVec3{x1, y1, z0}, mictrVec3{x1, y1, z1}, mictrVec3{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	m.addQuad(mictrVec3{x0, y0, z0}, mictrVec3{x0, y0, z1}, mictrVec3{x0, y1, z1}, mictrVec3{x0, y1, z0}, mictrVec3{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	m.addQuad(mictrVec3{x0, y1, z1}, mictrVec3{x1, y1, z1}, mictrVec3{x1, y1, z0}, mictrVec3{x0, y1, z0}, mictrVec3{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mictrVec3{x0, y0, z0}, mictrVec3{x1, y0, z0}, mictrVec3{x1, y0, z1}, mictrVec3{x0, y0, z1}, mictrVec3{0, -1, 0}, 0, 0, sx, sz)
}

// addBeam appends an oriented rectangular beam from p0 to p1 with cross-section (width, height).
func (m *mictrSubmesh) addBeam(p0, p1 mictrVec3, width, height float64) {
	axis := mictrSub(p1, p0)
	length := mictrLen(axis)
	if length < 1e-6 || width <= 1e-6 || height <= 1e-6 {
		return
	}
	u, v, w := mictrOrthoBasis(axis)
	hu := mictrScaleVec(u, width*0.5)
	hv := mictrScaleVec(v, height*0.5)

	c00 := mictrSub(mictrSub(p0, hu), hv)
	c10 := mictrSub(mictrAdd(p0, hu), hv)
	c11 := mictrAdd(mictrAdd(p0, hu), hv)
	c01 := mictrAdd(mictrSub(p0, hu), hv)

	d00 := mictrSub(mictrSub(p1, hu), hv)
	d10 := mictrSub(mictrAdd(p1, hu), hv)
	d11 := mictrAdd(mictrAdd(p1, hu), hv)
	d01 := mictrAdd(mictrSub(p1, hu), hv)

	negU := mictrScaleVec(u, -1)
	negV := mictrScaleVec(v, -1)
	negW := mictrScaleVec(w, -1)

	m.addQuad(c00, c10, d10, d00, negV, 0, 0, width, length)
	m.addQuad(c10, c11, d11, d10, u, 0, 0, height, length)
	m.addQuad(c11, c01, d01, d11, v, 0, 0, width, length)
	m.addQuad(c01, c00, d00, d01, negU, 0, 0, height, length)
	m.addQuad(c01, c11, c10, c00, negW, 0, 0, width, height)
	m.addQuad(d00, d10, d11, d01, w, 0, 0, width, height)
}

// addSlopedSlab appends a rectangular panel lying along (x0,y0) -> (x1,y1) extruded along Z in [z0, z1]
// with thickness t perpendicular to the slope.
func (m *mictrSubmesh) addSlopedSlab(x0, y0, x1, y1, z0, z1, thickness float64) {
	dx, dy := x1-x0, y1-y0
	span := math.Hypot(dx, dy)
	dz := z1 - z0
	if span < 1e-6 || dz < 1e-6 || thickness <= 1e-6 {
		return
	}
	// Upward-right normal in XY plane.
	nx, ny := -dy/span, dx/span
	if ny < 0 {
		nx, ny = -nx, -ny
	}
	ht := thickness * 0.5
	ox, oy := nx*ht, ny*ht

	// Top surface (normal +n), bottom surface (normal -n)
	t00 := mictrVec3{x0 + ox, y0 + oy, z1}
	t10 := mictrVec3{x1 + ox, y1 + oy, z1}
	t11 := mictrVec3{x1 + ox, y1 + oy, z0}
	t01 := mictrVec3{x0 + ox, y0 + oy, z0}

	b00 := mictrVec3{x0 - ox, y0 - oy, z1}
	b10 := mictrVec3{x1 - ox, y1 - oy, z1}
	b11 := mictrVec3{x1 - ox, y1 - oy, z0}
	b01 := mictrVec3{x0 - ox, y0 - oy, z0}

	nUp := mictrVec3{nx, ny, 0}
	nDn := mictrVec3{-nx, -ny, 0}
	nEnd0 := mictrUnit(mictrVec3{-dx, -dy, 0})
	nEnd1 := mictrUnit(mictrVec3{dx, dy, 0})

	m.addQuad(t00, t10, t11, t01, nUp, 0, 0, span, dz)
	m.addQuad(b01, b11, b10, b00, nDn, 0, 0, span, dz)
	m.addQuad(b00, b10, t10, t00, mictrVec3{0, 0, 1}, 0, 0, span, thickness)
	m.addQuad(b11, b01, t01, t11, mictrVec3{0, 0, -1}, 0, 0, span, thickness)
	m.addQuad(b01, b00, t00, t01, nEnd0, 0, 0, dz, thickness)
	m.addQuad(b10, b11, t11, t10, nEnd1, 0, 0, dz, thickness)
}

// addCylinder appends a closed cylinder or frustum along p0 -> p1.
func (m *mictrSubmesh) addCylinder(p0, p1 mictrVec3, r0, r1 float64, segs int) {
	axis := mictrSub(p1, p0)
	length := mictrLen(axis)
	if length < 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	u, v, w := mictrOrthoBasis(axis)
	negW := mictrScaleVec(w, -1)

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

		dir0 := mictrAdd(mictrScaleVec(u, c0), mictrScaleVec(v, s0))
		dir1 := mictrAdd(mictrScaleVec(u, c1), mictrScaleVec(v, s1))

		q0 := mictrAdd(p0, mictrScaleVec(dir0, r0))
		q1 := mictrAdd(p0, mictrScaleVec(dir1, r0))
		q2 := mictrAdd(p1, mictrScaleVec(dir1, r1))
		q3 := mictrAdd(p1, mictrScaleVec(dir0, r1))

		n0 := mictrUnit(mictrAdd(mictrScaleVec(dir0, nRad), mictrScaleVec(w, nAx)))
		n1 := mictrUnit(mictrAdd(mictrScaleVec(dir1, nRad), mictrScaleVec(w, nAx)))

		v0 := m.addVertex(q0.x, q0.y, q0.z, n0.x, n0.y, n0.z, t0, 0)
		v1 := m.addVertex(q1.x, q1.y, q1.z, n1.x, n1.y, n1.z, t1, 0)
		v2 := m.addVertex(q2.x, q2.y, q2.z, n1.x, n1.y, n1.z, t1, length)
		v3 := m.addVertex(q3.x, q3.y, q3.z, n0.x, n0.y, n0.z, t0, length)
		m.addTri(v0, v1, v2)
		m.addTri(v0, v2, v3)
	}

	if r0 > 1e-6 {
		center := m.addVertex(p0.x, p0.y, p0.z, negW.x, negW.y, negW.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			pt := mictrAdd(p0, mictrAdd(mictrScaleVec(u, c*r0), mictrScaleVec(v, s*r0)))
			ring[i] = m.addVertex(pt.x, pt.y, pt.z, negW.x, negW.y, negW.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}

	if r1 > 1e-6 {
		center := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			pt := mictrAdd(p1, mictrAdd(mictrScaleVec(u, c*r1), mictrScaleVec(v, s*r1)))
			ring[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

// addTorus appends a closed torus centered at center around axis.
func (m *mictrSubmesh) addTorus(center, axis mictrVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 6 || minSegs < 4 {
		return
	}
	u, v, w := mictrOrthoBasis(axis)
	base := uint32(len(m.positions))
	stride := uint32(minSegs + 1)

	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		phi := tu * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mictrAdd(mictrScaleVec(u, cp), mictrScaleVec(v, sp))
		ringCenter := mictrAdd(center, mictrScaleVec(radDir, majorR))
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			theta := tv * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mictrUnit(mictrAdd(mictrScaleVec(radDir, ct), mictrScaleVec(w, st)))
			p := mictrAdd(ringCenter, mictrScaleVec(n, minorR))
			m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu, tv)
		}
	}

	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride + 1
			i3 := i0 + stride
			m.addTri(i0, i3, i2)
			m.addTri(i0, i2, i1)
		}
	}
}

// addEllipsoid appends an axis-aligned ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mictrSubmesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || latSegs < 4 || lonSegs < 6 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(lonSegs + 1)

	for iy := 0; iy <= latSegs; iy++ {
		v := float64(iy) / float64(latSegs)
		phi := v * math.Pi
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		for ix := 0; ix <= lonSegs; ix++ {
			u := float64(ix) / float64(lonSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st

			nx, ny, nz := mictrNormalize3(sp*ct/rx, cp/ry, sp*st/rz)
			m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}

	for iy := 0; iy < latSegs; iy++ {
		for ix := 0; ix < lonSegs; ix++ {
			i0 := base + uint32(iy)*stride + uint32(ix)
			i1 := i0 + 1
			i2 := i0 + stride + 1
			i3 := i0 + stride
			if iy > 0 {
				m.addTri(i0, i1, i2)
			}
			if iy < latSegs-1 {
				m.addTri(i0, i2, i3)
			}
		}
	}
}

type mictrMeshSet struct {
	paintLower   *mictrSubmesh
	paintUpper   *mictrSubmesh
	accent       *mictrSubmesh
	awningWhite  *mictrSubmesh
	chrome       *mictrSubmesh
	aluminum     *mictrSubmesh
	waffle       *mictrSubmesh
	swirlA       *mictrSubmesh
	swirlB       *mictrSubmesh
	glass        *mictrSubmesh
	rubber       *mictrSubmesh
	darkInterior *mictrSubmesh
	wood         *mictrSubmesh
	glowWarm     *mictrSubmesh
	glowNeon     *mictrSubmesh
}

func mictrNewMeshSet() *mictrMeshSet {
	return &mictrMeshSet{
		paintLower:   &mictrSubmesh{},
		paintUpper:   &mictrSubmesh{},
		accent:       &mictrSubmesh{},
		awningWhite:  &mictrSubmesh{},
		chrome:       &mictrSubmesh{},
		aluminum:     &mictrSubmesh{},
		waffle:       &mictrSubmesh{},
		swirlA:       &mictrSubmesh{},
		swirlB:       &mictrSubmesh{},
		glass:        &mictrSubmesh{},
		rubber:       &mictrSubmesh{},
		darkInterior: &mictrSubmesh{},
		wood:         &mictrSubmesh{},
		glowWarm:     &mictrSubmesh{},
		glowNeon:     &mictrSubmesh{},
	}
}

func (ms *mictrMeshSet) all() []*mictrSubmesh {
	return []*mictrSubmesh{
		ms.paintLower, ms.paintUpper, ms.accent, ms.awningWhite,
		ms.chrome, ms.aluminum, ms.waffle, ms.swirlA, ms.swirlB,
		ms.glass, ms.rubber, ms.darkInterior, ms.wood, ms.glowWarm, ms.glowNeon,
	}
}

type mictrPalette struct {
	paintLower math3d.Vec4
	paintUpper math3d.Vec4
	accent     math3d.Vec4
	swirlA     math3d.Vec4
	swirlB     math3d.Vec4
	neonBase   math3d.Vec4
	neonEmis   math3d.Vec3
}

func mictrStylePalette(style string) mictrPalette {
	switch style {
	case "gelato":
		return mictrPalette{
			paintLower: math3d.Vec4{X: 0.62, Y: 0.87, Z: 0.77, W: 1.0}, // pastel mint
			paintUpper: math3d.Vec4{X: 0.97, Y: 0.95, Z: 0.89, W: 1.0}, // warm cream
			accent:     math3d.Vec4{X: 0.84, Y: 0.30, Z: 0.26, W: 1.0}, // Italian terracotta-red
			swirlA:     math3d.Vec4{X: 0.66, Y: 0.84, Z: 0.56, W: 1.0}, // pistachio gelato
			swirlB:     math3d.Vec4{X: 0.98, Y: 0.93, Z: 0.72, W: 1.0}, // limoncello cream
			neonBase:   math3d.Vec4{X: 1.0, Y: 0.56, Z: 0.42, W: 1.0},
			neonEmis:   math3d.Vec3{X: 2.2, Y: 0.95, Z: 0.55},
		}
	case "beach":
		return mictrPalette{
			paintLower: math3d.Vec4{X: 0.24, Y: 0.74, Z: 0.92, W: 1.0}, // boardwalk sky-blue
			paintUpper: math3d.Vec4{X: 0.98, Y: 0.98, Z: 0.95, W: 1.0}, // sunlit white
			accent:     math3d.Vec4{X: 0.98, Y: 0.42, Z: 0.30, W: 1.0}, // sunset coral
			swirlA:     math3d.Vec4{X: 0.98, Y: 0.36, Z: 0.52, W: 1.0}, // watermelon-berry popsicle
			swirlB:     math3d.Vec4{X: 1.0, Y: 0.85, Z: 0.28, W: 1.0},  // pineapple-mango swirl
			neonBase:   math3d.Vec4{X: 0.26, Y: 0.95, Z: 0.98, W: 1.0},
			neonEmis:   math3d.Vec3{X: 0.40, Y: 2.2, Z: 2.5},
		}
	default: // retro
		return mictrPalette{
			paintLower: math3d.Vec4{X: 0.95, Y: 0.68, Z: 0.76, W: 1.0}, // pastel strawberry pink
			paintUpper: math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.90, W: 1.0}, // vanilla cream
			accent:     math3d.Vec4{X: 0.88, Y: 0.16, Z: 0.20, W: 1.0}, // cherry red stripes
			swirlA:     math3d.Vec4{X: 0.97, Y: 0.54, Z: 0.68, W: 1.0}, // strawberry soft-serve
			swirlB:     math3d.Vec4{X: 0.99, Y: 0.97, Z: 0.88, W: 1.0}, // vanilla soft-serve
			neonBase:   math3d.Vec4{X: 1.0, Y: 0.34, Z: 0.54, W: 1.0},
			neonEmis:   math3d.Vec3{X: 2.4, Y: 0.55, Z: 1.15},
		}
	}
}

// mictrBuild constructs the complete procedural ice-cream truck scene.
func mictrBuild(opts mictrOptions) (*scenemodel.Built, mictrReport, error) {
	cfg, err := mictrResolveConfig(opts)
	if err != nil {
		return nil, mictrReport{}, err
	}

	rng := mictrNewRNG(cfg.seed)
	ms := mictrNewMeshSet()

	wheelR := math.Min(0.36, cfg.height*0.155)
	groundClear := wheelR * 0.82
	wheelZFront := cfg.depth * 0.30
	wheelZRear := -cfg.depth * 0.28

	// 1. Chassis, axles, wheel wells, and 4 grounded wheels.
	mictrBuildChassisAndWheels(ms, cfg, wheelR, groundClear, wheelZFront, wheelZRear)

	// 2. Main two-tone van bodywork, roof cap, chrome beltline, and bumpers.
	beltY := groundClear + (cfg.height-groundClear)*0.48
	roofY := cfg.height
	mictrBuildBodyShell(ms, cfg, groundClear, beltY, roofY, wheelR, wheelZFront, wheelZRear)

	// 3. Cab front nose, windshield, headlights, grille, side mirrors, and interior seats.
	mictrBuildCabFront(ms, cfg, groundClear, beltY, roofY)

	// 4. Curbside (+X) serving window, interior counter/soft-serve machine, awning, and menu board.
	mictrBuildServingSide(ms, cfg, rng, groundClear, beltY, roofY)

	// 5. Driver side (-X) trim/emblem and rear double doors / taillights.
	mictrBuildDriverSideAndRear(ms, cfg, groundClear, beltY, roofY)

	// 6. Style-specific roof superstructure (giant swirl-cone mascot, PA speaker horn, signs).
	switch cfg.style {
	case "gelato":
		mictrBuildRoofGelato(ms, cfg, rng, roofY)
	case "beach":
		mictrBuildRoofBeach(ms, cfg, rng, roofY)
	default:
		mictrBuildRoofRetro(ms, cfg, rng, roofY)
	}

	// Ground exactly to y = 0 so tires rest cleanly on the ground plane.
	mictrGroundAll(ms)

	pal := mictrStylePalette(cfg.style)

	type mictrMatDef struct {
		sub      *mictrSubmesh
		mat      scenemodel.Material
		emissive bool
	}

	matDefs := []mictrMatDef{
		{
			sub: ms.paintLower,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_paint_lower",
				BaseColor: pal.paintLower,
				Roughness: 0.22,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.paintUpper,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_paint_upper",
				BaseColor: pal.paintUpper,
				Roughness: 0.24,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.accent,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_accent",
				BaseColor: pal.accent,
				Roughness: 0.42,
				Metallic:  0.06,
			},
		},
		{
			sub: ms.awningWhite,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_awning_white",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.96, Z: 0.94, W: 1.0},
				Roughness: 0.76,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.chrome,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_chrome",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.94,
			},
		},
		{
			sub: ms.aluminum,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_aluminum",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.80, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.82,
			},
		},
		{
			sub: ms.waffle,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_waffle_cone",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.58, Z: 0.28, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.swirlA,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_swirl_primary",
				BaseColor: pal.swirlA,
				Roughness: 0.34,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.swirlB,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_swirl_secondary",
				BaseColor: pal.swirlB,
				Roughness: 0.32,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:        "icecreamtruck_glass",
				BaseColor:   math3d.Vec4{X: 0.16, Y: 0.28, Z: 0.36, W: 0.52},
				Roughness:   0.08,
				Metallic:    0.10,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_rubber",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.darkInterior,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_interior",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.wood,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_wood",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.33, Z: 0.18, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.02,
			},
		},
		{
			sub:      ms.glowWarm,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_glow_warm",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.78, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.04,
				Emissive:  math3d.Vec3{X: 2.5, Y: 2.0, Z: 1.15},
			},
		},
		{
			sub:      ms.glowNeon,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "icecreamtruck_glow_neon",
				BaseColor: pal.neonBase,
				Roughness: 0.18,
				Metallic:  0.04,
				Emissive:  pal.neonEmis,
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("icecreamtruck")
	if err := root.AddChild(node); err != nil {
		return nil, mictrReport{}, fmt.Errorf("gen mesh icecreamtruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"icecreamtruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "icecreamtruck",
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

	rep := mictrReport{
		Style:       cfg.style,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Open:        cfg.open,
		Lit:         cfg.lit,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mictrCleanVec3(bMin),
		BoundsMax:   mictrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mictrGroundAll(ms *mictrMeshSet) {
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

func mictrBuildChassisAndWheels(ms *mictrMeshSet, cfg mictrConfig, wheelR, groundClear, zFront, zRear float64) {
	halfW := cfg.width * 0.5
	tireW := math.Max(0.18, cfg.width*0.105)
	trackX := halfW - tireW*0.42

	// Steel chassis underbody frame rails & crossmembers.
	railX := halfW * 0.56
	for _, sx := range []float64{-1, 1} {
		ms.darkInterior.addBox(sx*railX, groundClear+0.06, 0, 0.10, 0.12, cfg.depth*0.86)
	}
	ms.darkInterior.addBox(0, groundClear+0.08, 0, cfg.width*0.86, 0.08, cfg.depth*0.88)

	// Axles + rear differential housing.
	ms.darkInterior.addCylinder(
		mictrVec3{-trackX, wheelR, zFront},
		mictrVec3{trackX, wheelR, zFront},
		0.045, 0.045, 10,
	)
	ms.darkInterior.addCylinder(
		mictrVec3{-trackX, wheelR, zRear},
		mictrVec3{trackX, wheelR, zRear},
		0.052, 0.052, 10,
	)
	ms.darkInterior.addEllipsoid(0, wheelR, zRear, 0.12, 0.11, 0.12, 8, 12)

	// Exhaust pipe exiting under rear-left.
	ms.aluminum.addCylinder(
		mictrVec3{-railX * 0.85, groundClear - 0.02, -cfg.depth * 0.10},
		mictrVec3{-railX * 0.85, groundClear - 0.03, -cfg.depth*0.50 - 0.04},
		0.032, 0.035, 10,
	)

	// Four detailed wheels resting on y = 0.
	wheelPositions := []struct {
		x    float64
		z    float64
		side float64
	}{
		{-trackX, zFront, -1},
		{trackX, zFront, 1},
		{-trackX, zRear, -1},
		{trackX, zRear, 1},
	}

	for _, wp := range wheelPositions {
		inX := wp.x - wp.side*tireW*0.5
		outX := wp.x + wp.side*tireW*0.5
		// Main rubber tire cylinder.
		ms.rubber.addCylinder(
			mictrVec3{inX, wheelR, wp.z},
			mictrVec3{outX, wheelR, wp.z},
			wheelR*0.97, wheelR*0.97, 24,
		)
		// Rounded sidewall torus rings for authentic tire shoulder.
		ms.rubber.addTorus(
			mictrVec3{wp.x + wp.side*tireW*0.30, wheelR, wp.z},
			mictrVec3{1, 0, 0},
			wheelR*0.79, wheelR*0.21, 24, 10,
		)
		ms.rubber.addTorus(
			mictrVec3{wp.x - wp.side*tireW*0.30, wheelR, wp.z},
			mictrVec3{1, 0, 0},
			wheelR*0.79, wheelR*0.21, 24, 10,
		)

		// Whitewall accent ring on retro & gelato styles.
		if cfg.style == "retro" || cfg.style == "gelato" {
			ms.awningWhite.addCylinder(
				mictrVec3{outX - wp.side*0.008, wheelR, wp.z},
				mictrVec3{outX + wp.side*0.008, wheelR, wp.z},
				wheelR*0.74, wheelR*0.74, 20,
			)
		}

		// Chrome rim & deep-dish hubcap.
		rimR := wheelR * 0.56
		if cfg.style == "beach" {
			rimR = wheelR * 0.62
		}
		ms.chrome.addCylinder(
			mictrVec3{outX - wp.side*0.012, wheelR, wp.z},
			mictrVec3{outX + wp.side*0.022, wheelR, wp.z},
			rimR, rimR*0.92, 20,
		)
		ms.chrome.addEllipsoid(
			outX+wp.side*0.022, wheelR, wp.z,
			0.035, rimR*0.46, rimR*0.46, 8, 14,
		)

		// Painted center cap ring on retro/gelato.
		if cfg.style != "beach" {
			ms.paintLower.addCylinder(
				mictrVec3{outX + wp.side*0.020, wheelR, wp.z},
				mictrVec3{outX + wp.side*0.028, wheelR, wp.z},
				rimR*0.74, rimR*0.72, 18,
			)
		}

		// Dark wheel well arch liner behind each wheel.
		ms.darkInterior.addBox(wp.x-wp.side*0.05, wheelR+wheelR*0.42, wp.z, tireW*1.1, wheelR*0.95, wheelR*2.25)

		// Mudflap behind rear wheels.
		if wp.z < 0 {
			ms.rubber.addBox(wp.x, groundClear*0.62, wp.z-wheelR*1.12, tireW*0.96, groundClear*0.95, 0.024)
		}
	}
}

func mictrBuildBodyShell(ms *mictrMeshSet, cfg mictrConfig, groundClear, beltY, roofY, wheelR, zFront, zRear float64) {
	w := cfg.width
	d := cfg.depth
	halfW := w * 0.5
	halfD := d * 0.5

	lowerH := beltY - groundClear
	upperH := roofY - beltY

	// Cab nose starts around z = +0.26*d.
	cabSplitZ := d * 0.24
	rearZ := -halfD
	frontZ := halfD

	// Lower body main volume (recessed slightly around cab nose for gelato).
	bodyLen := d * 0.94
	if cfg.style == "gelato" {
		// Tapered classic European café van front lower nose.
		mainLen := cabSplitZ - rearZ
		ms.paintLower.addBox(0, groundClear+lowerH*0.5, rearZ+mainLen*0.5, w, lowerH, mainLen)
		noseLen := frontZ - cabSplitZ - 0.06
		ms.paintLower.addBox(0, groundClear+lowerH*0.48, cabSplitZ+noseLen*0.5, w*0.95, lowerH*0.96, noseLen)
	} else {
		ms.paintLower.addBox(0, groundClear+lowerH*0.5, -0.02, w, lowerH, bodyLen)
	}

	// Wheel-arch fender flares along lower sides.
	for _, sx := range []float64{-1, 1} {
		for _, wz := range []float64{zFront, zRear} {
			flareX := sx * (halfW + 0.025)
			ms.chrome.addBox(flareX, groundClear+wheelR*0.62, wz, 0.045, 0.06, wheelR*2.25)
			ms.paintLower.addBox(flareX-sx*0.008, groundClear+wheelR*0.68, wz, 0.038, 0.07, wheelR*2.15)
		}
	}

	// Chrome beltline rub-rail & accent pinstripe wrapping the van waist.
	ms.chrome.addBox(0, beltY, -0.02, w+0.045, 0.055, bodyLen+0.03)
	ms.accent.addBox(0, beltY-0.065, -0.02, w+0.028, 0.075, bodyLen+0.01)
	if cfg.style == "beach" {
		// Extra bright horizontal surfboard-style lower stripe.
		ms.awningWhite.addBox(0, beltY-0.16, -0.02, w+0.022, 0.065, bodyLen)
		ms.accent.addBox(0, beltY-0.23, -0.02, w+0.022, 0.055, bodyLen)
	}

	// Upper cabin/cargo body: leave open cavity on curbside (+X) for serving window.
	// Split upper body into:
	// - Rear wall section
	// - Driver-side wall (-X)
	// - Roof header beam above serving window
	// - Front & rear curbside pillars flanking the serving window
	wallT := 0.10
	winZ0 := -d * 0.24
	winZ1 := d * 0.16
	winY1 := roofY - 0.22

	// Driver-side (-X) upper full wall.
	upperDepth := cabSplitZ - rearZ
	ms.paintUpper.addBox(-halfW+wallT*0.5, beltY+upperH*0.5, rearZ+upperDepth*0.5, wallT, upperH, upperDepth)

	// Rear upper wall.
	ms.paintUpper.addBox(0, beltY+upperH*0.5, rearZ+wallT*0.5, w, upperH, wallT)

	// Curbside (+X) pillars & header around serving window.
	rearPillarLen := winZ0 - rearZ
	if rearPillarLen > 0.05 {
		ms.paintUpper.addBox(halfW-wallT*0.5, beltY+upperH*0.5, rearZ+rearPillarLen*0.5, wallT, upperH, rearPillarLen)
	}
	frontPillarLen := cabSplitZ - winZ1
	if frontPillarLen > 0.05 {
		ms.paintUpper.addBox(halfW-wallT*0.5, beltY+upperH*0.5, winZ1+frontPillarLen*0.5, wallT, upperH, frontPillarLen)
	}
	headerH := roofY - winY1
	ms.paintUpper.addBox(halfW-wallT*0.5, winY1+headerH*0.5, (winZ0+winZ1)*0.5, wallT, headerH, winZ1-winZ0)

	// Interior floor, dark inner walls, and ceiling lining visible through serving window.
	ms.darkInterior.addBox(0, beltY-0.02, (winZ0+winZ1)*0.5, w-wallT*2.2, 0.06, upperDepth*0.92)
	ms.darkInterior.addBox(-halfW+wallT+0.03, beltY+upperH*0.48, (winZ0+winZ1)*0.5, 0.05, upperH*0.92, upperDepth*0.88)
	ms.darkInterior.addBox(0, roofY-0.08, (winZ0+winZ1)*0.5, w-wallT*2.0, 0.05, upperDepth*0.88)

	// Rounded roof cap & chrome rain gutters.
	roofDepth := bodyLen * 0.94
	roofCenterZ := -0.04
	ms.paintUpper.addBox(0, roofY+0.04, roofCenterZ, w*0.96, 0.09, roofDepth)
	ms.paintUpper.addBox(0, roofY+0.10, roofCenterZ, w*0.84, 0.07, roofDepth*0.94)
	if cfg.style == "gelato" {
		// Extra curved vintage café roof dome.
		ms.paintUpper.addBox(0, roofY+0.15, roofCenterZ, w*0.68, 0.06, roofDepth*0.84)
	}
	// Chrome roof rain-gutter trim rails on left and right edges.
	for _, sx := range []float64{-1, 1} {
		ms.chrome.addBox(sx*(halfW+0.015), roofY+0.01, roofCenterZ, 0.035, 0.03, roofDepth+0.04)
	}

	// Front and rear chrome bumpers with rubber bumperettes.
	bumperY := groundClear + 0.08
	for _, sz := range []float64{-1, 1} {
		bz := sz * (halfD + 0.03)
		ms.chrome.addBox(0, bumperY, bz, w+0.08, 0.14, 0.11)
		for _, sx := range []float64{-0.32, 0.32} {
			ms.rubber.addBox(sx*w, bumperY+0.02, bz+sz*0.06, 0.09, 0.18, 0.05)
		}
	}
}

func mictrBuildCabFront(ms *mictrMeshSet, cfg mictrConfig, groundClear, beltY, roofY float64) {
	w := cfg.width
	d := cfg.depth
	halfW := w * 0.5
	halfD := d * 0.5
	cabSplitZ := d * 0.24
	cabLen := halfD - cabSplitZ - 0.04
	upperH := roofY - beltY

	// Cab side pillars (A-pillars & B-pillars) and roof brow.
	pillarT := 0.09
	winTopY := roofY - 0.16
	winBotY := beltY + 0.06
	winH := winTopY - winBotY

	// Sloped windshield front A-pillars & top visor.
	noseTopZ := halfD - 0.18
	if cfg.style == "gelato" {
		noseTopZ = halfD - 0.28
	}
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW - pillarT*0.55)
		ms.paintUpper.addBeam(
			mictrVec3{px, winBotY, halfD - 0.06},
			mictrVec3{px, roofY + 0.02, noseTopZ},
			pillarT, pillarT,
		)
		// Cab side door lower window sill & tinted cab door glass.
		ms.glass.addBox(sx*(halfW-0.04), winBotY+winH*0.5, cabSplitZ+cabLen*0.46, 0.03, winH*0.86, cabLen*0.74)
		// Chrome door handle.
		ms.chrome.addBox(sx*(halfW+0.02), beltY-0.12, cabSplitZ+0.20, 0.035, 0.035, 0.14)
	}

	// Center windshield divider mullion (classic split windshield on retro & gelato).
	if cfg.style == "retro" || cfg.style == "gelato" {
		ms.chrome.addBeam(
			mictrVec3{0, winBotY, halfD - 0.05},
			mictrVec3{0, winTopY + 0.03, noseTopZ + 0.01},
			0.035, 0.045,
		)
	}

	// Front roof header brow and sun visor.
	ms.paintUpper.addBox(0, roofY-0.07, noseTopZ+0.02, w*0.98, 0.18, 0.22)
	visorColor := ms.accent
	if cfg.style == "gelato" {
		visorColor = ms.paintLower
	}
	visorColor.addBox(0, roofY-0.02, noseTopZ+0.20, w*1.02, 0.045, 0.22)

	// Sloped tinted windshield glass pane.
	wsBase := mictrVec3{0, winBotY + 0.02, halfD - 0.07}
	wsTop := mictrVec3{0, winTopY + 0.01, noseTopZ}
	wsMid := mictrScaleVec(mictrAdd(wsBase, wsTop), 0.5)
	wsLen := mictrLen(mictrSub(wsTop, wsBase))
	ms.glass.addBeam(
		mictrVec3{0, wsBase.y, wsBase.z},
		mictrVec3{0, wsTop.y, wsTop.z},
		w*0.88, 0.03,
	)
	_ = wsMid
	_ = wsLen

	// Windshield wipers (rubber blades).
	for _, sx := range []float64{-0.22, 0.22} {
		ms.rubber.addBeam(
			mictrVec3{sx * w, winBotY + 0.02, halfD - 0.04},
			mictrVec3{(sx + 0.12) * w, winBotY + 0.28, halfD - 0.09},
			0.02, 0.02,
		)
	}

	// Cab interior dashboard, steering wheel & two seats (visible through windshield).
	dashZ := halfD - 0.34
	ms.darkInterior.addBox(0, beltY-0.02, dashZ, w*0.84, 0.22, 0.36)
	ms.darkInterior.addTorus(
		mictrVec3{-w * 0.26, beltY + 0.18, dashZ - 0.22},
		mictrVec3{0, 0.45, 0.89},
		0.17, 0.022, 16, 8,
	)
	for _, sx := range []float64{-0.26, 0.26} {
		seatZ := cabSplitZ + 0.26
		ms.darkInterior.addBox(sx*w, groundClear+0.42, seatZ, 0.44, 0.14, 0.44)
		ms.darkInterior.addBox(sx*w, groundClear+0.78, seatZ-0.18, 0.42, 0.58, 0.12)
	}

	// Front chrome radiator grille.
	grilleY := groundClear + (beltY-groundClear)*0.48
	grilleW := w * 0.48
	grilleH := (beltY - groundClear) * 0.44
	ms.darkInterior.addBox(0, grilleY, halfD-0.01, grilleW, grilleH, 0.06)
	barCount := 5
	if cfg.style == "beach" {
		barCount = 6
	}
	for i := 0; i < barCount; i++ {
		t := float64(i)/float64(barCount-1) - 0.5
		ms.chrome.addBox(0, grilleY+t*grilleH*0.82, halfD+0.022, grilleW*0.96, 0.024, 0.026)
	}
	ms.chrome.addBox(0, grilleY, halfD+0.018, grilleW+0.05, 0.03, 0.03)
	ms.chrome.addBox(0, grilleY+grilleH*0.5, halfD+0.018, grilleW+0.05, 0.03, 0.03)
	ms.chrome.addBox(0, grilleY-grilleH*0.5, halfD+0.018, grilleW+0.05, 0.03, 0.03)

	// Twin round headlights with chrome bezels + turn signals.
	hlY := grilleY + grilleH*0.14
	hlX := w * 0.34
	hlLens := ms.glass
	if cfg.lit {
		hlLens = ms.glowWarm
	}
	for _, sx := range []float64{-1, 1} {
		ms.chrome.addCylinder(
			mictrVec3{sx * hlX, hlY, halfD - 0.02},
			mictrVec3{sx * hlX, hlY, halfD + 0.045},
			0.115, 0.105, 16,
		)
		hlLens.addEllipsoid(sx*hlX, hlY, halfD+0.04, 0.088, 0.088, 0.035, 8, 14)

		// Amber turn signal indicator below headlight.
		turnMat := ms.accent
		if cfg.lit {
			turnMat = ms.glowWarm
		}
		turnMat.addBox(sx*hlX, hlY-0.16, halfD+0.02, 0.10, 0.045, 0.035)
	}

	// Chrome side-view mirrors on tubular brackets.
	mirrorY := beltY + upperH*0.36
	mirrorZ := halfD - 0.42
	for _, sx := range []float64{-1, 1} {
		ms.chrome.addBeam(
			mictrVec3{sx * halfW, mirrorY + 0.14, mirrorZ},
			mictrVec3{sx * (halfW + 0.18), mirrorY + 0.12, mirrorZ + 0.05},
			0.018, 0.018,
		)
		ms.chrome.addBeam(
			mictrVec3{sx * halfW, mirrorY - 0.12, mirrorZ},
			mictrVec3{sx * (halfW + 0.18), mirrorY - 0.10, mirrorZ + 0.05},
			0.018, 0.018,
		)
		ms.chrome.addBox(sx*(halfW+0.19), mirrorY+0.01, mirrorZ+0.05, 0.04, 0.24, 0.13)
	}
}

func mictrBuildServingSide(ms *mictrMeshSet, cfg mictrConfig, rng *mictrRNG, groundClear, beltY, roofY float64) {
	w := cfg.width
	d := cfg.depth
	halfW := w * 0.5
	winZ0 := -d * 0.24
	winZ1 := d * 0.16
	winLen := winZ1 - winZ0
	winMidZ := (winZ0 + winZ1) * 0.5
	winY0 := beltY + 0.04
	winY1 := roofY - 0.22
	winH := winY1 - winY0

	// Aluminum window frame surround around the serving cutout.
	frameX := halfW + 0.006
	ms.aluminum.addBox(frameX, winY0, winMidZ, 0.055, 0.045, winLen+0.06)
	ms.aluminum.addBox(frameX, winY1, winMidZ, 0.055, 0.045, winLen+0.06)
	ms.aluminum.addBox(frameX, (winY0+winY1)*0.5, winZ0, 0.055, winH+0.04, 0.045)
	ms.aluminum.addBox(frameX, (winY0+winY1)*0.5, winZ1, 0.055, winH+0.04, 0.045)

	// Interior stainless-steel serving counter, soft-serve machine, & freezer chest.
	ms.chrome.addBox(halfW-0.30, beltY+0.03, winMidZ, 0.52, 0.05, winLen*0.96)
	ms.darkInterior.addBox(halfW-0.34, beltY-0.28, winMidZ, 0.46, 0.58, winLen*0.92)

	// Soft-serve dispenser machine inside serving bay.
	machZ := winZ0 + winLen*0.26
	ms.aluminum.addBox(halfW-0.38, beltY+0.36, machZ, 0.34, 0.62, 0.38)
	ms.chrome.addBox(halfW-0.20, beltY+0.44, machZ, 0.05, 0.18, 0.28)
	for _, dz := range []float64{-0.08, 0.0, 0.08} {
		ms.accent.addCylinder(
			mictrVec3{halfW - 0.18, beltY + 0.48, machZ + dz},
			mictrVec3{halfW - 0.14, beltY + 0.56, machZ + dz},
			0.012, 0.015, 8,
		)
	}

	// Gelato display freezer with glass sneeze guard or cone dispenser rack.
	if cfg.style == "gelato" {
		dispZ := winZ0 + winLen*0.68
		ms.chrome.addBox(halfW-0.32, beltY+0.16, dispZ, 0.42, 0.22, 0.64)
		ms.glass.addSlopedSlab(halfW-0.12, beltY+0.26, halfW-0.38, beltY+0.42, dispZ-0.30, dispZ+0.30, 0.022)
		// Colorful gelato tubs visible inside.
		ms.swirlA.addBox(halfW-0.28, beltY+0.27, dispZ-0.16, 0.26, 0.06, 0.20)
		ms.swirlB.addBox(halfW-0.28, beltY+0.27, dispZ+0.12, 0.26, 0.06, 0.20)
	} else {
		// Stack of waffle cones on interior counter.
		coneZ := winZ0 + winLen*0.74
		ms.chrome.addCylinder(
			mictrVec3{halfW - 0.28, beltY + 0.05, coneZ},
			mictrVec3{halfW - 0.28, beltY + 0.36, coneZ},
			0.045, 0.045, 10,
		)
		ms.waffle.addCylinder(
			mictrVec3{halfW - 0.28, beltY + 0.34, coneZ},
			mictrVec3{halfW - 0.28, beltY + 0.50, coneZ},
			0.032, 0.048, 10,
		)
	}

	// Interior warm serving counter strip light when lit.
	if cfg.lit {
		ms.glowWarm.addBox(halfW-0.18, winY1-0.05, winMidZ, 0.08, 0.04, winLen*0.86)
	} else {
		ms.aluminum.addBox(halfW-0.18, winY1-0.05, winMidZ, 0.08, 0.04, winLen*0.86)
	}

	// Sliding glass window or beach flip-up serving hatch.
	if cfg.style == "beach" {
		if cfg.open {
			// Flip-up serving hatch raised outward at ~70 degrees + twin aluminum gas struts.
			hatchOutX := halfW + winH*0.86
			hatchOutY := winY1 + winH*0.26
			ms.paintUpper.addSlopedSlab(halfW+0.02, winY1, hatchOutX, hatchOutY, winZ0, winZ1, 0.05)
			ms.accent.addSlopedSlab(halfW+0.02, winY1+0.032, hatchOutX, hatchOutY+0.032, winZ0+0.06, winZ1-0.06, 0.018)
			for _, sz := range []float64{winZ0 + 0.08, winZ1 - 0.08} {
				ms.aluminum.addCylinder(
					mictrVec3{halfW + 0.01, winY0 + winH*0.55, sz},
					mictrVec3{halfW + winH*0.52, winY1 + winH*0.14, sz},
					0.016, 0.016, 8,
				)
			}
		} else {
			// Closed flush serving hatch.
			ms.paintUpper.addBox(halfW-0.01, (winY0+winY1)*0.5, winMidZ, 0.05, winH, winLen)
			ms.chrome.addBox(halfW+0.025, winY0+0.12, winMidZ, 0.025, 0.03, 0.22)
		}
	} else {
		// Dual sliding glass panes (retro & gelato).
		paneLen := winLen * 0.51
		if cfg.open {
			// Both panes slid toward rear of window, leaving front ~52% wide open.
			ms.glass.addBox(halfW-0.01, (winY0+winY1)*0.5, winZ0+paneLen*0.5, 0.022, winH*0.94, paneLen)
			ms.glass.addBox(halfW-0.038, (winY0+winY1)*0.5, winZ0+paneLen*0.54, 0.022, winH*0.94, paneLen*0.96)
			ms.aluminum.addBox(halfW-0.005, (winY0+winY1)*0.5, winZ0+paneLen, 0.035, winH*0.94, 0.03)
		} else {
			// Closed flush across entire opening.
			ms.glass.addBox(halfW-0.01, (winY0+winY1)*0.5, winZ0+paneLen*0.5, 0.022, winH*0.94, paneLen)
			ms.glass.addBox(halfW-0.035, (winY0+winY1)*0.5, winZ1-paneLen*0.5, 0.022, winH*0.94, paneLen)
			ms.aluminum.addBox(halfW-0.005, (winY0+winY1)*0.5, winMidZ, 0.04, winH*0.94, 0.035)
		}
	}

	// Exterior chrome fold-down serving counter shelf.
	counterLen := winLen * 0.94
	counterDepth := 0.34
	if cfg.open {
		// Deployed horizontally outward with angled chrome support brackets.
		ms.chrome.addBox(halfW+counterDepth*0.5, winY0-0.02, winMidZ, counterDepth, 0.045, counterLen)
		if cfg.style == "gelato" || cfg.style == "beach" {
			ms.wood.addBox(halfW+counterDepth*0.5, winY0+0.005, winMidZ, counterDepth*0.86, 0.018, counterLen*0.94)
		}
		for _, sz := range []float64{winZ0 + 0.24, winZ1 - 0.24} {
			ms.chrome.addBeam(
				mictrVec3{halfW + 0.01, winY0 - 0.28, sz},
				mictrVec3{halfW + counterDepth*0.84, winY0 - 0.04, sz},
				0.028, 0.028,
			)
		}
		// Small deterministic counter props (napkin dispenser, cone cups).
		mictrBuildCounterProps(ms, rng, halfW+counterDepth*0.48, winY0+0.015, winZ0+0.25, winZ1-0.25)
	} else {
		// Folded flat against the lower body wall.
		ms.chrome.addBox(halfW+0.025, winY0-counterDepth*0.52, winMidZ, 0.04, counterDepth, counterLen)
	}

	// Striped retractable awning above serving window (for retro & gelato; beach gets a striped valance canopy when open).
	awningZ0 := winZ0 - 0.14
	awningZ1 := winZ1 + 0.14
	awningY := winY1 + 0.08
	if cfg.open {
		if cfg.style != "beach" {
			awningOut := 0.72
			awningDrop := 0.26
			if cfg.style == "gelato" {
				awningOut = 0.84
				awningDrop = 0.34
			}
			stripes := 8
			stripeW := (awningZ1 - awningZ0) / float64(stripes)
			for i := 0; i < stripes; i++ {
				sz0 := awningZ0 + float64(i)*stripeW
				sz1 := sz0 + stripeW
				target := ms.accent
				if i%2 == 1 {
					target = ms.awningWhite
				}
				target.addSlopedSlab(halfW+0.02, awningY, halfW+awningOut, awningY-awningDrop, sz0, sz1, 0.032)
				// Hanging valance flap along front edge (scalloped look via shorter/longer tabs for gelato).
				flapH := 0.13
				if cfg.style == "gelato" && i%2 == 0 {
					flapH = 0.17
				}
				target.addBox(halfW+awningOut, awningY-awningDrop-flapH*0.5, (sz0+sz1)*0.5, 0.028, flapH, stripeW*0.98)
			}
			// Aluminum awning arms.
			for _, sz := range []float64{awningZ0 + 0.06, awningZ1 - 0.06} {
				ms.aluminum.addBeam(
					mictrVec3{halfW + 0.01, awningY - 0.34, sz},
					mictrVec3{halfW + awningOut*0.92, awningY - awningDrop*0.92, sz},
					0.026, 0.026,
				)
			}
		} else {
			// Beach style: colorful striped valance strip along the flip-up hatch outer edge.
			hatchOutX := halfW + winH*0.86
			hatchOutY := winY1 + winH*0.26
			stripes := 8
			stripeW := winLen / float64(stripes)
			for i := 0; i < stripes; i++ {
				sz0 := winZ0 + float64(i)*stripeW
				target := ms.accent
				if i%2 == 1 {
					target = ms.awningWhite
				}
				target.addBox(hatchOutX, hatchOutY-0.08, sz0+stripeW*0.5, 0.03, 0.14, stripeW*0.98)
			}
		}
	} else {
		// Rolled awning cassette housing above window.
		ms.aluminum.addCylinder(
			mictrVec3{halfW + 0.055, awningY, awningZ0},
			mictrVec3{halfW + 0.055, awningY, awningZ1},
			0.055, 0.055, 12,
		)
	}

	// Side colorful menu board panel mounted aft of the serving window.
	menuZ := (winZ0 + (-d * 0.48)) * 0.5
	menuSpan := math.Min(0.85, math.Abs(winZ0-(-d*0.46))*0.78)
	if menuSpan > 0.32 {
		mictrBuildMenuBoard(ms, rng, halfW+0.016, beltY+0.36, menuZ, menuSpan, 0.72, cfg.style)
	}

	// Curbside entry step below cab door.
	ms.chrome.addBox(halfW+0.04, groundClear-0.02, d*0.32, 0.12, 0.04, 0.46)
}

func mictrBuildCounterProps(ms *mictrMeshSet, rng *mictrRNG, x, baseY, z0, z1 float64) {
	// Stainless napkin dispenser near one end of the counter.
	napZ := z0 + (z1-z0)*0.16
	ms.aluminum.addBox(x, baseY+0.075, napZ, 0.10, 0.15, 0.12)
	ms.awningWhite.addBox(x+0.052, baseY+0.08, napZ, 0.012, 0.09, 0.08)

	// 2-3 miniature ice-cream cup / cone props placed deterministically from seed.
	propCount := 2 + rng.intn(2)
	for i := 0; i < propCount; i++ {
		t := 0.42 + float64(i)*0.22 + rng.rangeF(-0.04, 0.04)
		pz := z0 + (z1-z0)*t
		px := x + rng.rangeF(-0.04, 0.04)
		// Cup or cone stand + scoop.
		ms.waffle.addCylinder(
			mictrVec3{px, baseY, pz},
			mictrVec3{px, baseY + 0.09, pz},
			0.026, 0.036, 10,
		)
		scoopMat := ms.swirlA
		if i%2 == 1 {
			scoopMat = ms.swirlB
		}
		scoopMat.addEllipsoid(px, baseY+0.115, pz, 0.038, 0.036, 0.038, 8, 10)
	}
}

func mictrBuildMenuBoard(ms *mictrMeshSet, rng *mictrRNG, x, cy, cz, spanZ, heightY float64, style string) {
	// Outer border frame (wood for gelato/beach, chrome for retro).
	frameMat := ms.chrome
	if style == "gelato" || style == "beach" {
		frameMat = ms.wood
	}
	frameMat.addBox(x, cy, cz, 0.032, heightY+0.06, spanZ+0.06)

	// Backing panel (dark chalkboard for gelato, crisp white menu panel for retro/beach).
	backMat := ms.awningWhite
	if style == "gelato" {
		backMat = ms.darkInterior
	}
	backMat.addBox(x+0.012, cy, cz, 0.018, heightY, spanZ)

	// Grid of colorful flavor/popsicle tiles.
	cols := 3
	rows := 3
	tileZ := (spanZ * 0.80) / float64(cols)
	tileY := (heightY * 0.72) / float64(rows)
	tileMats := []*mictrSubmesh{ms.swirlA, ms.swirlB, ms.accent, ms.waffle, ms.paintLower}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			tz := cz + (float64(c)-float64(cols-1)*0.5)*tileZ
			ty := cy + (float64(r)-float64(rows-1)*0.5)*tileY - 0.02
			m := tileMats[(r*cols+c+rng.intn(len(tileMats)))%len(tileMats)]
			m.addBox(x+0.024, ty, tz, 0.014, tileY*0.66, tileZ*0.72)
		}
	}
}

func mictrBuildDriverSideAndRear(ms *mictrMeshSet, cfg mictrConfig, groundClear, beltY, roofY float64) {
	w := cfg.width
	d := cfg.depth
	halfW := w * 0.5
	halfD := d * 0.5

	// Driver side (-X): decorative ice-cream medallion badge & service louvered vent.
	badgeX := -halfW - 0.012
	badgeY := beltY + (roofY-beltY)*0.50
	ms.chrome.addCylinder(
		mictrVec3{badgeX + 0.01, badgeY, -d * 0.04},
		mictrVec3{badgeX - 0.016, badgeY, -d * 0.04},
		0.30, 0.28, 20,
	)
	ms.accent.addCylinder(
		mictrVec3{badgeX - 0.012, badgeY, -d * 0.04},
		mictrVec3{badgeX - 0.024, badgeY, -d * 0.04},
		0.24, 0.24, 18,
	)
	// Mini relief cone inside driver-side badge.
	ms.waffle.addCylinder(
		mictrVec3{badgeX - 0.024, badgeY - 0.16, -d * 0.04},
		mictrVec3{badgeX - 0.024, badgeY + 0.02, -d * 0.04},
		0.015, 0.075, 10,
	)
	ms.swirlB.addEllipsoid(badgeX-0.026, badgeY+0.06, -d*0.04, 0.028, 0.08, 0.08, 8, 10)

	// Side service access vents near rear-left.
	for i := 0; i < 4; i++ {
		vy := groundClear + 0.28 + float64(i)*0.075
		ms.darkInterior.addBox(-halfW-0.008, vy, -d*0.36, 0.02, 0.032, 0.42)
	}

	// Rear (-Z) double doors, recessed rear windows, chrome handles, license plate, and taillights.
	rearX := -halfD - 0.01
	ms.darkInterior.addBox(0, (groundClear+roofY)*0.5, rearX, 0.025, roofY-groundClear-0.20, 0.02)
	for _, sx := range []float64{-0.26, 0.26} {
		// Rear door glass panes.
		ms.glass.addBox(sx*w, beltY+(roofY-beltY)*0.54, rearX-0.005, w*0.34, (roofY-beltY)*0.48, 0.03)
		ms.aluminum.addBox(sx*w, beltY+(roofY-beltY)*0.54, rearX+0.002, w*0.38, (roofY-beltY)*0.52, 0.02)
		// Rear door handle.
		ms.chrome.addBox(sx*0.24, beltY-0.06, rearX-0.02, 0.035, 0.12, 0.035)
	}

	// Rear license plate with chrome bezel.
	ms.chrome.addBox(0, groundClear+0.34, rearX-0.01, 0.34, 0.17, 0.025)
	ms.awningWhite.addBox(0, groundClear+0.34, rearX-0.018, 0.30, 0.13, 0.018)

	// Rear taillights.
	tailMat := ms.accent
	if cfg.lit {
		tailMat = ms.glowNeon
	}
	for _, sx := range []float64{-1, 1} {
		tx := sx * (halfW - 0.16)
		ms.chrome.addBox(tx, groundClear+0.44, rearX-0.012, 0.13, 0.24, 0.04)
		tailMat.addBox(tx, groundClear+0.44, rearX-0.028, 0.095, 0.19, 0.03)
	}

	// Rear spare wheel cover on gelato style.
	if cfg.style == "gelato" {
		ms.paintLower.addCylinder(
			mictrVec3{0, groundClear + 0.52, rearX},
			mictrVec3{0, groundClear + 0.52, rearX - 0.18},
			0.34, 0.33, 20,
		)
		ms.chrome.addTorus(
			mictrVec3{0, groundClear + 0.52, rearX - 0.16},
			mictrVec3{0, 0, 1},
			0.33, 0.025, 20, 8,
		)
	}
}

func mictrBuildRoofRetro(ms *mictrMeshSet, cfg mictrConfig, rng *mictrRNG, roofY float64) {
	w := cfg.width
	d := cfg.depth
	baseY := roofY + 0.13

	// Oversized giant soft-serve swirl cone mascot centered on roof.
	coneZ := -d * 0.04
	mictrBuildSwirlCone(ms, 0, baseY, coneZ, 1.05, true, rng)

	// Brushed aluminum PA chime speaker horn mounted forward-curbside of the cone.
	mictrBuildPAHorn(ms, w*0.24, baseY, d*0.24, 1.0)

	// Illuminated front & side roof marquee sign box ("ICE CREAM" marquee).
	signZ := d * 0.30
	signW := w * 0.72
	signH := 0.26
	ms.chrome.addBox(0, baseY+signH*0.5, signZ, signW+0.06, signH+0.05, 0.16)
	faceMat := ms.awningWhite
	if cfg.lit {
		faceMat = ms.glowWarm
	}
	faceMat.addBox(0, baseY+signH*0.5, signZ+0.075, signW, signH, 0.03)
	// Decorative red/neon lettering bars across the marquee face.
	barMat := ms.accent
	if cfg.lit {
		barMat = ms.glowNeon
	}
	for i := -3; i <= 3; i++ {
		bx := float64(i) * (signW * 0.115)
		barMat.addBox(bx, baseY+signH*0.5, signZ+0.094, signW*0.065, signH*0.48, 0.016)
	}

	// Chrome roof utility rack rails at rear.
	rackZ := -d * 0.34
	ms.chrome.addBox(0, baseY+0.07, rackZ, w*0.72, 0.035, 0.55)
	for _, sx := range []float64{-0.34, 0.34} {
		for _, dz := range []float64{-0.24, 0.24} {
			ms.chrome.addCylinder(
				mictrVec3{sx * w, baseY, rackZ + dz},
				mictrVec3{sx * w, baseY + 0.08, rackZ + dz},
				0.02, 0.02, 8,
			)
		}
	}
}

func mictrBuildRoofGelato(ms *mictrMeshSet, cfg mictrConfig, rng *mictrRNG, roofY float64) {
	w := cfg.width
	d := cfg.depth
	baseY := roofY + 0.17

	// Vintage wooden-framed double-sided roof chalkboard sign running longitudinally.
	boardLen := d * 0.44
	boardH := 0.48
	boardZ := -d * 0.05
	// Angled A-frame chalkboard panels.
	ms.wood.addBox(0, baseY+boardH*0.5+0.06, boardZ, 0.14, boardH+0.08, boardLen+0.08)
	ms.darkInterior.addBox(0, baseY+boardH*0.5+0.06, boardZ, 0.165, boardH*0.86, boardLen*0.92)
	// Chalk menu accent lines on both faces.
	lineMat := ms.awningWhite
	if cfg.lit {
		lineMat = ms.glowWarm
	}
	for _, sx := range []float64{-1, 1} {
		lineMat.addBox(sx*0.09, baseY+boardH*0.68+0.06, boardZ, 0.014, 0.05, boardLen*0.72)
		ms.swirlB.addBox(sx*0.09, baseY+boardH*0.46+0.06, boardZ, 0.014, 0.035, boardLen*0.58)
		ms.swirlA.addBox(sx*0.09, baseY+boardH*0.30+0.06, boardZ, 0.014, 0.035, boardLen*0.64)
	}
	// Chrome mounting stanchions under chalkboard.
	for _, dz := range []float64{-boardLen * 0.38, boardLen * 0.38} {
		ms.chrome.addCylinder(
			mictrVec3{0, baseY - 0.02, boardZ + dz},
			mictrVec3{0, baseY + 0.08, boardZ + dz},
			0.025, 0.025, 10,
		)
	}

	// Sculpted gelato swirl cup mascot at front of roof.
	mictrBuildSwirlCone(ms, 0, baseY-0.02, d*0.26, 0.72, false, rng)

	// Compact brushed aluminum PA speaker bell near front-left.
	mictrBuildPAHorn(ms, -w*0.25, baseY-0.02, d*0.22, 0.78)

	// Vintage chrome perimeter roof rack at rear.
	for _, sx := range []float64{-0.36, 0.36} {
		ms.chrome.addCylinder(
			mictrVec3{sx * w, baseY + 0.10, -d * 0.40},
			mictrVec3{sx * w, baseY + 0.10, -d * 0.24},
			0.018, 0.018, 8,
		)
	}
	ms.chrome.addCylinder(
		mictrVec3{-w * 0.36, baseY + 0.10, -d * 0.40},
		mictrVec3{w * 0.36, baseY + 0.10, -d * 0.40},
		0.018, 0.018, 8,
	)
}

func mictrBuildRoofBeach(ms *mictrMeshSet, cfg mictrConfig, rng *mictrRNG, roofY float64) {
	w := cfg.width
	d := cfg.depth
	baseY := roofY + 0.13

	// Twin oversized roof signs: sculpted soft-serve swirl cone + giant tropical popsicle sign.
	mictrBuildSwirlCone(ms, -w*0.16, baseY, d*0.04, 0.88, true, rng)
	mictrBuildPopsicleSign(ms, w*0.18, baseY, -d*0.14, 0.96)

	// Illuminated neon menu header bar spanning the curbside roofline.
	barLen := d * 0.56
	barZ := -d * 0.04
	barX := w*0.5 - 0.12
	ms.aluminum.addBox(barX, baseY+0.14, barZ, 0.10, 0.24, barLen)
	neonMat := ms.accent
	if cfg.lit {
		neonMat = ms.glowNeon
	}
	neonMat.addBox(barX+0.055, baseY+0.14, barZ, 0.032, 0.16, barLen*0.92)
	if cfg.lit {
		ms.glowWarm.addBox(barX+0.068, baseY+0.23, barZ, 0.026, 0.028, barLen*0.90)
		ms.glowWarm.addBox(barX+0.068, baseY+0.05, barZ, 0.026, 0.028, barLen*0.90)
	}

	// PA music speaker horn mounted front-center.
	mictrBuildPAHorn(ms, 0, baseY, d*0.30, 0.95)

	// Boardwalk roof rack rails on driver side.
	ms.chrome.addCylinder(
		mictrVec3{-w * 0.38, baseY + 0.09, -d * 0.36},
		mictrVec3{-w * 0.38, baseY + 0.09, d * 0.22},
		0.022, 0.022, 10,
	)
	for _, pz := range []float64{-d * 0.32, -d * 0.06, d * 0.18} {
		ms.chrome.addCylinder(
			mictrVec3{-w * 0.38, baseY, pz},
			mictrVec3{-w * 0.38, baseY + 0.09, pz},
			0.02, 0.02, 8,
		)
	}
}

// mictrBuildSwirlCone builds an oversized roof soft-serve swirl cone (or gelato cup) mascot.
func mictrBuildSwirlCone(ms *mictrMeshSet, cx, baseY, cz, scale float64, tallCone bool, rng *mictrRNG) {
	// Chrome mounting pedestal flange.
	ms.chrome.addCylinder(
		mictrVec3{cx, baseY - 0.02, cz},
		mictrVec3{cx, baseY + 0.08*scale, cz},
		0.22*scale, 0.16*scale, 16,
	)

	coneH := 0.56 * scale
	rBot := 0.06 * scale
	rTop := 0.24 * scale
	if !tallCone {
		// Shorter gelato cup profile.
		coneH = 0.34 * scale
		rBot = 0.15 * scale
		rTop = 0.23 * scale
	}

	coneBase := baseY + 0.08*scale
	coneTop := coneBase + coneH
	ms.waffle.addCylinder(
		mictrVec3{cx, coneBase, cz},
		mictrVec3{cx, coneTop, cz},
		rBot, rTop, 18,
	)
	// Decorative waffle rim collar + textured waffle rings.
	ms.waffle.addTorus(
		mictrVec3{cx, coneTop, cz},
		mictrVec3{0, 1, 0},
		rTop, 0.028*scale, 18, 8,
	)
	for i := 1; i <= 3; i++ {
		t := float64(i) / 4.0
		ry := coneBase + t*coneH
		rr := rBot + (rTop-rBot)*t
		ms.waffle.addTorus(
			mictrVec3{cx, ry, cz},
			mictrVec3{0, 1, 0},
			rr, 0.012*scale, 16, 6,
		)
	}

	// Stacked spiraling soft-serve swirl coils tapering to a peaked curl.
	tiers := 5
	yCur := coneTop + 0.04*scale
	for i := 0; i < tiers; i++ {
		t := float64(i) / float64(tiers-1)
		majR := (0.21 - 0.14*t) * scale
		minR := (0.085 - 0.032*t) * scale
		swirlMat := ms.swirlA
		if i%2 == 1 {
			swirlMat = ms.swirlB
		}
		// Slight helical offset per tier for playful soft-serve look.
		ang := float64(i)*1.2 + rng.rangeF(-0.15, 0.15)
		ox := math.Cos(ang) * 0.022 * scale * (1.0 - t*0.5)
		oz := math.Sin(ang) * 0.022 * scale * (1.0 - t*0.5)
		swirlMat.addTorus(
			mictrVec3{cx + ox, yCur, cz + oz},
			mictrVec3{0, 1, 0},
			majR, minR, 20, 10,
		)
		yCur += minR * 1.38
	}

	// Peaked swirl tip + cherry on top.
	ms.swirlB.addCylinder(
		mictrVec3{cx, yCur - 0.04*scale, cz},
		mictrVec3{cx + 0.03*scale, yCur + 0.14*scale, cz},
		0.075*scale, 0.008*scale, 14,
	)
	ms.accent.addEllipsoid(cx-0.06*scale, yCur-0.02*scale, cz+0.05*scale, 0.055*scale, 0.055*scale, 0.055*scale, 8, 12)
}

// mictrBuildPopsicleSign builds an oversized twin-stripe boardwalk popsicle roof sign.
func mictrBuildPopsicleSign(ms *mictrMeshSet, cx, baseY, cz, scale float64) {
	// Chrome mounting base + wooden popsicle stick.
	ms.chrome.addCylinder(
		mictrVec3{cx, baseY - 0.02, cz},
		mictrVec3{cx, baseY + 0.07*scale, cz},
		0.14*scale, 0.10*scale, 14,
	)
	stickH := 0.28 * scale
	ms.wood.addBox(cx, baseY+0.07*scale+stickH*0.5, cz, 0.08*scale, stickH, 0.04*scale)

	// Two-flavor layered popsicle body with rounded top dome.
	bodyBase := baseY + 0.07*scale + stickH
	bodyH := 0.62 * scale
	bodyW := 0.34 * scale
	bodyT := 0.12 * scale
	ms.swirlB.addBox(cx, bodyBase+bodyH*0.25, cz, bodyW, bodyH*0.50, bodyT)
	ms.swirlA.addBox(cx, bodyBase+bodyH*0.72, cz, bodyW, bodyH*0.44, bodyT)
	ms.swirlA.addEllipsoid(cx, bodyBase+bodyH*0.94, cz, bodyW*0.50, 0.12*scale, bodyT*0.50, 8, 14)

	// Twin vertical popsicle flutes on both faces.
	for _, sx := range []float64{-0.22, 0.22} {
		ms.awningWhite.addBox(cx+sx*bodyW, bodyBase+bodyH*0.50, cz+bodyT*0.52, 0.03*scale, bodyH*0.72, 0.016*scale)
		ms.awningWhite.addBox(cx+sx*bodyW, bodyBase+bodyH*0.50, cz-bodyT*0.52, 0.03*scale, bodyH*0.72, 0.016*scale)
	}
}

// mictrBuildPAHorn builds a brushed-aluminum roof PA chime speaker horn aimed forward (+Z).
func mictrBuildPAHorn(ms *mictrMeshSet, cx, baseY, cz, scale float64) {
	// Mounting bracket foot & upright post.
	ms.chrome.addBox(cx, baseY+0.02*scale, cz, 0.12*scale, 0.04*scale, 0.14*scale)
	postTop := baseY + 0.22*scale
	ms.chrome.addCylinder(
		mictrVec3{cx, baseY + 0.03*scale, cz},
		mictrVec3{cx, postTop, cz},
		0.022*scale, 0.022*scale, 10,
	)

	// Rear acoustic driver housing cylinder.
	ms.aluminum.addCylinder(
		mictrVec3{cx, postTop + 0.05*scale, cz - 0.12*scale},
		mictrVec3{cx, postTop + 0.05*scale, cz + 0.02*scale},
		0.055*scale, 0.042*scale, 14,
	)
	// Flared megaphone bell (two frustum segments for smooth exponential flare).
	ms.aluminum.addCylinder(
		mictrVec3{cx, postTop + 0.05*scale, cz + 0.02*scale},
		mictrVec3{cx, postTop + 0.06*scale, cz + 0.16*scale},
		0.042*scale, 0.095*scale, 16,
	)
	ms.aluminum.addCylinder(
		mictrVec3{cx, postTop + 0.06*scale, cz + 0.16*scale},
		mictrVec3{cx, postTop + 0.07*scale, cz + 0.30*scale},
		0.095*scale, 0.175*scale, 18,
	)
	// Rolled front lip ring + dark interior acoustic throat & central phase plug.
	ms.chrome.addTorus(
		mictrVec3{cx, postTop + 0.07*scale, cz + 0.30*scale},
		mictrVec3{0, 0, 1},
		0.175*scale, 0.014*scale, 18, 8,
	)
	ms.darkInterior.addCylinder(
		mictrVec3{cx, postTop + 0.065*scale, cz + 0.26*scale},
		mictrVec3{cx, postTop + 0.07*scale, cz + 0.302*scale},
		0.145*scale, 0.155*scale, 16,
	)
	ms.aluminum.addCylinder(
		mictrVec3{cx, postTop + 0.06*scale, cz + 0.14*scale},
		mictrVec3{cx, postTop + 0.07*scale, cz + 0.28*scale},
		0.045*scale, 0.018*scale, 12,
	)
}

func mictrCleanVec3(v [3]float64) [3]float64 {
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

func mictrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mictr-*.tmp")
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

func mictrWriteGLB(outPath string, opts mictrOptions) (mictrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mictrReport{}, errors.New("gen mesh icecreamtruck: output path is required")
	}

	built, rep, err := mictrBuild(opts)
	if err != nil {
		return mictrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mictrReport{}, fmt.Errorf("gen mesh icecreamtruck: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mictrReport{}, fmt.Errorf("gen mesh icecreamtruck: mkdir: %w", err)
	}
	if err := mictrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mictrReport{}, fmt.Errorf("gen mesh icecreamtruck: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
