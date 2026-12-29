package meshn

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

var MeshnetshedCommand = &clikit.Command{
	Name:    "meshnetshed",
	Summary: "Generate procedural coastal fisherman's net shed, wharf gear shack, and stilt drying hut GLBs (english, shack, stilt)",
	Define:  mnshDefine,
}

const (
	mnshDefaultStyle = "english"
	mnshDefaultNets  = true
	mnshDefaultProps = true
	mnshDefaultLamp  = true
	mnshDefaultSeed  = int64(1)
)

type mnshOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Nets   bool
	Props  bool
	Lamp   bool
	Seed   int64
}

type mnshReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Nets      bool       `json:"nets"`
	Props     bool       `json:"props"`
	Lamp      bool       `json:"lamp"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	MinY      float64    `json:"minY"`
	MaxY      float64    `json:"maxY"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mnshResult struct {
	clikit.Result
	mnshReport
}

func mnshDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		nets    bool
		props   bool
		lamp    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mnshDefaultStyle, "net shed `style`: english, shack, or stilt")
	fs.Float64Var(&width, "width", 0, "footprint `width` in meters (0 uses style default; 1.5..12)")
	fs.Float64Var(&depth, "depth", 0, "footprint `depth` in meters (0 uses style default; 1.5..16)")
	fs.Float64Var(&height, "height", 0, "overall building `height` in meters (0 uses style default; 2.0..12)")
	fs.BoolVar(&nets, "nets", mnshDefaultNets, "include draped or hanging fishing nets with floats")
	fs.BoolVar(&props, "props", mnshDefaultProps, "include coastal gear props (fish boxes, oars, coiled rope, buoys, workbench, ladder)")
	fs.BoolVar(&lamp, "lamp", mnshDefaultLamp, "include warm emissive harbor lantern or porch bulb")
	fs.Int64Var(&seed, "seed", mnshDefaultSeed, "deterministic PRNG `seed` for siding, net, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh netshed takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh netshed needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mnshValidStyle(style) {
			return clikit.Usagef("-style must be english, shack, or stilt, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 1.5 || width > 12.0)) {
			return clikit.Usagef("-width must be 0 or in [1.5, 12], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < 1.5 || depth > 16.0)) {
			return clikit.Usagef("-depth must be 0 or in [1.5, 16], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 2.0 || height > 12.0)) {
			return clikit.Usagef("-height must be 0 or in [2.0, 12], got %v", height)
		}

		opts := mnshOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Nets:   nets,
			Props:  props,
			Lamp:   lamp,
			Seed:   seed,
		}

		rep, err := mnshWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mnshResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshnetshed"},
			mnshReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, dims=%.2fx%.2fx%.2fm, nets=%t, props=%t, lamp=%t, mats=%d, verts=%d, tris=%d, y=[%.3g..%.3g])\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Nets, rep.Props, rep.Lamp,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mnshValidStyle(s string) bool {
	switch s {
	case "english", "shack", "stilt":
		return true
	default:
		return false
	}
}

func mnshResolveDims(opts mnshOptions) (w, d, h float64) {
	switch opts.Style {
	case "shack":
		w, d, h = 4.2, 4.8, 3.9
	case "stilt":
		w, d, h = 3.8, 4.2, 5.4
	default: // english (Hastings-style tall narrow net loft shed)
		w, d, h = 2.9, 4.6, 6.8
	}
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}
	return w, d, h
}

// mnshRNG is a deterministic xorshift64* PRNG.
type mnshRNG struct {
	state uint64
}

func mnshNewRNG(seed int64) *mnshRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mnshRNG{state: s}
}

func (r *mnshRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mnshRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mnshRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mnshSubmesh accumulates triangle geometry for a single material slot.
type mnshSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mnshVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mnshVec2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mnshAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mnshSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mnshScale(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mnshCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mnshLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mnshNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mnshLen(v)
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (m *mnshSubmesh) addTri(p0, p1, p2, n math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mnshSubmesh) addTriAuto(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	n := mnshNormalize(mnshCross(mnshSub(p1, p0), mnshSub(p2, p0)))
	m.addTri(p0, p1, p2, n, uv0, uv1, uv2)
}

func (m *mnshSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2, uv3)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mnshSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n := mnshNormalize(mnshCross(mnshSub(p1, p0), mnshSub(p2, p0)))
	m.addQuad(p0, p1, p2, p3, n, uv0, uv1, uv2, uv3)
}

// mnshAddBox adds an axis-aligned box spanning [x0..x1], [y0..y1], [z0..z1] with UV tiling.
func mnshAddBox(m *mnshSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	p000 := mnshVec3(x0, y0, z0)
	p100 := mnshVec3(x1, y0, z0)
	p110 := mnshVec3(x1, y1, z0)
	p010 := mnshVec3(x0, y1, z0)
	p001 := mnshVec3(x0, y0, z1)
	p101 := mnshVec3(x1, y0, z1)
	p111 := mnshVec3(x1, y1, z1)
	p011 := mnshVec3(x0, y1, z1)

	// +Z front
	m.addQuad(p001, p101, p111, p011, mnshVec3(0, 0, 1),
		mnshVec2(0, 0), mnshVec2(dx, 0), mnshVec2(dx, dy), mnshVec2(0, dy))
	// -Z back
	m.addQuad(p100, p000, p010, p110, mnshVec3(0, 0, -1),
		mnshVec2(0, 0), mnshVec2(dx, 0), mnshVec2(dx, dy), mnshVec2(0, dy))
	// +X right
	m.addQuad(p101, p100, p110, p111, mnshVec3(1, 0, 0),
		mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, dy), mnshVec2(0, dy))
	// -X left
	m.addQuad(p000, p001, p011, p010, mnshVec3(-1, 0, 0),
		mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, dy), mnshVec2(0, dy))
	// +Y top
	m.addQuad(p011, p111, p110, p010, mnshVec3(0, 1, 0),
		mnshVec2(0, 0), mnshVec2(dx, 0), mnshVec2(dx, dz), mnshVec2(0, dz))
	// -Y bottom
	m.addQuad(p000, p100, p101, p001, mnshVec3(0, -1, 0),
		mnshVec2(0, 0), mnshVec2(dx, 0), mnshVec2(dx, dz), mnshVec2(0, dz))
}

// mnshAddRotBox adds a box centered at c with size (sx, sy, sz) rotated by Euler angles (rx, ry, rz) in radians (Z then X then Y).
func mnshAddRotBox(m *mnshSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-6 || sy < 1e-6 || sz < 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	xform := func(x, y, z float64) math3d.Vec3 {
		// Z rotation
		x1 := x*crz - y*srz
		y1 := x*srz + y*crz
		z1 := z
		// X rotation
		x2 := x1
		y2 := y1*crx - z1*srx
		z2 := y1*srx + z1*crx
		// Y rotation
		x3 := x2*cry + z2*sry
		y3 := y2
		z3 := -x2*sry + z2*cry
		return mnshVec3(cx+x3, cy+y3, cz+z3)
	}

	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	m.addQuadAuto(p001, p101, p111, p011, mnshVec2(0, 0), mnshVec2(sx, 0), mnshVec2(sx, sy), mnshVec2(0, sy))
	m.addQuadAuto(p100, p000, p010, p110, mnshVec2(0, 0), mnshVec2(sx, 0), mnshVec2(sx, sy), mnshVec2(0, sy))
	m.addQuadAuto(p101, p100, p110, p111, mnshVec2(0, 0), mnshVec2(sz, 0), mnshVec2(sz, sy), mnshVec2(0, sy))
	m.addQuadAuto(p000, p001, p011, p010, mnshVec2(0, 0), mnshVec2(sz, 0), mnshVec2(sz, sy), mnshVec2(0, sy))
	m.addQuadAuto(p011, p111, p110, p010, mnshVec2(0, 0), mnshVec2(sx, 0), mnshVec2(sx, sz), mnshVec2(0, sz))
	m.addQuadAuto(p000, p100, p101, p001, mnshVec2(0, 0), mnshVec2(sx, 0), mnshVec2(sx, sz), mnshVec2(0, sz))
}

// mnshAddCylinder adds a tapered cylinder/frustum between p0 and p1 with radii r0, r1.
func mnshAddCylinder(m *mnshSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 5 {
		segs = 5
	}
	axis := mnshSub(p1, p0)
	length := mnshLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mnshScale(axis, 1.0/length)
	ref := mnshVec3(0, 1, 0)
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = mnshVec3(1, 0, 0)
	}
	uAxis := mnshNormalize(mnshCross(ref, dir))
	vAxis := mnshNormalize(mnshCross(dir, uAxis))

	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	norms := make([]math3d.Vec3, segs)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mnshAdd(mnshScale(uAxis, ca), mnshScale(vAxis, sa))
		ring0[i] = mnshAdd(p0, mnshScale(radDir, r0))
		ring1[i] = mnshAdd(p1, mnshScale(radDir, r1))
		norms[i] = mnshNormalize(mnshAdd(radDir, mnshScale(dir, slope)))
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		base := uint32(len(m.positions))
		m.positions = append(m.positions, ring0[i], ring0[ni], ring1[ni], ring1[i])
		m.normals = append(m.normals, norms[i], norms[ni], norms[ni], norms[i])
		m.uvs = append(m.uvs, mnshVec2(u0, 0), mnshVec2(u1, 0), mnshVec2(u1, length), mnshVec2(u0, length))
		m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mnshScale(dir, -1)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(p0, ring0[ni], ring0[i], n0, mnshVec2(0.5, 0.5), mnshVec2(1, 0.5), mnshVec2(0.5, 1))
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(p1, ring1[i], ring1[ni], dir, mnshVec2(0.5, 0.5), mnshVec2(1, 0.5), mnshVec2(0.5, 1))
		}
	}
}

// mnshAddSphere adds an ellipsoid/sphere centered at (cx, cy, cz) with radii (rx, ry, rz).
func mnshAddSphere(m *mnshSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(m.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			n := mnshNormalize(mnshVec3(nx/rx, ny/ry, nz/rz))
			m.positions = append(m.positions, mnshVec3(px, py, pz))
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, mnshVec2(u, v))
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				m.indices = append(m.indices, i0, i1, i2)
			}
			if r < rings-1 {
				m.indices = append(m.indices, i1, i3, i2)
			}
		}
	}
}

// mnshAddTorusY adds a horizontal torus lying in the XZ plane centered at (cx, cy, cz).
func mnshAddTorusY(m *mnshSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			n := mnshNormalize(mnshVec3(cp*ct, sp, cp*st))
			m.positions = append(m.positions, mnshVec3(px, py, pz))
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, mnshVec2(u*4.0, v))
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + stride
			i2 := i1 + 1
			i3 := i0 + 1
			m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
		}
	}
}

// mnshAddGablePrism adds a triangular gable wall prism spanning z0..z1 with base x0..x1 at yBase and apex at (xMid, yApex).
func mnshAddGablePrism(m *mnshSubmesh, x0, x1, yBase, yApex, z0, z1 float64) {
	xm := 0.5 * (x0 + x1)
	w := x1 - x0
	h := yApex - yBase
	// Front (+Z) triangle
	m.addTri(
		mnshVec3(x0, yBase, z1), mnshVec3(x1, yBase, z1), mnshVec3(xm, yApex, z1),
		mnshVec3(0, 0, 1),
		mnshVec2(0, 0), mnshVec2(w, 0), mnshVec2(w*0.5, h),
	)
	// Back (-Z) triangle
	m.addTri(
		mnshVec3(x1, yBase, z0), mnshVec3(x0, yBase, z0), mnshVec3(xm, yApex, z0),
		mnshVec3(0, 0, -1),
		mnshVec2(0, 0), mnshVec2(w, 0), mnshVec2(w*0.5, h),
	)
	// Left slope
	m.addQuadAuto(
		mnshVec3(x0, yBase, z0), mnshVec3(x0, yBase, z1),
		mnshVec3(xm, yApex, z1), mnshVec3(xm, yApex, z0),
		mnshVec2(0, 0), mnshVec2(z1-z0, 0), mnshVec2(z1-z0, h), mnshVec2(0, h),
	)
	// Right slope
	m.addQuadAuto(
		mnshVec3(x1, yBase, z1), mnshVec3(x1, yBase, z0),
		mnshVec3(xm, yApex, z0), mnshVec3(xm, yApex, z1),
		mnshVec2(0, 0), mnshVec2(z1-z0, 0), mnshVec2(z1-z0, h), mnshVec2(0, h),
	)
}

// mnshAddRoofSlope adds a thick sloped roof panel running along Z from z0..z1, sloping from (xLo, yLo) to (xHi, yHi).
func mnshAddRoofSlope(m *mnshSubmesh, xLo, yLo, xHi, yHi, z0, z1, thick float64) {
	// Slope vector in XY plane
	dx := xHi - xLo
	dy := yHi - yLo
	sl := math.Hypot(dx, dy)
	if sl < 1e-6 {
		return
	}
	// Upward normal in XY plane
	nx := -dy / sl
	ny := dx / sl
	if ny < 0 {
		nx, ny = -nx, -ny
	}
	ox, oy := nx*thick, ny*thick

	// Bottom corners
	b00 := mnshVec3(xLo, yLo, z0)
	b01 := mnshVec3(xLo, yLo, z1)
	b11 := mnshVec3(xHi, yHi, z1)
	b10 := mnshVec3(xHi, yHi, z0)
	// Top corners
	t00 := mnshVec3(xLo+ox, yLo+oy, z0)
	t01 := mnshVec3(xLo+ox, yLo+oy, z1)
	t11 := mnshVec3(xHi+ox, yHi+oy, z1)
	t10 := mnshVec3(xHi+ox, yHi+oy, z0)

	dz := z1 - z0
	// Ensure outward winding based on xHi vs xLo
	if xHi > xLo {
		// Left roof slope (xLo < xHi)
		m.addQuadAuto(t00, t01, t11, t10, mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, sl), mnshVec2(0, sl))
		m.addQuadAuto(b01, b00, b10, b11, mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, sl), mnshVec2(0, sl))
		// Front (+Z) verge
		m.addQuadAuto(b01, b11, t11, t01, mnshVec2(0, 0), mnshVec2(sl, 0), mnshVec2(sl, thick), mnshVec2(0, thick))
		// Back (-Z) verge
		m.addQuadAuto(b10, b00, t00, t10, mnshVec2(0, 0), mnshVec2(sl, 0), mnshVec2(sl, thick), mnshVec2(0, thick))
		// Lower eave edge
		m.addQuadAuto(b00, b01, t01, t00, mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, thick), mnshVec2(0, thick))
		// Upper ridge edge
		m.addQuadAuto(b11, b10, t10, t11, mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, thick), mnshVec2(0, thick))
	} else {
		// Right roof slope (xLo > xHi)
		m.addQuadAuto(t01, t00, t10, t11, mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, sl), mnshVec2(0, sl))
		m.addQuadAuto(b00, b01, b11, b10, mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, sl), mnshVec2(0, sl))
		// Front (+Z) verge
		m.addQuadAuto(b11, b01, t01, t11, mnshVec2(0, 0), mnshVec2(sl, 0), mnshVec2(sl, thick), mnshVec2(0, thick))
		// Back (-Z) verge
		m.addQuadAuto(b00, b10, t10, t00, mnshVec2(0, 0), mnshVec2(sl, 0), mnshVec2(sl, thick), mnshVec2(0, thick))
		// Lower eave edge
		m.addQuadAuto(b01, b00, t00, t01, mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, thick), mnshVec2(0, thick))
		// Upper ridge edge
		m.addQuadAuto(b10, b11, t11, t10, mnshVec2(0, 0), mnshVec2(dz, 0), mnshVec2(dz, thick), mnshVec2(0, thick))
	}
}

// mnshGroups holds the multi-material submesh buckets for a net shed.
type mnshGroups struct {
	cladding   *mnshSubmesh
	timber     *mnshSubmesh
	roof       *mnshSubmesh
	stone      *mnshSubmesh
	iron       *mnshSubmesh
	netting    *mnshSubmesh
	rope       *mnshSubmesh
	buoyRed    *mnshSubmesh
	buoyAccent *mnshSubmesh
	crates     *mnshSubmesh
	lamp       *mnshSubmesh
}

func mnshNewGroups() *mnshGroups {
	return &mnshGroups{
		cladding:   &mnshSubmesh{},
		timber:     &mnshSubmesh{},
		roof:       &mnshSubmesh{},
		stone:      &mnshSubmesh{},
		iron:       &mnshSubmesh{},
		netting:    &mnshSubmesh{},
		rope:       &mnshSubmesh{},
		buoyRed:    &mnshSubmesh{},
		buoyAccent: &mnshSubmesh{},
		crates:     &mnshSubmesh{},
		lamp:       &mnshSubmesh{},
	}
}

func mnshHexToLinear(hex string) [3]float32 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float32{0.5, 0.5, 0.5}
	}
	hexVal := func(b byte) int {
		switch {
		case b >= '0' && b <= '9':
			return int(b - '0')
		case b >= 'a' && b <= 'f':
			return int(b-'a') + 10
		case b >= 'A' && b <= 'F':
			return int(b-'A') + 10
		default:
			return 0
		}
	}
	toLin := func(hi, lo byte) float32 {
		v := float64(hexVal(hi)*16+hexVal(lo)) / 255.0
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return [3]float32{toLin(s[0], s[1]), toLin(s[2], s[3]), toLin(s[4], s[5])}
}

func mnshColor(hex string) math3d.Vec4 {
	c := mnshHexToLinear(hex)
	return math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1}
}

type mnshPalette struct {
	cladding   scenemodel.Material
	timber     scenemodel.Material
	roof       scenemodel.Material
	stone      scenemodel.Material
	iron       scenemodel.Material
	netting    scenemodel.Material
	rope       scenemodel.Material
	buoyRed    scenemodel.Material
	buoyAccent scenemodel.Material
	crates     scenemodel.Material
	lamp       scenemodel.Material
}

func mnshBuildPalette(style string) mnshPalette {
	var (
		cladHex       = "#1D1E21"
		cladRough     = float32(0.62)
		cladMetal     = float32(0.03)
		timberHex     = "#33261C"
		roofHex       = "#383F48"
		roofRough     = float32(0.64)
		roofMetal     = float32(0.06)
		stoneHex      = "#6C6D6B"
		ironHex       = "#2F3338"
		netHex        = "#524A3B"
		ropeHex       = "#B5996A"
		buoyRedHex    = "#B9362A"
		buoyAccHex    = "#4D8F82"
		buoyAccRough  = float32(0.28)
		cratesHex     = "#A6895E"
		lampHex       = "#FFCA6A"
		lampEmissMult = float32(1.35)
	)

	switch style {
	case "shack":
		cladHex = "#7F766A" // salt-bleached cedar shingles
		cladRough = 0.88
		cladMetal = 0.0
		timberHex = "#5E4D3C"
		roofHex = "#667078" // weathered corrugated galvanized metal
		roofRough = 0.48
		roofMetal = 0.68
		stoneHex = "#74736E"
		netHex = "#6A614E"
		buoyAccHex = "#D9CEB8" // painted cream/cork lobster buoys
		buoyAccRough = 0.62
		cratesHex = "#9E835C"
	case "stilt":
		cladHex = "#9B7D4E" // split bamboo and coastal timber
		cladRough = 0.80
		cladMetal = 0.0
		timberHex = "#4F3A26" // mangrove/teak pilings
		roofHex = "#8B7344"   // layered palm thatch
		roofRough = 0.94
		roofMetal = 0.0
		netHex = "#746B53"
		buoyAccHex = "#D4B886" // cork floats
		buoyAccRough = 0.78
		cratesHex = "#B08F5A"
	}

	lampCol := mnshColor(lampHex)
	lampEmiss := math3d.Vec3{
		X: lampCol.X * lampEmissMult,
		Y: lampCol.Y * lampEmissMult,
		Z: lampCol.Z * lampEmissMult,
	}

	return mnshPalette{
		cladding: scenemodel.Material{
			Name:      "netshed_cladding",
			BaseColor: mnshColor(cladHex),
			Roughness: cladRough,
			Metallic:  cladMetal,
		},
		timber: scenemodel.Material{
			Name:      "netshed_timber",
			BaseColor: mnshColor(timberHex),
			Roughness: 0.82,
			Metallic:  0.0,
		},
		roof: scenemodel.Material{
			Name:      "netshed_roof",
			BaseColor: mnshColor(roofHex),
			Roughness: roofRough,
			Metallic:  roofMetal,
		},
		stone: scenemodel.Material{
			Name:      "netshed_stone",
			BaseColor: mnshColor(stoneHex),
			Roughness: 0.92,
			Metallic:  0.0,
		},
		iron: scenemodel.Material{
			Name:      "netshed_iron",
			BaseColor: mnshColor(ironHex),
			Roughness: 0.44,
			Metallic:  0.84,
		},
		netting: scenemodel.Material{
			Name:      "netshed_netting",
			BaseColor: mnshColor(netHex),
			Roughness: 0.94,
			Metallic:  0.0,
		},
		rope: scenemodel.Material{
			Name:      "netshed_rope",
			BaseColor: mnshColor(ropeHex),
			Roughness: 0.92,
			Metallic:  0.0,
		},
		buoyRed: scenemodel.Material{
			Name:      "netshed_buoy_red",
			BaseColor: mnshColor(buoyRedHex),
			Roughness: 0.46,
			Metallic:  0.02,
		},
		buoyAccent: scenemodel.Material{
			Name:      "netshed_buoy_accent",
			BaseColor: mnshColor(buoyAccHex),
			Roughness: buoyAccRough,
			Metallic:  0.02,
		},
		crates: scenemodel.Material{
			Name:      "netshed_crates",
			BaseColor: mnshColor(cratesHex),
			Roughness: 0.82,
			Metallic:  0.0,
		},
		lamp: scenemodel.Material{
			Name:      "netshed_lamp",
			BaseColor: lampCol,
			Emissive:  lampEmiss,
			Roughness: 0.18,
			Metallic:  0.04,
		},
	}
}

// --- Shared architectural & coastal prop builders ---

// mnshAddPlankDoor adds a framed plank door on the +Z wall face at zWall.
func mnshAddPlankDoor(g *mnshGroups, cx, y0, zWall, dw, dh float64) {
	frameT := 0.08
	frameD := 0.09
	// Outer surround frame
	mnshAddBox(g.timber, cx-dw*0.5-frameT, y0, zWall-0.02, cx-dw*0.5, y0+dh+frameT, zWall+frameD)
	mnshAddBox(g.timber, cx+dw*0.5, y0, zWall-0.02, cx+dw*0.5+frameT, y0+dh+frameT, zWall+frameD)
	mnshAddBox(g.timber, cx-dw*0.5-frameT, y0+dh, zWall-0.02, cx+dw*0.5+frameT, y0+dh+frameT, zWall+frameD+0.02)

	// Vertical planks
	nPlanks := 5
	pw := dw / float64(nPlanks)
	for i := 0; i < nPlanks; i++ {
		px0 := cx - dw*0.5 + float64(i)*pw + 0.004
		px1 := cx - dw*0.5 + float64(i+1)*pw - 0.004
		mnshAddBox(g.timber, px0, y0+0.01, zWall-0.01, px1, y0+dh-0.01, zWall+0.045)
	}
	// Horizontal ledges & diagonal brace
	mnshAddBox(g.timber, cx-dw*0.46, y0+dh*0.18, zWall+0.045, cx+dw*0.46, y0+dh*0.18+0.09, zWall+0.075)
	mnshAddBox(g.timber, cx-dw*0.46, y0+dh*0.76, zWall+0.045, cx+dw*0.46, y0+dh*0.76+0.09, zWall+0.075)

	// Iron strap hinges & latch handle
	for _, hy := range []float64{y0 + dh*0.22, y0 + dh*0.80} {
		mnshAddBox(g.iron, cx-dw*0.5-0.02, hy-0.02, zWall+0.065, cx-dw*0.12, hy+0.02, zWall+0.088)
	}
	mnshAddBox(g.iron, cx+dw*0.34, y0+dh*0.46, zWall+0.06, cx+dw*0.42, y0+dh*0.54, zWall+0.11)
}

// mnshAddSideWindow adds a framed 4-pane window on the +X or -X wall face (sideDir = +1 or -1).
func mnshAddSideWindow(g *mnshGroups, xWall, sideDir, cy, cz, ww, wh float64, withShutters bool) {
	frameT := 0.06
	out := sideDir * 0.07
	xIn := xWall - sideDir*0.02
	xOut := xWall + out
	// Frame rails
	mnshAddBox(g.timber, xIn, cy-wh*0.5-frameT, cz-ww*0.5-frameT, xOut, cy-wh*0.5, cz+ww*0.5+frameT)
	mnshAddBox(g.timber, xIn, cy+wh*0.5, cz-ww*0.5-frameT, xOut, cy+wh*0.5+frameT, cz+ww*0.5+frameT)
	mnshAddBox(g.timber, xIn, cy-wh*0.5, cz-ww*0.5-frameT, xOut, cy+wh*0.5, cz-ww*0.5)
	mnshAddBox(g.timber, xIn, cy-wh*0.5, cz+ww*0.5, xOut, cy+wh*0.5, cz+ww*0.5+frameT)
	// Sill
	mnshAddBox(g.timber, xIn, cy-wh*0.5-frameT-0.03, cz-ww*0.5-frameT-0.04, xWall+sideDir*0.11, cy-wh*0.5-frameT+0.02, cz+ww*0.5+frameT+0.04)
	// Backing dark pane & cross mullions
	mnshAddBox(g.iron, xWall-sideDir*0.01, cy-wh*0.48, cz-ww*0.48, xWall+sideDir*0.02, cy+wh*0.48, cz+ww*0.48)
	mnshAddBox(g.timber, xWall, cy-0.02, cz-ww*0.5, xWall+sideDir*0.055, cy+0.02, cz+ww*0.5)
	mnshAddBox(g.timber, xWall, cy-wh*0.5, cz-0.02, xWall+sideDir*0.055, cy+wh*0.5, cz+0.02)

	if withShutters {
		sw := ww * 0.48
		mnshAddBox(g.timber, xWall+sideDir*0.02, cy-wh*0.5, cz-ww*0.5-frameT-sw, xWall+sideDir*0.06, cy+wh*0.5, cz-ww*0.5-frameT-0.02)
		mnshAddBox(g.timber, xWall+sideDir*0.02, cy-wh*0.5, cz+ww*0.5+frameT+0.02, xWall+sideDir*0.06, cy+wh*0.5, cz+ww*0.5+frameT+sw)
	}
}

// mnshAddDrapedNetZ adds a draped fishing net along a wall facing +X or -X (xWall, sideDir = ±1),
// spanning z0..z1 with top at yTop and drooping to yTop-drop, with alternating floats along the headrope.
func mnshAddDrapedNetZ(g *mnshGroups, xWall, sideDir, yTop, drop, z0, z1 float64, swags int, rng *mnshRNG) {
	if swags < 1 {
		swags = 1
	}
	span := z1 - z0
	if span < 0.4 {
		return
	}
	swagLen := span / float64(swags)
	xNet := xWall + sideDir*0.09
	cordR := 0.014

	// Wooden mounting pegs along top
	for s := 0; s <= swags; s++ {
		zp := z0 + float64(s)*swagLen
		mnshAddCylinder(g.timber, mnshVec3(xWall, yTop, zp), mnshVec3(xWall+sideDir*0.16, yTop+0.03, zp), 0.026, 0.022, 6, true, true)
	}

	// Build each catenary swag with crossed mesh cords and floats
	for s := 0; s < swags; s++ {
		za := z0 + float64(s)*swagLen
		steps := 6
		topPts := make([]math3d.Vec3, steps+1)
		botPts := make([]math3d.Vec3, steps+1)
		midPts := make([]math3d.Vec3, steps+1)

		sagTop := 0.14 + rng.rangeFloat(0, 0.06)
		sagBot := drop + rng.rangeFloat(-0.08, 0.12)

		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			z := za + t*swagLen
			arch := 4.0 * t * (1.0 - t) // 0 at ends, 1 at center
			yt := yTop - sagTop*arch
			yb := yTop - 0.28 - sagBot*arch
			ym := 0.5*(yt+yb) - 0.04*arch
			outPush := sideDir * (0.02 + 0.06*arch)
			topPts[i] = mnshVec3(xNet+outPush*0.4, yt, z)
			midPts[i] = mnshVec3(xNet+outPush*0.8, ym, z)
			botPts[i] = mnshVec3(xNet+outPush, yb, z)
		}

		// Headrope, mid cord, footrope
		for i := 0; i < steps; i++ {
			mnshAddCylinder(g.rope, topPts[i], topPts[i+1], cordR*1.25, cordR*1.25, 5, false, false)
			mnshAddCylinder(g.netting, midPts[i], midPts[i+1], cordR*0.85, cordR*0.85, 5, false, false)
			mnshAddCylinder(g.netting, botPts[i], botPts[i+1], cordR, cordR, 5, false, false)
			// Criss-crossing diamond mesh strands
			mnshAddCylinder(g.netting, topPts[i], midPts[i+1], cordR*0.75, cordR*0.75, 5, false, false)
			mnshAddCylinder(g.netting, topPts[i+1], midPts[i], cordR*0.75, cordR*0.75, 5, false, false)
			mnshAddCylinder(g.netting, midPts[i], botPts[i+1], cordR*0.75, cordR*0.75, 5, false, false)
			mnshAddCylinder(g.netting, midPts[i+1], botPts[i], cordR*0.75, cordR*0.75, 5, false, false)
		}

		// Floats along headrope (alternating glass/cork accent & red buoys)
		for i := 1; i < steps; i += 2 {
			p := topPts[i]
			target := g.buoyAccent
			if (s+i)%3 == 0 {
				target = g.buoyRed
			}
			mnshAddSphere(target, float64(p.X)+sideDir*0.03, float64(p.Y), float64(p.Z), 0.048, 0.048, 0.062, 6, 8)
		}
	}
}

// mnshAddHangingNetX adds a vertically hanging drying net suspended along X from x0..x1 at zPos.
func mnshAddHangingNetX(g *mnshGroups, x0, x1, yTop, drop, zPos float64, rng *mnshRNG) {
	span := x1 - x0
	if span < 0.4 {
		return
	}
	steps := 7
	cordR := 0.013
	topPts := make([]math3d.Vec3, steps+1)
	midPts := make([]math3d.Vec3, steps+1)
	botPts := make([]math3d.Vec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := x0 + t*span
		arch := 4.0 * t * (1.0 - t)
		sway := math.Sin(t*math.Pi*2.0) * 0.04
		topPts[i] = mnshVec3(x, yTop-0.06*arch, zPos)
		midPts[i] = mnshVec3(x, yTop-drop*0.52-0.08*arch, zPos+sway)
		botPts[i] = mnshVec3(x, yTop-drop-0.12*arch+rng.rangeFloat(-0.03, 0.03), zPos+sway*1.4)
	}
	for i := 0; i < steps; i++ {
		mnshAddCylinder(g.rope, topPts[i], topPts[i+1], cordR*1.2, cordR*1.2, 5, false, false)
		mnshAddCylinder(g.netting, midPts[i], midPts[i+1], cordR*0.8, cordR*0.8, 5, false, false)
		mnshAddCylinder(g.netting, botPts[i], botPts[i+1], cordR*0.95, cordR*0.95, 5, false, false)
		mnshAddCylinder(g.netting, topPts[i], midPts[i+1], cordR*0.7, cordR*0.7, 5, false, false)
		mnshAddCylinder(g.netting, topPts[i+1], midPts[i], cordR*0.7, cordR*0.7, 5, false, false)
		mnshAddCylinder(g.netting, midPts[i], botPts[i+1], cordR*0.7, cordR*0.7, 5, false, false)
		mnshAddCylinder(g.netting, midPts[i+1], botPts[i], cordR*0.7, cordR*0.7, 5, false, false)
	}
	for i := 1; i < steps; i += 2 {
		p := botPts[i]
		target := g.buoyAccent
		if i%3 == 0 {
			target = g.buoyRed
		}
		mnshAddSphere(target, float64(p.X), float64(p.Y), float64(p.Z), 0.042, 0.042, 0.042, 6, 8)
	}
}

// mnshAddFishCrate adds a slatted wooden fisherman's box centered at (cx, y0, cz) with yaw rotation.
func mnshAddFishCrate(g *mnshGroups, cx, y0, cz, cw, ch, cd, yaw float64) {
	// Bottom floor board
	mnshAddRotBox(g.crates, cx, y0+0.015, cz, cw, 0.03, cd, 0, yaw, 0)
	// Four corner posts (rotated around cx, cz)
	cy := math.Cos(yaw)
	sy := math.Sin(yaw)
	rotPt := func(lx, lz float64) (float64, float64) {
		return cx + lx*cy + lz*sy, cz - lx*sy + lz*cy
	}
	post := 0.045
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := rotPt(sx*(cw*0.5-post*0.5), sz*(cd*0.5-post*0.5))
			mnshAddRotBox(g.crates, px, y0+ch*0.5, pz, post, ch, post, 0, yaw, 0)
		}
	}
	// Three horizontal slats on all four sides
	slatT := 0.022
	slatH := ch * 0.24
	for s := 0; s < 3; s++ {
		syPos := y0 + 0.05 + float64(s)*(ch-0.10)/2.0
		// Front & back slats
		for _, sz := range []float64{-1, 1} {
			px, pz := rotPt(0, sz*(cd*0.5-slatT*0.5))
			mnshAddRotBox(g.crates, px, syPos, pz, cw, slatH, slatT, 0, yaw, 0)
		}
		// Left & right slats
		for _, sx := range []float64{-1, 1} {
			px, pz := rotPt(sx*(cw*0.5-slatT*0.5), 0)
			mnshAddRotBox(g.crates, px, syPos, pz, slatT, slatH, cd, 0, yaw, 0)
		}
	}
}

// mnshAddOar adds a wooden fisherman's oar leaning from pBot to pTop.
func mnshAddOar(g *mnshGroups, pBot, pTop math3d.Vec3) {
	axis := mnshSub(pTop, pBot)
	length := mnshLen(axis)
	if length < 0.5 {
		return
	}
	// Shaft (upper 70%)
	splitPt := mnshAdd(pBot, mnshScale(axis, 0.32))
	mnshAddCylinder(g.crates, splitPt, pTop, 0.024, 0.020, 8, true, true)
	// Handle grip
	gripStart := mnshAdd(pBot, mnshScale(axis, 0.90))
	mnshAddCylinder(g.timber, gripStart, pTop, 0.026, 0.022, 8, true, true)
	// Lower blade (flattened tapered box aligned roughly along axis)
	midBlade := mnshAdd(pBot, mnshScale(axis, 0.17))
	dir := mnshScale(axis, 1.0/length)
	pitch := -math.Asin(math.Max(-1, math.Min(1, float64(dir.Z))))
	roll := math.Asin(math.Max(-1, math.Min(1, float64(dir.X))))
	mnshAddRotBox(g.crates, float64(midBlade.X), float64(midBlade.Y), float64(midBlade.Z), 0.13, length*0.34, 0.022, pitch, 0, -roll)
}

// mnshAddRopeCoil adds a stacked coiled manila rope resting at (cx, y0, cz).
func mnshAddRopeCoil(g *mnshGroups, cx, y0, cz, radius float64, turns int) {
	if turns < 2 {
		turns = 2
	}
	tubeR := 0.026
	for i := 0; i < turns; i++ {
		r := radius - float64(i)*0.012
		if r < 0.08 {
			r = 0.08
		}
		y := y0 + tubeR + float64(i)*tubeR*1.75
		mnshAddTorusY(g.rope, cx, y, cz, r, tubeR, 16, 7)
	}
}

// mnshAddBuoyCluster adds 2-3 hanging painted maritime buoys suspended from (cx, yTop, cz).
func mnshAddBuoyCluster(g *mnshGroups, cx, yTop, cz float64, rng *mnshRNG) {
	offsets := [][3]float64{
		{-0.11, -0.34, 0.05},
		{0.10, -0.46, -0.04},
		{0.01, -0.26, 0.09},
	}
	for i, off := range offsets {
		bx := cx + off[0] + rng.rangeFloat(-0.02, 0.02)
		by := yTop + off[1] + rng.rangeFloat(-0.03, 0.03)
		bz := cz + off[2] + rng.rangeFloat(-0.02, 0.02)
		mnshAddCylinder(g.rope, mnshVec3(cx, yTop, cz), mnshVec3(bx, by+0.09, bz), 0.009, 0.009, 5, false, false)
		target := g.buoyRed
		if i%2 == 1 {
			target = g.buoyAccent
		}
		mnshAddSphere(target, bx, by, bz, 0.085, 0.115, 0.085, 8, 10)
		// White/accent stripe band or neck ring
		mnshAddCylinder(g.timber, mnshVec3(bx, by+0.09, bz), mnshVec3(bx, by+0.13, bz), 0.028, 0.022, 6, true, true)
	}
}

// mnshAddWallLantern adds a wrought iron wall-mounted harbor lantern on the +Z wall face.
func mnshAddWallLantern(g *mnshGroups, cx, cy, zWall float64) {
	// Mounting plate & curved bracket arm
	mnshAddBox(g.iron, cx-0.045, cy-0.07, zWall, cx+0.045, cy+0.07, zWall+0.03)
	mnshAddCylinder(g.iron, mnshVec3(cx, cy+0.03, zWall+0.02), mnshVec3(cx, cy+0.07, zWall+0.24), 0.014, 0.012, 6, true, true)
	mnshAddCylinder(g.iron, mnshVec3(cx, cy-0.04, zWall+0.02), mnshVec3(cx, cy+0.05, zWall+0.16), 0.011, 0.011, 6, true, true)
	// Hood cap & bottom cap
	lz := zWall + 0.24
	mnshAddCylinder(g.iron, mnshVec3(cx, cy+0.07, lz), mnshVec3(cx, cy-0.02, lz), 0.02, 0.11, 8, true, true)
	mnshAddCylinder(g.iron, mnshVec3(cx, cy-0.19, lz), mnshVec3(cx, cy-0.16, lz), 0.07, 0.08, 8, true, true)
	// Glowing bulb core
	mnshAddSphere(g.lamp, cx, cy-0.09, lz, 0.062, 0.075, 0.062, 8, 10)
}

// mnshAddHangingLantern adds a suspended storm lantern hanging from (cx, yCeiling, cz).
func mnshAddHangingLantern(g *mnshGroups, cx, yCeiling, cz, cordLen float64) {
	ly := yCeiling - cordLen
	mnshAddCylinder(g.iron, mnshVec3(cx, yCeiling, cz), mnshVec3(cx, ly+0.11, cz), 0.010, 0.010, 6, true, true)
	mnshAddCylinder(g.iron, mnshVec3(cx, ly+0.11, cz), mnshVec3(cx, ly+0.04, cz), 0.02, 0.12, 8, true, true)
	mnshAddCylinder(g.iron, mnshVec3(cx, ly-0.12, cz), mnshVec3(cx, ly-0.09, cz), 0.065, 0.075, 8, true, true)
	mnshAddSphere(g.lamp, cx, ly-0.03, cz, 0.065, 0.078, 0.065, 8, 10)
}

// mnshAddWorkbench adds a timber boatyard workbench centered at (cx, y0, cz).
func mnshAddWorkbench(g *mnshGroups, cx, y0, cz, bw, bh, bd float64) {
	leg := 0.065
	// Four legs
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := cx + sx*(bw*0.5-leg*0.6)
			lz := cz + sz*(bd*0.5-leg*0.6)
			mnshAddBox(g.timber, lx-leg*0.5, y0, lz-leg*0.5, lx+leg*0.5, y0+bh-0.05, lz+leg*0.5)
		}
	}
	// Thick plank top (3 planks)
	for i := 0; i < 3; i++ {
		pw := bd / 3.0
		pz0 := cz - bd*0.5 + float64(i)*pw + 0.005
		pz1 := cz - bd*0.5 + float64(i+1)*pw - 0.005
		mnshAddBox(g.timber, cx-bw*0.5, y0+bh-0.055, pz0, cx+bw*0.5, y0+bh, pz1)
	}
	// Lower shelf
	mnshAddBox(g.timber, cx-bw*0.46, y0+bh*0.28, cz-bd*0.42, cx+bw*0.46, y0+bh*0.28+0.035, cz+bd*0.42)
}

// mnshAddLadder adds an angled wooden rung ladder from ground (y=0, zBot) up to deck (yTop, zTop).
func mnshAddLadder(g *mnshGroups, cx, yTop, zBot, zTop, lw float64) {
	rRail := 0.032
	for _, sx := range []float64{-1, 1} {
		rx := cx + sx*lw*0.5
		mnshAddCylinder(g.timber, mnshVec3(rx, 0, zBot), mnshVec3(rx, yTop+0.22, zTop), rRail, rRail*0.92, 7, true, true)
	}
	rungs := int(math.Max(4, math.Round(yTop/0.30)))
	for i := 1; i <= rungs; i++ {
		t := float64(i) / float64(rungs+1)
		ry := t * yTop
		rz := zBot + t*(zTop-zBot)
		mnshAddCylinder(g.timber, mnshVec3(cx-lw*0.5, ry, rz), mnshVec3(cx+lw*0.5, ry, rz), 0.020, 0.020, 6, true, true)
	}
}

// --- Style 1: English (Hastings-style Tall Narrow Black Tarred-Weatherboard Net Loft Shed) ---

func mnshBuildEnglish(g *mnshGroups, w, d, h float64, opts mnshOptions, rng *mnshRNG) {
	hw := w * 0.5
	hd := d * 0.5
	stoneH := math.Min(0.62, h*0.10)
	eaveY := h * 0.68
	ridgeY := h

	// 1. Coastal stone footing & stepped plinth
	mnshAddBox(g.stone, -hw-0.12, 0, -hd-0.12, hw+0.12, stoneH*0.55, hd+0.12)
	mnshAddBox(g.stone, -hw-0.06, stoneH*0.55, -hd-0.06, hw+0.06, stoneH, hd+0.06)
	// Corner stone quoins
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mnshAddBox(g.stone, sx*hw-0.14, 0, sz*hd-0.14, sx*hw+0.14, stoneH+0.06, sz*hd+0.14)
		}
	}
	// Front stone threshold step (+Z)
	mnshAddBox(g.stone, -0.58, 0, hd+0.06, 0.58, stoneH*0.65, hd+0.48)

	// 2. Core tarred-weatherboard wall mass + overlapping horizontal clapboard courses
	mnshAddBox(g.cladding, -hw+0.02, stoneH, -hd+0.02, hw-0.02, eaveY, hd-0.02)
	mnshAddGablePrism(g.cladding, -hw+0.02, hw-0.02, eaveY, ridgeY-0.10, -hd+0.02, hd-0.02)

	courseH := 0.21
	nCourses := int(math.Max(6, math.Round((eaveY-stoneH)/courseH)))
	actualCH := (eaveY - stoneH) / float64(nCourses)
	for i := 0; i < nCourses; i++ {
		y0 := stoneH + float64(i)*actualCH
		y1 := y0 + actualCH*0.92
		bump := 0.026 + rng.rangeFloat(-0.004, 0.006)
		// Overlapping weatherboard ring around all 4 sides
		mnshAddBox(g.cladding, -hw-bump, y0, -hd-bump, hw+bump, y1, hd+bump)
	}
	// Gable horizontal weatherboard strips (front & back)
	gableCourses := int(math.Max(4, math.Round((ridgeY-eaveY)/courseH)))
	for i := 0; i < gableCourses; i++ {
		t0 := float64(i) / float64(gableCourses)
		t1 := float64(i+1) / float64(gableCourses)
		if t1 > 0.94 {
			t1 = 0.94
		}
		y0 := eaveY + t0*(ridgeY-eaveY-0.12)
		y1 := eaveY + t1*(ridgeY-eaveY-0.12)
		curHW := hw * (1.0 - t0*0.96)
		if curHW < 0.14 {
			continue
		}
		mnshAddBox(g.cladding, -curHW, y0, hd-0.02, curHW, y1, hd+0.03)
		mnshAddBox(g.cladding, -curHW, y0, -hd-0.03, curHW, y1, -hd+0.02)
	}

	// Vertical corner trim boards
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mnshAddBox(g.timber, sx*(hw+0.02)-0.045, stoneH, sz*(hd+0.02)-0.045, sx*(hw+0.02)+0.045, eaveY+0.02, sz*(hd+0.02)+0.045)
		}
	}

	// 3. Steep Welsh slate gable roof with overhanging eaves, ridge cap, bargeboards & rafter tails
	overX := 0.34
	overZ := 0.32
	slopeRise := ridgeY - eaveY
	eaveDrop := slopeRise * (overX / hw)
	roofThick := 0.11
	mnshAddRoofSlope(g.roof, -hw-overX, eaveY-eaveDrop, 0, ridgeY, -hd-overZ, hd+overZ, roofThick)
	mnshAddRoofSlope(g.roof, hw+overX, eaveY-eaveDrop, 0, ridgeY, -hd-overZ, hd+overZ, roofThick)
	// Ridge cap beam
	mnshAddBox(g.roof, -0.09, ridgeY+0.03, -hd-overZ-0.02, 0.09, ridgeY+0.15, hd+overZ+0.02)
	// Stepped slate overlap strips along both slopes
	nSlate := 6
	for i := 1; i < nSlate; i++ {
		t := float64(i) / float64(nSlate)
		xl := (-hw - overX) + t*(hw+overX)
		xr := (hw + overX) - t*(hw+overX)
		yr := (eaveY - eaveDrop) + t*(ridgeY-(eaveY-eaveDrop))
		mnshAddRoofSlope(g.roof, xl-0.06, yr-0.06*slopeRise/hw, xl+0.06, yr+0.06*slopeRise/hw, -hd-overZ, hd+overZ, roofThick+0.018)
		mnshAddRoofSlope(g.roof, xr+0.06, yr-0.06*slopeRise/hw, xr-0.06, yr+0.06*slopeRise/hw, -hd-overZ, hd+overZ, roofThick+0.018)
	}
	// Exposed rafter tails under eaves
	nRafters := int(math.Max(4, math.Round(d/0.65)))
	for i := 0; i <= nRafters; i++ {
		rz := -hd - overZ*0.6 + float64(i)*(d+overZ*1.2)/float64(nRafters)
		mnshAddCylinder(g.timber, mnshVec3(-hw+0.05, eaveY, rz), mnshVec3(-hw-overX*0.92, eaveY-eaveDrop*0.92, rz), 0.04, 0.035, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(hw-0.05, eaveY, rz), mnshVec3(hw+overX*0.92, eaveY-eaveDrop*0.92, rz), 0.04, 0.035, 6, true, true)
	}
	// Timber bargeboards at front and back gables
	for _, sz := range []float64{-1, 1} {
		bz := sz * (hd + overZ - 0.03)
		mnshAddCylinder(g.timber, mnshVec3(-hw-overX, eaveY-eaveDrop-0.02, bz), mnshVec3(0, ridgeY-0.02, bz), 0.055, 0.055, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(hw+overX, eaveY-eaveDrop-0.02, bz), mnshVec3(0, ridgeY-0.02, bz), 0.055, 0.055, 6, true, true)
	}

	// 4. Lower fisherman's door (+Z), upper loft hoist hatch & pulley beam, and side windows
	doorW := math.Min(1.02, w*0.38)
	doorH := math.Min(2.05, (eaveY-stoneH)*0.52)
	mnshAddPlankDoor(g, 0, stoneH, hd+0.02, doorW, doorH)

	// Upper loft loading hatch on +Z face
	hatchW := math.Min(1.12, w*0.42)
	hatchH := math.Min(1.28, (eaveY-stoneH)*0.32)
	hatchY := eaveY - hatchH - 0.18
	if hatchY > stoneH+doorH+0.35 {
		mnshAddPlankDoor(g, 0, hatchY, hd+0.02, hatchW, hatchH)
		// Loading sill beam below loft hatch
		mnshAddBox(g.timber, -hatchW*0.62, hatchY-0.10, hd, hatchW*0.62, hatchY, hd+0.20)
	}

	// Projecting timber hoist beam + diagonal brace + wrought iron pulley & hanging rope/hook
	beamY := ridgeY - 0.58
	beamZ1 := hd + 0.96
	mnshAddBox(g.timber, -0.07, beamY-0.07, hd-0.15, 0.07, beamY+0.07, beamZ1)
	mnshAddCylinder(g.timber, mnshVec3(0, beamY-0.55, hd), mnshVec3(0, beamY-0.04, hd+0.55), 0.05, 0.045, 6, true, true)
	// Pulley bracket & wheel
	pulleyZ := beamZ1 - 0.14
	mnshAddBox(g.iron, -0.055, beamY-0.28, pulleyZ-0.04, 0.055, beamY-0.05, pulleyZ+0.04)
	mnshAddCylinder(g.iron, mnshVec3(-0.04, beamY-0.22, pulleyZ), mnshVec3(0.04, beamY-0.22, pulleyZ), 0.12, 0.12, 12, true, true)
	// Hanging hoist rope & hook
	hookY := beamY - 1.45
	mnshAddCylinder(g.rope, mnshVec3(0, beamY-0.22, pulleyZ+0.05), mnshVec3(0, hookY+0.12, pulleyZ+0.05), 0.016, 0.016, 6, true, true)
	mnshAddCylinder(g.iron, mnshVec3(0, hookY+0.14, pulleyZ+0.05), mnshVec3(0, hookY, pulleyZ+0.05), 0.022, 0.014, 6, true, true)
	mnshAddTorusY(g.iron, 0, hookY-0.02, pulleyZ+0.05, 0.045, 0.014, 10, 6)

	// Side windows (4-pane) on left & right walls
	winY := stoneH + (eaveY-stoneH)*0.48
	mnshAddSideWindow(g, -hw-0.02, -1, winY, 0.15, 0.72, 0.84, true)
	mnshAddSideWindow(g, hw+0.02, 1, winY, -0.20, 0.72, 0.84, true)

	// 5. Draped fishing nets with glass & red floats along side walls
	if opts.Nets {
		netY := stoneH + (eaveY-stoneH)*0.68
		mnshAddDrapedNetZ(g, -hw-0.02, -1, netY, 1.35, -hd+0.45, hd-0.45, 2, rng)
		mnshAddDrapedNetZ(g, hw+0.02, 1, netY-0.18, 1.25, -hd+0.55, hd-0.55, 2, rng)
	}

	// 6. Coastal gear props: stacked wooden fish crates, leaning oars, coiled rope, hanging buoys
	if opts.Props {
		// Stacked fish crates beside front-right corner
		cx := hw - 0.15
		cz := hd + 0.44
		mnshAddFishCrate(g, cx, 0, cz, 0.66, 0.34, 0.44, rng.rangeFloat(-0.18, 0.18))
		mnshAddFishCrate(g, cx-0.03, 0.34, cz+0.02, 0.62, 0.32, 0.42, rng.rangeFloat(-0.24, 0.24))
		mnshAddFishCrate(g, -hw-0.36, 0, hd-0.55, 0.64, 0.34, 0.44, rng.rangeFloat(-0.15, 0.15))

		// Pair of wooden oars leaning against +X wall
		mnshAddOar(g, mnshVec3(hw+0.52, 0.02, hd-0.65), mnshVec3(hw+0.08, 2.35, hd-0.85))
		mnshAddOar(g, mnshVec3(hw+0.56, 0.02, hd-0.35), mnshVec3(hw+0.09, 2.28, hd-0.52))

		// Coiled mooring rope beside front door
		mnshAddRopeCoil(g, -hw*0.58, 0, hd+0.42, 0.24, 4)

		// Hanging buoys on front-left wall cleat
		mnshAddBuoyCluster(g, -hw*0.62, stoneH+doorH*0.86, hd+0.12, rng)
	}

	// 7. Warm harbor wall lantern beside front door
	if opts.Lamp {
		mnshAddWallLantern(g, doorW*0.5+0.26, stoneH+doorH-0.16, hd+0.03)
	}
}

// --- Style 2: Shack (New England Weathered Cedar-Shingle Wharf Gear Shack) ---

func mnshBuildShack(g *mnshGroups, w, d, h float64, opts mnshOptions, rng *mnshRNG) {
	hw := w * 0.5
	porchD := math.Min(1.35, d*0.30)
	cabinD := d - porchD
	zBack := -d * 0.5
	zFrontWall := zBack + cabinD
	zPorchFront := d * 0.5

	deckY := 0.36
	eaveY := h * 0.66
	ridgeY := h

	// 1. Stone piers + heavy timber sill beams + planked wharf porch deck
	pierX := []float64{-hw + 0.18, 0, hw - 0.18}
	pierZ := []float64{zBack + 0.18, zFrontWall, zPorchFront - 0.16}
	for _, px := range pierX {
		for _, pz := range pierZ {
			mnshAddBox(g.stone, px-0.16, 0, pz-0.16, px+0.16, deckY-0.08, pz+0.16)
		}
	}
	// Timber sill beams & joists
	mnshAddBox(g.timber, -hw, deckY-0.12, zBack, hw, deckY-0.02, zBack+0.16)
	mnshAddBox(g.timber, -hw, deckY-0.12, zFrontWall-0.08, hw, deckY-0.02, zFrontWall+0.08)
	mnshAddBox(g.timber, -hw, deckY-0.12, zPorchFront-0.16, hw, deckY-0.02, zPorchFront)
	mnshAddBox(g.timber, -hw, deckY-0.12, zBack, -hw+0.16, deckY-0.02, zPorchFront)
	mnshAddBox(g.timber, hw-0.16, deckY-0.12, zBack, hw, deckY-0.02, zPorchFront)

	// Individual deck planks across cabin floor and front porch
	nPlanks := int(math.Max(10, math.Round(d/0.19)))
	plankD := d / float64(nPlanks)
	for i := 0; i < nPlanks; i++ {
		pz0 := zBack + float64(i)*plankD + 0.008
		pz1 := zBack + float64(i+1)*plankD - 0.008
		mnshAddBox(g.timber, -hw-0.04, deckY-0.03, pz0, hw+0.04, deckY, pz1)
	}
	// Front porch timber step
	mnshAddBox(g.timber, -0.68, 0, zPorchFront, 0.68, deckY*0.52, zPorchFront+0.34)

	// 2. Weathered cedar-shingle cabin walls
	mnshAddBox(g.cladding, -hw+0.04, deckY, zBack+0.04, hw-0.04, eaveY, zFrontWall-0.04)
	mnshAddGablePrism(g.cladding, -hw+0.04, hw-0.04, eaveY, ridgeY-0.08, zBack+0.04, zFrontWall-0.04)

	// Staggered horizontal cedar shingle courses
	courseH := 0.22
	nCourses := int(math.Max(6, math.Round((eaveY-deckY)/courseH)))
	actualCH := (eaveY - deckY) / float64(nCourses)
	for i := 0; i < nCourses; i++ {
		y0 := deckY + float64(i)*actualCH
		y1 := y0 + actualCH*0.90
		bump := 0.024 + rng.rangeFloat(-0.004, 0.006)
		mnshAddBox(g.cladding, -hw-bump+0.03, y0, zBack-bump+0.03, hw+bump-0.03, y1, zFrontWall+bump-0.03)
	}
	// Corner trim posts
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{zBack + 0.04, zFrontWall - 0.04} {
			mnshAddBox(g.timber, sx*(hw-0.03)-0.045, deckY, sz-0.045, sx*(hw-0.03)+0.045, eaveY+0.02, sz+0.045)
		}
	}

	// Front porch support posts & header beam + knee braces
	porchPostXs := []float64{-hw + 0.12, hw - 0.12}
	if w > 3.6 {
		porchPostXs = []float64{-hw + 0.12, -0.78, hw - 0.12}
	}
	porchHeaderY := eaveY - 0.08
	for _, px := range porchPostXs {
		mnshAddBox(g.timber, px-0.065, deckY, zPorchFront-0.16, px+0.065, porchHeaderY, zPorchFront-0.03)
		// Knee brace
		mnshAddCylinder(g.timber, mnshVec3(px, porchHeaderY-0.42, zPorchFront-0.10), mnshVec3(px, porchHeaderY-0.04, zPorchFront-0.48), 0.036, 0.036, 6, true, true)
	}
	mnshAddBox(g.timber, -hw, porchHeaderY-0.06, zPorchFront-0.17, hw, porchHeaderY+0.08, zPorchFront-0.02)

	// 3. Pitched corrugated galvanized metal gable roof covering cabin & porch
	overX := 0.36
	overZ := 0.28
	slopeRise := ridgeY - eaveY
	eaveDrop := slopeRise * (overX / hw)
	roofZ0 := zBack - overZ
	roofZ1 := zPorchFront + overZ
	mnshAddRoofSlope(g.roof, -hw-overX, eaveY-eaveDrop, 0, ridgeY, roofZ0, roofZ1, 0.06)
	mnshAddRoofSlope(g.roof, hw+overX, eaveY-eaveDrop, 0, ridgeY, roofZ0, roofZ1, 0.06)
	// Corrugated metal ribs running down both roof slopes
	nRibs := int(math.Max(10, math.Round((roofZ1-roofZ0)/0.26)))
	for i := 0; i <= nRibs; i++ {
		rz := roofZ0 + 0.06 + float64(i)*(roofZ1-roofZ0-0.12)/float64(nRibs)
		mnshAddCylinder(g.roof, mnshVec3(-hw-overX, eaveY-eaveDrop+0.065, rz), mnshVec3(0, ridgeY+0.065, rz), 0.022, 0.022, 5, true, true)
		mnshAddCylinder(g.roof, mnshVec3(hw+overX, eaveY-eaveDrop+0.065, rz), mnshVec3(0, ridgeY+0.065, rz), 0.022, 0.022, 5, true, true)
	}
	// Metal ridge flashing cap
	mnshAddBox(g.roof, -0.09, ridgeY+0.04, roofZ0-0.02, 0.09, ridgeY+0.13, roofZ1+0.02)
	// Exposed porch rafters
	nRafters := 5
	for i := 0; i <= nRafters; i++ {
		rx := -hw + float64(i)*w/float64(nRafters)
		mnshAddBox(g.timber, rx-0.03, porchHeaderY-0.04, zFrontWall-0.06, rx+0.03, porchHeaderY+0.04, zPorchFront+0.06)
	}

	// 4. Plank door on cabin front wall & shuttered side windows
	doorW := math.Min(0.96, w*0.26)
	doorH := math.Min(1.96, eaveY-deckY-0.28)
	doorX := -hw * 0.28
	mnshAddPlankDoor(g, doorX, deckY, zFrontWall-0.02, doorW, doorH)

	winY := deckY + (eaveY-deckY)*0.52
	mnshAddSideWindow(g, -hw+0.02, -1, winY, (zBack+zFrontWall)*0.5, 0.84, 0.80, true)
	mnshAddSideWindow(g, hw-0.02, 1, winY, (zBack+zFrontWall)*0.5, 0.84, 0.80, true)

	// 5. Draped fishing nets along side wall
	if opts.Nets {
		netY := deckY + (eaveY-deckY)*0.72
		mnshAddDrapedNetZ(g, hw-0.02, 1, netY, 1.15, zBack+0.35, zFrontWall-0.30, 2, rng)
		mnshAddDrapedNetZ(g, -hw+0.02, -1, netY-0.12, 1.05, zBack+0.40, zFrontWall-0.35, 2, rng)
	}

	// 6. Wooden workbench on porch, coiled rope, stacked crates, hanging lobster buoys, leaning oar
	if opts.Props {
		wbW := math.Min(1.45, w*0.38)
		wbX := hw - wbW*0.5 - 0.18
		wbZ := zFrontWall + 0.36
		mnshAddWorkbench(g, wbX, deckY, wbZ, wbW, 0.86, 0.56)

		// Small bait crate on top of workbench + stacked fish boxes beside porch
		mnshAddFishCrate(g, wbX+0.25, deckY+0.86, wbZ, 0.44, 0.24, 0.34, rng.rangeFloat(-0.22, 0.22))
		mnshAddFishCrate(g, hw+0.36, 0, zFrontWall+0.25, 0.66, 0.34, 0.44, rng.rangeFloat(-0.2, 0.2))
		mnshAddFishCrate(g, hw+0.34, 0.34, zFrontWall+0.22, 0.60, 0.30, 0.40, rng.rangeFloat(-0.25, 0.25))

		// Coiled rope on porch deck
		mnshAddRopeCoil(g, -hw+0.52, deckY, zPorchFront-0.44, 0.24, 4)

		// Hanging painted lobster buoys from porch header beam
		mnshAddBuoyCluster(g, hw-0.42, porchHeaderY-0.06, zPorchFront-0.18, rng)
		mnshAddBuoyCluster(g, -hw+0.42, porchHeaderY-0.06, zPorchFront-0.18, rng)

		// Leaning oar beside porch post
		mnshAddOar(g, mnshVec3(-hw-0.28, 0.02, zFrontWall-0.20), mnshVec3(-hw+0.02, 2.15, zFrontWall-0.45))
	}

	// 7. Warm porch bulb over the door
	if opts.Lamp {
		mnshAddWallLantern(g, doorX, deckY+doorH+0.14, zFrontWall-0.01)
	}
}

// --- Style 3: Stilt (Tropical/Coastal Bamboo-and-Timber Stilt Fishing Net Hut) ---

func mnshBuildStilt(g *mnshGroups, w, d, h float64, opts mnshOptions, rng *mnshRNG) {
	hw := w * 0.5
	hd := d * 0.5
	deckY := math.Max(1.35, h*0.33)
	eaveY := deckY + (h-deckY)*0.56
	ridgeY := h

	verandaD := math.Min(1.25, d*0.30)
	zBack := -hd
	zCabinFront := hd - verandaD
	zDeckFront := hd

	// 1. Weathered wooden pilings + diagonal cross-bracing + deck bearers & planks
	pilingXs := []float64{-hw + 0.22, 0, hw - 0.22}
	pilingZs := []float64{zBack + 0.22, (zBack + zCabinFront) * 0.5, zDeckFront - 0.22}
	for _, px := range pilingXs {
		for _, pz := range pilingZs {
			leanX := rng.rangeFloat(-0.03, 0.03)
			leanZ := rng.rangeFloat(-0.03, 0.03)
			mnshAddCylinder(g.timber, mnshVec3(px+leanX, 0, pz+leanZ), mnshVec3(px, deckY+0.02, pz), 0.115, 0.098, 9, true, true)
		}
	}
	// Diagonal X-bracing between outer pilings
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - 0.22)
		mnshAddCylinder(g.timber, mnshVec3(px, 0.25, pilingZs[0]), mnshVec3(px, deckY-0.18, pilingZs[1]), 0.045, 0.045, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(px, deckY-0.18, pilingZs[0]), mnshVec3(px, 0.25, pilingZs[1]), 0.045, 0.045, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(px, 0.25, pilingZs[1]), mnshVec3(px, deckY-0.18, pilingZs[2]), 0.045, 0.045, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(px, deckY-0.18, pilingZs[1]), mnshVec3(px, 0.25, pilingZs[2]), 0.045, 0.045, 6, true, true)
	}
	// Transverse bracing under back and front pilings
	mnshAddCylinder(g.timber, mnshVec3(pilingXs[0], 0.30, pilingZs[0]), mnshVec3(pilingXs[2], deckY-0.20, pilingZs[0]), 0.045, 0.045, 6, true, true)
	mnshAddCylinder(g.timber, mnshVec3(pilingXs[2], 0.30, pilingZs[0]), mnshVec3(pilingXs[0], deckY-0.20, pilingZs[0]), 0.045, 0.045, 6, true, true)

	// Main timber bearers under deck
	for _, pz := range pilingZs {
		mnshAddBox(g.timber, -hw-0.08, deckY-0.16, pz-0.07, hw+0.08, deckY-0.03, pz+0.07)
	}
	for _, px := range pilingXs {
		mnshAddBox(g.timber, px-0.06, deckY-0.10, zBack-0.06, px+0.06, deckY-0.02, zDeckFront+0.06)
	}

	// Spaced deck planks
	nPlanks := int(math.Max(12, math.Round(d/0.18)))
	plankD := d / float64(nPlanks)
	for i := 0; i < nPlanks; i++ {
		pz0 := zBack + float64(i)*plankD + 0.012
		pz1 := zBack + float64(i+1)*plankD - 0.012
		mnshAddBox(g.timber, -hw-0.06, deckY-0.03, pz0, hw+0.06, deckY, pz1)
	}

	// Veranda timber rail posts & side drying outrigger poles
	mnshAddCylinder(g.timber, mnshVec3(-hw+0.12, deckY, zDeckFront-0.12), mnshVec3(-hw+0.12, eaveY-0.04, zDeckFront-0.12), 0.058, 0.052, 8, true, true)
	mnshAddCylinder(g.timber, mnshVec3(hw-0.12, deckY, zDeckFront-0.12), mnshVec3(hw-0.12, eaveY-0.04, zDeckFront-0.12), 0.058, 0.052, 8, true, true)
	// Veranda side rails (leaving front ladder opening clear)
	mnshAddCylinder(g.timber, mnshVec3(-hw+0.12, deckY+0.88, zCabinFront), mnshVec3(-hw+0.12, deckY+0.88, zDeckFront-0.12), 0.036, 0.036, 6, true, true)
	mnshAddCylinder(g.timber, mnshVec3(hw-0.12, deckY+0.88, zCabinFront), mnshVec3(hw-0.12, deckY+0.88, zDeckFront-0.12), 0.036, 0.036, 6, true, true)
	// Front half-rail on right side (ladder enters left-center)
	mnshAddCylinder(g.timber, mnshVec3(0.32, deckY+0.88, zDeckFront-0.12), mnshVec3(hw-0.12, deckY+0.88, zDeckFront-0.12), 0.038, 0.038, 6, true, true)
	mnshAddCylinder(g.timber, mnshVec3(0.32, deckY, zDeckFront-0.12), mnshVec3(0.32, deckY+0.92, zDeckFront-0.12), 0.044, 0.040, 6, true, true)

	// 2. Bamboo-and-timber hut cabin walls
	cabHW := hw - 0.16
	mnshAddBox(g.cladding, -cabHW, deckY, zBack+0.12, cabHW, eaveY, zCabinFront)
	mnshAddGablePrism(g.cladding, -cabHW, cabHW, eaveY, ridgeY-0.15, zBack+0.12, zCabinFront)

	// Vertical bamboo pole ribbing on exterior walls
	nPolesX := int(math.Max(8, math.Round((cabHW*2)/0.22)))
	for i := 0; i <= nPolesX; i++ {
		px := -cabHW + float64(i)*(cabHW*2)/float64(nPolesX)
		mnshAddCylinder(g.cladding, mnshVec3(px, deckY, zBack+0.10), mnshVec3(px, eaveY, zBack+0.10), 0.034, 0.032, 6, true, true)
	}
	nPolesZ := int(math.Max(6, math.Round((zCabinFront-(zBack+0.12))/0.22)))
	for i := 0; i <= nPolesZ; i++ {
		pz := zBack + 0.12 + float64(i)*(zCabinFront-(zBack+0.12))/float64(nPolesZ)
		mnshAddCylinder(g.cladding, mnshVec3(-cabHW-0.02, deckY, pz), mnshVec3(-cabHW-0.02, eaveY, pz), 0.034, 0.032, 6, true, true)
		mnshAddCylinder(g.cladding, mnshVec3(cabHW+0.02, deckY, pz), mnshVec3(cabHW+0.02, eaveY, pz), 0.034, 0.032, 6, true, true)
	}
	// Horizontal bamboo wall lashings/rails
	for _, ry := range []float64{deckY + 0.45, deckY + (eaveY-deckY)*0.55, eaveY - 0.08} {
		mnshAddCylinder(g.timber, mnshVec3(-cabHW-0.04, ry, zBack+0.10), mnshVec3(cabHW+0.04, ry, zBack+0.10), 0.026, 0.026, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(-cabHW-0.04, ry, zBack+0.10), mnshVec3(-cabHW-0.04, ry, zCabinFront), 0.026, 0.026, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(cabHW+0.04, ry, zBack+0.10), mnshVec3(cabHW+0.04, ry, zCabinFront), 0.026, 0.026, 6, true, true)
	}

	// Hut doorway & side window with propped-open bamboo awning shutter
	doorW := math.Min(0.92, w*0.26)
	doorH := math.Min(1.78, eaveY-deckY-0.20)
	mnshAddPlankDoor(g, -0.25, deckY, zCabinFront+0.01, doorW, doorH)

	// Side window with propped-open shutter on +X
	winY := deckY + (eaveY-deckY)*0.54
	winZ := (zBack + zCabinFront) * 0.5
	mnshAddSideWindow(g, cabHW+0.02, 1, winY, winZ, 0.78, 0.68, false)
	// Propped-open shutter panel & prop sticks
	mnshAddRotBox(g.cladding, cabHW+0.32, winY+0.26, winZ, 0.64, 0.04, 0.80, 0, 0, -0.42)
	mnshAddCylinder(g.timber, mnshVec3(cabHW+0.04, winY-0.34, winZ-0.30), mnshVec3(cabHW+0.52, winY+0.12, winZ-0.30), 0.018, 0.018, 5, true, true)
	mnshAddCylinder(g.timber, mnshVec3(cabHW+0.04, winY-0.34, winZ+0.30), mnshVec3(cabHW+0.52, winY+0.12, winZ+0.30), 0.018, 0.018, 5, true, true)

	// 3. Layered tropical palm-thatch overhang roof
	overX := 0.68
	overZBack := 0.45
	overZFront := 0.52
	slopeRise := ridgeY - eaveY
	eaveDrop := slopeRise * (overX / cabHW)
	roofZ0 := zBack - overZBack
	roofZ1 := zDeckFront + overZFront
	// Main thick thatch layer
	mnshAddRoofSlope(g.roof, -cabHW-overX, eaveY-eaveDrop, 0, ridgeY, roofZ0, roofZ1, 0.19)
	mnshAddRoofSlope(g.roof, cabHW+overX, eaveY-eaveDrop, 0, ridgeY, roofZ0, roofZ1, 0.19)
	// Tiered overlapping thatch skirts for authentic layered silhouette
	for _, tier := range []float64{0.28, 0.62} {
		xl := (-cabHW - overX) + tier*(cabHW+overX)
		xr := (cabHW + overX) - tier*(cabHW+overX)
		yr := (eaveY - eaveDrop) + tier*(ridgeY-(eaveY-eaveDrop))
		mnshAddRoofSlope(g.roof, xl-0.20, yr-0.20*slopeRise/cabHW, xl+0.06, yr+0.06*slopeRise/cabHW, roofZ0-0.03, roofZ1+0.03, 0.23)
		mnshAddRoofSlope(g.roof, xr+0.20, yr-0.20*slopeRise/cabHW, xr-0.06, yr+0.06*slopeRise/cabHW, roofZ0-0.03, roofZ1+0.03, 0.23)
	}
	// Bamboo ridge pole & crossed gable finials
	mnshAddCylinder(g.timber, mnshVec3(0, ridgeY+0.16, roofZ0-0.14), mnshVec3(0, ridgeY+0.16, roofZ1+0.14), 0.065, 0.065, 8, true, true)
	for _, sz := range []float64{roofZ0 + 0.08, roofZ1 - 0.08} {
		mnshAddCylinder(g.timber, mnshVec3(-0.28, ridgeY-0.10, sz), mnshVec3(0.24, ridgeY+0.44, sz), 0.035, 0.028, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(0.28, ridgeY-0.10, sz), mnshVec3(-0.24, ridgeY+0.44, sz), 0.035, 0.028, 6, true, true)
	}

	// 4. Hanging drying nets suspended from veranda rail & side outrigger pole
	if opts.Nets {
		// Front veranda hanging net draping down toward pilings
		mnshAddHangingNetX(g, 0.34, hw-0.14, deckY+0.88, deckY*0.82, zDeckFront-0.05, rng)
		// Side outrigger drying pole extending from -X eave
		poleX := -hw - 0.42
		mnshAddCylinder(g.timber, mnshVec3(-cabHW, eaveY-0.22, zBack+0.40), mnshVec3(poleX, eaveY-0.30, zBack+0.40), 0.036, 0.030, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(-cabHW, eaveY-0.22, zDeckFront-0.30), mnshVec3(poleX, eaveY-0.30, zDeckFront-0.30), 0.036, 0.030, 6, true, true)
		mnshAddCylinder(g.timber, mnshVec3(poleX, eaveY-0.30, zBack+0.25), mnshVec3(poleX, eaveY-0.30, zDeckFront-0.15), 0.034, 0.034, 6, true, true)
		mnshAddDrapedNetZ(g, poleX+0.08, -1, eaveY-0.30, deckY*0.95, zBack+0.42, zDeckFront-0.32, 2, rng)
	}

	// 5. Wooden ladder, coiled rope, fish crates, leaning paddle/oar, hanging buoys
	if opts.Props {
		// Angled wooden ladder climbing from ground up to front veranda
		mnshAddLadder(g, -hw*0.24, deckY, zDeckFront+0.78, zDeckFront-0.04, 0.56)

		// Fish crates on veranda
		mnshAddFishCrate(g, hw-0.55, deckY, zCabinFront+0.42, 0.58, 0.30, 0.40, rng.rangeFloat(-0.22, 0.22))
		mnshAddFishCrate(g, hw-0.58, deckY+0.30, zCabinFront+0.44, 0.52, 0.28, 0.36, rng.rangeFloat(-0.28, 0.28))

		// Coiled rope on veranda
		mnshAddRopeCoil(g, -hw+0.48, deckY, zCabinFront+0.46, 0.22, 4)

		// Hanging buoys tied to front-right piling
		mnshAddBuoyCluster(g, hw-0.22, deckY-0.14, zDeckFront-0.10, rng)

		// Leaning oar on veranda
		mnshAddOar(g, mnshVec3(hw-0.26, deckY+0.01, zCabinFront+0.55), mnshVec3(cabHW+0.04, eaveY-0.15, zCabinFront+0.05))
	}

	// 6. Warm hanging veranda lantern under thatch overhang
	if opts.Lamp {
		mnshAddHangingLantern(g, 0.05, eaveY+0.12, zDeckFront-0.22, 0.48)
	}
}

// --- Model assembly & GLB output ---

func mnshBuildModel(opts mnshOptions) (*scenemodel.Built, mnshReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mnshDefaultStyle
	}
	if !mnshValidStyle(style) {
		return nil, mnshReport{}, fmt.Errorf("gen mesh netshed: invalid style %q", opts.Style)
	}
	opts.Style = style
	w, d, h := mnshResolveDims(opts)
	rng := mnshNewRNG(opts.Seed)
	g := mnshNewGroups()

	switch style {
	case "shack":
		mnshBuildShack(g, w, d, h, opts, rng)
	case "stilt":
		mnshBuildStilt(g, w, d, h, opts, rng)
	default:
		mnshBuildEnglish(g, w, d, h, opts, rng)
	}

	pal := mnshBuildPalette(style)
	type mnshSlot struct {
		mesh *mnshSubmesh
		mat  scenemodel.Material
	}
	slots := []mnshSlot{
		{g.cladding, pal.cladding},
		{g.timber, pal.timber},
		{g.roof, pal.roof},
		{g.stone, pal.stone},
		{g.iron, pal.iron},
		{g.netting, pal.netting},
		{g.rope, pal.rope},
		{g.buoyRed, pal.buoyRed},
		{g.buoyAccent, pal.buoyAccent},
		{g.crates, pal.crates},
		{g.lamp, pal.lamp},
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.mesh.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.mesh.positions {
				sl.mesh.positions[i].Y += shiftY
			}
		}
	}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sl.mesh.indices) / 3
		for _, v := range sl.mesh.positions {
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
		return nil, mnshReport{}, errors.New("gen mesh netshed: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("netshed")
	if err := root.AddChild(node); err != nil {
		return nil, mnshReport{}, fmt.Errorf("gen mesh netshed: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"netshed": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "netshed",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanVec := func(v [3]float64) [3]float64 {
		for i := range v {
			if math.Abs(v[i]) < 1e-6 {
				v[i] = 0
			}
		}
		return v
	}
	bMin = cleanVec(bMin)
	bMax = cleanVec(bMax)

	rep := mnshReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Nets:      opts.Nets,
		Props:     opts.Props,
		Lamp:      opts.Lamp,
		Seed:      opts.Seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		MinY:      bMin[1],
		MaxY:      bMax[1],
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mnshWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshnetshed-*.tmp")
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

func mnshWriteGLB(outPath string, opts mnshOptions) (mnshReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mnshReport{}, errors.New("gen mesh netshed: output path is required")
	}

	built, rep, err := mnshBuildModel(opts)
	if err != nil {
		return mnshReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mnshReport{}, fmt.Errorf("gen mesh netshed: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mnshReport{}, fmt.Errorf("gen mesh netshed: mkdir: %w", err)
	}
	if err := mnshWriteFileAtomic(outPath, glbBytes); err != nil {
		return mnshReport{}, fmt.Errorf("gen mesh netshed: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
