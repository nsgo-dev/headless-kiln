package meshbi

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

var MeshbiolabCommand = &clikit.Command{
	Name:    "meshbiolab",
	Summary: "Generate procedural sci-fi xenobiology lab workstation, specimen containment chamber, and DNA sequencer GLBs (bench, chamber, sequencer)",
	Define:  mblbBioDefine,
}

const (
	mblbDefaultStyle    = "bench"
	mblbDefaultVials    = 6
	mblbDefaultMonitors = true
	mblbDefaultGlass    = true
	mblbDefaultSeed     = int64(1)
)

type mblbOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Vials    int
	Monitors bool
	Glass    bool
	Seed     int64
}

type mblbReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Vials     int        `json:"vials"`
	Monitors  bool       `json:"monitors"`
	Glass     bool       `json:"glass"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mblbBioResult struct {
	clikit.Result
	mblbReport
}

func mblbBioDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		vials    int
		monitors bool
		glass    bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mblbDefaultStyle, "biolab station `style`: bench, chamber, or sequencer; kiln gen mesh stasis is the full version of chamber")
	fs.Float64Var(&width, "width", 0, "overall station `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall station `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall station `height` in meters (0 uses style default)")
	fs.IntVar(&vials, "vials", mblbDefaultVials, "number of specimen `vials` or reagent canisters (0..12)")
	fs.BoolVar(&monitors, "monitors", mblbDefaultMonitors, "include angled analysis monitors or telemetry screen")
	fs.BoolVar(&glass, "glass", mblbDefaultGlass, "include transparent containment glass or glovebox hood")
	fs.Int64Var(&seed, "seed", mblbDefaultSeed, "deterministic PRNG `seed` for specimen and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh biolab takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh biolab needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mblbValidStyle(style) {
			return clikit.Usagef("-style must be bench, chamber, or sequencer, got %q", style)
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
		if vials < 0 || vials > 12 {
			return clikit.Usagef("-vials must be in [0, 12], got %d", vials)
		}

		opts := mblbOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Vials:    vials,
			Monitors: monitors,
			Glass:    glass,
			Seed:     seed,
		}

		rep, err := mblbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblbBioResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbiolab"},
			mblbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, vials=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vials, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mblbValidStyle(s string) bool {
	switch s {
	case "bench", "chamber", "sequencer":
		return true
	default:
		return false
	}
}

func mblbDefaultDimensions(style string) (w, d, h float64) {
	switch style {
	case "chamber":
		return 1.45, 1.45, 2.65
	case "sequencer":
		return 1.55, 0.90, 1.75
	default: // bench
		return 2.20, 0.95, 1.85
	}
}

type mblbConfig struct {
	style    string
	width    float64
	depth    float64
	height   float64
	vials    int
	monitors bool
	glass    bool
	seed     int64
}

func mblbResolveConfig(opts mblbOptions) (mblbConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mblbDefaultStyle
	}
	if !mblbValidStyle(style) {
		return mblbConfig{}, fmt.Errorf("gen mesh biolab: unknown style %q", style)
	}
	defW, defD, defH := mblbDefaultDimensions(style)
	w := opts.Width
	if w == 0 {
		w = defW
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
		return mblbConfig{}, fmt.Errorf("gen mesh biolab: invalid width %v", w)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d <= 0 {
		return mblbConfig{}, fmt.Errorf("gen mesh biolab: invalid depth %v", d)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h <= 0 {
		return mblbConfig{}, fmt.Errorf("gen mesh biolab: invalid height %v", h)
	}
	if opts.Vials < 0 || opts.Vials > 12 {
		return mblbConfig{}, fmt.Errorf("gen mesh biolab: vials must be in [0, 12], got %d", opts.Vials)
	}
	return mblbConfig{
		style:    style,
		width:    w,
		depth:    d,
		height:   h,
		vials:    opts.Vials,
		monitors: opts.Monitors,
		glass:    opts.Glass,
		seed:     opts.Seed,
	}, nil
}

// mblbRNG is a deterministic SplitMix64 PRNG.
type mblbRNG struct {
	state uint64
}

func mblbNewRNG(seed int64) *mblbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mblbRNG{state: s}
}

func (r *mblbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mblbRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mblbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mblbVec3 struct {
	x, y, z float64
}

func mblbAdd(a, b mblbVec3) mblbVec3           { return mblbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mblbSub(a, b mblbVec3) mblbVec3           { return mblbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mblbScale(a mblbVec3, s float64) mblbVec3 { return mblbVec3{a.x * s, a.y * s, a.z * s} }

func mblbCross(a, b mblbVec3) mblbVec3 {
	return mblbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mblbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mblbUnit(a mblbVec3) mblbVec3 {
	nx, ny, nz := mblbNormalize3(a.x, a.y, a.z)
	return mblbVec3{nx, ny, nz}
}

func mblbLen(a mblbVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mblbOrthoBasis(axis mblbVec3) (mblbVec3, mblbVec3, mblbVec3) {
	w := mblbUnit(axis)
	ref := mblbVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mblbVec3{1, 0, 0}
	}
	u := mblbUnit(mblbCross(ref, w))
	v := mblbUnit(mblbCross(w, u))
	return u, v, w
}

// mblbSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mblbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mblbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mblbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mblbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mblbSubmesh) addQuad(a, b, c, d, n mblbVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mblbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	m.addQuad(mblbVec3{x0, y0, z1}, mblbVec3{x1, y0, z1}, mblbVec3{x1, y1, z1}, mblbVec3{x0, y1, z1}, mblbVec3{0, 0, 1}, 0, 0, sx, sy)
	m.addQuad(mblbVec3{x1, y0, z0}, mblbVec3{x0, y0, z0}, mblbVec3{x0, y1, z0}, mblbVec3{x1, y1, z0}, mblbVec3{0, 0, -1}, 0, 0, sx, sy)
	m.addQuad(mblbVec3{x1, y0, z1}, mblbVec3{x1, y0, z0}, mblbVec3{x1, y1, z0}, mblbVec3{x1, y1, z1}, mblbVec3{1, 0, 0}, 0, 0, sz, sy)
	m.addQuad(mblbVec3{x0, y0, z0}, mblbVec3{x0, y0, z1}, mblbVec3{x0, y1, z1}, mblbVec3{x0, y1, z0}, mblbVec3{-1, 0, 0}, 0, 0, sz, sy)
	m.addQuad(mblbVec3{x0, y1, z1}, mblbVec3{x1, y1, z1}, mblbVec3{x1, y1, z0}, mblbVec3{x0, y1, z0}, mblbVec3{0, 1, 0}, 0, 0, sx, sz)
	m.addQuad(mblbVec3{x0, y0, z0}, mblbVec3{x1, y0, z0}, mblbVec3{x1, y0, z1}, mblbVec3{x0, y0, z1}, mblbVec3{0, -1, 0}, 0, 0, sx, sz)
}

// addTaperedBox appends a vertical frustum/tapered block from y0 to y1.
func (m *mblbSubmesh) addTaperedBox(cx0, y0, cz0, sx0, sz0, cx1, y1, cz1, sx1, sz1 float64) {
	if y1 <= y0+1e-6 {
		return
	}
	b0 := mblbVec3{cx0 - sx0*0.5, y0, cz0 - sz0*0.5}
	b1 := mblbVec3{cx0 + sx0*0.5, y0, cz0 - sz0*0.5}
	b2 := mblbVec3{cx0 + sx0*0.5, y0, cz0 + sz0*0.5}
	b3 := mblbVec3{cx0 - sx0*0.5, y0, cz0 + sz0*0.5}

	t0 := mblbVec3{cx1 - sx1*0.5, y1, cz1 - sz1*0.5}
	t1 := mblbVec3{cx1 + sx1*0.5, y1, cz1 - sz1*0.5}
	t2 := mblbVec3{cx1 + sx1*0.5, y1, cz1 + sz1*0.5}
	t3 := mblbVec3{cx1 - sx1*0.5, y1, cz1 + sz1*0.5}

	h := y1 - y0
	face := func(a, b, c, d mblbVec3, uw, vh float64) {
		n := mblbUnit(mblbCross(mblbSub(b, a), mblbSub(d, a)))
		m.addQuad(a, b, c, d, n, 0, 0, uw, vh)
	}
	face(b3, b2, t2, t3, sx0, h)
	face(b1, b0, t0, t1, sx0, h)
	face(b2, b1, t1, t2, sz0, h)
	face(b0, b3, t3, t0, sz0, h)
	m.addQuad(t3, t2, t1, t0, mblbVec3{0, 1, 0}, 0, 0, sx1, sz1)
	m.addQuad(b0, b1, b2, b3, mblbVec3{0, -1, 0}, 0, 0, sx0, sz0)
}

// addRotatedBox appends a box centered at center, rotated by pitchX around X then yawY around Y.
func (m *mblbSubmesh) addRotatedBox(center mblbVec3, sx, sy, sz, pitchX, yawY float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	cp, sp := math.Cos(pitchX), math.Sin(pitchX)
	cy, syw := math.Cos(yawY), math.Sin(yawY)

	rot := func(v mblbVec3) mblbVec3 {
		// Pitch around X
		y1 := v.y*cp - v.z*sp
		z1 := v.y*sp + v.z*cp
		x1 := v.x
		// Yaw around Y
		x2 := x1*cy + z1*syw
		z2 := -x1*syw + z1*cy
		return mblbVec3{x2, y1, z2}
	}
	xform := func(lx, ly, lz float64) mblbVec3 {
		return mblbAdd(center, rot(mblbVec3{lx, ly, lz}))
	}

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	m.addQuad(xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz), rot(mblbVec3{0, 0, 1}), 0, 0, sx, sy)
	m.addQuad(xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz), rot(mblbVec3{0, 0, -1}), 0, 0, sx, sy)
	m.addQuad(xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz), rot(mblbVec3{1, 0, 0}), 0, 0, sz, sy)
	m.addQuad(xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz), rot(mblbVec3{-1, 0, 0}), 0, 0, sz, sy)
	m.addQuad(xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz), rot(mblbVec3{0, 1, 0}), 0, 0, sx, sz)
	m.addQuad(xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz), rot(mblbVec3{0, -1, 0}), 0, 0, sx, sz)
}

func (m *mblbSubmesh) addBeam(p0, p1 mblbVec3, width, height float64) {
	axis := mblbSub(p1, p0)
	length := mblbLen(axis)
	if length < 1e-6 || width <= 1e-6 || height <= 1e-6 {
		return
	}
	u, v, w := mblbOrthoBasis(axis)
	hu := mblbScale(u, width*0.5)
	hv := mblbScale(v, height*0.5)

	c00 := mblbSub(mblbSub(p0, hu), hv)
	c10 := mblbSub(mblbAdd(p0, hu), hv)
	c11 := mblbAdd(mblbAdd(p0, hu), hv)
	c01 := mblbAdd(mblbSub(p0, hu), hv)

	d00 := mblbSub(mblbSub(p1, hu), hv)
	d10 := mblbSub(mblbAdd(p1, hu), hv)
	d11 := mblbAdd(mblbAdd(p1, hu), hv)
	d01 := mblbAdd(mblbSub(p1, hu), hv)

	m.addQuad(c00, c10, d10, d00, mblbScale(v, -1), 0, 0, width, length)
	m.addQuad(c10, c11, d11, d10, u, 0, 0, height, length)
	m.addQuad(c11, c01, d01, d11, v, 0, 0, width, length)
	m.addQuad(c01, c00, d00, d01, mblbScale(u, -1), 0, 0, height, length)
	m.addQuad(c01, c11, c10, c00, mblbScale(w, -1), 0, 0, width, height)
	m.addQuad(d00, d10, d11, d01, w, 0, 0, width, height)
}

func (m *mblbSubmesh) addCylinder(p0, p1 mblbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mblbSub(p1, p0)
	length := mblbLen(axis)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, w := mblbOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mblbAdd(mblbScale(u, ca), mblbScale(v, sa))
		norm := mblbUnit(mblbAdd(radDir, mblbScale(w, slope)))
		q0 := mblbAdd(p0, mblbScale(radDir, r0))
		q1 := mblbAdd(p1, mblbScale(radDir, r1))
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, norm.x, norm.y, norm.z, t, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, norm.x, norm.y, norm.z, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mblbScale(w, -1)
		c0 := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mblbAdd(mblbScale(u, ca), mblbScale(v, sa))
			q := mblbAdd(p0, mblbScale(radDir, r0))
			capRing[i] = m.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		c1 := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mblbAdd(mblbScale(u, ca), mblbScale(v, sa))
			q := mblbAdd(p1, mblbScale(radDir, r1))
			capRing[i] = m.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, capRing[i], capRing[i+1])
		}
	}
}

// addTube appends a hollow vertical cylinder (outer wall, inner wall, and top/bottom annuli).
func (m *mblbSubmesh) addTube(cx, y0, y1, cz, rOuter, rInner float64, segs int) {
	if y1 <= y0+1e-6 || rOuter <= rInner+1e-6 || rInner <= 1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	h := y1 - y0
	out0 := make([]uint32, segs+1)
	out1 := make([]uint32, segs+1)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		out0[i] = m.addVertex(cx+ca*rOuter, y0, cz+sa*rOuter, ca, 0, sa, t, 0)
		out1[i] = m.addVertex(cx+ca*rOuter, y1, cz+sa*rOuter, ca, 0, sa, t, h)
		in0[i] = m.addVertex(cx+ca*rInner, y0, cz+sa*rInner, -ca, 0, -sa, t, 0)
		in1[i] = m.addVertex(cx+ca*rInner, y1, cz+sa*rInner, -ca, 0, -sa, t, h)
	}
	for i := 0; i < segs; i++ {
		m.addTri(out0[i], out1[i+1], out0[i+1])
		m.addTri(out0[i], out1[i], out1[i+1])
		m.addTri(in0[i], in0[i+1], in1[i+1])
		m.addTri(in0[i], in1[i+1], in1[i])
	}
	// Top and bottom annuli
	topOut := make([]uint32, segs+1)
	topIn := make([]uint32, segs+1)
	botOut := make([]uint32, segs+1)
	botIn := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		topOut[i] = m.addVertex(cx+ca*rOuter, y1, cz+sa*rOuter, 0, 1, 0, t, 1)
		topIn[i] = m.addVertex(cx+ca*rInner, y1, cz+sa*rInner, 0, 1, 0, t, 0)
		botOut[i] = m.addVertex(cx+ca*rOuter, y0, cz+sa*rOuter, 0, -1, 0, t, 1)
		botIn[i] = m.addVertex(cx+ca*rInner, y0, cz+sa*rInner, 0, -1, 0, t, 0)
	}
	for i := 0; i < segs; i++ {
		m.addTri(topIn[i], topOut[i+1], topOut[i])
		m.addTri(topIn[i], topIn[i+1], topOut[i+1])
		m.addTri(botIn[i], botOut[i], botOut[i+1])
		m.addTri(botIn[i], botOut[i+1], botIn[i+1])
	}
}

func (m *mblbSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			nx, ny, nz := dx/rx, dy/ry, dz/rz
			row[s] = m.addVertex(cx+dx*rx, cy+dy*ry, cz+dz*rz, nx, ny, nz, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				m.addTri(a, d, b)
			}
			if r < rings-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// addTorus appends a torus centered at center with symmetry axis along axis.
func (m *mblbSubmesh) addTorus(center, axis mblbVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 6 {
		minSegs = 6
	}
	u, v, w := mblbOrthoBasis(axis)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		a := tu * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		rad := mblbAdd(mblbScale(u, ca), mblbScale(v, sa))
		ringCenter := mblbAdd(center, mblbScale(rad, majorR))
		row := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			b := tv * 2.0 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			norm := mblbAdd(mblbScale(rad, cb), mblbScale(w, sb))
			pos := mblbAdd(ringCenter, mblbScale(norm, minorR))
			row[j] = m.addVertex(pos.x, pos.y, pos.z, norm.x, norm.y, norm.z, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			m.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// addPolylineTube sweeps a circular cross-section along a polyline of 3D points.
func (m *mblbSubmesh) addPolylineTube(pts []mblbVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	rings := make([][]uint32, len(pts))
	var prevU mblbVec3
	for k, p := range pts {
		var tangent mblbVec3
		switch {
		case k == 0:
			tangent = mblbSub(pts[1], pts[0])
		case k == len(pts)-1:
			tangent = mblbSub(pts[k], pts[k-1])
		default:
			tangent = mblbSub(pts[k+1], pts[k-1])
		}
		w := mblbUnit(tangent)
		var u, v mblbVec3
		if k == 0 {
			u, v, _ = mblbOrthoBasis(w)
		} else {
			// Parallel transport to prevent twist jumps
			dot := prevU.x*w.x + prevU.y*w.y + prevU.z*w.z
			proj := mblbSub(prevU, mblbScale(w, dot))
			if mblbLen(proj) < 1e-6 {
				u, v, _ = mblbOrthoBasis(w)
			} else {
				u = mblbUnit(proj)
				v = mblbUnit(mblbCross(w, u))
			}
		}
		prevU = u
		row := make([]uint32, segs+1)
		tv := float64(k) / float64(len(pts)-1)
		for s := 0; s <= segs; s++ {
			tu := float64(s) / float64(segs)
			ang := tu * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			norm := mblbAdd(mblbScale(u, ca), mblbScale(v, sa))
			pos := mblbAdd(p, mblbScale(norm, radius))
			row[s] = m.addVertex(pos.x, pos.y, pos.z, norm.x, norm.y, norm.z, tu, tv)
		}
		rings[k] = row
	}
	for k := 0; k < len(pts)-1; k++ {
		for s := 0; s < segs; s++ {
			m.addTri(rings[k][s], rings[k][s+1], rings[k+1][s+1])
			m.addTri(rings[k][s], rings[k+1][s+1], rings[k+1][s])
		}
	}
}

type mblbMaterials struct {
	polymer  *mblbSubmesh
	steel    *mblbSubmesh
	frame    *mblbSubmesh
	rubber   *mblbSubmesh
	glass    *mblbSubmesh
	biofluid *mblbSubmesh
	screen   *mblbSubmesh
}

func mblbNewMaterials() *mblbMaterials {
	return &mblbMaterials{
		polymer:  &mblbSubmesh{},
		steel:    &mblbSubmesh{},
		frame:    &mblbSubmesh{},
		rubber:   &mblbSubmesh{},
		glass:    &mblbSubmesh{},
		biofluid: &mblbSubmesh{},
		screen:   &mblbSubmesh{},
	}
}

func (ms *mblbMaterials) all() []*mblbSubmesh {
	return []*mblbSubmesh{ms.polymer, ms.steel, ms.frame, ms.rubber, ms.glass, ms.biofluid, ms.screen}
}

// mblbBuildBench constructs a high-tech xenobiology laboratory workstation:
// stainless steel/composite lab table, twin microscope/scanner optics, rack of glowing
// specimen vials, transparent glovebox isolation hood, and dual angled analysis monitors.
func mblbBuildBench(ms *mblbMaterials, cfg mblbConfig, rng *mblbRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	tableH := math.Min(0.88, H*0.48)
	topThick := 0.055
	legInsetX := W*0.5 - 0.11
	legInsetZ := D*0.5 - 0.10

	// 1. Heavy-duty leveling feet and titanium frame legs.
	footH := 0.045
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legInsetX, sz*legInsetZ
			ms.rubber.addCylinder(mblbVec3{lx, 0, lz}, mblbVec3{lx, footH, lz}, 0.042, 0.036, 12, true, true)
			ms.frame.addBox(lx, footH+(tableH-topThick-footH)*0.5, lz, 0.065, tableH-topThick-footH, 0.065)
		}
		// Side stretcher bars
		ms.frame.addBox(sx*legInsetX, 0.24, 0, 0.045, 0.045, legInsetZ*2-0.06)
	}
	// Longitudinal lower beams & rear cross-brace
	ms.frame.addBox(0, 0.24, -legInsetZ, legInsetX*2-0.06, 0.045, 0.045)
	ms.frame.addBox(0, tableH-topThick-0.045, 0, W-0.14, 0.05, D-0.16)

	// 2. Under-bench polymer storage cabinet (left) and power/bio-waste bay (right).
	cabW := W * 0.36
	cabD := D * 0.72
	cabH := tableH - topThick - 0.28
	cabX := -W*0.5 + cabW*0.5 + 0.14
	cabY := 0.26 + cabH*0.5
	ms.polymer.addBox(cabX, cabY, 0.02, cabW, cabH, cabD)
	// Three sterile drawer fronts with brushed steel bar pulls and status strips
	for i := 0; i < 3; i++ {
		dy := 0.28 + (float64(i)+0.5)*(cabH/3.0)
		dh := cabH/3.0 - 0.018
		ms.polymer.addBox(cabX, dy, 0.02+cabD*0.5+0.01, cabW-0.03, dh, 0.02)
		ms.steel.addBox(cabX, dy+dh*0.24, 0.02+cabD*0.5+0.03, cabW*0.42, 0.016, 0.022)
		ms.screen.addBox(cabX+cabW*0.36, dy+dh*0.24, 0.02+cabD*0.5+0.022, 0.04, 0.008, 0.006)
	}

	// Lower right equipment shelf with power unit and cylindrical bio-waste canister.
	shelfW := W * 0.42
	shelfX := W*0.5 - shelfW*0.5 - 0.14
	ms.steel.addBox(shelfX, 0.265, 0, shelfW, 0.025, D*0.66)
	// Bio-waste containment canister
	canX := shelfX + shelfW*0.22
	canH := math.Min(0.42, cabH*0.85)
	ms.polymer.addCylinder(mblbVec3{canX, 0.28, 0}, mblbVec3{canX, 0.28 + canH, 0}, 0.11, 0.11, 16, true, true)
	ms.rubber.addCylinder(mblbVec3{canX, 0.28 + canH, 0}, mblbVec3{canX, 0.28 + canH + 0.035, 0}, 0.115, 0.095, 16, true, true)
	ms.biofluid.addCylinder(mblbVec3{canX, 0.34, 0}, mblbVec3{canX, 0.34 + canH*0.35, 0}, 0.113, 0.113, 16, false, false)
	// Power distribution box
	psuX := shelfX - shelfW*0.20
	ms.frame.addBox(psuX, 0.28+0.13, -0.04, shelfW*0.42, 0.26, D*0.44)
	ms.screen.addBox(psuX, 0.28+0.18, -0.04+D*0.22+0.005, shelfW*0.20, 0.045, 0.01)

	// 3. Brushed surgical steel worktop deck with raised anti-spill lip.
	ms.steel.addBox(0, tableH-topThick*0.5, 0, W, topThick, D)
	lipH := 0.022
	lipT := 0.02
	ms.polymer.addBox(0, tableH+lipH*0.5, -D*0.5+lipT*0.5, W, lipH, lipT)
	ms.polymer.addBox(-W*0.5+lipT*0.5, tableH+lipH*0.5, 0, lipT, lipH, D)
	ms.polymer.addBox(W*0.5-lipT*0.5, tableH+lipH*0.5, 0, lipT, lipH, D)

	// 4. Left Zone: Twin optical stereo microscope & bio-scanner assembly.
	micX := -W * 0.33
	micZ := 0.06
	ms.polymer.addTaperedBox(micX, tableH, micZ, 0.26, 0.30, micX, tableH+0.045, micZ, 0.22, 0.26)
	// Illuminated specimen stage + glowing bio-sample slide
	stageY := tableH + 0.14
	ms.frame.addBox(micX, stageY, micZ+0.03, 0.16, 0.018, 0.15)
	ms.biofluid.addBox(micX, stageY+0.013, micZ+0.03, 0.07, 0.008, 0.032)
	// Swept microscope arm column
	ms.polymer.addBeam(mblbVec3{micX, tableH + 0.04, micZ - 0.09}, mblbVec3{micX, tableH + 0.34, micZ - 0.11}, 0.055, 0.06)
	ms.polymer.addBeam(mblbVec3{micX, tableH + 0.33, micZ - 0.11}, mblbVec3{micX, tableH + 0.35, micZ + 0.02}, 0.065, 0.065)
	// Revolving objective turret + 3 objective lenses
	turretCenter := mblbVec3{micX, tableH + 0.29, micZ + 0.03}
	ms.steel.addCylinder(mblbVec3{turretCenter.x, turretCenter.y - 0.02, turretCenter.z}, mblbVec3{turretCenter.x, turretCenter.y + 0.02, turretCenter.z}, 0.045, 0.05, 14, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + 0.4
		ox := turretCenter.x + math.Cos(ang)*0.024
		oz := turretCenter.z + math.Sin(ang)*0.024
		ms.frame.addCylinder(mblbVec3{ox, turretCenter.y - 0.065, oz}, mblbVec3{ox, turretCenter.y - 0.015, oz}, 0.011, 0.014, 10, true, true)
	}
	// Binocular head & twin angled eyepiece tubes
	ms.polymer.addBox(micX, tableH+0.39, micZ+0.03, 0.11, 0.075, 0.10)
	for _, side := range []float64{-1, 1} {
		epStart := mblbVec3{micX + side*0.032, tableH + 0.41, micZ + 0.06}
		epEnd := mblbVec3{micX + side*0.035, tableH + 0.48, micZ + 0.15}
		ms.steel.addCylinder(epStart, epEnd, 0.014, 0.013, 12, true, true)
		ms.rubber.addCylinder(epEnd, mblbAdd(epEnd, mblbVec3{0, 0.012, 0.016}), 0.016, 0.018, 12, true, true)
	}
	// Focus knobs
	ms.rubber.addCylinder(mblbVec3{micX - 0.05, tableH + 0.18, micZ - 0.09}, mblbVec3{micX + 0.05, tableH + 0.18, micZ - 0.09}, 0.022, 0.022, 12, true, true)

	// 5. Center Zone: Transparent glovebox isolation hood with HEPA manifold & arm ports.
	hoodW := W * 0.38
	hoodD := D * 0.56
	hoodH := math.Min(0.54, (H-tableH)*0.56)
	hoodX := 0.0
	hoodZ := -0.04
	// Base gasket tray
	ms.rubber.addBox(hoodX, tableH+0.012, hoodZ, hoodW+0.02, 0.024, hoodD+0.02)
	// Four corner titanium mullions
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.frame.addBox(hoodX+sx*(hoodW*0.5-0.015), tableH+0.024+hoodH*0.5, hoodZ+sz*(hoodD*0.5-0.015), 0.028, hoodH, 0.028)
		}
	}
	// Top polymer HEPA filtration manifold
	hepaY := tableH + 0.024 + hoodH
	ms.polymer.addTaperedBox(hoodX, hepaY, hoodZ, hoodW+0.02, hoodD+0.02, hoodX, hepaY+0.09, hoodZ, hoodW*0.86, hoodD*0.82)
	ms.steel.addBox(hoodX, hepaY+0.095, hoodZ, hoodW*0.55, 0.018, hoodD*0.48)
	// Internal glowing specimen culture dish & suspension pedestal
	dishR := math.Min(hoodW, hoodD) * 0.22
	ms.steel.addCylinder(mblbVec3{hoodX, tableH + 0.024, hoodZ}, mblbVec3{hoodX, tableH + 0.055, hoodZ}, dishR*1.12, dishR*1.05, 18, true, true)
	ms.biofluid.addCylinder(mblbVec3{hoodX, tableH + 0.055, hoodZ}, mblbVec3{hoodX, tableH + 0.082, hoodZ}, dishR*0.92, dishR*0.92, 18, true, true)
	// Small organic culture nodes inside the petri dish
	for k := 0; k < 3; k++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rad := rng.rangeF(0.01, dishR*0.55)
		ms.biofluid.addSphere(hoodX+math.Cos(ang)*rad, tableH+0.095, hoodZ+math.Sin(ang)*rad, 0.024, 0.018, 0.024, 6, 10)
	}
	// Transparent glovebox panels & circular rubber glove-port rings
	if cfg.glass {
		gT := 0.010
		ms.glass.addBox(hoodX, tableH+0.024+hoodH*0.5, hoodZ+hoodD*0.5-gT*0.5, hoodW-0.05, hoodH-0.02, gT)
		ms.glass.addBox(hoodX, tableH+0.024+hoodH*0.5, hoodZ-hoodD*0.5+gT*0.5, hoodW-0.05, hoodH-0.02, gT)
		ms.glass.addBox(hoodX-hoodW*0.5+gT*0.5, tableH+0.024+hoodH*0.5, hoodZ, gT, hoodH-0.02, hoodD-0.05)
		ms.glass.addBox(hoodX+hoodW*0.5-gT*0.5, tableH+0.024+hoodH*0.5, hoodZ, gT, hoodH-0.02, hoodD-0.05)
	}
	// Dual rubber arm-port collars on front face
	portR := math.Min(0.072, hoodW*0.14)
	for _, side := range []float64{-1, 1} {
		pc := mblbVec3{hoodX + side*hoodW*0.23, tableH + 0.024 + hoodH*0.44, hoodZ + hoodD*0.5 + 0.008}
		ms.rubber.addTorus(pc, mblbVec3{0, 0, 1}, portR, 0.016, 16, 8)
	}

	// 6. Right Zone: Specimen vial rack with glowing bioluminescent vials.
	if cfg.vials > 0 {
		rackX := W * 0.33
		rackZ := 0.04
		cols := cfg.vials
		rows := 1
		if cfg.vials > 6 {
			rows = 2
			cols = (cfg.vials + 1) / 2
		}
		spacing := 0.062
		rackW := float64(cols)*spacing + 0.05
		if rackW > W*0.28 {
			spacing = (W*0.28 - 0.05) / float64(cols)
			rackW = W * 0.28
		}
		rackD := float64(rows)*0.075 + 0.05
		ms.steel.addBox(rackX, tableH+0.012, rackZ, rackW, 0.024, rackD)
		ms.steel.addBox(rackX, tableH+0.075, rackZ, rackW, 0.012, rackD)
		for _, sx := range []float64{-1, 1} {
			ms.frame.addBox(rackX+sx*(rackW*0.5-0.012), tableH+0.044, rackZ, 0.016, 0.065, rackD*0.85)
		}

		placed := 0
		for r := 0; r < rows && placed < cfg.vials; r++ {
			for c := 0; c < cols && placed < cfg.vials; c++ {
				vx := rackX + (float64(c)-float64(cols-1)*0.5)*spacing
				vz := rackZ + (float64(r)-float64(rows-1)*0.5)*0.075
				vialH := rng.rangeF(0.14, 0.19)
				fillFrac := rng.rangeF(0.35, 0.78)
				vialR := 0.018
				if cfg.glass {
					ms.glass.addCylinder(mblbVec3{vx, tableH + 0.024, vz}, mblbVec3{vx, tableH + 0.024 + vialH, vz}, vialR, vialR, 12, true, false)
				}
				// Alternating bioluminescent green and cyan reagent fills
				fluidSub := ms.biofluid
				if placed%3 == 2 {
					fluidSub = ms.screen
				}
				fluidSub.addCylinder(mblbVec3{vx, tableH + 0.028, vz}, mblbVec3{vx, tableH + 0.028 + vialH*fillFrac, vz}, vialR*0.80, vialR*0.80, 10, true, true)
				ms.rubber.addCylinder(mblbVec3{vx, tableH + 0.024 + vialH, vz}, mblbVec3{vx, tableH + 0.024 + vialH + 0.022, vz}, vialR*0.92, vialR*1.05, 10, true, true)
				placed++
			}
		}
	}

	// 7. Rear gantry mast, overhead task light bar, and dual angled analysis monitors.
	gantryZ := -D*0.5 + 0.075
	gantryTop := H - 0.06
	for _, sx := range []float64{-1, 1} {
		gx := sx * (W*0.5 - 0.18)
		ms.frame.addBox(gx, tableH+(gantryTop-tableH)*0.5, gantryZ, 0.055, gantryTop-tableH, 0.055)
		// Forward cantilevered light arm
		ms.frame.addBeam(mblbVec3{gx, gantryTop, gantryZ}, mblbVec3{gx, gantryTop, gantryZ + 0.34}, 0.04, 0.04)
	}
	// Overhead light bar housing + emissive diffuser strip
	ms.polymer.addBox(0, gantryTop, gantryZ+0.34, W-0.32, 0.045, 0.085)
	ms.screen.addBox(0, gantryTop-0.025, gantryZ+0.34, W-0.44, 0.012, 0.048)

	if cfg.monitors {
		monW := math.Min(0.46, W*0.23)
		monH := math.Min(0.28, (H-tableH)*0.30)
		monY := tableH + (gantryTop-tableH)*0.66
		for _, side := range []float64{-1, 1} {
			mx := side * (W * 0.24)
			mz := gantryZ + 0.15
			yaw := -side * 0.24
			pitch := 0.12
			// Articulated support arm from gantry crossbar
			ms.steel.addBeam(mblbVec3{mx * 0.85, monY, gantryZ}, mblbVec3{mx, monY, mz - 0.03}, 0.028, 0.028)
			// Monitor chassis & glowing cyan screen face
			ms.frame.addRotatedBox(mblbVec3{mx, monY, mz}, monW, monH, 0.028, pitch, yaw)
			// Screen panel offset slightly forward along rotated +Z
			fwdX := math.Sin(yaw) * 0.016
			fwdZ := math.Cos(yaw) * 0.016
			ms.screen.addRotatedBox(mblbVec3{mx + fwdX, monY, mz + fwdZ}, monW-0.032, monH-0.032, 0.008, pitch, yaw)
		}
	}
}

// mblbBuildChamber constructs a tall cylindrical bio-containment research vat:
// armored upper/lower collar rings, suspended glowing organic specimen core,
// external fluid pump manifold, and front telemetry console.
func mblbBuildChamber(ms *mblbMaterials, cfg mblbConfig, rng *mblbRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	baseR := math.Min(W, D) * 0.44
	tankR := baseR * 0.72

	baseH := math.Min(0.42, H*0.17)
	crownH := math.Min(0.32, H*0.13)
	tankY0 := baseH
	tankY1 := H - crownH
	if tankY1 <= tankY0+0.4 {
		tankY1 = tankY0 + 0.4
	}
	tankMidY := (tankY0 + tankY1) * 0.5

	// 1. Armored lower plinth with 4 stabilizer feet & rubber pads.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		fx, fz := math.Cos(ang)*baseR*0.92, math.Sin(ang)*baseR*0.92
		ms.rubber.addCylinder(mblbVec3{fx, 0, fz}, mblbVec3{fx, 0.04, fz}, 0.11, 0.10, 12, true, true)
		ms.frame.addCylinder(mblbVec3{fx, 0.04, fz}, mblbVec3{fx, 0.14, fz}, 0.09, 0.07, 12, true, true)
	}
	ms.frame.addCylinder(mblbVec3{0, 0.04, 0}, mblbVec3{0, baseH * 0.62, 0}, baseR, baseR*0.94, 24, true, true)
	ms.polymer.addCylinder(mblbVec3{0, baseH * 0.62, 0}, mblbVec3{0, baseH - 0.04, 0}, baseR*0.92, tankR*1.12, 24, true, true)
	// Lower rubber gasket & armored collar ring
	ms.rubber.addCylinder(mblbVec3{0, baseH - 0.04, 0}, mblbVec3{0, baseH + 0.02, 0}, tankR*1.08, tankR*1.08, 24, true, true)
	ms.steel.addTube(0, baseH-0.02, baseH+0.07, 0, tankR*1.15, tankR*0.98, 24)

	// 2. Upper armored crown collar & dome cap.
	ms.rubber.addCylinder(mblbVec3{0, tankY1 - 0.02, 0}, mblbVec3{0, tankY1 + 0.04, 0}, tankR*1.08, tankR*1.08, 24, true, true)
	ms.steel.addTube(0, tankY1-0.07, tankY1+0.02, 0, tankR*1.15, tankR*0.98, 24)
	ms.polymer.addCylinder(mblbVec3{0, tankY1 + 0.04, 0}, mblbVec3{0, H - 0.10, 0}, tankR*1.10, tankR*0.86, 24, true, true)
	ms.frame.addCylinder(mblbVec3{0, H - 0.10, 0}, mblbVec3{0, H, 0}, tankR*0.72, tankR*0.48, 20, true, true)
	// Crown status beacon ring
	ms.screen.addTube(0, H-0.12, H-0.085, 0, tankR*0.89, tankR*0.82, 24)

	// 3. Four vertical titanium containment struts + mid-height bracing rings + collar bolts.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		sx, sz := math.Cos(ang)*(tankR*1.10), math.Sin(ang)*(tankR*1.10)
		ms.frame.addCylinder(mblbVec3{sx, baseH * 0.5, sz}, mblbVec3{sx, tankY1 + 0.08, sz}, 0.036, 0.036, 10, true, true)
		// Upper & lower collar clamping lugs
		ms.steel.addBox(sx, baseH+0.02, sz, 0.09, 0.10, 0.09)
		ms.steel.addBox(sx, tankY1-0.02, sz, 0.09, 0.10, 0.09)
	}
	// Mid-height tension band
	ms.steel.addTube(0, tankMidY-0.025, tankMidY+0.025, 0, tankR*1.09, tankR*1.03, 24)

	// 4. Transparent cylindrical containment glass tank.
	if cfg.glass {
		ms.glass.addTube(0, tankY0+0.02, tankY1-0.02, 0, tankR, tankR*0.93, 28)
	}

	// 5. Internal glowing bio-fluid column & suspended organic xenobiology specimen core.
	coreR := tankR * 0.34
	coreH := (tankY1 - tankY0) * 0.42
	// Upper and lower suspension tether emitters
	ms.steel.addCylinder(mblbVec3{0, tankY0 + 0.02, 0}, mblbVec3{0, tankY0 + 0.18, 0}, tankR*0.32, tankR*0.18, 16, true, true)
	ms.steel.addCylinder(mblbVec3{0, tankY1 - 0.18, 0}, mblbVec3{0, tankY1 - 0.02, 0}, tankR*0.18, tankR*0.32, 16, true, true)
	ms.rubber.addCylinder(mblbVec3{0, tankY0 + 0.18, 0}, mblbVec3{0, tankMidY - coreH*0.45, 0}, 0.028, 0.022, 10, true, true)
	ms.rubber.addCylinder(mblbVec3{0, tankMidY + coreH*0.45, 0}, mblbVec3{0, tankY1 - 0.18, 0}, 0.022, 0.028, 10, true, true)
	// Central glowing organic core
	ms.biofluid.addSphere(0, tankMidY, 0, coreR, coreH*0.58, coreR, 12, 18)
	// Seeded organic lobe pods around the core
	for k := 0; k < 6; k++ {
		ang := float64(k)*math.Pi/3.0 + rng.rangeF(-0.25, 0.25)
		dy := rng.rangeF(-coreH*0.35, coreH*0.35)
		pr := coreR * rng.rangeF(0.32, 0.52)
		px := math.Cos(ang) * coreR * 0.72
		pz := math.Sin(ang) * coreR * 0.72
		ms.biofluid.addSphere(px, tankMidY+dy, pz, pr, pr*1.25, pr, 8, 12)
	}
	// Rising bioluminescent bubbles/spores inside the vat
	for k := 0; k < 10; k++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rad := rng.rangeF(coreR*0.95, tankR*0.76)
		by := rng.rangeF(tankY0+0.14, tankY1-0.14)
		br := rng.rangeF(0.018, 0.042)
		ms.screen.addSphere(math.Cos(ang)*rad, by, math.Sin(ang)*rad, br, br, br, 6, 8)
	}

	// 6. External fluid pump manifold (+X side) with transfer pipes, accumulator & reagent canisters.
	pumpX := baseR * 0.96
	ms.frame.addBox(pumpX, baseH*0.5+0.18, 0, 0.22, baseH+0.32, 0.34)
	// Cylindrical pressure accumulator
	ms.steel.addCylinder(mblbVec3{pumpX + 0.02, 0.14, -0.09}, mblbVec3{pumpX + 0.02, 0.14 + (tankY1-tankY0)*0.48, -0.09}, 0.085, 0.085, 16, true, true)
	ms.biofluid.addCylinder(mblbVec3{pumpX + 0.02, 0.24, -0.09}, mblbVec3{pumpX + 0.02, 0.24 + (tankY1-tankY0)*0.22, -0.09}, 0.088, 0.088, 16, false, false)
	// Swept return pipe from pump manifold to upper collar
	pipePts := []mblbVec3{
		{pumpX + 0.02, 0.14 + (tankY1-tankY0)*0.48, -0.09},
		{pumpX + 0.08, tankMidY + 0.25, -0.09},
		{pumpX + 0.06, tankY1 - 0.08, -0.06},
		{tankR * 1.04, tankY1 - 0.02, -0.04},
	}
	ms.steel.addPolylineTube(pipePts, 0.026, 10)
	// Lower supply pipe
	lowPipe := []mblbVec3{
		{pumpX - 0.06, baseH * 0.72, 0.06},
		{tankR * 1.02, baseH * 0.85, 0.04},
	}
	ms.rubber.addPolylineTube(lowPipe, 0.024, 10)
	// Valve handwheel on pump manifold
	ms.rubber.addTorus(mblbVec3{pumpX + 0.14, baseH + 0.12, 0.08}, mblbVec3{1, 0, 0}, 0.065, 0.012, 14, 8)

	// Side-mounted reagent injector canisters (-vials) along -X arc
	if cfg.vials > 0 {
		maxSide := cfg.vials
		if maxSide > 8 {
			maxSide = 8
		}
		for i := 0; i < maxSide; i++ {
			t := 0.0
			if maxSide > 1 {
				t = float64(i)/float64(maxSide-1) - 0.5
			}
			ang := math.Pi + t*1.15
			cx := math.Cos(ang) * (baseR * 0.94)
			cz := math.Sin(ang) * (baseR * 0.94)
			ch := rng.rangeF(0.24, 0.34)
			ms.frame.addBox(cx*0.92, baseH+0.06, cz*0.92, 0.06, 0.08, 0.06)
			if cfg.glass {
				ms.glass.addCylinder(mblbVec3{cx, baseH + 0.04, cz}, mblbVec3{cx, baseH + 0.04 + ch, cz}, 0.028, 0.028, 10, true, false)
			}
			ms.biofluid.addCylinder(mblbVec3{cx, baseH + 0.05, cz}, mblbVec3{cx, baseH + 0.05 + ch*rng.rangeF(0.45, 0.82), cz}, 0.022, 0.022, 10, true, true)
			ms.rubber.addCylinder(mblbVec3{cx, baseH + 0.04 + ch, cz}, mblbVec3{cx, baseH + 0.04 + ch + 0.025, cz}, 0.030, 0.026, 10, true, true)
		}
	}

	// 7. Front telemetry console pedestal (+Z side).
	if cfg.monitors {
		conZ := baseR + 0.14
		conH := math.Min(1.08, H*0.44)
		ms.frame.addTaperedBox(0, 0.02, conZ, 0.30, 0.24, 0, conH-0.12, conZ-0.02, 0.22, 0.16)
		ms.rubber.addBox(0, 0.015, conZ, 0.34, 0.03, 0.28)
		// Angled telemetry screen housing & glowing display
		ms.polymer.addRotatedBox(mblbVec3{0, conH, conZ + 0.02}, 0.44, 0.30, 0.055, -0.42, 0)
		ms.screen.addRotatedBox(mblbVec3{0, conH + 0.018, conZ + 0.046}, 0.38, 0.22, 0.010, -0.42, 0)
	}
}

// mblbBuildSequencer constructs a sleek genetic/DNA sequencer console:
// tilted touchscreen deck, cartridge autoloader bay, glowing double-helix holographic
// projector column, and pressurized reagent canisters.
func mblbBuildSequencer(ms *mblbMaterials, cfg mblbConfig, rng *mblbRNG) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	deckH := math.Min(0.92, H*0.54)

	// 1. Recessed titanium plinth with rubber leveling pads.
	footH := 0.035
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.rubber.addCylinder(
				mblbVec3{sx * (W*0.5 - 0.12), 0, sz * (D*0.5 - 0.10)},
				mblbVec3{sx * (W*0.5 - 0.12), footH, sz * (D*0.5 - 0.10)},
				0.048, 0.042, 12, true, true,
			)
		}
	}
	ms.frame.addBox(0, footH+0.07, 0, W*0.92, 0.14, D*0.86)

	// 2. Sculpted sterile white polymer console chassis.
	bodyY0 := footH + 0.14
	ms.polymer.addTaperedBox(0, bodyY0, 0, W*0.96, D*0.90, 0, deckH, -0.02, W, D*0.96)
	// Dark recessed front ventilation & service grille
	ms.frame.addBox(0, bodyY0+(deckH-bodyY0)*0.40, D*0.46, W*0.76, (deckH-bodyY0)*0.48, 0.04)
	for i := -2; i <= 2; i++ {
		ly := bodyY0 + (deckH-bodyY0)*0.40 + float64(i)*0.042
		ms.steel.addBox(0, ly, D*0.485, W*0.68, 0.012, 0.015)
	}

	// 3. Rear upper instrumentation arch & cooling fins.
	archH := H - deckH
	if archH < 0.45 {
		archH = 0.45
	}
	ms.polymer.addTaperedBox(0, deckH, -D*0.30, W*0.92, D*0.34, 0, deckH+archH*0.52, -D*0.34, W*0.84, D*0.26)
	ms.frame.addBox(0, deckH+archH*0.26, -D*0.47, W*0.66, archH*0.36, 0.035)

	// 4. Front tilted operator touchscreen deck (-monitors).
	if cfg.monitors {
		deckZ := D * 0.30
		ms.frame.addRotatedBox(mblbVec3{0, deckH + 0.075, deckZ}, W*0.62, 0.055, D*0.34, 0.36, 0)
		ms.screen.addRotatedBox(mblbVec3{0, deckH + 0.105, deckZ + 0.012}, W*0.54, 0.012, D*0.24, 0.36, 0)
		// Tactile control keys beside the touchscreen
		for k := 0; k < 4; k++ {
			kx := -W*0.38 + float64(k)*0.042
			ms.rubber.addBox(kx, deckH+0.022, deckZ+0.04, 0.028, 0.018, 0.045)
		}
	}

	// 5. Left Bay: Cartridge autoloader bay with slotted rack & optical scan bar.
	bayX := -W * 0.32
	bayZ := -0.02
	bayW := W * 0.26
	bayD := D * 0.40
	bayH := archH * 0.46
	ms.frame.addBox(bayX, deckH+bayH*0.5, bayZ, bayW, bayH, bayD)
	// Sample cartridge slots & glowing read head bar
	for i := 0; i < 4; i++ {
		sy := deckH + 0.05 + float64(i)*(bayH-0.10)/3.0
		ms.steel.addBox(bayX, sy, bayZ+0.02, bayW*0.78, 0.016, bayD*0.72)
		ms.biofluid.addBox(bayX+bayW*0.22, sy+0.014, bayZ+bayD*0.34, 0.028, 0.010, 0.014)
	}
	ms.screen.addBox(bayX, deckH+bayH*0.78, bayZ+bayD*0.44, bayW*0.74, 0.014, 0.014)
	if cfg.glass {
		ms.glass.addBox(bayX, deckH+bayH*0.5, bayZ+bayD*0.5+0.008, bayW-0.02, bayH-0.04, 0.012)
	}

	// 6. Center-Top Focal Point: Glowing Double-Helix Holographic Projector Column.
	projY0 := deckH + 0.02
	projR := math.Min(W*0.16, D*0.26)
	projH := archH * 0.88
	// Brushed steel circular emitter base & top cap
	ms.steel.addCylinder(mblbVec3{0, projY0, -0.04}, mblbVec3{0, projY0 + 0.06, -0.04}, projR*1.12, projR*1.04, 24, true, true)
	ms.rubber.addTorus(mblbVec3{0, projY0 + 0.06, -0.04}, mblbVec3{0, 1, 0}, projR*0.98, 0.014, 24, 8)
	ms.screen.addCylinder(mblbVec3{0, projY0 + 0.06, -0.04}, mblbVec3{0, projY0 + 0.072, -0.04}, projR*0.86, projR*0.86, 20, true, true)

	if cfg.glass {
		ms.glass.addTube(0, projY0+0.06, projY0+projH-0.04, -0.04, projR*0.96, projR*0.90, 24)
	}
	// Top projector crown ring supported by two rear arms
	ms.steel.addTube(0, projY0+projH-0.05, projY0+projH, -0.04, projR*1.06, projR*0.84, 24)
	for _, side := range []float64{-1, 1} {
		ms.frame.addBeam(
			mblbVec3{side * projR * 0.92, deckH + archH*0.46, -D * 0.28},
			mblbVec3{side * projR * 0.96, projY0 + projH - 0.025, -0.04},
			0.026, 0.026,
		)
	}

	// Procedural 3D Double-Helix strands & base-pair rungs inside the column
	helixR := projR * 0.56
	helixY0 := projY0 + 0.11
	helixY1 := projY0 + projH - 0.09
	turns := 2.25
	phase0 := rng.rangeF(0, math.Pi)
	steps := 36
	strandA := make([]mblbVec3, steps+1)
	strandB := make([]mblbVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := phase0 + t*turns*2.0*math.Pi
		y := helixY0 + t*(helixY1-helixY0)
		strandA[i] = mblbVec3{math.Cos(ang) * helixR, y, -0.04 + math.Sin(ang)*helixR}
		strandB[i] = mblbVec3{math.Cos(ang+math.Pi) * helixR, y, -0.04 + math.Sin(ang+math.Pi)*helixR}
	}
	ms.screen.addPolylineTube(strandA, 0.013, 8)
	ms.biofluid.addPolylineTube(strandB, 0.013, 8)
	// Base-pair cross-rungs
	rungCount := 11
	for i := 1; i <= rungCount; i++ {
		t := float64(i) / float64(rungCount+1)
		ang := phase0 + t*turns*2.0*math.Pi
		y := helixY0 + t*(helixY1-helixY0)
		pA := mblbVec3{math.Cos(ang) * helixR, y, -0.04 + math.Sin(ang)*helixR}
		pB := mblbVec3{math.Cos(ang+math.Pi) * helixR, y, -0.04 + math.Sin(ang+math.Pi)*helixR}
		mid := mblbScale(mblbAdd(pA, pB), 0.5)
		ms.screen.addCylinder(pA, mid, 0.007, 0.007, 8, false, false)
		ms.biofluid.addCylinder(mid, pB, 0.007, 0.007, 8, false, false)
	}

	// 7. Right Bay: Pressurized reagent canisters & manifold tubes.
	if cfg.vials > 0 {
		bayRX := W * 0.33
		bayRZ := -0.02
		cols := cfg.vials
		rows := 1
		if cfg.vials > 4 {
			rows = 2
			cols = (cfg.vials + 1) / 2
		}
		if cols > 6 {
			cols = 6
		}
		spacing := 0.068
		manW := float64(cols)*spacing + 0.06
		if manW > W*0.28 {
			spacing = (W*0.28 - 0.06) / float64(cols)
			manW = W * 0.28
		}
		manD := float64(rows)*0.085 + 0.06
		ms.steel.addBox(bayRX, deckH+0.018, bayRZ, manW, 0.036, manD)

		placed := 0
		for r := 0; r < rows && placed < cfg.vials; r++ {
			for c := 0; c < cols && placed < cfg.vials; c++ {
				cx := bayRX + (float64(c)-float64(cols-1)*0.5)*spacing
				cz := bayRZ + (float64(r)-float64(rows-1)*0.5)*0.085
				ch := rng.rangeF(0.20, 0.28)
				cr := 0.022
				if cfg.glass {
					ms.glass.addCylinder(mblbVec3{cx, deckH + 0.036, cz}, mblbVec3{cx, deckH + 0.036 + ch, cz}, cr, cr, 12, true, false)
				}
				fillSub := ms.biofluid
				if placed%2 == 1 {
					fillSub = ms.screen
				}
				fillSub.addCylinder(mblbVec3{cx, deckH + 0.042, cz}, mblbVec3{cx, deckH + 0.042 + ch*rng.rangeF(0.45, 0.85), cz}, cr*0.78, cr*0.78, 10, true, true)
				ms.rubber.addCylinder(mblbVec3{cx, deckH + 0.036 + ch, cz}, mblbVec3{cx, deckH + 0.036 + ch + 0.024, cz}, cr*1.04, cr*0.86, 10, true, true)
				// Jumper feed tube back into the rear arch
				tube := []mblbVec3{
					{cx, deckH + 0.060 + ch, cz},
					{cx, deckH + 0.110 + ch, cz - 0.04},
					{cx, deckH + 0.095 + ch, -D * 0.22},
				}
				ms.rubber.addPolylineTube(tube, 0.007, 6)
				placed++
			}
		}
	}
}

func mblbBuild(opts mblbOptions) (*scenemodel.Built, mblbReport, error) {
	cfg, err := mblbResolveConfig(opts)
	if err != nil {
		return nil, mblbReport{}, err
	}

	rng := mblbNewRNG(cfg.seed)
	ms := mblbNewMaterials()

	switch cfg.style {
	case "bench":
		mblbBuildBench(ms, cfg, rng)
	case "chamber":
		mblbBuildChamber(ms, cfg, rng)
	case "sequencer":
		mblbBuildSequencer(ms, cfg, rng)
	}

	// Ground mesh precisely on y = 0.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	type mblbMatDef struct {
		sub *mblbSubmesh
		mat scenemodel.Material
	}
	matDefs := []mblbMatDef{
		{
			sub: ms.polymer,
			mat: scenemodel.Material{
				Name:               "biolab_polymer",
				BaseColor:          math3d.Vec4{X: 0.88, Y: 0.91, Z: 0.93, W: 1.0},
				Roughness:          0.34,
				Metallic:           0.04,
				Clearcoat:          0.25,
				ClearcoatRoughness: 0.18,
			},
		},
		{
			sub: ms.steel,
			mat: scenemodel.Material{
				Name:      "biolab_steel",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.82, Z: 0.85, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.90,
			},
		},
		{
			sub: ms.frame,
			mat: scenemodel.Material{
				Name:      "biolab_frame",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.19, Z: 0.22, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.72,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "biolab_rubber",
				BaseColor: math3d.Vec4{X: 0.07, Y: 0.08, Z: 0.09, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:         "biolab_glass",
				BaseColor:    math3d.Vec4{X: 0.76, Y: 0.92, Z: 0.96, W: 0.32},
				Roughness:    0.08,
				Metallic:     0.02,
				Transmission: 0.78,
				IOR:          1.52,
				AlphaMode:    render3d.AlphaBlend,
				DoubleSided:  true,
			},
		},
		{
			sub: ms.biofluid,
			mat: scenemodel.Material{
				Name:      "biolab_biofluid",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.86, Z: 0.42, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.02,
				Emissive:  math3d.Vec3{X: 0.18, Y: 1.35, Z: 0.55},
			},
		},
		{
			sub: ms.screen,
			mat: scenemodel.Material{
				Name:      "biolab_screen",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.72, Z: 0.92, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 0.12, Y: 0.95, Z: 1.45},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("biolab")
	if err := root.AddChild(node); err != nil {
		return nil, mblbReport{}, fmt.Errorf("gen mesh biolab: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"biolab": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "biolab",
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

	rep := mblbReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Vials:     cfg.vials,
		Monitors:  cfg.monitors,
		Glass:     cfg.glass,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mblbCleanVec3(bMin),
		BoundsMax: mblbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mblbCleanVec3(v [3]float64) [3]float64 {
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

func mblbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mblb-*.tmp")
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

func mblbWriteGLB(outPath string, opts mblbOptions) (mblbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mblbReport{}, errors.New("gen mesh biolab: output path is required")
	}

	built, rep, err := mblbBuild(opts)
	if err != nil {
		return mblbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mblbReport{}, fmt.Errorf("gen mesh biolab: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mblbReport{}, fmt.Errorf("gen mesh biolab: mkdir: %w", err)
	}
	if err := mblbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mblbReport{}, fmt.Errorf("gen mesh biolab: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
