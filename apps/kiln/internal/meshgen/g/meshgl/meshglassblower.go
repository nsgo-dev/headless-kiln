package meshgl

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

const (
	mgblwStyleStudio   = "studio"
	mgblwStyleVenetian = "venetian"
	mgblwStyleBench    = "bench"

	mgblwDefaultStyle = mgblwStyleStudio
	mgblwDefaultPipes = 3
	mgblwDefaultSeed  = int64(1)

	mgblwMinDim   = 0.4
	mgblwMaxDim   = 12.0
	mgblwMinPipes = 0
	mgblwMaxPipes = 8
	mgblwCylSegs  = 16
)

var MeshglassblowerCommand = &clikit.Command{
	Name:    "meshglassblower",
	Summary: "Generate procedural artisan glassblowing glory-hole furnace, marver bench, and blowpipe rack GLBs (studio, venetian, bench)",
	Define:  mgblwDefine,
}

type mgblwOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Pipes  int
	Seed   int64
}

type mgblwReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Pipes     int        `json:"pipes"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgblwResult struct {
	clikit.Result
	mgblwReport
}

func mgblwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		pipes   int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgblwDefaultStyle, "glassblowing station `style`: studio, venetian, or bench")
	fs.Float64Var(&width, "width", 0, "target footprint `width` in meters (0 uses style default; otherwise 0.4..12.0)")
	fs.Float64Var(&depth, "depth", 0, "target footprint `depth` in meters (0 uses style default; otherwise 0.4..12.0)")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 uses style default; otherwise 0.4..12.0)")
	fs.BoolVar(&lit, "lit", true, "enable glowing molten furnace chamber and hot glass gathers")
	fs.IntVar(&pipes, "pipes", mgblwDefaultPipes, "number of steel blowpipes on rack/rest `count` (0..8)")
	fs.Int64Var(&seed, "seed", mgblwDefaultSeed, "deterministic PRNG `seed` for subtle vessel and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh glassblower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh glassblower needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mgblwValidStyle(style) {
			return clikit.Usagef("-style must be studio, venetian, or bench, got %q", style)
		}

		if err := mgblwValidateDim("width", width); err != nil {
			return err
		}
		if err := mgblwValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mgblwValidateDim("height", height); err != nil {
			return err
		}

		if pipes < mgblwMinPipes || pipes > mgblwMaxPipes {
			return clikit.Usagef("-pipes must be between %d and %d, got %d", mgblwMinPipes, mgblwMaxPipes, pipes)
		}

		opts := mgblwOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Pipes:  pipes,
			Seed:   seed,
		}

		rep, err := mgblwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgblwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshglassblower"},
			mgblwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, pipes=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Pipes, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgblwValidStyle(s string) bool {
	switch s {
	case mgblwStyleStudio, mgblwStyleVenetian, mgblwStyleBench:
		return true
	default:
		return false
	}
}

func mgblwValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v != 0 && (v < mgblwMinDim || v > mgblwMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%.1f, %.1f], got %v", name, mgblwMinDim, mgblwMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mgblwRNG struct {
	state uint64
}

func mgblwNewRNG(seed int64) *mgblwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgblwRNG{state: s}
}

func (r *mgblwRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgblwRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgblwRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// PBR Material Palette
// -----------------------------------------------------------------------------

type mgblwMatSpec struct {
	color     [3]float32
	alpha     float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mgblwPalette struct {
	brick       mgblwMatSpec
	furnaceIron mgblwMatSpec
	marverSteel mgblwMatSpec
	hardwood    mgblwMatSpec
	moltenCore  mgblwMatSpec
	moltenGlow  mgblwMatSpec
	glassCobalt mgblwMatSpec
	glassAmber  mgblwMatSpec
	brass       mgblwMatSpec
}

func mgblwMakePalette(style string, lit bool) mgblwPalette {
	p := mgblwPalette{
		brick: mgblwMatSpec{
			color: [3]float32{0.58, 0.29, 0.19}, alpha: 1.0, roughness: 0.86, metallic: 0.0,
		},
		furnaceIron: mgblwMatSpec{
			color: [3]float32{0.19, 0.20, 0.22}, alpha: 1.0, roughness: 0.48, metallic: 0.82,
		},
		marverSteel: mgblwMatSpec{
			color: [3]float32{0.82, 0.85, 0.88}, alpha: 1.0, roughness: 0.16, metallic: 0.96,
		},
		hardwood: mgblwMatSpec{
			color: [3]float32{0.46, 0.29, 0.17}, alpha: 1.0, roughness: 0.64, metallic: 0.0,
		},
		glassCobalt: mgblwMatSpec{
			color: [3]float32{0.12, 0.36, 0.86}, alpha: 0.56, roughness: 0.08, metallic: 0.05,
		},
		glassAmber: mgblwMatSpec{
			color: [3]float32{0.88, 0.52, 0.12}, alpha: 0.54, roughness: 0.08, metallic: 0.05,
		},
		brass: mgblwMatSpec{
			color: [3]float32{0.76, 0.58, 0.26}, alpha: 1.0, roughness: 0.28, metallic: 0.90,
		},
	}

	if style == mgblwStyleVenetian {
		// Venetian Murano palette: warmer terracotta brick, emerald secondary glass, dark walnut timber.
		p.brick.color = [3]float32{0.64, 0.31, 0.20}
		p.hardwood.color = [3]float32{0.38, 0.23, 0.13}
		p.glassAmber.color = [3]float32{0.14, 0.68, 0.44}
	}

	if lit {
		p.moltenCore = mgblwMatSpec{
			color:     [3]float32{1.00, 0.68, 0.22},
			alpha:     1.0,
			emissive:  [3]float32{3.40, 1.55, 0.24},
			roughness: 0.14,
			metallic:  0.0,
		}
		p.moltenGlow = mgblwMatSpec{
			color:     [3]float32{0.98, 0.34, 0.06},
			alpha:     1.0,
			emissive:  [3]float32{1.90, 0.46, 0.05},
			roughness: 0.24,
			metallic:  0.0,
		}
	} else {
		p.moltenCore = mgblwMatSpec{
			color:     [3]float32{0.18, 0.16, 0.15},
			alpha:     1.0,
			roughness: 0.78,
			metallic:  0.06,
		}
		p.moltenGlow = mgblwMatSpec{
			color:     [3]float32{0.26, 0.20, 0.17},
			alpha:     1.0,
			roughness: 0.84,
			metallic:  0.0,
		}
	}
	return p
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder
// -----------------------------------------------------------------------------

type mgblwMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgblwParts struct {
	brick       *mgblwMesh
	furnaceIron *mgblwMesh
	marverSteel *mgblwMesh
	hardwood    *mgblwMesh
	moltenCore  *mgblwMesh
	moltenGlow  *mgblwMesh
	glassCobalt *mgblwMesh
	glassAmber  *mgblwMesh
	brass       *mgblwMesh
}

func mgblwNewParts() *mgblwParts {
	return &mgblwParts{
		brick:       &mgblwMesh{},
		furnaceIron: &mgblwMesh{},
		marverSteel: &mgblwMesh{},
		hardwood:    &mgblwMesh{},
		moltenCore:  &mgblwMesh{},
		moltenGlow:  &mgblwMesh{},
		glassCobalt: &mgblwMesh{},
		glassAmber:  &mgblwMesh{},
		brass:       &mgblwMesh{},
	}
}

func (m *mgblwMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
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

func (m *mgblwMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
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

func (m *mgblwMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	uv00 := [2]float64{0, 0}
	uv10 := [2]float64{1, 0}
	uv11 := [2]float64{1, 1}
	uv01 := [2]float64{0, 1}

	// +X
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, uv00, uv10, uv11, uv01)
	// -X
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// +Y
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// -Y
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, uv00, uv10, uv11, uv01)
	// +Z
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, uv00, uv10, uv11, uv01)
	// -Z
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, uv00, uv10, uv11, uv01)
}

func mgblwRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func (m *mgblwMesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		r := mgblwRotEuler([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}
	uv00 := [2]float64{0, 0}
	uv10 := [2]float64{1, 0}
	uv11 := [2]float64{1, 1}
	uv01 := [2]float64{0, 1}

	// +X
	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), uv00, uv10, uv11, uv01)
	// -X
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), uv00, uv10, uv11, uv01)
	// +Y
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), uv00, uv10, uv11, uv01)
	// -Y
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), uv00, uv10, uv11, uv01)
	// +Z
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), uv00, uv10, uv11, uv01)
	// -Z
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), uv00, uv10, uv11, uv01)
}

func (m *mgblwMesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-8 || (r0 <= 0 && r1 <= 0) {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, axis) such that u x v = axis.
	ref := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	// u = normalize(ref x axis)
	ux := ref[1]*az - ref[2]*ay
	uy := ref[2]*ax - ref[0]*az
	uz := ref[0]*ay - ref[1]*ax
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen
	// v = axis x u
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ringPt := func(center [3]float64, rad, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			center[0] + rad*(c*ux+s*vx),
			center[1] + rad*(c*uy+s*vy),
			center[2] + rad*(c*uz+s*vz),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		b0 := ringPt(p0, r0, a0)
		b1 := ringPt(p0, r0, a1)
		t1 := ringPt(p1, r1, a1)
		t0 := ringPt(p1, r1, a0)

		// With u x v = axis, moving along +a is tangent (-sin*u + cos*v),
		// moving from p0 to p1 is +axis. (-sin*u + cos*v) x axis = +cos*u + sin*v (outward).
		if r0 > 1e-8 && r1 > 1e-8 {
			m.addQuad(b0, b1, t1, t0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		} else if r0 > 1e-8 {
			m.addTri(b0, b1, p1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{0.5 * (u0 + u1), 1})
		} else if r1 > 1e-8 {
			m.addTri(p0, t1, t0, [2]float64{0.5 * (u0 + u1), 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		}

		if cap0 && r0 > 1e-8 {
			m.addTri(p0, b1, b0, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
		if cap1 && r1 > 1e-8 {
			m.addTri(p1, t0, t1, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
}

func (m *mgblwMesh) addCylinderY(cx, y0, y1, cz, rBottom, rTop float64, segs int, capBottom, capTop bool) {
	m.addCylinderAxis([3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, rBottom, rTop, segs, capBottom, capTop)
}

func (m *mgblwMesh) addSphere(cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || segsU < 3 || segsV < 2 {
		return
	}
	pt := func(theta, phi float64) [3]float64 {
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		return [3]float64{
			cx + rx*ct*cp,
			cy + ry*st,
			cz - rz*ct*sp,
		}
	}
	for iv := 0; iv < segsV; iv++ {
		t0 := -math.Pi*0.5 + math.Pi*float64(iv)/float64(segsV)
		t1 := -math.Pi*0.5 + math.Pi*float64(iv+1)/float64(segsV)
		v0 := float64(iv) / float64(segsV)
		v1 := float64(iv+1) / float64(segsV)
		for iu := 0; iu < segsU; iu++ {
			p0 := 2 * math.Pi * float64(iu) / float64(segsU)
			p1 := 2 * math.Pi * float64(iu+1) / float64(segsU)
			u0 := float64(iu) / float64(segsU)
			u1 := float64(iu+1) / float64(segsU)

			a := pt(t0, p0)
			b := pt(t0, p1)
			c := pt(t1, p1)
			d := pt(t1, p0)
			if iv == 0 {
				m.addTri(a, c, d, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if iv == segsV-1 {
				m.addTri(a, b, c, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			} else {
				m.addQuad(a, b, c, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// addLatheY builds a surface of revolution around the Y axis from a profile of (radius, yOffset) pairs ordered bottom to top.
func (m *mgblwMesh) addLatheY(cx, yBase, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for i := 0; i < len(profile)-1; i++ {
		r0, y0 := profile[i][0], yBase+profile[i][1]
		r1, y1 := profile[i+1][0], yBase+profile[i+1][1]
		v0 := float64(i) / float64(len(profile)-1)
		v1 := float64(i+1) / float64(len(profile)-1)
		for s := 0; s < segs; s++ {
			a0 := 2 * math.Pi * float64(s) / float64(segs)
			a1 := 2 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00 := [3]float64{cx + r0*math.Cos(a0), y0, cz - r0*math.Sin(a0)}
			p01 := [3]float64{cx + r0*math.Cos(a1), y0, cz - r0*math.Sin(a1)}
			p11 := [3]float64{cx + r1*math.Cos(a1), y1, cz - r1*math.Sin(a1)}
			p10 := [3]float64{cx + r1*math.Cos(a0), y1, cz - r1*math.Sin(a0)}

			if r0 <= 1e-8 && r1 > 1e-8 {
				m.addTri(p00, p11, p10, [2]float64{0.5 * (u0 + u1), v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if r1 <= 1e-8 && r0 > 1e-8 {
				m.addTri(p00, p01, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{0.5 * (u0 + u1), v1})
			} else if r0 > 1e-8 && r1 > 1e-8 {
				m.addQuad(p00, p01, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// addArchFrameZ builds a semicircular arch surround facing +Z, centered at (cx, ySpring, cz).
func (m *mgblwMesh) addArchFrameZ(cx, ySpring, cz, innerR, outerR, depth float64, segs int) {
	if segs < 4 || outerR <= innerR || depth <= 0 {
		return
	}
	z0 := cz - depth*0.5
	z1 := cz + depth*0.5
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0F := [3]float64{cx + innerR*c0, ySpring + innerR*s0, z1}
		in1F := [3]float64{cx + innerR*c1, ySpring + innerR*s1, z1}
		out0F := [3]float64{cx + outerR*c0, ySpring + outerR*s0, z1}
		out1F := [3]float64{cx + outerR*c1, ySpring + outerR*s1, z1}

		in0B := [3]float64{cx + innerR*c0, ySpring + innerR*s0, z0}
		in1B := [3]float64{cx + innerR*c1, ySpring + innerR*s1, z0}
		out0B := [3]float64{cx + outerR*c0, ySpring + outerR*s0, z0}
		out1B := [3]float64{cx + outerR*c1, ySpring + outerR*s1, z0}

		// Front face (+Z)
		m.addQuad(in0F, out0F, out1F, in1F, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Back face (-Z)
		m.addQuad(out0B, in0B, in1B, out1B, [2]float64{u0, 1}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
		// Outer rim
		m.addQuad(out0F, out0B, out1B, out1F, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Inner intrados
		m.addQuad(in0B, in0F, in1F, in1B, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
}

// -----------------------------------------------------------------------------
// Shared Prop Sub-Assemblies
// -----------------------------------------------------------------------------

// mgblwAddBlowpipe adds a steel glassblowing pipe from pMouth to pTip, optionally with a molten glass gather orb at pTip.
func mgblwAddBlowpipe(p *mgblwParts, pMouth, pTip [3]float64, withGather bool) {
	dx, dy, dz := pTip[0]-pMouth[0], pTip[1]-pMouth[1], pTip[2]-pMouth[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 0.05 {
		return
	}
	lerp := func(t float64) [3]float64 {
		return [3]float64{pMouth[0] + dx*t, pMouth[1] + dy*t, pMouth[2] + dz*t}
	}

	// Main polished steel blowpipe shaft.
	p.marverSteel.addCylinderAxis(pMouth, pTip, 0.011, 0.015, 10, true, true)
	// Brass mouthpiece ferrule.
	p.brass.addCylinderAxis(pMouth, lerp(0.06), 0.014, 0.014, 10, true, true)
	// Insulated hardwood grip sleeve near mouthpiece.
	p.hardwood.addCylinderAxis(lerp(0.10), lerp(0.28), 0.018, 0.018, 10, true, true)
	// Heat-darkened steel moil collar near tip.
	p.furnaceIron.addCylinderAxis(lerp(0.86), pTip, 0.016, 0.019, 10, true, true)

	if withGather {
		// Molten glass gather orb at the blowpipe tip.
		dir := [3]float64{dx / length, dy / length, dz / length}
		orbCenter := [3]float64{
			pTip[0] + dir[0]*0.048,
			pTip[1] + dir[1]*0.048,
			pTip[2] + dir[2]*0.048,
		}
		p.moltenCore.addSphere(orbCenter[0], orbCenter[1], orbCenter[2], 0.052, 0.048, 0.052, 12, 8)
		// Slightly cooler cherry-orange collar where glass meets iron pipe.
		collarCenter := [3]float64{
			pTip[0] + dir[0]*0.012,
			pTip[1] + dir[1]*0.012,
			pTip[2] + dir[2]*0.012,
		}
		p.moltenGlow.addSphere(collarCenter[0], collarCenter[1], collarCenter[2], 0.032, 0.030, 0.032, 10, 6)
	}
}

// mgblwAddVase adds a translucent blown glass vase via surface of revolution.
func mgblwAddVase(m *mgblwMesh, cx, yBase, cz, scale float64, variant int) {
	var prof [][2]float64
	switch variant % 3 {
	case 0: // Tall bulbous amphora vase
		prof = [][2]float64{
			{0.000, 0.000},
			{0.055, 0.000},
			{0.048, 0.025},
			{0.088, 0.110},
			{0.092, 0.175},
			{0.052, 0.245},
			{0.038, 0.295},
			{0.054, 0.340},
			{0.046, 0.345},
		}
	case 1: // Wide-bellied decanter
		prof = [][2]float64{
			{0.000, 0.000},
			{0.072, 0.000},
			{0.098, 0.060},
			{0.095, 0.125},
			{0.045, 0.185},
			{0.028, 0.255},
			{0.042, 0.285},
			{0.034, 0.290},
		}
	default: // Flared Venetian chalice / goblet
		prof = [][2]float64{
			{0.000, 0.000},
			{0.058, 0.000},
			{0.018, 0.022},
			{0.014, 0.095},
			{0.030, 0.115},
			{0.068, 0.170},
			{0.074, 0.235},
			{0.066, 0.240},
		}
	}
	scaled := make([][2]float64, len(prof))
	for i, pt := range prof {
		scaled[i] = [2]float64{pt[0] * scale, pt[1] * scale}
	}
	m.addLatheY(cx, yBase, cz, scaled, 14)
}

// mgblwAddWaterBucket adds a coopered hardwood water bucket with brass hoops and iron bail handle.
func mgblwAddWaterBucket(p *mgblwParts, cx, yBase, cz float64) {
	prof := [][2]float64{
		{0.000, 0.000},
		{0.135, 0.000},
		{0.165, 0.320},
		{0.150, 0.320},
		{0.128, 0.030},
		{0.000, 0.030},
	}
	p.hardwood.addLatheY(cx, yBase, cz, prof, 14)
	// Twin brass hoops.
	p.brass.addCylinderY(cx, yBase+0.065, yBase+0.090, cz, 0.144, 0.146, 14, false, false)
	p.brass.addCylinderY(cx, yBase+0.235, yBase+0.260, cz, 0.160, 0.162, 14, false, false)
	// Water surface inside (uses translucent cobalt glass material for glossy dark water).
	p.glassCobalt.addCylinderY(cx, yBase+0.245, yBase+0.255, cz, 0.142, 0.142, 12, false, true)
	// Wooden shaping block resting across the rim.
	p.hardwood.addRotBox(cx+0.02, yBase+0.345, cz, 0.22, 0.045, 0.11, 0, 0.25, 0)
}

// mgblwAddHandTools adds glassblower jacks, shears, and calipers resting on a flat surface at yTop.
func mgblwAddHandTools(p *mgblwParts, cx, yTop, cz, yaw float64) {
	// Steel jacks (twin tapered blades meeting at a U-spring).
	p.marverSteel.addRotBox(cx-0.06, yTop+0.012, cz-0.02, 0.30, 0.012, 0.016, 0, yaw+0.08, 0)
	p.marverSteel.addRotBox(cx-0.06, yTop+0.012, cz+0.03, 0.30, 0.012, 0.016, 0, yaw-0.08, 0)
	p.furnaceIron.addRotBox(cx-0.21, yTop+0.014, cz+0.005, 0.045, 0.016, 0.065, 0, yaw, 0)

	// Diamond shears beside the jacks.
	p.marverSteel.addRotBox(cx+0.08, yTop+0.010, cz+0.11, 0.24, 0.009, 0.018, 0, yaw+0.18, 0)
	p.marverSteel.addRotBox(cx+0.08, yTop+0.014, cz+0.11, 0.24, 0.009, 0.018, 0, yaw-0.18, 0)
	p.brass.addCylinderY(cx+0.06, yTop+0.004, yTop+0.022, cz+0.11, 0.008, 0.008, 8, true, true)

	// Brass measuring calipers.
	p.brass.addRotBox(cx+0.10, yTop+0.009, cz-0.11, 0.18, 0.008, 0.014, 0, yaw+0.32, 0)
	p.brass.addRotBox(cx+0.10, yTop+0.012, cz-0.11, 0.18, 0.008, 0.014, 0, yaw-0.28, 0)
}

// -----------------------------------------------------------------------------
// Style 1: Modern Studio Hot-Shop Station
// -----------------------------------------------------------------------------

func mgblwBuildStudio(p *mgblwParts, opts mgblwOptions, rng *mgblwRNG) {
	// 1. Horizontal cylindrical glory-hole furnace (left-center, mouth facing +Z).
	fx, fz := -0.68, -0.18
	drumY := 1.12
	drumR := 0.44
	drumLen := 1.06

	// Welded steel frame stand with 4 legs and footplates grounded at y = 0.
	legX := 0.36
	legZ := 0.42
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := fx + sx*legX
			lz := fz + sz*legZ
			p.furnaceIron.addBox(lx, 0.015, lz, 0.10, 0.03, 0.10)
			p.furnaceIron.addBox(lx, 0.40, lz, 0.055, 0.78, 0.055)
		}
	}
	// Frame horizontal stretchers and cradle saddles.
	p.furnaceIron.addBox(fx, 0.24, fz-legZ, legX*2+0.05, 0.045, 0.045)
	p.furnaceIron.addBox(fx, 0.24, fz+legZ, legX*2+0.05, 0.045, 0.045)
	p.furnaceIron.addBox(fx-legX, 0.24, fz, 0.045, 0.045, legZ*2)
	p.furnaceIron.addBox(fx+legX, 0.24, fz, 0.045, 0.045, legZ*2)
	p.furnaceIron.addBox(fx, 0.74, fz-0.34, 0.80, 0.10, 0.08)
	p.furnaceIron.addBox(fx, 0.74, fz+0.34, 0.80, 0.10, 0.08)

	// Main steel-clad cylindrical glory-hole drum along Z.
	zBack := fz - drumLen*0.5
	zFront := fz + drumLen*0.5
	p.furnaceIron.addCylinderAxis([3]float64{fx, drumY, zBack}, [3]float64{fx, drumY, zFront}, drumR, drumR, mgblwCylSegs, true, false)
	// Reinforced steel end-flanges & central stiffening band.
	p.furnaceIron.addCylinderAxis([3]float64{fx, drumY, zBack - 0.03}, [3]float64{fx, drumY, zBack + 0.04}, drumR+0.035, drumR+0.035, mgblwCylSegs, true, true)
	p.furnaceIron.addCylinderAxis([3]float64{fx, drumY, fz - 0.03}, [3]float64{fx, drumY, fz + 0.03}, drumR+0.025, drumR+0.025, mgblwCylSegs, true, true)
	p.furnaceIron.addCylinderAxis([3]float64{fx, drumY, zFront - 0.04}, [3]float64{fx, drumY, zFront + 0.02}, drumR+0.035, drumR+0.035, mgblwCylSegs, true, true)

	// Refractory brick front face collar & recessed glowing chamber.
	p.brick.addCylinderAxis([3]float64{fx, drumY, zFront + 0.01}, [3]float64{fx, drumY, zFront + 0.09}, drumR-0.02, drumR-0.04, mgblwCylSegs, true, true)
	// Glowing glory-hole mouth ring & deep incandescent interior core.
	p.moltenGlow.addCylinderAxis([3]float64{fx, drumY, zFront + 0.075}, [3]float64{fx, drumY, zFront + 0.105}, 0.25, 0.24, mgblwCylSegs, true, true)
	p.moltenCore.addCylinderAxis([3]float64{fx, drumY, zFront + 0.095}, [3]float64{fx, drumY, zFront + 0.112}, 0.185, 0.185, mgblwCylSegs, true, true)

	// Clamshell insulated doors hinged open on either side of the front mouth.
	p.furnaceIron.addRotBox(fx-0.44, drumY, zFront+0.18, 0.05, 0.56, 0.34, 0, -0.55, 0)
	p.furnaceIron.addRotBox(fx+0.44, drumY, zFront+0.18, 0.05, 0.56, 0.34, 0, 0.55, 0)
	p.brick.addRotBox(fx-0.41, drumY, zFront+0.18, 0.035, 0.50, 0.28, 0, -0.55, 0)
	p.brick.addRotBox(fx+0.41, drumY, zFront+0.18, 0.035, 0.50, 0.28, 0, 0.55, 0)

	// Side gas burner manifold, brass valve wheel, and gauge on -X side of drum.
	p.furnaceIron.addCylinderAxis([3]float64{fx - drumR - 0.16, 0.02, fz - 0.12}, [3]float64{fx - drumR - 0.16, drumY, fz - 0.12}, 0.032, 0.032, 10, true, true)
	p.furnaceIron.addCylinderAxis([3]float64{fx - drumR - 0.16, drumY, fz - 0.12}, [3]float64{fx - drumR + 0.02, drumY, fz - 0.12}, 0.038, 0.048, 10, true, true)
	p.brass.addCylinderAxis([3]float64{fx - drumR - 0.21, drumY - 0.22, fz - 0.12}, [3]float64{fx - drumR - 0.15, drumY - 0.22, fz - 0.12}, 0.055, 0.055, 12, true, true)
	p.brass.addCylinderY(fx-drumR-0.16, drumY+0.04, drumY+0.11, fz-0.12, 0.035, 0.035, 10, true, true)

	// 2. Overhead exhaust chimney hood supported by twin rear steel stanchions.
	for _, sx := range []float64{-0.42, 0.42} {
		p.furnaceIron.addBox(fx+sx, 1.15, zBack-0.06, 0.05, 1.66, 0.05)
		p.furnaceIron.addBox(fx+sx, 1.96, fz+0.14, 0.045, 0.045, 0.96)
	}
	// Flared hood canopy above furnace mouth.
	hoodY0 := 1.82
	hoodY1 := 2.16
	p.furnaceIron.addCylinderY(fx, hoodY0, hoodY1, fz+0.26, 0.56, 0.22, 4, false, true)
	// Vertical exhaust flue stack with brass damper handle.
	p.furnaceIron.addCylinderY(fx, hoodY1-0.02, 2.55, fz+0.26, 0.16, 0.16, 14, false, true)
	p.brass.addCylinderAxis([3]float64{fx + 0.14, 2.32, fz + 0.26}, [3]float64{fx + 0.28, 2.32, fz + 0.26}, 0.012, 0.012, 8, true, true)

	// 3. Adjustable blowpipe yoke rest standing in front of glory-hole mouth.
	yokeZ := zFront + 0.48
	p.furnaceIron.addCylinderY(fx, 0.0, 0.035, yokeZ, 0.18, 0.16, 12, true, true)
	p.furnaceIron.addCylinderY(fx, 0.035, 0.98, yokeZ, 0.026, 0.022, 10, true, true)
	p.brass.addCylinderY(fx, 0.62, 0.67, yokeZ, 0.036, 0.036, 10, true, true)
	// Horizontal roller crossbar & twin V-yoke arms.
	p.marverSteel.addCylinderAxis([3]float64{fx - 0.22, 0.99, yokeZ}, [3]float64{fx + 0.22, 0.99, yokeZ}, 0.016, 0.016, 10, true, true)
	p.furnaceIron.addBox(fx-0.22, 1.02, yokeZ, 0.025, 0.08, 0.03)
	p.furnaceIron.addBox(fx+0.22, 1.02, yokeZ, 0.025, 0.08, 0.03)

	// 4. Polished steel marvering table (right-center).
	mx, mz := 0.56, -0.05
	mW, mD, mH := 0.92, 0.64, 0.86
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := mx + sx*(mW*0.5-0.05)
			lz := mz + sz*(mD*0.5-0.05)
			p.furnaceIron.addBox(lx, 0.012, lz, 0.075, 0.024, 0.075)
			p.furnaceIron.addBox(lx, (mH-0.045)*0.5, lz, 0.045, mH-0.045, 0.045)
		}
	}
	// Lower hardwood tool shelf.
	p.hardwood.addBox(mx, 0.26, mz, mW-0.08, 0.035, mD-0.08)
	// Thick mirror-polished steel marvering slab.
	p.marverSteel.addBox(mx, mH-0.022, mz, mW, 0.044, mD)

	// Tools & cooling blown glass vessels on the marver table.
	mgblwAddHandTools(p, mx-0.14, mH, mz+0.02, rng.rangeF(-0.12, 0.12))
	// Refractory annealer pad & translucent vessels on right edge of marver.
	p.brick.addBox(mx+0.28, mH+0.016, mz-0.08, 0.28, 0.032, 0.34)
	mgblwAddVase(p.glassCobalt, mx+0.26, mH+0.032, mz-0.14, 0.95+rng.rangeF(-0.06, 0.06), 0)
	mgblwAddVase(p.glassAmber, mx+0.31, mH+0.032, mz+0.02, 0.85+rng.rangeF(-0.06, 0.06), 1)
	// Water bucket tucked beside the marver table.
	mgblwAddWaterBucket(p, mx-0.24, 0.0, mz+0.52)

	// 5. Blowpipe cooling rack (far right) & blowpipes.
	rx, rz := 1.32, -0.10
	p.hardwood.addBox(rx, 0.02, rz, 0.34, 0.04, 0.72)
	p.furnaceIron.addBox(rx-0.12, 0.56, rz-0.28, 0.04, 1.08, 0.04)
	p.furnaceIron.addBox(rx-0.12, 0.56, rz+0.28, 0.04, 1.08, 0.04)
	p.furnaceIron.addBox(rx-0.12, 1.08, rz, 0.045, 0.045, 0.64)
	p.furnaceIron.addBox(rx+0.10, 0.06, rz, 0.06, 0.06, 0.66)

	// Place blowpipes: first pipe rests on the glory-hole yoke with a glowing gather; remaining pipes on the cooling rack.
	if opts.Pipes >= 1 {
		mgblwAddBlowpipe(p,
			[3]float64{fx + 0.04, 1.01, yokeZ + 0.42},
			[3]float64{fx - 0.02, drumY - 0.04, zFront + 0.08},
			true,
		)
	}
	rackPipes := opts.Pipes - 1
	for i := 0; i < rackPipes; i++ {
		frac := 0.5
		if rackPipes > 1 {
			frac = float64(i) / float64(rackPipes-1)
		}
		pz := rz - 0.24 + frac*0.48
		jit := rng.rangeF(-0.015, 0.015)
		mgblwAddBlowpipe(p,
			[3]float64{rx + 0.11 + jit, 0.06, pz},
			[3]float64{rx - 0.14 + jit, 1.38 + rng.rangeF(-0.04, 0.04), pz},
			i == 0,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Venetian Murano Brick-Domed Crucible Furnace & Gaffer Station
// -----------------------------------------------------------------------------

func mgblwBuildVenetian(p *mgblwParts, opts mgblwOptions, rng *mgblwRNG) {
	// 1. Murano brick-domed crucible furnace (left-center).
	fx, fz := -0.72, -0.10

	// Heavy circular/octagonal refractory brick plinth base grounded at y = 0.
	p.brick.addCylinderY(fx, 0.0, 0.58, fz, 0.74, 0.72, 16, true, true)
	// Ash-pit arch recess at base front.
	p.furnaceIron.addBox(fx, 0.20, fz+0.68, 0.34, 0.34, 0.10)
	p.moltenGlow.addBox(fx, 0.14, fz+0.71, 0.24, 0.16, 0.04)

	// Main beehive refractory brick kiln dome & chimney cupola via lathe.
	domeProf := [][2]float64{
		{0.70, 0.56},
		{0.68, 1.18},
		{0.62, 1.46},
		{0.48, 1.72},
		{0.30, 1.92},
		{0.21, 2.08},
		{0.19, 2.36},
		{0.24, 2.42},
		{0.16, 2.46},
		{0.00, 2.46},
	}
	p.brick.addLatheY(fx, 0.0, fz, domeProf, 18)

	// Three forged-iron tension bands with brass turnbuckle lugs around the furnace body.
	for _, by := range []float64{0.68, 1.02, 1.32} {
		rad := 0.705
		if by > 1.2 {
			rad = 0.665
		}
		p.furnaceIron.addCylinderY(fx, by, by+0.045, fz, rad, rad, 18, false, false)
		p.brass.addBox(fx-rad-0.02, by+0.022, fz, 0.05, 0.06, 0.08)
	}

	// Primary arched gathering port facing +Z.
	portY := 0.96
	p.brick.addArchFrameZ(fx, portY, fz+0.66, 0.19, 0.30, 0.22, 12)
	// Projecting brick work sill ("marver ledge") under gathering port.
	p.brick.addBox(fx, portY-0.05, fz+0.78, 0.64, 0.10, 0.28)
	// Recessed incandescent crucible glow inside the arch.
	p.moltenGlow.addBox(fx, portY+0.07, fz+0.62, 0.36, 0.24, 0.06)
	p.moltenCore.addCylinderAxis([3]float64{fx, portY + 0.06, fz + 0.63}, [3]float64{fx, portY + 0.06, fz + 0.67}, 0.15, 0.15, 12, true, true)
	// Iron crucible lip peeking inside.
	p.furnaceIron.addBox(fx, portY-0.01, fz+0.68, 0.30, 0.03, 0.08)

	// Secondary side gathering port facing +X toward the gaffer's bench.
	p.brick.addBox(fx+0.72, portY-0.05, fz, 0.24, 0.10, 0.54)
	p.brick.addBox(fx+0.68, portY+0.14, fz-0.20, 0.18, 0.32, 0.10)
	p.brick.addBox(fx+0.68, portY+0.14, fz+0.20, 0.18, 0.32, 0.10)
	p.brick.addBox(fx+0.68, portY+0.30, fz, 0.18, 0.09, 0.50)
	p.moltenGlow.addBox(fx+0.65, portY+0.12, fz, 0.05, 0.24, 0.30)
	p.moltenCore.addBox(fx+0.67, portY+0.10, fz, 0.04, 0.16, 0.20)

	// 2. Traditional Murano hardwood gaffer's bench (right-center).
	bx, bz := 0.72, 0.18
	mgblwAddGafferBenchCore(p, bx, bz, rng)

	// 3. Murano blown-glass display trestle shelf (back-right) with colorful vessels.
	sx, sz := 0.92, -0.68
	p.hardwood.addBox(sx-0.38, 0.44, sz, 0.06, 0.88, 0.36)
	p.hardwood.addBox(sx+0.38, 0.44, sz, 0.06, 0.88, 0.36)
	p.hardwood.addBox(sx, 0.88, sz, 0.92, 0.045, 0.42)
	p.hardwood.addBox(sx, 0.42, sz, 0.82, 0.035, 0.36)

	mgblwAddVase(p.glassCobalt, sx-0.26, 0.902, sz, 1.05+rng.rangeF(-0.05, 0.05), 0)
	mgblwAddVase(p.glassAmber, sx+0.02, 0.902, sz+0.02, 1.00+rng.rangeF(-0.05, 0.05), 2)
	mgblwAddVase(p.glassCobalt, sx+0.28, 0.902, sz-0.02, 0.92+rng.rangeF(-0.05, 0.05), 1)
	mgblwAddVase(p.glassAmber, sx-0.12, 0.438, sz, 0.82, 1)

	// 4. Iron blowpipes: first rests across the gaffer's bench arms with a glowing gather; rest in an iron pipe stand.
	if opts.Pipes >= 1 {
		mgblwAddBlowpipe(p,
			[3]float64{bx - 0.56, 0.81, bz + 0.30},
			[3]float64{bx + 0.48, 0.81, bz + 0.30},
			true,
		)
	}
	if opts.Pipes >= 2 {
		// Small iron blowpipe stand between furnace and shelf.
		px, pz := 0.16, -0.66
		p.furnaceIron.addCylinderY(px, 0.0, 0.03, pz, 0.18, 0.16, 12, true, true)
		p.furnaceIron.addCylinderY(px, 0.03, 0.86, pz, 0.024, 0.024, 10, true, true)
		p.furnaceIron.addCylinderY(px, 0.84, 0.88, pz, 0.16, 0.16, 12, false, false)

		standPipes := opts.Pipes - 1
		for i := 0; i < standPipes; i++ {
			ang := 2 * math.Pi * float64(i) / float64(standPipes)
			ox := math.Cos(ang) * 0.10
			oz := math.Sin(ang) * 0.10
			mgblwAddBlowpipe(p,
				[3]float64{px + ox*0.6, 0.04, pz + oz*0.6},
				[3]float64{px + ox*1.5, 1.48 + rng.rangeF(-0.05, 0.05), pz + oz*1.5},
				i == 0,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Gaffer's Shaping Workbench (Hero Bench + Side Marver + Bucket + Tools)
// -----------------------------------------------------------------------------

func mgblwAddGafferBenchCore(p *mgblwParts, bx, bz float64, rng *mgblwRNG) {
	// Four splayed oak legs grounded at y = 0.
	legOffsets := [4][2]float64{
		{-0.36, -0.26},
		{0.36, -0.26},
		{-0.36, 0.24},
		{0.36, 0.24},
	}
	for _, lo := range legOffsets {
		p.hardwood.addBox(bx+lo[0], 0.26, bz+lo[1], 0.065, 0.52, 0.065)
	}
	// Lower timber stretchers.
	p.hardwood.addBox(bx, 0.16, bz-0.26, 0.72, 0.045, 0.045)
	p.hardwood.addBox(bx, 0.16, bz+0.24, 0.72, 0.045, 0.045)
	p.hardwood.addBox(bx-0.36, 0.20, bz-0.01, 0.045, 0.045, 0.50)
	p.hardwood.addBox(bx+0.36, 0.20, bz-0.01, 0.045, 0.045, 0.50)

	// Angled solid timber gaffer's seat.
	p.hardwood.addRotBox(bx, 0.53, bz-0.02, 0.82, 0.055, 0.56, 0.04, 0, 0)
	// Slatted backrest posts & rail at -Z edge.
	p.hardwood.addRotBox(bx-0.34, 0.76, bz-0.28, 0.05, 0.48, 0.05, -0.10, 0, 0)
	p.hardwood.addRotBox(bx+0.34, 0.76, bz-0.28, 0.05, 0.48, 0.05, -0.10, 0, 0)
	p.hardwood.addRotBox(bx, 0.90, bz-0.30, 0.76, 0.12, 0.04, -0.10, 0, 0)

	// Twin parallel steel pipe-rolling arm rails extending forward (+Z) on forged iron stanchions.
	for _, sx := range []float64{-0.39, 0.39} {
		// Rear & front vertical iron arm stanchions.
		p.furnaceIron.addBox(bx+sx, 0.66, bz-0.22, 0.04, 0.28, 0.04)
		p.furnaceIron.addBox(bx+sx, 0.68, bz+0.24, 0.04, 0.32, 0.04)
		// Diagonal support strut out to the extended front arm tip.
		p.furnaceIron.addCylinderAxis(
			[3]float64{bx + sx, 0.22, bz + 0.24},
			[3]float64{bx + sx, 0.80, bz + 0.54},
			0.018, 0.018, 8, true, true,
		)
		// Long polished steel pipe-rolling rail (slightly pitched).
		p.marverSteel.addRotBox(bx+sx, 0.80, bz+0.18, 0.055, 0.028, 0.96, -0.02, 0, 0)
		// Brass end-stop pin at front tip.
		p.brass.addCylinderY(bx+sx, 0.81, 0.86, bz+0.64, 0.012, 0.012, 8, true, true)
	}

	// Cantilevered hardwood side tool tray on +X arm.
	tx, ty, tz := bx+0.58, 0.74, bz+0.02
	p.hardwood.addBox(tx, ty, tz, 0.36, 0.03, 0.48)
	p.hardwood.addBox(tx, ty+0.035, tz-0.23, 0.36, 0.06, 0.025)
	p.hardwood.addBox(tx, ty+0.035, tz+0.23, 0.36, 0.06, 0.025)
	p.hardwood.addBox(tx+0.17, ty+0.035, tz, 0.025, 0.06, 0.48)
	// Iron bracket under tray.
	p.furnaceIron.addBox(bx+0.48, ty-0.03, tz, 0.22, 0.03, 0.04)
	// Glassblowing hand tools inside tray.
	mgblwAddHandTools(p, tx, ty+0.015, tz, rng.rangeF(-0.08, 0.08))

	// Coopered water bucket grounded on the floor on the -X front side.
	mgblwAddWaterBucket(p, bx-0.56, 0.0, bz+0.34)
}

func mgblwBuildBench(p *mgblwParts, opts mgblwOptions, rng *mgblwRNG) {
	// Center gaffer's bench.
	mgblwAddGafferBenchCore(p, 0.06, -0.04, rng)

	// Side compact marvering stand on the left (-X) holding finished blown glass decanter & vase.
	sx, sz := -0.68, -0.22
	p.furnaceIron.addCylinderY(sx, 0.0, 0.03, sz, 0.20, 0.18, 12, true, true)
	p.furnaceIron.addCylinderY(sx, 0.03, 0.74, sz, 0.032, 0.028, 12, true, true)
	p.marverSteel.addBox(sx, 0.76, sz, 0.46, 0.036, 0.42)
	mgblwAddVase(p.glassCobalt, sx-0.08, 0.778, sz-0.04, 1.05+rng.rangeF(-0.05, 0.05), 1)
	mgblwAddVase(p.glassAmber, sx+0.11, 0.778, sz+0.08, 0.90+rng.rangeF(-0.05, 0.05), 2)

	// Blowpipes: first pipe rests across the twin parallel steel arms with a glowing molten gather;
	// any additional pipes rest in a steel cradle bolted to the back-right of the bench.
	if opts.Pipes >= 1 {
		mgblwAddBlowpipe(p,
			[3]float64{-0.52, 0.825, 0.28},
			[3]float64{0.58, 0.825, 0.28},
			true,
		)
	}
	if opts.Pipes >= 2 {
		// Side pipe cradle mounted at the rear-right of the bench.
		cx, cz := 0.68, -0.44
		p.furnaceIron.addBox(cx, 0.015, cz, 0.28, 0.03, 0.26)
		p.furnaceIron.addBox(cx, 0.44, cz, 0.04, 0.86, 0.04)
		p.furnaceIron.addBox(cx, 0.86, cz, 0.34, 0.035, 0.05)

		extra := opts.Pipes - 1
		for i := 0; i < extra; i++ {
			frac := 0.5
			if extra > 1 {
				frac = float64(i) / float64(extra-1)
			}
			px := cx - 0.13 + frac*0.26
			mgblwAddBlowpipe(p,
				[3]float64{px, 0.04, cz + 0.08},
				[3]float64{px, 1.24 + rng.rangeF(-0.03, 0.03), cz - 0.08},
				false,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly, Grounding, Dimension Scaling & GLB Export
// -----------------------------------------------------------------------------

type mgblwSlot struct {
	name string
	sub  *mgblwMesh
	spec mgblwMatSpec
}

func mgblwBuild(opts mgblwOptions) (*scenemodel.Built, mgblwReport, error) {
	if !mgblwValidStyle(opts.Style) {
		return nil, mgblwReport{}, fmt.Errorf("gen mesh glassblower: invalid style %q", opts.Style)
	}
	rng := mgblwNewRNG(opts.Seed)
	pal := mgblwMakePalette(opts.Style, opts.Lit)
	parts := mgblwNewParts()

	switch opts.Style {
	case mgblwStyleStudio:
		mgblwBuildStudio(parts, opts, rng)
	case mgblwStyleVenetian:
		mgblwBuildVenetian(parts, opts, rng)
	case mgblwStyleBench:
		mgblwBuildBench(parts, opts, rng)
	}

	slots := []mgblwSlot{
		{name: "refractory_brick", sub: parts.brick, spec: pal.brick},
		{name: "furnace_steel", sub: parts.furnaceIron, spec: pal.furnaceIron},
		{name: "marver_steel", sub: parts.marverSteel, spec: pal.marverSteel},
		{name: "hardwood", sub: parts.hardwood, spec: pal.hardwood},
		{name: "molten_core", sub: parts.moltenCore, spec: pal.moltenCore},
		{name: "molten_glow", sub: parts.moltenGlow, spec: pal.moltenGlow},
		{name: "blown_glass_cobalt", sub: parts.glassCobalt, spec: pal.glassCobalt},
		{name: "blown_glass_amber", sub: parts.glassAmber, spec: pal.glassAmber},
		{name: "brass_trim", sub: parts.brass, spec: pal.brass},
	}

	// Compute natural bounds.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sl := range slots {
		for _, v := range sl.sub.positions {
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
	if math.IsInf(bMin[1], 1) {
		return nil, mgblwReport{}, errors.New("gen mesh glassblower: empty geometry")
	}

	natW := math.Max(bMax[0]-bMin[0], 1e-6)
	natH := math.Max(bMax[1]-bMin[1], 1e-6)
	natD := math.Max(bMax[2]-bMin[2], 1e-6)
	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	yOff := bMin[1]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 {
		sx = opts.Width / natW
	}
	if opts.Height > 0 {
		sy = opts.Height / natH
	}
	if opts.Depth > 0 {
		sz = opts.Depth / natD
	}
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6 || math.Abs(sx-1) > 1e-6

	// Ground at y = 0, center X/Z, apply dimension scaling and renormalize normals.
	for _, sl := range slots {
		for i := range sl.sub.positions {
			v := sl.sub.positions[i]
			sl.sub.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - yOff) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
			if nonUniform {
				n := sl.sub.normals[i]
				nx := float64(n.X) / sx
				ny := float64(n.Y) / sy
				nz := float64(n.Z) / sz
				nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nLen > 1e-12 {
					sl.sub.normals[i] = math3d.Vec3{
						X: float32(nx / nLen),
						Y: float32(ny / nLen),
						Z: float32(nz / nLen),
					}
				}
			}
		}
	}

	outParts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(outParts))
		mat := scenemodel.Material{
			Name:        sl.name,
			DoubleSided: sl.name == "blown_glass_amber" || sl.name == "furnace_steel", // seen from both sides
			BaseColor: math3d.Vec4{
				X: sl.spec.color[0],
				Y: sl.spec.color[1],
				Z: sl.spec.color[2],
				W: sl.spec.alpha,
			},
			Emissive: math3d.Vec3{
				X: sl.spec.emissive[0],
				Y: sl.spec.emissive[1],
				Z: sl.spec.emissive[2],
			},
			Roughness: sl.spec.roughness,
			Metallic:  sl.spec.metallic,
		}
		outParts = append(outParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	nodeName := "glassblower_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mgblwReport{}, fmt.Errorf("gen mesh glassblower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  outParts,
		}},
		Meshes:    len(outParts),
		Materials: len(outParts),
	}

	totalVerts := 0
	totalTris := 0
	fMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	fMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range outParts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < fMin[0] {
				fMin[0] = x
			}
			if y < fMin[1] {
				fMin[1] = y
			}
			if z < fMin[2] {
				fMin[2] = z
			}
			if x > fMax[0] {
				fMax[0] = x
			}
			if y > fMax[1] {
				fMax[1] = y
			}
			if z > fMax[2] {
				fMax[2] = z
			}
		}
	}

	cleanMin := mgblwCleanVec3(fMin)
	cleanMax := mgblwCleanVec3(fMax)
	rep := mgblwReport{
		Style:     opts.Style,
		Width:     mgblwRound5(fMax[0] - fMin[0]),
		Depth:     mgblwRound5(fMax[2] - fMin[2]),
		Height:    mgblwRound5(fMax[1] - fMin[1]),
		Lit:       opts.Lit,
		Pipes:     opts.Pipes,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(outParts),
		Materials: matNames,
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}

func mgblwRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mgblwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgblwRound5(v[0]), mgblwRound5(v[1]), mgblwRound5(v[2])}
}

func mgblwWriteGLB(outPath string, opts mgblwOptions) (mgblwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgblwReport{}, errors.New("gen mesh glassblower: output path is required")
	}

	built, rep, err := mgblwBuild(opts)
	if err != nil {
		return mgblwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgblwReport{}, fmt.Errorf("gen mesh glassblower: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgblwReport{}, fmt.Errorf("gen mesh glassblower: mkdir: %w", err)
	}
	if err := mgblwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgblwReport{}, fmt.Errorf("gen mesh glassblower: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgblwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshglassblower-*.tmp")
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
