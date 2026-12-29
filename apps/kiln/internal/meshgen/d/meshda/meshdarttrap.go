package meshda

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

var MeshdarttrapCommand = &clikit.Command{
	Name:    "meshdarttrap",
	Summary: "Generate procedural dungeon wall dart, arrow-slit volley, and mechanical sawblade trap GLBs (temple, arrow, saw)",
	Define:  mdrtpDefine,
}

const (
	mdrtpDefaultStyle  = "temple"
	mdrtpDefaultWidth  = 1.6
	mdrtpDefaultDepth  = 1.2
	mdrtpDefaultHeight = 2.0
	mdrtpDefaultSeed   = int64(1)

	mdrtpMinWidth  = 0.6
	mdrtpMaxWidth  = 6.0
	mdrtpMinDepth  = 0.4
	mdrtpMaxDepth  = 5.0
	mdrtpMinHeight = 0.8
	mdrtpMaxHeight = 6.0

	mdrtpCylSegs = 14
)

type mdrtpOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Trigger bool
	Armed   bool
	Glow    bool
	Seed    int64
}

type mdrtpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Trigger   bool       `json:"trigger"`
	Armed     bool       `json:"armed"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdrtpResult struct {
	clikit.Result
	mdrtpReport
}

func mdrtpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		trigger bool
		armed   bool
		glow    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdrtpDefaultStyle, "trap `style`: temple, arrow, or saw")
	fs.Float64Var(&width, "width", mdrtpDefaultWidth, "wall trap `width` in meters (0.6..6.0)")
	fs.Float64Var(&depth, "depth", mdrtpDefaultDepth, "overall trap `depth` including floor trigger or blade track in meters (0.4..5.0)")
	fs.Float64Var(&height, "height", mdrtpDefaultHeight, "wall block `height` in meters (0.8..6.0)")
	fs.BoolVar(&trigger, "trigger", true, "include floor pressure plate, tripwire assembly, or extended blade floor track")
	fs.BoolVar(&armed, "armed", true, "include protruding poison darts, loaded steel bolts, or extended spinning sawblade")
	fs.BoolVar(&glow, "lit", true, "illuminate glowing poison tips and warning/runic indicator accents")
	fs.Int64Var(&seed, "seed", mdrtpDefaultSeed, "deterministic PRNG `seed` for masonry relief and dart stagger variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh darttrap takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh darttrap needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mdrtpValidStyle(style) {
			return clikit.Usagef("-style must be temple, arrow, or saw, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mdrtpMinWidth || width > mdrtpMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mdrtpMinWidth, mdrtpMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdrtpMinDepth || depth > mdrtpMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mdrtpMinDepth, mdrtpMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mdrtpMinHeight || height > mdrtpMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mdrtpMinHeight, mdrtpMaxHeight, height)
		}

		opts := mdrtpOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Trigger: trigger,
			Armed:   armed,
			Glow:    glow,
			Seed:    seed,
		}

		rep, err := mdrtpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdrtpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdarttrap"},
			mdrtpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, trigger=%t, armed=%t, glow=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Trigger, rep.Armed, rep.Glow, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdrtpValidStyle(style string) bool {
	switch style {
	case "temple", "arrow", "saw":
		return true
	default:
		return false
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mdrtpRNG struct {
	state uint64
}

func mdrtpNewRNG(seed int64) *mdrtpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdrtpRNG{state: s}
}

func (r *mdrtpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdrtpRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mdrtpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mdrtpMatSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mdrtpPalette struct {
	stone     mdrtpMatSpec
	stoneTrim mdrtpMatSpec
	organic   mdrtpMatSpec
	bronze    mdrtpMatSpec
	iron      mdrtpMatSpec
	steel     mdrtpMatSpec
	accent    mdrtpMatSpec
}

func mdrtpPaletteForStyle(style string, glow bool) mdrtpPalette {
	switch style {
	case "arrow":
		accEmissive := [3]float32{0, 0, 0}
		if glow {
			accEmissive = [3]float32{0.32, 1.35, 0.24}
		}
		return mdrtpPalette{
			stone:     mdrtpMatSpec{name: "dungeon_ashlar", color: [3]float32{0.30, 0.31, 0.33}, roughness: 0.88, metallic: 0.0},
			stoneTrim: mdrtpMatSpec{name: "recessed_stone", color: [3]float32{0.15, 0.16, 0.18}, roughness: 0.92, metallic: 0.0},
			organic:   mdrtpMatSpec{name: "seasoned_oak", color: [3]float32{0.40, 0.27, 0.16}, roughness: 0.72, metallic: 0.0},
			bronze:    mdrtpMatSpec{name: "aged_brass", color: [3]float32{0.64, 0.50, 0.26}, roughness: 0.38, metallic: 0.84},
			iron:      mdrtpMatSpec{name: "forged_iron", color: [3]float32{0.19, 0.20, 0.22}, roughness: 0.46, metallic: 0.82},
			steel:     mdrtpMatSpec{name: "honed_steel", color: [3]float32{0.78, 0.81, 0.85}, roughness: 0.20, metallic: 0.94},
			accent:    mdrtpMatSpec{name: "venom_accent", color: [3]float32{0.22, 0.84, 0.20}, emissive: accEmissive, roughness: 0.26, metallic: 0.06},
		}
	case "saw":
		accEmissive := [3]float32{0, 0, 0}
		if glow {
			accEmissive = [3]float32{0.38, 1.45, 0.26}
		}
		return mdrtpPalette{
			stone:     mdrtpMatSpec{name: "dwarven_basalt", color: [3]float32{0.26, 0.27, 0.30}, roughness: 0.84, metallic: 0.04},
			stoneTrim: mdrtpMatSpec{name: "slot_recess_stone", color: [3]float32{0.12, 0.13, 0.15}, roughness: 0.92, metallic: 0.0},
			organic:   mdrtpMatSpec{name: "track_slate", color: [3]float32{0.18, 0.19, 0.21}, roughness: 0.78, metallic: 0.12},
			bronze:    mdrtpMatSpec{name: "dwarven_bronze", color: [3]float32{0.69, 0.51, 0.25}, roughness: 0.34, metallic: 0.88},
			iron:      mdrtpMatSpec{name: "forged_iron", color: [3]float32{0.20, 0.21, 0.24}, roughness: 0.42, metallic: 0.86},
			steel:     mdrtpMatSpec{name: "saw_steel", color: [3]float32{0.82, 0.85, 0.89}, roughness: 0.18, metallic: 0.96},
			accent:    mdrtpMatSpec{name: "hazard_glow", color: [3]float32{0.26, 0.92, 0.24}, emissive: accEmissive, roughness: 0.22, metallic: 0.08},
		}
	default: // temple
		accEmissive := [3]float32{0, 0, 0}
		if glow {
			accEmissive = [3]float32{0.28, 1.50, 0.22}
		}
		return mdrtpPalette{
			stone:     mdrtpMatSpec{name: "temple_sandstone", color: [3]float32{0.62, 0.54, 0.40}, roughness: 0.88, metallic: 0.0},
			stoneTrim: mdrtpMatSpec{name: "carved_recess_stone", color: [3]float32{0.34, 0.30, 0.23}, roughness: 0.92, metallic: 0.0},
			organic:   mdrtpMatSpec{name: "temple_moss", color: [3]float32{0.22, 0.35, 0.17}, roughness: 0.90, metallic: 0.0},
			bronze:    mdrtpMatSpec{name: "aged_bronze", color: [3]float32{0.58, 0.45, 0.24}, roughness: 0.40, metallic: 0.84},
			iron:      mdrtpMatSpec{name: "forged_iron", color: [3]float32{0.22, 0.22, 0.23}, roughness: 0.48, metallic: 0.78},
			steel:     mdrtpMatSpec{name: "obsidian_steel", color: [3]float32{0.72, 0.76, 0.80}, roughness: 0.24, metallic: 0.92},
			accent:    mdrtpMatSpec{name: "poison_glow", color: [3]float32{0.20, 0.88, 0.18}, emissive: accEmissive, roughness: 0.24, metallic: 0.05},
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder
// -----------------------------------------------------------------------------

type mdrtpMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdrtpParts struct {
	stone     *mdrtpMesh
	stoneTrim *mdrtpMesh
	organic   *mdrtpMesh
	bronze    *mdrtpMesh
	iron      *mdrtpMesh
	steel     *mdrtpMesh
	accent    *mdrtpMesh
}

func mdrtpNewParts() *mdrtpParts {
	return &mdrtpParts{
		stone:     &mdrtpMesh{},
		stoneTrim: &mdrtpMesh{},
		organic:   &mdrtpMesh{},
		bronze:    &mdrtpMesh{},
		iron:      &mdrtpMesh{},
		steel:     &mdrtpMesh{},
		accent:    &mdrtpMesh{},
	}
}

func (m *mdrtpMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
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

func (m *mdrtpMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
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

func (m *mdrtpMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (m *mdrtpMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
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

func (m *mdrtpMesh) addCapFan(center [3]float64, ring [][3]float64, normal [3]float64, reverse bool) {
	n := math3d.Vec3{X: float32(normal[0]), Y: float32(normal[1]), Z: float32(normal[2])}
	centerIdx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	ringStart := uint32(len(m.positions))
	segs := len(ring)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(ring[i][0]),
			Y: float32(ring[i][1]),
			Z: float32(ring[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{
			X: float32(0.5 + 0.5*math.Cos(ang)),
			Y: float32(0.5 + 0.5*math.Sin(ang)),
		})
	}
	for i := 0; i < segs; i++ {
		a := ringStart + uint32(i)
		b := ringStart + uint32((i+1)%segs)
		if reverse {
			m.indices = append(m.indices, centerIdx, b, a)
		} else {
			m.indices = append(m.indices, centerIdx, a, b)
		}
	}
}

func (m *mdrtpMesh) addCylY(cx, y0, y1, cz, rBot, rTop float64, segs int) {
	if segs < 6 {
		segs = 6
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
		if rTop <= 1e-6 {
			m.addTri(ringBot[ni], ringBot[i], [3]float64{cx, y1, cz},
				[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{0.5 * (u0 + u1), h})
		} else if rBot <= 1e-6 {
			m.addTri([3]float64{cx, y0, cz}, ringTop[i], ringTop[ni],
				[2]float64{0.5 * (u0 + u1), 0}, [2]float64{u1, h}, [2]float64{u0, h})
		} else {
			m.addQuad(ringBot[ni], ringBot[i], ringTop[i], ringTop[ni],
				[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, h}, [2]float64{u0, h})
		}
	}
	if rTop > 1e-6 {
		m.addCapFan([3]float64{cx, y1, cz}, ringTop, [3]float64{0, 1, 0}, true)
	}
	if rBot > 1e-6 {
		m.addCapFan([3]float64{cx, y0, cz}, ringBot, [3]float64{0, -1, 0}, false)
	}
}

func (m *mdrtpMesh) addCylX(x0, x1, cy, cz, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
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
		if r1 <= 1e-6 {
			m.addTri(ring0[i], ring0[ni], [3]float64{x1, cy, cz},
				[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{0.5 * (u0 + u1), l})
		} else if r0 <= 1e-6 {
			m.addTri([3]float64{x0, cy, cz}, ring1[ni], ring1[i],
				[2]float64{0.5 * (u0 + u1), 0}, [2]float64{u1, l}, [2]float64{u0, l})
		} else {
			m.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i],
				[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
		}
	}
	if r1 > 1e-6 {
		m.addCapFan([3]float64{x1, cy, cz}, ring1, [3]float64{1, 0, 0}, false)
	}
	if r0 > 1e-6 {
		m.addCapFan([3]float64{x0, cy, cz}, ring0, [3]float64{-1, 0, 0}, true)
	}
}

func (m *mdrtpMesh) addCylZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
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
		if r1 <= 1e-6 {
			m.addTri(ring0[i], ring0[ni], [3]float64{cx, cy, z1},
				[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{0.5 * (u0 + u1), l})
		} else if r0 <= 1e-6 {
			m.addTri([3]float64{cx, cy, z0}, ring1[ni], ring1[i],
				[2]float64{0.5 * (u0 + u1), 0}, [2]float64{u1, l}, [2]float64{u0, l})
		} else {
			m.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i],
				[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
		}
	}
	if r1 > 1e-6 {
		m.addCapFan([3]float64{cx, cy, z1}, ring1, [3]float64{0, 0, 1}, false)
	}
	if r0 > 1e-6 {
		m.addCapFan([3]float64{cx, cy, z0}, ring0, [3]float64{0, 0, -1}, true)
	}
}

// addRingZ builds an annular bezel ring extruded along Z from z0 to z1.
func (m *mdrtpMesh) addRingZ(cx, cy, z0, z1, rIn, rOut float64, segs int) {
	if segs < 6 || rOut <= rIn+1e-6 || z1 <= z0+1e-6 {
		return
	}
	l := z1 - z0
	out0 := make([][3]float64, segs)
	out1 := make([][3]float64, segs)
	in0 := make([][3]float64, segs)
	in1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		out0[i] = [3]float64{cx + rOut*ca, cy + rOut*sa, z0}
		out1[i] = [3]float64{cx + rOut*ca, cy + rOut*sa, z1}
		in0[i] = [3]float64{cx + rIn*ca, cy + rIn*sa, z0}
		in1[i] = [3]float64{cx + rIn*ca, cy + rIn*sa, z1}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Outer cylinder
		m.addQuad(out0[i], out0[ni], out1[ni], out1[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
		// Inner bore (inward normals)
		m.addQuad(in0[ni], in0[i], in1[i], in1[ni],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
		// Front face (+Z)
		m.addQuad(in1[i], out1[i], out1[ni], in1[ni],
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Back face (-Z)
		m.addQuad(out0[i], in0[i], in0[ni], out0[ni],
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
}

// addSpurGearX builds a toothed disc/gear aligned along the X axis (disc in YZ plane).
func (m *mdrtpMesh) addSpurGearX(cx, cy, cz, thick, rRoot, rTip float64, teeth int, skew float64) {
	if teeth < 6 || thick <= 1e-6 || rTip <= rRoot+1e-6 {
		return
	}
	x0 := cx - thick*0.5
	x1 := cx + thick*0.5
	// Core wheel disc.
	m.addCylX(x0, x1, cy, cz, rRoot, rRoot, teeth*2)

	step := 2 * math.Pi / float64(teeth)
	for i := 0; i < teeth; i++ {
		a0 := float64(i) * step
		a1 := a0 + step*0.42
		aTip := a0 + step*(0.21+skew)
		aTip2 := a0 + step*(0.30+skew)

		b0y, b0z := cy+rRoot*math.Cos(a0), cz+rRoot*math.Sin(a0)
		b1y, b1z := cy+rRoot*math.Cos(a1), cz+rRoot*math.Sin(a1)
		t0y, t0z := cy+rTip*math.Cos(aTip), cz+rTip*math.Sin(aTip)
		t1y, t1z := cy+rTip*math.Cos(aTip2), cz+rTip*math.Sin(aTip2)

		pB0L := [3]float64{x0, b0y, b0z}
		pB1L := [3]float64{x0, b1y, b1z}
		pT0L := [3]float64{x0, t0y, t0z}
		pT1L := [3]float64{x0, t1y, t1z}

		pB0R := [3]float64{x1, b0y, b0z}
		pB1R := [3]float64{x1, b1y, b1z}
		pT0R := [3]float64{x1, t0y, t0z}
		pT1R := [3]float64{x1, t1y, t1z}

		// Right face (+X)
		m.addQuad(pB0R, pT0R, pT1R, pB1R,
			[2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
		// Left face (-X)
		m.addQuad(pB1L, pT1L, pT0L, pB0L,
			[2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
		// Leading edge
		m.addQuad(pB0L, pT0L, pT0R, pB0R,
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
		// Tip crest
		m.addQuad(pT0L, pT1L, pT1R, pT0R,
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
		// Trailing edge
		m.addQuad(pT1L, pB1L, pB1R, pT1R,
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	}
}

// -----------------------------------------------------------------------------
// Shared Helpers (Coursed Ashlar Wall, Dart / Bolt Projectiles)
// -----------------------------------------------------------------------------

func mdrtpAddWallCourses(p *mdrtpParts, rng *mdrtpRNG, w, h, wallThick float64, cols, rows int) {
	// Solid backing core so there are never light leaks between ashlar joints.
	p.stoneTrim.addBox(0, h*0.5, -wallThick*0.52, w*0.985, h*0.985, wallThick*0.92)

	rowH := h / float64(rows)
	gap := math.Min(w, h) * 0.008
	for r := 0; r < rows; r++ {
		yMid := (float64(r) + 0.5) * rowH
		stagger := 0.0
		if r%2 == 1 {
			stagger = 0.5
		}
		for c := 0; c <= cols; c++ {
			x0 := -w*0.5 + (float64(c)-stagger)*(w/float64(cols))
			x1 := x0 + w/float64(cols)
			if x0 < -w*0.5 {
				x0 = -w * 0.5
			}
			if x1 > w*0.5 {
				x1 = w * 0.5
			}
			bw := (x1 - x0) - gap
			if bw <= 0.02 {
				continue
			}
			relief := rng.rangeF(-0.008, 0.012) * math.Min(w, 2.0)
			bt := wallThick + relief
			p.stone.addBox(0.5*(x0+x1), yMid, -wallThick+bt*0.5, bw, rowH-gap, bt)
		}
	}
}

func mdrtpAddDartProjectile(p *mdrtpParts, cx, cy, zBase, length, radius float64, poisonTip bool) {
	// Shaft (organic wood/bone).
	shaftLen := length * 0.70
	p.organic.addCylZ(cx, cy, zBase, zBase+shaftLen, radius, radius*0.92, 8)
	// Bronze ferrule collar.
	p.bronze.addCylZ(cx, cy, zBase+shaftLen-radius*1.4, zBase+shaftLen+radius*0.8, radius*1.32, radius*1.22, 8)
	// Conical honed steel / obsidian dart point.
	tipStart := zBase + shaftLen + radius*0.6
	tipLen := length * 0.30
	p.steel.addCylZ(cx, cy, tipStart, tipStart+tipLen*0.55, radius*1.45, radius*0.75, 6)
	if poisonTip {
		p.accent.addCylZ(cx, cy, tipStart+tipLen*0.48, tipStart+tipLen, radius*0.82, 0, 6)
	} else {
		p.steel.addCylZ(cx, cy, tipStart+tipLen*0.55, tipStart+tipLen, radius*0.75, 0, 6)
	}
	// Three fletching vanes near the base of the dart.
	fletchZ := zBase + length*0.14
	fletchL := length * 0.20
	for k := 0; k < 3; k++ {
		ang := float64(k) * 2.0 * math.Pi / 3.0
		fx := cx + math.Cos(ang)*radius*1.6
		fy := cy + math.Sin(ang)*radius*1.6
		p.iron.addBoxRot(fx, fy, fletchZ, radius*2.1, radius*0.35, fletchL, 0, 0, ang)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Ancient Temple Carved-Face Wall Dart Trap
// -----------------------------------------------------------------------------

func mdrtpBuildTemple(p *mdrtpParts, rng *mdrtpRNG, opts mdrtpOptions) {
	w, h, d := opts.Width, opts.Height, opts.Depth
	wallThick := math.Min(0.42, math.Max(0.24, d*0.28))

	// Base coursed sandstone temple wall block.
	mdrtpAddWallCourses(p, rng, w, h, wallThick, 4, 6)

	// Stepped Mayan plinth base and corbelled top cornice.
	plinthH := h * 0.08
	p.stone.addBox(0, plinthH*0.5, -wallThick*0.42, w*1.06, plinthH, wallThick*1.18)
	p.stoneTrim.addBox(0, plinthH+h*0.02, -wallThick*0.445, w*1.02, h*0.04, wallThick*1.13)

	corniceH := h * 0.09
	p.stone.addBox(0, h-corniceH*0.35, -wallThick*0.36, w*1.08, corniceH*0.70, wallThick*1.28)
	p.stoneTrim.addBox(0, h-corniceH*0.95, -wallThick*0.425, w*1.03, corniceH*0.50, wallThick*1.17)

	// Flanking stepped pilasters with carved Mayan fretwork blocks.
	pilW := w * 0.14
	pilH := h - plinthH - corniceH
	pilY := plinthH + pilH*0.5
	for _, side := range []float64{-1, 1} {
		px := side * (w*0.5 - pilW*0.46)
		p.stone.addBox(px, pilY, 0.04, pilW, pilH, 0.10)
		p.stoneTrim.addBox(px, pilY, 0.07, pilW*0.62, pilH*0.92, 0.05)
		// Stepped carved key motifs along each pilaster.
		steps := 5
		for s := 0; s < steps; s++ {
			sy := plinthH + (float64(s)+0.5)*(pilH/float64(steps))
			p.stone.addBox(px, sy, 0.095, pilW*0.76, pilH*0.06, 0.04)
			p.bronze.addBox(px, sy, 0.115, pilW*0.28, pilH*0.028, 0.02)
		}
	}

	// Ancient moss patches on cornice ledges and base crevices.
	for i := 0; i < 6; i++ {
		mx := rng.rangeF(-w*0.44, w*0.44)
		mw := rng.rangeF(w*0.08, w*0.18)
		p.organic.addBox(mx, h-corniceH*0.02, rng.rangeF(-0.04, 0.12), mw, 0.035, rng.rangeF(0.08, 0.16))
	}
	for i := 0; i < 4; i++ {
		mx := rng.rangeF(-w*0.42, w*0.42)
		mw := rng.rangeF(w*0.07, w*0.14)
		p.organic.addBox(mx, plinthH+0.015, rng.rangeF(0.02, 0.09), mw, 0.03, rng.rangeF(0.05, 0.10))
	}

	// Sculpted snarling stone guardian mask centered on the wall face.
	maskW := w * 0.56
	maskH := h * 0.54
	maskY := h * 0.52
	maskZ := 0.08

	// Recessed dark backing plate & tiered mask slab.
	p.stoneTrim.addBox(0, maskY, maskZ*0.5, maskW*1.08, maskH*1.06, maskZ)
	p.stone.addBox(0, maskY, maskZ+0.045, maskW, maskH*0.86, 0.09)
	p.stone.addBox(0, maskY+maskH*0.08, maskZ+0.09, maskW*0.84, maskH*0.64, 0.06)

	// Ceremonial stepped headdress / feathered crown crest above mask.
	crownY := maskY + maskH*0.48
	p.stone.addBox(0, crownY, maskZ+0.06, maskW*0.92, maskH*0.16, 0.11)
	p.stone.addBox(0, crownY+maskH*0.11, maskZ+0.045, maskW*0.64, maskH*0.12, 0.09)
	p.bronze.addCylZ(0, crownY+maskH*0.02, maskZ+0.10, maskZ+0.145, maskW*0.10, maskW*0.085, 12)
	p.accent.addCylZ(0, crownY+maskH*0.02, maskZ+0.135, maskZ+0.16, maskW*0.048, maskW*0.038, 10)
	// Radiating carved stone crown plumes.
	for k := -3; k <= 3; k++ {
		ang := float64(k) * 0.21
		plx := math.Sin(ang) * maskW * 0.44
		ply := crownY + maskH*0.12 + math.Cos(ang)*maskH*0.10
		p.stone.addBoxRot(plx, ply, maskZ+0.04, maskW*0.075, maskH*0.18, 0.05, 0, 0, -ang)
	}

	// Ornamental Mayan ear spools on left and right of mask.
	for _, side := range []float64{-1, 1} {
		ex := side * maskW * 0.54
		p.stone.addCylZ(ex, maskY+maskH*0.02, maskZ+0.01, maskZ+0.085, maskW*0.12, maskW*0.11, 12)
		p.bronze.addRingZ(ex, maskY+maskH*0.02, maskZ+0.07, maskZ+0.105, maskW*0.05, maskW*0.095, 12)
	}

	// Heavy furrowed brow ridge and flared cheekbones.
	p.stone.addBox(0, maskY+maskH*0.24, maskZ+0.13, maskW*0.80, maskH*0.10, 0.07)
	p.stone.addBoxRot(-maskW*0.20, maskY+maskH*0.21, maskZ+0.145, maskW*0.32, maskH*0.06, 0.05, 0, 0, -0.18)
	p.stone.addBoxRot(maskW*0.20, maskY+maskH*0.21, maskZ+0.145, maskW*0.32, maskH*0.06, 0.05, 0, 0, 0.18)
	for _, side := range []float64{-1, 1} {
		p.stone.addBox(side*maskW*0.32, maskY-maskH*0.02, maskZ+0.12, maskW*0.20, maskH*0.18, 0.06)
	}

	// Broad Mayan nose bridge & flared nostrils.
	p.stone.addBox(0, maskY+maskH*0.04, maskZ+0.14, maskW*0.14, maskH*0.26, 0.08)
	p.stone.addBox(0, maskY-maskH*0.07, maskZ+0.15, maskW*0.24, maskH*0.08, 0.07)

	// Deeply recessed eye sockets + bronze dart launch ports.
	eyeY := maskY + maskH*0.12
	eyeOffX := maskW * 0.22
	portR := math.Min(maskW, maskH) * 0.055
	type dartPort struct {
		x, y, z float64
	}
	var ports []dartPort

	for _, side := range []float64{-1, 1} {
		ex := side * eyeOffX
		p.stoneTrim.addBox(ex, eyeY, maskZ+0.095, maskW*0.22, maskH*0.13, 0.06)
		p.bronze.addRingZ(ex, eyeY, maskZ+0.095, maskZ+0.15, portR*0.64, portR*1.12, mdrtpCylSegs)
		p.accent.addRingZ(ex, eyeY, maskZ+0.14, maskZ+0.156, portR*1.02, portR*1.24, mdrtpCylSegs)
		ports = append(ports, dartPort{x: ex, y: eyeY, z: maskZ + 0.09})
	}

	// Wide snarling open mouth cavity with carved fangs & 3 bronze launch ports.
	mouthY := maskY - maskH*0.23
	mouthW := maskW * 0.66
	mouthH := maskH * 0.20
	p.stoneTrim.addBox(0, mouthY, maskZ+0.075, mouthW, mouthH, 0.08)
	// Upper & lower carved stone lips.
	p.stone.addBox(0, mouthY+mouthH*0.58, maskZ+0.125, mouthW*1.06, maskH*0.065, 0.07)
	p.stone.addBox(0, mouthY-mouthH*0.58, maskZ+0.12, mouthW*1.02, maskH*0.075, 0.07)

	// Carved stone fangs flanking the mouth.
	for _, side := range []float64{-1, 1} {
		fx := side * mouthW * 0.38
		p.stone.addCylY(fx, mouthY+mouthH*0.04, mouthY+mouthH*0.48, maskZ+0.125, 0.002, maskW*0.036, 6)
		p.stone.addCylY(fx*0.86, mouthY-mouthH*0.48, mouthY-mouthH*0.06, maskZ+0.122, maskW*0.032, 0.002, 6)
	}

	// Three bronze-rimmed dart launch barrels across the open mouth.
	for k := -1; k <= 1; k++ {
		px := float64(k) * mouthW * 0.24
		p.bronze.addRingZ(px, mouthY, maskZ+0.08, maskZ+0.145, portR*0.58, portR*1.04, mdrtpCylSegs)
		ports = append(ports, dartPort{x: px, y: mouthY, z: maskZ + 0.075})
	}

	// Protruding poison-tipped darts when armed.
	if opts.Armed {
		dartLen := math.Min(0.46, math.Max(0.22, d*0.30))
		dartR := portR * 0.34
		for _, pt := range ports {
			stagger := rng.rangeF(-0.04, 0.07)
			mdrtpAddDartProjectile(p, pt.x, pt.y, pt.z+stagger, dartLen, dartR, true)
		}
	}

	// Linked raised floor pressure-plate slab extending forward along +Z.
	if opts.Trigger {
		plateZStart := 0.14
		plateDepth := math.Max(0.28, d-plateZStart-0.06)
		plateCenterZ := plateZStart + plateDepth*0.5
		plateW := math.Min(w*0.74, plateDepth*1.35)
		collarH := 0.032

		// Outer floor stone frame collar grounded at y=0.
		p.stoneTrim.addBox(0, collarH*0.5, plateCenterZ, plateW+0.14, collarH, plateDepth+0.12)
		// Slightly raised central pressure-plate stone slab.
		slabH := 0.042
		p.stone.addBox(0, collarH+slabH*0.5, plateCenterZ, plateW, slabH, plateDepth)
		// Stepped Mayan glyph relief border on top of the pressure plate.
		p.stoneTrim.addBox(0, collarH+slabH+0.008, plateCenterZ, plateW*0.76, 0.016, plateDepth*0.74)
		p.stone.addBox(0, collarH+slabH+0.014, plateCenterZ, plateW*0.54, 0.014, plateDepth*0.52)
		p.bronze.addCylY(0, collarH+slabH+0.018, collarH+slabH+0.032, plateCenterZ, plateW*0.14, plateW*0.12, 12)
		// Subtle glowing green seam strip around the pressure plate under-lip.
		p.accent.addBox(0, collarH+0.006, plateCenterZ, plateW+0.025, 0.012, plateDepth+0.025)

		// Visible bronze/iron mechanical linkage rod connecting plate to wall base slot.
		linkLen := plateZStart + 0.08
		p.iron.addBox(0, 0.048, linkLen*0.5-0.02, 0.045, 0.026, linkLen)
		p.bronze.addCylX(-0.08, 0.08, 0.052, plateZStart-0.01, 0.022, 0.022, 10)
		p.stoneTrim.addBox(0, 0.065, 0.02, 0.18, 0.11, 0.06)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Dungeon Pressure-Plate / Tripwire Arrow Slit Volley Dispenser
// -----------------------------------------------------------------------------

func mdrtpBuildArrow(p *mdrtpParts, rng *mdrtpRNG, opts mdrtpOptions) {
	w, h, d := opts.Width, opts.Height, opts.Depth
	wallThick := math.Min(0.44, math.Max(0.26, d*0.30))

	// Dark dungeon ashlar wall block.
	mdrtpAddWallCourses(p, rng, w, h, wallThick, 4, 7)

	// Chamfered stone base sill & heavy lintel header.
	sillH := h * 0.08
	p.stone.addBox(0, sillH*0.5, -wallThick*0.42, w*1.04, sillH, wallThick*1.16)
	p.stone.addBox(0, h-h*0.05, -wallThick*0.40, w*1.05, h*0.10, wallThick*1.20)

	// Corner stone quoins flanking left and right edges.
	quoinW := w * 0.13
	rows := 6
	rowH := (h - sillH - h*0.10) / float64(rows)
	for r := 0; r < rows; r++ {
		qy := sillH + (float64(r)+0.5)*rowH
		qw := quoinW
		if r%2 == 1 {
			qw = quoinW * 0.78
		}
		for _, side := range []float64{-1, 1} {
			qx := side * (w*0.5 - qw*0.45)
			p.stone.addBox(qx, qy, 0.025, qw, rowH*0.92, 0.06)
		}
	}

	// Recessed stone embrasure surround and heavy keystone arch header.
	embW := w * 0.56
	embH := h * 0.48
	embY := h * 0.52

	// Deep recessed dark chamber backing.
	p.stoneTrim.addBox(0, embY, -0.02, embW, embH, 0.14)
	// Splayed stone embrasure surround blocks.
	frameT := math.Min(w, h) * 0.075
	p.stone.addBox(-embW*0.5-frameT*0.45, embY, 0.045, frameT, embH+frameT*1.6, 0.11)
	p.stone.addBox(embW*0.5+frameT*0.45, embY, 0.045, frameT, embH+frameT*1.6, 0.11)
	p.stone.addBox(0, embY+embH*0.5+frameT*0.5, 0.055, embW+frameT*2.2, frameT*1.15, 0.13)
	p.stone.addBox(0, embY-embH*0.5-frameT*0.45, 0.055, embW+frameT*2.2, frameT*0.95, 0.13)
	// Center trapezoidal keystone.
	p.stone.addBox(0, embY+embH*0.5+frameT*0.75, 0.075, frameT*1.35, frameT*1.45, 0.14)

	// Heavy forged iron surround frame + rivet studs around the embrasure.
	ironT := 0.032
	p.iron.addBox(-embW*0.5, embY, 0.07, ironT, embH, 0.045)
	p.iron.addBox(embW*0.5, embY, 0.07, ironT, embH, 0.045)
	p.iron.addBox(0, embY+embH*0.5, 0.07, embW+ironT, ironT, 0.045)
	p.iron.addBox(0, embY-embH*0.5, 0.07, embW+ironT, ironT, 0.045)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			p.bronze.addCylZ(sx*embW*0.48, embY+sy*embH*0.48, 0.085, 0.105, 0.018, 0.014, 8)
		}
	}

	// Iron grate bars guarding the embrasure.
	vBars := 4
	for i := 1; i <= vBars; i++ {
		bx := -embW*0.5 + float64(i)*(embW/float64(vBars+1))
		p.iron.addCylY(bx, embY-embH*0.5, embY+embH*0.5, 0.07, 0.012, 0.012, 8)
	}
	hBars := 2
	for j := 1; j <= hBars; j++ {
		by := embY - embH*0.5 + float64(j)*(embH/float64(hBars+1))
		p.iron.addCylX(-embW*0.5, embW*0.5, by, 0.07, 0.012, 0.012, 8)
	}

	// Multi-barrel crossbow / arrow-slit volley dispenser inside the embrasure.
	cols := 3
	bRows := 2
	if h >= 2.6 {
		bRows = 3
	}
	// Curved steel crossbow prods (bow arms) mounted inside the embrasure sides.
	for _, side := range []float64{-1, 1} {
		p.steel.addBoxRot(side*embW*0.36, embY, 0.01, embW*0.26, 0.028, 0.032, 0, side*0.32, 0)
		p.bronze.addCylY(side*embW*0.44, embY-0.06, embY+0.06, 0.025, 0.024, 0.024, 10)
	}
	// Horizontal wooden crossbow stock rail & iron sear bar.
	p.organic.addBox(0, embY-embH*0.36, 0.02, embW*0.90, 0.045, 0.07)
	p.iron.addBox(0, embY+embH*0.36, 0.02, embW*0.90, 0.032, 0.05)

	barrelR := math.Min(embW/float64(cols), embH/float64(bRows)) * 0.18
	boltLen := math.Min(0.52, math.Max(0.24, d*0.34))
	for r := 0; r < bRows; r++ {
		by := embY - embH*0.26 + float64(r)*(embH*0.52/math.Max(1, float64(bRows-1)))
		for c := 0; c < cols; c++ {
			bx := -embW*0.30 + float64(c)*(embW*0.60/math.Max(1, float64(cols-1)))
			p.bronze.addRingZ(bx, by, 0.00, 0.065, barrelR*0.60, barrelR*1.05, 10)
			if opts.Armed {
				stagger := rng.rangeF(-0.04, 0.08)
				mdrtpAddDartProjectile(p, bx, by, 0.02+stagger, boltLen, barrelR*0.32, opts.Glow)
			}
		}
	}

	// Tripwire posts & taut tripwire cord extending forward along +Z.
	if opts.Trigger {
		tripZ := math.Max(0.36, d-0.12)
		postX := w * 0.44
		postH := math.Min(0.42, h*0.22)
		wireY := postH * 0.56

		for _, side := range []float64{-1, 1} {
			px := side * postX
			// Stone floor anchor plinth grounded at y=0.
			p.stone.addBox(px, 0.028, tripZ, 0.16, 0.056, 0.16)
			// Iron base collar plate.
			p.iron.addBox(px, 0.064, tripZ, 0.11, 0.018, 0.11)
			// Seasoned oak bollard post with iron bands.
			p.organic.addCylY(px, 0.07, postH, tripZ, 0.036, 0.030, 10)
			p.iron.addCylY(px, postH-0.035, postH+0.012, tripZ, 0.040, 0.034, 10)
			// Bronze eyelet pulley at tripwire height.
			p.bronze.addRingZ(px-side*0.032, wireY, tripZ-0.015, tripZ+0.015, 0.010, 0.024, 10)
			// Small glowing warning / armed indicator stud on post cap.
			p.accent.addCylY(px, postH+0.012, postH+0.030, tripZ, 0.016, 0.012, 8)
		}

		// Taut forged-iron tripwire cord stretched horizontally between the two posts.
		p.iron.addCylX(-postX+0.03, postX-0.03, wireY, tripZ, 0.0055, 0.0055, 8)

		// Side return conduit wire & pulley running back from the right post to a wall trigger lever.
		p.iron.addCylZ(postX, wireY*0.65, 0.04, tripZ, 0.005, 0.005, 8)
		p.bronze.addCylX(postX-0.025, postX+0.025, wireY*0.65, 0.05, 0.026, 0.026, 10)
		p.iron.addBoxRot(postX, wireY*0.65+0.08, 0.045, 0.024, 0.18, 0.024, 0, 0, 0.25)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Mechanical Spinning Toothed Steel Sawblade Wall & Floor Slot Trap
// -----------------------------------------------------------------------------

func mdrtpBuildSaw(p *mdrtpParts, rng *mdrtpRNG, opts mdrtpOptions) {
	w, h, d := opts.Width, opts.Height, opts.Depth
	wallThick := math.Min(0.46, math.Max(0.28, d*0.30))

	// Dwarven basalt reinforced stone wall block.
	mdrtpAddWallCourses(p, rng, w, h, wallThick, 4, 6)

	// Heavy dwarven geometric stone base & top entablature with iron straps.
	baseH := h * 0.08
	p.stone.addBox(0, baseH*0.5, -wallThick*0.42, w*1.04, baseH, wallThick*1.16)
	p.stone.addBox(0, h-h*0.055, -wallThick*0.40, w*1.06, h*0.11, wallThick*1.20)
	for _, side := range []float64{-1, 1} {
		p.iron.addBox(side*w*0.45, h*0.5, 0.02, w*0.08, h*0.92, 0.04)
		for k := 0; k < 5; k++ {
			ry := baseH + (float64(k)+0.5)*((h-baseH*2.2)/5.0)
			p.bronze.addCylZ(side*w*0.45, ry, 0.038, 0.056, 0.016, 0.012, 8)
		}
	}

	// Central vertical armored blade housing slot in the wall face.
	slotW := math.Max(0.11, w*0.10)
	slotH := h * 0.72
	slotY := baseH + slotH*0.5 + 0.02
	// Dark deep recessed slot cavity.
	p.stoneTrim.addBox(0, slotY, 0.00, slotW, slotH, 0.18)
	// Flanking forged-iron armored guide rails & bronze rivet plates.
	railW := math.Max(0.055, w*0.048)
	for _, side := range []float64{-1, 1} {
		rx := side * (slotW*0.5 + railW*0.5)
		p.iron.addBox(rx, slotY, 0.045, railW, slotH+0.08, 0.09)
		for k := 0; k < 6; k++ {
			ry := (slotY - slotH*0.44) + float64(k)*(slotH*0.88/5.0)
			p.bronze.addCylZ(rx, ry, 0.085, 0.105, 0.015, 0.012, 8)
		}
	}

	// Overhead curved/chamfered safety guard hood above the blade slot.
	hoodY := slotY + slotH*0.5 + 0.06
	p.iron.addBox(0, hoodY, 0.10, slotW+railW*2.6, 0.08, 0.22)
	p.bronze.addBox(0, hoodY+0.048, 0.10, slotW+railW*2.2, 0.024, 0.18)
	p.accent.addBox(0, hoodY, 0.212, slotW+railW*1.2, 0.022, 0.016)

	// Flanking machined bronze gear housings with exposed toothed spur gears & drive axle.
	bladeY := baseH + slotH*0.44
	gearOffsetX := slotW*0.5 + railW + math.Max(0.12, w*0.11)
	gearBoxW := math.Max(0.16, w*0.14)
	gearBoxH := math.Max(0.32, h*0.22)
	for _, side := range []float64{-1, 1} {
		gx := side * gearOffsetX
		p.bronze.addBox(gx, bladeY, 0.075, gearBoxW, gearBoxH, 0.16)
		p.iron.addBox(gx, bladeY, 0.155, gearBoxW*0.86, gearBoxH*0.82, 0.025)
		// Exposed bronze spur gear mounted on the outer side of the housing.
		gearR := math.Min(gearBoxH*0.42, 0.16)
		p.bronze.addSpurGearX(gx+side*(gearBoxW*0.5+0.028), bladeY+gearR*0.35, 0.09, 0.036, gearR*0.76, gearR, 12, 0.0)
		// Secondary pinion gear meshing below.
		pinR := gearR * 0.58
		p.iron.addSpurGearX(gx+side*(gearBoxW*0.5+0.028), bladeY-gearR*0.65, 0.10, 0.036, pinR*0.74, pinR, 8, 0.0)
		// Vertical spring-tension piston cylinder beside gearbox.
		p.iron.addCylY(gx, bladeY-gearBoxH*0.95, bladeY-gearBoxH*0.45, 0.075, 0.036, 0.036, 10)
		p.steel.addCylY(gx, bladeY-gearBoxH*0.52, bladeY-gearBoxH*0.20, 0.075, 0.018, 0.018, 10)
		// Warning indicator light bezel on front of gearbox.
		p.accent.addCylZ(gx, bladeY+gearBoxH*0.28, 0.162, 0.180, 0.024, 0.020, 10)
	}

	// Heavy steel horizontal drive axle spanning between both gear housings.
	p.steel.addCylX(-gearOffsetX-gearBoxW*0.58, gearOffsetX+gearBoxW*0.58, bladeY, 0.09, 0.030, 0.030, 12)

	// Spinning toothed steel circular sawblade (extended when armed, retracted into wall when disarmed).
	bladeR := math.Min(slotH*0.38, math.Max(0.24, d*0.36))
	bladeZ := 0.16 + rng.rangeF(-0.02, 0.03)
	if !opts.Armed {
		bladeR *= 0.68
		bladeZ = 0.04
	}
	teeth := 20
	// Main toothed sawblade disc in YZ plane (normal along X).
	p.steel.addSpurGearX(0, bladeY, bladeZ, 0.020, bladeR*0.82, bladeR, teeth, 0.12)
	// Bronze central clamping flange & arbor hex nut.
	p.bronze.addCylX(-0.028, 0.028, bladeY, bladeZ, bladeR*0.24, bladeR*0.24, 12)
	p.iron.addCylX(-0.038, 0.038, bladeY, bladeZ, bladeR*0.11, bladeR*0.11, 6)
	// Glowing heated/venomous inner ring on the blade hub when armed.
	if opts.Armed {
		p.accent.addCylX(-0.022, 0.022, bladeY, bladeZ, bladeR*0.32, bladeR*0.32, 14)
	}

	// Recessed stone-and-iron floor blade slot track extending forward along +Z.
	if opts.Trigger {
		trackLen := math.Max(0.32, d-0.06)
		trackCenterZ := trackLen * 0.5
		trackW := slotW + railW*2.6
		trackH := 0.048

		// Dark slate recessed floor channel bed grounded at y=0.
		p.organic.addBox(0, trackH*0.32, trackCenterZ, trackW, trackH*0.64, trackLen)
		p.stoneTrim.addBox(0, trackH*0.52, trackCenterZ, slotW*0.92, trackH*0.36, trackLen*0.96)
		// Twin beveled forged-iron guide rails flanking the floor slot.
		for _, side := range []float64{-1, 1} {
			rx := side * (slotW*0.5 + railW*0.55)
			p.iron.addBox(rx, trackH*0.72, trackCenterZ, railW*1.05, trackH*0.72, trackLen)
			// Bronze rail bolts along the floor track.
			bolts := 4
			for b := 0; b < bolts; b++ {
				bz := 0.08 + float64(b)*((trackLen-0.16)/float64(bolts-1))
				p.bronze.addCylY(rx, trackH*1.02, trackH*1.20, bz, 0.014, 0.012, 8)
			}
		}
		// Armored end-stop bumper block at the front tip of the floor track.
		p.iron.addBox(0, trackH*1.15, trackLen-0.04, trackW*1.12, trackH*1.40, 0.09)
		p.bronze.addBox(0, trackH*1.85, trackLen-0.04, trackW*0.86, 0.022, 0.06)
		p.accent.addBox(0, trackH*1.20, trackLen+0.008, trackW*0.78, 0.024, 0.014)
	}
}

// -----------------------------------------------------------------------------
// Build, Grounding, and GLB Export
// -----------------------------------------------------------------------------

func mdrtpBuild(opts mdrtpOptions) (*scenemodel.Built, mdrtpReport, error) {
	if !mdrtpValidStyle(opts.Style) {
		return nil, mdrtpReport{}, fmt.Errorf("gen mesh darttrap: invalid style %q", opts.Style)
	}

	rng := mdrtpNewRNG(opts.Seed)
	pal := mdrtpPaletteForStyle(opts.Style, opts.Glow)
	p := mdrtpNewParts()

	switch opts.Style {
	case "temple":
		mdrtpBuildTemple(p, rng, opts)
	case "arrow":
		mdrtpBuildArrow(p, rng, opts)
	case "saw":
		mdrtpBuildSaw(p, rng, opts)
	}

	entries := []struct {
		spec mdrtpMatSpec
		sub  *mdrtpMesh
	}{
		{pal.stone, p.stone},
		{pal.stoneTrim, p.stoneTrim},
		{pal.organic, p.organic},
		{pal.bronze, p.bronze},
		{pal.iron, p.iron},
		{pal.steel, p.steel},
		{pal.accent, p.accent},
	}

	// Ground mesh cleanly at y = 0 across all submeshes.
	minY := math.Inf(1)
	for _, e := range entries {
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, e := range entries {
			for i := range e.sub.positions {
				e.sub.positions[i].Y += shift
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
			Name:      e.spec.name,
			BaseColor: math3d.Vec4{X: e.spec.color[0], Y: e.spec.color[1], Z: e.spec.color[2], W: 1},
			Emissive:  math3d.Vec3{X: e.spec.emissive[0], Y: e.spec.emissive[1], Z: e.spec.emissive[2]},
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
	node := scene3d.NewNode("darttrap")
	if err := root.AddChild(node); err != nil {
		return nil, mdrtpReport{}, fmt.Errorf("gen mesh darttrap: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"darttrap": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "darttrap",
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

	rep := mdrtpReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Trigger:   opts.Trigger,
		Armed:     opts.Armed,
		Glow:      opts.Glow,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdrtpCleanVec3(bMin),
		BoundsMax: mdrtpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdrtpCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mdrtpWriteGLB(outPath string, opts mdrtpOptions) (mdrtpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdrtpReport{}, errors.New("gen mesh darttrap: output path is required")
	}

	built, rep, err := mdrtpBuild(opts)
	if err != nil {
		return mdrtpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdrtpReport{}, fmt.Errorf("gen mesh darttrap: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdrtpReport{}, fmt.Errorf("gen mesh darttrap: mkdir: %w", err)
	}
	if err := mdrtpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdrtpReport{}, fmt.Errorf("gen mesh darttrap: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mdrtpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdarttrap-*.tmp")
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
