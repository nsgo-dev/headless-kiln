package meshpi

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

// mstkCommand builds the foot-plinth, double-stocks, covered and post styles of kiln gen mesh pillory, the models kiln gen mesh stocks made before it was merged into pillory.
var mstkCommand = &clikit.Command{
	Name:   "meshpillory",
	Define: mstkDefine,
}

const (
	mstkDefaultStyle = "foot"
	mstkDefaultOpen  = 0.0
	mstkDefaultSeed  = int64(1)

	mstkMinWidth  = 0.6
	mstkMaxWidth  = 4.0
	mstkMinDepth  = 0.5
	mstkMaxDepth  = 3.5
	mstkMinHeight = 0.7
	mstkMaxHeight = 3.6
)

type mstkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Plinth bool
	Bench  bool
	Seed   int64
}

type mstkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Plinth    bool       `json:"plinth"`
	Bench     bool       `json:"bench"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mstkResult struct {
	clikit.Result
	mstkReport
}

func mstkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		plinth  bool
		bench   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstkDefaultStyle, "stocks `style`: foot, double, covered, or pillory")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0 uses style default; 0.6..4.0)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0 uses style default; 0.5..3.5)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses style default; 0.7..3.6)")
	fs.Float64Var(&open, "open", mstkDefaultOpen, "upper hinged board opening `fraction` (0.0 closed .. 1.0 raised)")
	fs.BoolVar(&plinth, "plinth", true, "include stepped cobblestone plinth or timber platform base")
	fs.BoolVar(&bench, "bench", true, "include wooden prisoner bench behind the stocks")
	fs.Int64Var(&seed, "seed", mstkDefaultSeed, "deterministic PRNG `seed` for timber, cobblestone, and shingle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pillory takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pillory needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mstkValidStyle(styleNorm) {
			return clikit.Usagef("-style must be foot, double, covered, or pillory, got %q", style)
		}

		if !mstkIsFinite(width) || (width != 0 && (width < mstkMinWidth || width > mstkMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mstkMinWidth, mstkMaxWidth, width)
		}
		if !mstkIsFinite(depth) || (depth != 0 && (depth < mstkMinDepth || depth > mstkMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mstkMinDepth, mstkMaxDepth, depth)
		}
		if !mstkIsFinite(height) || (height != 0 && (height < mstkMinHeight || height > mstkMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mstkMinHeight, mstkMaxHeight, height)
		}
		if !mstkIsFinite(open) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be in [0.0, 1.0], got %v", open)
		}

		opts := mstkOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Plinth: plinth,
			Bench:  bench,
			Seed:   seed,
		}

		rep, err := mstkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpillory"},
			mstkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, open=%.2f, plinth=%t, bench=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Open, rep.Plinth, rep.Bench, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mstkValidStyle(style string) bool {
	switch style {
	case "foot", "double", "covered", "pillory":
		return true
	default:
		return false
	}
}

func mstkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mstkDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "double":
		return 2.30, 1.45, 1.35
	case "covered":
		return 2.20, 1.90, 2.65
	case "pillory":
		return 1.60, 1.50, 2.15
	default: // foot
		return 1.50, 1.35, 1.25
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mstkRNG struct {
	state uint64
}

func mstkNewRNG(seed int64) *mstkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mstkRNG{state: s}
}

func (r *mstkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstkRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mstkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mstkMatSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mstkPalette struct {
	oak        mstkMatSpec
	plank      mstkMatSpec
	iron       mstkMatSpec
	stone      mstkMatSpec
	shingle    mstkMatSpec
	parchment  mstkMatSpec
	lanternLit mstkMatSpec
}

func mstkDefaultPalette() mstkPalette {
	return mstkPalette{
		oak: mstkMatSpec{
			name:      "rough_oak",
			color:     [3]float32{0.34, 0.23, 0.14},
			roughness: 0.84,
			metallic:  0.0,
		},
		plank: mstkMatSpec{
			name:      "worn_plank",
			color:     [3]float32{0.46, 0.34, 0.21},
			roughness: 0.78,
			metallic:  0.0,
		},
		iron: mstkMatSpec{
			name:      "forged_iron",
			color:     [3]float32{0.15, 0.16, 0.18},
			roughness: 0.50,
			metallic:  0.86,
		},
		stone: mstkMatSpec{
			name:      "cobblestone",
			color:     [3]float32{0.42, 0.41, 0.39},
			roughness: 0.88,
			metallic:  0.0,
		},
		shingle: mstkMatSpec{
			name:      "weathered_shingle",
			color:     [3]float32{0.26, 0.21, 0.17},
			roughness: 0.86,
			metallic:  0.0,
		},
		parchment: mstkMatSpec{
			name:      "aged_parchment",
			color:     [3]float32{0.78, 0.70, 0.52},
			roughness: 0.82,
			metallic:  0.0,
		},
		lanternLit: mstkMatSpec{
			name:      "lantern_glow",
			color:     [3]float32{0.96, 0.74, 0.36},
			emissive:  [3]float32{1.25, 0.82, 0.28},
			roughness: 0.24,
			metallic:  0.0,
		},
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder
// -----------------------------------------------------------------------------

type mstkMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mstkParts struct {
	oak        *mstkMesh
	plank      *mstkMesh
	iron       *mstkMesh
	stone      *mstkMesh
	shingle    *mstkMesh
	parchment  *mstkMesh
	lanternLit *mstkMesh
}

func mstkNewParts() *mstkParts {
	return &mstkParts{
		oak:        &mstkMesh{},
		plank:      &mstkMesh{},
		iron:       &mstkMesh{},
		stone:      &mstkMesh{},
		shingle:    &mstkMesh{},
		parchment:  &mstkMesh{},
		lanternLit: &mstkMesh{},
	}
}

type mstkV3 struct {
	x, y, z float64
}

func mstkAdd(a, b mstkV3) mstkV3           { return mstkV3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mstkSub(a, b mstkV3) mstkV3           { return mstkV3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mstkScale(a mstkV3, s float64) mstkV3 { return mstkV3{a.x * s, a.y * s, a.z * s} }
func mstkCross(a, b mstkV3) mstkV3 {
	return mstkV3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mstkDot(a, b mstkV3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mstkLen(a mstkV3) float64    { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mstkNorm(a mstkV3) mstkV3 {
	l := mstkLen(a)
	if l < 1e-12 {
		return mstkV3{0, 1, 0}
	}
	return mstkV3{a.x / l, a.y / l, a.z / l}
}

// mstkHingeXform rotates points and normals around the Z axis through (pivotX, pivotY).
type mstkHingeXform struct {
	active bool
	pivotX float64
	pivotY float64
	cosA   float64
	sinA   float64
}

func mstkNewHinge(pivotX, pivotY, angleRad float64) mstkHingeXform {
	if math.Abs(angleRad) < 1e-9 {
		return mstkHingeXform{}
	}
	return mstkHingeXform{
		active: true,
		pivotX: pivotX,
		pivotY: pivotY,
		cosA:   math.Cos(angleRad),
		sinA:   math.Sin(angleRad),
	}
}

func (h mstkHingeXform) point(p mstkV3) mstkV3 {
	if !h.active {
		return p
	}
	dx := p.x - h.pivotX
	dy := p.y - h.pivotY
	return mstkV3{
		x: h.pivotX + dx*h.cosA - dy*h.sinA,
		y: h.pivotY + dx*h.sinA + dy*h.cosA,
		z: p.z,
	}
}

func (h mstkHingeXform) normal(n mstkV3) mstkV3 {
	if !h.active {
		return n
	}
	return mstkNorm(mstkV3{
		x: n.x*h.cosA - n.y*h.sinA,
		y: n.x*h.sinA + n.y*h.cosA,
		z: n.z,
	})
}

func (m *mstkMesh) addVert(p, n mstkV3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := mstkNorm(n)
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mstkMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mstkMesh) addQuad(p0, p1, p2, p3, n mstkV3, u0, v0, u1, v1 float64) {
	i0 := m.addVert(p0, n, u0, v0)
	i1 := m.addVert(p1, n, u1, v0)
	i2 := m.addVert(p2, n, u1, v1)
	i3 := m.addVert(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mstkMesh) addQuadXform(p0, p1, p2, p3, n mstkV3, u0, v0, u1, v1 float64, xf mstkHingeXform) {
	m.addQuad(xf.point(p0), xf.point(p1), xf.point(p2), xf.point(p3), xf.normal(n), u0, v0, u1, v1)
}

// addBox appends an axis-aligned box centered at c with dimensions (sx, sy, sz), optionally rotated by xf.
func (m *mstkMesh) addBox(c, size mstkV3, xf mstkHingeXform) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	x0, x1 := c.x-hx, c.x+hx
	y0, y1 := c.y-hy, c.y+hy
	z0, z1 := c.z-hz, c.z+hz

	// +Z front
	m.addQuadXform(mstkV3{x0, y0, z1}, mstkV3{x1, y0, z1}, mstkV3{x1, y1, z1}, mstkV3{x0, y1, z1}, mstkV3{0, 0, 1}, 0, 0, size.x, size.y, xf)
	// -Z back
	m.addQuadXform(mstkV3{x1, y0, z0}, mstkV3{x0, y0, z0}, mstkV3{x0, y1, z0}, mstkV3{x1, y1, z0}, mstkV3{0, 0, -1}, 0, 0, size.x, size.y, xf)
	// +X right
	m.addQuadXform(mstkV3{x1, y0, z1}, mstkV3{x1, y0, z0}, mstkV3{x1, y1, z0}, mstkV3{x1, y1, z1}, mstkV3{1, 0, 0}, 0, 0, size.z, size.y, xf)
	// -X left
	m.addQuadXform(mstkV3{x0, y0, z0}, mstkV3{x0, y0, z1}, mstkV3{x0, y1, z1}, mstkV3{x0, y1, z0}, mstkV3{-1, 0, 0}, 0, 0, size.z, size.y, xf)
	// +Y top
	m.addQuadXform(mstkV3{x0, y1, z1}, mstkV3{x1, y1, z1}, mstkV3{x1, y1, z0}, mstkV3{x0, y1, z0}, mstkV3{0, 1, 0}, 0, 0, size.x, size.z, xf)
	// -Y bottom
	m.addQuadXform(mstkV3{x0, y0, z0}, mstkV3{x1, y0, z0}, mstkV3{x1, y0, z1}, mstkV3{x0, y0, z1}, mstkV3{0, -1, 0}, 0, 0, size.x, size.z, xf)
}

// addOrientedBox appends a box centered at c with local orthonormal axes (ax, ay, az) and dimensions (sx, sy, sz).
func (m *mstkMesh) addOrientedBox(c, ax, ay, az, size mstkV3) {
	ax = mstkNorm(ax)
	ay = mstkNorm(ay)
	az = mstkNorm(az)
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	pt := func(sx, sy, sz float64) mstkV3 {
		return mstkAdd(c, mstkAdd(mstkScale(ax, sx), mstkAdd(mstkScale(ay, sy), mstkScale(az, sz))))
	}
	// +Z
	m.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), az, 0, 0, size.x, size.y)
	// -Z
	m.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mstkScale(az, -1), 0, 0, size.x, size.y)
	// +X
	m.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ax, 0, 0, size.z, size.y)
	// -X
	m.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mstkScale(ax, -1), 0, 0, size.z, size.y)
	// +Y
	m.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), ay, 0, 0, size.x, size.z)
	// -Y
	m.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mstkScale(ay, -1), 0, 0, size.x, size.z)
}

// addBeam creates a rectangular timber beam between p0 and p1 with cross-section (w, h).
func (m *mstkMesh) addBeam(p0, p1 mstkV3, w, h float64) {
	dir := mstkSub(p1, p0)
	length := mstkLen(dir)
	if length < 1e-6 {
		return
	}
	ay := mstkScale(dir, 1.0/length)
	ref := mstkV3{0, 0, 1}
	if math.Abs(mstkDot(ay, ref)) > 0.92 {
		ref = mstkV3{1, 0, 0}
	}
	ax := mstkNorm(mstkCross(ref, ay))
	az := mstkNorm(mstkCross(ax, ay))
	center := mstkScale(mstkAdd(p0, p1), 0.5)
	m.addOrientedBox(center, ax, ay, az, mstkV3{w, length, h})
}

// addPostWithCap creates a vertical oak post from y0 to y1 with a chamfered pyramidal cap at the top.
func (m *mstkMesh) addPostWithCap(x, z, y0, y1, w, d float64) {
	capH := math.Min(w, d) * 0.42
	if y1-y0 <= capH*1.5 {
		m.addBox(mstkV3{x, (y0 + y1) * 0.5, z}, mstkV3{w, y1 - y0, d}, mstkHingeXform{})
		return
	}
	shaftTop := y1 - capH
	m.addBox(mstkV3{x, (y0 + shaftTop) * 0.5, z}, mstkV3{w, shaftTop - y0, d}, mstkHingeXform{})

	// Pyramidal chamfered cap
	hw, hd := w*0.5, d*0.5
	tw, td := w*0.22, d*0.22
	b0 := mstkV3{x - hw, shaftTop, z + hd}
	b1 := mstkV3{x + hw, shaftTop, z + hd}
	b2 := mstkV3{x + hw, shaftTop, z - hd}
	b3 := mstkV3{x - hw, shaftTop, z - hd}

	t0 := mstkV3{x - tw, y1, z + td}
	t1 := mstkV3{x + tw, y1, z + td}
	t2 := mstkV3{x + tw, y1, z - td}
	t3 := mstkV3{x - tw, y1, z - td}

	addSlope := func(p0, p1, p2, p3 mstkV3) {
		n := mstkNorm(mstkCross(mstkSub(p1, p0), mstkSub(p3, p0)))
		m.addQuad(p0, p1, p2, p3, n, 0, 0, w, capH)
	}
	addSlope(b0, b1, t1, t0)
	addSlope(b1, b2, t2, t1)
	addSlope(b2, b3, t3, t2)
	addSlope(b3, b0, t0, t3)
	m.addQuad(t0, t1, t2, t3, mstkV3{0, 1, 0}, 0, 0, tw*2, td*2)
}

// addCylinder appends a frustum/cylinder between p0 and p1 with radii r0, r1 and optional end caps.
func (m *mstkMesh) addCylinder(p0, p1 mstkV3, r0, r1 float64, segs int, cap0, cap1 bool, xf mstkHingeXform) {
	if segs < 5 {
		segs = 5
	}
	dir := mstkSub(p1, p0)
	length := mstkLen(dir)
	if length < 1e-6 {
		return
	}
	axis := mstkScale(dir, 1.0/length)
	ref := mstkV3{0, 1, 0}
	if math.Abs(mstkDot(axis, ref)) > 0.92 {
		ref = mstkV3{1, 0, 0}
	}
	uAxis := mstkNorm(mstkCross(ref, axis))
	vAxis := mstkNorm(mstkCross(axis, uAxis))

	dr := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := mstkAdd(mstkScale(uAxis, c0), mstkScale(vAxis, s0))
		rad1 := mstkAdd(mstkScale(uAxis, c1), mstkScale(vAxis, s1))

		q0 := mstkAdd(p0, mstkScale(rad0, r0))
		q1 := mstkAdd(p0, mstkScale(rad1, r0))
		q2 := mstkAdd(p1, mstkScale(rad1, r1))
		q3 := mstkAdd(p1, mstkScale(rad0, r1))

		n0 := mstkNorm(mstkAdd(rad0, mstkScale(axis, dr)))
		n1 := mstkNorm(mstkAdd(rad1, mstkScale(axis, dr)))

		uStart := float64(i) / float64(segs)
		uEnd := float64(i+1) / float64(segs)

		i0 := m.addVert(xf.point(q0), xf.normal(n0), uStart, 0)
		i1 := m.addVert(xf.point(q1), xf.normal(n1), uEnd, 0)
		i2 := m.addVert(xf.point(q2), xf.normal(n1), uEnd, length)
		i3 := m.addVert(xf.point(q3), xf.normal(n0), uStart, length)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}

	if cap0 && r0 > 1e-6 {
		nCap := xf.normal(mstkScale(axis, -1))
		ci := m.addVert(xf.point(p0), nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			pt := mstkAdd(p0, mstkScale(mstkAdd(mstkScale(uAxis, c), mstkScale(vAxis, s)), r0))
			ring[i] = m.addVert(xf.point(pt), nCap, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ci, ring[(i+1)%segs], ring[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		nCap := xf.normal(axis)
		ci := m.addVert(xf.point(p1), nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			pt := mstkAdd(p1, mstkScale(mstkAdd(mstkScale(uAxis, c), mstkScale(vAxis, s)), r1))
			ring[i] = m.addVert(xf.point(pt), nCap, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(ci, ring[i], ring[(i+1)%segs])
		}
	}
}

// addTorus appends a torus ring centered at center with symmetry axis normal to the ring plane.
func (m *mstkMesh) addTorus(center, axis mstkV3, majorR, minorR float64, majorSegs, minorSegs int, xf mstkHingeXform) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	ax := mstkNorm(axis)
	ref := mstkV3{0, 1, 0}
	if math.Abs(mstkDot(ax, ref)) > 0.92 {
		ref = mstkV3{1, 0, 0}
	}
	uAxis := mstkNorm(mstkCross(ref, ax))
	vAxis := mstkNorm(mstkCross(ax, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mstkAdd(mstkScale(uAxis, ct), mstkScale(vAxis, st))
		ringCenter := mstkAdd(center, mstkScale(rad, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mstkNorm(mstkAdd(mstkScale(rad, cp), mstkScale(ax, sp)))
			pt := mstkAdd(ringCenter, mstkScale(n, minorR))
			grid[i][j] = m.addVert(xf.point(pt), xf.normal(n), float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
		}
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

type mstkCutout struct {
	cx float64
	r  float64
}

// addNotchedStockBoard constructs a watertight wooden stock board with semicircular cutouts along its mating edge.
// If isUpper is false, the board occupies [seamY - boardH, seamY] with cutouts dipping downward from seamY.
// If isUpper is true, the board occupies [seamY, seamY + boardH] with cutouts arching upward from seamY.
func (m *mstkMesh) addNotchedStockBoard(x0, x1, seamY, boardH, zCenter, thick float64, cutouts []mstkCutout, isUpper bool, xf mstkHingeXform) {
	if x1 <= x0 || boardH <= 1e-5 || thick <= 1e-5 {
		return
	}
	const arcSegs = 12

	type pt2 struct{ x, y float64 }
	var profile []pt2
	profile = append(profile, pt2{x0, seamY})

	sign := -1.0 // lower board dips downward
	outerY := seamY - boardH
	if isUpper {
		sign = 1.0 // upper board arches upward
		outerY = seamY + boardH
	}

	for _, c := range cutouts {
		leftX := c.cx - c.r
		rightX := c.cx + c.r
		if leftX <= x0+0.01 || rightX >= x1-0.01 || c.r >= boardH*0.82 {
			continue
		}
		profile = append(profile, pt2{leftX, seamY})
		for s := 1; s < arcSegs; s++ {
			t := float64(s) / float64(arcSegs)
			ang := math.Pi * (1.0 - t) // pi -> 0
			px := c.cx + c.r*math.Cos(ang)
			py := seamY + sign*c.r*math.Sin(ang)
			profile = append(profile, pt2{px, py})
		}
		profile = append(profile, pt2{rightX, seamY})
	}
	profile = append(profile, pt2{x1, seamY})

	zFront := zCenter + thick*0.5
	zBack := zCenter - thick*0.5

	for i := 0; i < len(profile)-1; i++ {
		pA := profile[i]
		pB := profile[i+1]
		if math.Hypot(pB.x-pA.x, pB.y-pA.y) < 1e-7 {
			continue
		}

		// Front (+Z) and Back (-Z) faces
		if !isUpper {
			// Lower board: outerY < seamY (outer is bottom, profile is top)
			m.addQuadXform(
				mstkV3{pA.x, outerY, zFront},
				mstkV3{pB.x, outerY, zFront},
				mstkV3{pB.x, pB.y, zFront},
				mstkV3{pA.x, pA.y, zFront},
				mstkV3{0, 0, 1}, pA.x, outerY, pB.x, pB.y, xf,
			)
			m.addQuadXform(
				mstkV3{pB.x, outerY, zBack},
				mstkV3{pA.x, outerY, zBack},
				mstkV3{pA.x, pA.y, zBack},
				mstkV3{pB.x, pB.y, zBack},
				mstkV3{0, 0, -1}, pB.x, outerY, pA.x, pA.y, xf,
			)
			// Bottom outer face (-Y)
			m.addQuadXform(
				mstkV3{pA.x, outerY, zBack},
				mstkV3{pB.x, outerY, zBack},
				mstkV3{pB.x, outerY, zFront},
				mstkV3{pA.x, outerY, zFront},
				mstkV3{0, -1, 0}, pA.x, 0, pB.x, thick, xf,
			)
			// Top mating / cutout inner surface
			edge := mstkV3{pB.x - pA.x, pB.y - pA.y, 0}
			segLen := mstkLen(edge)
			nTop := mstkNorm(mstkV3{-edge.y, edge.x, 0})
			m.addQuadXform(
				mstkV3{pA.x, pA.y, zFront},
				mstkV3{pB.x, pB.y, zFront},
				mstkV3{pB.x, pB.y, zBack},
				mstkV3{pA.x, pA.y, zBack},
				nTop, 0, 0, segLen, thick, xf,
			)
		} else {
			// Upper board: outerY > seamY (profile is bottom, outer is top)
			m.addQuadXform(
				mstkV3{pA.x, pA.y, zFront},
				mstkV3{pB.x, pB.y, zFront},
				mstkV3{pB.x, outerY, zFront},
				mstkV3{pA.x, outerY, zFront},
				mstkV3{0, 0, 1}, pA.x, pA.y, pB.x, outerY, xf,
			)
			m.addQuadXform(
				mstkV3{pB.x, pB.y, zBack},
				mstkV3{pA.x, pA.y, zBack},
				mstkV3{pA.x, outerY, zBack},
				mstkV3{pB.x, outerY, zBack},
				mstkV3{0, 0, -1}, pB.x, pB.y, pA.x, outerY, xf,
			)
			// Top outer face (+Y)
			m.addQuadXform(
				mstkV3{pA.x, outerY, zFront},
				mstkV3{pB.x, outerY, zFront},
				mstkV3{pB.x, outerY, zBack},
				mstkV3{pA.x, outerY, zBack},
				mstkV3{0, 1, 0}, pA.x, 0, pB.x, thick, xf,
			)
			// Bottom mating / cutout inner surface
			edge := mstkV3{pB.x - pA.x, pB.y - pA.y, 0}
			segLen := mstkLen(edge)
			nBot := mstkNorm(mstkV3{edge.y, -edge.x, 0})
			m.addQuadXform(
				mstkV3{pA.x, pA.y, zBack},
				mstkV3{pB.x, pB.y, zBack},
				mstkV3{pB.x, pB.y, zFront},
				mstkV3{pA.x, pA.y, zFront},
				nBot, 0, 0, segLen, thick, xf,
			)
		}
	}

	// Left and right end caps
	yLow, yHigh := outerY, seamY
	if isUpper {
		yLow, yHigh = seamY, outerY
	}
	m.addQuadXform(
		mstkV3{x0, yLow, zBack}, mstkV3{x0, yLow, zFront},
		mstkV3{x0, yHigh, zFront}, mstkV3{x0, yHigh, zBack},
		mstkV3{-1, 0, 0}, 0, 0, thick, boardH, xf,
	)
	m.addQuadXform(
		mstkV3{x1, yLow, zFront}, mstkV3{x1, yLow, zBack},
		mstkV3{x1, yHigh, zBack}, mstkV3{x1, yHigh, zFront},
		mstkV3{1, 0, 0}, 0, 0, thick, boardH, xf,
	)
}

// -----------------------------------------------------------------------------
// Shared Architectural & Hardware Assemblies
// -----------------------------------------------------------------------------

// mstkBuildPlinth builds a two-tier stepped cobblestone plinth grounded at y=0 and returns topY.
func mstkBuildPlinth(p *mstkParts, w, d, h float64, rng *mstkRNG) float64 {
	tier1H := h * 0.55
	tier2H := h - tier1H

	// Core stone slabs
	p.stone.addBox(mstkV3{0, tier1H * 0.5, 0}, mstkV3{w, tier1H, d}, mstkHingeXform{})
	p.stone.addBox(mstkV3{0, tier1H + tier2H*0.5, 0}, mstkV3{w * 0.88, tier2H, d * 0.88}, mstkHingeXform{})

	// Dressed perimeter curb stones on upper tier for silhouette richness
	stoneW := 0.22
	stoneD := 0.14
	nX := int(math.Max(4, math.Round((w*0.88)/stoneW)))
	stepX := (w * 0.88) / float64(nX)
	for i := 0; i < nX; i++ {
		cx := -w*0.44 + (float64(i)+0.5)*stepX
		for _, side := range []float64{-1, 1} {
			jitterH := rng.rangeF(-0.008, 0.008)
			jitterZ := rng.rangeF(-0.006, 0.006)
			cz := side*(d*0.44-stoneD*0.45) + jitterZ
			sh := tier2H + 0.012 + jitterH
			p.stone.addBox(mstkV3{cx, tier1H + sh*0.5, cz}, mstkV3{stepX * 0.94, sh, stoneD}, mstkHingeXform{})
		}
	}

	nZ := int(math.Max(3, math.Round((d*0.88-stoneD*2)/stoneW)))
	stepZ := (d*0.88 - stoneD*2) / float64(nZ)
	for i := 0; i < nZ; i++ {
		cz := -(d*0.44 - stoneD) + (float64(i)+0.5)*stepZ
		for _, side := range []float64{-1, 1} {
			jitterH := rng.rangeF(-0.008, 0.008)
			jitterX := rng.rangeF(-0.006, 0.006)
			cx := side*(w*0.44-stoneD*0.45) + jitterX
			sh := tier2H + 0.012 + jitterH
			p.stone.addBox(mstkV3{cx, tier1H + sh*0.5, cz}, mstkV3{stoneD, sh, stepZ * 0.94}, mstkHingeXform{})
		}
	}
	return h
}

// mstkBuildBench builds a rustic mortised oak prisoner bench behind the stocks.
func mstkBuildBench(p *mstkParts, width, baseY, zCenter float64) {
	seatH := 0.44
	seatThick := 0.055
	seatDepth := 0.30
	legW := 0.075

	// Two thick plank boards for the seat
	plankD := seatDepth*0.5 - 0.006
	p.plank.addBox(mstkV3{0, baseY + seatH - seatThick*0.5, zCenter - plankD*0.5 - 0.004}, mstkV3{width, seatThick, plankD}, mstkHingeXform{})
	p.plank.addBox(mstkV3{0, baseY + seatH - seatThick*0.5, zCenter + plankD*0.5 + 0.004}, mstkV3{width, seatThick, plankD}, mstkHingeXform{})

	// Trestle legs and foot runners
	legSpanX := width * 0.38
	legH := seatH - seatThick
	for _, side := range []float64{-1, 1} {
		lx := side * legSpanX
		p.oak.addBox(mstkV3{lx, baseY + legH*0.5, zCenter}, mstkV3{legW, legH, seatDepth * 0.78}, mstkHingeXform{})
		// Foot runner resting on baseY
		p.oak.addBox(mstkV3{lx, baseY + 0.035, zCenter}, mstkV3{legW * 1.15, 0.07, seatDepth * 1.18}, mstkHingeXform{})
	}
	// Longitudinal stretcher rail
	p.oak.addBox(mstkV3{0, baseY + legH*0.42, zCenter}, mstkV3{legSpanX*2 - legW*0.5, 0.06, 0.055}, mstkHingeXform{})
}

// mstkBuildStockHardware adds forged-iron strap hinges (left), padlock hasp & padlock (right), and bolts.
func mstkBuildStockHardware(p *mstkParts, x0, x1, seamY, boardH, zCenter, thick float64, hingeXF mstkHingeXform) {
	strapThick := 0.012
	strapH := 0.042
	strapLen := math.Min(0.28, (x1-x0)*0.24)
	frontZ := zCenter + thick*0.5 + strapThick*0.5
	backZ := zCenter - thick*0.5 - strapThick*0.5

	// Left side: forged-iron hinge knuckle & pin + lower & upper straps
	hingeX := x0 + 0.015
	p.iron.addCylinder(
		mstkV3{hingeX, seamY, zCenter - thick*0.58},
		mstkV3{hingeX, seamY, zCenter + thick*0.58},
		0.020, 0.020, 10, true, true, mstkHingeXform{},
	)
	for _, zFace := range []float64{frontZ, backZ} {
		// Lower strap (fixed)
		p.iron.addBox(mstkV3{x0 + strapLen*0.5, seamY - boardH*0.32, zFace}, mstkV3{strapLen, strapH, strapThick}, mstkHingeXform{})
		// Vertical ear up to hinge pin
		p.iron.addBox(mstkV3{hingeX, seamY - boardH*0.16, zFace}, mstkV3{0.04, boardH * 0.34, strapThick}, mstkHingeXform{})

		// Upper strap (rotates with upper board)
		p.iron.addBox(mstkV3{x0 + strapLen*0.5, seamY + boardH*0.32, zFace}, mstkV3{strapLen, strapH, strapThick}, hingeXF)
		p.iron.addBox(mstkV3{hingeX, seamY + boardH*0.16, zFace}, mstkV3{0.04, boardH * 0.34, strapThick}, hingeXF)

		// Forged rivet heads
		for _, frac := range []float64{0.35, 0.78} {
			rx := x0 + strapLen*frac
			p.iron.addBox(mstkV3{rx, seamY - boardH*0.32, zFace + math.Copysign(0.008, zFace-zCenter)}, mstkV3{0.018, 0.018, 0.014}, mstkHingeXform{})
			p.iron.addBox(mstkV3{rx, seamY + boardH*0.32, zFace + math.Copysign(0.008, zFace-zCenter)}, mstkV3{0.018, 0.018, 0.014}, hingeXF)
		}
	}

	// Right side: padlock hasp (rotates with upper board) + staple & heavy padlock (fixed to lower board)
	latchX := x1 - 0.045
	// Upper hasp strap & drop tab on front face
	p.iron.addBox(mstkV3{x1 - strapLen*0.45, seamY + boardH*0.32, frontZ}, mstkV3{strapLen * 0.9, strapH, strapThick}, hingeXF)
	p.iron.addBox(mstkV3{latchX, seamY + boardH*0.02, frontZ + 0.010}, mstkV3{0.036, boardH * 0.65, strapThick}, hingeXF)

	// Lower staple plate & eye
	p.iron.addBox(mstkV3{x1 - strapLen*0.45, seamY - boardH*0.32, frontZ}, mstkV3{strapLen * 0.9, strapH, strapThick}, mstkHingeXform{})
	p.iron.addTorus(mstkV3{latchX, seamY - boardH*0.32, frontZ + 0.022}, mstkV3{1, 0, 0}, 0.018, 0.006, 10, 6, mstkHingeXform{})

	// Heavy iron padlock hanging from the staple
	padY := seamY - boardH*0.32 - 0.068
	padZ := frontZ + 0.032
	p.iron.addBox(mstkV3{latchX, padY, padZ}, mstkV3{0.062, 0.072, 0.030}, mstkHingeXform{})
	p.iron.addTorus(mstkV3{latchX, padY + 0.044, padZ}, mstkV3{0, 0, 1}, 0.022, 0.007, 12, 6, mstkHingeXform{})
}

// mstkBuildShackleRing adds a bolted iron eye plate, heavy shackle ring, and hanging chain links to a post face.
func mstkBuildShackleRing(p *mstkParts, pos, outwardNormal mstkV3, chainLinks int) {
	n := mstkNorm(outwardNormal)
	// Mounting plate
	plateCenter := mstkAdd(pos, mstkScale(n, 0.008))
	if math.Abs(n.x) > 0.5 {
		p.iron.addBox(plateCenter, mstkV3{0.016, 0.09, 0.09}, mstkHingeXform{})
	} else {
		p.iron.addBox(plateCenter, mstkV3{0.09, 0.09, 0.016}, mstkHingeXform{})
	}
	// Heavy iron ring
	ringCenter := mstkAdd(pos, mstkScale(n, 0.042))
	ringAxis := mstkV3{0, 0, 1}
	if math.Abs(n.z) > 0.5 {
		ringAxis = mstkV3{1, 0, 0}
	}
	p.iron.addTorus(ringCenter, ringAxis, 0.036, 0.009, 12, 6, mstkHingeXform{})

	// Hanging chain links
	for i := 0; i < chainLinks; i++ {
		ly := ringCenter.y - 0.052 - float64(i)*0.046
		linkAxis := ringAxis
		if i%2 == 1 {
			linkAxis = n
		}
		p.iron.addTorus(mstkV3{ringCenter.x, ly, ringCenter.z}, linkAxis, 0.024, 0.0065, 10, 6, mstkHingeXform{})
	}
}

// mstkBuildParchmentNotice adds a weathered parchment decree tacked to a wooden backing board on a post.
func mstkBuildParchmentNotice(p *mstkParts, x, y, z float64) {
	w, h := 0.24, 0.30
	// Wooden backing board
	p.oak.addBox(mstkV3{x, y, z + 0.010}, mstkV3{w + 0.04, h + 0.04, 0.020}, mstkHingeXform{})
	// Parchment sheet
	p.parchment.addBox(mstkV3{x, y, z + 0.024}, mstkV3{w, h, 0.006}, mstkHingeXform{})
	// Corner iron tacks
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			p.iron.addBox(mstkV3{x + sx*(w*0.42), y + sy*(h*0.42), z + 0.029}, mstkV3{0.014, 0.014, 0.010}, mstkHingeXform{})
		}
	}
}

// mstkBuildWoodenSteps adds two rustic wooden access steps on the front (+Z) of a plinth or platform.
func mstkBuildWoodenSteps(p *mstkParts, width, topY, frontZ float64) {
	if topY < 0.08 {
		return
	}
	stepCount := 2
	stepH := topY / float64(stepCount)
	stepD := 0.22
	for i := 0; i < stepCount; i++ {
		sy := float64(stepCount-1-i)*stepH + stepH*0.5
		sz := frontZ + (float64(i)+0.5)*stepD
		// Tread plank
		p.plank.addBox(mstkV3{0, sy + stepH*0.38, sz}, mstkV3{width, 0.036, stepD * 0.96}, mstkHingeXform{})
		// Side stringer blocks
		blockH := float64(stepCount-i) * stepH
		for _, side := range []float64{-1, 1} {
			p.oak.addBox(mstkV3{side * (width * 0.40), blockH * 0.5, sz}, mstkV3{0.07, blockH - 0.02, stepD * 0.90}, mstkHingeXform{})
		}
	}
}

// -----------------------------------------------------------------------------
// Style Builders
// -----------------------------------------------------------------------------

func mstkBuildFoot(p *mstkParts, w, d, h, open float64, plinth, bench bool, rng *mstkRNG) {
	baseY := 0.0
	if plinth {
		plinthH := math.Min(0.24, h*0.19)
		baseY = mstkBuildPlinth(p, w, d, plinthH, rng)
	}

	postW := 0.13
	postSpan := w * 0.66
	postH := math.Max(0.78, h-baseY)
	stockZ := d * 0.12

	// Two heavy mortised oak side posts with cross-feet & diagonal knee braces
	footLen := d * 0.42
	for _, side := range []float64{-1, 1} {
		px := side * (postSpan * 0.5)
		p.oak.addPostWithCap(px, stockZ, baseY, baseY+postH, postW, postW)
		// Cross-foot sleeper beam
		p.oak.addBox(mstkV3{px, baseY + 0.055, stockZ}, mstkV3{postW * 1.12, 0.11, footLen}, mstkHingeXform{})
		// Fore & aft diagonal knee braces
		for _, zSide := range []float64{-1, 1} {
			p.oak.addBeam(
				mstkV3{px, baseY + 0.09, stockZ + zSide*(footLen*0.38)},
				mstkV3{px, baseY + postH*0.40, stockZ + zSide*(postW*0.38)},
				0.075, 0.075,
			)
		}
	}

	// Lower tie rail between posts
	p.oak.addBox(mstkV3{0, baseY + 0.14, stockZ}, mstkV3{postSpan - postW*0.5, 0.08, 0.08}, mstkHingeXform{})

	// Ankle stock boards (lower fixed + upper hinged)
	boardX0 := -postSpan*0.5 + postW*0.35
	boardX1 := postSpan*0.5 - postW*0.35
	boardThick := 0.075
	boardH := math.Min(0.24, postH*0.24)
	seamY := baseY + postH*0.56

	ankleOffset := (boardX1 - boardX0) * 0.22
	ankleR := math.Min(0.068, boardH*0.36)
	cutouts := []mstkCutout{
		{cx: -ankleOffset, r: ankleR},
		{cx: ankleOffset, r: ankleR},
	}

	hingeAngle := open * (65.0 * math.Pi / 180.0)
	hingeXF := mstkNewHinge(boardX0+0.015, seamY, hingeAngle)

	p.plank.addNotchedStockBoard(boardX0, boardX1, seamY, boardH, stockZ, boardThick, cutouts, false, mstkHingeXform{})
	p.plank.addNotchedStockBoard(boardX0, boardX1, seamY, boardH, stockZ, boardThick, cutouts, true, hingeXF)

	// Iron strap hinges, padlock hasp, and padlock
	mstkBuildStockHardware(p, boardX0, boardX1, seamY, boardH, stockZ, boardThick, hingeXF)

	// Side iron shackle ring on right post
	mstkBuildShackleRing(p, mstkV3{postSpan*0.5 + postW*0.5, baseY + postH*0.42, stockZ}, mstkV3{1, 0, 0}, 3)

	// Accompanying wooden prisoner bench behind the stocks
	if bench {
		benchZ := stockZ - d*0.30
		mstkBuildBench(p, postSpan*0.86, baseY, benchZ)
	}
}

func mstkBuildDouble(p *mstkParts, w, d, h, open float64, plinth, bench bool, rng *mstkRNG) {
	baseY := 0.0
	if plinth {
		plinthH := math.Min(0.24, h*0.18)
		baseY = mstkBuildPlinth(p, w, d, plinthH, rng)
	}

	postW := 0.14
	postSpan := w * 0.78
	postH := math.Max(0.84, h-baseY)
	stockZ := d * 0.12

	// Outer side posts with braced wooden legs + lower central stanchion
	footLen := d * 0.44
	for _, side := range []float64{-1, 1} {
		px := side * (postSpan * 0.5)
		p.oak.addPostWithCap(px, stockZ, baseY, baseY+postH, postW, postW)
		p.oak.addBox(mstkV3{px, baseY + 0.06, stockZ}, mstkV3{postW * 1.15, 0.12, footLen}, mstkHingeXform{})
		for _, zSide := range []float64{-1, 1} {
			p.oak.addBeam(
				mstkV3{px, baseY + 0.10, stockZ + zSide*(footLen*0.40)},
				mstkV3{px, baseY + postH*0.42, stockZ + zSide*(postW*0.40)},
				0.08, 0.08,
			)
		}
		// Side iron shackle rings with hanging chains
		mstkBuildShackleRing(p, mstkV3{px + side*(postW*0.5), baseY + postH*0.45, stockZ}, mstkV3{side, 0, 0}, 4)
	}

	// Lower tie beam and central support block beneath the wide stock board
	p.oak.addBox(mstkV3{0, baseY + 0.15, stockZ}, mstkV3{postSpan - postW*0.5, 0.09, 0.09}, mstkHingeXform{})
	seamY := baseY + postH*0.56
	boardH := math.Min(0.25, postH*0.23)
	p.oak.addBox(mstkV3{0, baseY + (seamY-boardH-baseY)*0.5, stockZ}, mstkV3{0.11, seamY - boardH - baseY, 0.11}, mstkHingeXform{})

	// Wide twin-prisoner stock boards (4 semicircular ankle cutouts)
	boardX0 := -postSpan*0.5 + postW*0.35
	boardX1 := postSpan*0.5 - postW*0.35
	boardThick := 0.08
	innerSpan := boardX1 - boardX0
	ankleR := math.Min(0.065, boardH*0.35)

	cutouts := []mstkCutout{
		{cx: -innerSpan * 0.34, r: ankleR},
		{cx: -innerSpan * 0.16, r: ankleR},
		{cx: innerSpan * 0.16, r: ankleR},
		{cx: innerSpan * 0.34, r: ankleR},
	}

	hingeAngle := open * (60.0 * math.Pi / 180.0)
	hingeXF := mstkNewHinge(boardX0+0.015, seamY, hingeAngle)

	p.plank.addNotchedStockBoard(boardX0, boardX1, seamY, boardH, stockZ, boardThick, cutouts, false, mstkHingeXform{})
	p.plank.addNotchedStockBoard(boardX0, boardX1, seamY, boardH, stockZ, boardThick, cutouts, true, hingeXF)

	// Iron hardware + center iron reinforcement bands
	mstkBuildStockHardware(p, boardX0, boardX1, seamY, boardH, stockZ, boardThick, hingeXF)
	for _, zOff := range []float64{boardThick*0.5 + 0.008, -boardThick*0.5 - 0.008} {
		p.iron.addBox(mstkV3{0, seamY - boardH*0.5, stockZ + zOff}, mstkV3{0.055, boardH * 0.92, 0.012}, mstkHingeXform{})
		p.iron.addBox(mstkV3{0, seamY + boardH*0.5, stockZ + zOff}, mstkV3{0.055, boardH * 0.92, 0.012}, hingeXF)
	}

	// Weathered parchment notice posted on the left post front face
	mstkBuildParchmentNotice(p, -postSpan*0.5, baseY+postH*0.78, stockZ+postW*0.5)

	// Wide two-prisoner wooden bench
	if bench {
		benchZ := stockZ - d*0.30
		mstkBuildBench(p, postSpan*0.90, baseY, benchZ)
	}
}

func mstkBuildCovered(p *mstkParts, w, d, h, open float64, plinth, bench bool, rng *mstkRNG) {
	baseY := 0.0
	if plinth {
		plinthH := math.Min(0.24, h*0.10)
		baseY = mstkBuildPlinth(p, w, d, plinthH, rng)
		mstkBuildWoodenSteps(p, w*0.44, baseY, d*0.50)
	}

	postW := 0.13
	frameW := w * 0.78
	frameD := d * 0.74
	eaveY := baseY + (h-baseY)*0.68
	ridgeY := h
	roofOverhangX := 0.24
	roofOverhangZ := 0.22

	// Four corner timber posts with mortised knee braces
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * frameW * 0.5
			pz := sz * frameD * 0.5
			p.oak.addBox(mstkV3{px, (baseY + eaveY) * 0.5, pz}, mstkV3{postW, eaveY - baseY, postW}, mstkHingeXform{})
			// Base iron strap collar
			p.iron.addBox(mstkV3{px, baseY + 0.09, pz}, mstkV3{postW + 0.018, 0.05, postW + 0.018}, mstkHingeXform{})
			// Knee braces along X and Z
			p.oak.addBeam(
				mstkV3{px, eaveY - 0.38, pz},
				mstkV3{px - sx*0.34, eaveY - 0.04, pz},
				0.075, 0.075,
			)
			p.oak.addBeam(
				mstkV3{px, eaveY - 0.38, pz},
				mstkV3{px, eaveY - 0.04, pz - sz*0.34},
				0.075, 0.075,
			)
		}
	}

	// Top wall plates and tie beams
	for _, sz := range []float64{-1, 1} {
		p.oak.addBox(mstkV3{0, eaveY, sz * frameD * 0.5}, mstkV3{frameW + postW*1.6, 0.12, 0.12}, mstkHingeXform{})
	}
	for _, sx := range []float64{-1, 1} {
		p.oak.addBox(mstkV3{sx * frameW * 0.5, eaveY, 0}, mstkV3{0.12, 0.12, frameD + postW*1.6}, mstkHingeXform{})
		// Gable king post & rafters at both ends
		p.oak.addBox(mstkV3{sx * frameW * 0.5, (eaveY + ridgeY) * 0.5, 0}, mstkV3{0.10, ridgeY - eaveY, 0.10}, mstkHingeXform{})
	}

	// Ridge beam
	roofLenX := frameW + roofOverhangX*2
	p.oak.addBox(mstkV3{0, ridgeY - 0.05, 0}, mstkV3{roofLenX, 0.11, 0.10}, mstkHingeXform{})

	// Pitched roof rafters and overlapping weathered shingle courses
	halfRunZ := frameD*0.5 + roofOverhangZ
	riseY := ridgeY - eaveY
	slopeLen := math.Hypot(halfRunZ, riseY)

	// Rafters
	for i := 0; i < 4; i++ {
		rx := -frameW*0.5 + float64(i)*(frameW/3.0)
		for _, sz := range []float64{-1, 1} {
			p.oak.addBeam(
				mstkV3{rx, eaveY - 0.02, sz * halfRunZ},
				mstkV3{rx, ridgeY - 0.04, 0},
				0.07, 0.09,
			)
		}
	}

	// Overlapping shingle courses on both roof slopes
	courses := 5
	for _, sz := range []float64{-1, 1} {
		// Slope tangent running from eave toward ridge
		slopeDir := mstkNorm(mstkV3{0, riseY, -sz * halfRunZ})
		ax := mstkV3{1, 0, 0}
		// Outward roof normal (+Y tilted outward toward sz)
		roofNormal := mstkNorm(mstkV3{0, halfRunZ, sz * riseY})
		// Ensure right-handed orthonormal basis (ax x ay = az)
		az := slopeDir
		ay := mstkNorm(mstkCross(az, ax))
		if mstkDot(ay, roofNormal) < 0 {
			ay = mstkScale(ay, -1)
		}

		// Roof sheathing deck underneath shingles
		deckCenter := mstkAdd(
			mstkV3{0, eaveY + riseY*0.5, sz * halfRunZ * 0.5},
			mstkScale(roofNormal, 0.03),
		)
		p.oak.addOrientedBox(deckCenter, ax, roofNormal, mstkNorm(mstkCross(ax, roofNormal)), mstkV3{roofLenX * 0.98, 0.032, slopeLen})

		courseStep := slopeLen / float64(courses)
		for c := 0; c < courses; c++ {
			t := (float64(c) + 0.5) / float64(courses)
			pos := mstkV3{
				0,
				eaveY + riseY*t,
				sz * halfRunZ * (1.0 - t),
			}
			// Slight step-up per course to look like overlapping shingles
			offset := mstkAdd(pos, mstkScale(roofNormal, 0.058+float64(c%2)*0.005+rng.rangeF(-0.003, 0.003)))
			p.shingle.addOrientedBox(offset, ax, roofNormal, mstkNorm(mstkCross(ax, roofNormal)), mstkV3{roofLenX, 0.026, courseStep * 1.18})
		}
	}
	// Timber ridge cap
	p.shingle.addBox(mstkV3{0, ridgeY + 0.05, 0}, mstkV3{roofLenX + 0.04, 0.08, 0.14}, mstkHingeXform{})

	// Ankle stock beam assembly positioned between the front posts
	stockZ := frameD * 0.22
	stockSpan := frameW * 0.72
	stockPostW := 0.11
	stockPostH := 0.96
	for _, side := range []float64{-1, 1} {
		px := side * stockSpan * 0.5
		p.oak.addPostWithCap(px, stockZ, baseY, baseY+stockPostH, stockPostW, stockPostW)
	}
	p.oak.addBox(mstkV3{0, baseY + 0.13, stockZ}, mstkV3{stockSpan - stockPostW*0.4, 0.075, 0.075}, mstkHingeXform{})

	boardX0 := -stockSpan*0.5 + stockPostW*0.35
	boardX1 := stockSpan*0.5 - stockPostW*0.35
	boardThick := 0.075
	boardH := 0.22
	seamY := baseY + 0.54
	ankleOffset := (boardX1 - boardX0) * 0.22
	ankleR := 0.064
	cutouts := []mstkCutout{
		{cx: -ankleOffset, r: ankleR},
		{cx: ankleOffset, r: ankleR},
	}

	hingeAngle := open * (65.0 * math.Pi / 180.0)
	hingeXF := mstkNewHinge(boardX0+0.015, seamY, hingeAngle)

	p.plank.addNotchedStockBoard(boardX0, boardX1, seamY, boardH, stockZ, boardThick, cutouts, false, mstkHingeXform{})
	p.plank.addNotchedStockBoard(boardX0, boardX1, seamY, boardH, stockZ, boardThick, cutouts, true, hingeXF)
	mstkBuildStockHardware(p, boardX0, boardX1, seamY, boardH, stockZ, boardThick, hingeXF)

	// Forged-iron lantern hook & hanging lantern on front-right corner post
	hookX := frameW * 0.5
	hookY := eaveY - 0.22
	hookZ := frameD*0.5 + postW*0.5
	hookTip := mstkV3{hookX, hookY, hookZ + 0.28}
	// Bracket arm & diagonal strut
	p.iron.addBox(mstkV3{hookX, hookY, hookZ + 0.14}, mstkV3{0.024, 0.028, 0.28}, mstkHingeXform{})
	p.iron.addBeam(mstkV3{hookX, hookY - 0.16, hookZ + 0.02}, mstkV3{hookX, hookY, hookZ + 0.20}, 0.018, 0.018)
	// Hook ring & hanging lantern
	p.iron.addTorus(mstkV3{hookTip.x, hookTip.y - 0.03, hookTip.z}, mstkV3{1, 0, 0}, 0.022, 0.006, 10, 6, mstkHingeXform{})
	lanY := hookTip.y - 0.17
	// Lantern cap & base
	p.iron.addCylinder(mstkV3{hookTip.x, lanY + 0.075, hookTip.z}, mstkV3{hookTip.x, lanY + 0.125, hookTip.z}, 0.085, 0.025, 8, true, true, mstkHingeXform{})
	p.iron.addBox(mstkV3{hookTip.x, lanY - 0.075, hookTip.z}, mstkV3{0.13, 0.022, 0.13}, mstkHingeXform{})
	// Lantern corner cage bars
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.iron.addBox(mstkV3{hookTip.x + sx*0.052, lanY, hookTip.z + sz*0.052}, mstkV3{0.012, 0.14, 0.012}, mstkHingeXform{})
		}
	}
	// Glowing amber lantern glass core
	p.lanternLit.addBox(mstkV3{hookTip.x, lanY, hookTip.z}, mstkV3{0.085, 0.125, 0.085}, mstkHingeXform{})

	// Wooden prisoner bench under the canopy
	if bench {
		mstkBuildBench(p, stockSpan*0.92, baseY, -frameD*0.20)
	}
}

func mstkBuildPillory(p *mstkParts, w, d, h, open float64, plinth bool, rng *mstkRNG) {
	baseY := 0.0
	if plinth {
		plinthH := math.Min(0.32, h*0.16)
		baseY = mstkBuildPlinth(p, w, d, plinthH, rng)
		mstkBuildWoodenSteps(p, w*0.48, baseY, d*0.50)
	}

	// Heavy central chamfered oak main post with 4-way diagonal braces
	postW := 0.18
	postTop := baseY + (h-baseY)*0.72
	p.oak.addBox(mstkV3{0, (baseY + postTop) * 0.5, 0}, mstkV3{postW, postTop - baseY, postW}, mstkHingeXform{})
	// Iron base collar
	p.iron.addBox(mstkV3{0, baseY + 0.08, 0}, mstkV3{postW + 0.022, 0.06, postW + 0.022}, mstkHingeXform{})

	braceSpan := math.Min(w, d) * 0.34
	for _, dir := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		p.oak.addBeam(
			mstkV3{dir[0] * braceSpan, baseY + 0.04, dir[1] * braceSpan},
			mstkV3{dir[0] * postW * 0.42, baseY + (postTop-baseY)*0.48, dir[1] * postW * 0.42},
			0.085, 0.085,
		)
	}

	// Elevated pillory frame at shoulder height
	boardSpan := w * 0.72
	sidePostW := 0.11
	boardH := math.Min(0.24, (h-postTop)*0.46)
	seamY := postTop + boardH
	frameTopY := seamY + boardH + 0.10

	// Side cheek posts mounted on a horizontal bolster beam atop the main post
	p.oak.addBox(mstkV3{0, postTop - 0.04, 0}, mstkV3{boardSpan + sidePostW*1.4, 0.12, 0.14}, mstkHingeXform{})
	for _, side := range []float64{-1, 1} {
		sx := side * (boardSpan * 0.5)
		p.oak.addPostWithCap(sx, 0, postTop-0.08, frameTopY, sidePostW, sidePostW)
		// Diagonal support struts from main post up to bolster ends
		p.oak.addBeam(
			mstkV3{side * postW * 0.42, postTop - 0.42, 0},
			mstkV3{sx * 0.85, postTop - 0.06, 0},
			0.075, 0.075,
		)
	}

	// Pillory boards with 1 central neck hole + 2 flanking wrist holes
	boardX0 := -boardSpan*0.5 + sidePostW*0.35
	boardX1 := boardSpan*0.5 - sidePostW*0.35
	boardThick := 0.075
	innerW := boardX1 - boardX0
	neckR := math.Min(0.085, boardH*0.42)
	wristR := math.Min(0.050, boardH*0.28)
	cutouts := []mstkCutout{
		{cx: -innerW * 0.30, r: wristR},
		{cx: 0, r: neckR},
		{cx: innerW * 0.30, r: wristR},
	}

	hingeAngle := open * (65.0 * math.Pi / 180.0)
	hingeXF := mstkNewHinge(boardX0+0.015, seamY, hingeAngle)

	p.plank.addNotchedStockBoard(boardX0, boardX1, seamY, boardH, 0, boardThick, cutouts, false, mstkHingeXform{})
	p.plank.addNotchedStockBoard(boardX0, boardX1, seamY, boardH, 0, boardThick, cutouts, true, hingeXF)
	mstkBuildStockHardware(p, boardX0, boardX1, seamY, boardH, 0, boardThick, hingeXF)

	// Iron shackle chains & weathered crime placard on the main post
	mstkBuildShackleRing(p, mstkV3{postW * 0.5, baseY + (postTop-baseY)*0.55, 0}, mstkV3{1, 0, 0}, 4)
	mstkBuildShackleRing(p, mstkV3{-postW * 0.5, baseY + (postTop-baseY)*0.55, 0}, mstkV3{-1, 0, 0}, 4)
	mstkBuildParchmentNotice(p, 0, baseY+(postTop-baseY)*0.68, postW*0.5)
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mstkBuild(opts mstkOptions) (*scenemodel.Built, mstkReport, error) {
	if !mstkValidStyle(opts.Style) {
		return nil, mstkReport{}, fmt.Errorf("gen mesh pillory: invalid style %q", opts.Style)
	}

	defW, defD, defH := mstkDefaultDims(opts.Style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w <= 0 {
		w = defW
	}
	if d <= 0 {
		d = defD
	}
	if h <= 0 {
		h = defH
	}

	rng := mstkNewRNG(opts.Seed)
	p := mstkNewParts()

	switch opts.Style {
	case "double":
		mstkBuildDouble(p, w, d, h, opts.Open, opts.Plinth, opts.Bench, rng)
	case "covered":
		mstkBuildCovered(p, w, d, h, opts.Open, opts.Plinth, opts.Bench, rng)
	case "pillory":
		mstkBuildPillory(p, w, d, h, opts.Open, opts.Plinth, rng)
	default:
		mstkBuildFoot(p, w, d, h, opts.Open, opts.Plinth, opts.Bench, rng)
	}

	pal := mstkDefaultPalette()
	entries := []struct {
		sub  *mstkMesh
		spec mstkMatSpec
	}{
		{p.oak, pal.oak},
		{p.plank, pal.plank},
		{p.iron, pal.iron},
		{p.stone, pal.stone},
		{p.shingle, pal.shingle},
		{p.parchment, pal.parchment},
		{p.lanternLit, pal.lanternLit},
	}

	// Ground all vertices cleanly at y=0 in case of tiny floating-point offsets.
	minY := math.Inf(1)
	for _, e := range entries {
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, e := range entries {
			for i := range e.sub.positions {
				e.sub.positions[i].Y -= shift
			}
		}
	}

	var parts []scenemodel.Part
	var matNames []string
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.spec.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1.0,
			},
			Emissive: math3d.Vec3{
				X: e.spec.emissive[0],
				Y: e.spec.emissive[1],
				Z: e.spec.emissive[2],
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("stocks")
	if err := root.AddChild(node); err != nil {
		return nil, mstkReport{}, fmt.Errorf("gen mesh pillory: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stocks": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "stocks",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mstkReport{
		Style:     opts.Style,
		Width:     math.Round(w*1e4) / 1e4,
		Depth:     math.Round(d*1e4) / 1e4,
		Height:    math.Round(h*1e4) / 1e4,
		Open:      math.Round(opts.Open*1e4) / 1e4,
		Plinth:    opts.Plinth,
		Bench:     opts.Bench,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mstkCleanVec3(bMin),
		BoundsMax: mstkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstkCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mstkWriteGLB(outPath string, opts mstkOptions) (mstkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mstkReport{}, errors.New("gen mesh pillory: output path is required")
	}

	built, rep, err := mstkBuild(opts)
	if err != nil {
		return mstkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstkReport{}, fmt.Errorf("gen mesh pillory: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstkReport{}, fmt.Errorf("gen mesh pillory: mkdir: %w", err)
	}
	if err := mstkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstkReport{}, fmt.Errorf("gen mesh pillory: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mstkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpillory-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
