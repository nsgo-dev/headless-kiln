package meshgu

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

var MeshguildsignCommand = &clikit.Command{
	Name:    "meshguildsign",
	Summary: "Generate procedural medieval hanging guild and shop sign GLBs (tavern, smithy, apothecary)",
	Define:  mgsnDefine,
}

const (
	mgsnDefaultStyle = "tavern"
	mgsnDefaultSeed  = int64(1)
	mgsnMinDim       = 0.2
	mgsnMaxDim       = 8.0
)

type mgsnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mgsnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgsnResult struct {
	clikit.Result
	mgsnReport
}

func mgsnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgsnDefaultStyle, "guild sign `style`: tavern, smithy, or apothecary")
	fs.Float64Var(&width, "width", 0, "signboard `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "bracket projection `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "assembly `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", true, "illuminate hanging lantern, forge ember, or glowing potion emblem")
	fs.Int64Var(&seed, "seed", mgsnDefaultSeed, "deterministic PRNG `seed` for subtle handmade variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh guildsign takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh guildsign needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mgsnValidStyle(style) {
			return clikit.Usagef("-style must be tavern, smithy, or apothecary, got %q", style)
		}

		if err := mgsnValidateDim("width", width); err != nil {
			return err
		}
		if err := mgsnValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mgsnValidateDim("height", height); err != nil {
			return err
		}

		opts := mgsnOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mgsnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgsnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshguildsign"},
			mgsnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgsnValidStyle(style string) bool {
	switch style {
	case "tavern", "smithy", "apothecary":
		return true
	default:
		return false
	}
}

func mgsnValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v == 0 {
		return nil
	}
	if v < mgsnMinDim || v > mgsnMaxDim {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mgsnMinDim, mgsnMaxDim, v)
	}
	return nil
}

func mgsnResolveDims(opts mgsnOptions) (w, d, h float64) {
	switch opts.Style {
	case "smithy":
		w, d, h = 0.90, 1.32, 2.15
	case "apothecary":
		w, d, h = 0.82, 1.24, 1.48
	default: // tavern
		w, d, h = 0.86, 1.28, 1.46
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

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mgsnRNG struct {
	state uint64
}

func mgsnNewRNG(seed int64) *mgsnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgsnRNG{state: s}
}

func (r *mgsnRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgsnRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgsnRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mgsnMatSpec struct {
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mgsnPalette struct {
	iron   mgsnMatSpec
	wood   mgsnMatSpec
	brass  mgsnMatSpec
	trim   mgsnMatSpec
	glow   mgsnMatSpec
	accent mgsnMatSpec
}

func mgsnPaletteForStyle(style string, lit bool) mgsnPalette {
	switch style {
	case "smithy":
		glow := mgsnMatSpec{color: [3]float32{0.32, 0.14, 0.08}, roughness: 0.35, metallic: 0.0}
		if lit {
			glow = mgsnMatSpec{color: [3]float32{1.00, 0.50, 0.14}, emissive: [3]float32{1.80, 0.72, 0.16}, roughness: 0.20, metallic: 0.0}
		}
		return mgsnPalette{
			iron:   mgsnMatSpec{color: [3]float32{0.12, 0.13, 0.15}, roughness: 0.48, metallic: 0.88},
			wood:   mgsnMatSpec{color: [3]float32{0.34, 0.22, 0.13}, roughness: 0.78, metallic: 0.0},
			brass:  mgsnMatSpec{color: [3]float32{0.68, 0.52, 0.26}, roughness: 0.34, metallic: 0.86},
			trim:   mgsnMatSpec{color: [3]float32{0.19, 0.16, 0.15}, roughness: 0.68, metallic: 0.10},
			glow:   glow,
			accent: mgsnMatSpec{color: [3]float32{0.66, 0.68, 0.72}, roughness: 0.28, metallic: 0.92},
		}
	case "apothecary":
		glow := mgsnMatSpec{color: [3]float32{0.10, 0.42, 0.28}, roughness: 0.18, metallic: 0.0}
		if lit {
			glow = mgsnMatSpec{color: [3]float32{0.18, 0.96, 0.56}, emissive: [3]float32{0.22, 1.65, 0.82}, roughness: 0.14, metallic: 0.0}
		}
		return mgsnPalette{
			iron:   mgsnMatSpec{color: [3]float32{0.14, 0.15, 0.17}, roughness: 0.46, metallic: 0.85},
			wood:   mgsnMatSpec{color: [3]float32{0.29, 0.19, 0.12}, roughness: 0.70, metallic: 0.0},
			brass:  mgsnMatSpec{color: [3]float32{0.78, 0.60, 0.28}, roughness: 0.28, metallic: 0.92},
			trim:   mgsnMatSpec{color: [3]float32{0.11, 0.20, 0.25}, roughness: 0.56, metallic: 0.08},
			glow:   glow,
			accent: mgsnMatSpec{color: [3]float32{0.84, 0.78, 0.62}, roughness: 0.44, metallic: 0.45},
		}
	default: // tavern
		glow := mgsnMatSpec{color: [3]float32{0.68, 0.58, 0.40}, roughness: 0.26, metallic: 0.0}
		if lit {
			glow = mgsnMatSpec{color: [3]float32{1.00, 0.84, 0.46}, emissive: [3]float32{1.70, 1.18, 0.42}, roughness: 0.18, metallic: 0.0}
		}
		return mgsnPalette{
			iron:   mgsnMatSpec{color: [3]float32{0.13, 0.14, 0.16}, roughness: 0.50, metallic: 0.86},
			wood:   mgsnMatSpec{color: [3]float32{0.42, 0.27, 0.15}, roughness: 0.74, metallic: 0.0},
			brass:  mgsnMatSpec{color: [3]float32{0.80, 0.61, 0.26}, roughness: 0.30, metallic: 0.90},
			trim:   mgsnMatSpec{color: [3]float32{0.46, 0.13, 0.12}, roughness: 0.58, metallic: 0.05},
			glow:   glow,
			accent: mgsnMatSpec{color: [3]float32{0.93, 0.88, 0.74}, roughness: 0.62, metallic: 0.0},
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder
// -----------------------------------------------------------------------------

type mgsnMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgsnParts struct {
	iron   *mgsnMesh
	wood   *mgsnMesh
	brass  *mgsnMesh
	trim   *mgsnMesh
	glow   *mgsnMesh
	accent *mgsnMesh
}

func mgsnNewParts() *mgsnParts {
	return &mgsnParts{
		iron:   &mgsnMesh{},
		wood:   &mgsnMesh{},
		brass:  &mgsnMesh{},
		trim:   &mgsnMesh{},
		glow:   &mgsnMesh{},
		accent: &mgsnMesh{},
	}
}

func (m *mgsnMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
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

func (m *mgsnMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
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

func (m *mgsnMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (m *mgsnMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	xform := func(lx, ly, lz float64) [3]float64 {
		x1 := lx*crz - ly*srz
		y1 := lx*srz + ly*crz
		z1 := lz

		y2 := y1*crx - z1*srx
		z2 := y1*srx + z1*crx
		x2 := x1

		x3 := x2*cry + z2*sry
		z3 := -x2*sry + z2*cry
		y3 := y2
		return [3]float64{cx + x3, cy + y3, cz + z3}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	m.addQuad(c001, c101, c111, c011, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c100, c000, c010, c110, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c101, c100, c110, c111, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c000, c001, c011, c010, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c011, c111, c110, c010, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	m.addQuad(c000, c100, c101, c001, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (m *mgsnMesh) addCapFan(center [3]float64, ring [][3]float64, flip bool) {
	n := len(ring)
	for i := 0; i < n; i++ {
		ni := (i + 1) % n
		u0 := 0.5 + 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
		v0 := 0.5 + 0.5*math.Sin(2*math.Pi*float64(i)/float64(n))
		u1 := 0.5 + 0.5*math.Cos(2*math.Pi*float64(ni)/float64(n))
		v1 := 0.5 + 0.5*math.Sin(2*math.Pi*float64(ni)/float64(n))
		if flip {
			m.addTri(center, ring[ni], ring[i], [2]float64{0.5, 0.5}, [2]float64{u1, v1}, [2]float64{u0, v0})
		} else {
			m.addTri(center, ring[i], ring[ni], [2]float64{0.5, 0.5}, [2]float64{u0, v0}, [2]float64{u1, v1})
		}
	}
}

func (m *mgsnMesh) addCylY(cx, y0, y1, cz, rBot, rTop float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		rBot, rTop = rTop, rBot
	}
	h := y1 - y0
	if h <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	ringBot := make([][3]float64, segs)
	ringTop := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ringBot[i] = [3]float64{cx + rBot*ca, y0, cz + rBot*sa}
		ringTop[i] = [3]float64{cx + rTop*ca, y1, cz + rTop*sa}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ringBot[ni], ringBot[i], ringTop[i], ringTop[ni],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, h}, [2]float64{u0, h})
	}
	if rTop > 1e-6 {
		m.addCapFan([3]float64{cx, y1, cz}, ringTop, true)
	}
	if rBot > 1e-6 {
		m.addCapFan([3]float64{cx, y0, cz}, ringBot, false)
	}
}

func (m *mgsnMesh) addCylX(x0, x1, cy, cz, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	if x1 < x0 {
		x0, x1 = x1, x0
		r0, r1 = r1, r0
	}
	l := x1 - x0
	if l <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = [3]float64{x0, cy + r0*ca, cz + r0*sa}
		ring1[i] = [3]float64{x1, cy + r1*ca, cz + r1*sa}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
	}
	if r1 > 1e-6 {
		m.addCapFan([3]float64{x1, cy, cz}, ring1, false)
	}
	if r0 > 1e-6 {
		m.addCapFan([3]float64{x0, cy, cz}, ring0, true)
	}
}

func (m *mgsnMesh) addCylZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	if z1 < z0 {
		z0, z1 = z1, z0
		r0, r1 = r1, r0
	}
	l := z1 - z0
	if l <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = [3]float64{cx + r0*ca, cy + r0*sa, z0}
		ring1[i] = [3]float64{cx + r1*ca, cy + r1*sa, z1}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[ni], ring0[i], ring1[i], ring1[ni],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
	}
	if r1 > 1e-6 {
		m.addCapFan([3]float64{cx, cy, z1}, ring1, false)
	}
	if r0 > 1e-6 {
		m.addCapFan([3]float64{cx, cy, z0}, ring0, true)
	}
}

func (m *mgsnMesh) addSphere(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if uSegs < 6 {
		uSegs = 6
	}
	if vSegs < 4 {
		vSegs = 4
	}
	base := uint32(len(m.positions))
	stride := uSegs + 1
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx, ly, lz := sp*ct, cp, sp*st
			px := cx + rx*lx
			py := cy + ry*ly
			pz := cz + rz*lz
			nx, ny, nz := lx/rx, ly/ry, lz/rz
			nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if nLen < 1e-12 {
				nx, ny, nz = 0, 1, 0
				nLen = 1
			}
			m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			m.normals = append(m.normals, math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for j := 0; j < vSegs; j++ {
		for i := 0; i < uSegs; i++ {
			a := base + uint32(j*stride+i)
			b := base + uint32((j+1)*stride+i)
			c := base + uint32((j+1)*stride+i+1)
			d := base + uint32(j*stride+i+1)
			if j > 0 {
				m.indices = append(m.indices, a, d, b)
			}
			if j < vSegs-1 {
				m.indices = append(m.indices, b, d, c)
			}
		}
	}
}

// addTube sweeps a circular cross-section along a 3D polyline.
func (m *mgsnMesh) addTube(pts [][3]float64, radius float64, segs int, closed bool) {
	n := len(pts)
	if n < 2 || radius <= 1e-6 {
		return
	}
	if segs < 5 {
		segs = 5
	}

	rings := make([][][3]float64, n)
	var prevRight [3]float64

	for i := 0; i < n; i++ {
		var tan [3]float64
		if closed {
			prev := pts[(i-1+n)%n]
			next := pts[(i+1)%n]
			tan = [3]float64{next[0] - prev[0], next[1] - prev[1], next[2] - prev[2]}
		} else if i == 0 {
			tan = [3]float64{pts[1][0] - pts[0][0], pts[1][1] - pts[0][1], pts[1][2] - pts[0][2]}
		} else if i == n-1 {
			tan = [3]float64{pts[n-1][0] - pts[n-2][0], pts[n-1][1] - pts[n-2][1], pts[n-1][2] - pts[n-2][2]}
		} else {
			tan = [3]float64{pts[i+1][0] - pts[i-1][0], pts[i+1][1] - pts[i-1][1], pts[i+1][2] - pts[i-1][2]}
		}
		tan = mgsnNorm3(tan)
		if tan == [3]float64{} {
			tan = [3]float64{1, 0, 0}
		}

		var right [3]float64
		if i == 0 {
			ref := [3]float64{0, 0, 1}
			if math.Abs(mgsnDot3(tan, ref)) > 0.9 {
				ref = [3]float64{0, 1, 0}
			}
			right = mgsnNorm3(mgsnCross3(tan, ref))
		} else {
			// Project previous right vector onto plane orthogonal to tan for twist-free sweep.
			proj := mgsnDot3(prevRight, tan)
			cand := [3]float64{
				prevRight[0] - proj*tan[0],
				prevRight[1] - proj*tan[1],
				prevRight[2] - proj*tan[2],
			}
			right = mgsnNorm3(cand)
			if right == [3]float64{} {
				ref := [3]float64{0, 0, 1}
				if math.Abs(mgsnDot3(tan, ref)) > 0.9 {
					ref = [3]float64{0, 1, 0}
				}
				right = mgsnNorm3(mgsnCross3(tan, ref))
			}
		}
		prevRight = right
		up := mgsnNorm3(mgsnCross3(right, tan))

		ring := make([][3]float64, segs)
		for s := 0; s < segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = [3]float64{
				pts[i][0] + radius*(ca*right[0]+sa*up[0]),
				pts[i][1] + radius*(ca*right[1]+sa*up[1]),
				pts[i][2] + radius*(ca*right[2]+sa*up[2]),
			}
		}
		rings[i] = ring
	}

	segCount := n - 1
	if closed {
		segCount = n
	}
	for i := 0; i < segCount; i++ {
		ni := (i + 1) % n
		v0 := float64(i) / float64(segCount)
		v1 := float64(i+1) / float64(segCount)
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			m.addQuad(rings[i][s], rings[i][ns], rings[ni][ns], rings[ni][s],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
	if !closed {
		m.addCapFan(pts[0], rings[0], true)
		m.addCapFan(pts[n-1], rings[n-1], false)
	}
}

// addOvalLink adds a forged oval chain link centered at (cx, cy, cz).
// If rotY is true, the link lies in the YZ plane; otherwise in the XY plane.
func (m *mgsnMesh) addOvalLink(cx, cy, cz, rx, ry, wireR float64, rotY bool) {
	const segs = 14
	pts := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		if rotY {
			pts[i] = [3]float64{cx, cy + ry*sa, cz + rx*ca}
		} else {
			pts[i] = [3]float64{cx + rx*ca, cy + ry*sa, cz}
		}
	}
	m.addTube(pts, wireR, 6, true)
}

// addChain adds a vertical hanging chain of alternating 90-degree oval links from yTop down to yBot.
func (m *mgsnMesh) addChain(cx, cz, yTop, yBot, linkW, linkH, wireR float64, startRotY bool) {
	if yTop <= yBot || linkH <= 1e-4 {
		return
	}
	step := linkH * 0.68
	count := int(math.Round((yTop - yBot) / step))
	if count < 2 {
		count = 2
	}
	actualStep := (yTop - yBot) / float64(count)
	for i := 0; i <= count; i++ {
		cy := yTop - float64(i)*actualStep
		rotY := (i%2 == 1) != startRotY
		m.addOvalLink(cx, cy, cz, linkW*0.5, linkH*0.5, wireR, rotY)
	}
}

// addExtrudedPolyZ extrudes a 2D CCW star-shaped polygon along Z from z0 to z1.
func (m *mgsnMesh) addExtrudedPolyZ(poly [][2]float64, z0, z1 float64) {
	n := len(poly)
	if n < 3 || math.Abs(z1-z0) < 1e-6 {
		return
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	var cx, cy float64
	for _, p := range poly {
		cx += p[0]
		cy += p[1]
	}
	cx /= float64(n)
	cy /= float64(n)

	cFront := [3]float64{cx, cy, z1}
	cBack := [3]float64{cx, cy, z0}
	for i := 0; i < n; i++ {
		ni := (i + 1) % n
		p0 := poly[i]
		p1 := poly[ni]
		// Front face (+Z)
		m.addTri(cFront, [3]float64{p0[0], p0[1], z1}, [3]float64{p1[0], p1[1], z1},
			[2]float64{0.5, 0.5}, [2]float64{p0[0], p0[1]}, [2]float64{p1[0], p1[1]})
		// Back face (-Z)
		m.addTri(cBack, [3]float64{p1[0], p1[1], z0}, [3]float64{p0[0], p0[1], z0},
			[2]float64{0.5, 0.5}, [2]float64{p1[0], p1[1]}, [2]float64{p0[0], p0[1]})
		// Side quad
		edgeLen := math.Hypot(p1[0]-p0[0], p1[1]-p0[1])
		m.addQuad(
			[3]float64{p0[0], p0[1], z0},
			[3]float64{p1[0], p1[1], z0},
			[3]float64{p1[0], p1[1], z1},
			[3]float64{p0[0], p0[1], z1},
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, z1 - z0}, [2]float64{0, z1 - z0},
		)
	}
}

// addFramePolyZ extrudes a 2D closed border ring (outer & inner CCW polygons of equal length) along Z.
func (m *mgsnMesh) addFramePolyZ(outer, inner [][2]float64, z0, z1 float64) {
	n := len(outer)
	if n < 3 || len(inner) != n || math.Abs(z1-z0) < 1e-6 {
		return
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dz := z1 - z0
	for i := 0; i < n; i++ {
		ni := (i + 1) % n
		o0, o1 := outer[i], outer[ni]
		i0, i1 := inner[i], inner[ni]
		// Front face (+Z)
		m.addQuad(
			[3]float64{i0[0], i0[1], z1},
			[3]float64{o0[0], o0[1], z1},
			[3]float64{o1[0], o1[1], z1},
			[3]float64{i1[0], i1[1], z1},
			[2]float64{i0[0], i0[1]}, [2]float64{o0[0], o0[1]}, [2]float64{o1[0], o1[1]}, [2]float64{i1[0], i1[1]},
		)
		// Back face (-Z)
		m.addQuad(
			[3]float64{o0[0], o0[1], z0},
			[3]float64{i0[0], i0[1], z0},
			[3]float64{i1[0], i1[1], z0},
			[3]float64{o1[0], o1[1], z0},
			[2]float64{o0[0], o0[1]}, [2]float64{i0[0], i0[1]}, [2]float64{i1[0], i1[1]}, [2]float64{o1[0], o1[1]},
		)
		// Outer side wall
		oe := math.Hypot(o1[0]-o0[0], o1[1]-o0[1])
		m.addQuad(
			[3]float64{o0[0], o0[1], z0},
			[3]float64{o1[0], o1[1], z0},
			[3]float64{o1[0], o1[1], z1},
			[3]float64{o0[0], o0[1], z1},
			[2]float64{0, 0}, [2]float64{oe, 0}, [2]float64{oe, dz}, [2]float64{0, dz},
		)
		// Inner side wall
		ie := math.Hypot(i1[0]-i0[0], i1[1]-i0[1])
		m.addQuad(
			[3]float64{i1[0], i1[1], z0},
			[3]float64{i0[0], i0[1], z0},
			[3]float64{i0[0], i0[1], z1},
			[3]float64{i1[0], i1[1], z1},
			[2]float64{0, 0}, [2]float64{ie, 0}, [2]float64{ie, dz}, [2]float64{0, dz},
		)
	}
}

func mgsnDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mgsnCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgsnNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

// mgsnCubicBezier evaluates a 2D cubic Bezier curve in the XY plane at Z=z.
func mgsnCubicBezier(p0, p1, p2, p3 [2]float64, z float64, steps int) [][3]float64 {
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1 - t
		b0 := u * u * u
		b1 := 3 * u * u * t
		b2 := 3 * u * t * t
		b3 := t * t * t
		pts[i] = [3]float64{
			b0*p0[0] + b1*p1[0] + b2*p2[0] + b3*p3[0],
			b0*p0[1] + b1*p1[1] + b2*p2[1] + b3*p3[1],
			z,
		}
	}
	return pts
}

// mgsnVolute generates a tight spiral scroll curve in the XY plane.
func mgsnVolute(cx, cy, z, rStart, rEnd, angStart, angEnd float64, steps int) [][3]float64 {
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		r := rStart + (rEnd-rStart)*t
		ang := angStart + (angEnd-angStart)*t
		pts[i] = [3]float64{cx + r*math.Cos(ang), cy + r*math.Sin(ang), z}
	}
	return pts
}

// -----------------------------------------------------------------------------
// Shared Signboard / Ornament Helpers
// -----------------------------------------------------------------------------

func mgsnShieldPolygon(cx, cy, w, h, scale float64) [][2]float64 {
	hw := w * 0.5 * scale
	hh := h * 0.5 * scale
	// CCW heraldic shield profile: crested top, gently bowed shoulders, tapered bottom point.
	return [][2]float64{
		{cx, cy - hh},
		{cx + hw*0.58, cy - hh*0.66},
		{cx + hw*0.92, cy - hh*0.18},
		{cx + hw, cy + hh*0.42},
		{cx + hw*0.94, cy + hh*0.86},
		{cx + hw*0.45, cy + hh*0.98},
		{cx, cy + hh*1.04},
		{cx - hw*0.45, cy + hh*0.98},
		{cx - hw*0.94, cy + hh*0.86},
		{cx - hw, cy + hh*0.42},
		{cx - hw*0.92, cy - hh*0.18},
		{cx - hw*0.58, cy - hh*0.66},
	}
}

func mgsnOctagonPolygon(cx, cy, rx, ry float64) [][2]float64 {
	pts := make([][2]float64, 8)
	for i := 0; i < 8; i++ {
		ang := (float64(i) + 0.5) * (2 * math.Pi / 8)
		pts[i] = [2]float64{cx + rx*math.Cos(ang), cy + ry*math.Sin(ang)}
	}
	return pts
}

func mgsnAddLantern(p *mgsnParts, cx, yHook, cz, s float64) {
	// Short drop chain from bracket hook to lantern top ring.
	p.iron.addOvalLink(cx, yHook-0.025*s, cz, 0.018*s, 0.026*s, 0.005*s, false)
	p.iron.addOvalLink(cx, yHook-0.062*s, cz, 0.018*s, 0.026*s, 0.005*s, true)

	yTop := yHook - 0.09*s
	// Chimney cap & peaked hexagonal roof.
	p.iron.addCylY(cx, yTop-0.03*s, yTop, cz, 0.028*s, 0.018*s, 6)
	p.iron.addCylY(cx, yTop-0.11*s, yTop-0.03*s, cz, 0.125*s, 0.032*s, 6)
	p.iron.addCylY(cx, yTop-0.125*s, yTop-0.11*s, cz, 0.132*s, 0.132*s, 6)

	// Lantern glass chamber.
	yCageTop := yTop - 0.125*s
	yCageBot := yTop - 0.325*s
	p.glow.addCylY(cx, yCageBot+0.012*s, yCageTop-0.008*s, cz, 0.078*s, 0.095*s, 6)

	// 6 wrought-iron vertical cage ribs.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		rTop, rBot := 0.106*s, 0.088*s
		pts := [][3]float64{
			{cx + rTop*ca, yCageTop, cz + rTop*sa},
			{cx + rBot*ca, yCageBot, cz + rBot*sa},
		}
		p.iron.addTube(pts, 0.0075*s, 6, false)
	}

	// Bottom housing & finial drop.
	p.iron.addCylY(cx, yCageBot-0.018*s, yCageBot, cz, 0.098*s, 0.102*s, 6)
	p.iron.addCylY(cx, yCageBot-0.055*s, yCageBot-0.018*s, cz, 0.022*s, 0.085*s, 6)
	p.iron.addSphere(cx, yCageBot-0.068*s, cz, 0.018*s, 0.022*s, 0.018*s, 8, 6)
}

func mgsnAddHorseshoe(m *mgsnMesh, cx, cy, cz, r, wireR float64) {
	const steps = 14
	pts := make([][3]float64, steps+1)
	// U-shaped open-top or open-bottom horseshoe (open at bottom for hanging charm).
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := -0.25*math.Pi + t*1.50*math.Pi
		pts[i] = [3]float64{cx + r*math.Cos(ang), cy + r*math.Sin(ang), cz}
	}
	m.addTube(pts, wireR, 7, false)
	// Heels at the two open tips.
	m.addBox(pts[0][0], pts[0][1]-wireR*0.6, cz, wireR*2.4, wireR*1.6, wireR*2.2)
	m.addBox(pts[steps][0], pts[steps][1]-wireR*0.6, cz, wireR*2.4, wireR*1.6, wireR*2.2)
}

// -----------------------------------------------------------------------------
// Style 1: Tavern — Ornate Wrought-Iron Scroll Bracket + Shield Oak Sign + Brass Tankard + Lantern
// -----------------------------------------------------------------------------

func mgsnBuildTavern(p *mgsnParts, w, d, h float64, rng *mgsnRNG) {
	barY := h * 0.84
	barLen := d
	plateH := h * 0.68
	plateCY := barY - plateH*0.26
	plateW := 0.085
	plateT := 0.028

	// 1. Wall mounting backplate & forged diamond finials at X=0.
	p.iron.addBox(plateT*0.5, plateCY, 0, plateT, plateH, plateW)
	p.iron.addBoxRot(plateT*0.5, plateCY+plateH*0.5+0.032, 0, plateT*0.9, 0.056, 0.056, math.Pi*0.25, 0, 0)
	p.iron.addBoxRot(plateT*0.5, plateCY-plateH*0.5-0.032, 0, plateT*0.9, 0.056, 0.056, math.Pi*0.25, 0, 0)
	// Four domed mounting bolts on the wall plate.
	for _, fy := range []float64{-0.40, -0.15, 0.18, 0.40} {
		p.iron.addSphere(plateT+0.008, plateCY+plateH*fy, 0, 0.014, 0.015, 0.015, 8, 6)
	}

	// 2. Main horizontal wrought-iron bracket bar & spear finial.
	barR := 0.018
	p.iron.addBox(barLen*0.5, barY, 0, barLen, barR*2.0, barR*1.8)
	// Outer decorative spearhead finial.
	p.iron.addCylX(barLen, barLen+0.085, barY, 0, barR*1.4, 0.003, 8)
	p.iron.addSphere(barLen-0.01, barY, 0, 0.026, 0.026, 0.026, 10, 8)

	// Upper decorative S-scroll crest sitting atop the horizontal bar.
	upperCurve := mgsnCubicBezier(
		[2]float64{plateT, barY + plateH*0.22},
		[2]float64{barLen * 0.28, barY + h*0.18},
		[2]float64{barLen * 0.56, barY + h*0.02},
		[2]float64{barLen * 0.80, barY + barR},
		0, 18,
	)
	p.iron.addTube(upperCurve, 0.011, 8, false)
	p.iron.addTube(mgsnVolute(barLen*0.20, barY+h*0.085, 0, 0.055, 0.012, 0, 2.2*math.Pi, 18), 0.009, 7, false)
	p.iron.addTube(mgsnVolute(barLen*0.64, barY+h*0.048, 0, 0.042, 0.010, math.Pi, -1.1*math.Pi, 16), 0.009, 7, false)

	// Lower sweeping C-scroll diagonal support brace from wall plate to bracket arm.
	lowerCurve := mgsnCubicBezier(
		[2]float64{plateT, plateCY - plateH*0.42},
		[2]float64{barLen * 0.14, plateCY - plateH*0.10},
		[2]float64{barLen * 0.24, barY - h*0.12},
		[2]float64{barLen * 0.44, barY - barR},
		0, 18,
	)
	p.iron.addTube(lowerCurve, 0.013, 8, false)
	p.iron.addTube(mgsnVolute(barLen*0.14, barY-h*0.20, 0, 0.052, 0.012, -math.Pi*0.5, 1.8*math.Pi, 16), 0.009, 7, false)

	// 3. Shield-shaped oak signboard suspended on twin iron chains.
	signCX := barLen * 0.49
	signW := w
	signH := h * 0.54
	signTopY := barY - h*0.15
	signCY := signTopY - signH*0.5
	boardT := 0.048

	// Twin suspension collars and chains.
	chainSpan := signW * 0.56
	for _, side := range []float64{-0.5, 0.5} {
		cx := signCX + side*chainSpan
		p.iron.addBox(cx, barY, 0, 0.034, barR*2.8, barR*2.6)
		p.iron.addOvalLink(cx, barY-0.032, 0, 0.018, 0.022, 0.006, false)
		p.iron.addChain(cx, 0, barY-0.055, signTopY+0.018, 0.032, 0.048, 0.0065, false)
		// Top iron shackle clamped to the shield crest.
		p.iron.addBox(cx, signTopY-0.012, 0, 0.034, 0.052, boardT+0.022)
		p.iron.addSphere(cx, signTopY-0.020, boardT*0.5+0.014, 0.009, 0.009, 0.009, 7, 5)
		p.iron.addSphere(cx, signTopY-0.020, -(boardT*0.5 + 0.014), 0.009, 0.009, 0.009, 7, 5)
	}

	// Main oak shield body + subtle vertical plank seam grooves via layered slats.
	shieldOuter := mgsnShieldPolygon(signCX, signCY, signW, signH, 1.0)
	p.wood.addExtrudedPolyZ(shieldOuter, -boardT*0.5, boardT*0.5)

	// Vertical plank rib strips across the shield interior for tactile oak board relief.
	plankCount := 5
	plankW := (signW * 0.72) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := signCX - signW*0.36 + (float64(i)+0.5)*plankW
		jitter := rng.rangeF(-0.002, 0.002)
		distRatio := math.Abs(px-signCX) / (signW * 0.5)
		ph := signH * (0.80 - 0.24*distRatio*distRatio)
		p.wood.addBox(px, signCY+0.03*signH, 0, plankW*0.86, ph, boardT+0.006+jitter)
	}

	// Painted burgundy border frame around the shield on both faces.
	shieldTrimOuter := mgsnShieldPolygon(signCX, signCY, signW, signH, 0.96)
	shieldTrimInner := mgsnShieldPolygon(signCX, signCY, signW, signH, 0.84)
	p.trim.addFramePolyZ(shieldTrimOuter, shieldTrimInner, boardT*0.5-0.002, boardT*0.5+0.014)
	p.trim.addFramePolyZ(shieldTrimOuter, shieldTrimInner, -(boardT*0.5 + 0.014), -(boardT*0.5 - 0.002))

	// Forged iron edge reinforcing straps & corner rivets around the shield.
	for _, idx := range []int{0, 3, 5, 7, 9} {
		pt := shieldOuter[idx]
		p.iron.addBox(pt[0], pt[1], 0, 0.055, 0.045, boardT+0.022)
		p.iron.addSphere(pt[0], pt[1], boardT*0.5+0.015, 0.008, 0.008, 0.008, 7, 5)
		p.iron.addSphere(pt[0], pt[1], -(boardT*0.5 + 0.015), 0.008, 0.008, 0.008, 7, 5)
	}

	// 4. Sculpted Brass Tankard / Mug Relief Emblem on both +Z and -Z faces.
	emblemScale := math.Min(signW, signH) * 0.56
	for _, zSign := range []float64{1.0, -1.0} {
		zBase := zSign * (boardT*0.5 + 0.020)
		// Flared brass base rim.
		p.brass.addCylY(signCX-0.03*emblemScale, signCY-0.38*emblemScale, signCY-0.31*emblemScale, zBase, 0.24*emblemScale, 0.21*emblemScale, 14)
		// Tapered brass tankard body.
		p.brass.addCylY(signCX-0.03*emblemScale, signCY-0.31*emblemScale, signCY+0.24*emblemScale, zBase, 0.21*emblemScale, 0.175*emblemScale, 14)
		// Upper and lower barrel hoop bands.
		p.brass.addCylY(signCX-0.03*emblemScale, signCY-0.18*emblemScale, signCY-0.12*emblemScale, zBase, 0.222*emblemScale, 0.218*emblemScale, 14)
		p.brass.addCylY(signCX-0.03*emblemScale, signCY+0.12*emblemScale, signCY+0.18*emblemScale, zBase, 0.198*emblemScale, 0.194*emblemScale, 14)
		// Curved D-shaped tankard handle.
		handlePts := mgsnCubicBezier(
			[2]float64{signCX + 0.13*emblemScale, signCY + 0.16*emblemScale},
			[2]float64{signCX + 0.36*emblemScale, signCY + 0.16*emblemScale},
			[2]float64{signCX + 0.36*emblemScale, signCY - 0.24*emblemScale},
			[2]float64{signCX + 0.15*emblemScale, signCY - 0.24*emblemScale},
			zBase, 14,
		)
		p.brass.addTube(handlePts, 0.032*emblemScale, 8, false)
		// Sculpted frothy ivory foam crown overflowing the mug rim.
		foamY := signCY + 0.26*emblemScale
		p.accent.addSphere(signCX-0.03*emblemScale, foamY+0.03*emblemScale, zBase, 0.16*emblemScale, 0.11*emblemScale, 0.11*emblemScale, 10, 8)
		p.accent.addSphere(signCX-0.14*emblemScale, foamY, zBase, 0.095*emblemScale, 0.085*emblemScale, 0.09*emblemScale, 8, 6)
		p.accent.addSphere(signCX+0.09*emblemScale, foamY+0.01*emblemScale, zBase, 0.095*emblemScale, 0.085*emblemScale, 0.09*emblemScale, 8, 6)
		// Foam drip down the side.
		p.accent.addSphere(signCX-0.15*emblemScale, foamY-0.09*emblemScale, zBase+zSign*0.06*emblemScale, 0.042*emblemScale, 0.075*emblemScale, 0.042*emblemScale, 8, 6)
	}

	// 5. Hanging Glass Lantern at outer bracket tip.
	lanternX := barLen * 0.90
	p.iron.addBox(lanternX, barY, 0, 0.032, barR*2.8, barR*2.6)
	mgsnAddLantern(p, lanternX, barY-barR, 0, math.Min(1.0, h/1.45))
}

// -----------------------------------------------------------------------------
// Style 2: Smithy — Timber Post & Iron Brace + Anvil & Crossed Hammers + Horseshoes
// -----------------------------------------------------------------------------

func mgsnBuildSmithy(p *mgsnParts, w, d, h float64, rng *mgsnRNG) {
	postW := 0.15
	postX := postW * 0.5
	postH := h
	beamY := h * 0.85
	beamLen := d

	// 1. Grounded heavy timber guild post with chamfered plinth shoe & cap.
	p.wood.addBox(postX, postH*0.5, 0, postW, postH, postW)
	// Iron base anchor shoe & rivets.
	p.iron.addBox(postX, 0.11, 0, postW+0.032, 0.22, postW+0.032)
	p.iron.addBox(postX, 0.025, 0, postW+0.12, 0.05, postW+0.12)
	// Pitched timber post cap & iron finial spike.
	p.wood.addBox(postX, postH+0.025, 0, postW+0.05, 0.05, postW+0.05)
	p.iron.addCylY(postX, postH+0.05, postH+0.16, 0, 0.045, 0.005, 6)

	// Heavy iron collar bands around the post.
	for _, fy := range []float64{0.35, 0.62, 0.85} {
		p.iron.addBox(postX, postH*fy, 0, postW+0.024, 0.048, postW+0.024)
	}

	// 2. Heavy timber crossbeam + iron reinforcing straps + diagonal knee brace.
	beamT := 0.095
	p.wood.addBox(postX+beamLen*0.5, beamY, 0, beamLen, beamT, beamT)
	// Iron top & bottom reinforcement straps along the crossbeam.
	p.iron.addBox(postX+beamLen*0.5, beamY+beamT*0.5+0.008, 0, beamLen+0.02, 0.016, beamT+0.012)
	p.iron.addBox(postX+beamLen*0.5, beamY-beamT*0.5-0.008, 0, beamLen+0.02, 0.016, beamT+0.012)
	// Forged scroll end-cap at outer tip of crossbeam.
	tipX := postX + beamLen
	p.iron.addBox(tipX+0.012, beamY, 0, 0.024, beamT+0.04, beamT+0.02)
	p.iron.addTube(mgsnVolute(tipX+0.055, beamY+0.02, 0, 0.055, 0.012, math.Pi, -0.9*math.Pi, 16), 0.011, 7, false)

	// Angled timber knee brace & forged iron gusset strut.
	braceLen := math.Min(beamLen*0.42, h*0.26)
	braceMidX := postX + postW*0.5 + braceLen*0.36
	braceMidY := beamY - beamT*0.5 - braceLen*0.36
	p.wood.addBoxRot(braceMidX, braceMidY, 0, braceLen, 0.075, 0.075, 0, 0, math.Pi*0.25)
	p.iron.addBoxRot(braceMidX, braceMidY, 0, braceLen*0.86, 0.022, 0.092, 0, 0, math.Pi*0.25)

	// 3. Rugged blacksmith signboard suspended on twin heavy chains.
	signCX := postX + beamLen*0.52
	signW := w
	signH := math.Min(h*0.34, w*0.74)
	signTopY := beamY - beamT*0.5 - 0.19
	signCY := signTopY - signH*0.5
	boardT := 0.056

	chainSpan := signW * 0.62
	for _, side := range []float64{-0.5, 0.5} {
		cx := signCX + side*chainSpan
		p.iron.addBox(cx, beamY, 0, 0.045, beamT+0.036, beamT+0.032)
		p.iron.addChain(cx, 0, beamY-beamT*0.5-0.025, signTopY+0.022, 0.038, 0.056, 0.008, false)
		p.iron.addBox(cx, signTopY-0.01, 0, 0.046, 0.058, boardT+0.026)
	}

	// Horizontal oak planks with notched-corner silhouette.
	plankCount := 4
	plankH := signH / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		py := signCY - signH*0.5 + (float64(i)+0.5)*plankH
		jitter := rng.rangeF(-0.0025, 0.0025)
		p.wood.addBox(signCX, py, 0, signW, plankH*0.90, boardT+jitter)
	}
	// Recessed dark charcoal painted center panel on both faces.
	p.trim.addBox(signCX, signCY, boardT*0.5+0.004, signW*0.86, signH*0.80, 0.010)
	p.trim.addBox(signCX, signCY, -(boardT*0.5 + 0.004), signW*0.86, signH*0.80, 0.010)

	// Heavy forged-iron perimeter banding & corner gussets.
	frameT := 0.034
	p.iron.addBox(signCX, signCY+signH*0.5, 0, signW+0.03, frameT, boardT+0.022)
	p.iron.addBox(signCX, signCY-signH*0.5, 0, signW+0.03, frameT, boardT+0.022)
	p.iron.addBox(signCX-signW*0.5, signCY, 0, frameT, signH+0.03, boardT+0.022)
	p.iron.addBox(signCX+signW*0.5, signCY, 0, frameT, signH+0.03, boardT+0.022)
	for _, sx := range []float64{-0.5, 0.5} {
		for _, sy := range []float64{-0.5, 0.5} {
			rx := signCX + sx*(signW*0.46)
			ry := signCY + sy*(signH*0.44)
			p.iron.addBox(rx, ry, 0, 0.072, 0.068, boardT+0.028)
			p.brass.addSphere(rx, ry, boardT*0.5+0.018, 0.010, 0.010, 0.010, 8, 6)
			p.brass.addSphere(rx, ry, -(boardT*0.5 + 0.018), 0.010, 0.010, 0.010, 8, 6)
		}
	}

	// 4. Sculpted Forged-Iron Anvil & Crossed-Hammer Relief Emblem (Front & Back).
	es := math.Min(signW, signH) * 0.72
	for _, zSign := range []float64{1.0, -1.0} {
		zBase := zSign * (boardT*0.5 + 0.026)

		// Crossed blacksmith hammers behind the anvil.
		for _, ang := range []float64{0.62, -0.62} {
			p.wood.addBoxRot(signCX, signCY+0.08*es, zBase-zSign*0.008, 0.036*es, 0.58*es, 0.024*es, 0, 0, ang)
			// Heavy chamfered steel hammerhead at the upper tip of each handle.
			hx := signCX - math.Sin(ang)*0.24*es
			hy := signCY + 0.08*es + math.Cos(ang)*0.24*es
			p.accent.addBoxRot(hx, hy, zBase, 0.16*es, 0.078*es, 0.056*es, 0, 0, ang)
		}

		// Sculpted London-pattern anvil in foreground relief.
		ay := signCY - 0.10*es
		// Stepped anvil base & flared feet.
		p.iron.addBox(signCX, ay-0.15*es, zBase+zSign*0.014, 0.42*es, 0.07*es, 0.052*es)
		p.iron.addBox(signCX, ay-0.09*es, zBase+zSign*0.014, 0.30*es, 0.07*es, 0.048*es)
		// Narrowed waist.
		p.iron.addBox(signCX, ay-0.01*es, zBase+zSign*0.014, 0.20*es, 0.11*es, 0.046*es)
		// Wide flat anvil face & heel.
		p.iron.addBox(signCX+0.05*es, ay+0.09*es, zBase+zSign*0.016, 0.36*es, 0.11*es, 0.056*es)
		// Burnished steel striking face highlight strip on top of anvil.
		p.accent.addBox(signCX+0.05*es, ay+0.15*es, zBase+zSign*0.018, 0.37*es, 0.024*es, 0.060*es)
		// Tapered conical bick / horn projecting to the left.
		p.iron.addCylX(signCX-0.36*es, signCX-0.12*es, ay+0.10*es, zBase+zSign*0.016, 0.010*es, 0.054*es, 10)
	}

	// 5. Hanging Forged-Iron Horseshoe Accents beneath the signboard corners.
	for _, side := range []float64{-0.36, 0.36} {
		hx := signCX + side*signW
		hy := signCY - signH*0.5 - 0.02
		p.iron.addOvalLink(hx, hy, 0, 0.016, 0.022, 0.0055, true)
		mgsnAddHorseshoe(p.iron, hx, hy-0.075, 0, 0.056, 0.010)
	}

	// 6. Caged Forge-Ember Lantern suspended from the outer end of the crossbeam.
	lanternX := postX + beamLen*0.92
	mgsnAddLantern(p, lanternX, beamY-beamT*0.5, 0, 0.78)
}

// -----------------------------------------------------------------------------
// Style 3: Apothecary — Bronze Filigree Bracket + Octagonal Plaque + Glowing Potion Flask
// -----------------------------------------------------------------------------

func mgsnBuildApothecary(p *mgsnParts, w, d, h float64, rng *mgsnRNG) {
	barY := h * 0.84
	barLen := d
	plateH := h * 0.64
	plateCY := barY - plateH*0.28
	plateT := 0.024

	// 1. Scalloped wall mount backplate with bronze rosettes.
	p.iron.addBox(plateT*0.5, plateCY, 0, plateT, plateH, 0.082)
	p.brass.addCylX(plateT, plateT+0.016, plateCY+plateH*0.36, 0, 0.032, 0.024, 10)
	p.brass.addCylX(plateT, plateT+0.016, plateCY-plateH*0.36, 0, 0.032, 0.024, 10)
	p.brass.addSphere(plateT+0.018, plateCY+plateH*0.36, 0, 0.012, 0.012, 0.012, 8, 6)
	p.brass.addSphere(plateT+0.018, plateCY-plateH*0.36, 0, 0.012, 0.012, 0.012, 8, 6)

	// 2. Arched wrought-iron bracket arm + curled bronze filigree scrollwork.
	archPts := mgsnCubicBezier(
		[2]float64{plateT, barY - 0.02},
		[2]float64{barLen * 0.30, barY + 0.05},
		[2]float64{barLen * 0.70, barY + 0.04},
		[2]float64{barLen, barY - 0.01},
		0, 18,
	)
	p.iron.addTube(archPts, 0.014, 8, false)

	// Upper & lower bronze filigree spirals.
	p.brass.addTube(mgsnVolute(barLen*0.24, barY+0.11, 0, 0.068, 0.012, -0.2*math.Pi, 2.3*math.Pi, 20), 0.009, 7, false)
	p.brass.addTube(mgsnVolute(barLen*0.54, barY+0.095, 0, 0.054, 0.010, math.Pi, -1.2*math.Pi, 18), 0.0085, 7, false)
	lowerBrace := mgsnCubicBezier(
		[2]float64{plateT, plateCY - plateH*0.40},
		[2]float64{barLen * 0.16, plateCY - plateH*0.08},
		[2]float64{barLen * 0.24, barY - h*0.10},
		[2]float64{barLen * 0.42, barY + 0.01},
		0, 18,
	)
	p.iron.addTube(lowerBrace, 0.011, 8, false)
	p.brass.addTube(mgsnVolute(barLen*0.15, barY-h*0.18, 0, 0.056, 0.011, -0.4*math.Pi, 2.0*math.Pi, 18), 0.0085, 7, false)

	// Crescent moon finial at outer tip of the apothecary bracket.
	moonCX := barLen + 0.055
	moonCY := barY + 0.025
	crescentPts := make([][3]float64, 15)
	for i := 0; i <= 14; i++ {
		t := float64(i) / 14.0
		ang := -0.70*math.Pi + t*1.40*math.Pi
		crescentPts[i] = [3]float64{moonCX + 0.065*math.Cos(ang), moonCY + 0.065*math.Sin(ang), 0}
	}
	p.brass.addTube(crescentPts, 0.010, 7, false)

	// 3. Octagonal Wooden Plaque suspended by twin chains & ornamental hanger yoke.
	signCX := barLen * 0.49
	rx := w * 0.5
	ry := math.Min(h*0.29, w*0.52)
	signTopY := barY - h*0.16
	signCY := signTopY - ry
	boardT := 0.044

	chainSpan := rx * 1.04
	for _, side := range []float64{-0.5, 0.5} {
		cx := signCX + side*chainSpan
		p.brass.addSphere(cx, barY+0.025, 0, 0.022, 0.022, 0.022, 8, 6)
		p.brass.addChain(cx, 0, barY-0.01, signTopY+0.015, 0.026, 0.040, 0.0055, false)
		p.brass.addBox(cx, signTopY-0.01, 0, 0.032, 0.042, boardT+0.020)
	}
	// Decorative curved bronze crest yoke over the octagon top edge.
	yokePts := mgsnCubicBezier(
		[2]float64{signCX - chainSpan*0.5, signTopY + 0.005},
		[2]float64{signCX - chainSpan*0.25, signTopY + 0.065},
		[2]float64{signCX + chainSpan*0.25, signTopY + 0.065},
		[2]float64{signCX + chainSpan*0.5, signTopY + 0.005},
		0, 14,
	)
	p.brass.addTube(yokePts, 0.009, 7, false)

	// Octagonal aged walnut plaque body.
	jitterT := rng.rangeF(-0.002, 0.002)
	octOuter := mgsnOctagonPolygon(signCX, signCY, rx, ry)
	p.wood.addExtrudedPolyZ(octOuter, -(boardT*0.5 + jitterT), boardT*0.5+jitterT)

	// Deep indigo-teal recessed octagonal field & burnished bronze molding on both faces.
	octMid := mgsnOctagonPolygon(signCX, signCY, rx*0.92, ry*0.92)
	octInner := mgsnOctagonPolygon(signCX, signCY, rx*0.80, ry*0.80)
	p.brass.addFramePolyZ(octMid, octInner, boardT*0.5, boardT*0.5+0.015)
	p.brass.addFramePolyZ(octMid, octInner, -(boardT*0.5 + 0.015), -boardT*0.5)
	p.trim.addExtrudedPolyZ(octInner, boardT*0.5-0.002, boardT*0.5+0.007)
	p.trim.addExtrudedPolyZ(octInner, -(boardT*0.5 + 0.007), -(boardT*0.5 - 0.002))

	// Eight bronze filigree corner studs around the octagon perimeter.
	for _, pt := range octOuter {
		p.brass.addSphere(pt[0], pt[1], boardT*0.5+0.012, 0.012, 0.012, 0.012, 8, 6)
		p.brass.addSphere(pt[0], pt[1], -(boardT*0.5 + 0.012), 0.012, 0.012, 0.012, 8, 6)
	}

	// 4. Sculpted Glowing Emerald Potion-Flask Relief on both +Z and -Z faces.
	fs := math.Min(rx, ry) * 1.15
	for _, zSign := range []float64{1.0, -1.0} {
		zBase := zSign * (boardT*0.5 + 0.022)
		// Glowing spherical emerald potion flask belly.
		p.glow.addSphere(signCX, signCY-0.14*fs, zBase+zSign*0.02*fs, 0.28*fs, 0.27*fs, 0.14*fs, 14, 10)
		// Narrow glass neck & flared lip.
		p.glow.addCylY(signCX, signCY+0.08*fs, signCY+0.30*fs, zBase+zSign*0.02*fs, 0.095*fs, 0.082*fs, 12)
		p.glow.addCylY(signCX, signCY+0.28*fs, signCY+0.33*fs, zBase+zSign*0.02*fs, 0.125*fs, 0.130*fs, 12)
		// Tapered cork stopper.
		p.wood.addCylY(signCX, signCY+0.33*fs, signCY+0.44*fs, zBase+zSign*0.02*fs, 0.072*fs, 0.088*fs, 10)
		// Decorative bronze filigree neck collar & waist band hugging the flask.
		p.brass.addCylY(signCX, signCY+0.12*fs, signCY+0.17*fs, zBase+zSign*0.02*fs, 0.115*fs, 0.115*fs, 12)
		p.brass.addCylY(signCX, signCY-0.17*fs, signCY-0.12*fs, zBase+zSign*0.02*fs, 0.295*fs, 0.295*fs, 14)

		// Flanking alchemy diamond star accents left & right of the flask.
		for _, sx := range []float64{-0.46, 0.46} {
			p.accent.addBoxRot(signCX+sx*fs, signCY+0.08*fs, zBase, 0.075*fs, 0.075*fs, 0.020*fs, 0, 0, math.Pi*0.25)
			p.accent.addSphere(signCX+sx*fs, signCY-0.14*fs, zBase, 0.028*fs, 0.028*fs, 0.018*fs, 8, 6)
		}
	}

	// 5. Hanging Glowing Emerald Vial Drop under the outer bracket tip.
	vialX := barLen * 0.91
	vialTop := barY - 0.02
	p.brass.addChain(vialX, 0, vialTop, vialTop-0.11, 0.022, 0.032, 0.0045, false)
	p.brass.addCylY(vialX, vialTop-0.16, vialTop-0.11, 0, 0.036, 0.014, 8)
	p.glow.addSphere(vialX, vialTop-0.23, 0, 0.056, 0.072, 0.056, 10, 8)
	p.brass.addCylY(vialX, vialTop-0.25, vialTop-0.21, 0, 0.062, 0.062, 8)
	p.brass.addCylY(vialX, vialTop-0.33, vialTop-0.29, 0, 0.006, 0.032, 8)
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mgsnBuild(opts mgsnOptions) (*scenemodel.Built, mgsnReport, error) {
	if !mgsnValidStyle(opts.Style) {
		return nil, mgsnReport{}, fmt.Errorf("gen mesh guildsign: invalid style %q", opts.Style)
	}
	w, d, h := mgsnResolveDims(opts)
	rng := mgsnNewRNG(opts.Seed)
	pal := mgsnPaletteForStyle(opts.Style, opts.Lit)
	partsBuf := mgsnNewParts()

	switch opts.Style {
	case "smithy":
		mgsnBuildSmithy(partsBuf, w, d, h, rng)
	case "apothecary":
		mgsnBuildApothecary(partsBuf, w, d, h, rng)
	default:
		mgsnBuildTavern(partsBuf, w, d, h, rng)
	}

	entries := []struct {
		name string
		sub  *mgsnMesh
		spec mgsnMatSpec
	}{
		{"iron_forged", partsBuf.iron, pal.iron},
		{"wood_oak", partsBuf.wood, pal.wood},
		{"metal_brass", partsBuf.brass, pal.brass},
		{"paint_trim", partsBuf.trim, pal.trim},
		{"glow_emissive", partsBuf.glow, pal.glow},
		{"accent_detail", partsBuf.accent, pal.accent},
	}

	// Ground cleanly on y=0.
	minY := math.Inf(1)
	for _, e := range entries {
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	yOff := float32(minY)
	for _, e := range entries {
		for i := range e.sub.positions {
			e.sub.positions[i].Y -= yOff
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1,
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
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("guildsign")
	if err := root.AddChild(node); err != nil {
		return nil, mgsnReport{}, fmt.Errorf("gen mesh guildsign: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"guildsign": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "guildsign",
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

	rep := mgsnReport{
		Style:     opts.Style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgsnCleanVec3(bMin),
		BoundsMax: mgsnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgsnCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mgsnWriteGLB(outPath string, opts mgsnOptions) (mgsnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgsnReport{}, errors.New("gen mesh guildsign: output path is required")
	}

	built, rep, err := mgsnBuild(opts)
	if err != nil {
		return mgsnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgsnReport{}, fmt.Errorf("gen mesh guildsign: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgsnReport{}, fmt.Errorf("gen mesh guildsign: mkdir: %w", err)
	}
	if err := mgsnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgsnReport{}, fmt.Errorf("gen mesh guildsign: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgsnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshguildsign-*.tmp")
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
