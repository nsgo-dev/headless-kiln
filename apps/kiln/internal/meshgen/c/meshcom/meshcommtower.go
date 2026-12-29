package meshcom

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

var MeshcommtowerCommand = &clikit.Command{
	Name:    "meshcommtower",
	Summary: "Generate procedural sci-fi planetary relay comm tower, military tactical uplink mast, and deep-space subspace array GLBs (relay, tactical, subspace)",
	Define:  mctwrDefine,
}

const (
	mctwrDefaultStyle = "relay"
	mctwrDefaultSeed  = int64(1)
)

type mctwrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Dishes int
	Seed   int64
}

type mctwrReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Dishes      int        `json:"dishes"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mctwrResult struct {
	clikit.Result
	mctwrReport
}

func mctwrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		dishes  int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mctwrDefaultStyle, "comm tower `style`: relay, tactical, or subspace; kiln gen mesh radiotower makes broadcast, cell, guyed and military outpost towers")
	fs.Float64Var(&width, "width", 0, "base footprint `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "base footprint `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "total tower `height` in meters (0 uses style default)")
	fs.IntVar(&dishes, "dishes", 0, "number of primary dishes, phased panels, or gyroscopic emitter rings (0 uses style default, 1..6)")
	fs.Int64Var(&seed, "seed", mctwrDefaultSeed, "deterministic PRNG `seed` for antenna azimuth and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh commtower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh commtower needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mctwrValidStyle(style) {
			return clikit.Usagef("-style must be relay, tactical, or subspace, got %q", style)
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
		if dishes < 0 || dishes > 6 {
			return clikit.Usagef("-dishes must be 0 or in [1, 6], got %d", dishes)
		}

		opts := mctwrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Dishes: dishes,
			Seed:   seed,
		}

		rep, err := mctwrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mctwrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcommtower"},
			mctwrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, dishes=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Dishes,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mctwrValidStyle(s string) bool {
	switch s {
	case "relay", "tactical", "subspace":
		return true
	default:
		return false
	}
}

type mctwrConfig struct {
	style  string
	width  float64
	depth  float64
	height float64
	dishes int
	seed   int64
}

func mctwrDefaultsForStyle(style string) (width, depth, height float64, dishes int) {
	switch style {
	case "tactical":
		return 3.6, 3.6, 9.5, 3
	case "subspace":
		return 6.4, 6.4, 22.0, 3
	default: // relay
		return 5.0, 5.0, 18.0, 3
	}
}

func mctwrResolveConfig(opts mctwrOptions) (mctwrConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mctwrDefaultStyle
	}
	if !mctwrValidStyle(style) {
		return mctwrConfig{}, fmt.Errorf("gen mesh commtower: unknown style %q", style)
	}
	dw, dd, dh, dn := mctwrDefaultsForStyle(style)
	w, d, h, n := opts.Width, opts.Depth, opts.Height, opts.Dishes
	if w == 0 {
		w = dw
	}
	if d == 0 {
		d = dd
	}
	if h == 0 {
		h = dh
	}
	if n == 0 {
		n = dn
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
		return mctwrConfig{}, fmt.Errorf("gen mesh commtower: invalid width %v", w)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d <= 0 {
		return mctwrConfig{}, fmt.Errorf("gen mesh commtower: invalid depth %v", d)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h <= 0 {
		return mctwrConfig{}, fmt.Errorf("gen mesh commtower: invalid height %v", h)
	}
	if n < 1 || n > 6 {
		return mctwrConfig{}, fmt.Errorf("gen mesh commtower: dishes must be in [1, 6], got %d", n)
	}
	return mctwrConfig{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		dishes: n,
		seed:   opts.Seed,
	}, nil
}

// mctwrRNG is a deterministic SplitMix64 PRNG.
type mctwrRNG struct {
	state uint64
}

func mctwrNewRNG(seed int64) *mctwrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mctwrRNG{state: s}
}

func (r *mctwrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mctwrRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mctwrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mctwrVec3 struct {
	x, y, z float64
}

func mctwrAdd(a, b mctwrVec3) mctwrVec3           { return mctwrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mctwrSub(a, b mctwrVec3) mctwrVec3           { return mctwrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mctwrScale(a mctwrVec3, s float64) mctwrVec3 { return mctwrVec3{a.x * s, a.y * s, a.z * s} }

func mctwrCross(a, b mctwrVec3) mctwrVec3 {
	return mctwrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mctwrDot(a, b mctwrVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mctwrLen(a mctwrVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mctwrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mctwrUnit(a mctwrVec3) mctwrVec3 {
	nx, ny, nz := mctwrNormalize3(a.x, a.y, a.z)
	return mctwrVec3{nx, ny, nz}
}

func mctwrOrthoBasis(axis mctwrVec3) (mctwrVec3, mctwrVec3, mctwrVec3) {
	w := mctwrUnit(axis)
	ref := mctwrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mctwrVec3{1, 0, 0}
	}
	u := mctwrUnit(mctwrCross(ref, w))
	v := mctwrUnit(mctwrCross(w, u))
	return u, v, w
}

// mctwrSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mctwrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mctwrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mctwrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mctwrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mctwrSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mctwrSubmesh) addFlatQuad(p0, p1, p2, p3 mctwrVec3, uScale, vScale float64) {
	n := mctwrUnit(mctwrCross(mctwrSub(p1, p0), mctwrSub(p3, p0)))
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uScale, 0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, uScale, vScale)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, vScale)
	m.addQuad(i0, i1, i2, i3)
}

// addBox appends an axis-aligned box centered at c with full dimensions (sx, sy, sz).
func (m *mctwrSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addFlatQuad(mctwrVec3{x0, y0, z1}, mctwrVec3{x1, y0, z1}, mctwrVec3{x1, y1, z1}, mctwrVec3{x0, y1, z1}, sx, sy)
	// -Z back
	m.addFlatQuad(mctwrVec3{x1, y0, z0}, mctwrVec3{x0, y0, z0}, mctwrVec3{x0, y1, z0}, mctwrVec3{x1, y1, z0}, sx, sy)
	// +X right
	m.addFlatQuad(mctwrVec3{x1, y0, z1}, mctwrVec3{x1, y0, z0}, mctwrVec3{x1, y1, z0}, mctwrVec3{x1, y1, z1}, sz, sy)
	// -X left
	m.addFlatQuad(mctwrVec3{x0, y0, z0}, mctwrVec3{x0, y0, z1}, mctwrVec3{x0, y1, z1}, mctwrVec3{x0, y1, z0}, sz, sy)
	// +Y top
	m.addFlatQuad(mctwrVec3{x0, y1, z1}, mctwrVec3{x1, y1, z1}, mctwrVec3{x1, y1, z0}, mctwrVec3{x0, y1, z0}, sx, sz)
	// -Y bottom
	m.addFlatQuad(mctwrVec3{x0, y0, z0}, mctwrVec3{x1, y0, z0}, mctwrVec3{x1, y0, z1}, mctwrVec3{x0, y0, z1}, sx, sz)
}

// addOrientedBox appends a box centered at c with right-handed orthonormal basis (u, v, w) and full sizes (su, sv, sw).
func (m *mctwrSubmesh) addOrientedBox(c, u, v, w mctwrVec3, su, sv, sw float64) {
	if su <= 0 || sv <= 0 || sw <= 0 {
		return
	}
	u = mctwrUnit(u)
	v = mctwrUnit(v)
	w = mctwrUnit(mctwrCross(u, v))
	v = mctwrUnit(mctwrCross(w, u))

	hu, hv, hw := mctwrScale(u, su*0.5), mctwrScale(v, sv*0.5), mctwrScale(w, sw*0.5)
	pt := func(du, dv, dw float64) mctwrVec3 {
		return mctwrAdd(c, mctwrAdd(mctwrScale(hu, du), mctwrAdd(mctwrScale(hv, dv), mctwrScale(hw, dw))))
	}

	// +w face
	m.addFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), su, sv)
	// -w face
	m.addFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), su, sv)
	// +u face
	m.addFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), sw, sv)
	// -u face
	m.addFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), sw, sv)
	// +v face
	m.addFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), su, sw)
	// -v face
	m.addFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), su, sw)
}

// addCylinder appends a tapered cylinder or strut between p0 and p1 with radii r0 and r1.
func (m *mctwrSubmesh) addCylinder(p0, p1 mctwrVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mctwrSub(p1, p0)
	length := mctwrLen(axis)
	if length < 1e-6 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u, v, w := mctwrOrthoBasis(axis)
	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nz := dr / slopeLen
	nr := length / slopeLen

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mctwrAdd(mctwrScale(u, ca), mctwrScale(v, sa))
		n := mctwrUnit(mctwrAdd(mctwrScale(rad, nr), mctwrScale(w, nz)))

		q0 := mctwrAdd(p0, mctwrScale(rad, r0))
		q1 := mctwrAdd(p1, mctwrScale(rad, r1))
		m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, length)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		m.addQuad(a, c, d, b)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mctwrScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			q := mctwrAdd(p0, mctwrScale(mctwrAdd(mctwrScale(u, ca), mctwrScale(v, sa)), r0))
			m.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			q := mctwrAdd(p1, mctwrScale(mctwrAdd(mctwrScale(u, ca), mctwrScale(v, sa)), r1))
			m.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

// addFrustumY appends a vertical prism/frustum centered at (cx, cz) from y0 to y1 with radii r0..r1 and rotation offset.
func (m *mctwrSubmesh) addFrustumY(cx, cz, y0, y1, r0, r1 float64, segs int, rotOffset float64) {
	if y1 <= y0 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	h := y1 - y0
	dr := r0 - r1
	slope := math.Hypot(h, dr)
	ny := dr / slope
	nr := h / slope

	if segs <= 8 {
		// Flat-shaded faceted prism for crisp architectural edges.
		for i := 0; i < segs; i++ {
			a0 := rotOffset + float64(i)/float64(segs)*2*math.Pi
			a1 := rotOffset + float64(i+1)/float64(segs)*2*math.Pi
			p00 := mctwrVec3{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}
			p10 := mctwrVec3{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}
			p11 := mctwrVec3{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}
			p01 := mctwrVec3{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}
			// Note: angle increases CCW in XZ when viewed from +Y if using (cos, -sin);
			// with (cos, sin), increasing angle goes clockwise from +Y, so outward winding is p00 -> p01 -> p11 -> p10.
			m.addFlatQuad(p00, p01, p11, p10, h, r0)
		}
	} else {
		base := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := rotOffset + t*2*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, nz := ca*nr, sa*nr
			m.addVertex(cx+r0*ca, y0, cz+r0*sa, nx, ny, nz, t, 0)
			m.addVertex(cx+r1*ca, y1, cz+r1*sa, nx, ny, nz, t, h)
		}
		for i := 0; i < segs; i++ {
			a := base + uint32(2*i)
			b := a + 1
			c := a + 2
			d := a + 3
			m.addQuad(a, b, d, c)
		}
	}

	if r0 > 1e-6 {
		cIdx := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := rotOffset + float64(i)/float64(segs)*2*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r0*ca, y0, cz+r0*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
	if r1 > 1e-6 {
		cIdx := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := rotOffset + float64(i)/float64(segs)*2*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r1*ca, y1, cz+r1*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
}

// addSphere appends a UV sphere centered at c with radius r.
func (m *mctwrSubmesh) addSphere(c mctwrVec3, r float64, latSegs, lonSegs int) {
	if r <= 0 || latSegs < 3 || lonSegs < 4 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(lonSegs + 1)
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i) / float64(lonSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			m.addVertex(c.x+r*nx, c.y+r*ny, c.z+r*nz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + stride
			m.addQuad(a, a+1, b+1, b)
		}
	}
}

// addTorus appends an oriented torus in the (u, v) plane with normal w.
func (m *mctwrSubmesh) addTorus(c, u, v, w mctwrVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	u = mctwrUnit(u)
	v = mctwrUnit(v)
	w = mctwrUnit(mctwrCross(u, v))
	v = mctwrUnit(mctwrCross(w, u))

	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mctwrAdd(mctwrScale(u, ct), mctwrScale(v, st))
		ringCenter := mctwrAdd(c, mctwrScale(rad, majorR))
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mctwrUnit(mctwrAdd(mctwrScale(rad, cp), mctwrScale(w, sp)))
			p := mctwrAdd(ringCenter, mctwrScale(n, minorR))
			m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu*4, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			m.addQuad(a, b, b+1, a+1)
		}
	}
}

// addParabolicDish appends a solid double-walled parabolic reflector dish centered at vertex c and opening along aimDir.
func (m *mctwrSubmesh) addParabolicDish(c, aimDir mctwrVec3, radius, depth, thickness float64, segs, rings int) {
	if radius <= 0 || depth <= 0 || segs < 8 || rings < 2 {
		return
	}
	u, v, w := mctwrOrthoBasis(aimDir)
	stride := uint32(segs + 1)

	// Front concave surface.
	frontBase := uint32(len(m.positions))
	for j := 0; j <= rings; j++ {
		f := float64(j) / float64(rings)
		r := radius * f
		z := depth * f * f
		dzdr := 2 * depth * f / radius
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mctwrAdd(mctwrScale(u, ca), mctwrScale(v, sa))
			p := mctwrAdd(c, mctwrAdd(mctwrScale(rad, r), mctwrScale(w, z)))
			n := mctwrUnit(mctwrAdd(mctwrScale(rad, -dzdr), w))
			m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, 0.5+0.5*f*ca, 0.5+0.5*f*sa)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := frontBase + uint32(j)*stride + uint32(i)
			b := a + stride
			m.addQuad(a, b, b+1, a+1)
		}
	}

	// Back convex surface.
	backBase := uint32(len(m.positions))
	for j := 0; j <= rings; j++ {
		f := float64(j) / float64(rings)
		r := radius * f
		z := depth*f*f - thickness
		dzdr := 2 * depth * f / radius
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mctwrAdd(mctwrScale(u, ca), mctwrScale(v, sa))
			p := mctwrAdd(c, mctwrAdd(mctwrScale(rad, r), mctwrScale(w, z)))
			n := mctwrUnit(mctwrAdd(mctwrScale(rad, dzdr), mctwrScale(w, -1)))
			m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, 0.5+0.5*f*ca, 0.5+0.5*f*sa)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := backBase + uint32(j)*stride + uint32(i)
			b := a + stride
			m.addQuad(a, a+1, b+1, b)
		}
	}

	// Outer rim joining front and back edges.
	rimBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		tu := float64(i) / float64(segs)
		ang := tu * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mctwrAdd(mctwrScale(u, ca), mctwrScale(v, sa))
		pf := mctwrAdd(c, mctwrAdd(mctwrScale(rad, radius), mctwrScale(w, depth)))
		pb := mctwrAdd(c, mctwrAdd(mctwrScale(rad, radius), mctwrScale(w, depth-thickness)))
		m.addVertex(pb.x, pb.y, pb.z, rad.x, rad.y, rad.z, tu, 0)
		m.addVertex(pf.x, pf.y, pf.z, rad.x, rad.y, rad.z, tu, 1)
	}
	for i := 0; i < segs; i++ {
		a := rimBase + uint32(2*i)
		b := a + 1
		cIdx := a + 2
		d := a + 3
		m.addQuad(a, cIdx, d, b)
	}
}

// addHelixCable appends a coiled cable wrapping around a vertical cylinder.
func (m *mctwrSubmesh) addHelixCable(cx, cz, y0, y1, coilR, wireR, turns float64, steps int) {
	if steps < 8 || y1 <= y0 || coilR <= 0 || wireR <= 0 {
		return
	}
	prev := mctwrVec3{cx + coilR, y0, cz}
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := t * turns * 2 * math.Pi
		cur := mctwrVec3{
			x: cx + coilR*math.Cos(ang),
			y: y0 + (y1-y0)*t,
			z: cz + coilR*math.Sin(ang),
		}
		m.addCylinder(prev, cur, wireR, wireR, 6, false, false)
		prev = cur
	}
}

// mctwrMaterialSet holds distinct PBR material buckets for all three comm tower styles.
type mctwrMaterialSet struct {
	concrete     *mctwrSubmesh
	steel        *mctwrSubmesh
	steelDark    *mctwrSubmesh
	dishWhite    *mctwrSubmesh
	olive        *mctwrSubmesh
	safety       *mctwrSubmesh
	copper       *mctwrSubmesh
	beaconRed    *mctwrSubmesh
	emissiveCyan *mctwrSubmesh
	emissiveAmb  *mctwrSubmesh
}

func mctwrNewMaterialSet() *mctwrMaterialSet {
	return &mctwrMaterialSet{
		concrete:     &mctwrSubmesh{},
		steel:        &mctwrSubmesh{},
		steelDark:    &mctwrSubmesh{},
		dishWhite:    &mctwrSubmesh{},
		olive:        &mctwrSubmesh{},
		safety:       &mctwrSubmesh{},
		copper:       &mctwrSubmesh{},
		beaconRed:    &mctwrSubmesh{},
		emissiveCyan: &mctwrSubmesh{},
		emissiveAmb:  &mctwrSubmesh{},
	}
}

// mctwrBuildRelay constructs a colony outpost lattice truss comm tower with concrete plinth,
// armored base equipment shelter, multi-level parabolic dishes & microwave drums,
// maintenance catwalk, access ladder, lightning rod, and red aviation warning beacons.
func mctwrBuildRelay(ms *mctwrMaterialSet, cfg mctwrConfig, rng *mctwrRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	plinthH := math.Min(0.55, h*0.04)

	// 1. Stepped reinforced concrete foundation pad & corner anchor piers.
	ms.concrete.addBox(0, plinthH*0.5, 0, w, plinthH, d)
	ms.concrete.addBox(0, plinthH+0.12, 0, w*0.86, 0.24, d*0.86)
	baseY := plinthH + 0.24

	// 4 corner steel base plates with anchor bolts.
	legBaseX := w * 0.34
	legBaseZ := d * 0.34
	legTopX := math.Max(0.42, w*0.11)
	legTopZ := math.Max(0.42, d*0.11)
	towerTopY := h * 0.84
	mastTopY := h * 0.96

	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		px, pz := c[0]*legBaseX, c[1]*legBaseZ
		ms.concrete.addBox(px, baseY+0.14, pz, 0.62, 0.28, 0.62)
		ms.steelDark.addBox(px, baseY+0.30, pz, 0.46, 0.05, 0.46)
		for _, b := range corners {
			ms.steel.addCylinder(
				mctwrVec3{px + b[0]*0.16, baseY + 0.32, pz + b[1]*0.16},
				mctwrVec3{px + b[0]*0.16, baseY + 0.39, pz + b[1]*0.16},
				0.025, 0.025, 6, false, true,
			)
		}
	}

	// 2. Armored base equipment shelter tucked neatly inside the lower truss bay.
	shW := math.Min(w*0.56, 2.5)
	shD := math.Min(d*0.52, 2.2)
	shH := math.Min(h*0.16, 2.4)
	shY := baseY + shH*0.5
	ms.steelDark.addBox(0, shY, 0, shW, shH, shD)
	// Roof cap & armored overhang.
	ms.steel.addBox(0, baseY+shH+0.07, 0, shW+0.16, 0.14, shD+0.16)
	// Exterior vertical armor ribs.
	for i := -2; i <= 2; i++ {
		rx := float64(i) * (shW * 0.19)
		ms.steel.addBox(rx, shY, shD*0.5+0.03, 0.08, shH*0.88, 0.06)
		ms.steel.addBox(rx, shY, -shD*0.5-0.03, 0.08, shH*0.88, 0.06)
	}
	// Recessed blast door on +Z face with handle & status beacon.
	doorW, doorH := shW*0.36, shH*0.76
	ms.steel.addBox(0, baseY+doorH*0.5+0.06, shD*0.5+0.05, doorW, doorH, 0.06)
	ms.safety.addBox(doorW*0.36, baseY+doorH*0.5, shD*0.5+0.10, 0.05, 0.22, 0.05)
	ms.emissiveAmb.addBox(0, baseY+doorH+0.16, shD*0.5+0.06, 0.20, 0.07, 0.05)
	// Roof HVAC chiller unit.
	hvacW, hvacH, hvacD := shW*0.38, 0.42, shD*0.38
	ms.steel.addBox(shW*0.22, baseY+shH+0.14+hvacH*0.5, -shD*0.18, hvacW, hvacH, hvacD)
	ms.steelDark.addCylinder(
		mctwrVec3{shW * 0.22, baseY + shH + 0.14 + hvacH, -shD * 0.18},
		mctwrVec3{shW * 0.22, baseY + shH + 0.14 + hvacH + 0.08, -shD * 0.18},
		hvacW*0.32, hvacW*0.32, 12, false, true,
	)

	// 3. Four-legged tapered steel lattice truss tower with X-bracing.
	legStartY := baseY + 0.30
	legPos := func(corner [2]float64, t float64) mctwrVec3 {
		x := corner[0] * (legBaseX + (legTopX-legBaseX)*t)
		z := corner[1] * (legBaseZ + (legTopZ-legBaseZ)*t)
		y := legStartY + (towerTopY-legStartY)*t
		return mctwrVec3{x, y, z}
	}

	legR0 := math.Max(0.08, w*0.022)
	legR1 := math.Max(0.055, w*0.015)
	braceR := legR1 * 0.62
	bays := int(math.Max(5, math.Round((towerTopY-legStartY)/2.2)))

	for i := 0; i < 4; i++ {
		p0 := legPos(corners[i], 0)
		p1 := legPos(corners[i], 1)
		ms.steel.addCylinder(p0, p1, legR0, legR1, 8, true, true)
	}

	for b := 0; b < bays; b++ {
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		isSafetyBand := b == bays-1 || b == bays/2
		targetMat := ms.steel
		if isSafetyBand {
			targetMat = ms.safety
		}
		for f := 0; f < 4; f++ {
			cA := corners[f]
			cB := corners[(f+1)%4]
			a0, b0 := legPos(cA, t0), legPos(cB, t0)
			a1, b1 := legPos(cA, t1), legPos(cB, t1)

			// Horizontal girt at top of bay.
			targetMat.addCylinder(a1, b1, braceR*1.08, braceR*1.08, 6, false, false)
			// X-bracing on all faces (skip lower doorway bay on +Z front face for shelter access).
			if !(b == 0 && f == 2) {
				targetMat.addCylinder(a0, b1, braceR, braceR, 6, false, false)
				targetMat.addCylinder(b0, a1, braceR, braceR, 6, false, false)
			}
		}
		// Internal horizontal cross-tie every 2 bays.
		if b%2 == 1 {
			ms.steelDark.addCylinder(legPos(corners[0], t1), legPos(corners[2], t1), braceR*0.85, braceR*0.85, 6, false, false)
			ms.steelDark.addCylinder(legPos(corners[1], t1), legPos(corners[3], t1), braceR*0.85, braceR*0.85, 6, false, false)
		}
	}

	// 4. Central vertical waveguide & power conduit bundle running from shelter roof to crown.
	conduitOffsets := [3][2]float64{{-0.09, -0.05}, {0.09, -0.05}, {0, 0.09}}
	for _, off := range conduitOffsets {
		ms.copper.addCylinder(
			mctwrVec3{off[0], baseY + shH, off[1]},
			mctwrVec3{off[0], towerTopY, off[1]},
			0.036, 0.032, 8, true, true,
		)
	}
	for k := 1; k <= 5; k++ {
		cy := baseY + shH + (towerTopY-(baseY+shH))*float64(k)/6.0
		ms.steelDark.addFrustumY(0, 0, cy-0.04, cy+0.04, 0.16, 0.16, 8, 0)
	}

	// 5. Maintenance catwalk platform at ~68% tower height with handrails, knee braces, and access ladder.
	catT := 0.72
	catY := legStartY + (towerTopY-legStartY)*catT
	catHalfW := (legBaseX+(legTopX-legBaseX)*catT)*1.42 + 0.55
	catHalfD := (legBaseZ+(legTopZ-legBaseZ)*catT)*1.42 + 0.55
	ms.steelDark.addBox(0, catY, 0, catHalfW*2, 0.12, catHalfD*2)
	// Perimeter catwalk deck rim and safety toe-board.
	railH := 1.05
	for f := 0; f < 4; f++ {
		cA := corners[f]
		cB := corners[(f+1)%4]
		pA := mctwrVec3{cA[0] * catHalfW, catY + railH, cA[1] * catHalfD}
		pB := mctwrVec3{cB[0] * catHalfW, catY + railH, cB[1] * catHalfD}
		ms.safety.addCylinder(pA, pB, 0.03, 0.03, 6, true, true)
		ms.steel.addCylinder(
			mctwrVec3{pA.x, catY + railH*0.52, pA.z},
			mctwrVec3{pB.x, catY + railH*0.52, pB.z},
			0.022, 0.022, 6, false, false,
		)
		// Corner stanchions and intermediate posts.
		ms.steel.addCylinder(
			mctwrVec3{pA.x, catY + 0.06, pA.z},
			mctwrVec3{pA.x, catY + railH, pA.z},
			0.028, 0.028, 6, false, true,
		)
		mid := mctwrScale(mctwrAdd(pA, pB), 0.5)
		ms.steel.addCylinder(
			mctwrVec3{mid.x, catY + 0.06, mid.z},
			mctwrVec3{mid.x, catY + railH, mid.z},
			0.024, 0.024, 6, false, true,
		)
		// Under-deck diagonal knee braces back to truss legs.
		legBelow := legPos(cA, math.Max(0.1, catT-0.12))
		ms.steel.addCylinder(legBelow, mctwrVec3{pA.x * 0.88, catY - 0.04, pA.z * 0.88}, 0.038, 0.038, 6, false, false)
	}

	// Vertical safety ladder along the -X face up to the catwalk.
	ladX0 := -legBaseX - 0.25
	ladX1 := -catHalfW + 0.08
	ladZ := 0.22
	ms.steel.addCylinder(mctwrVec3{ladX0, baseY, -ladZ}, mctwrVec3{ladX1, catY + 0.8, -ladZ}, 0.022, 0.022, 6, true, true)
	ms.steel.addCylinder(mctwrVec3{ladX0, baseY, ladZ}, mctwrVec3{ladX1, catY + 0.8, ladZ}, 0.022, 0.022, 6, true, true)
	rungs := int(math.Max(8, (catY-baseY)/0.42))
	for i := 1; i <= rungs; i++ {
		t := float64(i) / float64(rungs)
		rx := ladX0 + (ladX1-ladX0)*t
		ry := baseY + (catY-baseY)*t
		ms.steel.addCylinder(mctwrVec3{rx, ry, -ladZ}, mctwrVec3{rx, ry, ladZ}, 0.015, 0.015, 6, false, false)
		if i%5 == 0 && ry > baseY+2.2 {
			ms.steelDark.addTorus(
				mctwrVec3{rx - 0.34, ry, 0},
				mctwrVec3{1, 0, 0}, mctwrVec3{0, 0, 1}, mctwrVec3{0, 1, 0},
				0.36, 0.018, 12, 6,
			)
		}
	}

	// 6. Multi-level parabolic dish antennas & cylindrical microwave drum transceivers.
	baseAz := rng.rangeF(0, 2*math.Pi)
	dishR := math.Min(1.35, math.Max(0.62, w*0.21))
	for i := 0; i < cfg.dishes; i++ {
		frac := 0.56 + 0.36*float64(i)/math.Max(1, float64(cfg.dishes))
		if cfg.dishes == 1 {
			frac = 0.84
		}
		dy := legStartY + (towerTopY-legStartY)*frac
		az := baseAz + float64(i)*(2*math.Pi/float64(cfg.dishes)) + rng.rangeF(-0.22, 0.22)
		elev := rng.rangeF(0.08, 0.32)
		dir := mctwrUnit(mctwrVec3{math.Cos(az) * math.Cos(elev), math.Sin(elev), math.Sin(az) * math.Cos(elev)})

		// Anchor radius on truss envelope.
		envR := (legBaseX + (legTopX-legBaseX)*frac) * 1.05
		mountP := mctwrVec3{math.Cos(az) * envR, dy, math.Sin(az) * envR}
		boomEnd := mctwrAdd(mountP, mctwrScale(mctwrVec3{math.Cos(az), 0, math.Sin(az)}, 0.55+dishR*0.35))
		ms.steelDark.addCylinder(mountP, boomEnd, 0.055, 0.048, 8, true, true)

		// Rear stiffening hub & elevation yoke.
		hubP := mctwrAdd(boomEnd, mctwrScale(dir, 0.08))
		ms.steelDark.addCylinder(boomEnd, mctwrAdd(boomEnd, mctwrScale(dir, 0.20)), dishR*0.24, dishR*0.18, 10, true, true)

		// Concave parabolic reflector dish.
		thisR := dishR * (1.0 - 0.12*float64(i)/math.Max(1, float64(cfg.dishes)))
		dishDepth := thisR * 0.36
		ms.dishWhite.addParabolicDish(hubP, dir, thisR, dishDepth, 0.045, 20, 6)

		// Feed horn receiver + 3 tripod support struts.
		u, v, _ := mctwrOrthoBasis(dir)
		feedP := mctwrAdd(hubP, mctwrScale(dir, dishDepth+thisR*0.42))
		ms.steelDark.addCylinder(mctwrAdd(feedP, mctwrScale(dir, -0.14)), feedP, 0.055, 0.032, 8, true, true)
		ms.copper.addSphere(mctwrAdd(feedP, mctwrScale(dir, -0.15)), 0.042, 6, 8)
		for s := 0; s < 3; s++ {
			sa := float64(s) * 2 * math.Pi / 3.0
			rimP := mctwrAdd(hubP, mctwrAdd(mctwrScale(mctwrAdd(mctwrScale(u, math.Cos(sa)), mctwrScale(v, math.Sin(sa))), thisR*0.86), mctwrScale(dir, dishDepth*0.74)))
			ms.steel.addCylinder(rimP, feedP, 0.014, 0.012, 6, false, false)
		}
	}

	// Secondary cylindrical microwave link drums opposite the primary dishes.
	for i := 0; i < 2; i++ {
		frac := 0.78 + float64(i)*0.12
		dy := legStartY + (towerTopY-legStartY)*frac
		az := baseAz + math.Pi*0.5 + float64(i)*math.Pi
		dir := mctwrUnit(mctwrVec3{math.Cos(az), 0.04, math.Sin(az)})
		envR := (legBaseX + (legTopX-legBaseX)*frac) * 1.05
		p0 := mctwrVec3{math.Cos(az) * envR, dy, math.Sin(az) * envR}
		p1 := mctwrAdd(p0, mctwrScale(dir, 0.45))
		ms.steelDark.addCylinder(p0, p1, 0.04, 0.04, 8, true, true)
		drumR := math.Min(0.42, dishR*0.45)
		ms.steel.addCylinder(p1, mctwrAdd(p1, mctwrScale(dir, 0.30)), drumR, drumR, 14, true, true)
		ms.dishWhite.addCylinder(mctwrAdd(p1, mctwrScale(dir, 0.30)), mctwrAdd(p1, mctwrScale(dir, 0.36)), drumR*0.95, drumR*0.88, 14, false, true)
	}

	// 7. Crown equipment ring, UHF dipole masts, lightning arrestor spire, and red aviation warning beacons.
	ms.steelDark.addBox(0, towerTopY+0.08, 0, legTopX*2.5, 0.16, legTopZ*2.5)
	// Central upper mast & lightning spire reaching exact height h.
	ms.steel.addCylinder(mctwrVec3{0, towerTopY + 0.14, 0}, mctwrVec3{0, mastTopY, 0}, 0.11, 0.045, 10, true, true)
	ms.copper.addCylinder(mctwrVec3{0, mastTopY, 0}, mctwrVec3{0, h, 0}, 0.032, 0.008, 8, false, true)

	// Dual side dipole whips on crown.
	for _, s := range []float64{-1, 1} {
		bx := s * (legTopX * 1.15)
		ms.steelDark.addCylinder(mctwrVec3{bx, towerTopY + 0.16, 0}, mctwrVec3{bx, towerTopY + (h-towerTopY)*0.55, 0}, 0.025, 0.012, 6, true, true)
		ms.copper.addSphere(mctwrVec3{bx, towerTopY + (h-towerTopY)*0.55, 0}, 0.035, 6, 8)
	}

	// Red aviation warning strobe beacons at mast top and mid-tower corners.
	beaconY := mastTopY - 0.16
	ms.steelDark.addTorus(mctwrVec3{0, beaconY, 0}, mctwrVec3{1, 0, 0}, mctwrVec3{0, 0, 1}, mctwrVec3{0, 1, 0}, 0.18, 0.018, 12, 6)
	ms.beaconRed.addSphere(mctwrVec3{0, beaconY, 0}, 0.13, 8, 12)
	for _, c := range [2][2]float64{{1, 1}, {-1, -1}} {
		mp := legPos(c, 0.52)
		ms.beaconRed.addSphere(mctwrAdd(mp, mctwrVec3{c[0] * 0.14, 0.05, c[1] * 0.14}), 0.075, 6, 10)
	}
}

// mctwrBuildTactical constructs a portable military telescoping field uplink mast with 4 splayed
// outrigger legs, rugged generator box, phased-array flat-panel transceivers, whip antennas, and olive housing.
func mctwrBuildTactical(ms *mctwrMaterialSet, cfg mctwrConfig, rng *mctwrRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	footR := math.Min(w, d) * 0.48

	// 1. Central armored tripod/quad-leg turret pedestal & 4 splayed telescoping outrigger legs.
	hubY := math.Min(1.15, h*0.14)
	ms.olive.addFrustumY(0, 0, 0.22, hubY, 0.42, 0.34, 8, math.Pi/8)
	ms.steelDark.addFrustumY(0, 0, 0.12, 0.24, 0.48, 0.44, 8, math.Pi/8)
	ms.steelDark.addFrustumY(0, 0, hubY, hubY+0.14, 0.36, 0.28, 12, 0)

	outAngles := [4]float64{math.Pi * 0.25, math.Pi * 0.75, math.Pi * 1.25, math.Pi * 1.75}
	footPts := [4]mctwrVec3{}
	for i, ang := range outAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		pTop := mctwrVec3{ca * 0.32, hubY * 0.86, sa * 0.32}
		pMid := mctwrVec3{ca * (footR * 0.62), hubY * 0.42, sa * (footR * 0.62)}
		pFoot := mctwrVec3{ca * footR, 0.08, sa * footR}
		footPts[i] = pFoot

		// Upper heavy sleeve + lower telescoping leg strut.
		ms.olive.addCylinder(pTop, pMid, 0.085, 0.075, 8, true, true)
		ms.steelDark.addCylinder(pMid, pFoot, 0.058, 0.048, 8, true, true)
		// Lower stabilizer strut back to pedestal base.
		ms.steelDark.addCylinder(mctwrVec3{ca * 0.40, 0.20, sa * 0.40}, pMid, 0.036, 0.032, 6, false, false)

		// Articulated ground footpad (grounded at y=0) + steel ground stake.
		ms.steelDark.addFrustumY(pFoot.x, pFoot.z, 0, 0.08, 0.24, 0.19, 10, 0)
		ms.steel.addCylinder(
			mctwrVec3{pFoot.x + ca*0.16, 0.02, pFoot.z + sa*0.16},
			mctwrVec3{pFoot.x + ca*0.24, 0.22, pFoot.z + sa*0.24},
			0.02, 0.015, 6, true, true,
		)
	}

	// 2. Rugged military field generator / battery power box on steel skid beside pedestal.
	genW := math.Min(1.05, w*0.30)
	genH := math.Min(0.76, h*0.10)
	genD := math.Min(0.68, d*0.22)
	genX := footR * 0.48
	genZ := 0.0
	// Skid rails grounded at y=0.
	ms.steelDark.addBox(genX, 0.04, genZ-genD*0.42, genW+0.14, 0.08, 0.07)
	ms.steelDark.addBox(genX, 0.04, genZ+genD*0.42, genW+0.14, 0.08, 0.07)
	// Olive generator housing.
	ms.olive.addBox(genX, 0.08+genH*0.5, genZ, genW, genH, genD)
	// Corner roll-cage bumpers.
	ms.steelDark.addBox(genX, 0.08+genH+0.03, genZ, genW+0.06, 0.06, genD+0.06)
	// Side louver vents & exhaust muffler pipe.
	for i := -2; i <= 2; i++ {
		ms.steelDark.addBox(genX+float64(i)*genW*0.15, 0.08+genH*0.58, genZ+genD*0.5+0.015, genW*0.10, genH*0.36, 0.03)
	}
	ms.steel.addCylinder(
		mctwrVec3{genX + genW*0.38, 0.08 + genH, genZ - genD*0.22},
		mctwrVec3{genX + genW*0.38, 0.08 + genH + 0.34, genZ - genD*0.22},
		0.038, 0.032, 8, false, true,
	)
	// Recessed control panel with amber LED indicator.
	ms.steelDark.addBox(genX-genW*0.5-0.015, 0.08+genH*0.56, genZ, 0.03, genH*0.46, genD*0.52)
	ms.emissiveAmb.addBox(genX-genW*0.5-0.032, 0.08+genH*0.66, genZ+genD*0.10, 0.02, 0.06, 0.09)
	// Heavy armored umbilical cable from generator to mast pedestal.
	ms.steelDark.addCylinder(
		mctwrVec3{genX - genW*0.45, 0.22, genZ},
		mctwrVec3{0.34, 0.32, 0},
		0.035, 0.035, 8, true, true,
	)

	// 3. Three-stage telescoping pneumatic mast with locking collars and coiled spiral data cable.
	mastBaseY := hubY + 0.12
	headY := h * 0.78
	stageSpan := headY - mastBaseY
	stages := [3]struct {
		y0, y1, r float64
		mat       *mctwrSubmesh
	}{
		{mastBaseY, mastBaseY + stageSpan*0.38, 0.15, ms.olive},
		{mastBaseY + stageSpan*0.38, mastBaseY + stageSpan*0.72, 0.115, ms.steelDark},
		{mastBaseY + stageSpan*0.72, headY, 0.082, ms.steel},
	}
	for _, st := range stages {
		st.mat.addFrustumY(0, 0, st.y0, st.y1, st.r, st.r*0.96, 12, 0)
		// Locking flange collar at top of each stage.
		ms.steelDark.addFrustumY(0, 0, st.y1-0.08, st.y1+0.06, st.r*1.32, st.r*1.28, 12, 0)
		ms.safety.addFrustumY(0, 0, st.y1-0.02, st.y1+0.02, st.r*1.36, st.r*1.36, 12, 0)
	}
	// Helical coiled tactical data cable wrapping around the telescoping mast.
	ms.steelDark.addHelixCable(0, 0, mastBaseY+0.15, headY-0.15, 0.19, 0.018, 9.5, 96)

	// Mid-mast guy-wire anchor collar & tensioned stabilizer cables to outrigger feet.
	guyY := mastBaseY + stageSpan*0.56
	ms.steelDark.addFrustumY(0, 0, guyY-0.05, guyY+0.05, 0.18, 0.18, 8, 0)
	for i, ang := range outAngles {
		pMast := mctwrVec3{math.Cos(ang) * 0.17, guyY, math.Sin(ang) * 0.17}
		pAnchor := mctwrAdd(footPts[i], mctwrVec3{0, 0.06, 0})
		ms.steel.addCylinder(pMast, pAnchor, 0.011, 0.011, 6, false, false)
	}

	// 4. Upper tactical equipment head: phased-array flat-panel transceivers + compact uplink dish.
	ms.olive.addFrustumY(0, 0, headY, headY+0.36, 0.22, 0.20, 8, math.Pi/8)
	baseAz := rng.rangeF(0, 2*math.Pi)
	panelW := math.Min(0.68, w*0.19)
	panelH := math.Min(0.95, h*0.11)
	panelT := 0.12

	for i := 0; i < cfg.dishes; i++ {
		az := baseAz + float64(i)*(2*math.Pi/float64(cfg.dishes))
		ca, sa := math.Cos(az), math.Sin(az)
		armP0 := mctwrVec3{ca * 0.18, headY + 0.18, sa * 0.18}
		armP1 := mctwrVec3{ca * 0.56, headY + 0.22, sa * 0.56}
		ms.steelDark.addCylinder(armP0, armP1, 0.036, 0.032, 8, true, true)

		if i == 0 {
			// Primary compact tactical parabolic uplink dish aimed upward.
			elev := rng.rangeF(0.28, 0.48)
			aim := mctwrUnit(mctwrVec3{ca * math.Cos(elev), math.Sin(elev), sa * math.Cos(elev)})
			dCenter := mctwrAdd(armP1, mctwrScale(aim, 0.06))
			dR := math.Min(0.62, w*0.18)
			ms.olive.addParabolicDish(dCenter, aim, dR, dR*0.35, 0.035, 18, 5)
			feed := mctwrAdd(dCenter, mctwrScale(aim, dR*0.62))
			ms.steelDark.addCylinder(dCenter, feed, 0.025, 0.018, 8, false, true)
			ms.copper.addSphere(feed, 0.036, 6, 8)
		} else {
			// Phased-array flat-panel tactical transceiver with beveled armor back & radome face.
			tilt := rng.rangeF(0.06, 0.18)
			fwd := mctwrUnit(mctwrVec3{ca * math.Cos(tilt), math.Sin(tilt), sa * math.Cos(tilt)})
			right := mctwrUnit(mctwrCross(mctwrVec3{0, 1, 0}, fwd))
			up := mctwrUnit(mctwrCross(fwd, right))

			cBox := mctwrAdd(armP1, mctwrScale(fwd, panelT*0.5))
			ms.olive.addOrientedBox(cBox, right, up, fwd, panelW, panelH, panelT)
			// Matte white radome emitter face plate.
			faceC := mctwrAdd(cBox, mctwrScale(fwd, panelT*0.5+0.015))
			ms.dishWhite.addOrientedBox(faceC, right, up, fwd, panelW*0.86, panelH*0.88, 0.03)
			// Protective vertical rub rails.
			for _, side := range []float64{-1, 1} {
				railC := mctwrAdd(cBox, mctwrScale(right, side*(panelW*0.5+0.02)))
				ms.steelDark.addOrientedBox(railC, right, up, fwd, 0.04, panelH*0.92, panelT*0.85)
			}
		}
	}

	// 5. Top sensor dome, spring-base whip antennas reaching height h, and low-vis amber/red beacon.
	domeY := headY + 0.36
	ms.steelDark.addFrustumY(0, 0, domeY, domeY+0.18, 0.16, 0.14, 12, 0)
	ms.dishWhite.addSphere(mctwrVec3{0, domeY + 0.18, 0}, 0.14, 8, 12)

	// Primary central tactical whip antenna reaching exact total height h.
	ms.steelDark.addCylinder(mctwrVec3{0, domeY + 0.30, 0}, mctwrVec3{0, domeY + 0.44, 0}, 0.028, 0.022, 8, true, true)
	ms.steel.addCylinder(mctwrVec3{0, domeY + 0.44, 0}, mctwrVec3{0, h, 0}, 0.016, 0.005, 6, false, true)

	// Three angled spring-base whip antennas around the head.
	for i := 0; i < 3; i++ {
		ang := baseAz + float64(i)*(2*math.Pi/3.0) + 0.4
		lean := rng.rangeF(0.14, 0.28)
		p0 := mctwrVec3{math.Cos(ang) * 0.20, domeY + 0.05, math.Sin(ang) * 0.20}
		whipLen := (h - domeY) * rng.rangeF(0.58, 0.82)
		p1 := mctwrAdd(p0, mctwrVec3{math.Cos(ang) * lean * whipLen, whipLen * 0.94, math.Sin(ang) * lean * whipLen})
		ms.steelDark.addCylinder(p0, mctwrAdd(p0, mctwrScale(mctwrSub(p1, p0), 0.10)), 0.022, 0.018, 6, true, true)
		ms.steel.addCylinder(p0, p1, 0.012, 0.004, 6, false, true)
	}

	// Tactical strobe beacon mounted on side bracket.
	bPos := mctwrVec3{-0.26, domeY + 0.22, 0}
	ms.steelDark.addCylinder(mctwrVec3{0, domeY + 0.12, 0}, bPos, 0.02, 0.02, 6, false, true)
	ms.beaconRed.addSphere(mctwrAdd(bPos, mctwrVec3{0, 0.06, 0}), 0.065, 6, 10)
}

// mctwrBuildSubspace constructs a towering deep-space quantum/subspace relay spire with
// tri-fin armored monolith pylon, rotating nested gyroscopic emitter rings, glowing plasma needle,
// and perimeter power conduits.
func mctwrBuildSubspace(ms *mctwrMaterialSet, cfg mctwrConfig, rng *mctwrRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	baseR := math.Min(w, d) * 0.48

	// 1. Hexagonal tiered armored foundation pad with glowing cyan energy trenches.
	padH1 := math.Min(0.42, h*0.025)
	padH2 := math.Min(0.36, h*0.022)
	ms.concrete.addFrustumY(0, 0, 0, padH1, baseR, baseR*0.92, 6, 0)
	ms.steelDark.addFrustumY(0, 0, padH1, padH1+padH2, baseR*0.76, baseR*0.66, 6, math.Pi/6)
	baseY := padH1 + padH2

	// Glowing perimeter power ring recessed into the foundation deck.
	ms.emissiveCyan.addTorus(
		mctwrVec3{0, padH1 + 0.03, 0},
		mctwrVec3{1, 0, 0}, mctwrVec3{0, 0, 1}, mctwrVec3{0, 1, 0},
		baseR*0.82, 0.045, 24, 6,
	)

	// 2. Central tapered hexagonal reactor spine & 3 sweeping armored monolith fins (120 deg apart).
	cradleY := h * 0.54
	focalY := h * 0.69
	ringOuterR := math.Min(baseR*0.72, h*0.13)

	ms.steelDark.addFrustumY(0, 0, baseY, cradleY, baseR*0.26, baseR*0.14, 6, 0)
	// Glowing vertical plasma core strips along spine flats.
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		p0 := mctwrVec3{math.Cos(ang) * baseR * 0.25, baseY + 0.3, math.Sin(ang) * baseR * 0.25}
		p1 := mctwrVec3{math.Cos(ang) * baseR * 0.14, cradleY - 0.2, math.Sin(ang) * baseR * 0.14}
		ms.emissiveCyan.addCylinder(p0, p1, 0.04, 0.028, 6, true, true)
	}

	// Tri-fin armored monolith pylons + perimeter power conduits arching from outer capacitor nodes.
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + math.Pi/6.0
		rad := mctwrVec3{math.Cos(ang), 0, math.Sin(ang)}
		side := mctwrVec3{-math.Sin(ang), 0, math.Cos(ang)}
		up := mctwrVec3{0, 1, 0}

		// Stepped tapered armored monolith fin built from 5 stacked swept armor plates.
		finSegs := 5
		for s := 0; s < finSegs; s++ {
			t0 := float64(s) / float64(finSegs)
			t1 := float64(s+1) / float64(finSegs)
			tm := 0.5 * (t0 + t1)
			segH := (cradleY - baseY) / float64(finSegs)
			yMid := baseY + (cradleY-baseY)*tm
			outreach := baseR * (0.64 - 0.34*tm)
			thick := baseR * (0.14 - 0.05*tm)
			cFin := mctwrAdd(mctwrVec3{0, yMid, 0}, mctwrScale(rad, outreach*0.5+baseR*0.10))
			ms.steelDark.addOrientedBox(cFin, side, up, rad, thick, segH*0.96, outreach)
			// Metallic armor trim flange on leading edge.
			edgeC := mctwrAdd(mctwrVec3{0, yMid, 0}, mctwrScale(rad, outreach+baseR*0.11))
			ms.steel.addOrientedBox(edgeC, side, up, rad, thick*0.55, segH*0.88, 0.12)
		}

		// Glowing cyan energy channel running up the outer face of each fin.
		ms.emissiveCyan.addCylinder(
			mctwrAdd(mctwrVec3{0, baseY + 0.4, 0}, mctwrScale(rad, baseR*0.72)),
			mctwrAdd(mctwrVec3{0, cradleY - 0.1, 0}, mctwrScale(rad, baseR*0.42)),
			0.048, 0.032, 6, true, true,
		)

		// Curved upper containment cradle arm arching around the gyroscopic emitter chamber.
		armP0 := mctwrAdd(mctwrVec3{0, cradleY - 0.2, 0}, mctwrScale(rad, baseR*0.36))
		armP1 := mctwrAdd(mctwrVec3{0, focalY - ringOuterR*0.45, 0}, mctwrScale(rad, ringOuterR*1.28))
		armP2 := mctwrAdd(mctwrVec3{0, focalY + ringOuterR*0.58, 0}, mctwrScale(rad, ringOuterR*1.12))
		armP3 := mctwrAdd(mctwrVec3{0, focalY + ringOuterR*0.96, 0}, mctwrScale(rad, ringOuterR*0.55))
		ms.steelDark.addCylinder(armP0, armP1, 0.22, 0.17, 8, true, true)
		ms.steelDark.addCylinder(armP1, armP2, 0.17, 0.14, 8, true, true)
		ms.steel.addCylinder(armP2, armP3, 0.13, 0.09, 8, true, true)
		// Glowing containment emitter pad facing inward toward focal core.
		ms.emissiveCyan.addSphere(mctwrAdd(armP1, mctwrScale(rad, -0.18)), 0.14, 6, 8)
		ms.emissiveCyan.addSphere(mctwrAdd(armP3, mctwrScale(rad, -0.12)), 0.11, 6, 8)

		// Perimeter power capacitor pylon & arching copper/cyan conduit between fins (offset +60 deg).
		cAng := ang + math.Pi/3.0
		cRad := mctwrVec3{math.Cos(cAng), 0, math.Sin(cAng)}
		pylonPos := mctwrScale(cRad, baseR*0.86)
		pylonH := math.Min(2.4, h*0.13)
		ms.steelDark.addFrustumY(pylonPos.x, pylonPos.z, padH1, padH1+pylonH, 0.34, 0.22, 6, 0)
		ms.emissiveCyan.addFrustumY(pylonPos.x, pylonPos.z, padH1+pylonH*0.45, padH1+pylonH*0.75, 0.28, 0.26, 6, 0)

		// Arched heavy power conduit from capacitor pylon into the central reactor spine.
		k0 := mctwrVec3{pylonPos.x, padH1 + pylonH, pylonPos.z}
		k1 := mctwrAdd(mctwrVec3{0, padH1 + pylonH + 1.1, 0}, mctwrScale(cRad, baseR*0.62))
		k2 := mctwrAdd(mctwrVec3{0, padH1 + pylonH + 1.5, 0}, mctwrScale(cRad, baseR*0.24))
		ms.copper.addCylinder(k0, k1, 0.085, 0.075, 8, true, true)
		ms.copper.addCylinder(k1, k2, 0.075, 0.075, 8, true, true)
		ms.steel.addSphere(k1, 0.12, 6, 8)
	}

	// 3. Rotating nested gyroscopic emitter rings around the focal core.
	focalCenter := mctwrVec3{0, focalY, 0}
	baseYaw := rng.rangeF(0, 2*math.Pi)
	for i := 0; i < cfg.dishes; i++ {
		t := float64(i) / math.Max(1, float64(cfg.dishes))
		rMaj := ringOuterR * (1.0 - 0.16*t)
		rMin := math.Max(0.055, ringOuterR*0.065*(1.0-0.12*t))

		// Distinct deterministic 3D orientation for each nested gyroscopic ring.
		tiltX := 0.35 + 0.52*float64(i) + rng.rangeF(-0.12, 0.12)
		yaw := baseYaw + float64(i)*1.05
		wAxis := mctwrUnit(mctwrVec3{
			math.Sin(tiltX) * math.Cos(yaw),
			math.Cos(tiltX),
			math.Sin(tiltX) * math.Sin(yaw),
		})
		uAxis, vAxis, _ := mctwrOrthoBasis(wAxis)

		// Outer armored ring body + inner glowing cyan plasma channel ring.
		ms.steel.addTorus(focalCenter, uAxis, vAxis, wAxis, rMaj, rMin, 28, 8)
		ms.emissiveCyan.addTorus(focalCenter, uAxis, vAxis, wAxis, rMaj-rMin*0.95, rMin*0.42, 24, 6)

		// 4 emitter field nodes evenly spaced around each ring.
		for n := 0; n < 4; n++ {
			na := float64(n) * math.Pi * 0.5
			dir := mctwrAdd(mctwrScale(uAxis, math.Cos(na)), mctwrScale(vAxis, math.Sin(na)))
			nodeP := mctwrAdd(focalCenter, mctwrScale(dir, rMaj))
			ms.steelDark.addOrientedBox(nodeP, dir, wAxis, mctwrCross(dir, wAxis), rMin*2.8, rMin*2.6, rMin*2.2)
		}
	}

	// Central glowing quantum plasma core inside the gyroscopic rings.
	coreR := math.Max(0.24, ringOuterR*0.26)
	ms.emissiveCyan.addSphere(focalCenter, coreR, 10, 16)
	ms.steelDark.addFrustumY(0, 0, cradleY-0.1, focalY-coreR*1.4, baseR*0.18, baseR*0.10, 6, 0)

	// 4. Towering glowing plasma needle / quantum resonance spire rising to exact height h.
	needleBaseY := focalY + coreR*1.15
	needleTipY := h
	ms.steelDark.addFrustumY(0, 0, needleBaseY, needleBaseY+(needleTipY-needleBaseY)*0.32, 0.20, 0.10, 6, 0)
	ms.emissiveCyan.addCylinder(
		mctwrVec3{0, needleBaseY + (needleTipY-needleBaseY)*0.28, 0},
		mctwrVec3{0, needleTipY, 0},
		0.082, 0.012, 10, true, true,
	)
	// Collared focusing rings stepping up the plasma needle.
	for k := 1; k <= 3; k++ {
		f := float64(k) / 4.0
		ry := needleBaseY + (needleTipY-needleBaseY)*(0.36+0.44*f)
		rr := (0.48 - 0.12*float64(k-1)) * math.Max(0.6, baseR/3.0)
		ms.steel.addTorus(mctwrVec3{0, ry, 0}, mctwrVec3{1, 0, 0}, mctwrVec3{0, 0, 1}, mctwrVec3{0, 1, 0}, rr, 0.038, 18, 6)
		ms.emissiveCyan.addTorus(mctwrVec3{0, ry, 0}, mctwrVec3{1, 0, 0}, mctwrVec3{0, 0, 1}, mctwrVec3{0, 1, 0}, rr*0.86, 0.018, 16, 6)
	}
	// Aviation warning strobe ring near the upper spire tip.
	ms.beaconRed.addSphere(mctwrVec3{0, needleTipY - 0.14, 0}, 0.075, 6, 10)
}

func mctwrBuild(opts mctwrOptions) (*scenemodel.Built, mctwrReport, error) {
	cfg, err := mctwrResolveConfig(opts)
	if err != nil {
		return nil, mctwrReport{}, err
	}
	rng := mctwrNewRNG(cfg.seed)
	ms := mctwrNewMaterialSet()

	switch cfg.style {
	case "tactical":
		mctwrBuildTactical(ms, cfg, rng)
	case "subspace":
		mctwrBuildSubspace(ms, cfg, rng)
	default:
		mctwrBuildRelay(ms, cfg, rng)
	}

	type mctwrMatDef struct {
		sub *mctwrSubmesh
		mat scenemodel.Material
	}
	matDefs := []mctwrMatDef{
		{
			sub: ms.concrete,
			mat: scenemodel.Material{
				Name:      "commtower_concrete",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.52, Z: 0.50, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.steel,
			mat: scenemodel.Material{
				Name:      "commtower_steel",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.61, Z: 0.65, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.72,
			},
		},
		{
			sub: ms.steelDark,
			mat: scenemodel.Material{
				Name:      "commtower_steel_dark",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.27, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.82,
			},
		},
		{
			sub: ms.dishWhite,
			mat: scenemodel.Material{
				Name:      "commtower_dish_white",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.87, Z: 0.89, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.olive,
			mat: scenemodel.Material{
				Name:      "commtower_olive",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.33, Z: 0.22, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.14,
			},
		},
		{
			sub: ms.safety,
			mat: scenemodel.Material{
				Name:      "commtower_safety",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.24, Z: 0.12, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.12,
			},
		},
		{
			sub: ms.copper,
			mat: scenemodel.Material{
				Name:      "commtower_copper",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.48, Z: 0.24, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.beaconRed,
			mat: scenemodel.Material{
				Name:      "commtower_beacon_red",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.15, Z: 0.10, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 2.6, Y: 0.22, Z: 0.12},
			},
		},
		{
			sub: ms.emissiveCyan,
			mat: scenemodel.Material{
				Name:      "commtower_emissive_cyan",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.86, Z: 0.98, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 0.35, Y: 2.2, Z: 2.8},
			},
		},
		{
			sub: ms.emissiveAmb,
			mat: scenemodel.Material{
				Name:      "commtower_emissive_amber",
				BaseColor: math3d.Vec4{X: 0.98, Y: 0.72, Z: 0.16, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 2.0, Y: 1.3, Z: 0.20},
			},
		},
	}

	// Ground mesh cleanly on y = 0 if any numerical offset occurred.
	minY := math.Inf(1)
	for _, def := range matDefs {
		for _, v := range def.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, def := range matDefs {
			for i := range def.sub.positions {
				def.sub.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("commtower")
	if err := root.AddChild(node); err != nil {
		return nil, mctwrReport{}, fmt.Errorf("gen mesh commtower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"commtower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "commtower",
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

	rep := mctwrReport{
		Style:       cfg.style,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Dishes:      cfg.dishes,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mctwrCleanVec3(bMin),
		BoundsMax:   mctwrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mctwrCleanVec3(v [3]float64) [3]float64 {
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

func mctwrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mctwr-*.tmp")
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

func mctwrWriteGLB(outPath string, opts mctwrOptions) (mctwrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mctwrReport{}, errors.New("gen mesh commtower: output path is required")
	}

	built, rep, err := mctwrBuild(opts)
	if err != nil {
		return mctwrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mctwrReport{}, fmt.Errorf("gen mesh commtower: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mctwrReport{}, fmt.Errorf("gen mesh commtower: mkdir: %w", err)
	}
	if err := mctwrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mctwrReport{}, fmt.Errorf("gen mesh commtower: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
