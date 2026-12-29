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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

// mdprcCommand builds the orbital-crate, airdrop and medical styles of kiln gen mesh supplydrop, the models kiln gen mesh dropcrate made before it was merged into supplydrop.
var mdprcCommand = &clikit.Command{
	Name:   "meshsupplydrop",
	Define: mdprcDefine,
}

const (
	mdprcDefaultStyle   = "orbital"
	mdprcDefaultWidth   = 1.20
	mdprcDefaultDepth   = 1.00
	mdprcDefaultHeight  = 1.10
	mdprcDefaultLidOpen = 0.0
	mdprcDefaultBeacon  = true
	mdprcDefaultHarness = true
	mdprcDefaultSeed    = int64(1)
)

type mdprcOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	LidOpen float64
	Beacon  bool
	Harness bool
	Seed    int64
}

type mdprcReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	LidOpen     float64    `json:"lidOpen"`
	Beacon      bool       `json:"beacon"`
	Harness     bool       `json:"harness"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mdprcResult struct {
	clikit.Result
	mdprcReport
}

func mdprcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lidOpen float64
		beacon  bool
		harness bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdprcDefaultStyle, "drop crate `style`: orbital, airdrop, or medical")
	fs.Float64Var(&width, "width", mdprcDefaultWidth, "crate body `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", mdprcDefaultDepth, "crate body `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mdprcDefaultHeight, "crate body `height` along Y in meters (> 0)")
	fs.Float64Var(&lidOpen, "open", mdprcDefaultLidOpen, "hatch or lid opening `factor` in [0, 1]")
	fs.BoolVar(&beacon, "beacon", mdprcDefaultBeacon, "include locator beacon strobe, smoke flare, or signal mast")
	fs.BoolVar(&harness, "harness", mdprcDefaultHarness, "include parachute harness, D-rings, or retro-thruster ring")
	fs.Int64Var(&seed, "seed", mdprcDefaultSeed, "deterministic PRNG `seed` for panel, bolt, and trim variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh supplydrop takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh supplydrop needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mdprcValidStyle(style) {
			return clikit.Usagef("-style must be orbital, airdrop, or medical, got %q", style)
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
		if math.IsNaN(lidOpen) || math.IsInf(lidOpen, 0) || lidOpen < 0 || lidOpen > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", lidOpen)
		}

		opts := mdprcOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			LidOpen: lidOpen,
			Beacon:  beacon,
			Harness: harness,
			Seed:    seed,
		}

		rep, err := mdprcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdprcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsupplydrop"},
			mdprcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, lidOpen=%.2f, beacon=%t, harness=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.LidOpen, rep.Beacon, rep.Harness, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdprcValidStyle(s string) bool {
	switch s {
	case "orbital", "airdrop", "medical":
		return true
	default:
		return false
	}
}

type mdprcConfig struct {
	style   string
	width   float64
	depth   float64
	height  float64
	lidOpen float64
	beacon  bool
	harness bool
	seed    int64
}

func mdprcResolveConfig(opts mdprcOptions) (mdprcConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdprcDefaultStyle
	}
	if !mdprcValidStyle(style) {
		return mdprcConfig{}, fmt.Errorf("gen mesh supplydrop: unknown style %q", style)
	}
	width := opts.Width
	if width == 0 {
		width = mdprcDefaultWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return mdprcConfig{}, fmt.Errorf("gen mesh supplydrop: invalid width %v", width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = mdprcDefaultDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return mdprcConfig{}, fmt.Errorf("gen mesh supplydrop: invalid depth %v", depth)
	}
	height := opts.Height
	if height == 0 {
		height = mdprcDefaultHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return mdprcConfig{}, fmt.Errorf("gen mesh supplydrop: invalid height %v", height)
	}
	if math.IsNaN(opts.LidOpen) || math.IsInf(opts.LidOpen, 0) || opts.LidOpen < 0 || opts.LidOpen > 1 {
		return mdprcConfig{}, fmt.Errorf("gen mesh supplydrop: invalid open %v", opts.LidOpen)
	}
	return mdprcConfig{
		style:   style,
		width:   width,
		depth:   depth,
		height:  height,
		lidOpen: opts.LidOpen,
		beacon:  opts.Beacon,
		harness: opts.Harness,
		seed:    opts.Seed,
	}, nil
}

// mdprcRNG is a deterministic SplitMix64 PRNG.
type mdprcRNG struct {
	state uint64
}

func mdprcNewRNG(seed int64) *mdprcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mdprcRNG{state: s}
}

func (r *mdprcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdprcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mdprcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mdprcVec3 struct {
	x, y, z float64
}

func mdprcAdd(a, b mdprcVec3) mdprcVec3              { return mdprcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mdprcSub(a, b mdprcVec3) mdprcVec3              { return mdprcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mdprcScaleVec(a mdprcVec3, s float64) mdprcVec3 { return mdprcVec3{a.x * s, a.y * s, a.z * s} }

func mdprcCross(a, b mdprcVec3) mdprcVec3 {
	return mdprcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mdprcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mdprcUnit(a mdprcVec3) mdprcVec3 {
	nx, ny, nz := mdprcNormalize3(a.x, a.y, a.z)
	return mdprcVec3{nx, ny, nz}
}

func mdprcLen(a mdprcVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mdprcOrthoBasis(axis mdprcVec3) (mdprcVec3, mdprcVec3, mdprcVec3) {
	w := mdprcUnit(axis)
	ref := mdprcVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mdprcVec3{1, 0, 0}
	}
	u := mdprcUnit(mdprcCross(ref, w))
	v := mdprcUnit(mdprcCross(w, u))
	return u, v, w
}

func mdprcRotateAroundX(p, pivot mdprcVec3, rad float64) mdprcVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	dy := p.y - pivot.y
	dz := p.z - pivot.z
	return mdprcVec3{
		x: p.x,
		y: pivot.y + dy*c - dz*s,
		z: pivot.z + dy*s + dz*c,
	}
}

func mdprcRotateVecX(v mdprcVec3, rad float64) mdprcVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mdprcVec3{
		x: v.x,
		y: v.y*c - v.z*s,
		z: v.y*s + v.z*c,
	}
}

// mdprcSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mdprcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdprcSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdprcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdprcSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdprcSubmesh) addQuad(a, b, c, d, n mdprcVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func (m *mdprcSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mdprcVec3{x0, y0, z1}, mdprcVec3{x1, y0, z1}, mdprcVec3{x1, y1, z1}, mdprcVec3{x0, y1, z1}, mdprcVec3{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	m.addQuad(mdprcVec3{x1, y0, z0}, mdprcVec3{x0, y0, z0}, mdprcVec3{x0, y1, z0}, mdprcVec3{x1, y1, z0}, mdprcVec3{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	m.addQuad(mdprcVec3{x1, y0, z1}, mdprcVec3{x1, y0, z0}, mdprcVec3{x1, y1, z0}, mdprcVec3{x1, y1, z1}, mdprcVec3{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	m.addQuad(mdprcVec3{x0, y0, z0}, mdprcVec3{x0, y0, z1}, mdprcVec3{x0, y1, z1}, mdprcVec3{x0, y1, z0}, mdprcVec3{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	m.addQuad(mdprcVec3{x0, y1, z1}, mdprcVec3{x1, y1, z1}, mdprcVec3{x1, y1, z0}, mdprcVec3{x0, y1, z0}, mdprcVec3{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mdprcVec3{x0, y0, z0}, mdprcVec3{x1, y0, z0}, mdprcVec3{x1, y0, z1}, mdprcVec3{x0, y0, z1}, mdprcVec3{0, -1, 0}, 0, 0, sx, sz)
}

// addHingedBox appends a box rotated around an X-axis pivot by rad radians.
func (m *mdprcSubmesh) addHingedBox(cx, cy, cz, sx, sy, sz float64, pivot mdprcVec3, rad float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	if math.Abs(rad) < 1e-6 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	rotQuad := func(a, b, c, d, n mdprcVec3, uw, vh float64) {
		ra := mdprcRotateAroundX(a, pivot, rad)
		rb := mdprcRotateAroundX(b, pivot, rad)
		rc := mdprcRotateAroundX(c, pivot, rad)
		rd := mdprcRotateAroundX(d, pivot, rad)
		rn := mdprcUnit(mdprcRotateVecX(n, rad))
		m.addQuad(ra, rb, rc, rd, rn, 0, 0, uw, vh)
	}

	rotQuad(mdprcVec3{x0, y0, z1}, mdprcVec3{x1, y0, z1}, mdprcVec3{x1, y1, z1}, mdprcVec3{x0, y1, z1}, mdprcVec3{0, 0, 1}, sx, sy)
	rotQuad(mdprcVec3{x1, y0, z0}, mdprcVec3{x0, y0, z0}, mdprcVec3{x0, y1, z0}, mdprcVec3{x1, y1, z0}, mdprcVec3{0, 0, -1}, sx, sy)
	rotQuad(mdprcVec3{x1, y0, z1}, mdprcVec3{x1, y0, z0}, mdprcVec3{x1, y1, z0}, mdprcVec3{x1, y1, z1}, mdprcVec3{1, 0, 0}, sz, sy)
	rotQuad(mdprcVec3{x0, y0, z0}, mdprcVec3{x0, y0, z1}, mdprcVec3{x0, y1, z1}, mdprcVec3{x0, y1, z0}, mdprcVec3{-1, 0, 0}, sz, sy)
	rotQuad(mdprcVec3{x0, y1, z1}, mdprcVec3{x1, y1, z1}, mdprcVec3{x1, y1, z0}, mdprcVec3{x0, y1, z0}, mdprcVec3{0, 1, 0}, sx, sz)
	rotQuad(mdprcVec3{x0, y0, z0}, mdprcVec3{x1, y0, z0}, mdprcVec3{x1, y0, z1}, mdprcVec3{x0, y0, z1}, mdprcVec3{0, -1, 0}, sx, sz)
}

// addTaperedBox appends a vertical frustum/tapered block from y0 to y1.
func (m *mdprcSubmesh) addTaperedBox(cx, y0, cz, sx0, sz0, cx1, y1, cz1, sx1, sz1 float64) {
	if y1 <= y0+1e-6 || sx0 <= 1e-6 || sz0 <= 1e-6 || sx1 <= 1e-6 || sz1 <= 1e-6 {
		return
	}
	b0 := mdprcVec3{cx - sx0*0.5, y0, cz - sz0*0.5}
	b1 := mdprcVec3{cx + sx0*0.5, y0, cz - sz0*0.5}
	b2 := mdprcVec3{cx + sx0*0.5, y0, cz + sz0*0.5}
	b3 := mdprcVec3{cx - sx0*0.5, y0, cz + sz0*0.5}

	t0 := mdprcVec3{cx1 - sx1*0.5, y1, cz1 - sz1*0.5}
	t1 := mdprcVec3{cx1 + sx1*0.5, y1, cz1 - sz1*0.5}
	t2 := mdprcVec3{cx1 + sx1*0.5, y1, cz1 + sz1*0.5}
	t3 := mdprcVec3{cx1 - sx1*0.5, y1, cz1 + sz1*0.5}

	h := y1 - y0
	face := func(a, b, c, d mdprcVec3, uw, vh float64) {
		n := mdprcUnit(mdprcCross(mdprcSub(b, a), mdprcSub(d, a)))
		m.addQuad(a, b, c, d, n, 0, 0, uw, vh)
	}
	face(b3, b2, t2, t3, sx0, h)
	face(b1, b0, t0, t1, sx0, h)
	face(b2, b1, t1, t2, sz0, h)
	face(b0, b3, t3, t0, sz0, h)
	m.addQuad(t3, t2, t1, t0, mdprcVec3{0, 1, 0}, 0, 0, sx1, sz1)
	m.addQuad(b0, b1, b2, b3, mdprcVec3{0, -1, 0}, 0, 0, sx0, sz0)
}

// addChamferedPrism appends an octagonal chamfered vertical prism centered at (cx, cz) from y0 to y1.
func (m *mdprcSubmesh) addChamferedPrism(cx, y0, cz, sx, sz, y1, chamfer float64) {
	if y1 <= y0+1e-6 || sx <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	ch := math.Min(chamfer, math.Min(hx, hz)*0.45)
	if ch < 1e-4 {
		m.addBox(cx, (y0+y1)*0.5, cz, sx, y1-y0, sz)
		return
	}
	// 8 CCW vertices in XZ plane when viewed from +Y (using +X right, +Z toward viewer).
	ring := [8][2]float64{
		{cx - hx + ch, cz + hz},
		{cx + hx - ch, cz + hz},
		{cx + hx, cz + hz - ch},
		{cx + hx, cz - hz + ch},
		{cx + hx - ch, cz - hz},
		{cx - hx + ch, cz - hz},
		{cx - hx, cz - hz + ch},
		{cx - hx, cz + hz - ch},
	}

	h := y1 - y0
	uAccum := 0.0
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		a := mdprcVec3{ring[i][0], y0, ring[i][1]}
		b := mdprcVec3{ring[j][0], y0, ring[j][1]}
		c := mdprcVec3{ring[j][0], y1, ring[j][1]}
		d := mdprcVec3{ring[i][0], y1, ring[i][1]}
		edge := mdprcSub(b, a)
		segLen := mdprcLen(edge)
		n := mdprcUnit(mdprcCross(edge, mdprcVec3{0, 1, 0}))
		m.addQuad(a, b, c, d, n, uAccum, 0, uAccum+segLen, h)
		uAccum += segLen
	}

	// Top cap (+Y)
	topCenter := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	var topIdx [8]uint32
	for i := 0; i < 8; i++ {
		u := (ring[i][0] - (cx - hx)) / sx
		v := (ring[i][1] - (cz - hz)) / sz
		topIdx[i] = m.addVertex(ring[i][0], y1, ring[i][1], 0, 1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		m.addTri(topCenter, topIdx[i], topIdx[j])
	}

	// Bottom cap (-Y)
	botCenter := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	var botIdx [8]uint32
	for i := 0; i < 8; i++ {
		u := (ring[i][0] - (cx - hx)) / sx
		v := (ring[i][1] - (cz - hz)) / sz
		botIdx[i] = m.addVertex(ring[i][0], y0, ring[i][1], 0, -1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		m.addTri(botCenter, botIdx[j], botIdx[i])
	}
}

// addBeam appends an oriented rectangular strut from p0 to p1 with cross-section (w, h).
func (m *mdprcSubmesh) addBeam(p0, p1 mdprcVec3, w, h float64) {
	axis := mdprcSub(p1, p0)
	length := mdprcLen(axis)
	if length <= 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	u, v, dir := mdprcOrthoBasis(axis)
	hu := mdprcScaleVec(u, w*0.5)
	hv := mdprcScaleVec(v, h*0.5)

	c0 := mdprcAdd(mdprcSub(p0, hu), mdprcScaleVec(hv, -1))
	c1 := mdprcAdd(mdprcAdd(p0, hu), mdprcScaleVec(hv, -1))
	c2 := mdprcAdd(mdprcAdd(p0, hu), hv)
	c3 := mdprcAdd(mdprcSub(p0, hu), hv)

	d0 := mdprcAdd(mdprcSub(p1, hu), mdprcScaleVec(hv, -1))
	d1 := mdprcAdd(mdprcAdd(p1, hu), mdprcScaleVec(hv, -1))
	d2 := mdprcAdd(mdprcAdd(p1, hu), hv)
	d3 := mdprcAdd(mdprcSub(p1, hu), hv)

	// 4 side faces
	m.addQuad(c0, c1, d1, d0, mdprcScaleVec(v, -1), 0, 0, w, length)
	m.addQuad(c1, c2, d2, d1, u, 0, 0, h, length)
	m.addQuad(c2, c3, d3, d2, v, 0, 0, w, length)
	m.addQuad(c3, c0, d0, d3, mdprcScaleVec(u, -1), 0, 0, h, length)
	// End caps
	m.addQuad(c3, c2, c1, c0, mdprcScaleVec(dir, -1), 0, 0, w, h)
	m.addQuad(d0, d1, d2, d3, dir, 0, 0, w, h)
}

// addCylinder appends a capped cylinder or frustum from p0 (radius r0) to p1 (radius r1).
func (m *mdprcSubmesh) addCylinder(p0, p1 mdprcVec3, r0, r1 float64, segs int) {
	axis := mdprcSub(p1, p0)
	length := mdprcLen(axis)
	if length <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	u, v, dir := mdprcOrthoBasis(axis)
	slope := (r0 - r1) / length

	bRing := make([]uint32, segs+1)
	tRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mdprcAdd(mdprcScaleVec(u, ca), mdprcScaleVec(v, sa))
		n := mdprcUnit(mdprcAdd(radial, mdprcScaleVec(dir, slope)))
		pb := mdprcAdd(p0, mdprcScaleVec(radial, r0))
		pt := mdprcAdd(p1, mdprcScaleVec(radial, r1))
		bRing[i] = m.addVertex(pb.x, pb.y, pb.z, n.x, n.y, n.z, t*2.0*math.Pi*math.Max(r0, r1), 0)
		tRing[i] = m.addVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, t*2.0*math.Pi*math.Max(r0, r1), length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(bRing[i], bRing[i+1], tRing[i+1])
		m.addTri(bRing[i], tRing[i+1], tRing[i])
	}

	if r0 > 1e-6 {
		nBot := mdprcScaleVec(dir, -1)
		cBot := m.addVertex(p0.x, p0.y, p0.z, nBot.x, nBot.y, nBot.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mdprcAdd(mdprcScaleVec(u, ca), mdprcScaleVec(v, sa))
			pb := mdprcAdd(p0, mdprcScaleVec(radial, r0))
			capRing[i] = m.addVertex(pb.x, pb.y, pb.z, nBot.x, nBot.y, nBot.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cBot, capRing[j], capRing[i])
		}
	}

	if r1 > 1e-6 {
		cTop := m.addVertex(p1.x, p1.y, p1.z, dir.x, dir.y, dir.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mdprcAdd(mdprcScaleVec(u, ca), mdprcScaleVec(v, sa))
			pt := mdprcAdd(p1, mdprcScaleVec(radial, r1))
			capRing[i] = m.addVertex(pt.x, pt.y, pt.z, dir.x, dir.y, dir.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cTop, capRing[i], capRing[j])
		}
	}
}

// addTorusRing appends a torus ring centered at center with axis normal, majorR, and tubeR.
func (m *mdprcSubmesh) addTorusRing(center, axis mdprcVec3, majorR, tubeR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || tubeR <= 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	u, v, w := mdprcOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tf := float64(i) / float64(majorSegs)
		theta := tf * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mdprcAdd(mdprcScaleVec(u, ct), mdprcScaleVec(v, st))
		ringCenter := mdprcAdd(center, mdprcScaleVec(radDir, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			pf := float64(j) / float64(minorSegs)
			phi := pf * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mdprcUnit(mdprcAdd(mdprcScaleVec(radDir, cp), mdprcScaleVec(w, sp)))
			pos := mdprcAdd(ringCenter, mdprcScaleVec(n, tubeR))
			row[j] = m.addVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, tf*2.0*math.Pi*majorR, pf*2.0*math.Pi*tubeR)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

type mdprcMeshSet struct {
	armor          *mdprcSubmesh
	accent         *mdprcSubmesh
	steel          *mdprcSubmesh
	dark           *mdprcSubmesh
	pallet         *mdprcSubmesh
	emissiveBeacon *mdprcSubmesh
	emissiveStatus *mdprcSubmesh
}

func mdprcNewMeshSet() *mdprcMeshSet {
	return &mdprcMeshSet{
		armor:          &mdprcSubmesh{},
		accent:         &mdprcSubmesh{},
		steel:          &mdprcSubmesh{},
		dark:           &mdprcSubmesh{},
		pallet:         &mdprcSubmesh{},
		emissiveBeacon: &mdprcSubmesh{},
		emissiveStatus: &mdprcSubmesh{},
	}
}

type mdprcPalette struct {
	armorColor     math3d.Vec4
	armorRough     float32
	armorMetal     float32
	accentColor    math3d.Vec4
	accentRough    float32
	accentMetal    float32
	steelColor     math3d.Vec4
	steelRough     float32
	steelMetal     float32
	darkColor      math3d.Vec4
	darkRough      float32
	darkMetal      float32
	palletColor    math3d.Vec4
	palletRough    float32
	palletMetal    float32
	beaconBase     math3d.Vec4
	beaconEmissive math3d.Vec3
	statusBase     math3d.Vec4
	statusEmissive math3d.Vec3
}

func mdprcPaletteForStyle(style string, rng *mdprcRNG) mdprcPalette {
	jitter := float32(rng.rangeF(-0.02, 0.02))
	clamp01 := func(v float32) float32 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	switch style {
	case "airdrop":
		return mdprcPalette{
			armorColor:     math3d.Vec4{X: clamp01(0.24 + jitter), Y: clamp01(0.30 + jitter), Z: clamp01(0.20 + jitter), W: 1},
			armorRough:     0.62,
			armorMetal:     0.18,
			accentColor:    math3d.Vec4{X: 0.78, Y: 0.16, Z: 0.13, W: 1},
			accentRough:    0.48,
			accentMetal:    0.10,
			steelColor:     math3d.Vec4{X: 0.36, Y: 0.38, Z: 0.40, W: 1},
			steelRough:     0.42,
			steelMetal:     0.82,
			darkColor:      math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1},
			darkRough:      0.86,
			darkMetal:      0.06,
			palletColor:    math3d.Vec4{X: clamp01(0.56 + jitter), Y: clamp01(0.43 + jitter), Z: clamp01(0.27 + jitter), W: 1},
			palletRough:    0.82,
			palletMetal:    0.04,
			beaconBase:     math3d.Vec4{X: 0.96, Y: 0.22, Z: 0.12, W: 1},
			beaconEmissive: math3d.Vec3{X: 2.2, Y: 0.35, Z: 0.12},
			statusBase:     math3d.Vec4{X: 0.96, Y: 0.68, Z: 0.14, W: 1},
			statusEmissive: math3d.Vec3{X: 1.5, Y: 0.95, Z: 0.15},
		}
	case "medical":
		return mdprcPalette{
			armorColor:     math3d.Vec4{X: clamp01(0.90 + jitter*0.5), Y: clamp01(0.92 + jitter*0.5), Z: clamp01(0.94 + jitter*0.5), W: 1},
			armorRough:     0.36,
			armorMetal:     0.12,
			accentColor:    math3d.Vec4{X: 0.84, Y: 0.13, Z: 0.14, W: 1},
			accentRough:    0.34,
			accentMetal:    0.08,
			steelColor:     math3d.Vec4{X: 0.68, Y: 0.72, Z: 0.75, W: 1},
			steelRough:     0.28,
			steelMetal:     0.88,
			darkColor:      math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.19, W: 1},
			darkRough:      0.78,
			darkMetal:      0.10,
			palletColor:    math3d.Vec4{X: 0.74, Y: 0.80, Z: 0.84, W: 1},
			palletRough:    0.42,
			palletMetal:    0.45,
			beaconBase:     math3d.Vec4{X: 0.98, Y: 0.18, Z: 0.18, W: 1},
			beaconEmissive: math3d.Vec3{X: 2.4, Y: 0.28, Z: 0.25},
			statusBase:     math3d.Vec4{X: 0.16, Y: 0.92, Z: 0.56, W: 1},
			statusEmissive: math3d.Vec3{X: 0.20, Y: 1.85, Z: 0.95},
		}
	default: // orbital
		return mdprcPalette{
			armorColor:     math3d.Vec4{X: clamp01(0.28 + jitter), Y: clamp01(0.32 + jitter), Z: clamp01(0.35 + jitter), W: 1},
			armorRough:     0.44,
			armorMetal:     0.64,
			accentColor:    math3d.Vec4{X: 0.90, Y: 0.44, Z: 0.10, W: 1},
			accentRough:    0.40,
			accentMetal:    0.25,
			steelColor:     math3d.Vec4{X: 0.58, Y: 0.61, Z: 0.64, W: 1},
			steelRough:     0.30,
			steelMetal:     0.90,
			darkColor:      math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1},
			darkRough:      0.74,
			darkMetal:      0.22,
			palletColor:    math3d.Vec4{X: 0.42, Y: 0.34, Z: 0.26, W: 1},
			palletRough:    0.46,
			palletMetal:    0.72,
			beaconBase:     math3d.Vec4{X: 1.00, Y: 0.58, Z: 0.10, W: 1},
			beaconEmissive: math3d.Vec3{X: 2.4, Y: 1.15, Z: 0.15},
			statusBase:     math3d.Vec4{X: 0.14, Y: 0.82, Z: 0.98, W: 1},
			statusEmissive: math3d.Vec3{X: 0.22, Y: 1.55, Z: 2.15},
		}
	}
}

// mdprcBuildOrbital builds a heavy sci-fi atmospheric-entry orbital supply drop pod crate.
func mdprcBuildOrbital(ms *mdprcMeshSet, cfg mdprcConfig, rng *mdprcRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	minDim := math.Min(w, d)

	legH := h * 0.20
	shieldH := h * 0.10
	hullY0 := legH + shieldH
	hullH := h * 0.60
	hullY1 := hullY0 + hullH
	crownH := h * 0.10
	crownY1 := hullY1 + crownH

	// 1. 4 Shock-Absorber Crush Legs grounded at y = 0.
	padR := minDim * 0.085
	padH := legH * 0.16
	strutR := minDim * 0.032
	pistonR := minDim * 0.020
	footOffX := w*0.5 + minDim*0.09
	footOffZ := d*0.5 + minDim*0.09
	mountOffX := w * 0.40
	mountOffZ := d * 0.40
	mountY := hullY0 + hullH*0.14

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx, fz := sx*footOffX, sz*footOffZ
			mx, mz := sx*mountOffX, sz*mountOffZ

			// Grounded crush footpad (y = 0 to padH)
			ms.dark.addCylinder(mdprcVec3{fx, 0, fz}, mdprcVec3{fx, padH, fz}, padR, padR*0.86, 10)
			// Ankle swivel collar
			ms.steel.addCylinder(mdprcVec3{fx, padH, fz}, mdprcVec3{fx, padH * 1.45, fz}, padR*0.52, padR*0.44, 10)

			// Outer hydraulic damper barrel (upper 60% of strut)
			pFoot := mdprcVec3{fx, padH * 1.35, fz}
			pMount := mdprcVec3{mx, mountY, mz}
			pMid := mdprcAdd(pFoot, mdprcScaleVec(mdprcSub(pMount, pFoot), 0.42))
			ms.steel.addCylinder(pFoot, pMid, pistonR, pistonR, 10)
			ms.dark.addCylinder(pMid, pMount, strutR, strutR*1.08, 10)

			// Diagonal knee brace from lower heat shield edge to mid-strut
			pBelly := mdprcVec3{sx * w * 0.36, legH + shieldH*0.35, sz * d * 0.36}
			ms.steel.addBeam(pBelly, pMid, strutR*0.85, strutR*0.85)

			// Upper mounting shoulder bracket
			ms.armor.addBox(mx, mountY, mz, minDim*0.10, hullH*0.16, minDim*0.10)
		}
	}

	// 2. Ablative Lower Heat-Shield Belly
	ms.pallet.addTaperedBox(0, legH, 0, w*0.76, d*0.76, 0, hullY0, 0, w*0.96, d*0.96)
	// Heat-shield thermal skid ribs
	for i := -1; i <= 1; i++ {
		rz := float64(i) * d * 0.22
		ms.dark.addBox(0, legH+shieldH*0.18, rz, w*0.72, shieldH*0.24, minDim*0.04)
	}

	// 3. Chamfered Main Armored Hull
	chamfer := minDim * 0.14
	ms.armor.addChamferedPrism(0, hullY0, 0, w, d, hullY1, chamfer)

	// Corner chamfered vertical armored ribs & orange hazard bumper plates
	ribThick := minDim * 0.065
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (w*0.5 - chamfer*0.48)
			cz := sz * (d*0.5 - chamfer*0.48)
			p0 := mdprcVec3{cx, hullY0 + hullH*0.04, cz}
			p1 := mdprcVec3{cx, hullY1 - hullH*0.04, cz}
			ms.dark.addBeam(p0, p1, ribThick, ribThick)

			// Upper & lower corner hazard bumper blocks
			ms.accent.addBox(sx*(w*0.5-chamfer*0.52), hullY1-hullH*0.12, sz*(d*0.5-chamfer*0.52), ribThick*1.25, hullH*0.16, ribThick*1.25)
			ms.accent.addBox(sx*(w*0.5-chamfer*0.52), hullY0+hullH*0.12, sz*(d*0.5-chamfer*0.52), ribThick*1.25, hullH*0.14, ribThick*1.25)
		}
	}

	// Horizontal armor reinforcement belt
	ms.dark.addChamferedPrism(0, hullY0+hullH*0.46, 0, w*1.025, d*1.025, hullY0+hullH*0.54, chamfer*1.05)

	// Left & Right (-X / +X) recessed technical vent bays & bolt strips
	for _, sx := range []float64{-1, 1} {
		faceX := sx * (w*0.5 + minDim*0.012)
		ms.dark.addBox(faceX, hullY0+hullH*0.50, 0, minDim*0.025, hullH*0.64, d*0.52)
		// Louver fins
		for k := 0; k < 4; k++ {
			ly := hullY0 + hullH*(0.28+float64(k)*0.14)
			ms.steel.addBox(sx*(w*0.5+minDim*0.024), ly, 0, minDim*0.022, hullH*0.045, d*0.44)
		}
		// Seeded side accent stencil bar
		barOff := rng.rangeF(-0.02, 0.02) * d
		ms.accent.addBox(sx*(w*0.5+minDim*0.022), hullY0+hullH*0.84, barOff, minDim*0.018, hullH*0.07, d*0.38)
	}

	// 4. Side Folding Access Hatches (+Z front and -Z back) with interior supply bay
	hatchW := w * 0.56
	hatchH := hullH * 0.72
	hatchT := minDim * 0.045
	hatchY0 := hullY0 + hullH*0.12
	hatchCY := hatchY0 + hatchH*0.5
	openRad := cfg.lidOpen * (math.Pi * 0.34) // up to ~61 deg outward, safely above y=0

	for _, sz := range []float64{1, -1} {
		// Recessed bay frame & interior supply canisters visible when hatch opens
		bayZ := sz * (d*0.5 - minDim*0.01)
		ms.dark.addBox(0, hatchCY, bayZ, hatchW*1.04, hatchH*1.04, minDim*0.03)
		if cfg.lidOpen > 0.02 {
			// Supply canisters inside the bay
			for ci := -1; ci <= 1; ci++ {
				cx := float64(ci) * hatchW * 0.26
				ms.pallet.addCylinder(
					mdprcVec3{cx, hatchY0 + hatchH*0.14, sz * (d*0.5 - minDim*0.05)},
					mdprcVec3{cx, hatchY0 + hatchH*0.82, sz * (d*0.5 - minDim*0.05)},
					minDim*0.045, minDim*0.045, 8,
				)
			}
		}

		// Hinged armored hatch door pivoting at bottom edge
		pivot := mdprcVec3{0, hatchY0, sz * (d*0.5 + hatchT*0.5)}
		rot := sz * openRad
		doorZ := sz * (d*0.5 + hatchT*0.5)
		ms.armor.addHingedBox(0, hatchCY, doorZ, hatchW, hatchH, hatchT, pivot, rot)

		// Raised armor rib on door
		ms.steel.addHingedBox(0, hatchCY, sz*(d*0.5+hatchT*1.10), hatchW*0.76, hatchH*0.16, hatchT*0.45, pivot, rot)
		// Hazard stripe along lower hatch
		ms.accent.addHingedBox(0, hatchY0+hatchH*0.18, sz*(d*0.5+hatchT*1.05), hatchW*0.82, hatchH*0.10, hatchT*0.30, pivot, rot)

		// Glowing status latch bar on upper hatch
		latchY := hatchY0 + hatchH*0.78
		ms.dark.addHingedBox(0, latchY, sz*(d*0.5+hatchT*1.08), hatchW*0.42, hatchH*0.14, hatchT*0.42, pivot, rot)
		ms.emissiveStatus.addHingedBox(0, latchY, sz*(d*0.5+hatchT*1.32), hatchW*0.28, hatchH*0.055, hatchT*0.18, pivot, rot)

		// Bottom hinge knuckles
		for _, hx := range []float64{-hatchW * 0.34, hatchW * 0.34} {
			ms.steel.addCylinder(
				mdprcVec3{hx - minDim*0.03, hatchY0, sz * (d*0.5 + hatchT*0.4)},
				mdprcVec3{hx + minDim*0.03, hatchY0, sz * (d*0.5 + hatchT*0.4)},
				minDim*0.022, minDim*0.022, 8,
			)
		}
	}

	// 5. Upper Beveled Crown Cap
	ms.armor.addTaperedBox(0, hullY1, 0, w*0.92, d*0.92, 0, crownY1, 0, w*0.72, d*0.72)

	// 6. Top Parachute / Retro-Thruster Ring (-harness)
	if cfg.harness {
		ringR := minDim * 0.31
		tubeR := minDim * 0.034
		ringY := crownY1 + tubeR*0.85
		ms.steel.addTorusRing(mdprcVec3{0, ringY, 0}, mdprcVec3{0, 1, 0}, ringR, tubeR, 20, 8)
		// Recessed drogue parachute canister
		ms.dark.addCylinder(mdprcVec3{0, crownY1, 0}, mdprcVec3{0, crownY1 + crownH*0.72, 0}, ringR*0.62, ringR*0.55, 14)
		ms.accent.addCylinder(mdprcVec3{0, crownY1 + crownH*0.72, 0}, mdprcVec3{0, crownY1 + crownH*0.85, 0}, ringR*0.52, ringR*0.46, 14)

		// 4 Angled Retro-Thruster Nozzles around upper collar
		for i := 0; i < 4; i++ {
			ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
			ca, sa := math.Cos(ang), math.Sin(ang)
			pBase := mdprcVec3{ca * ringR * 1.05, crownY1 - crownH*0.15, sa * ringR * 1.05}
			pNoz := mdprcVec3{ca * ringR * 1.38, crownY1 + crownH*0.55, sa * ringR * 1.38}
			ms.steel.addCylinder(pBase, pNoz, minDim*0.042, minDim*0.062, 10)
			// Inner nozzle throat
			pTip := mdprcAdd(pNoz, mdprcScaleVec(mdprcUnit(mdprcSub(pNoz, pBase)), minDim*0.012))
			ms.dark.addCylinder(pNoz, pTip, minDim*0.048, minDim*0.042, 10)
		}
	}

	// 7. Flashing Beacon Strobe (-beacon)
	if cfg.beacon {
		baseY := crownY1
		if cfg.harness {
			baseY = crownY1 + crownH*0.85
		}
		beaconR := minDim * 0.065
		beaconH := minDim * 0.095
		ms.dark.addCylinder(mdprcVec3{0, baseY, 0}, mdprcVec3{0, baseY + beaconH*0.35, 0}, beaconR*1.25, beaconR*1.12, 12)
		ms.emissiveBeacon.addCylinder(mdprcVec3{0, baseY + beaconH*0.35, 0}, mdprcVec3{0, baseY + beaconH, 0}, beaconR*0.88, beaconR*0.72, 12)
		// Protective strobe cage cap & 4 guard bars
		capY := baseY + beaconH*1.18
		ms.steel.addCylinder(mdprcVec3{0, capY - beaconH*0.12, 0}, mdprcVec3{0, capY, 0}, beaconR*1.08, beaconR*0.92, 12)
		for i := 0; i < 4; i++ {
			ang := float64(i) * math.Pi * 0.5
			bx := math.Cos(ang) * beaconR * 1.02
			bz := math.Sin(ang) * beaconR * 1.02
			ms.steel.addBeam(mdprcVec3{bx, baseY + beaconH*0.25, bz}, mdprcVec3{bx, capY - beaconH*0.06, bz}, minDim*0.012, minDim*0.012)
		}
	}
}

// mdprcBuildAirdrop builds a military battle-royale airdrop supply crate on a shock pallet.
func mdprcBuildAirdrop(ms *mdprcMeshSet, cfg mdprcConfig, rng *mdprcRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	minDim := math.Min(w, d)

	palletH := h * 0.14
	crateY0 := palletH
	bodyH := h * 0.72
	bodyY1 := crateY0 + bodyH
	lidH := h * 0.14

	// 1. Shock-Absorbing Wooden/Aluminum Airdrop Pallet (grounded at y = 0)
	pw, pd := w*1.12, d*1.12
	skidH := palletH * 0.68
	deckH := palletH - skidH
	skidW := pw * 0.10

	// 3 longitudinal pallet stringer skids
	for _, sx := range []float64{-1, 0, 1} {
		x := sx * (pw*0.5 - skidW*0.55)
		ms.pallet.addBox(x, skidH*0.5, 0, skidW, skidH, pd)
	}
	// Cross deck slats with realistic gaps
	slatCount := 5
	slatD := (pd * 0.84) / float64(slatCount)
	for i := 0; i < slatCount; i++ {
		t := (float64(i) + 0.5) / float64(slatCount)
		z := -pd*0.5 + t*pd
		ms.pallet.addBox(0, skidH+deckH*0.5, z, pw, deckH, slatD)
	}
	// 4 aluminum corner tie-down cleats on pallet
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.steel.addBox(sx*(pw*0.5-minDim*0.02), palletH*0.55, sz*(pd*0.5-minDim*0.02), minDim*0.06, palletH*0.75, minDim*0.06)
		}
	}

	// 2. Military Olive Armored Crate Body
	ms.armor.addBox(0, crateY0+bodyH*0.5, 0, w, bodyH, d)

	// Recessed corrugated ribs on all 4 sides
	ribCount := 4
	for i := 0; i < ribCount; i++ {
		frac := (float64(i) + 0.5) / float64(ribCount)
		// Front & back vertical ribs
		rx := -w*0.36 + frac*w*0.72
		ms.armor.addBox(rx, crateY0+bodyH*0.5, d*0.5+minDim*0.010, minDim*0.028, bodyH*0.74, minDim*0.020)
		ms.armor.addBox(rx, crateY0+bodyH*0.5, -d*0.5-minDim*0.010, minDim*0.028, bodyH*0.74, minDim*0.020)
		// Left & right vertical ribs
		rz := -d*0.36 + frac*d*0.72
		ms.armor.addBox(w*0.5+minDim*0.010, crateY0+bodyH*0.5, rz, minDim*0.020, bodyH*0.74, minDim*0.028)
		ms.armor.addBox(-w*0.5-minDim*0.010, crateY0+bodyH*0.5, rz, minDim*0.020, bodyH*0.74, minDim*0.028)
	}

	// Stencil hazard stripe bands on all four sides
	bandY := crateY0 + bodyH*(0.76+rng.rangeF(-0.02, 0.02))
	bandH := bodyH * 0.11
	ms.accent.addBox(0, bandY, d*0.5+minDim*0.014, w*0.86, bandH, minDim*0.012)
	ms.accent.addBox(0, bandY, -d*0.5-minDim*0.014, w*0.86, bandH, minDim*0.012)
	ms.accent.addBox(w*0.5+minDim*0.014, bandY, 0, minDim*0.012, bandH, d*0.86)
	ms.accent.addBox(-w*0.5-minDim*0.014, bandY, 0, minDim*0.012, bandH, d*0.86)

	// 3. Corner Bumper Cages (Matte Steel Roll-Cage Posts & Edge Rails)
	cageT := minDim * 0.036
	cxOff := w*0.5 + cageT*0.42
	czOff := d*0.5 + cageT*0.42
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// Vertical corner post
			ms.steel.addBox(sx*cxOff, crateY0+bodyH*0.5, sz*czOff, cageT, bodyH+cageT*0.4, cageT)
			// Corner gusset bumpers (top and bottom)
			ms.dark.addBox(sx*cxOff, crateY0+cageT*1.1, sz*czOff, cageT*1.45, cageT*1.8, cageT*1.45)
			ms.dark.addBox(sx*cxOff, bodyY1-cageT*1.1, sz*czOff, cageT*1.45, cageT*1.8, cageT*1.45)
		}
	}
	// Perimeter lower & upper bumper rails
	for _, yRail := range []float64{crateY0 + cageT*0.6, bodyY1 - cageT*0.6} {
		for _, sz := range []float64{-1, 1} {
			ms.steel.addBox(0, yRail, sz*czOff, w+cageT*1.4, cageT*0.75, cageT*0.75)
		}
		for _, sx := range []float64{-1, 1} {
			ms.steel.addBox(sx*cxOff, yRail, 0, cageT*0.75, cageT*0.75, d+cageT*1.4)
		}
	}

	// 4. Hinged Top Armored Lid (rotates backward around -Z hinge edge)
	lidPivot := mdprcVec3{0, bodyY1, -d * 0.5}
	lidRot := -cfg.lidOpen * (math.Pi * 0.48)
	lidCY := bodyY1 + lidH*0.5
	ms.armor.addHingedBox(0, lidCY, 0, w*1.03, lidH, d*1.03, lidPivot, lidRot)
	// Red hazard lid rim trim
	ms.accent.addHingedBox(0, bodyY1+lidH*0.86, 0, w*0.92, lidH*0.26, d*0.92, lidPivot, lidRot)

	// Interior tactical supply trays visible when lid is open
	if cfg.lidOpen > 0.02 {
		ms.dark.addBox(0, bodyY1-bodyH*0.04, 0, w*0.88, bodyH*0.08, d*0.88)
		ms.pallet.addBox(-w*0.20, bodyY1+bodyH*0.03, 0, w*0.36, bodyH*0.10, d*0.74)
		ms.accent.addBox(w*0.22, bodyY1+bodyH*0.04, 0, w*0.34, bodyH*0.12, d*0.70)
	}

	// 5. Ratchet Tie-Down Straps (Dark Webbing + Steel Ratchet Buckles)
	strapW := minDim * 0.055
	strapT := minDim * 0.016
	for _, sx := range []float64{-1, 1} {
		xPos := sx * w * 0.27
		// Front & rear vertical webbing runs anchored to pallet
		ms.dark.addBox(xPos, palletH+bodyH*0.5, d*0.5+cageT*0.75, strapW, bodyH+palletH*0.4, strapT)
		ms.dark.addBox(xPos, palletH+bodyH*0.5, -d*0.5-cageT*0.75, strapW, bodyH+palletH*0.4, strapT)
		// Top webbing strap across lid (moves with lid)
		ms.dark.addHingedBox(xPos, bodyY1+lidH+strapT*0.55, 0, strapW, strapT, d*1.06, lidPivot, lidRot)
		// Steel ratchet tensioner buckle on front face
		ms.steel.addBox(xPos, crateY0+bodyH*0.34, d*0.5+cageT*0.95, strapW*1.35, bodyH*0.14, strapT*2.2)
		ms.accent.addBox(xPos, crateY0+bodyH*0.34, d*0.5+cageT*1.12, strapW*0.75, bodyH*0.05, strapT*1.0)
	}

	// 6. Top D-Ring Parachute Harness (-harness)
	if cfg.harness {
		topY := bodyY1 + lidH
		apex := mdprcVec3{0, topY + minDim*0.26, 0}
		if cfg.lidOpen > 0.02 {
			apex = mdprcRotateAroundX(apex, lidPivot, lidRot)
		}
		// 4 corner D-rings & rigging lines to central swivel shackle
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				anchor := mdprcVec3{sx * w * 0.44, topY + minDim*0.01, sz * d * 0.44}
				if cfg.lidOpen > 0.02 {
					anchor = mdprcRotateAroundX(anchor, lidPivot, lidRot)
				}
				// D-ring lug
				ms.steel.addTorusRing(anchor, mdprcVec3{1, 0, 0}, minDim*0.032, minDim*0.009, 10, 6)
				// Webbing riser strap from D-ring to central apex
				ms.dark.addBeam(anchor, apex, minDim*0.024, minDim*0.010)
			}
		}
		// Central swivel shackle ring & packed chute riser block
		ms.steel.addTorusRing(apex, mdprcVec3{0, 0, 1}, minDim*0.048, minDim*0.014, 14, 6)
		ms.dark.addHingedBox(0, topY+minDim*0.035, 0, w*0.24, minDim*0.065, d*0.22, lidPivot, lidRot)
	}

	// 7. Smoke Flare Canister & Tactical Locator Strobe (-beacon)
	if cfg.beacon {
		topY := bodyY1 + lidH
		// Mounted smoke flare canister on front-right top corner of lid
		flareBase := mdprcVec3{w * 0.34, topY, d * 0.28}
		flareTop := mdprcVec3{w * 0.34, topY + minDim*0.18, d * 0.28}
		if cfg.lidOpen > 0.02 {
			flareBase = mdprcRotateAroundX(flareBase, lidPivot, lidRot)
			flareTop = mdprcRotateAroundX(flareTop, lidPivot, lidRot)
		}
		ms.accent.addCylinder(flareBase, flareTop, minDim*0.042, minDim*0.040, 12)
		// Glowing flare ignition vent ring
		flareCap := mdprcAdd(flareTop, mdprcScaleVec(mdprcUnit(mdprcSub(flareTop, flareBase)), minDim*0.026))
		ms.emissiveBeacon.addCylinder(flareTop, flareCap, minDim*0.036, minDim*0.028, 12)

		// Front status beacon puck
		ms.dark.addBox(-w*0.28, crateY0+bodyH*0.86, d*0.5+minDim*0.022, minDim*0.09, minDim*0.055, minDim*0.028)
		ms.emissiveStatus.addBox(-w*0.28, crateY0+bodyH*0.86, d*0.5+minDim*0.038, minDim*0.055, minDim*0.024, minDim*0.012)
	}
}

// mdprcBuildMedical builds an emergency relief colony medical drop container.
func mdprcBuildMedical(ms *mdprcMeshSet, cfg mdprcConfig, rng *mdprcRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	minDim := math.Min(w, d)

	footH := h * 0.08
	lowerY0 := footH
	lowerH := h * 0.54
	seamY := lowerY0 + lowerH
	lidH := h * 0.38

	// 1. Shock-Absorbing Rubberized Feet & Skid Rails (grounded at y = 0)
	for _, sx := range []float64{-1, 1} {
		// Twin shock rails running along Z
		ms.dark.addBox(sx*w*0.36, footH*0.5, 0, w*0.14, footH, d*0.92)
		for _, sz := range []float64{-1, 1} {
			// Corner shock bumper pads
			ms.dark.addBox(sx*w*0.44, footH*0.55, sz*d*0.44, minDim*0.14, footH*1.1, minDim*0.14)
		}
	}

	// 2. White Armored Lower Clamshell Tub
	chamfer := minDim * 0.09
	ms.armor.addChamferedPrism(0, lowerY0, 0, w, d, seamY, chamfer)

	// Rubber weather-seal gasket band at clamshell seam
	ms.dark.addChamferedPrism(0, seamY-minDim*0.018, 0, w*1.015, d*1.015, seamY+minDim*0.018, chamfer*1.02)

	// Red emergency accent bumper trim along lower edge
	ms.accent.addChamferedPrism(0, lowerY0+lowerH*0.06, 0, w*1.018, d*1.018, lowerY0+lowerH*0.15, chamfer*1.03)

	// 3. Hinged Upper Clamshell Lid (rotates open around -Z hinge edge)
	lidPivot := mdprcVec3{0, seamY, -d * 0.5}
	lidRot := -cfg.lidOpen * (math.Pi * 0.46)
	lidCY := seamY + lidH*0.5
	ms.armor.addHingedBox(0, lidCY, 0, w*0.98, lidH, d*0.98, lidPivot, lidRot)
	// Crown bumper ridge on top of clamshell lid
	ms.armor.addHingedBox(0, seamY+lidH+minDim*0.018, 0, w*0.78, minDim*0.036, d*0.78, lidPivot, lidRot)

	// Rear heavy-duty hinge barrels along -Z
	for _, hx := range []float64{-w * 0.30, 0, w * 0.30} {
		ms.steel.addCylinder(
			mdprcVec3{hx - minDim*0.04, seamY, -d*0.5 - minDim*0.015},
			mdprcVec3{hx + minDim*0.04, seamY, -d*0.5 - minDim*0.015},
			minDim*0.026, minDim*0.026, 10,
		)
	}

	// Twin front compression latches (+Z)
	for _, sx := range []float64{-1, 1} {
		lx := sx * w * 0.28
		// Lower catch plate
		ms.steel.addBox(lx, seamY-minDim*0.045, d*0.5+minDim*0.016, minDim*0.075, minDim*0.075, minDim*0.030)
		// Upper hinged latch lever
		ms.steel.addHingedBox(lx, seamY+minDim*0.045, d*0.5+minDim*0.020, minDim*0.065, minDim*0.090, minDim*0.032, lidPivot, lidRot)
		ms.accent.addHingedBox(lx, seamY+minDim*0.065, d*0.5+minDim*0.038, minDim*0.045, minDim*0.030, minDim*0.012, lidPivot, lidRot)
	}

	// Interior medical trays visible when clamshell lid is open
	if cfg.lidOpen > 0.02 {
		ms.pallet.addBox(0, seamY-minDim*0.02, 0, w*0.86, minDim*0.04, d*0.84)
		// Sterile medkit modules
		ms.armor.addBox(-w*0.22, seamY+minDim*0.045, 0, w*0.34, minDim*0.10, d*0.64)
		ms.accent.addBox(-w*0.22, seamY+minDim*0.098, 0, w*0.12, minDim*0.012, minDim*0.036)
		ms.accent.addBox(-w*0.22, seamY+minDim*0.098, 0, minDim*0.036, minDim*0.012, w*0.12)
		// Cryo-vial rack
		for vi := -1; vi <= 1; vi++ {
			vz := float64(vi) * d * 0.20
			ms.emissiveStatus.addCylinder(
				mdprcVec3{w * 0.22, seamY, vz},
				mdprcVec3{w * 0.22, seamY + minDim*0.11, vz},
				minDim*0.032, minDim*0.032, 8,
			)
		}
	}

	// 4. Raised 3D Red Cross Emblems (Front, Back, Left, Right, and Top Lid)
	crossArm := minDim * 0.24
	crossThick := crossArm * 0.34
	crossDepth := minDim * 0.018
	frontCrossY := lowerY0 + lowerH*0.56

	// Front & back (+Z / -Z)
	for _, sz := range []float64{1, -1} {
		cz := sz * (d*0.5 + crossDepth*0.5)
		ms.accent.addBox(0, frontCrossY, cz, crossArm, crossThick, crossDepth)
		ms.accent.addBox(0, frontCrossY, cz, crossThick, crossArm, crossDepth)
	}
	// Top lid cross (hinged with lid)
	topCrossY := seamY + lidH + minDim*0.036 + crossDepth*0.5
	ms.accent.addHingedBox(0, topCrossY, 0, crossArm*1.25, crossDepth, crossThick*1.25, lidPivot, lidRot)
	ms.accent.addHingedBox(0, topCrossY, 0, crossThick*1.25, crossDepth, crossArm*1.25, lidPivot, lidRot)

	// 5. Heavy-Duty Tubular Carrying Handles on Left & Right Sides (-X / +X)
	handleW := d * 0.34
	handleOff := minDim * 0.055
	handleR := minDim * 0.016
	handleY := lowerY0 + lowerH*0.66
	for _, sx := range []float64{-1, 1} {
		hx0 := sx * (w * 0.5)
		hx1 := sx * (w*0.5 + handleOff)
		// Twin standoff brackets
		for _, sz := range []float64{-1, 1} {
			hz := sz * handleW * 0.5
			ms.steel.addBeam(mdprcVec3{hx0, handleY, hz}, mdprcVec3{hx1, handleY, hz}, handleR*1.4, handleR*1.4)
		}
		// Steel grip bar + dark rubberized sleeve
		ms.steel.addCylinder(mdprcVec3{hx1, handleY, -handleW * 0.5}, mdprcVec3{hx1, handleY, handleW * 0.5}, handleR, handleR, 10)
		ms.dark.addCylinder(mdprcVec3{hx1, handleY, -handleW * 0.32}, mdprcVec3{hx1, handleY, handleW * 0.32}, handleR*1.32, handleR*1.32, 10)
	}

	// 6. Side-Mounted Ruggedized Battery Pack & Emissive Charge Status LEDs (+X side)
	batW := minDim * 0.11
	batH := lowerH * 0.44
	batD := d * 0.38
	batX := w*0.5 + batW*0.45
	batY := lowerY0 + lowerH*0.30
	batZ := rng.rangeF(-0.04, 0.04) * d
	ms.dark.addBox(batX, batY, batZ, batW, batH, batD)
	ms.steel.addBox(batX+batW*0.42, batY, batZ, batW*0.24, batH*0.78, batD*0.82)
	// 3 Emissive green/cyan battery charge bars
	for i := 0; i < 3; i++ {
		lz := batZ - batD*0.24 + float64(i)*batD*0.24
		ms.emissiveStatus.addBox(batX+batW*0.56, batY+batH*0.18, lz, minDim*0.012, batH*0.18, batD*0.12)
	}

	// 7. Forged Overhead Hoist / Drop Shroud Lugs (-harness)
	if cfg.harness {
		lugY := seamY + lidH + minDim*0.015
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				p := mdprcVec3{sx * w * 0.42, lugY, sz * d * 0.42}
				if cfg.lidOpen > 0.02 {
					p = mdprcRotateAroundX(p, lidPivot, lidRot)
				}
				ms.steel.addTorusRing(p, mdprcVec3{0, 0, 1}, minDim*0.036, minDim*0.010, 12, 6)
			}
		}
		// Crossed webbing stabilization straps over lid
		ms.dark.addHingedBox(0, seamY+lidH+minDim*0.042, 0, w*0.96, minDim*0.012, minDim*0.048, lidPivot, lidRot)
		ms.dark.addHingedBox(0, seamY+lidH+minDim*0.042, 0, minDim*0.048, minDim*0.012, d*0.96, lidPivot, lidRot)
	}

	// 8. Telescoping Emergency Beacon Mast (-beacon)
	if cfg.beacon {
		mastX := w*0.5 + minDim*0.045
		mastZ := -d * 0.36
		mastY0 := lowerY0 + lowerH*0.25
		mastY1 := seamY + lidH + h*0.30
		// Mounting clamp to lower hull
		ms.dark.addBox(w*0.5+minDim*0.02, mastY0+minDim*0.04, mastZ, minDim*0.06, minDim*0.08, minDim*0.07)
		// Lower & upper telescoping steel mast tubes
		midY := (mastY0 + mastY1) * 0.55
		ms.steel.addCylinder(mdprcVec3{mastX, mastY0, mastZ}, mdprcVec3{mastX, midY, mastZ}, minDim*0.024, minDim*0.022, 10)
		ms.steel.addCylinder(mdprcVec3{mastX, midY, mastZ}, mdprcVec3{mastX, mastY1, mastZ}, minDim*0.016, minDim*0.015, 10)
		// Emergency strobe dome & protective collar
		domeR := minDim * 0.042
		ms.dark.addCylinder(mdprcVec3{mastX, mastY1, mastZ}, mdprcVec3{mastX, mastY1 + domeR*0.6, mastZ}, domeR*1.1, domeR, 12)
		ms.emissiveBeacon.addCylinder(mdprcVec3{mastX, mastY1 + domeR*0.6, mastZ}, mdprcVec3{mastX, mastY1 + domeR*2.1, mastZ}, domeR*0.90, domeR*0.65, 12)
		ms.steel.addTorusRing(mdprcVec3{mastX, mastY1 + domeR*1.35, mastZ}, mdprcVec3{0, 1, 0}, domeR*1.12, minDim*0.008, 12, 6)
	}
}

func mdprcBuild(opts mdprcOptions) (*scenemodel.Built, mdprcReport, error) {
	cfg, err := mdprcResolveConfig(opts)
	if err != nil {
		return nil, mdprcReport{}, err
	}

	rng := mdprcNewRNG(cfg.seed)
	ms := mdprcNewMeshSet()
	pal := mdprcPaletteForStyle(cfg.style, rng)

	switch cfg.style {
	case "orbital":
		mdprcBuildOrbital(ms, cfg, rng)
	case "airdrop":
		mdprcBuildAirdrop(ms, cfg, rng)
	case "medical":
		mdprcBuildMedical(ms, cfg, rng)
	}

	type matDef struct {
		sub      *mdprcSubmesh
		mat      scenemodel.Material
		emissive bool
	}
	matDefs := []matDef{
		{
			sub: ms.armor,
			mat: scenemodel.Material{
				Name:      "dropcrate_armor",
				BaseColor: pal.armorColor,
				Roughness: pal.armorRough,
				Metallic:  pal.armorMetal,
			},
		},
		{
			sub: ms.accent,
			mat: scenemodel.Material{
				Name:      "dropcrate_accent",
				BaseColor: pal.accentColor,
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: ms.steel,
			mat: scenemodel.Material{
				Name:      "dropcrate_steel",
				BaseColor: pal.steelColor,
				Roughness: pal.steelRough,
				Metallic:  pal.steelMetal,
			},
		},
		{
			sub: ms.dark,
			mat: scenemodel.Material{
				Name:      "dropcrate_dark",
				BaseColor: pal.darkColor,
				Roughness: pal.darkRough,
				Metallic:  pal.darkMetal,
			},
		},
		{
			sub: ms.pallet,
			mat: scenemodel.Material{
				Name:      "dropcrate_pallet",
				BaseColor: pal.palletColor,
				Roughness: pal.palletRough,
				Metallic:  pal.palletMetal,
			},
		},
		{
			sub: ms.emissiveBeacon,
			mat: scenemodel.Material{
				Name:      "dropcrate_beacon_emissive",
				BaseColor: pal.beaconBase,
				Emissive:  pal.beaconEmissive,
				Roughness: 0.22,
				Metallic:  0.05,
			},
			emissive: true,
		},
		{
			sub: ms.emissiveStatus,
			mat: scenemodel.Material{
				Name:      "dropcrate_status_emissive",
				BaseColor: pal.statusBase,
				Emissive:  pal.statusEmissive,
				Roughness: 0.24,
				Metallic:  0.05,
			},
			emissive: true,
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
	node := scene3d.NewNode("dropcrate")
	if err := root.AddChild(node); err != nil {
		return nil, mdprcReport{}, fmt.Errorf("gen mesh supplydrop: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dropcrate": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dropcrate",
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

	rep := mdprcReport{
		Style:       cfg.style,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		LidOpen:     cfg.lidOpen,
		Beacon:      cfg.beacon,
		Harness:     cfg.harness,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mdprcCleanVec3(bMin),
		BoundsMax:   mdprcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdprcCleanVec3(v [3]float64) [3]float64 {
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

func mdprcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mdprc-*.tmp")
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

func mdprcWriteGLB(outPath string, opts mdprcOptions) (mdprcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdprcReport{}, errors.New("gen mesh supplydrop: output path is required")
	}

	built, rep, err := mdprcBuild(opts)
	if err != nil {
		return mdprcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdprcReport{}, fmt.Errorf("gen mesh supplydrop: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdprcReport{}, fmt.Errorf("gen mesh supplydrop: mkdir: %w", err)
	}
	if err := mdprcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdprcReport{}, fmt.Errorf("gen mesh supplydrop: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
