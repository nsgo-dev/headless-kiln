package meshcan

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

const (
	mcnpbStyleRoyal    = "royal"
	mcnpbStyleGothic   = "gothic"
	mcnpbStyleTropical = "tropical"

	mcnpbDefaultStyle = mcnpbStyleRoyal
	mcnpbDefaultSeed  = int64(1)

	mcnpbMinDim  = 0.5
	mcnpbMaxDim  = 10.0
	mcnpbCylSegs = 16
)

var MeshcanopybedCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshcanopybed",
	Summary: "Generate procedural four-poster canopy bed GLBs (royal, gothic, tropical), and royal beds: a four-poster, a Baroque, a gothic, an Oriental, a noble bed without a canopy and one on a dais",
	Define:  mcnpbDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"fourposter", "fourposter"}, {"baroque", "baroque"}, {"gothic-tester", "gothic"}, {"oriental", "oriental"}, {"noble", "noble"}, {"dais", "dais"}},
	Command: mrybCommand,
})

type mcnpbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Drapes bool
	Seed   int64
}

type mcnpbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Drapes    bool       `json:"drapes"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcnpbResult struct {
	clikit.Result
	mcnpbReport
}

func mcnpbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		drapes  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcnpbDefaultStyle, "canopy bed `style`: royal, gothic, or tropical")
	fs.Float64Var(&width, "width", 0, "target footprint `width` in meters (0 uses style default; otherwise 0.5..10.0)")
	fs.Float64Var(&depth, "depth", 0, "target footprint `depth` in meters (0 uses style default; otherwise 0.5..10.0)")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 uses style default; otherwise 0.5..10.0)")
	fs.BoolVar(&drapes, "drapes", true, "include tied-back corner canopy curtains and top valance")
	fs.Int64Var(&seed, "seed", mcnpbDefaultSeed, "deterministic PRNG `seed` for subtle fabric fold and pillow variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh canopybed takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh canopybed needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mcnpbValidStyle(style) {
			return clikit.Usagef("-style must be royal, gothic, or tropical, got %q", style)
		}

		if err := mcnpbValidateDim("width", width); err != nil {
			return err
		}
		if err := mcnpbValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mcnpbValidateDim("height", height); err != nil {
			return err
		}

		opts := mcnpbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Drapes: drapes,
			Seed:   seed,
		}

		rep, err := mcnpbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnpbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcanopybed"},
			mcnpbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, drapes=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Drapes, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcnpbValidStyle(s string) bool {
	switch s {
	case mcnpbStyleRoyal, mcnpbStyleGothic, mcnpbStyleTropical:
		return true
	default:
		return false
	}
}

func mcnpbValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v != 0 && (v < mcnpbMinDim || v > mcnpbMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%.1f, %.1f], got %v", name, mcnpbMinDim, mcnpbMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mcnpbRNG struct {
	state uint64
}

func mcnpbNewRNG(seed int64) *mcnpbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcnpbRNG{state: s}
}

func (r *mcnpbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcnpbRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcnpbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// PBR Material Palette
// -----------------------------------------------------------------------------

type mcnpbMatSpec struct {
	color     [3]float32
	alpha     float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mcnpbPalette struct {
	framePrimary  mcnpbMatSpec
	frameAccent   mcnpbMatSpec
	bindingAccent mcnpbMatSpec
	mattress      mcnpbMatSpec
	sheet         mcnpbMatSpec
	duvet         mcnpbMatSpec
	throwAccent   mcnpbMatSpec
	drape         mcnpbMatSpec
}

func mcnpbMakePalette(style string) mcnpbPalette {
	switch style {
	case mcnpbStyleGothic:
		return mcnpbPalette{
			// Dark ebony timber frame
			framePrimary: mcnpbMatSpec{
				color: [3]float32{0.10, 0.09, 0.11}, alpha: 1.0, roughness: 0.46, metallic: 0.06,
			},
			// Blackened wrought iron posts, arches & filigree
			frameAccent: mcnpbMatSpec{
				color: [3]float32{0.14, 0.14, 0.17}, alpha: 1.0, roughness: 0.38, metallic: 0.88,
			},
			// Tarnished pewter tieback rings & iron rivets
			bindingAccent: mcnpbMatSpec{
				color: [3]float32{0.34, 0.33, 0.37}, alpha: 1.0, roughness: 0.34, metallic: 0.84,
			},
			// Charcoal tufted mattress
			mattress: mcnpbMatSpec{
				color: [3]float32{0.24, 0.22, 0.26}, alpha: 1.0, roughness: 0.86, metallic: 0.0,
			},
			// Pale silver-ivory turned-down sheet
			sheet: mcnpbMatSpec{
				color: [3]float32{0.82, 0.80, 0.84}, alpha: 1.0, roughness: 0.72, metallic: 0.0,
			},
			// Deep midnight-plum velvet quilt
			duvet: mcnpbMatSpec{
				color: [3]float32{0.18, 0.09, 0.22}, alpha: 1.0, roughness: 0.82, metallic: 0.02,
			},
			// Deep burgundy velvet throw & bolster pillows
			throwAccent: mcnpbMatSpec{
				color: [3]float32{0.44, 0.09, 0.18}, alpha: 1.0, roughness: 0.76, metallic: 0.02,
			},
			// Heavy plum-burgundy gothic canopy drapes
			drape: mcnpbMatSpec{
				color: [3]float32{0.31, 0.08, 0.19}, alpha: 1.0, roughness: 0.84, metallic: 0.02,
			},
		}

	case mcnpbStyleTropical:
		return mcnpbPalette{
			// Warm carved teakwood frame & posts
			framePrimary: mcnpbMatSpec{
				color: [3]float32{0.52, 0.33, 0.17}, alpha: 1.0, roughness: 0.54, metallic: 0.0,
			},
			// Honey-toned bamboo poles & roof spars
			frameAccent: mcnpbMatSpec{
				color: [3]float32{0.74, 0.61, 0.34}, alpha: 1.0, roughness: 0.60, metallic: 0.0,
			},
			// Braided rattan & hemp rope lashings / tieback cords
			bindingAccent: mcnpbMatSpec{
				color: [3]float32{0.64, 0.50, 0.30}, alpha: 1.0, roughness: 0.84, metallic: 0.0,
			},
			// Crisp off-white cotton mattress
			mattress: mcnpbMatSpec{
				color: [3]float32{0.94, 0.92, 0.87}, alpha: 1.0, roughness: 0.84, metallic: 0.0,
			},
			// Crisp white resort linen sheet
			sheet: mcnpbMatSpec{
				color: [3]float32{0.97, 0.97, 0.95}, alpha: 1.0, roughness: 0.76, metallic: 0.0,
			},
			// Warm sand-linen resort duvet
			duvet: mcnpbMatSpec{
				color: [3]float32{0.88, 0.83, 0.73}, alpha: 1.0, roughness: 0.84, metallic: 0.0,
			},
			// Palm-leaf woven green/teal throw & accent pillows
			throwAccent: mcnpbMatSpec{
				color: [3]float32{0.21, 0.48, 0.34}, alpha: 1.0, roughness: 0.80, metallic: 0.0,
			},
			// Breezy ivory sheer linen curtains
			drape: mcnpbMatSpec{
				color: [3]float32{0.96, 0.94, 0.89}, alpha: 0.78, roughness: 0.78, metallic: 0.0,
			},
		}

	default: // mcnpbStyleRoyal
		return mcnpbPalette{
			// Carved royal walnut / mahogany timber
			framePrimary: mcnpbMatSpec{
				color: [3]float32{0.31, 0.16, 0.10}, alpha: 1.0, roughness: 0.40, metallic: 0.0,
			},
			// Gilded gold-leaf trim, finials & carved medallions
			frameAccent: mcnpbMatSpec{
				color: [3]float32{0.85, 0.68, 0.24}, alpha: 1.0, roughness: 0.24, metallic: 0.92,
			},
			// Braided gold tassel cords & curtain sashes
			bindingAccent: mcnpbMatSpec{
				color: [3]float32{0.78, 0.59, 0.20}, alpha: 1.0, roughness: 0.34, metallic: 0.76,
			},
			// Cream damask quilted mattress
			mattress: mcnpbMatSpec{
				color: [3]float32{0.92, 0.88, 0.80}, alpha: 1.0, roughness: 0.82, metallic: 0.0,
			},
			// Ivory silk turned-down sheet
			sheet: mcnpbMatSpec{
				color: [3]float32{0.96, 0.93, 0.86}, alpha: 1.0, roughness: 0.58, metallic: 0.0,
			},
			// Crimson velvet quilted royal duvet
			duvet: mcnpbMatSpec{
				color: [3]float32{0.54, 0.08, 0.12}, alpha: 1.0, roughness: 0.78, metallic: 0.04,
			},
			// Gold-brocade embroidered runner & accent cushions
			throwAccent: mcnpbMatSpec{
				color: [3]float32{0.76, 0.58, 0.22}, alpha: 1.0, roughness: 0.54, metallic: 0.28,
			},
			// Crimson velvet draped canopy curtains & valance
			drape: mcnpbMatSpec{
				color: [3]float32{0.58, 0.07, 0.11}, alpha: 1.0, roughness: 0.82, metallic: 0.02,
			},
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder
// -----------------------------------------------------------------------------

type mcnpbMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcnpbParts struct {
	framePrimary  *mcnpbMesh
	frameAccent   *mcnpbMesh
	bindingAccent *mcnpbMesh
	mattress      *mcnpbMesh
	sheet         *mcnpbMesh
	duvet         *mcnpbMesh
	throwAccent   *mcnpbMesh
	drape         *mcnpbMesh
}

func mcnpbNewParts() *mcnpbParts {
	return &mcnpbParts{
		framePrimary:  &mcnpbMesh{},
		frameAccent:   &mcnpbMesh{},
		bindingAccent: &mcnpbMesh{},
		mattress:      &mcnpbMesh{},
		sheet:         &mcnpbMesh{},
		duvet:         &mcnpbMesh{},
		throwAccent:   &mcnpbMesh{},
		drape:         &mcnpbMesh{},
	}
}

func (m *mcnpbMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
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

func (m *mcnpbMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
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

func (m *mcnpbMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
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

func mcnpbRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (m *mcnpbMesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-8 || (r0 <= 0 && r1 <= 0) {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	ref := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux := ref[1]*az - ref[2]*ay
	uy := ref[2]*ax - ref[0]*az
	uz := ref[0]*ay - ref[1]*ax
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen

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

func (m *mcnpbMesh) addCylinderY(cx, y0, y1, cz, rBottom, rTop float64, segs int, capBottom, capTop bool) {
	m.addCylinderAxis([3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, rBottom, rTop, segs, capBottom, capTop)
}

func (m *mcnpbMesh) addSphere(cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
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

// addLatheY builds a surface of revolution around Y from (radius, yOffset) pairs ordered bottom to top.
func (m *mcnpbMesh) addLatheY(cx, yBase, cz float64, profile [][2]float64, segs int) {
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

// addTorusY adds a horizontal torus ring centered at (cx, cy, cz) around the Y axis.
func (m *mcnpbMesh) addTorusY(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 0 || minorR <= 0 || majSegs < 6 || minSegs < 4 {
		return
	}
	pt := func(phi, theta float64) [3]float64 {
		r := majorR + minorR*math.Cos(theta)
		return [3]float64{
			cx + r*math.Cos(phi),
			cy + minorR*math.Sin(theta),
			cz - r*math.Sin(phi),
		}
	}
	for i := 0; i < majSegs; i++ {
		p0 := 2 * math.Pi * float64(i) / float64(majSegs)
		p1 := 2 * math.Pi * float64(i+1) / float64(majSegs)
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			t0 := 2 * math.Pi * float64(j) / float64(minSegs)
			t1 := 2 * math.Pi * float64(j+1) / float64(minSegs)
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)

			a := pt(p0, t0)
			b := pt(p1, t0)
			c := pt(p1, t1)
			d := pt(p0, t1)
			m.addQuad(a, b, c, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
}

// addPillow builds a plump cushion with gently pinched seams and organic puffiness.
func (m *mcnpbMesh) addPillow(cx, cy, cz, sx, sy, sz, rx, ry, rz float64, segsU, segsV int) {
	if sx <= 0 || sy <= 0 || sz <= 0 || segsU < 6 || segsV < 4 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(u, v float64) [3]float64 {
		theta := -math.Pi*0.5 + math.Pi*v
		phi := 2 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)

		// Superellipsoid-like squaring in X/Z so pillow has soft corners instead of pure oval.
		sgn := func(val float64) float64 {
			if val < 0 {
				return -1
			}
			return 1
		}
		px := hx * sgn(ct*cp) * math.Pow(math.Abs(ct*cp), 0.72)
		pz := hz * sgn(-ct*sp) * math.Pow(math.Abs(ct*sp), 0.72)
		// Slightly pinched perimeter seam along the equator (|st| small).
		pinch := 0.85 + 0.15*math.Pow(math.Abs(st), 0.6)
		py := hy * st * pinch

		r := mcnpbRotEuler([3]float64{px, py, pz}, rx, ry, rz)
		return [3]float64{cx + r[0], cy + r[1], cz + r[2]}
	}

	for iv := 0; iv < segsV; iv++ {
		v0 := float64(iv) / float64(segsV)
		v1 := float64(iv+1) / float64(segsV)
		for iu := 0; iu < segsU; iu++ {
			u0 := float64(iu) / float64(segsU)
			u1 := float64(iu+1) / float64(segsU)
			a := pt(u0, v0)
			b := pt(u1, v0)
			c := pt(u1, v1)
			d := pt(u0, v1)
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

// addTubePath extrudes a smooth tubular rod along a sequence of 3D points.
func (m *mcnpbMesh) addTubePath(pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addCylinderAxis(pts[i], pts[i+1], radius, radius, segs, capEnds && i == 0, capEnds && i == len(pts)-2)
	}
}

// addDoubleSidedGrid emits a double-sided cloth surface from a rows x cols vertex grid.
func (m *mcnpbMesh) addDoubleSidedGrid(grid [][][3]float64) {
	rows := len(grid)
	if rows < 2 {
		return
	}
	cols := len(grid[0])
	if cols < 2 {
		return
	}
	for r := 0; r < rows-1; r++ {
		v0 := float64(r) / float64(rows-1)
		v1 := float64(r+1) / float64(rows-1)
		for c := 0; c < cols-1; c++ {
			u0 := float64(c) / float64(cols-1)
			u1 := float64(c+1) / float64(cols-1)
			p00 := grid[r][c]
			p10 := grid[r][c+1]
			p11 := grid[r+1][c+1]
			p01 := grid[r+1][c]
			// Front side
			m.addQuad(p00, p10, p11, p01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			// Back side (reversed winding for double-sided visibility)
			m.addQuad(p00, p01, p11, p10, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

// -----------------------------------------------------------------------------
// Style Specifications & Assembly
// -----------------------------------------------------------------------------

type mcnpbSpec struct {
	bedW        float64 // post-to-post center width
	bedD        float64 // post-to-post center depth
	railY       float64 // bottom of side rails
	railH       float64 // height of side rails
	mattressH   float64 // mattress thickness
	canopyY     float64 // underside of overhead canopy tester frame
	testerH     float64 // height of cornice/tester beam
	finialH     float64 // height of finials above tester
	postR       float64 // nominal post radius
	headboardH  float64 // top of headboard above floor
	footboardH  float64 // top of footboard above floor
	tiebackY    float64 // height where corner drapes cinch to post
	valanceDrop float64 // drop height of top valance
}

func mcnpbStyleSpec(style string) mcnpbSpec {
	switch style {
	case mcnpbStyleGothic:
		return mcnpbSpec{
			bedW:        1.92,
			bedD:        2.22,
			railY:       0.26,
			railH:       0.20,
			mattressH:   0.25,
			canopyY:     2.28,
			testerH:     0.12,
			finialH:     0.42,
			postR:       0.042,
			headboardH:  1.62,
			footboardH:  0.88,
			tiebackY:    1.04,
			valanceDrop: 0.28,
		}
	case mcnpbStyleTropical:
		return mcnpbSpec{
			bedW:        2.02,
			bedD:        2.16,
			railY:       0.24,
			railH:       0.17,
			mattressH:   0.24,
			canopyY:     2.12,
			testerH:     0.10,
			finialH:     0.20,
			postR:       0.052,
			headboardH:  1.28,
			footboardH:  0.64,
			tiebackY:    1.00,
			valanceDrop: 0.24,
		}
	default: // mcnpbStyleRoyal
		return mcnpbSpec{
			bedW:        2.06,
			bedD:        2.26,
			railY:       0.25,
			railH:       0.22,
			mattressH:   0.28,
			canopyY:     2.22,
			testerH:     0.18,
			finialH:     0.26,
			postR:       0.058,
			headboardH:  1.54,
			footboardH:  0.86,
			tiebackY:    1.06,
			valanceDrop: 0.30,
		}
	}
}

func mcnpbBuildBedsteadBase(p *mcnpbParts, style string, sp mcnpbSpec) {
	hx := sp.bedW * 0.5
	hz := sp.bedD * 0.5
	railCy := sp.railY + sp.railH*0.5
	railThick := 0.065

	// Perimeter rails (left, right, head, foot).
	p.framePrimary.addBox(-hx, railCy, 0, railThick, sp.railH, sp.bedD-sp.postR*1.4)
	p.framePrimary.addBox(hx, railCy, 0, railThick, sp.railH, sp.bedD-sp.postR*1.4)
	p.framePrimary.addBox(0, railCy, -hz, sp.bedW-sp.postR*1.4, sp.railH, railThick)
	p.framePrimary.addBox(0, railCy, hz, sp.bedW-sp.postR*1.4, sp.railH, railThick)

	// Recessed mattress support slat deck.
	slatY := sp.railY + sp.railH*0.62
	p.framePrimary.addBox(0, slatY, 0, sp.bedW-railThick*1.6, 0.035, sp.bedD-railThick*1.6)

	// Style-specific side rail trim & under-bed bracing.
	switch style {
	case mcnpbStyleRoyal:
		// Molded walnut lip & gilded gold trim along side and foot rails.
		for _, sx := range []float64{-1, 1} {
			xOut := sx * (hx + railThick*0.5 + 0.010)
			p.framePrimary.addBox(xOut, sp.railY+sp.railH-0.015, 0, 0.022, 0.030, sp.bedD-sp.postR*1.8)
			p.framePrimary.addBox(xOut, sp.railY+0.015, 0, 0.022, 0.030, sp.bedD-sp.postR*1.8)
			p.frameAccent.addBox(xOut+sx*0.008, railCy, 0, 0.012, 0.028, sp.bedD-sp.postR*2.8)
			// Central gold medallion on each side rail.
			p.frameAccent.addSphere(xOut+sx*0.010, railCy, 0, 0.018, 0.048, 0.065, 10, 8)
		}
		// Front foot-rail gilded frieze.
		zOut := hz + railThick*0.5 + 0.012
		p.frameAccent.addBox(0, railCy, zOut, sp.bedW-sp.postR*2.8, 0.028, 0.014)
		p.frameAccent.addSphere(0, railCy, zOut+0.008, 0.068, 0.048, 0.020, 10, 8)

	case mcnpbStyleGothic:
		// Iron gothic band & pointed stud rivets along outer rails.
		for _, sx := range []float64{-1, 1} {
			xOut := sx * (hx + railThick*0.5 + 0.008)
			p.frameAccent.addBox(xOut, sp.railY+sp.railH-0.018, 0, 0.016, 0.026, sp.bedD-sp.postR*1.6)
			p.frameAccent.addBox(xOut, sp.railY+0.018, 0, 0.016, 0.026, sp.bedD-sp.postR*1.6)
			for i := -3; i <= 3; i++ {
				zr := float64(i) * (sp.bedD * 0.12)
				p.bindingAccent.addSphere(xOut+sx*0.010, railCy, zr, 0.012, 0.016, 0.016, 8, 6)
			}
		}
		// Central under-bed cross-brace & gothic iron foot skirt bar.
		p.frameAccent.addBox(0, sp.railY+0.018, hz+railThick*0.5+0.008, sp.bedW-sp.postR*1.6, 0.026, 0.016)
		p.frameAccent.addBox(0, sp.railY+sp.railH-0.018, hz+railThick*0.5+0.008, sp.bedW-sp.postR*1.6, 0.026, 0.016)

	case mcnpbStyleTropical:
		// Horizontal bamboo trim poles lashed along the teak side rails.
		for _, sx := range []float64{-1, 1} {
			xOut := sx * (hx + railThick*0.5 + 0.016)
			p.frameAccent.addCylinderAxis([3]float64{xOut, railCy, -hz + 0.08}, [3]float64{xOut, railCy, hz - 0.08}, 0.020, 0.020, 10, true, true)
			// Rope lashings at ends & center.
			for _, lz := range []float64{-hz + 0.16, 0, hz - 0.16} {
				p.bindingAccent.addBox(xOut-sx*0.010, railCy, lz, 0.056, sp.railH+0.014, 0.036)
			}
		}
		zOut := hz + railThick*0.5 + 0.016
		p.frameAccent.addCylinderAxis([3]float64{-hx + 0.08, railCy, zOut}, [3]float64{hx - 0.08, railCy, zOut}, 0.020, 0.020, 10, true, true)
	}
}

func mcnpbBuildCornerPosts(p *mcnpbParts, style string, sp mcnpbSpec) {
	hx := sp.bedW * 0.5
	hz := sp.bedD * 0.5
	corners := [4][2]float64{
		{-hx, -hz},
		{hx, -hz},
		{-hx, hz},
		{hx, hz},
	}

	for _, c := range corners {
		px, pz := c[0], c[1]
		switch style {
		case mcnpbStyleRoyal:
			// Turned Renaissance walnut bun foot grounded at y = 0.
			footProfile := [][2]float64{
				{0.0, 0.0},
				{0.056, 0.0},
				{0.072, 0.045},
				{0.068, 0.105},
				{0.044, 0.150},
				{0.058, 0.190},
				{0.064, 0.250},
			}
			p.framePrimary.addLatheY(px, 0.0, pz, footProfile, mcnpbCylSegs)
			// Square carved pedestal block through rail zone.
			p.framePrimary.addBox(px, sp.railY+sp.railH*0.5+0.04, pz, 0.125, sp.railH+0.12, 0.125)
			// Gilded collar above pedestal.
			p.frameAccent.addTorusY(px, sp.railY+sp.railH+0.10, pz, 0.064, 0.014, mcnpbCylSegs, 8)
			// Sculpted turned baluster column rising to canopy.
			shaftBase := sp.railY + sp.railH + 0.10
			shaftH := sp.canopyY - shaftBase
			shaftProfile := [][2]float64{
				{0.062, 0.0},
				{0.074, shaftH * 0.08},
				{0.052, shaftH * 0.17},
				{0.062, shaftH * 0.24},
				{0.046, shaftH * 0.34},
				{0.044, shaftH * 0.72},
				{0.056, shaftH * 0.80},
				{0.042, shaftH * 0.88},
				{0.064, shaftH * 0.96},
				{0.068, shaftH},
			}
			p.framePrimary.addLatheY(px, shaftBase, pz, shaftProfile, mcnpbCylSegs)
			// Gilded mid-post rings & capital collar.
			p.frameAccent.addTorusY(px, shaftBase+shaftH*0.24, pz, 0.064, 0.012, mcnpbCylSegs, 8)
			p.frameAccent.addTorusY(px, sp.canopyY-0.03, pz, 0.068, 0.015, mcnpbCylSegs, 8)
			// Ornate gilded urn finial above tester cornice.
			finBase := sp.canopyY + sp.testerH
			finProfile := [][2]float64{
				{0.068, 0.0},
				{0.052, sp.finialH * 0.16},
				{0.072, sp.finialH * 0.42},
				{0.042, sp.finialH * 0.68},
				{0.028, sp.finialH * 0.82},
				{0.014, sp.finialH * 0.94},
				{0.0, sp.finialH},
			}
			p.frameAccent.addLatheY(px, finBase, pz, finProfile, mcnpbCylSegs)

		case mcnpbStyleGothic:
			// Stepped ebony & iron plinth grounded at y = 0.
			p.framePrimary.addBox(px, 0.035, pz, 0.13, 0.07, 0.13)
			p.framePrimary.addBox(px, 0.115, pz, 0.105, 0.09, 0.105)
			p.frameAccent.addBox(px, 0.21, pz, 0.092, 0.10, 0.092)
			// Tall blackened wrought-iron central shaft + 4 slender bundled gothic colonnettes.
			p.frameAccent.addCylinderY(px, 0.25, sp.canopyY+sp.testerH, pz, 0.032, 0.028, 12, true, true)
			for k := 0; k < 4; k++ {
				ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
				ox := px + 0.030*math.Cos(ang)
				oz := pz + 0.030*math.Sin(ang)
				p.frameAccent.addCylinderY(ox, 0.26, sp.canopyY, oz, 0.011, 0.010, 8, true, true)
			}
			// Forged pewter/iron decorative bands along shaft.
			for _, f := range []float64{0.35, 0.65, 0.95} {
				ry := 0.26 + f*(sp.canopyY-0.26)
				p.bindingAccent.addTorusY(px, ry, pz, 0.044, 0.011, 12, 8)
			}
			// Tall pointed cathedral spire finial.
			finBase := sp.canopyY + sp.testerH
			spireProfile := [][2]float64{
				{0.056, 0.0},
				{0.042, sp.finialH * 0.14},
				{0.050, sp.finialH * 0.22},
				{0.028, sp.finialH * 0.36},
				{0.018, sp.finialH * 0.72},
				{0.008, sp.finialH * 0.92},
				{0.0, sp.finialH},
			}
			p.frameAccent.addLatheY(px, finBase, pz, spireProfile, 8)
			// Gothic cross-finial bar near spire top.
			p.bindingAccent.addBox(px, finBase+sp.finialH*0.58, pz, 0.10, 0.016, 0.016)
			p.bindingAccent.addBox(px, finBase+sp.finialH*0.58, pz, 0.016, 0.016, 0.10)

		case mcnpbStyleTropical:
			// Tapered teakwood corner post grounded at y = 0.
			p.framePrimary.addCylinderY(px, 0.0, sp.canopyY+sp.testerH, pz, 0.056, 0.046, 12, true, true)
			// Carved teak base collar.
			p.framePrimary.addBox(px, 0.03, pz, 0.125, 0.06, 0.125)
			// Bamboo-node rings & woven rope lashing bands along post.
			for _, ly := range []float64{sp.railY + sp.railH*0.5, sp.canopyY - 0.04} {
				p.bindingAccent.addTorusY(px, ly-0.022, pz, 0.056, 0.014, 12, 8)
				p.bindingAccent.addTorusY(px, ly, pz, 0.058, 0.015, 12, 8)
				p.bindingAccent.addTorusY(px, ly+0.022, pz, 0.056, 0.014, 12, 8)
			}
			// Carved lotus/dome teak finial.
			finBase := sp.canopyY + sp.testerH
			lotusProfile := [][2]float64{
				{0.052, 0.0},
				{0.040, sp.finialH * 0.20},
				{0.060, sp.finialH * 0.50},
				{0.048, sp.finialH * 0.78},
				{0.022, sp.finialH * 0.94},
				{0.0, sp.finialH},
			}
			p.framePrimary.addLatheY(px, finBase, pz, lotusProfile, 12)
		}
	}
}

func mcnpbBuildHeadboardAndFootboard(p *mcnpbParts, style string, sp mcnpbSpec) {
	hx := sp.bedW * 0.5
	hz := sp.bedD * 0.5
	innerW := sp.bedW - sp.postR*2.2
	hbBottom := sp.railY + sp.railH - 0.02
	fbBottom := sp.railY + sp.railH - 0.02

	switch style {
	case mcnpbStyleRoyal:
		// Grand arched carved walnut headboard with crimson velvet upholstered inset.
		hbH := sp.headboardH - hbBottom
		hbCy := hbBottom + hbH*0.5
		p.framePrimary.addBox(0, hbCy, -hz, innerW, hbH*0.76, 0.075)
		// Sculpted stepped crown arch across top of headboard.
		archSegs := 14
		archY0 := hbBottom + hbH*0.74
		archRise := hbH * 0.28
		for i := 0; i < archSegs; i++ {
			t0 := float64(i) / float64(archSegs)
			t1 := float64(i+1) / float64(archSegs)
			x0 := -innerW*0.48 + innerW*0.96*t0
			x1 := -innerW*0.48 + innerW*0.96*t1
			y0 := archY0 + archRise*math.Sin(math.Pi*t0)
			y1 := archY0 + archRise*math.Sin(math.Pi*t1)
			xm := 0.5 * (x0 + x1)
			ym := 0.5 * (y0 + y1)
			segW := (x1 - x0) * 1.08
			segH := ym - archY0 + 0.06
			p.framePrimary.addBox(xm, archY0+segH*0.5-0.02, -hz, segW, segH, 0.072)
			// Gilded crown rail along the curved crest.
			p.frameAccent.addCylinderAxis([3]float64{x0, y0 + 0.025, -hz + 0.025}, [3]float64{x1, y1 + 0.025, -hz + 0.025}, 0.020, 0.020, 8, true, true)
		}
		// Tufted velvet headboard panel inset.
		p.duvet.addBox(0, hbBottom+hbH*0.42, -hz+0.036, innerW*0.84, hbH*0.56, 0.036)
		// Gilded rectangular molding frame around velvet panel & royal crest medallion.
		p.frameAccent.addBox(0, hbBottom+hbH*0.71, -hz+0.044, innerW*0.86, 0.026, 0.022)
		p.frameAccent.addBox(0, hbBottom+hbH*0.13, -hz+0.044, innerW*0.86, 0.026, 0.022)
		p.frameAccent.addBox(-innerW*0.43, hbBottom+hbH*0.42, -hz+0.044, 0.026, hbH*0.58, 0.022)
		p.frameAccent.addBox(innerW*0.43, hbBottom+hbH*0.42, -hz+0.044, 0.026, hbH*0.58, 0.022)
		// Central royal gilded crest emblem at apex.
		p.frameAccent.addSphere(0, archY0+archRise*0.88, -hz+0.038, 0.12, 0.095, 0.034, 12, 8)
		p.frameAccent.addSphere(0, archY0+archRise+0.045, -hz+0.020, 0.042, 0.055, 0.032, 10, 8)

		// Matching carved walnut & gilded footboard.
		fbH := sp.footboardH - fbBottom
		fbCy := fbBottom + fbH*0.5
		p.framePrimary.addBox(0, fbCy, hz, innerW, fbH, 0.068)
		p.framePrimary.addBox(0, sp.footboardH+0.015, hz, innerW+0.04, 0.042, 0.092)
		p.frameAccent.addBox(0, fbCy, hz+0.036, innerW*0.84, 0.024, 0.018)
		p.frameAccent.addSphere(0, fbCy, hz+0.042, 0.085, 0.062, 0.024, 10, 8)

	case mcnpbStyleGothic:
		// Ebony lower wainscot panel + wrought-iron pointed-arch lancet headboard.
		p.framePrimary.addBox(0, hbBottom+0.18, -hz, innerW, 0.36, 0.055)
		p.frameAccent.addBox(0, hbBottom+0.37, -hz, innerW+0.02, 0.036, 0.064)

		// Outer pointed gothic arch frame spanning innerW.
		archBaseY := hbBottom + 0.38
		archApexY := sp.headboardH
		mcnpbAddPointedArchZ(p.frameAccent, 0, archBaseY, -hz, innerW*0.48, archApexY-archBaseY, 0.022, 10)
		// Inner nested pointed arch for gothic tracery depth.
		mcnpbAddPointedArchZ(p.frameAccent, 0, archBaseY, -hz, innerW*0.36, (archApexY-archBaseY)*0.82, 0.016, 8)

		// Vertical wrought-iron lancet spindles capped inside the pointed arch.
		numBars := 9
		for i := 1; i < numBars; i++ {
			t := float64(i) / float64(numBars)
			bx := -innerW*0.46 + innerW*0.92*t
			// Approximate pointed arch height at bx.
			normX := math.Abs(bx) / (innerW * 0.48)
			archH := (archApexY - archBaseY) * math.Sqrt(math.Max(0, 1.0-normX*normX))
			topY := archBaseY + archH - 0.01
			if topY > archBaseY+0.08 {
				p.frameAccent.addCylinderY(bx, archBaseY, topY, -hz, 0.011, 0.011, 8, true, true)
			}
		}
		// Trefoil rose medallion near the pointed apex.
		roseY := archBaseY + (archApexY-archBaseY)*0.66
		p.bindingAccent.addTorusY(0, roseY, -hz, 0.05, 0.010, 10, 6)
		p.frameAccent.addSphere(0, archApexY+0.05, -hz, 0.026, 0.065, 0.026, 8, 6)

		// Matching gothic wrought-iron footboard with pointed spear finials.
		fbTop := sp.footboardH
		p.frameAccent.addBox(0, fbTop, hz, innerW, 0.032, 0.038)
		p.frameAccent.addBox(0, fbBottom+0.08, hz, innerW, 0.028, 0.036)
		for i := 1; i < numBars; i++ {
			t := float64(i) / float64(numBars)
			bx := -innerW*0.46 + innerW*0.92*t
			p.frameAccent.addCylinderY(bx, fbBottom+0.08, fbTop+0.09, hz, 0.011, 0.009, 8, true, true)
			p.bindingAccent.addCylinderY(bx, fbTop+0.09, fbTop+0.15, hz, 0.014, 0.0, 6, true, false)
		}

	case mcnpbStyleTropical:
		// Carved teakwood frame headboard with horizontal bamboo cross-bars & woven slats.
		hbTop := sp.headboardH
		p.framePrimary.addBox(0, hbTop, -hz, innerW+0.04, 0.065, 0.072)
		p.framePrimary.addBox(0, hbBottom+0.04, -hz, innerW, 0.055, 0.065)
		// Horizontal bamboo poles across headboard.
		rows := 5
		for i := 0; i < rows; i++ {
			f := float64(i+1) / float64(rows+1)
			by := hbBottom + 0.06 + f*(hbTop-hbBottom-0.12)
			p.frameAccent.addCylinderAxis([3]float64{-hx + 0.04, by, -hz}, [3]float64{hx - 0.04, by, -hz}, 0.022, 0.022, 10, true, true)
		}
		// Vertical woven rattan/teak slats behind bamboo bars.
		slats := 11
		for i := 0; i < slats; i++ {
			t := float64(i+1) / float64(slats+1)
			sx := -innerW*0.48 + innerW*0.96*t
			p.bindingAccent.addBox(sx, 0.5*(hbBottom+hbTop), -hz-0.014, 0.048, hbTop-hbBottom-0.10, 0.016)
		}

		// Low open teak & bamboo footboard.
		fbTop := sp.footboardH
		p.framePrimary.addBox(0, fbTop, hz, innerW+0.02, 0.052, 0.062)
		p.frameAccent.addCylinderAxis([3]float64{-hx + 0.05, 0.5 * (fbBottom + fbTop), hz}, [3]float64{hx - 0.05, 0.5 * (fbBottom + fbTop), hz}, 0.020, 0.020, 10, true, true)
	}
}

// mcnpbAddPointedArchZ builds a two-centered gothic pointed arch in the X-Y plane at depth cz.
func mcnpbAddPointedArchZ(m *mcnpbMesh, cx, yBase, cz, halfSpan, rise, radius float64, segsPerSide int) {
	if segsPerSide < 3 || halfSpan <= 0 || rise <= 0 {
		return
	}
	leftPts := make([][3]float64, segsPerSide+1)
	rightPts := make([][3]float64, segsPerSide+1)
	for i := 0; i <= segsPerSide; i++ {
		t := float64(i) / float64(segsPerSide)
		ang := t * (math.Pi * 0.5)
		// Smooth pointed arch curve from (±halfSpan, yBase) meeting at (0, yBase+rise).
		dx := halfSpan * math.Pow(math.Cos(ang), 0.85)
		dy := rise * math.Sin(ang)
		leftPts[i] = [3]float64{cx - dx, yBase + dy, cz}
		rightPts[i] = [3]float64{cx + dx, yBase + dy, cz}
	}
	m.addTubePath(leftPts, radius, 8, true)
	m.addTubePath(rightPts, radius, 8, true)
}

func mcnpbBuildCanopyTester(p *mcnpbParts, style string, sp mcnpbSpec) {
	hx := sp.bedW * 0.5
	hz := sp.bedD * 0.5
	cy := sp.canopyY + sp.testerH*0.5

	switch style {
	case mcnpbStyleRoyal:
		// Stepped walnut crown cornice + gilded gold frieze + interior tester ceiling panel.
		beamW := 0.095
		p.framePrimary.addBox(-hx, cy, 0, beamW, sp.testerH, sp.bedD+0.09)
		p.framePrimary.addBox(hx, cy, 0, beamW, sp.testerH, sp.bedD+0.09)
		p.framePrimary.addBox(0, cy, -hz, sp.bedW+0.09, sp.testerH, beamW)
		p.framePrimary.addBox(0, cy, hz, sp.bedW+0.09, sp.testerH, beamW)

		// Stepped upper crown molding overhanging slightly outward.
		crownY := sp.canopyY + sp.testerH - 0.022
		p.framePrimary.addBox(-hx-0.020, crownY, 0, 0.135, 0.044, sp.bedD+0.16)
		p.framePrimary.addBox(hx+0.020, crownY, 0, 0.135, 0.044, sp.bedD+0.16)
		p.framePrimary.addBox(0, crownY, -hz-0.020, sp.bedW+0.16, 0.044, 0.135)
		p.framePrimary.addBox(0, crownY, hz+0.020, sp.bedW+0.16, 0.044, 0.135)

		// Gilded gold frieze molding wrapping all 4 outer cornice faces.
		p.frameAccent.addBox(-hx-beamW*0.5-0.008, cy, 0, 0.016, 0.036, sp.bedD+0.06)
		p.frameAccent.addBox(hx+beamW*0.5+0.008, cy, 0, 0.016, 0.036, sp.bedD+0.06)
		p.frameAccent.addBox(0, cy, -hz-beamW*0.5-0.008, sp.bedW+0.06, 0.036, 0.016)
		p.frameAccent.addBox(0, cy, hz+beamW*0.5+0.008, sp.bedW+0.06, 0.036, 0.016)

		// Interior velvet-lined ceiling tester & cross-beams.
		p.framePrimary.addBox(0, sp.canopyY+sp.testerH*0.65, 0, sp.bedW-0.06, 0.032, sp.bedD-0.06)
		p.duvet.addBox(0, sp.canopyY+sp.testerH*0.44, 0, sp.bedW-0.12, 0.022, sp.bedD-0.12)

	case mcnpbStyleGothic:
		// Blackened wrought-iron perimeter tester beams.
		p.frameAccent.addBox(-hx, cy, 0, 0.052, sp.testerH, sp.bedD+0.04)
		p.frameAccent.addBox(hx, cy, 0, 0.052, sp.testerH, sp.bedD+0.04)
		p.frameAccent.addBox(0, cy, -hz, sp.bedW+0.04, sp.testerH, 0.052)
		p.frameAccent.addBox(0, cy, hz, sp.bedW+0.04, sp.testerH, 0.052)

		// Vaulted diagonal wrought-iron ribs arching from all 4 corners to a central cathedral boss.
		archRise := 0.28
		ribSegs := 10
		corners := [4][2]float64{{-hx, -hz}, {hx, -hz}, {-hx, hz}, {hx, hz}}
		for _, c := range corners {
			pts := make([][3]float64, ribSegs+1)
			for i := 0; i <= ribSegs; i++ {
				t := float64(i) / float64(ribSegs)
				x := c[0] * (1 - t)
				z := c[1] * (1 - t)
				y := sp.canopyY + sp.testerH*0.7 + archRise*math.Sin(t*math.Pi*0.5)
				pts[i] = [3]float64{x, y, z}
			}
			p.frameAccent.addTubePath(pts, 0.018, 8, true)
		}
		// Central gothic iron keystone boss & hanging pendant.
		bossY := sp.canopyY + sp.testerH*0.7 + archRise
		p.bindingAccent.addSphere(0, bossY, 0, 0.065, 0.055, 0.065, 10, 8)
		p.frameAccent.addCylinderY(0, bossY-0.12, bossY-0.02, 0, 0.0, 0.026, 8, false, true)

		// Corner gothic iron gusset brackets under tester.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				p.frameAccent.addCylinderAxis(
					[3]float64{sx * hx, sp.canopyY - 0.22, sz * hz},
					[3]float64{sx * (hx - 0.24), sp.canopyY, sz * hz},
					0.013, 0.013, 8, true, true,
				)
				p.frameAccent.addCylinderAxis(
					[3]float64{sx * hx, sp.canopyY - 0.22, sz * hz},
					[3]float64{sx * hx, sp.canopyY, sz * (hz - 0.24)},
					0.013, 0.013, 8, true, true,
				)
			}
		}

	case mcnpbStyleTropical:
		// Teak perimeter beams + lashed bamboo cross-spars overhead.
		p.framePrimary.addBox(-hx, cy, 0, 0.068, sp.testerH, sp.bedD+0.08)
		p.framePrimary.addBox(hx, cy, 0, 0.068, sp.testerH, sp.bedD+0.08)
		p.framePrimary.addBox(0, cy, -hz, sp.bedW+0.08, sp.testerH, 0.068)
		p.framePrimary.addBox(0, cy, hz, sp.bedW+0.08, sp.testerH, 0.068)

		// Bamboo cross-poles spanning left-to-right across the canopy top.
		numSpars := 5
		sparY := sp.canopyY + sp.testerH + 0.024
		for i := 0; i < numSpars; i++ {
			t := float64(i) / float64(numSpars-1)
			sz := -hz*0.85 + (hz*1.70)*t
			p.frameAccent.addCylinderAxis([3]float64{-hx - 0.12, sparY, sz}, [3]float64{hx + 0.12, sparY, sz}, 0.024, 0.024, 10, true, true)
			// Hemp lashings where spars cross perimeter beams.
			p.bindingAccent.addTorusY(-hx, sparY-0.015, sz, 0.036, 0.012, 10, 6)
			p.bindingAccent.addTorusY(hx, sparY-0.015, sz, 0.036, 0.012, 10, 6)
		}
		// Ridge bamboo pole running lengthwise along center.
		p.frameAccent.addCylinderAxis([3]float64{0, sparY + 0.036, -hz - 0.10}, [3]float64{0, sparY + 0.036, hz + 0.10}, 0.024, 0.024, 10, true, true)
	}
}

func mcnpbBuildBedding(p *mcnpbParts, style string, sp mcnpbSpec, rng *mcnpbRNG) {
	matBaseY := sp.railY + sp.railH*0.68
	matW := sp.bedW - 0.14
	matD := sp.bedD - 0.16
	matTopY := matBaseY + sp.mattressH

	// 1. Plush softly crowned mattress.
	p.mattress.addBox(0, matBaseY+sp.mattressH*0.48, 0, matW, sp.mattressH*0.92, matD)
	// Rounded upper mattress bevel/crown.
	p.mattress.addBox(0, matTopY-0.012, 0, matW-0.05, 0.036, matD-0.05)

	// 2. Crisp fitted sheet & turned-down top sheet fold across the upper ~32% of bed.
	sheetZ0 := -matD * 0.48
	sheetZ1 := -matD * 0.04
	sheetCz := 0.5 * (sheetZ0 + sheetZ1)
	sheetD := sheetZ1 - sheetZ0
	p.sheet.addBox(0, matTopY+0.010, sheetCz, matW+0.025, 0.024, sheetD)

	// Turned-down sheet cuff rolled neatly over the duvet edge.
	cuffZ := sheetZ1 + 0.055
	cuffSegsX := 12
	cuffSegsZ := 6
	cuffGrid := make([][][3]float64, cuffSegsZ+1)
	for iz := 0; iz <= cuffSegsZ; iz++ {
		vz := float64(iz) / float64(cuffSegsZ)
		cuffGrid[iz] = make([][3]float64, cuffSegsX+1)
		for ix := 0; ix <= cuffSegsX; ix++ {
			ux := float64(ix) / float64(cuffSegsX)
			x := (-matW*0.5 - 0.02) + (matW+0.04)*ux
			z := sheetZ1 - 0.04 + 0.19*vz
			// Gentle wave fold across the cuff width.
			ripple := 0.008 * math.Sin(ux*math.Pi*3.0+rng.rangeF(-0.15, 0.15))
			arch := 0.030 * math.Sin(vz*math.Pi)
			y := matTopY + 0.032 + arch + ripple
			cuffGrid[iz][ix] = [3]float64{x, y, z}
		}
	}
	p.sheet.addDoubleSidedGrid(cuffGrid)

	// 3. Plush quilted duvet covering lower ~68% of the mattress with draped side overhangs.
	duvZ0 := cuffZ - 0.02
	duvZ1 := matD * 0.50
	duvSegsX := 14
	duvSegsZ := 12
	duvTop := make([][][3]float64, duvSegsZ+1)
	phase := rng.rangeF(0, 2*math.Pi)
	for iz := 0; iz <= duvSegsZ; iz++ {
		vz := float64(iz) / float64(duvSegsZ)
		z := duvZ0 + (duvZ1-duvZ0)*vz
		duvTop[iz] = make([][3]float64, duvSegsX+1)
		for ix := 0; ix <= duvSegsX; ix++ {
			ux := float64(ix) / float64(duvSegsX)
			x := (-matW*0.5 - 0.035) + (matW+0.07)*ux
			// Soft quilted puff pattern across top surface, curving down cleanly at edges.
			edgeX := math.Sin(ux * math.Pi)
			edgeZ := math.Sin(vz * math.Pi)
			quiltPuff := 0.012 * math.Abs(math.Sin(ux*math.Pi*5.0)) * math.Abs(math.Sin(vz*math.Pi*4.0))
			organic := 0.006 * math.Sin(ux*5.0+vz*3.0+phase)
			loft := 0.038 * math.Pow(edgeX*edgeZ, 0.28)
			y := matTopY + 0.006 + loft + quiltPuff + organic
			duvTop[iz][ix] = [3]float64{x, y, z}
		}
	}
	p.duvet.addDoubleSidedGrid(duvTop)

	// Side & foot duvet overhang skirts hugging the mattress sides.
	skirtH := sp.mattressH * 0.88
	skirtCy := matTopY - skirtH*0.44
	duvMidZ := 0.5 * (duvZ0 + duvZ1)
	duvLenZ := duvZ1 - duvZ0
	p.duvet.addBox(-matW*0.5-0.026, skirtCy, duvMidZ, 0.032, skirtH, duvLenZ)
	p.duvet.addBox(matW*0.5+0.026, skirtCy, duvMidZ, 0.032, skirtH, duvLenZ)
	p.duvet.addBox(0, skirtCy, duvZ1+0.018, matW+0.076, skirtH, 0.032)

	// 4. Decorative throw runner folded across foot of bed.
	runZ := matD * 0.31
	runD := matD * 0.22
	p.throwAccent.addBox(0, matTopY+0.056, runZ, matW+0.095, 0.024, runD)
	p.throwAccent.addBox(-matW*0.5-0.044, matTopY-0.07, runZ, 0.024, 0.24, runD)
	p.throwAccent.addBox(matW*0.5+0.044, matTopY-0.07, runZ, 0.024, 0.24, runD)

	// 5. Plump sleeping pillows (2 large rear pillows + 2 accent pillows + optional bolster).
	pilZ := -matD*0.36 + rng.rangeF(-0.012, 0.012)
	pilY := matTopY + 0.105
	pilW := matW * 0.40
	for _, side := range []float64{-1, 1} {
		px := side * (matW*0.23 + rng.rangeF(-0.010, 0.010))
		tiltY := side * rng.rangeF(-0.06, 0.06)
		p.sheet.addPillow(px, pilY, pilZ, pilW, 0.16, 0.34, 0.46, tiltY, 0, 14, 10)
	}

	// Front decorative accent throw pillows.
	accZ := pilZ + 0.22
	accY := matTopY + 0.115
	for _, side := range []float64{-1, 1} {
		px := side * (matW*0.20 + rng.rangeF(-0.012, 0.012))
		tiltY := side * (0.14 + rng.rangeF(-0.04, 0.04))
		p.throwAccent.addPillow(px, accY, accZ, matW*0.24, 0.14, 0.26, 0.62, tiltY, 0, 12, 8)
	}

	// Style-specific center bolster cushion.
	if style == mcnpbStyleRoyal || style == mcnpbStyleGothic {
		bolZ := accZ + 0.17
		bolY := matTopY + 0.088
		p.throwAccent.addCylinderAxis([3]float64{-0.26, bolY, bolZ}, [3]float64{0.26, bolY, bolZ}, 0.076, 0.076, 12, true, true)
		p.bindingAccent.addSphere(-0.27, bolY, bolZ, 0.028, 0.056, 0.056, 8, 6)
		p.bindingAccent.addSphere(0.27, bolY, bolZ, 0.028, 0.056, 0.056, 8, 6)
	}
}

func mcnpbBuildDrapes(p *mcnpbParts, style string, sp mcnpbSpec, rng *mcnpbRNG) {
	hx := sp.bedW * 0.5
	hz := sp.bedD * 0.5

	// 1. Perimeter top valance hanging around all 4 sides of the canopy tester.
	valTopY := sp.canopyY + 0.02
	mcnpbAddValanceSide(p, style, [3]float64{-hx, valTopY, hz + 0.045}, [3]float64{hx, valTopY, hz + 0.045}, [3]float64{0, 0, 1}, sp.valanceDrop, 20)
	mcnpbAddValanceSide(p, style, [3]float64{hx, valTopY, -hz - 0.045}, [3]float64{-hx, valTopY, -hz - 0.045}, [3]float64{0, 0, -1}, sp.valanceDrop, 20)
	mcnpbAddValanceSide(p, style, [3]float64{-hx - 0.045, valTopY, -hz}, [3]float64{-hx - 0.045, valTopY, hz}, [3]float64{-1, 0, 0}, sp.valanceDrop, 22)
	mcnpbAddValanceSide(p, style, [3]float64{hx + 0.045, valTopY, hz}, [3]float64{hx + 0.045, valTopY, -hz}, [3]float64{1, 0, 0}, sp.valanceDrop, 22)

	// Tropical overhead draped sheer fabric swag across the bamboo spars.
	if style == mcnpbStyleTropical {
		rows, cols := 10, 14
		swagGrid := make([][][3]float64, rows+1)
		for r := 0; r <= rows; r++ {
			vr := float64(r) / float64(rows)
			z := -hz*0.92 + (hz*1.84)*vr
			swagGrid[r] = make([][3]float64, cols+1)
			for c := 0; c <= cols; c++ {
				uc := float64(c) / float64(cols)
				x := -hx*0.94 + (hx*1.88)*uc
				// Gentle hammock-like droop between bamboo cross-spars.
				sag := 0.09 * math.Abs(math.Sin(vr*math.Pi*4.0)) * math.Sin(uc*math.Pi)
				y := sp.canopyY + sp.testerH + 0.048 - sag
				swagGrid[r][c] = [3]float64{x, y, z}
			}
		}
		p.drape.addDoubleSidedGrid(swagGrid)
	}

	// 2. Four gathered corner drapery curtains tied back to the corner posts.
	corners := []struct {
		sx, sz float64
	}{
		{-1, -1},
		{1, -1},
		{-1, 1},
		{1, 1},
	}

	for _, c := range corners {
		px := c.sx * hx
		pz := c.sz * hz
		jitter := rng.rangeF(-0.015, 0.015)

		// Each corner has two gathered panels: one sweeping along the X side, one along the Z side.
		mcnpbAddCornerCurtainPanel(p.drape, px, pz, c.sx, c.sz, 1, 0, sp, jitter)
		mcnpbAddCornerCurtainPanel(p.drape, px, pz, c.sx, c.sz, 0, 1, sp, -jitter)

		// Sculpted tieback sash / cord cinching the drapery around the corner post.
		tieY := sp.tiebackY + jitter*0.5
		p.bindingAccent.addTorusY(px, tieY, pz, sp.postR+0.072, 0.018, 14, 8)
		// Hanging tassel / cord tails on the inner-facing side of the tieback.
		inX := px - c.sx*(sp.postR+0.085)
		inZ := pz - c.sz*(sp.postR+0.085)
		p.bindingAccent.addCylinderY(inX, tieY-0.16, tieY-0.01, inZ, 0.010, 0.008, 8, true, true)
		if style == mcnpbStyleRoyal {
			// Royal gold tassel bell.
			p.bindingAccent.addCylinderY(inX, tieY-0.23, tieY-0.15, inZ, 0.024, 0.010, 10, true, true)
		}
	}
}

func mcnpbAddValanceSide(p *mcnpbParts, style string, start, end, outNorm [3]float64, drop float64, segs int) {
	rows := 5
	grid := make([][][3]float64, rows+1)
	swags := 4.0
	if style == mcnpbStyleTropical {
		swags = 3.0
	}
	for r := 0; r <= rows; r++ {
		vr := float64(r) / float64(rows)
		grid[r] = make([][3]float64, segs+1)
		for s := 0; s <= segs; s++ {
			us := float64(s) / float64(segs)
			bx := start[0] + (end[0]-start[0])*us
			by := start[1] + (end[1]-start[1])*us
			bz := start[2] + (end[2]-start[2])*us

			// Bottom edge scallop wave depending on style.
			var scallop float64
			switch style {
			case mcnpbStyleGothic:
				// Pointed gothic arch scallops.
				wave := math.Abs(math.Sin(us * math.Pi * swags))
				scallop = 0.55 + 0.45*(1.0-math.Pow(wave, 0.7))
			case mcnpbStyleTropical:
				// Soft breezy swags.
				scallop = 0.45 + 0.55*math.Abs(math.Sin(us*math.Pi*swags))
			default:
				// Classic royal scalloped valance.
				scallop = 0.58 + 0.42*math.Abs(math.Sin(us*math.Pi*swags))
			}

			pleat := 0.022 * vr * math.Sin(us*math.Pi*float64(segs)*0.8)
			curDrop := drop * scallop * vr
			grid[r][s] = [3]float64{
				bx + outNorm[0]*pleat,
				by - curDrop,
				bz + outNorm[2]*pleat,
			}
		}
	}
	p.drape.addDoubleSidedGrid(grid)

	// Royal gilded tassels at valance scallop peaks.
	if style == mcnpbStyleRoyal {
		nSwags := int(swags)
		for k := 0; k < nSwags; k++ {
			uMid := (float64(k) + 0.5) / float64(nSwags)
			tx := start[0] + (end[0]-start[0])*uMid + outNorm[0]*0.015
			tz := start[2] + (end[2]-start[2])*uMid + outNorm[2]*0.015
			ty := start[1] - drop
			p.bindingAccent.addCylinderY(tx, ty-0.065, ty, tz, 0.016, 0.007, 8, true, true)
		}
	}
}

// mcnpbAddCornerCurtainPanel builds one pleated drapery curtain panel hanging from the tester
// near corner (px, pz), sweeping inward along (dirX, dirZ), cinched at tiebackY, and flaring toward the floor.
func mcnpbAddCornerCurtainPanel(m *mcnpbMesh, px, pz, sx, sz, axisX, axisZ float64, sp mcnpbSpec, jitter float64) {
	rows := 14
	cols := 10
	yTop := sp.canopyY + 0.01
	yBot := 0.06
	yTie := sp.tiebackY

	// Direction inward along the chosen bed edge from this corner.
	inX := -sx * axisX
	inZ := -sz * axisZ
	// Outward normal perpendicular to the edge.
	outX := sx * axisZ
	outZ := sz * axisX

	topSpan := 0.58
	tieSpan := 0.11
	botSpan := 0.28

	grid := make([][][3]float64, rows+1)
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows) // 0 at top, 1 at bottom
		y := yTop + (yBot-yTop)*v

		// Smooth hourglass cinch profile centered at yTie.
		var span float64
		var gatherOffset float64
		if y >= yTie {
			t := (yTop - y) / math.Max(yTop-yTie, 0.01) // 0 at top -> 1 at tie
			s := 0.5 - 0.5*math.Cos(t*math.Pi)
			span = topSpan*(1-s) + tieSpan*s
			gatherOffset = 0.02 * (1 - s)
		} else {
			t := (yTie - y) / math.Max(yTie-yBot, 0.01) // 0 at tie -> 1 at bottom
			s := math.Sin(t * math.Pi * 0.5)
			span = tieSpan*(1-s) + botSpan*s
			gatherOffset = 0.03 * s
		}

		grid[r] = make([][3]float64, cols+1)
		for c := 0; c <= cols; c++ {
			u := float64(c) / float64(cols) // 0 at post corner -> 1 at inner curtain edge
			along := sp.postR*0.7 + span*u

			// Pleat folds perpendicular to the curtain plane.
			pleatAmp := 0.028 * (0.45 + 0.55*math.Sin(u*math.Pi))
			pleat := pleatAmp * math.Sin(u*math.Pi*5.0+v*0.6+jitter*8.0)

			// Slight outward wrap around post so drapery clears post cleanly.
			wrapOut := sp.postR + 0.028 + gatherOffset + pleat
			// Curve inner edge slightly inward toward bed center for natural drape.
			curlIn := 0.045 * u * u * (1.0 - 0.6*math.Exp(-math.Pow((y-yTie)/0.35, 2)))

			x := px + inX*along + outX*(wrapOut-curlIn)
			z := pz + inZ*along + outZ*(wrapOut-curlIn)
			grid[r][c] = [3]float64{x, y, z}
		}
	}
	m.addDoubleSidedGrid(grid)
}

// -----------------------------------------------------------------------------
// Build, Grounding, Scaling & GLB Export
// -----------------------------------------------------------------------------

func mcnpbBuild(opts mcnpbOptions) (*scenemodel.Built, mcnpbReport, error) {
	if !mcnpbValidStyle(opts.Style) {
		return nil, mcnpbReport{}, fmt.Errorf("gen mesh canopybed: invalid style %q", opts.Style)
	}

	rng := mcnpbNewRNG(opts.Seed)
	pal := mcnpbMakePalette(opts.Style)
	parts := mcnpbNewParts()
	sp := mcnpbStyleSpec(opts.Style)

	mcnpbBuildBedsteadBase(parts, opts.Style, sp)
	mcnpbBuildCornerPosts(parts, opts.Style, sp)
	mcnpbBuildHeadboardAndFootboard(parts, opts.Style, sp)
	mcnpbBuildCanopyTester(parts, opts.Style, sp)
	mcnpbBuildBedding(parts, opts.Style, sp, rng)
	if opts.Drapes {
		mcnpbBuildDrapes(parts, opts.Style, sp, rng)
	}

	type mcnpbSlot struct {
		name string
		sub  *mcnpbMesh
		spec mcnpbMatSpec
	}
	slots := []mcnpbSlot{
		{name: "frame_primary", sub: parts.framePrimary, spec: pal.framePrimary},
		{name: "frame_accent", sub: parts.frameAccent, spec: pal.frameAccent},
		{name: "binding_accent", sub: parts.bindingAccent, spec: pal.bindingAccent},
		{name: "mattress", sub: parts.mattress, spec: pal.mattress},
		{name: "sheet", sub: parts.sheet, spec: pal.sheet},
		{name: "duvet", sub: parts.duvet, spec: pal.duvet},
		{name: "throw_accent", sub: parts.throwAccent, spec: pal.throwAccent},
		{name: "drape", sub: parts.drape, spec: pal.drape},
	}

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
		return nil, mcnpbReport{}, errors.New("gen mesh canopybed: empty geometry")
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

	// Ground at y = 0, center X/Z, apply dimension scaling, and renormalize normals.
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
			Name: sl.name,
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
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	nodeName := "canopybed_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcnpbReport{}, fmt.Errorf("gen mesh canopybed: build scene graph: %w", err)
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

	cleanMin := mcnpbCleanVec3(fMin)
	cleanMax := mcnpbCleanVec3(fMax)
	rep := mcnpbReport{
		Style:     opts.Style,
		Width:     mcnpbRound5(fMax[0] - fMin[0]),
		Depth:     mcnpbRound5(fMax[2] - fMin[2]),
		Height:    mcnpbRound5(fMax[1] - fMin[1]),
		Drapes:    opts.Drapes,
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

func mcnpbRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mcnpbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcnpbRound5(v[0]), mcnpbRound5(v[1]), mcnpbRound5(v[2])}
}

func mcnpbWriteGLB(outPath string, opts mcnpbOptions) (mcnpbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcnpbReport{}, errors.New("gen mesh canopybed: output path is required")
	}

	built, rep, err := mcnpbBuild(opts)
	if err != nil {
		return mcnpbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcnpbReport{}, fmt.Errorf("gen mesh canopybed: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcnpbReport{}, fmt.Errorf("gen mesh canopybed: mkdir: %w", err)
	}
	if err := mcnpbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcnpbReport{}, fmt.Errorf("gen mesh canopybed: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcnpbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcanopybed-*.tmp")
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
