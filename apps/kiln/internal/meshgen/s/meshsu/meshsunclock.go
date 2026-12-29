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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshsunclockCommand = &clikit.Command{
	Name:    "meshsunclock",
	Summary: "Generate procedural monumental sun-clock GLBs (celestial, aztec, equatorial)",
	Define:  msncDefine,
}

const (
	msncDefaultStyle    = "celestial"
	msncDefaultWidth    = 3.2
	msncDefaultDepth    = 3.2
	msncDefaultHeight   = 3.6
	msncDefaultLatitude = 42.0
	msncDefaultSeed     = int64(42)

	msncMinLatitude = 15.0
	msncMaxLatitude = 70.0
)

type msncOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Latitude float64
	Seed     int64
}

type msncReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Latitude  float64    `json:"latitude"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msncResult struct {
	clikit.Result
	msncReport
}

func msncDefaultOptions() msncOptions {
	return msncOptions{
		Style:    msncDefaultStyle,
		Width:    msncDefaultWidth,
		Depth:    msncDefaultDepth,
		Height:   msncDefaultHeight,
		Latitude: msncDefaultLatitude,
		Seed:     msncDefaultSeed,
	}
}

func msncDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := msncDefaultOptions()
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		latitude float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "sun-clock `style`: celestial, aztec, or equatorial; kiln gen mesh sundial makes garden, Roman and plaza sundials")
	fs.Float64Var(&width, "width", defaults.Width, "overall monument width in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall monument depth in `metres` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall monument height in `metres` (> 0)")
	fs.Float64Var(&latitude, "latitude", defaults.Latitude, "polar gnomon / dial inclination `angle` in degrees (15..70)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for relief and ornament variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sunclock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sunclock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "celestial", "aztec", "equatorial":
		default:
			return clikit.Usagef("-style must be celestial, aztec, or equatorial, got %q", style)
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
		if math.IsNaN(latitude) || math.IsInf(latitude, 0) || latitude < msncMinLatitude || latitude > msncMaxLatitude {
			return clikit.Usagef("-latitude must be in [%.0f, %.0f], got %v", msncMinLatitude, msncMaxLatitude, latitude)
		}

		opts := msncOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Latitude: latitude,
			Seed:     seed,
		}

		rep, err := msncWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msncResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsunclock"},
			msncReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lat=%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Latitude,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// msncRNG is a deterministic SplitMix64 PRNG for repeatable geometric variation.
type msncRNG struct {
	state uint64
}

func msncNewRNG(seed int64) *msncRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msncRNG{state: s}
}

func (r *msncRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msncRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *msncRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type msncVec3 struct {
	x, y, z float64
}

func msncV(x, y, z float64) msncVec3 { return msncVec3{x: x, y: y, z: z} }

func (v msncVec3) add(o msncVec3) msncVec3 { return msncVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v msncVec3) sub(o msncVec3) msncVec3 { return msncVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v msncVec3) scale(s float64) msncVec3 {
	return msncVec3{v.x * s, v.y * s, v.z * s}
}
func (v msncVec3) dot(o msncVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v msncVec3) cross(o msncVec3) msncVec3 {
	return msncVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v msncVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v msncVec3) norm() msncVec3 {
	l := v.length()
	if l < 1e-12 {
		return msncVec3{0, 1, 0}
	}
	return msncVec3{v.x / l, v.y / l, v.z / l}
}

// msncMat3 stores an orthonormal 3x3 basis as three columns (right, up, forward).
type msncMat3 struct {
	c0, c1, c2 msncVec3
}

func msncMatIdentity() msncMat3 {
	return msncMat3{
		c0: msncV(1, 0, 0),
		c1: msncV(0, 1, 0),
		c2: msncV(0, 0, 1),
	}
}

func msncMatRotX(rad float64) msncMat3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return msncMat3{
		c0: msncV(1, 0, 0),
		c1: msncV(0, c, s),
		c2: msncV(0, -s, c),
	}
}

func msncMatRotY(rad float64) msncMat3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return msncMat3{
		c0: msncV(c, 0, -s),
		c1: msncV(0, 1, 0),
		c2: msncV(s, 0, c),
	}
}

func msncMatRotZ(rad float64) msncMat3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return msncMat3{
		c0: msncV(c, s, 0),
		c1: msncV(-s, c, 0),
		c2: msncV(0, 0, 1),
	}
}

func (m msncMat3) mulVec(v msncVec3) msncVec3 {
	return msncVec3{
		x: m.c0.x*v.x + m.c1.x*v.y + m.c2.x*v.z,
		y: m.c0.y*v.x + m.c1.y*v.y + m.c2.y*v.z,
		z: m.c0.z*v.x + m.c1.z*v.y + m.c2.z*v.z,
	}
}

func (m msncMat3) mul(o msncMat3) msncMat3 {
	return msncMat3{
		c0: m.mulVec(o.c0),
		c1: m.mulVec(o.c1),
		c2: m.mulVec(o.c2),
	}
}

func msncBasisFromY(up msncVec3) msncMat3 {
	y := up.norm()
	ref := msncV(0, 0, 1)
	if math.Abs(y.dot(ref)) > 0.95 {
		ref = msncV(1, 0, 0)
	}
	x := ref.cross(y).norm()
	z := x.cross(y).norm()
	return msncMat3{c0: x, c1: y, c2: z}
}

// msncMesh accumulates indexed triangle geometry for a single PBR material bucket.
type msncMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msncBuckets struct {
	stone     *msncMesh
	stoneTrim *msncMesh
	brass     *msncMesh
	bronze    *msncMesh
	iron      *msncMesh
	inlay     *msncMesh
	accent    *msncMesh
}

func msncNewBuckets() *msncBuckets {
	return &msncBuckets{
		stone:     &msncMesh{},
		stoneTrim: &msncMesh{},
		brass:     &msncMesh{},
		bronze:    &msncMesh{},
		iron:      &msncMesh{},
		inlay:     &msncMesh{},
		accent:    &msncMesh{},
	}
}

func (b *msncBuckets) all() []*msncMesh {
	return []*msncMesh{b.stone, b.stoneTrim, b.brass, b.bronze, b.iron, b.inlay, b.accent}
}

func (m *msncMesh) addVert(p, n msncVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msncMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msncMesh) addQuad(p0, p1, p2, p3, n msncVec3, u0, v0, u1, v1 float64) {
	i0 := m.addVert(p0, n, u0, v0)
	i1 := m.addVert(p1, n, u1, v0)
	i2 := m.addVert(p2, n, u1, v1)
	i3 := m.addVert(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

// msncAddBox adds an oriented rectangular box centered at center with full extents (wx, wy, wz).
func msncAddBox(m *msncMesh, center msncVec3, rot msncMat3, wx, wy, wz float64) {
	hx, hy, hz := wx*0.5, wy*0.5, wz*0.5
	pt := func(lx, ly, lz float64) msncVec3 {
		return center.add(rot.mulVec(msncV(lx, ly, lz)))
	}
	dir := func(lx, ly, lz float64) msncVec3 {
		return rot.mulVec(msncV(lx, ly, lz)).norm()
	}

	// +Z front
	m.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), dir(0, 0, 1), 0, 0, wx, wy)
	// -Z back
	m.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), dir(0, 0, -1), 0, 0, wx, wy)
	// +X right
	m.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), dir(1, 0, 0), 0, 0, wz, wy)
	// -X left
	m.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), dir(-1, 0, 0), 0, 0, wz, wy)
	// +Y top
	m.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), dir(0, 1, 0), 0, 0, wx, wz)
	// -Y bottom
	m.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), dir(0, -1, 0), 0, 0, wx, wz)
}

// msncAddFrustum adds a vertical N-sided frustum/prism from y0 (radius r0) to y1 (radius r1).
func msncAddFrustum(m *msncMesh, center msncVec3, rot msncMat3, r0, r1, y0, y1 float64, segs int, phase float64, flat bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	nySlope := dr / slopeLen
	nrSlope := dy / slopeLen

	xf := func(lx, ly, lz float64) msncVec3 {
		return center.add(rot.mulVec(msncV(lx, ly, lz)))
	}
	xfDir := func(lx, ly, lz float64) msncVec3 {
		return rot.mulVec(msncV(lx, ly, lz)).norm()
	}

	for i := 0; i < segs; i++ {
		a0 := phase + float64(i)*2*math.Pi/float64(segs)
		a1 := phase + float64(i+1)*2*math.Pi/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := xf(r0*c0, y0, r0*s0)
		p10 := xf(r0*c1, y0, r0*s1)
		p11 := xf(r1*c1, y1, r1*s1)
		p01 := xf(r1*c0, y1, r1*s0)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		if flat {
			am := 0.5 * (a0 + a1)
			n := xfDir(math.Cos(am)*nrSlope, nySlope, math.Sin(am)*nrSlope)
			// Outward winding: looking from outside, a0 -> a1 moves clockwise around +Y (since z=sin), so verify cross product.
			// Cross(p10-p00, p01-p00) for z=sin, x=cos:
			// p10-p00 ~ (-sin, 0, cos), p01-p00 ~ (0, 1, 0), cross = (-cos, 0, -sin) inward!
			// So outward winding is (p00, p01, p11, p10).
			m.addQuad(p00, p01, p11, p10, n, u0, 0, u1, dy)
		} else {
			n0 := xfDir(c0*nrSlope, nySlope, s0*nrSlope)
			n1 := xfDir(c1*nrSlope, nySlope, s1*nrSlope)
			i0 := m.addVert(p00, n0, u0, 0)
			i1 := m.addVert(p01, n0, u0, dy)
			i2 := m.addVert(p11, n1, u1, dy)
			i3 := m.addVert(p10, n1, u1, 0)
			m.addTri(i0, i1, i2)
			m.addTri(i0, i2, i3)
		}
	}

	// Top cap (+Y)
	if r1 > 1e-6 {
		nTop := xfDir(0, 1, 0)
		cTop := m.addVert(xf(0, y1, 0), nTop, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := phase + float64(i)*2*math.Pi/float64(segs)
			a1 := phase + float64(i+1)*2*math.Pi/float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.addVert(xf(r1*c0, y1, r1*s0), nTop, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.addVert(xf(r1*c1, y1, r1*s1), nTop, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(cTop, v1, v0)
		}
	}

	// Bottom cap (-Y)
	if r0 > 1e-6 {
		nBot := xfDir(0, -1, 0)
		cBot := m.addVert(xf(0, y0, 0), nBot, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := phase + float64(i)*2*math.Pi/float64(segs)
			a1 := phase + float64(i+1)*2*math.Pi/float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.addVert(xf(r0*c0, y0, r0*s0), nBot, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.addVert(xf(r0*c1, y0, r0*s1), nBot, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(cBot, v0, v1)
		}
	}
}

// msncAddCylinder adds a cylinder/frustum connecting p0 (radius r0) to p1 (radius r1).
func msncAddCylinder(m *msncMesh, p0, p1 msncVec3, r0, r1 float64, segs int) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-7 {
		return
	}
	rot := msncBasisFromY(axis)
	msncAddFrustum(m, p0, rot, r0, r1, 0, length, segs, 0, false)
}

// msncAddCone adds a cone/pyramid from base center p0 (radius r) to apex p1.
func msncAddCone(m *msncMesh, p0, p1 msncVec3, r float64, segs int, flat bool) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-7 {
		return
	}
	rot := msncBasisFromY(axis)
	msncAddFrustum(m, p0, rot, r, 0, 0, length, segs, 0, flat)
}

// msncAddSphere adds a UV sphere at center with radius r.
func msncAddSphere(m *msncMesh, center msncVec3, r float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][]uint32, latSegs+1)
	for iy := 0; iy <= latSegs; iy++ {
		v := float64(iy) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[iy] = make([]uint32, lonSegs+1)
		for ix := 0; ix <= lonSegs; ix++ {
			u := float64(ix) / float64(lonSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := msncV(sp*ct, cp, sp*st)
			p := center.add(n.scale(r))
			grid[iy][ix] = m.addVert(p, n, u, v)
		}
	}
	for iy := 0; iy < latSegs; iy++ {
		for ix := 0; ix < lonSegs; ix++ {
			a := grid[iy][ix]
			b := grid[iy+1][ix]
			c := grid[iy+1][ix+1]
			d := grid[iy][ix+1]
			if iy != 0 {
				m.addTri(a, d, b)
			}
			if iy != latSegs-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// msncAddArcBand adds a rectangular-section annular arc lying in the local XZ plane (normal along local Y).
// Angles a0..a1 are in radians around local +Y.
func msncAddArcBand(m *msncMesh, center msncVec3, rot msncMat3, rInner, rOuter, thickness, a0, a1 float64, segs int, capEnds bool) {
	if segs < 3 || rOuter <= rInner || thickness <= 0 {
		return
	}
	hy := thickness * 0.5
	xf := func(lx, ly, lz float64) msncVec3 {
		return center.add(rot.mulVec(msncV(lx, ly, lz)))
	}
	xfDir := func(lx, ly, lz float64) msncVec3 {
		return rot.mulVec(msncV(lx, ly, lz)).norm()
	}

	nTop := xfDir(0, 1, 0)
	nBot := xfDir(0, -1, 0)

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		ang0 := a0 + (a1-a0)*t0
		ang1 := a0 + (a1-a0)*t1
		c0, s0 := math.Cos(ang0), math.Sin(ang0)
		c1, s1 := math.Cos(ang1), math.Sin(ang1)

		// Outer vertices
		o0b := xf(rOuter*c0, -hy, rOuter*s0)
		o1b := xf(rOuter*c1, -hy, rOuter*s1)
		o1t := xf(rOuter*c1, hy, rOuter*s1)
		o0t := xf(rOuter*c0, hy, rOuter*s0)
		// Inner vertices
		i0b := xf(rInner*c0, -hy, rInner*s0)
		i1b := xf(rInner*c1, -hy, rInner*s1)
		i1t := xf(rInner*c1, hy, rInner*s1)
		i0t := xf(rInner*c0, hy, rInner*s0)

		// Outer rim (smooth radial normals)
		no0 := xfDir(c0, 0, s0)
		no1 := xfDir(c1, 0, s1)
		vo0 := m.addVert(o0b, no0, t0, 0)
		vo1 := m.addVert(o0t, no0, t0, 1)
		vo2 := m.addVert(o1t, no1, t1, 1)
		vo3 := m.addVert(o1b, no1, t1, 0)
		m.addTri(vo0, vo1, vo2)
		m.addTri(vo0, vo2, vo3)

		// Inner rim (inward radial normals)
		ni0 := xfDir(-c0, 0, -s0)
		ni1 := xfDir(-c1, 0, -s1)
		vi0 := m.addVert(i0b, ni0, t0, 0)
		vi1 := m.addVert(i1b, ni1, t1, 0)
		vi2 := m.addVert(i1t, ni1, t1, 1)
		vi3 := m.addVert(i0t, ni0, t0, 1)
		m.addTri(vi0, vi1, vi2)
		m.addTri(vi0, vi2, vi3)

		// Top face (+Y)
		m.addQuad(i0t, i1t, o1t, o0t, nTop, t0, 0, t1, 1)
		// Bottom face (-Y)
		m.addQuad(o0b, o1b, i1b, i0b, nBot, t0, 0, t1, 1)
	}

	if capEnds {
		// Start cap at a0
		c0, s0 := math.Cos(a0), math.Sin(a0)
		nStart := xfDir(s0, 0, -c0)
		m.addQuad(
			xf(rInner*c0, -hy, rInner*s0),
			xf(rInner*c0, hy, rInner*s0),
			xf(rOuter*c0, hy, rOuter*s0),
			xf(rOuter*c0, -hy, rOuter*s0),
			nStart, 0, 0, 1, 1,
		)
		// End cap at a1
		c1, s1 := math.Cos(a1), math.Sin(a1)
		nEnd := xfDir(-s1, 0, c1)
		m.addQuad(
			xf(rOuter*c1, -hy, rOuter*s1),
			xf(rOuter*c1, hy, rOuter*s1),
			xf(rInner*c1, hy, rInner*s1),
			xf(rInner*c1, -hy, rInner*s1),
			nEnd, 0, 0, 1, 1,
		)
	}
}

// msncAddBandRing adds a full 360-degree rectangular-section ring in the local XZ plane.
func msncAddBandRing(m *msncMesh, center msncVec3, rot msncMat3, rInner, rOuter, thickness float64, segs int) {
	msncAddArcBand(m, center, rot, rInner, rOuter, thickness, 0, 2*math.Pi, segs, false)
}

// msncAddTorus adds a circular-section torus lying in the local XZ plane.
func msncAddTorus(m *msncMesh, center msncVec3, rot msncMat3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 4 {
		minSegs = 4
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := msncV(r*ct, minorR*sp, r*st)
			ln := msncV(cp*ct, sp, cp*st)
			p := center.add(rot.mulVec(lp))
			n := rot.mulVec(ln).norm()
			grid[i][j] = m.addVert(p, n, u*4, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, d, b)
			m.addTri(b, d, c)
		}
	}
}

// msncAddGear adds a toothed mechanical gear lying in the local XZ plane.
func msncAddGear(m *msncMesh, center msncVec3, rot msncMat3, pitchR, thickness float64, teeth, spokes int) {
	if teeth < 6 {
		teeth = 6
	}
	innerR := pitchR * 0.72
	hubR := pitchR * 0.28
	msncAddBandRing(m, center, rot, innerR, pitchR*0.92, thickness, teeth*2)
	msncAddFrustum(m, center, rot, hubR, hubR, -thickness*0.65, thickness*0.65, 16, 0, false)

	toothDepth := pitchR * 0.16
	toothWidth := (2 * math.Pi * pitchR / float64(teeth)) * 0.44
	for i := 0; i < teeth; i++ {
		ang := float64(i) * 2 * math.Pi / float64(teeth)
		tr := rot.mul(msncMatRotY(ang))
		tCenter := center.add(tr.mulVec(msncV(pitchR*0.92+toothDepth*0.45, 0, 0)))
		msncAddBox(m, tCenter, tr, toothDepth, thickness*0.92, toothWidth)
	}

	if spokes < 3 {
		spokes = 4
	}
	spokeLen := innerR - hubR + pitchR*0.08
	spokeMid := hubR + (innerR-hubR)*0.5
	for i := 0; i < spokes; i++ {
		ang := float64(i) * 2 * math.Pi / float64(spokes)
		sr := rot.mul(msncMatRotY(ang))
		sCenter := center.add(sr.mulVec(msncV(spokeMid, 0, 0)))
		msncAddBox(m, sCenter, sr, spokeLen, thickness*0.55, pitchR*0.10)
	}
}

// msncBuildCelestial builds a grand palace plaza marble & gilded-bronze armillary sun-clock monument.
func msncBuildCelestial(b *msncBuckets, rng *msncRNG, opts msncOptions) {
	id := msncMatIdentity()
	octPhase := math.Pi / 8.0

	// 1. Three-tier octagonal stepped marble pedestal with dark slate risers.
	msncAddFrustum(b.stone, msncV(0, 0, 0), id, 1.56, 1.52, 0.00, 0.16, 8, octPhase, true)
	msncAddFrustum(b.stoneTrim, msncV(0, 0, 0), id, 1.48, 1.48, 0.16, 0.20, 8, octPhase, true)
	msncAddFrustum(b.stone, msncV(0, 0, 0), id, 1.32, 1.28, 0.20, 0.36, 8, octPhase, true)
	msncAddFrustum(b.stoneTrim, msncV(0, 0, 0), id, 1.24, 1.24, 0.36, 0.40, 8, octPhase, true)
	msncAddFrustum(b.stone, msncV(0, 0, 0), id, 1.08, 1.05, 0.40, 0.56, 8, octPhase, true)
	msncAddBandRing(b.brass, msncV(0, 0.565, 0), id, 0.96, 1.01, 0.025, 32)

	// 2. Raised 8-point cardinal compass rose & 12 inlaid hour-marker plaques on the terrace.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		dir := msncV(math.Cos(ang), 0, math.Sin(ang))
		isCardinal := i%2 == 0
		rStart := 0.46
		rTip := 0.96
		mat := b.brass
		w := 0.075
		if !isCardinal {
			rTip = 0.80
			mat = b.bronze
			w = 0.055
		}
		p0 := msncV(dir.x*rStart, 0.575, dir.z*rStart)
		p1 := msncV(dir.x*rTip, 0.575, dir.z*rTip)
		msncAddCone(mat, p0, p1, w, 4, true)
		if isCardinal {
			rot := msncMatRotY(ang)
			msncAddBox(b.inlay, msncV(dir.x*0.86, 0.585, dir.z*0.86), rot, 0.08, 0.025, 0.08)
		}
	}

	for i := 0; i < 12; i++ {
		ang := float64(i) * 2 * math.Pi / 12.0
		rot := msncMatRotY(ang)
		c := msncV(math.Cos(ang)*0.82, 0.575, math.Sin(ang)*0.82)
		msncAddBox(b.brass, c, rot, 0.14, 0.02, 0.07)
		msncAddBox(b.inlay, c.add(msncV(0, 0.012, 0)), rot, 0.11, 0.014, 0.048)
	}

	// 3. Central fluted octagonal marble baluster plinth with bronze collars & capital.
	msncAddFrustum(b.stoneTrim, msncV(0, 0, 0), id, 0.50, 0.44, 0.56, 0.68, 8, octPhase, true)
	msncAddTorus(b.bronze, msncV(0, 0.69, 0), id, 0.41, 0.032, 28, 10)
	msncAddFrustum(b.stone, msncV(0, 0, 0), id, 0.36, 0.32, 0.68, 1.48, 8, octPhase, true)
	for i := 0; i < 8; i++ {
		ang := octPhase + float64(i)*math.Pi/4.0
		p0 := msncV(math.Cos(ang)*0.35, 0.72, math.Sin(ang)*0.35)
		p1 := msncV(math.Cos(ang)*0.31, 1.44, math.Sin(ang)*0.31)
		msncAddCylinder(b.stoneTrim, p0, p1, 0.028, 0.024, 8)
	}
	msncAddTorus(b.brass, msncV(0, 1.48, 0), id, 0.34, 0.028, 28, 10)
	msncAddFrustum(b.stone, msncV(0, 0, 0), id, 0.36, 0.48, 1.48, 1.62, 16, 0, false)
	msncAddFrustum(b.stoneTrim, msncV(0, 0, 0), id, 0.50, 0.50, 1.62, 1.68, 16, 0, false)

	// 4. Armillary cradle brackets rising from capital to outer meridian ring.
	sphereCenter := msncV(0, 2.52, 0)
	outerR := 0.78
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		pBase := msncV(math.Cos(ang)*0.34, 1.68, math.Sin(ang)*0.34)
		pMid := msncV(math.Cos(ang)*0.48, 1.88, math.Sin(ang)*0.48)
		pTop := msncV(math.Cos(ang)*0.22, 1.76, math.Sin(ang)*0.22)
		msncAddCylinder(b.bronze, pBase, pMid, 0.032, 0.026, 10)
		msncAddCylinder(b.brass, pMid, sphereCenter.add(msncV(math.Cos(ang)*0.22, -outerR+0.05, math.Sin(ang)*0.22)), 0.024, 0.020, 10)
		msncAddSphere(b.brass, pTop, 0.032, 8, 10)
	}
	// Central bronze socket collar under the outer meridian ring
	msncAddFrustum(b.iron, msncV(0, 0, 0), id, 0.14, 0.10, 1.68, 1.78, 16, 0, false)

	// 5. Intersecting Armillary Meridian, Equatorial Zodiac, Ecliptic, Colure & Tropic Rings.
	// Outer Meridian Ring (vertical in YZ plane -> normal along X)
	meridianRot := msncMatRotZ(math.Pi / 2.0)
	msncAddBandRing(b.bronze, sphereCenter, meridianRot, outerR-0.065, outerR, 0.052, 48)
	msncAddBandRing(b.brass, sphereCenter, meridianRot, outerR-0.018, outerR+0.012, 0.024, 48)

	// Equatorial plane is tilted around X so polar axis inclines at opts.Latitude above +Z horizon.
	// Polar axis in YZ plane: (0, sin(lat), cos(lat)).
	latRad := opts.Latitude * math.Pi / 180.0
	eqTilt := msncMatRotX(math.Pi/2.0 - latRad)
	eqR := outerR - 0.075
	msncAddBandRing(b.brass, sphereCenter, eqTilt, eqR-0.055, eqR, 0.11, 48)
	msncAddBandRing(b.bronze, sphereCenter, eqTilt, eqR-0.068, eqR-0.055, 0.125, 48)

	// 12 raised zodiac bosses around the equatorial band
	zodiacJitter := rng.rangeFloat(-0.04, 0.04)
	for i := 0; i < 12; i++ {
		ang := zodiacJitter + float64(i)*2*math.Pi/12.0
		localDir := msncV(math.Cos(ang), 0, math.Sin(ang))
		bossPos := sphereCenter.add(eqTilt.mulVec(localDir.scale(eqR + 0.01)))
		bossRot := eqTilt.mul(msncMatRotY(ang))
		msncAddBox(b.inlay, bossPos, bossRot, 0.028, 0.062, 0.062)
		msncAddBox(b.brass, bossPos, bossRot, 0.020, 0.078, 0.078)
	}

	// Ecliptic Ring tilted 23.5 deg relative to equatorial plane
	eclipticRot := eqTilt.mul(msncMatRotZ(23.5 * math.Pi / 180.0))
	msncAddBandRing(b.brass, sphereCenter, eclipticRot, eqR-0.095, eqR-0.060, 0.042, 44)

	// Inner Colure Rings (two perpendicular rings passing through the poles)
	colure1 := eqTilt.mul(msncMatRotX(math.Pi / 2.0))
	colure2 := eqTilt.mul(msncMatRotZ(math.Pi / 2.0))
	msncAddBandRing(b.bronze, sphereCenter, colure1, eqR-0.145, eqR-0.115, 0.026, 40)
	msncAddBandRing(b.bronze, sphereCenter, colure2, eqR-0.145, eqR-0.115, 0.026, 40)

	// Tropic of Cancer & Tropic of Capricorn parallel rings
	tropicOffset := eqR * 0.36
	tropicR := math.Sqrt(math.Max(0.05, (eqR-0.12)*(eqR-0.12)-tropicOffset*tropicOffset))
	poleDir := eqTilt.mulVec(msncV(0, 1, 0)).norm()
	msncAddTorus(b.brass, sphereCenter.add(poleDir.scale(tropicOffset)), eqTilt, tropicR, 0.016, 36, 8)
	msncAddTorus(b.brass, sphereCenter.add(poleDir.scale(-tropicOffset)), eqTilt, tropicR, 0.016, 36, 8)

	// 6. Piercing Arrow Gnomon along the polar axis + Central Radiant Sun Core.
	tailPos := sphereCenter.add(poleDir.scale(-outerR - 0.36))
	tipBase := sphereCenter.add(poleDir.scale(outerR + 0.24))
	tipApex := sphereCenter.add(poleDir.scale(outerR + 0.56))
	msncAddCylinder(b.brass, tailPos, tipBase, 0.022, 0.018, 12)
	msncAddCone(b.brass, tipBase, tipApex, 0.068, 4, true)
	// Iron collar sleeves where gnomon pierces outer meridian
	msncAddCylinder(b.iron, sphereCenter.add(poleDir.scale(outerR-0.07)), sphereCenter.add(poleDir.scale(outerR+0.05)), 0.040, 0.036, 12)
	msncAddCylinder(b.iron, sphereCenter.add(poleDir.scale(-outerR-0.05)), sphereCenter.add(poleDir.scale(-outerR+0.07)), 0.040, 0.036, 12)

	// Arrow tail fletching fins
	for i := 0; i < 4; i++ {
		finRot := eqTilt.mul(msncMatRotY(float64(i) * math.Pi / 2.0))
		finPos := tailPos.add(poleDir.scale(0.11)).add(finRot.mulVec(msncV(0.055, 0, 0)))
		msncAddBox(b.bronze, finPos, finRot, 0.095, 0.20, 0.014)
	}

	// Central radiant sun-core orb with golden spikes
	msncAddSphere(b.accent, sphereCenter, 0.145, 14, 18)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		dir := eqTilt.mulVec(msncV(math.Cos(ang), 0, math.Sin(ang))).norm()
		msncAddCone(b.brass, sphereCenter.add(dir.scale(0.12)), sphereCenter.add(dir.scale(0.28)), 0.032, 4, true)
	}

	// 7. Crowned Zenith Finial at top of outer meridian ring.
	zenith := sphereCenter.add(msncV(0, outerR, 0))
	msncAddFrustum(b.bronze, zenith, id, 0.065, 0.035, 0.0, 0.09, 12, 0, false)
	msncAddSphere(b.inlay, zenith.add(msncV(0, 0.13, 0)), 0.055, 10, 14)
	msncAddCone(b.brass, zenith.add(msncV(0, 0.17, 0)), zenith.add(msncV(0, 0.36, 0)), 0.035, 8, true)
}

// msncBuildAztec builds a Mesoamerican jungle temple carved calendar sun-stone monument on a stepped sandstone altar.
func msncBuildAztec(b *msncBuckets, rng *msncRNG, opts msncOptions) {
	id := msncMatIdentity()
	sqPhase := math.Pi / 4.0

	// 1. Three-tier stepped Mesoamerican sandstone temple altar with battered walls & basalt cornice bands.
	msncAddFrustum(b.stone, msncV(0, 0, 0), id, 2.05, 1.90, 0.00, 0.34, 4, sqPhase, true)
	msncAddFrustum(b.stoneTrim, msncV(0, 0, 0), id, 1.94, 1.92, 0.34, 0.40, 4, sqPhase, true)
	msncAddFrustum(b.stone, msncV(0, 0, 0), id, 1.66, 1.52, 0.40, 0.72, 4, sqPhase, true)
	msncAddFrustum(b.stoneTrim, msncV(0, 0, 0), id, 1.56, 1.54, 0.72, 0.78, 4, sqPhase, true)
	msncAddFrustum(b.stone, msncV(0, 0, 0), id, 1.28, 1.18, 0.78, 1.06, 4, sqPhase, true)
	msncAddFrustum(b.stoneTrim, msncV(0, 0, 0), id, 1.22, 1.20, 1.06, 1.12, 4, sqPhase, true)

	// Front ceremonial staircase (+Z) with flanking balustrades (alfardas)
	for s := 0; s < 6; s++ {
		yTop := 0.18 + float64(s)*0.155
		zPos := 1.48 - float64(s)*0.115
		msncAddBox(b.stone, msncV(0, yTop*0.5, zPos), id, 0.76, yTop, 0.16)
		msncAddBox(b.stoneTrim, msncV(0, yTop+0.012, zPos+0.04), id, 0.78, 0.024, 0.05)
	}
	for _, side := range []float64{-1, 1} {
		bx := side * 0.46
		msncAddBox(b.stone, msncV(bx, 0.54, 1.18), msncMatRotX(0.58), 0.16, 0.24, 1.12)
		msncAddBox(b.stoneTrim, msncV(bx, 0.24, 1.62), id, 0.20, 0.48, 0.22)
		msncAddBox(b.inlay, msncV(bx, 0.49, 1.62), id, 0.12, 0.04, 0.12)
	}

	// Rear stone support buttresses holding the tilted sun-stone monolith
	for _, side := range []float64{-0.46, 0.46} {
		msncAddBox(b.stone, msncV(side, 1.62, -0.44), id, 0.28, 1.02, 0.56)
		msncAddBox(b.stoneTrim, msncV(side, 2.15, -0.44), id, 0.32, 0.08, 0.60)
	}

	// 2. Monumental Tilted Calendar Sun-Stone Disc facing forward (+Z), tilted back gently.
	// Tilt angle derived from latitude (clamped to an authentic monumental display tilt of 12..34 deg).
	tiltDeg := 12.0 + (opts.Latitude-msncMinLatitude)/(msncMaxLatitude-msncMinLatitude)*22.0
	// Disc local +Y is the carved front face normal. Rotate +Y toward +Z by (90 - tiltDeg).
	discRot := msncMatRotX((90.0 - tiltDeg) * math.Pi / 180.0)
	discCenter := msncV(0, 2.18, 0.02)
	discR := 1.06
	discThick := 0.26

	// Main stone monolith slab and dark volcanic basalt outer bevel
	msncAddFrustum(b.stone, discCenter, discRot, discR, discR*0.97, -discThick*0.5, discThick*0.5, 36, 0, false)
	msncAddBandRing(b.stoneTrim, discCenter.add(discRot.mulVec(msncV(0, discThick*0.5+0.015, 0))), discRot, discR*0.86, discR*0.98, 0.045, 36)

	faceY := discThick*0.5 + 0.025
	// Concentric glyph relief rings
	msncAddBandRing(b.stone, discCenter.add(discRot.mulVec(msncV(0, faceY+0.018, 0))), discRot, discR*0.66, discR*0.84, 0.036, 36)
	msncAddBandRing(b.stoneTrim, discCenter.add(discRot.mulVec(msncV(0, faceY+0.028, 0))), discRot, discR*0.48, discR*0.64, 0.032, 32)
	msncAddBandRing(b.stone, discCenter.add(discRot.mulVec(msncV(0, faceY+0.038, 0))), discRot, discR*0.28, discR*0.46, 0.036, 28)

	// Outer border: 24 carved serpent/calendar blocks + 8 jade cabochon inlays
	for i := 0; i < 24; i++ {
		ang := float64(i) * 2 * math.Pi / 24.0
		r := discR * 0.91
		hVar := 0.032 + rng.rangeFloat(-0.004, 0.005)
		gRot := discRot.mul(msncMatRotY(ang))
		gPos := discCenter.add(discRot.mulVec(msncV(math.Cos(ang)*r, faceY+0.036, math.Sin(ang)*r)))
		msncAddBox(b.stoneTrim, gPos, gRot, 0.085, hVar, 0.14)
		if i%3 == 0 {
			inPos := discCenter.add(discRot.mulVec(msncV(math.Cos(ang)*r, faceY+0.056, math.Sin(ang)*r)))
			msncAddBox(b.inlay, inPos, gRot, 0.048, 0.022, 0.048)
		}
	}

	// Middle 20-day-sign glyph tablets
	for i := 0; i < 20; i++ {
		ang := float64(i) * 2 * math.Pi / 20.0
		r := discR * 0.74
		gRot := discRot.mul(msncMatRotY(ang))
		gPos := discCenter.add(discRot.mulVec(msncV(math.Cos(ang)*r, faceY+0.048, math.Sin(ang)*r)))
		msncAddBox(b.stone, gPos, gRot, 0.12, 0.038, 0.11)
		divPos := discCenter.add(discRot.mulVec(msncV(math.Cos(ang+math.Pi/20.0)*r, faceY+0.040, math.Sin(ang+math.Pi/20.0)*r)))
		msncAddBox(b.stoneTrim, divPos, discRot.mul(msncMatRotY(ang+math.Pi/20.0)), 0.14, 0.026, 0.026)
	}

	// Inner solar ring: 16 alternating carved frets & ceremonial gold studs
	for i := 0; i < 16; i++ {
		ang := float64(i) * 2 * math.Pi / 16.0
		r := discR * 0.55
		gRot := discRot.mul(msncMatRotY(ang))
		gPos := discCenter.add(discRot.mulVec(msncV(math.Cos(ang)*r, faceY+0.055, math.Sin(ang)*r)))
		if i%2 == 0 {
			msncAddBox(b.brass, gPos, gRot, 0.075, 0.032, 0.055)
		} else {
			msncAddBox(b.stoneTrim, gPos, gRot, 0.09, 0.028, 0.065)
		}
	}

	// 8 Bold Radial Sun Rays breaking the disc silhouette
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		isMajor := i%2 == 0
		rBase := discR * 0.42
		rTip := discR * 1.15
		w := 0.14
		if !isMajor {
			rBase = discR * 0.54
			rTip = discR * 1.04
			w = 0.095
		}
		p0 := discCenter.add(discRot.mulVec(msncV(math.Cos(ang)*rBase, faceY+0.065, math.Sin(ang)*rBase)))
		p1 := discCenter.add(discRot.mulVec(msncV(math.Cos(ang)*rTip, faceY+0.045, math.Sin(ang)*rTip)))
		msncAddCone(b.brass, p0, p1, w, 4, true)
		p0s := discCenter.add(discRot.mulVec(msncV(math.Cos(ang)*rBase, faceY+0.035, math.Sin(ang)*rBase)))
		p1s := discCenter.add(discRot.mulVec(msncV(math.Cos(ang)*(rTip-0.04), faceY+0.025, math.Sin(ang)*(rTip-0.04))))
		msncAddCone(b.stone, p0s, p1s, w*1.25, 4, true)
	}

	// 3. Central Sculpted Face Medallion (Tonatiuh) & Projecting Obsidian Gnomon Blade.
	medCenter := discCenter.add(discRot.mulVec(msncV(0, faceY+0.05, 0)))
	msncAddFrustum(b.stone, medCenter, discRot, discR*0.27, discR*0.24, 0, 0.09, 20, 0, false)
	msncAddTorus(b.brass, medCenter.add(discRot.mulVec(msncV(0, 0.07, 0))), discRot, discR*0.26, 0.028, 24, 8)
	// Brow ridge & nose bridge
	msncAddBox(b.stoneTrim, medCenter.add(discRot.mulVec(msncV(0, 0.11, -0.08))), discRot, 0.24, 0.045, 0.05)
	msncAddBox(b.stone, medCenter.add(discRot.mulVec(msncV(0, 0.115, 0.0))), discRot, 0.055, 0.05, 0.12)
	// Obsidian eyes & jade earspools
	for _, side := range []float64{-1, 1} {
		msncAddSphere(b.iron, medCenter.add(discRot.mulVec(msncV(side*0.075, 0.10, -0.04))), 0.032, 8, 10)
		msncAddFrustum(b.inlay, medCenter.add(discRot.mulVec(msncV(side*0.23, 0.06, 0.0))), discRot, 0.052, 0.045, 0, 0.045, 12, 0, false)
	}
	// Projecting ceremonial obsidian tongue / gnomon blade casting shadow across the dial
	gnomonBase := medCenter.add(discRot.mulVec(msncV(0, 0.09, 0.09)))
	gnomonTip := medCenter.add(discRot.mulVec(msncV(0, 0.62, 0.22)))
	msncAddCone(b.iron, gnomonBase, gnomonTip, 0.065, 4, true)
	msncAddCylinder(b.brass, gnomonBase, gnomonTip.add(discRot.mulVec(msncV(0, -0.08, -0.02))), 0.018, 0.010, 8)

	// 4. Flanking Stone Fire-Bowls (Braziers) with glowing embers.
	for _, side := range []float64{-1, 1} {
		fx := side * 1.18
		fz := 0.84
		msncAddFrustum(b.stone, msncV(fx, 0, fz), id, 0.34, 0.28, 0.40, 0.72, 4, sqPhase, true)
		msncAddFrustum(b.stoneTrim, msncV(fx, 0, fz), id, 0.24, 0.20, 0.72, 1.04, 8, math.Pi/8.0, true)
		msncAddFrustum(b.stone, msncV(fx, 0, fz), id, 0.20, 0.36, 1.04, 1.28, 8, math.Pi/8.0, true)
		msncAddBandRing(b.stoneTrim, msncV(fx, 1.28, fz), id, 0.28, 0.37, 0.06, 8)
		// Glowing ember mound + dark charred chunks
		msncAddSphere(b.accent, msncV(fx, 1.26, fz), 0.20, 8, 12)
		for k := 0; k < 5; k++ {
			ang := float64(k)*2*math.Pi/5.0 + rng.rangeFloat(-0.2, 0.2)
			r := rng.rangeFloat(0.06, 0.16)
			msncAddBox(b.iron, msncV(fx+math.Cos(ang)*r, 1.33+rng.rangeFloat(0, 0.06), fz+math.Sin(ang)*r),
				msncMatRotY(ang).mul(msncMatRotX(0.4)), 0.07, 0.055, 0.065)
		}
	}
}

// msncBuildEquatorial builds a Victorian/steampunk brass equatorial mechanical sun-chronometer on a fluted cast-iron column.
func msncBuildEquatorial(b *msncBuckets, rng *msncRNG, opts msncOptions) {
	id := msncMatIdentity()
	octPhase := math.Pi / 8.0

	// 1. Octagonal granite observatory plinth & bolted cast-iron base flange.
	msncAddFrustum(b.stone, msncV(0, 0, 0), id, 1.18, 1.12, 0.00, 0.24, 8, octPhase, true)
	msncAddFrustum(b.stoneTrim, msncV(0, 0, 0), id, 1.04, 0.96, 0.24, 0.42, 8, octPhase, true)
	msncAddFrustum(b.iron, msncV(0, 0, 0), id, 0.62, 0.56, 0.42, 0.54, 16, 0, false)
	msncAddTorus(b.brass, msncV(0, 0.55, 0), id, 0.52, 0.026, 28, 10)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		bx, bz := math.Cos(ang)*0.56, math.Sin(ang)*0.56
		msncAddFrustum(b.brass, msncV(bx, 0, bz), id, 0.036, 0.036, 0.52, 0.59, 6, 0, true)
	}

	// 2. Fluted Cast-Iron Column with brass necking rings & 4 scrolled buttress brackets.
	msncAddFrustum(b.iron, msncV(0, 0, 0), id, 0.30, 0.23, 0.54, 1.88, 20, 0, false)
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2 * math.Pi / 12.0
		p0 := msncV(math.Cos(ang)*0.295, 0.60, math.Sin(ang)*0.295)
		p1 := msncV(math.Cos(ang)*0.228, 1.82, math.Sin(ang)*0.228)
		msncAddCylinder(b.iron, p0, p1, 0.034, 0.026, 8)
	}
	// Decorative turned brass collars
	msncAddTorus(b.brass, msncV(0, 0.86, 0), id, 0.29, 0.026, 24, 10)
	msncAddTorus(b.brass, msncV(0, 1.56, 0), id, 0.25, 0.024, 24, 10)
	msncAddFrustum(b.iron, msncV(0, 0, 0), id, 0.24, 0.36, 1.88, 2.02, 20, 0, false)
	msncAddFrustum(b.brass, msncV(0, 0, 0), id, 0.38, 0.38, 2.02, 2.08, 24, 0, false)

	// 4 cast-iron & brass buttress brackets around the base of the column
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		pBase := msncV(math.Cos(ang)*0.48, 0.54, math.Sin(ang)*0.48)
		pTop := msncV(math.Cos(ang)*0.28, 1.04, math.Sin(ang)*0.28)
		msncAddCylinder(b.iron, pBase, pTop, 0.036, 0.028, 10)
		msncAddSphere(b.brass, pBase.add(msncV(0, 0.04, 0)), 0.042, 8, 10)
	}

	// 3. Geared Latitude Arc & Vernier Drive in the YZ meridian plane.
	pivot := msncV(0, 2.54, 0)
	arcRot := msncMatRotZ(math.Pi / 2.0) // local XZ becomes world YZ
	arcR := 0.52
	msncAddArcBand(b.brass, pivot, arcRot, arcR-0.075, arcR, 0.055, -math.Pi*0.78, -math.Pi*0.18, 24, true)
	// Gear teeth along outer perimeter of latitude arc
	for i := 0; i <= 18; i++ {
		ang := -math.Pi*0.76 + float64(i)*(math.Pi*0.56)/18.0
		tr := arcRot.mul(msncMatRotY(ang))
		tPos := pivot.add(tr.mulVec(msncV(arcR+0.022, 0, 0)))
		msncAddBox(b.brass, tPos, tr, 0.044, 0.046, 0.024)
	}

	// Cast-iron saddle & horizontal worm/spur gear drive with spoked handwheel
	msncAddBox(b.iron, msncV(0, 2.16, 0), id, 0.24, 0.20, 0.34)
	gearCenter := msncV(0, 2.02, 0.34)
	msncAddGear(b.brass, gearCenter, arcRot, 0.14, 0.048, 14, 4)
	msncAddCylinder(b.iron, msncV(-0.22, 2.02, 0.34), msncV(0.38, 2.02, 0.34), 0.024, 0.024, 12)
	// Spoked brass handwheel on +X end of drive shaft
	wheelCenter := msncV(0.38, 2.02, 0.34)
	msncAddTorus(b.brass, wheelCenter, arcRot, 0.15, 0.018, 24, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		spokeEnd := wheelCenter.add(msncV(0, math.Cos(ang)*0.15, math.Sin(ang)*0.15))
		msncAddCylinder(b.brass, wheelCenter, spokeEnd, 0.014, 0.012, 8)
	}
	msncAddCylinder(b.bronze, wheelCenter.add(msncV(0, 0.15, 0)), wheelCenter.add(msncV(0.09, 0.15, 0)), 0.014, 0.016, 8)

	// Twin cast-iron yoke arms rising from saddle to support the equatorial cradle
	for _, side := range []float64{-1, 1} {
		p0 := msncV(side*0.14, 2.18, 0)
		p1 := msncV(side*0.48, 2.40, 0)
		p2 := msncV(side*0.58, 2.54, 0)
		msncAddCylinder(b.iron, p0, p1, 0.042, 0.036, 10)
		msncAddCylinder(b.iron, p1, p2, 0.036, 0.032, 10)
		msncAddSphere(b.brass, p2, 0.052, 10, 12)
	}

	// 4. Engraved Antique Bronze Equatorial Hour Ring tilted to the equatorial plane.
	latRad := opts.Latitude * math.Pi / 180.0
	eqRot := msncMatRotX(math.Pi/2.0 - latRad)
	poleDir := eqRot.mulVec(msncV(0, 1, 0)).norm()
	ringCenter := pivot.add(poleDir.scale(0.18))
	eqR := 0.68

	msncAddBandRing(b.bronze, ringCenter, eqRot, eqR-0.11, eqR, 0.085, 48)
	msncAddBandRing(b.brass, ringCenter, eqRot, eqR, eqR+0.028, 0.095, 48)
	msncAddBandRing(b.brass, ringCenter, eqRot, eqR-0.125, eqR-0.11, 0.095, 48)

	// 24 raised hour ticks & 12 enamel hour plaques around the equatorial ring
	for i := 0; i < 24; i++ {
		ang := float64(i) * 2 * math.Pi / 24.0
		tr := eqRot.mul(msncMatRotY(ang))
		rTick := eqR - 0.055
		tPos := ringCenter.add(eqRot.mulVec(msncV(math.Cos(ang)*rTick, 0.048, math.Sin(ang)*rTick)))
		if i%2 == 0 {
			msncAddBox(b.accent, tPos, tr, 0.075, 0.016, 0.048)
			msncAddBox(b.brass, tPos.add(eqRot.mulVec(msncV(0, -0.004, 0))), tr, 0.090, 0.012, 0.060)
		} else {
			msncAddBox(b.brass, tPos, tr, 0.055, 0.014, 0.016)
		}
	}

	// 5. Polar Sighting Axis, Clockwork Drive Gears & Revolving Sighting Prism Alidade.
	axBot := ringCenter.add(poleDir.scale(-0.62))
	axTop := ringCenter.add(poleDir.scale(0.76))
	msncAddCylinder(b.brass, axBot, axTop, 0.028, 0.022, 14)
	msncAddSphere(b.brass, axBot, 0.058, 10, 12)
	msncAddCone(b.brass, axTop, axTop.add(poleDir.scale(0.18)), 0.042, 8, true)

	// Clockwork bevel/spur gear train mounted at the base of the polar axis
	msncAddGear(b.bronze, ringCenter.add(poleDir.scale(-0.32)), eqRot, 0.22, 0.036, 20, 5)
	msncAddGear(b.brass, ringCenter.add(poleDir.scale(-0.24)), eqRot, 0.13, 0.032, 12, 4)

	// Revolving alidade arm carrying optical sighting prism & opposite counterweight
	alidadeAngle := rng.rangeFloat(-0.65, 0.65)
	aliRot := eqRot.mul(msncMatRotY(alidadeAngle))
	armCenter := ringCenter.add(poleDir.scale(0.16))
	msncAddBox(b.brass, armCenter, aliRot, eqR*1.58, 0.032, 0.052)

	// Optical sighting prism housing on +localX end of alidade
	prismPos := armCenter.add(aliRot.mulVec(msncV(eqR*0.66, 0.085, 0)))
	msncAddBox(b.bronze, prismPos.add(aliRot.mulVec(msncV(0, -0.04, 0))), aliRot, 0.16, 0.05, 0.14)
	// Triangular optical crystal prism
	msncAddFrustum(b.inlay, prismPos.add(aliRot.mulVec(msncV(0, 0.04, 0))), aliRot.mul(msncMatRotZ(math.Pi/2.0)), 0.075, 0.075, -0.065, 0.065, 3, 0, true)
	// Brass lens collar & sight vane
	msncAddTorus(b.brass, prismPos.add(aliRot.mulVec(msncV(0.08, 0.03, 0))), aliRot.mul(msncMatRotZ(math.Pi/2.0)), 0.052, 0.012, 16, 8)
	msncAddCylinder(b.brass, armCenter.add(aliRot.mulVec(msncV(eqR*0.66, 0.12, 0))), armCenter.add(aliRot.mulVec(msncV(-eqR*0.58, 0.12, 0))), 0.008, 0.008, 8)

	// Counterweight brass sphere on opposite end of alidade
	cwPos := armCenter.add(aliRot.mulVec(msncV(-eqR*0.68, 0.02, 0)))
	msncAddSphere(b.brass, cwPos, 0.088, 12, 16)
	msncAddTorus(b.bronze, cwPos, aliRot, 0.092, 0.014, 16, 8)

	// Secondary outer meridian sight arch
	msncAddArcBand(b.bronze, ringCenter, eqRot.mul(msncMatRotX(math.Pi/2.0)), eqR-0.03, eqR+0.02, 0.028, 0, math.Pi, 28, true)
}

type msncMaterials struct {
	stone     scenemodel.Material
	stoneTrim scenemodel.Material
	brass     scenemodel.Material
	bronze    scenemodel.Material
	iron      scenemodel.Material
	inlay     scenemodel.Material
	accent    scenemodel.Material
}

func msncBuildMaterials(style string) msncMaterials {
	switch style {
	case "aztec":
		return msncMaterials{
			stone: scenemodel.Material{
				Name:      "sunclock_sandstone",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.56, Z: 0.42, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.0,
			},
			stoneTrim: scenemodel.Material{
				Name:      "sunclock_basalt",
				BaseColor: math3d.Vec4{X: 0.32, Y: 0.28, Z: 0.24, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.0,
			},
			brass: scenemodel.Material{
				Name:      "sunclock_gold",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.64, Z: 0.20, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.90,
			},
			bronze: scenemodel.Material{
				Name:      "sunclock_patina_bronze",
				BaseColor: math3d.Vec4{X: 0.38, Y: 0.48, Z: 0.36, W: 1.0},
				Roughness: 0.58,
				Metallic:  0.62,
			},
			iron: scenemodel.Material{
				Name:      "sunclock_obsidian",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.12, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.12,
			},
			inlay: scenemodel.Material{
				Name:      "sunclock_jade",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.52, Z: 0.36, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.04,
			},
			accent: scenemodel.Material{
				Name:      "sunclock_embers",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.34, Z: 0.08, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.0,
				Emissive:  math3d.Vec3{X: 2.0, Y: 0.62, Z: 0.12},
			},
		}
	case "equatorial":
		return msncMaterials{
			stone: scenemodel.Material{
				Name:      "sunclock_granite",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.49, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.0,
			},
			stoneTrim: scenemodel.Material{
				Name:      "sunclock_slate",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.30, Z: 0.33, W: 1.0},
				Roughness: 0.74,
				Metallic:  0.0,
			},
			brass: scenemodel.Material{
				Name:      "sunclock_brass",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.63, Z: 0.28, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.92,
			},
			bronze: scenemodel.Material{
				Name:      "sunclock_antique_bronze",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.33, Z: 0.22, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.82,
			},
			iron: scenemodel.Material{
				Name:      "sunclock_cast_iron",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0},
				Roughness: 0.58,
				Metallic:  0.84,
			},
			inlay: scenemodel.Material{
				Name:      "sunclock_prism_glass",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.90, Z: 0.96, W: 1.0},
				Roughness: 0.08,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 0.10, Y: 0.18, Z: 0.24},
			},
			accent: scenemodel.Material{
				Name:      "sunclock_enamel_dial",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.88, Z: 0.78, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.05,
			},
		}
	default: // celestial
		return msncMaterials{
			stone: scenemodel.Material{
				Name:      "sunclock_marble",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.85, Z: 0.80, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.0,
			},
			stoneTrim: scenemodel.Material{
				Name:      "sunclock_dark_slate",
				BaseColor: math3d.Vec4{X: 0.34, Y: 0.36, Z: 0.40, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.02,
			},
			brass: scenemodel.Material{
				Name:      "sunclock_gilded_bronze",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.26, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.94,
			},
			bronze: scenemodel.Material{
				Name:      "sunclock_patinated_bronze",
				BaseColor: math3d.Vec4{X: 0.34, Y: 0.46, Z: 0.38, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.68,
			},
			iron: scenemodel.Material{
				Name:      "sunclock_wrought_iron",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
				Roughness: 0.54,
				Metallic:  0.82,
			},
			inlay: scenemodel.Material{
				Name:      "sunclock_lapis_inlay",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.26, Z: 0.56, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.08,
			},
			accent: scenemodel.Material{
				Name:      "sunclock_solar_gold",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.78, Z: 0.30, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.96,
				Emissive:  math3d.Vec3{X: 0.18, Y: 0.12, Z: 0.02},
			},
		}
	}
}

func msncFitAndGround(buckets *msncBuckets, targetW, targetD, targetH float64) ([3]float64, [3]float64) {
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range buckets.all() {
		for _, p := range m.positions {
			fx, fy, fz := float64(p.X), float64(p.Y), float64(p.Z)
			if fx < rawMin[0] {
				rawMin[0] = fx
			}
			if fy < rawMin[1] {
				rawMin[1] = fy
			}
			if fz < rawMin[2] {
				rawMin[2] = fz
			}
			if fx > rawMax[0] {
				rawMax[0] = fx
			}
			if fy > rawMax[1] {
				rawMax[1] = fy
			}
			if fz > rawMax[2] {
				rawMax[2] = fz
			}
		}
	}
	if math.IsInf(rawMin[1], 1) {
		return [3]float64{}, [3]float64{}
	}

	curW := rawMax[0] - rawMin[0]
	curH := rawMax[1] - rawMin[1]
	curD := rawMax[2] - rawMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}
	cx := 0.5 * (rawMin[0] + rawMax[0])
	cz := 0.5 * (rawMin[2] + rawMax[2])
	minY := rawMin[1]

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range buckets.all() {
		for i := range m.positions {
			px := (float64(m.positions[i].X) - cx) * sx
			py := (float64(m.positions[i].Y) - minY) * sy
			pz := (float64(m.positions[i].Z) - cz) * sz
			m.positions[i] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}

			nx := float64(m.normals[i].X) * invX
			ny := float64(m.normals[i].Y) * invY
			nz := float64(m.normals[i].Z) * invZ
			n := msncV(nx, ny, nz).norm()
			m.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}

			fx, fy, fz := float64(m.positions[i].X), float64(m.positions[i].Y), float64(m.positions[i].Z)
			if fx < bMin[0] {
				bMin[0] = fx
			}
			if fy < bMin[1] {
				bMin[1] = fy
			}
			if fz < bMin[2] {
				bMin[2] = fz
			}
			if fx > bMax[0] {
				bMax[0] = fx
			}
			if fy > bMax[1] {
				bMax[1] = fy
			}
			if fz > bMax[2] {
				bMax[2] = fz
			}
		}
	}
	return msncCleanVec3(bMin), msncCleanVec3(bMax)
}

func msncCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func msncBuild(opts msncOptions) (*scenemodel.Built, msncReport, error) {
	buckets := msncNewBuckets()
	rng := msncNewRNG(opts.Seed)

	switch opts.Style {
	case "celestial":
		msncBuildCelestial(buckets, rng, opts)
	case "aztec":
		msncBuildAztec(buckets, rng, opts)
	case "equatorial":
		msncBuildEquatorial(buckets, rng, opts)
	default:
		return nil, msncReport{}, fmt.Errorf("gen mesh sunclock: unsupported style %q", opts.Style)
	}

	bMin, bMax := msncFitAndGround(buckets, opts.Width, opts.Depth, opts.Height)
	mats := msncBuildMaterials(opts.Style)

	entries := []struct {
		mesh *msncMesh
		mat  scenemodel.Material
	}{
		{buckets.stone, mats.stone},
		{buckets.stoneTrim, mats.stoneTrim},
		{buckets.brass, mats.brass},
		{buckets.bronze, mats.bronze},
		{buckets.iron, mats.iron},
		{buckets.inlay, mats.inlay},
		{buckets.accent, mats.accent},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	totalVerts := 0
	totalTris := 0
	for _, e := range entries {
		if len(e.mesh.positions) == 0 || len(e.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   authorwinding.WithArea(e.mesh.positions, e.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sunclock")
	if err := root.AddChild(node); err != nil {
		return nil, msncReport{}, fmt.Errorf("gen mesh sunclock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sunclock": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sunclock",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := msncReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Latitude:  opts.Latitude,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func msncWriteGLB(outPath string, opts msncOptions) (msncReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msncReport{}, errors.New("gen mesh sunclock: output path is required")
	}
	built, rep, err := msncBuild(opts)
	if err != nil {
		return msncReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msncReport{}, fmt.Errorf("gen mesh sunclock: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msncReport{}, fmt.Errorf("gen mesh sunclock: mkdir: %w", err)
	}
	if err := msncWriteFileAtomic(outPath, glbBytes); err != nil {
		return msncReport{}, fmt.Errorf("gen mesh sunclock: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func msncWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsunclock-*.tmp")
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
