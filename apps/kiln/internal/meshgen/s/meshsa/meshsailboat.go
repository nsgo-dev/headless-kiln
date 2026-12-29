package meshsa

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshsailboatCommand = &clikit.Command{
	Name:    "meshsailboat",
	Summary: "Generate procedural Bermudan cruising sloop, two-masted ocean ketch yacht, and gaff-rigged wooden cutter sailboat GLBs (sloop, ketch, cutter), and coastal sloop, tanbark cutter and outrigger proa sailing craft",
	Define:  mslbtDefine,
}

const (
	mslbtDefaultStyle = "sloop"
	mslbtDefaultSeed  = int64(1)

	mslbtMinDim = 0.5
	mslbtMaxDim = 50.0
)

type mslbtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Sails  bool
	Lit    bool
	Seed   int64
}

type mslbtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sails     bool       `json:"sails"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mslbtResult struct {
	clikit.Result
	mslbtReport
}

func mslbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		sails   bool
		lit     bool
		seed    int64
		asJSON  bool
		own     mslbcFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mslbtDefaultStyle, "sailboat `style`: sloop, ketch, cutter, or one of "+strings.Join(mslbcStyleNames, ", ")+", the fiberglass coastal sloop yacht, the varnished gaff cutter with tanbark sails and the tropical outrigger proa, which take -width 0.8..25 (default 2.8), -depth 2..60 (default 8.5) and -height 2..60 (default 9.6); kiln gen mesh yacht makes motor yachts and a catamaran")
	fs.Float64Var(&width, "width", 0, "overall beam `width` along X in meters (0 = style default; 0.5..50.0)")
	fs.Float64Var(&depth, "depth", 0, "overall length `depth` along Z in meters (0 = style default; 0.5..50.0)")
	fs.Float64Var(&height, "height", 0, "overall masthead `height` along Y in meters (0 = style default; 0.5..50.0)")
	fs.BoolVar(&sails, "sails", true, "hoist billowing full sails (false leaves bare masts, booms, and rigging)")
	fs.BoolVar(&lit, "lit", true, "enable glowing warm cabin portlights and red/green bow navigation lights")
	fs.Int64Var(&seed, "seed", mslbtDefaultSeed, "deterministic PRNG `seed` for subtle sail billow and helm variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	own.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sailboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sailboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mslbcStyles[style]; ok {
			return mslbcRun(a, set, mslbcArgs{style: style, width: width, depth: depth, height: height, seed: seed, out: outPath, asJSON: asJSON, own: own})
		}
		for _, name := range mslbcOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style %s only", name, strings.Join(mslbcStyleNames, ", "))
			}
		}
		if !mslbtValidStyle(style) {
			return clikit.Usagef("-style must be sloop, ketch, cutter, or %s, got %q", strings.Join(mslbcStyleNames, ", "), style)
		}
		if !mslbtValidDim(width) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mslbtMinDim, mslbtMaxDim, width)
		}
		if !mslbtValidDim(depth) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mslbtMinDim, mslbtMaxDim, depth)
		}
		if !mslbtValidDim(height) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mslbtMinDim, mslbtMaxDim, height)
		}

		opts := mslbtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Sails:  sails,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mslbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mslbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsailboat"},
			mslbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, sails=%t, lit=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Sails, rep.Lit, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mslbtValidStyle(style string) bool {
	switch style {
	case "sloop", "ketch", "cutter":
		return true
	default:
		return false
	}
}

func mslbtValidDim(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v == 0 || (v >= mslbtMinDim && v <= mslbtMaxDim)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mslbtRNG struct {
	state uint64
}

func mslbtNewRNG(seed int64) *mslbtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mslbtRNG{state: s}
}

func (r *mslbtRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mslbtRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mslbtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mslbtMatSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mslbtParts struct {
	hull         *mslbtMesh
	waterline    *mslbtMesh
	teak         *mslbtMesh
	coachroof    *mslbtMesh
	portlight    *mslbtMesh
	spar         *mslbtMesh
	sail         *mslbtMesh
	sailTrim     *mslbtMesh
	stainless    *mslbtMesh
	rigging      *mslbtMesh
	navPort      *mslbtMesh
	navStarboard *mslbtMesh
}

func mslbtNewParts() *mslbtParts {
	return &mslbtParts{
		hull:         &mslbtMesh{},
		waterline:    &mslbtMesh{},
		teak:         &mslbtMesh{},
		coachroof:    &mslbtMesh{},
		portlight:    &mslbtMesh{},
		spar:         &mslbtMesh{},
		sail:         &mslbtMesh{},
		sailTrim:     &mslbtMesh{},
		stainless:    &mslbtMesh{},
		rigging:      &mslbtMesh{},
		navPort:      &mslbtMesh{},
		navStarboard: &mslbtMesh{},
	}
}

func mslbtPaletteSpecs(style string, lit bool) [12]mslbtMatSpec {
	// Style-specific hull, spar, sail, and hardware materials.
	hullSpec := mslbtMatSpec{name: "hull_topsides", color: [3]float32{0.08, 0.17, 0.36}, roughness: 0.22, metallic: 0.05}
	wlSpec := mslbtMatSpec{name: "waterline_stripe", color: [3]float32{0.62, 0.11, 0.12}, roughness: 0.32, metallic: 0.02}
	roofSpec := mslbtMatSpec{name: "coachroof", color: [3]float32{0.93, 0.94, 0.95}, roughness: 0.26, metallic: 0.02}
	sparSpec := mslbtMatSpec{name: "spar_mast", color: [3]float32{0.77, 0.79, 0.82}, roughness: 0.30, metallic: 0.86}
	sailSpec := mslbtMatSpec{name: "sail_cloth", color: [3]float32{0.95, 0.94, 0.90}, roughness: 0.82, metallic: 0.0}
	trimSpec := mslbtMatSpec{name: "sail_trim", color: [3]float32{0.20, 0.25, 0.34}, roughness: 0.72, metallic: 0.0}
	steelSpec := mslbtMatSpec{name: "stainless_steel", color: [3]float32{0.83, 0.85, 0.88}, roughness: 0.20, metallic: 0.94}

	switch style {
	case "ketch":
		hullSpec = mslbtMatSpec{name: "hull_topsides", color: [3]float32{0.91, 0.92, 0.90}, roughness: 0.20, metallic: 0.04}
		wlSpec = mslbtMatSpec{name: "waterline_stripe", color: [3]float32{0.10, 0.22, 0.42}, roughness: 0.30, metallic: 0.04}
		trimSpec = mslbtMatSpec{name: "sail_trim", color: [3]float32{0.58, 0.14, 0.16}, roughness: 0.72, metallic: 0.0}
	case "cutter":
		hullSpec = mslbtMatSpec{name: "hull_topsides", color: [3]float32{0.35, 0.18, 0.09}, roughness: 0.36, metallic: 0.0}
		wlSpec = mslbtMatSpec{name: "waterline_stripe", color: [3]float32{0.56, 0.18, 0.12}, roughness: 0.40, metallic: 0.04}
		roofSpec = mslbtMatSpec{name: "coachroof", color: [3]float32{0.90, 0.86, 0.78}, roughness: 0.34, metallic: 0.0}
		sparSpec = mslbtMatSpec{name: "spar_mast", color: [3]float32{0.64, 0.43, 0.20}, roughness: 0.42, metallic: 0.0}
		sailSpec = mslbtMatSpec{name: "sail_cloth", color: [3]float32{0.60, 0.24, 0.12}, roughness: 0.86, metallic: 0.0}
		trimSpec = mslbtMatSpec{name: "sail_trim", color: [3]float32{0.38, 0.15, 0.08}, roughness: 0.78, metallic: 0.0}
		steelSpec = mslbtMatSpec{name: "stainless_steel", color: [3]float32{0.76, 0.56, 0.24}, roughness: 0.28, metallic: 0.90}
	}

	portlightSpec := mslbtMatSpec{name: "portlight_glass", color: [3]float32{0.07, 0.14, 0.21}, roughness: 0.10, metallic: 0.14}
	navPortSpec := mslbtMatSpec{name: "nav_port", color: [3]float32{0.42, 0.06, 0.06}, roughness: 0.18, metallic: 0.06}
	navStbdSpec := mslbtMatSpec{name: "nav_starboard", color: [3]float32{0.06, 0.38, 0.14}, roughness: 0.18, metallic: 0.06}
	if lit {
		portlightSpec = mslbtMatSpec{
			name:      "portlight_glass",
			color:     [3]float32{0.98, 0.82, 0.46},
			emissive:  [3]float32{1.35, 0.92, 0.32},
			roughness: 0.16,
			metallic:  0.0,
		}
		navPortSpec = mslbtMatSpec{
			name:      "nav_port",
			color:     [3]float32{0.98, 0.18, 0.14},
			emissive:  [3]float32{1.60, 0.20, 0.14},
			roughness: 0.15,
			metallic:  0.0,
		}
		navStbdSpec = mslbtMatSpec{
			name:      "nav_starboard",
			color:     [3]float32{0.16, 0.95, 0.38},
			emissive:  [3]float32{0.18, 1.50, 0.42},
			roughness: 0.15,
			metallic:  0.0,
		}
	}

	return [12]mslbtMatSpec{
		hullSpec,
		wlSpec,
		{name: "teak_deck", color: [3]float32{0.60, 0.41, 0.22}, roughness: 0.68, metallic: 0.0},
		roofSpec,
		portlightSpec,
		sparSpec,
		sailSpec,
		trimSpec,
		steelSpec,
		{name: "rigging_line", color: [3]float32{0.20, 0.21, 0.24}, roughness: 0.84, metallic: 0.04},
		navPortSpec,
		navStbdSpec,
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Primitives
// -----------------------------------------------------------------------------

type mslbtMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mslbtRotPoint(lx, ly, lz, rx, ry, rz float64) [3]float64 {
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	x1 := lx*crz - ly*srz
	y1 := lx*srz + ly*crz
	z1 := lz

	y2 := y1*crx - z1*srx
	z2 := y1*srx + z1*crx
	x2 := x1

	x3 := x2*cry + z2*sry
	z3 := -x2*sry + z2*cry
	y3 := y2
	return [3]float64{x3, y3, z3}
}

func (m *mslbtMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		// Fall back to second triangle edge when p0==p1 (e.g. bow apex).
		e1 = [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		e2 = [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
		nx = e1[1]*e2[2] - e1[2]*e2[1]
		ny = e1[2]*e2[0] - e1[0]*e2[2]
		nz = e1[0]*e2[1] - e1[1]*e2[0]
		nLen = math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nLen < 1e-12 {
			return
		}
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	for i := 0; i < 4; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mslbtMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [3][3]float64{p0, p1, p2}
	uvs := [3][2]float64{uv0, uv1, uv2}
	for i := 0; i < 3; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mslbtMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxRot(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mslbtMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		p := mslbtRotPoint(lx, ly, lz, rx, ry, rz)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// +Z front
	m.addQuad(p001, p101, p111, p011, u00, u10, u11, u01)
	// -Z back
	m.addQuad(p100, p000, p010, p110, u00, u10, u11, u01)
	// +X right
	m.addQuad(p101, p100, p110, p111, u00, u10, u11, u01)
	// -X left
	m.addQuad(p000, p001, p011, p010, u00, u10, u11, u01)
	// +Y top
	m.addQuad(p011, p111, p110, p010, u00, u10, u11, u01)
	// -Y bottom
	m.addQuad(p000, p100, p101, p001, u00, u10, u11, u01)
}

// addTubeSegment builds a tapered cylinder from p0 to p1 with optional end caps.
func (m *mslbtMesh) addTubeSegment(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	if segs < 4 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal frame (u, v, axis).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux := refY*az - refZ*ay
	uy := refZ*ax - refX*az
	uz := refX*ay - refY*ax
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	if uLen < 1e-9 {
		return
	}
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ringPt := func(c [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			c[0] + r*(ca*ux+sa*vx),
			c[1] + r*(ca*uy+sa*vy),
			c[2] + r*(ca*uz+sa*vz),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		q00 := ringPt(p0, r0, a0)
		q10 := ringPt(p0, r0, a1)
		q11 := ringPt(p1, r1, a1)
		q01 := ringPt(p1, r1, a0)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(q00, q10, q11, q01, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		if capEnds {
			if r0 > 1e-6 {
				m.addTri(p0, q10, q00, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
			}
			if r1 > 1e-6 {
				m.addTri(p1, q01, q11, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
			}
		}
	}
}

// addTorus adds a ring centered at (cx,cy,cz) with its hole axis along Z (then rotated by rx,ry,rz).
func (m *mslbtMesh) addTorus(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 6 || minSegs < 4 || majorR <= 1e-5 || minorR <= 1e-5 {
		return
	}
	pt := func(u, v float64) [3]float64 {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lx := r * cu
		ly := r * su
		lz := minorR * sv
		p := mslbtRotPoint(lx, ly, lz, rx, ry, rz)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}
	for i := 0; i < majSegs; i++ {
		u0 := 2.0 * math.Pi * float64(i) / float64(majSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majSegs)
		tu0 := float64(i) / float64(majSegs)
		tu1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			v0 := 2.0 * math.Pi * float64(j) / float64(minSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minSegs)
			tv0 := float64(j) / float64(minSegs)
			tv1 := float64(j+1) / float64(minSegs)
			m.addQuad(
				pt(u0, v0), pt(u1, v0), pt(u1, v1), pt(u0, v1),
				[2]float64{tu0, tv0}, [2]float64{tu1, tv0}, [2]float64{tu1, tv1}, [2]float64{tu0, tv1},
			)
		}
	}
}

func (m *mslbtMesh) addSphere(cx, cy, cz, rxR, ryR, rzR float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
		return
	}
	pt := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return [3]float64{
			cx + rxR*sp*ct,
			cy + ryR*cp,
			cz + rzR*sp*st,
		}
	}
	for i := 0; i < stacks; i++ {
		phi0 := math.Pi * float64(i) / float64(stacks)
		phi1 := math.Pi * float64(i+1) / float64(stacks)
		v0 := float64(i) / float64(stacks)
		v1 := float64(i+1) / float64(stacks)
		for j := 0; j < slices; j++ {
			t0 := 2.0 * math.Pi * float64(j) / float64(slices)
			t1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			u0 := float64(j) / float64(slices)
			u1 := float64(j+1) / float64(slices)
			p00 := pt(phi0, t0)
			p10 := pt(phi1, t0)
			p11 := pt(phi1, t1)
			p01 := pt(phi0, t1)
			if i == 0 {
				m.addTri(p00, p10, p11, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			} else if i == stacks-1 {
				m.addTri(p00, p10, p01, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v0})
			} else {
				m.addQuad(p00, p10, p11, p01, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Sailboat Architectural Parameters & Hull Lofting
// -----------------------------------------------------------------------------

type mslbtHullSpec struct {
	length         float64 // Hull LOA along Z (excluding bowsprit)
	beam           float64 // Maximum beam along X
	draft          float64 // Keel bottom (y=0) to hull canoe bottom
	canoeDepth     float64 // Hull bottom to sheerline amidships
	bowRise        float64 // Extra sheer height at bow
	sternRise      float64 // Extra sheer height at stern
	transomRatio   float64 // Stern half-beam / max half-beam
	waterlineRatio float64 // Fractional cross-section parameter where boot-top ends
	cockpitT0      float64 // Aft cockpit start t in [0,1]
	cockpitT1      float64 // Forward cockpit end t in [0,1]
	cockpitDepth   float64 // Depth of recessed cockpit sole below deck
}

func mslbtHullZ(h mslbtHullSpec, t float64) float64 {
	return -0.5*h.length + t*h.length
}

func mslbtHullHalfBeam(h mslbtHullSpec, t float64) float64 {
	if t <= 0 {
		return 0.5 * h.beam * h.transomRatio
	}
	if t >= 1 {
		return 0
	}
	// Smooth sailboat waterplane: full midships (t~0.46), fine pointed bow, tucked transom.
	var profile float64
	if t < 0.46 {
		u := t / 0.46
		s := math.Sin(u * math.Pi * 0.5)
		profile = h.transomRatio + (1.0-h.transomRatio)*math.Pow(s, 0.78)
	} else {
		u := (1.0 - t) / 0.54
		profile = math.Pow(u, 0.68) * (0.88 + 0.12*math.Sin(u*math.Pi*0.5))
	}
	return 0.5 * h.beam * profile
}

func mslbtHullSheerY(h mslbtHullSpec, t float64) float64 {
	base := h.draft + h.canoeDepth
	bow := h.bowRise * math.Pow(math.Max(0, (t-0.45)/0.55), 2.1)
	stern := h.sternRise * math.Pow(math.Max(0, (0.45-t)/0.45), 2.0)
	return base + bow + stern
}

func mslbtHullKeelY(h mslbtHullSpec, t float64) float64 {
	// Canoe-body bottom rises toward bow forefoot and aft toward transom.
	fore := 0.52 * h.canoeDepth * math.Pow(math.Max(0, (t-0.68)/0.32), 2.2)
	aft := 0.34 * h.canoeDepth * math.Pow(math.Max(0, (0.28-t)/0.28), 1.9)
	return h.draft + fore + aft
}

func mslbtHullPoint(h mslbtHullSpec, t, u, side float64) [3]float64 {
	z := mslbtHullZ(h, t)
	hb := mslbtHullHalfBeam(h, t)
	y0 := mslbtHullKeelY(h, t)
	y1 := mslbtHullSheerY(h, t)
	// Smooth bilge curve: rounded bottom transitioning to gently flared topsides.
	xFactor := math.Pow(math.Sin(u*math.Pi*0.5), 0.72)
	yFactor := math.Pow(u, 1.12)
	// Subtle forward bow rake along Z near stem.
	zRake := 0.0
	if t > 0.85 {
		k := (t - 0.85) / 0.15
		zRake = k * u * 0.045 * h.length
	}
	return [3]float64{
		side * hb * xFactor,
		y0 + (y1-y0)*yFactor,
		z + zRake,
	}
}

func mslbtAddHull(p *mslbtParts, h mslbtHullSpec) {
	const nT = 26
	const nU = 10
	wlIdx := int(math.Round(h.waterlineRatio * float64(nU)))
	if wlIdx < 2 {
		wlIdx = 2
	}
	if wlIdx > nU-2 {
		wlIdx = nU - 2
	}

	// Loft port (-1) and starboard (+1) hull shells.
	for _, side := range []float64{1.0, -1.0} {
		for i := 0; i < nT; i++ {
			t0 := float64(i) / float64(nT)
			t1 := float64(i+1) / float64(nT)
			for j := 0; j < nU; j++ {
				u0 := float64(j) / float64(nU)
				u1 := float64(j+1) / float64(nU)

				p00 := mslbtHullPoint(h, t0, u0, side)
				p01 := mslbtHullPoint(h, t0, u1, side)
				p11 := mslbtHullPoint(h, t1, u1, side)
				p10 := mslbtHullPoint(h, t1, u0, side)

				uv00 := [2]float64{t0, u0}
				uv01 := [2]float64{t0, u1}
				uv11 := [2]float64{t1, u1}
				uv10 := [2]float64{t1, u0}

				target := p.hull
				if j < wlIdx {
					target = p.waterline
				}
				if side > 0 {
					target.addQuad(p00, p01, p11, p10, uv00, uv01, uv11, uv10)
				} else {
					target.addQuad(p00, p10, p11, p01, uv00, uv10, uv11, uv01)
				}
			}
		}
	}

	// Transom cap at t = 0 facing -Z.
	for j := 0; j < nU; j++ {
		u0 := float64(j) / float64(nU)
		u1 := float64(j+1) / float64(nU)
		s0 := mslbtHullPoint(h, 0, u0, 1.0)
		s1 := mslbtHullPoint(h, 0, u1, 1.0)
		pt0 := mslbtHullPoint(h, 0, u0, -1.0)
		pt1 := mslbtHullPoint(h, 0, u1, -1.0)
		target := p.hull
		if j < wlIdx {
			target = p.waterline
		}
		target.addQuad(s0, pt0, pt1, s1, [2]float64{1, u0}, [2]float64{0, u0}, [2]float64{0, u1}, [2]float64{1, u1})
	}

	// Laid teak deck surface with recessed cockpit well between cockpitT0 and cockpitT1.
	cockpitHalfW := 0.56
	for i := 0; i < nT; i++ {
		t0 := float64(i) / float64(nT)
		t1 := float64(i+1) / float64(nT)
		tMid := 0.5 * (t0 + t1)

		s0 := mslbtHullPoint(h, t0, 1.0, 1.0)
		s1 := mslbtHullPoint(h, t1, 1.0, 1.0)
		pt0 := mslbtHullPoint(h, t0, 1.0, -1.0)
		pt1 := mslbtHullPoint(h, t1, 1.0, -1.0)

		// Slight deck camber (+Y at centerline).
		camber0 := 0.045 * math.Abs(s0[0])
		camber1 := 0.045 * math.Abs(s1[0])
		c0 := [3]float64{0, s0[1] + camber0, s0[2]}
		c1 := [3]float64{0, s1[1] + camber1, s1[2]}

		if tMid >= h.cockpitT0 && tMid <= h.cockpitT1 {
			// Side decks only; cockpit well is recessed below.
			inS0 := [3]float64{s0[0] * cockpitHalfW, s0[1] + camber0*0.5, s0[2]}
			inS1 := [3]float64{s1[0] * cockpitHalfW, s1[1] + camber1*0.5, s1[2]}
			inP0 := [3]float64{pt0[0] * cockpitHalfW, pt0[1] + camber0*0.5, pt0[2]}
			inP1 := [3]float64{pt1[0] * cockpitHalfW, pt1[1] + camber1*0.5, pt1[2]}

			// Starboard & port side decks (+Y normal).
			p.teak.addQuad(inS0, inS1, s1, s0, [2]float64{0.7, t0}, [2]float64{0.7, t1}, [2]float64{1, t1}, [2]float64{1, t0})
			p.teak.addQuad(pt0, pt1, inP1, inP0, [2]float64{0, t0}, [2]float64{0, t1}, [2]float64{0.3, t1}, [2]float64{0.3, t0})

			// Recessed cockpit sole and inner vertical walls.
			soleS0 := [3]float64{inS0[0] * 0.88, inS0[1] - h.cockpitDepth, inS0[2]}
			soleS1 := [3]float64{inS1[0] * 0.88, inS1[1] - h.cockpitDepth, inS1[2]}
			soleP0 := [3]float64{inP0[0] * 0.88, inP0[1] - h.cockpitDepth, inP0[2]}
			soleP1 := [3]float64{inP1[0] * 0.88, inP1[1] - h.cockpitDepth, inP1[2]}

			p.teak.addQuad(soleP0, soleP1, soleS1, soleS0, [2]float64{0, t0}, [2]float64{0, t1}, [2]float64{1, t1}, [2]float64{1, t0})
			// Starboard inner wall facing -X.
			p.coachroof.addQuad(soleS0, soleS1, inS1, inS0, [2]float64{0, t0}, [2]float64{0, t1}, [2]float64{1, t1}, [2]float64{1, t0})
			// Port inner wall facing +X.
			p.coachroof.addQuad(inP0, inP1, soleP1, soleP0, [2]float64{0, t0}, [2]float64{0, t1}, [2]float64{1, t1}, [2]float64{1, t0})
		} else {
			// Full flush deck (+Y normal).
			p.teak.addQuad(c0, c1, s1, s0, [2]float64{0.5, t0}, [2]float64{0.5, t1}, [2]float64{1, t1}, [2]float64{1, t0})
			p.teak.addQuad(pt0, pt1, c1, c0, [2]float64{0, t0}, [2]float64{0, t1}, [2]float64{0.5, t1}, [2]float64{0.5, t0})
		}

		// Rubrail molding along sheerline.
		p.rigging.addTubeSegment(s0, s1, 0.032, 0.032, 6, false)
		p.rigging.addTubeSegment(pt0, pt1, 0.032, 0.032, 6, false)
	}

	// Close forward and aft cockpit bulkheads.
	for _, endSpec := range []struct {
		t      float64
		invert bool
	}{
		{h.cockpitT0, false},
		{h.cockpitT1, true},
	} {
		s := mslbtHullPoint(h, endSpec.t, 1.0, 1.0)
		pt := mslbtHullPoint(h, endSpec.t, 1.0, -1.0)
		camber := 0.045 * math.Abs(s[0])
		topS := [3]float64{s[0] * cockpitHalfW, s[1] + camber*0.5, s[2]}
		topP := [3]float64{pt[0] * cockpitHalfW, pt[1] + camber*0.5, pt[2]}
		botS := [3]float64{topS[0] * 0.88, topS[1] - h.cockpitDepth, topS[2]}
		botP := [3]float64{topP[0] * 0.88, topP[1] - h.cockpitDepth, topP[2]}
		if endSpec.invert {
			p.coachroof.addQuad(topS, botS, botP, topP, [2]float64{1, 1}, [2]float64{1, 0}, [2]float64{0, 0}, [2]float64{0, 1})
		} else {
			p.coachroof.addQuad(topP, topS, botS, botP, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
}

// -----------------------------------------------------------------------------
// Keel & Rudder
// -----------------------------------------------------------------------------

// mslbtAddFoilBlade builds a swept hydrofoil blade from top chord to bottom chord.
func mslbtAddFoilBlade(m *mslbtMesh, zTopLead, zTopTrail, yTop, zBotLead, zBotTrail, yBot, halfThickTop, halfThickBot float64) {
	const segs = 10
	foilX := func(u, ht float64) float64 {
		// NACA-like symmetrical thickness distribution.
		return ht * math.Sin(math.Pow(u, 0.65)*math.Pi)
	}
	for _, side := range []float64{1.0, -1.0} {
		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			zt0 := zTopLead + (zTopTrail-zTopLead)*u0
			zt1 := zTopLead + (zTopTrail-zTopLead)*u1
			zb0 := zBotLead + (zBotTrail-zBotLead)*u0
			zb1 := zBotLead + (zBotTrail-zBotLead)*u1

			p00 := [3]float64{side * foilX(u0, halfThickTop), yTop, zt0}
			p10 := [3]float64{side * foilX(u1, halfThickTop), yTop, zt1}
			p11 := [3]float64{side * foilX(u1, halfThickBot), yBot, zb1}
			p01 := [3]float64{side * foilX(u0, halfThickBot), yBot, zb0}

			if side > 0 {
				m.addQuad(p00, p01, p11, p10, [2]float64{u0, 1}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
			} else {
				m.addQuad(p00, p10, p11, p01, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0}, [2]float64{u0, 0})
			}
		}
	}
	// Bottom cap along yBot.
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		zb0 := zBotLead + (zBotTrail-zBotLead)*u0
		zb1 := zBotLead + (zBotTrail-zBotLead)*u1
		s0 := [3]float64{foilX(u0, halfThickBot), yBot, zb0}
		s1 := [3]float64{foilX(u1, halfThickBot), yBot, zb1}
		pt0 := [3]float64{-foilX(u0, halfThickBot), yBot, zb0}
		pt1 := [3]float64{-foilX(u1, halfThickBot), yBot, zb1}
		m.addQuad(s0, pt0, pt1, s1, [2]float64{1, u0}, [2]float64{0, u0}, [2]float64{0, u1}, [2]float64{1, u1})
	}
}

func mslbtAddKeelAndRudder(p *mslbtParts, h mslbtHullSpec, style string) {
	if style == "cutter" {
		// Heritage cutaway long keel resting flat at y = 0.
		zLeadTop := mslbtHullZ(h, 0.72)
		zTrailTop := mslbtHullZ(h, 0.14)
		zLeadBot := mslbtHullZ(h, 0.56)
		zTrailBot := mslbtHullZ(h, 0.16)
		mslbtAddFoilBlade(p.waterline, zLeadTop, zTrailTop, h.draft+0.25, zLeadBot, zTrailBot, 0.0, 0.22, 0.14)

		// Sternpost-hung wooden rudder.
		rLead := mslbtHullZ(h, 0.15)
		rTrail := mslbtHullZ(h, 0.03)
		mslbtAddFoilBlade(p.hull, rLead, rTrail, h.draft+0.42, rLead-0.06, rTrail+0.04, 0.14, 0.08, 0.05)
		return
	}

	// Swept fin keel with weighted lead torpedo bulb resting at y = 0.
	bulbR := 0.16
	if style == "ketch" {
		bulbR = 0.20
	}
	zLeadTop := mslbtHullZ(h, 0.58)
	zTrailTop := mslbtHullZ(h, 0.36)
	zLeadBot := mslbtHullZ(h, 0.50)
	zTrailBot := mslbtHullZ(h, 0.34)
	mslbtAddFoilBlade(p.waterline, zLeadTop, zTrailTop, h.draft+0.22, zLeadBot, zTrailBot, bulbR, 0.16, 0.11)

	// Torpedo ballast bulb (bottom touches y = 0).
	bulbZ := 0.5 * (zLeadBot + zTrailBot)
	bulbLen := math.Abs(zLeadBot-zTrailBot) * 0.78
	p.waterline.addSphere(0, bulbR, bulbZ, bulbR*1.05, bulbR, bulbLen, 10, 14)

	// Balanced spade rudder (or skeg-hung rudder on ketch).
	rLead := mslbtHullZ(h, 0.15)
	rTrail := mslbtHullZ(h, 0.07)
	rTop := mslbtHullKeelY(h, 0.11) + 0.18
	rBot := h.draft * 0.30
	mslbtAddFoilBlade(p.waterline, rLead, rTrail, rTop, rLead-0.08, rTrail-0.03, rBot, 0.08, 0.045)
	if style == "ketch" {
		// Rudder skeg forward of rudder.
		mslbtAddFoilBlade(p.waterline, rLead+0.35, rLead, rTop+0.04, rLead+0.12, rLead-0.06, rBot+0.18, 0.09, 0.05)
	}
}

// -----------------------------------------------------------------------------
// Cockpit, Helm Wheel / Tiller & Cabin Superstructure
// -----------------------------------------------------------------------------

func mslbtAddCockpitAndHelm(p *mslbtParts, h mslbtHullSpec, style string, helmAngle float64) {
	tMid := 0.5 * (h.cockpitT0 + h.cockpitT1)
	zStart := mslbtHullZ(h, h.cockpitT0)
	zEnd := mslbtHullZ(h, h.cockpitT1)
	cockpitLen := zEnd - zStart
	zMid := 0.5 * (zStart + zEnd)
	deckY := mslbtHullSheerY(h, tMid)
	soleY := deckY - h.cockpitDepth
	hb := mslbtHullHalfBeam(h, tMid)
	innerW := hb * 0.52

	// Teak cockpit bench seats along port and starboard.
	benchW := innerW * 0.34
	benchH := h.cockpitDepth * 0.52
	for _, side := range []float64{-1.0, 1.0} {
		bx := side * (innerW - benchW*0.52)
		p.teak.addBox(bx, soleY+benchH, zMid, benchW, 0.07, cockpitLen*0.86)
		p.coachroof.addBox(bx, soleY+benchH*0.5, zMid, benchW*0.82, benchH, cockpitLen*0.82)
		// Raised angled cockpit coaming lip.
		p.coachroof.addBox(side*(innerW+0.08), deckY+0.10, zMid, 0.14, 0.20, cockpitLen*0.92)
		// Primary cockpit sheet winch on coaming.
		wx := side * (innerW + 0.10)
		wy := deckY + 0.20
		wz := zMid + cockpitLen*0.08
		p.stainless.addTubeSegment([3]float64{wx, wy, wz}, [3]float64{wx, wy + 0.15, wz}, 0.075, 0.068, 10, true)
		p.stainless.addTubeSegment([3]float64{wx, wy + 0.15, wz}, [3]float64{wx, wy + 0.18, wz}, 0.085, 0.085, 10, true)
	}

	// Companionway hatch & washboards at forward end of cockpit.
	p.teak.addBox(0, deckY+0.02, zEnd-0.06, innerW*0.64, h.cockpitDepth*0.92, 0.09)
	p.coachroof.addBox(0, deckY+0.42, zEnd+0.18, innerW*0.76, 0.12, 0.72)

	// Mainsheet traveler track across cockpit.
	p.stainless.addBox(0, deckY+0.05, zEnd-0.28, innerW*1.85, 0.04, 0.06)

	if style == "cutter" {
		// Curved varnished wooden tiller attached to rudder stock.
		tillerZ := zStart + 0.18
		p.stainless.addTubeSegment([3]float64{0, soleY, tillerZ}, [3]float64{0, deckY + 0.14, tillerZ}, 0.06, 0.055, 8, true)
		p.spar.addTubeSegment(
			[3]float64{0, deckY + 0.12, tillerZ},
			[3]float64{math.Sin(helmAngle) * 0.20, deckY + 0.28, tillerZ + 1.15},
			0.048, 0.032, 8, true,
		)
		return
	}

	// Stainless binnacle pedestal, compass dome, and spoked helm wheel.
	helmZ := zStart + cockpitLen*0.30
	pedTopY := soleY + h.cockpitDepth + 0.42
	p.coachroof.addTubeSegment([3]float64{0, soleY, helmZ}, [3]float64{0, pedTopY, helmZ}, 0.11, 0.095, 10, true)
	// Compass binnacle dome & guard hoop.
	p.stainless.addSphere(0, pedTopY+0.08, helmZ, 0.10, 0.09, 0.10, 8, 12)
	p.stainless.addTubeSegment([3]float64{-0.18, soleY, helmZ + 0.10}, [3]float64{-0.18, pedTopY + 0.20, helmZ + 0.10}, 0.02, 0.02, 6, false)
	p.stainless.addTubeSegment([3]float64{0.18, soleY, helmZ + 0.10}, [3]float64{0.18, pedTopY + 0.20, helmZ + 0.10}, 0.02, 0.02, 6, false)
	p.stainless.addTubeSegment([3]float64{-0.18, pedTopY + 0.20, helmZ + 0.10}, [3]float64{0.18, pedTopY + 0.20, helmZ + 0.10}, 0.02, 0.02, 6, true)

	// Spoked helm wheel behind pedestal.
	wheelZ := helmZ - 0.16
	wheelY := pedTopY - 0.06
	wheelR := 0.46
	if style == "ketch" {
		wheelR = 0.54
	}
	p.stainless.addTubeSegment([3]float64{0, wheelY, helmZ}, [3]float64{0, wheelY, wheelZ - 0.04}, 0.045, 0.045, 8, true)
	p.stainless.addTorus(0, wheelY, wheelZ, wheelR, 0.022, 20, 8, 0, 0, 0)
	const nSpokes = 6
	for i := 0; i < nSpokes; i++ {
		ang := helmAngle + 2.0*math.Pi*float64(i)/float64(nSpokes)
		ex := math.Cos(ang) * wheelR
		ey := math.Sin(ang) * wheelR
		p.stainless.addTubeSegment([3]float64{0, wheelY, wheelZ}, [3]float64{ex, wheelY + ey, wheelZ}, 0.014, 0.012, 6, false)
	}
}

func mslbtAddCabin(p *mslbtParts, h mslbtHullSpec, style string) {
	zAft := mslbtHullZ(h, h.cockpitT1)
	zFore := mslbtHullZ(h, 0.74)
	if style == "ketch" {
		zFore = mslbtHullZ(h, 0.78)
	}
	cabinLen := zFore - zAft
	cabinZ := 0.5 * (zAft + zFore)
	deckY := mslbtHullSheerY(h, 0.52)
	maxW := h.beam * 0.62

	cabinH := 0.56
	if style == "cutter" {
		cabinH = 0.50
		maxW = h.beam * 0.56
	}

	// Main coachroof trunk sculpted as a tapered 3-section lofted house.
	z0, z1, z2, z3 := zAft, zAft+cabinLen*0.58, zAft+cabinLen*0.86, zFore
	w0, w1, w2, w3 := maxW*0.50, maxW*0.46, maxW*0.34, maxW*0.20
	yBase := deckY - 0.05
	yTop0, yTop1, yTop2, yTop3 := deckY+cabinH, deckY+cabinH*0.95, deckY+cabinH*0.72, deckY+0.12

	zs := [4]float64{z0, z1, z2, z3}
	ws := [4]float64{w0, w1, w2, w3}
	ys := [4]float64{yTop0, yTop1, yTop2, yTop3}

	for i := 0; i < 3; i++ {
		za, zb := zs[i], zs[i+1]
		wa, wb := ws[i], ws[i+1]
		ya, yb := ys[i], ys[i+1]
		waTop, wbTop := wa*0.86, wb*0.86

		// Starboard side (+X)
		p.coachroof.addQuad(
			[3]float64{wa, yBase, za}, [3]float64{waTop, ya, za}, [3]float64{wbTop, yb, zb}, [3]float64{wb, yBase, zb},
			[2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0},
		)
		// Port side (-X)
		p.coachroof.addQuad(
			[3]float64{-wa, yBase, za}, [3]float64{-wb, yBase, zb}, [3]float64{-wbTop, yb, zb}, [3]float64{-waTop, ya, za},
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
		)
		// Crowned roof (+Y)
		p.coachroof.addQuad(
			[3]float64{-waTop, ya, za}, [3]float64{-wbTop, yb, zb}, [3]float64{wbTop, yb, zb}, [3]float64{waTop, ya, za},
			[2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0},
		)
	}
	// Aft & fore faces.
	p.coachroof.addQuad(
		[3]float64{w0, yBase, z0}, [3]float64{-w0, yBase, z0}, [3]float64{-w0 * 0.86, yTop0, z0}, [3]float64{w0 * 0.86, yTop0, z0},
		[2]float64{1, 0}, [2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1},
	)
	p.coachroof.addQuad(
		[3]float64{-w3, yBase, z3}, [3]float64{w3, yBase, z3}, [3]float64{w3 * 0.86, yTop3, z3}, [3]float64{-w3 * 0.86, yTop3, z3},
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
	)

	// Teak handrails on coachroof.
	for _, side := range []float64{-1.0, 1.0} {
		rx := side * w1 * 0.72
		p.teak.addTubeSegment([3]float64{rx, yTop0 + 0.06, z0 + 0.25}, [3]float64{rx * 0.90, yTop1 + 0.06, z1 + 0.15}, 0.022, 0.022, 6, true)
		p.teak.addBox(rx, yTop0+0.02, z0+0.35, 0.035, 0.07, 0.06)
		p.teak.addBox(rx*0.92, yTop1+0.02, z1, 0.035, 0.07, 0.06)
	}

	// Forward deck skylight hatch.
	hatchZ := z1 + (z2-z1)*0.45
	hatchY := 0.5*(yTop1+yTop2) + 0.04
	p.stainless.addBox(0, hatchY, hatchZ, 0.62, 0.08, 0.62)
	p.portlight.addBox(0, hatchY+0.035, hatchZ, 0.52, 0.03, 0.52)

	// Style-specific windows / doghouse / portholes.
	switch style {
	case "ketch":
		// Raised ocean-cruising doghouse salon atop aft half of cabin trunk.
		dhLen := cabinLen * 0.44
		dhZ := z0 + dhLen*0.52
		dhW := maxW * 0.78
		dhH := 0.48
		dhY := yTop0 + dhH*0.44
		p.coachroof.addBox(0, dhY, dhZ, dhW, dhH, dhLen)
		// Panoramic wrap-around salon windows (glowing when -lit=true).
		for _, side := range []float64{-1.0, 1.0} {
			p.portlight.addBox(side*(dhW*0.5+0.008), dhY+0.03, dhZ, 0.03, dhH*0.54, dhLen*0.80)
			p.stainless.addBox(side*(dhW*0.5+0.015), dhY+0.03, dhZ, 0.02, dhH*0.56, 0.04)
		}
		// Forward windshield panes.
		p.portlight.addBox(0, dhY+0.04, dhZ+dhLen*0.5+0.008, dhW*0.76, dhH*0.52, 0.03)
		// Lower hull side portlights.
		for k := 0; k < 3; k++ {
			pz := z1 + float64(k-1)*0.75
			px := maxW * 0.44
			for _, side := range []float64{-1.0, 1.0} {
				p.stainless.addBox(side*(px+0.02), deckY+0.28, pz, 0.04, 0.20, 0.42)
				p.portlight.addBox(side*(px+0.03), deckY+0.28, pz, 0.03, 0.14, 0.34)
			}
		}

	case "cutter":
		// Heritage bronze-bezeled round portholes (3 per side).
		for k := 0; k < 3; k++ {
			frac := 0.20 + float64(k)*0.28
			pz := z0 + cabinLen*frac
			px := (w0 + (w2-w0)*frac) * 0.94
			py := deckY + cabinH*0.50
			for _, side := range []float64{-1.0, 1.0} {
				p.stainless.addTorus(side*px, py, pz, 0.11, 0.022, 14, 6, 0, math.Pi*0.5, 0)
				p.portlight.addTubeSegment(
					[3]float64{side * (px - 0.02), py, pz},
					[3]float64{side * (px + 0.018), py, pz},
					0.095, 0.095, 12, true,
				)
			}
		}
		// Butterfly wooden skylight aft of mast.
		p.teak.addBox(0, yTop0+0.12, cabinZ-0.35, 0.68, 0.18, 0.80)
		p.portlight.addBox(0, yTop0+0.20, cabinZ-0.35, 0.56, 0.05, 0.66)

	default:
		// Modern sloop sleek tinted side windows along coachroof.
		for k := 0; k < 3; k++ {
			frac := 0.16 + float64(k)*0.26
			pz := z0 + cabinLen*frac
			px := (w0 + (w2-w0)*frac) * 0.95
			py := deckY + cabinH*0.50
			for _, side := range []float64{-1.0, 1.0} {
				p.stainless.addBox(side*(px+0.01), py, pz, 0.035, 0.19, 0.52)
				p.portlight.addBox(side*(px+0.02), py, pz, 0.03, 0.14, 0.45)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Deck Hardware, Pulpit, Stanchions, Bowsprit & Navigation Lights
// -----------------------------------------------------------------------------

func mslbtAddDeckHardware(p *mslbtParts, h mslbtHullSpec, style string) (bowspritTip [3]float64) {
	railH := 0.58
	if style == "ketch" {
		railH = 0.66
	}

	// Side stanchions and twin lifelines along port and starboard.
	const nStanchions = 6
	for _, side := range []float64{-1.0, 1.0} {
		var prevTop, prevMid [3]float64
		for i := 0; i < nStanchions; i++ {
			t := 0.08 + float64(i)*0.78/float64(nStanchions-1)
			base := mslbtHullPoint(h, t, 1.0, side)
			base[0] *= 0.96
			top := [3]float64{base[0], base[1] + railH, base[2]}
			mid := [3]float64{base[0], base[1] + railH*0.52, base[2]}
			p.stainless.addTubeSegment(base, top, 0.016, 0.014, 6, true)
			if i > 0 {
				p.stainless.addTubeSegment(prevTop, top, 0.008, 0.008, 5, false)
				p.stainless.addTubeSegment(prevMid, mid, 0.007, 0.007, 5, false)
			}
			prevTop, prevMid = top, mid
		}
	}

	// Bow pulpit rail wrapping around stem.
	bowTip := mslbtHullPoint(h, 0.99, 1.0, 0)
	bowP := mslbtHullPoint(h, 0.86, 1.0, -1.0)
	bowS := mslbtHullPoint(h, 0.86, 1.0, 1.0)
	bowTipTop := [3]float64{0, bowTip[1] + railH*1.08, bowTip[2] + 0.12}
	bowPTop := [3]float64{bowP[0] * 0.96, bowP[1] + railH, bowP[2]}
	bowSTop := [3]float64{bowS[0] * 0.96, bowS[1] + railH, bowS[2]}
	p.stainless.addTubeSegment(bowPTop, bowTipTop, 0.016, 0.016, 6, true)
	p.stainless.addTubeSegment(bowSTop, bowTipTop, 0.016, 0.016, 6, true)
	p.stainless.addTubeSegment([3]float64{0, bowTip[1], bowTip[2]}, bowTipTop, 0.016, 0.016, 6, true)

	// Stern pushpit rail.
	stP := mslbtHullPoint(h, 0.04, 1.0, -1.0)
	stS := mslbtHullPoint(h, 0.04, 1.0, 1.0)
	stPTop := [3]float64{stP[0] * 0.94, stP[1] + railH, stP[2]}
	stSTop := [3]float64{stS[0] * 0.94, stS[1] + railH, stS[2]}
	p.stainless.addTubeSegment([3]float64{stP[0] * 0.94, stP[1], stP[2]}, stPTop, 0.016, 0.016, 6, true)
	p.stainless.addTubeSegment([3]float64{stS[0] * 0.94, stS[1], stS[2]}, stSTop, 0.016, 0.016, 6, true)
	p.stainless.addTubeSegment(stPTop, stSTop, 0.016, 0.016, 6, true)

	// Bow navigation lights (port red -X, starboard green +X) on pulpit brackets.
	navZ := bowTip[2] - 0.25
	navY := bowTip[1] + railH*0.58
	p.stainless.addBox(-0.24, navY, navZ, 0.09, 0.09, 0.12)
	p.navPort.addSphere(-0.26, navY, navZ+0.04, 0.045, 0.042, 0.05, 6, 8)
	p.stainless.addBox(0.24, navY, navZ, 0.09, 0.09, 0.12)
	p.navStarboard.addSphere(0.26, navY, navZ+0.04, 0.045, 0.042, 0.05, 6, 8)

	// Bowsprit for ketch and heritage cutter; anchor roller for sloop.
	bowspritTip = [3]float64{0, bowTip[1] + 0.04, bowTip[2] + 0.16}
	if style == "ketch" || style == "cutter" {
		spritLen := 1.45
		if style == "cutter" {
			spritLen = 2.15
		}
		spritBase := [3]float64{0, bowTip[1] + 0.05, bowTip[2] - 0.95}
		bowspritTip = [3]float64{0, bowTip[1] + 0.22, bowTip[2] + spritLen}
		p.spar.addTubeSegment(spritBase, bowspritTip, 0.085, 0.055, 10, true)
		// Bobstay wire from bowsprit tip down to stem near waterline.
		stemWL := mslbtHullPoint(h, 0.96, h.waterlineRatio*0.95, 0)
		p.stainless.addTubeSegment(bowspritTip, stemWL, 0.012, 0.012, 5, false)
	} else {
		// Stainless bow anchor roller.
		p.stainless.addBox(0, bowTip[1]+0.03, bowTip[2]+0.08, 0.14, 0.08, 0.42)
	}
	return bowspritTip
}

// -----------------------------------------------------------------------------
// Billowing Sail Surface Generators
// -----------------------------------------------------------------------------

// mslbtAddTriSail builds a double-sided billowing triangular Bermudan sail with batten ribs.
func mslbtAddTriSail(p *mslbtParts, tack, head, clew [3]float64, camber, roach float64, battens int) {
	const nu = 10
	const nv = 12

	// Sail surface point at (u, v) where u=0 is luff (tack->head), u=1 is leech (clew->head).
	surfPt := func(u, v float64) [3]float64 {
		lx := tack[0] + (head[0]-tack[0])*v
		ly := tack[1] + (head[1]-tack[1])*v
		lz := tack[2] + (head[2]-tack[2])*v

		// Leech with smooth outward roach curve.
		roachOff := roach * math.Sin(v*math.Pi)
		rx := clew[0] + (head[0]-clew[0])*v
		ry := clew[1] + (head[1]-clew[1])*v + roachOff*0.25
		rz := clew[2] + (head[2]-clew[2])*v - roachOff

		px := lx + (rx-lx)*u
		py := ly + (ry-ly)*u
		pz := lz + (rz-lz)*u

		// Aerodynamic wind billow peaking around 38% chord and mid-height.
		billow := camber * math.Sin(math.Pow(u, 0.72)*math.Pi) * math.Sin(v*math.Pi) * (1.0 - 0.15*v)
		px += billow
		return [3]float64{px, py, pz}
	}

	const halfThick = 0.008
	for i := 0; i < nu; i++ {
		u0 := float64(i) / float64(nu)
		u1 := float64(i+1) / float64(nu)
		for j := 0; j < nv; j++ {
			v0 := float64(j) / float64(nv)
			v1 := float64(j+1) / float64(nv)

			p00 := surfPt(u0, v0)
			p10 := surfPt(u1, v0)
			p11 := surfPt(u1, v1)
			p01 := surfPt(u0, v1)

			// Starboard face (+X offset).
			s00 := [3]float64{p00[0] + halfThick, p00[1], p00[2]}
			s10 := [3]float64{p10[0] + halfThick, p10[1], p10[2]}
			s11 := [3]float64{p11[0] + halfThick, p11[1], p11[2]}
			s01 := [3]float64{p01[0] + halfThick, p01[1], p01[2]}
			// Port face (-X offset).
			b00 := [3]float64{p00[0] - halfThick, p00[1], p00[2]}
			b10 := [3]float64{p10[0] - halfThick, p10[1], p10[2]}
			b11 := [3]float64{p11[0] - halfThick, p11[1], p11[2]}
			b01 := [3]float64{p01[0] - halfThick, p01[1], p01[2]}

			target := p.sail
			if j == nv-1 || (i == nu-1 && j == 0) {
				target = p.sailTrim
			}
			if j == nv-1 {
				// Apex triangles at head.
				target.addTri(s00, s10, s01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
				target.addTri(b00, b01, b10, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v0})
			} else {
				target.addQuad(s00, s10, s11, s01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
				target.addQuad(b00, b01, b11, b10, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
			}
		}
	}

	// Horizontal batten pockets across sail body.
	for b := 1; b <= battens; b++ {
		vb := float64(b) / float64(battens+1)
		for i := 0; i < nu; i++ {
			u0 := float64(i) / float64(nu)
			u1 := float64(i+1) / float64(nu)
			a := surfPt(u0, vb)
			c := surfPt(u1, vb)
			p.sailTrim.addTubeSegment(a, c, 0.016, 0.016, 5, false)
		}
	}
}

// mslbtAddGaffSail builds a quadrilateral gaff-rigged mainsail (tack, throat, peak, clew).
func mslbtAddGaffSail(p *mslbtParts, tack, throat, peak, clew [3]float64, camber float64, battens int) {
	const nu = 10
	const nv = 12

	surfPt := func(u, v float64) [3]float64 {
		// Luff: tack -> throat; Leech: clew -> peak.
		lx := tack[0] + (throat[0]-tack[0])*v
		ly := tack[1] + (throat[1]-tack[1])*v
		lz := tack[2] + (throat[2]-tack[2])*v

		rx := clew[0] + (peak[0]-clew[0])*v
		ry := clew[1] + (peak[1]-clew[1])*v
		rz := clew[2] + (peak[2]-clew[2])*v - 0.14*math.Sin(v*math.Pi)

		px := lx + (rx-lx)*u
		py := ly + (ry-ly)*u
		pz := lz + (rz-lz)*u

		billow := camber * math.Sin(math.Pow(u, 0.74)*math.Pi) * math.Sin(v*math.Pi)
		px += billow
		return [3]float64{px, py, pz}
	}

	const halfThick = 0.009
	for i := 0; i < nu; i++ {
		u0 := float64(i) / float64(nu)
		u1 := float64(i+1) / float64(nu)
		for j := 0; j < nv; j++ {
			v0 := float64(j) / float64(nv)
			v1 := float64(j+1) / float64(nv)

			p00 := surfPt(u0, v0)
			p10 := surfPt(u1, v0)
			p11 := surfPt(u1, v1)
			p01 := surfPt(u0, v1)

			s00 := [3]float64{p00[0] + halfThick, p00[1], p00[2]}
			s10 := [3]float64{p10[0] + halfThick, p10[1], p10[2]}
			s11 := [3]float64{p11[0] + halfThick, p11[1], p11[2]}
			s01 := [3]float64{p01[0] + halfThick, p01[1], p01[2]}

			b00 := [3]float64{p00[0] - halfThick, p00[1], p00[2]}
			b10 := [3]float64{p10[0] - halfThick, p10[1], p10[2]}
			b11 := [3]float64{p11[0] - halfThick, p11[1], p11[2]}
			b01 := [3]float64{p01[0] - halfThick, p01[1], p01[2]}

			target := p.sail
			if j == 0 || j == nv-1 {
				target = p.sailTrim
			}
			target.addQuad(s00, s10, s11, s01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			target.addQuad(b00, b01, b11, b10, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	for b := 1; b <= battens; b++ {
		vb := float64(b) / float64(battens+1)
		for i := 0; i < nu; i++ {
			u0 := float64(i) / float64(nu)
			u1 := float64(i+1) / float64(nu)
			p.sailTrim.addTubeSegment(surfPt(u0, vb), surfPt(u1, vb), 0.017, 0.017, 5, false)
		}
	}
}

// -----------------------------------------------------------------------------
// Masts, Spreaders, Standing Rigging & Style Assemblies
// -----------------------------------------------------------------------------

func mslbtAddMastWithSpreaders(p *mslbtParts, base, top [3]float64, rBase, rTop float64, spreaderCount int, spreaderSpan float64, deckShroudLeft, deckShroudRight [3]float64) {
	p.spar.addTubeSegment(base, top, rBase, rTop, 12, true)
	// Masthead crane & anchor light.
	p.stainless.addBox(top[0], top[1]+0.05, top[2]-0.06, 0.08, 0.06, 0.24)
	p.portlight.addSphere(top[0], top[1]+0.13, top[2], 0.04, 0.055, 0.04, 6, 8)

	// Spreaders and upper/lower standing shrouds.
	var prevL, prevR [3]float64
	prevL = deckShroudLeft
	prevR = deckShroudRight

	for s := 1; s <= spreaderCount; s++ {
		frac := 0.38 + float64(s-1)*0.28
		if spreaderCount == 1 {
			frac = 0.56
		}
		sy := base[1] + (top[1]-base[1])*frac
		span := spreaderSpan * (1.0 - 0.18*float64(s-1))
		tipL := [3]float64{-span, sy + 0.04, base[2] - 0.10}
		tipR := [3]float64{span, sy + 0.04, base[2] - 0.10}
		center := [3]float64{base[0], sy, base[2]}
		p.spar.addTubeSegment(center, tipL, 0.026, 0.016, 6, true)
		p.spar.addTubeSegment(center, tipR, 0.026, 0.016, 6, true)

		// Lower shroud from deck to spreader root.
		p.stainless.addTubeSegment(deckShroudLeft, center, 0.011, 0.011, 5, false)
		p.stainless.addTubeSegment(deckShroudRight, center, 0.011, 0.011, 5, false)

		// Cap shroud routed over spreader tips.
		p.stainless.addTubeSegment(prevL, tipL, 0.012, 0.012, 5, false)
		p.stainless.addTubeSegment(prevR, tipR, 0.012, 0.012, 5, false)
		prevL, prevR = tipL, tipR
	}

	// Upper shroud from top spreader tip to masthead.
	headAttach := [3]float64{top[0], top[1] - 0.28, top[2]}
	p.stainless.addTubeSegment(prevL, headAttach, 0.012, 0.012, 5, false)
	p.stainless.addTubeSegment(prevR, headAttach, 0.012, 0.012, 5, false)
}

func mslbtBuildSloop(p *mslbtParts, opts mslbtOptions, rng *mslbtRNG) {
	h := mslbtHullSpec{
		length:         9.6,
		beam:           3.1,
		draft:          1.55,
		canoeDepth:     1.22,
		bowRise:        0.34,
		sternRise:      0.16,
		transomRatio:   0.58,
		waterlineRatio: 0.42,
		cockpitT0:      0.06,
		cockpitT1:      0.34,
		cockpitDepth:   0.56,
	}

	helmAngle := rng.rangeF(-0.35, 0.35)
	billowScale := rng.rangeF(0.92, 1.08)

	mslbtAddHull(p, h)
	mslbtAddKeelAndRudder(p, h, "sloop")
	mslbtAddCockpitAndHelm(p, h, "sloop", helmAngle)
	mslbtAddCabin(p, h, "sloop")
	bowPt := mslbtAddDeckHardware(p, h, "sloop")

	// Mainmast stepped just forward of midships.
	mastT := 0.56
	mastZ := mslbtHullZ(h, mastT)
	deckY := mslbtHullSheerY(h, mastT) + 0.36
	mastTopY := 12.0
	mastBase := [3]float64{0, deckY, mastZ}
	mastTop := [3]float64{0, mastTopY, mastZ - 0.16} // slight aft rake

	chainL := mslbtHullPoint(h, mastT-0.02, 1.0, -1.0)
	chainR := mslbtHullPoint(h, mastT-0.02, 1.0, 1.0)
	chainL[0] *= 0.88
	chainR[0] *= 0.88
	mslbtAddMastWithSpreaders(p, mastBase, mastTop, 0.105, 0.062, 2, 1.15, chainL, chainR)

	// Main boom & boom vang.
	boomY := deckY + 0.92
	boomLen := 3.65
	boomAft := [3]float64{0.18, boomY + 0.08, mastZ - boomLen}
	boomFore := [3]float64{0, boomY, mastZ - 0.08}
	p.spar.addTubeSegment(boomFore, boomAft, 0.068, 0.056, 8, true)
	// Rigid boom vang.
	p.stainless.addTubeSegment([3]float64{0, deckY + 0.12, mastZ - 0.08}, [3]float64{0.05, boomY - 0.04, mastZ - 1.15}, 0.022, 0.022, 6, true)

	// Forestay and backstay.
	sternPt := mslbtHullPoint(h, 0.01, 1.0, 0)
	p.stainless.addTubeSegment(bowPt, [3]float64{0, mastTopY - 0.25, mastZ - 0.12}, 0.013, 0.013, 5, false)
	p.stainless.addTubeSegment(sternPt, [3]float64{0, mastTopY - 0.08, mastZ - 0.24}, 0.012, 0.012, 5, false)

	// Mainsheet from boom end down to cockpit traveler.
	p.rigging.addTubeSegment(boomAft, [3]float64{0.08, deckY - 0.12, mslbtHullZ(h, 0.28)}, 0.011, 0.011, 5, false)

	if opts.Sails {
		// Billowing Bermudan mainsail.
		mainTack := [3]float64{0, boomY + 0.08, mastZ - 0.12}
		mainHead := [3]float64{0, mastTopY - 0.35, mastZ - 0.20}
		mainClew := [3]float64{boomAft[0], boomAft[1] + 0.08, boomAft[2] + 0.12}
		mslbtAddTriSail(p, mainTack, mainHead, mainClew, 0.62*billowScale, 0.34, 4)

		// Overlapping Genoa jib on forestay.
		jibTack := [3]float64{0, bowPt[1] + 0.12, bowPt[2] - 0.08}
		jibHead := [3]float64{0, mastTopY - 0.42, mastZ - 0.04}
		jibClew := [3]float64{0.72 * billowScale, deckY + 0.55, mastZ - 0.72}
		mslbtAddTriSail(p, jibTack, jibHead, jibClew, 0.55*billowScale, 0.08, 0)
		// Jib sheet to starboard cockpit winch.
		p.rigging.addTubeSegment(jibClew, [3]float64{0.92, deckY - 0.05, mslbtHullZ(h, 0.22)}, 0.011, 0.011, 5, false)
	} else {
		// Neatly furled mainsail bundle resting atop the boom.
		p.sailTrim.addTubeSegment(
			[3]float64{0, boomY + 0.12, mastZ - 0.15},
			[3]float64{boomAft[0], boomAft[1] + 0.11, boomAft[2] + 0.10},
			0.11, 0.09, 8, true,
		)
	}
}

func mslbtBuildKetch(p *mslbtParts, opts mslbtOptions, rng *mslbtRNG) {
	h := mslbtHullSpec{
		length:         12.2,
		beam:           3.85,
		draft:          1.85,
		canoeDepth:     1.42,
		bowRise:        0.42,
		sternRise:      0.22,
		transomRatio:   0.48,
		waterlineRatio: 0.42,
		cockpitT0:      0.16,
		cockpitT1:      0.38,
		cockpitDepth:   0.62,
	}

	helmAngle := rng.rangeF(-0.35, 0.35)
	billowScale := rng.rangeF(0.92, 1.08)

	mslbtAddHull(p, h)
	mslbtAddKeelAndRudder(p, h, "ketch")
	mslbtAddCockpitAndHelm(p, h, "ketch", helmAngle)
	mslbtAddCabin(p, h, "ketch")
	spritTip := mslbtAddDeckHardware(p, h, "ketch")

	// Mainmast (tall, forward of doghouse).
	mainT := 0.62
	mainZ := mslbtHullZ(h, mainT)
	mainDeckY := mslbtHullSheerY(h, mainT) + 0.40
	mainTopY := 14.2
	mainBase := [3]float64{0, mainDeckY, mainZ}
	mainTop := [3]float64{0, mainTopY, mainZ - 0.20}

	mChainL := mslbtHullPoint(h, mainT-0.02, 1.0, -1.0)
	mChainR := mslbtHullPoint(h, mainT-0.02, 1.0, 1.0)
	mChainL[0] *= 0.88
	mChainR[0] *= 0.88
	mslbtAddMastWithSpreaders(p, mainBase, mainTop, 0.125, 0.072, 2, 1.38, mChainL, mChainR)

	// Main boom.
	mainBoomY := mainDeckY + 1.15
	mainBoomLen := 4.35
	mainBoomAft := [3]float64{0.22, mainBoomY + 0.08, mainZ - mainBoomLen}
	p.spar.addTubeSegment([3]float64{0, mainBoomY, mainZ - 0.10}, mainBoomAft, 0.078, 0.064, 8, true)

	// Aft mizzen mast (stepped behind cockpit helm).
	mizT := 0.11
	mizZ := mslbtHullZ(h, mizT)
	mizDeckY := mslbtHullSheerY(h, mizT)
	mizTopY := 9.3
	mizBase := [3]float64{0, mizDeckY, mizZ}
	mizTop := [3]float64{0, mizTopY, mizZ - 0.12}

	zChainL := mslbtHullPoint(h, mizT, 1.0, -1.0)
	zChainR := mslbtHullPoint(h, mizT, 1.0, 1.0)
	zChainL[0] *= 0.86
	zChainR[0] *= 0.86
	mslbtAddMastWithSpreaders(p, mizBase, mizTop, 0.082, 0.048, 1, 0.82, zChainL, zChainR)

	// Mizzen boom overhanging stern slightly.
	mizBoomY := mizDeckY + 0.95
	mizBoomLen := 2.45
	mizBoomAft := [3]float64{0.16, mizBoomY + 0.08, mizZ - mizBoomLen}
	p.spar.addTubeSegment([3]float64{0, mizBoomY, mizZ - 0.06}, mizBoomAft, 0.056, 0.046, 8, true)

	// Standing stays: outer forestay to bowsprit, inner staysail stay to bow, triatic stay between mastheads, mizzen backstays.
	bowDeck := mslbtHullPoint(h, 0.96, 1.0, 0)
	p.stainless.addTubeSegment(spritTip, [3]float64{0, mainTopY - 0.28, mainZ - 0.16}, 0.014, 0.014, 5, false)
	p.stainless.addTubeSegment(bowDeck, [3]float64{0, mainTopY * 0.78, mainZ - 0.10}, 0.012, 0.012, 5, false)
	p.stainless.addTubeSegment([3]float64{0, mainTopY - 0.12, mainZ - 0.24}, [3]float64{0, mizTopY - 0.10, mizZ - 0.08}, 0.012, 0.012, 5, false)
	p.stainless.addTubeSegment(mslbtHullPoint(h, 0.02, 1.0, -0.7), [3]float64{0, mizTopY - 0.15, mizZ - 0.16}, 0.011, 0.011, 5, false)
	p.stainless.addTubeSegment(mslbtHullPoint(h, 0.02, 1.0, 0.7), [3]float64{0, mizTopY - 0.15, mizZ - 0.16}, 0.011, 0.011, 5, false)

	if opts.Sails {
		// 1. Billowing mainsail.
		mslbtAddTriSail(
			p,
			[3]float64{0, mainBoomY + 0.08, mainZ - 0.14},
			[3]float64{0, mainTopY - 0.40, mainZ - 0.24},
			[3]float64{mainBoomAft[0], mainBoomAft[1] + 0.08, mainBoomAft[2] + 0.14},
			0.72*billowScale, 0.40, 4,
		)
		// 2. Billowing mizzen sail.
		mslbtAddTriSail(
			p,
			[3]float64{0, mizBoomY + 0.07, mizZ - 0.10},
			[3]float64{0, mizTopY - 0.28, mizZ - 0.15},
			[3]float64{mizBoomAft[0], mizBoomAft[1] + 0.07, mizBoomAft[2] + 0.10},
			0.44*billowScale, 0.24, 3,
		)
		// 3. Outer yankee jib on bowsprit forestay.
		jibClew := [3]float64{0.84 * billowScale, mainDeckY + 0.85, mainZ + 0.45}
		mslbtAddTriSail(
			p,
			[3]float64{0, spritTip[1] + 0.10, spritTip[2] - 0.10},
			[3]float64{0, mainTopY - 0.46, mainZ - 0.06},
			jibClew,
			0.64*billowScale, 0.08, 0,
		)
		p.rigging.addTubeSegment(jibClew, [3]float64{1.15, mainDeckY - 0.15, mslbtHullZ(h, 0.28)}, 0.012, 0.012, 5, false)

		// 4. Inner staysail.
		stayClew := [3]float64{0.58 * billowScale, mainDeckY + 0.65, mainZ - 0.18}
		mslbtAddTriSail(
			p,
			[3]float64{0, bowDeck[1] + 0.14, bowDeck[2] - 0.15},
			[3]float64{0, mainTopY * 0.76, mainZ - 0.02},
			stayClew,
			0.45*billowScale, 0.06, 0,
		)
	} else {
		// Furled boom covers on main and mizzen booms.
		p.sailTrim.addTubeSegment(
			[3]float64{0, mainBoomY + 0.13, mainZ - 0.18},
			[3]float64{mainBoomAft[0], mainBoomAft[1] + 0.12, mainBoomAft[2] + 0.12},
			0.12, 0.10, 8, true,
		)
		p.sailTrim.addTubeSegment(
			[3]float64{0, mizBoomY + 0.10, mizZ - 0.12},
			[3]float64{mizBoomAft[0], mizBoomAft[1] + 0.09, mizBoomAft[2] + 0.08},
			0.09, 0.075, 8, true,
		)
	}
}

func mslbtBuildCutter(p *mslbtParts, opts mslbtOptions, rng *mslbtRNG) {
	h := mslbtHullSpec{
		length:         9.4,
		beam:           3.15,
		draft:          1.45,
		canoeDepth:     1.26,
		bowRise:        0.44,
		sternRise:      0.24,
		transomRatio:   0.42,
		waterlineRatio: 0.44,
		cockpitT0:      0.08,
		cockpitT1:      0.30,
		cockpitDepth:   0.52,
	}

	helmAngle := rng.rangeF(-0.32, 0.32)
	billowScale := rng.rangeF(0.92, 1.08)

	mslbtAddHull(p, h)
	mslbtAddKeelAndRudder(p, h, "cutter")
	mslbtAddCockpitAndHelm(p, h, "cutter", helmAngle)
	mslbtAddCabin(p, h, "cutter")
	spritTip := mslbtAddDeckHardware(p, h, "cutter")

	// Varnished wooden Sitka spruce mast.
	mastT := 0.60
	mastZ := mslbtHullZ(h, mastT)
	deckY := mslbtHullSheerY(h, mastT) + 0.30
	mastTopY := 11.2
	mastBase := [3]float64{0, deckY, mastZ}
	mastTop := [3]float64{0, mastTopY, mastZ - 0.14}

	cChainL := mslbtHullPoint(h, mastT-0.02, 1.0, -1.0)
	cChainR := mslbtHullPoint(h, mastT-0.02, 1.0, 1.0)
	cChainL[0] *= 0.88
	cChainR[0] *= 0.88
	mslbtAddMastWithSpreaders(p, mastBase, mastTop, 0.115, 0.068, 1, 1.05, cChainL, cChainR)

	// Long wooden main boom overhanging the transom.
	boomY := deckY + 0.86
	boomLen := 4.75
	boomAft := [3]float64{0.20, boomY + 0.10, mastZ - boomLen}
	p.spar.addTubeSegment([3]float64{0, boomY, mastZ - 0.10}, boomAft, 0.074, 0.060, 8, true)

	// Angled wooden gaff spar with jaws at mast throat and peak hoisted high.
	gaffThroat := [3]float64{0, boomY + 4.35, mastZ - 0.12}
	gaffPeak := [3]float64{0.18, boomY + 6.95, mastZ - 3.65}
	p.spar.addTubeSegment(gaffThroat, gaffPeak, 0.058, 0.044, 8, true)
	// Peak halyard from masthead to gaff peak.
	p.rigging.addTubeSegment([3]float64{0, mastTopY - 0.35, mastZ - 0.16}, gaffPeak, 0.011, 0.011, 5, false)

	// Cutter twin headsail stays (outer jib stay to bowsprit tip, inner forestay to stemhead) & running backstays.
	bowDeck := mslbtHullPoint(h, 0.96, 1.0, 0)
	p.stainless.addTubeSegment(spritTip, [3]float64{0, mastTopY - 0.25, mastZ - 0.10}, 0.013, 0.013, 5, false)
	p.stainless.addTubeSegment(bowDeck, [3]float64{0, mastTopY * 0.80, mastZ - 0.08}, 0.012, 0.012, 5, false)
	p.stainless.addTubeSegment(mslbtHullPoint(h, 0.05, 1.0, -0.82), [3]float64{0, mastTopY * 0.78, mastZ - 0.18}, 0.011, 0.011, 5, false)
	p.stainless.addTubeSegment(mslbtHullPoint(h, 0.05, 1.0, 0.82), [3]float64{0, mastTopY * 0.78, mastZ - 0.18}, 0.011, 0.011, 5, false)

	if opts.Sails {
		// Rust-tanbark quadrilateral gaff-rigged mainsail.
		mslbtAddGaffSail(
			p,
			[3]float64{0, boomY + 0.08, mastZ - 0.14},
			[3]float64{0, gaffThroat[1] - 0.06, gaffThroat[2]},
			[3]float64{gaffPeak[0], gaffPeak[1] - 0.08, gaffPeak[2] + 0.08},
			[3]float64{boomAft[0], boomAft[1] + 0.08, boomAft[2] + 0.14},
			0.66*billowScale, 3,
		)
		// Outer jib on bowsprit.
		jibClew := [3]float64{0.76 * billowScale, deckY + 0.88, mastZ + 0.60}
		mslbtAddTriSail(
			p,
			[3]float64{0, spritTip[1] + 0.08, spritTip[2] - 0.08},
			[3]float64{0, mastTopY - 0.42, mastZ - 0.04},
			jibClew,
			0.56*billowScale, 0.06, 0,
		)
		p.rigging.addTubeSegment(jibClew, [3]float64{0.96, deckY - 0.06, mslbtHullZ(h, 0.24)}, 0.011, 0.011, 5, false)

		// Inner staysail.
		stayClew := [3]float64{0.52 * billowScale, deckY + 0.62, mastZ - 0.12}
		mslbtAddTriSail(
			p,
			[3]float64{0, bowDeck[1] + 0.12, bowDeck[2] - 0.10},
			[3]float64{0, mastTopY * 0.78, mastZ - 0.02},
			stayClew,
			0.42*billowScale, 0.05, 0,
		)
	} else {
		// Furled tanbark mainsail bundle lashed to boom.
		p.sailTrim.addTubeSegment(
			[3]float64{0, boomY + 0.12, mastZ - 0.16},
			[3]float64{boomAft[0], boomAft[1] + 0.11, boomAft[2] + 0.12},
			0.11, 0.095, 8, true,
		)
	}
}

// -----------------------------------------------------------------------------
// Normalization, Scaling & Scene Packaging
// -----------------------------------------------------------------------------

func mslbtBuild(opts mslbtOptions) (*scenemodel.Built, mslbtReport, error) {
	if !mslbtValidStyle(opts.Style) {
		return nil, mslbtReport{}, fmt.Errorf("gen mesh sailboat: unsupported style %q", opts.Style)
	}

	rng := mslbtNewRNG(opts.Seed)
	p := mslbtNewParts()

	switch opts.Style {
	case "sloop":
		mslbtBuildSloop(p, opts, rng)
	case "ketch":
		mslbtBuildKetch(p, opts, rng)
	case "cutter":
		mslbtBuildCutter(p, opts, rng)
	}

	specs := mslbtPaletteSpecs(opts.Style, opts.Lit)
	meshes := [12]*mslbtMesh{
		p.hull,
		p.waterline,
		p.teak,
		p.coachroof,
		p.portlight,
		p.spar,
		p.sail,
		p.sailTrim,
		p.stainless,
		p.rigging,
		p.navPort,
		p.navStarboard,
	}

	rawMin, rawMax := mslbtComputeBounds(meshes[:])
	cx := 0.5 * (rawMin[0] + rawMax[0])
	cz := 0.5 * (rawMin[2] + rawMax[2])
	minY := rawMin[1]

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}

	for _, sub := range meshes {
		for i := range sub.positions {
			v := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - minY) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
			if sx != 1.0 || sy != 1.0 || sz != 1.0 {
				n := sub.normals[i]
				nx := float64(n.X) / sx
				ny := float64(n.Y) / sy
				nz := float64(n.Z) / sz
				nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nLen > 1e-9 {
					sub.normals[i] = math3d.Vec3{
						X: float32(nx / nLen),
						Y: float32(ny / nLen),
						Z: float32(nz / nLen),
					}
				}
			}
		}
	}

	var parts []scenemodel.Part
	var matNames []string
	for i, sub := range meshes {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := specs[i]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        spec.name,
			DoubleSided: spec.name == "coachroof" || spec.name == "sail_cloth", // seen from both sides
			BaseColor: math3d.Vec4{
				X: spec.color[0],
				Y: spec.color[1],
				Z: spec.color[2],
				W: 1,
			},
			Emissive: math3d.Vec3{
				X: spec.emissive[0],
				Y: spec.emissive[1],
				Z: spec.emissive[2],
			},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sailboat")
	if err := root.AddChild(node); err != nil {
		return nil, mslbtReport{}, fmt.Errorf("gen mesh sailboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sailboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sailboat",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
	}
	bMin, bMax := mslbtComputeBounds(meshes[:])
	bMin = mslbtCleanVec3(bMin)
	bMax = mslbtCleanVec3(bMax)

	rep := mslbtReport{
		Style:     opts.Style,
		Width:     mslbtRound5(bMax[0] - bMin[0]),
		Depth:     mslbtRound5(bMax[2] - bMin[2]),
		Height:    mslbtRound5(bMax[1] - bMin[1]),
		Sails:     opts.Sails,
		Lit:       opts.Lit,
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

func mslbtComputeBounds(meshes []*mslbtMesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	any := false
	for _, sub := range meshes {
		for _, v := range sub.positions {
			any = true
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
	if !any {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mslbtRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mslbtCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mslbtRound5(v[0]), mslbtRound5(v[1]), mslbtRound5(v[2])}
}

func mslbtWriteGLB(outPath string, opts mslbtOptions) (mslbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mslbtReport{}, errors.New("gen mesh sailboat: output path is required")
	}

	built, rep, err := mslbtBuild(opts)
	if err != nil {
		return mslbtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mslbtReport{}, fmt.Errorf("gen mesh sailboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mslbtReport{}, fmt.Errorf("gen mesh sailboat: mkdir: %w", err)
	}
	if err := mslbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mslbtReport{}, fmt.Errorf("gen mesh sailboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mslbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsailboat-*.tmp")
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
