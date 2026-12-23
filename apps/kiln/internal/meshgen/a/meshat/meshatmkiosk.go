package meshat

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var MeshatmkioskCommand = &clikit.Command{
	Name:    "meshatmkiosk",
	Summary: "Generate procedural bank ATM & self-service street kiosk GLBs (lobby, wall, cyber)",
	Define:  matmkDefine,
}

const (
	matmkStyleLobby = "lobby"
	matmkStyleWall  = "wall"
	matmkStyleCyber = "cyber"

	matmkMatBankBlue     = "bank-blue"
	matmkMatBrushedSteel = "brushed-steel"
	matmkMatObsidian     = "obsidian"
	matmkMatNeonSlate    = "neon-slate"

	matmkDefaultStyle = matmkStyleLobby
	matmkDefaultSeed  = int64(1)

	matmkMinWidth  = 0.40
	matmkMaxWidth  = 4.00
	matmkMinDepth  = 0.30
	matmkMaxDepth  = 3.00
	matmkMinHeight = 1.00
	matmkMaxHeight = 3.50
)

type matmkOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Lit      bool
	Seed     int64
}

type matmkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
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

type matmkResult struct {
	clikit.Result
	matmkReport
}

func matmkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", matmkDefaultStyle, "kiosk `style`: lobby, wall, or cyber")
	fs.StringVar(&material, "material", "", "material `preset`: bank-blue, brushed-steel, obsidian, or neon-slate (empty uses style default)")
	fs.Float64Var(&width, "width", 0, "overall `width` along X in meters (0 = style default; 0.40..4.00)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` along Z in meters (0 = style default; 0.30..3.00)")
	fs.Float64Var(&height, "height", 0, "overall `height` along Y in meters (0 = style default; 1.00..3.50)")
	fs.BoolVar(&lit, "lit", true, "enable recessed glowing touchscreen, backlit marquee header, green card-slot bezel, and status LEDs")
	fs.Int64Var(&seed, "seed", matmkDefaultSeed, "deterministic PRNG `seed` for panel trim, vent louvers, and cyber conduit variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh atmkiosk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh atmkiosk needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !matmkValidStyle(style) {
			return clikit.Usagef("-style must be lobby, wall, or cyber, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = matmkDefaultMaterial(style)
		}
		if !matmkValidMaterial(material) {
			return clikit.Usagef("-material must be bank-blue, brushed-steel, obsidian, or neon-slate, got %q", material)
		}

		if !matmkValidDim(width, matmkMinWidth, matmkMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%.2f, %.2f], got %v", matmkMinWidth, matmkMaxWidth, width)
		}
		if !matmkValidDim(depth, matmkMinDepth, matmkMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%.2f, %.2f], got %v", matmkMinDepth, matmkMaxDepth, depth)
		}
		if !matmkValidDim(height, matmkMinHeight, matmkMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.2f, %.2f], got %v", matmkMinHeight, matmkMaxHeight, height)
		}

		opts := matmkOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := matmkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := matmkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshatmkiosk"},
			matmkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2f, lit=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func matmkValidStyle(style string) bool {
	switch style {
	case matmkStyleLobby, matmkStyleWall, matmkStyleCyber:
		return true
	default:
		return false
	}
}

func matmkValidMaterial(mat string) bool {
	switch mat {
	case matmkMatBankBlue, matmkMatBrushedSteel, matmkMatObsidian, matmkMatNeonSlate:
		return true
	default:
		return false
	}
}

func matmkDefaultMaterial(style string) string {
	switch style {
	case matmkStyleWall:
		return matmkMatBrushedSteel
	case matmkStyleCyber:
		return matmkMatNeonSlate
	default:
		return matmkMatBankBlue
	}
}

func matmkValidDim(v, minV, maxV float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v == 0 || (v >= minV && v <= maxV)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type matmkRNG struct {
	state uint64
}

func matmkNewRNG(seed int64) *matmkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &matmkRNG{state: s}
}

func (r *matmkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *matmkRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *matmkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func (r *matmkRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type matmkMatSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type matmkParts struct {
	chassisBody    *matmkMesh
	chassisAccent  *matmkMesh
	brushedSteel   *matmkMesh
	darkBezel      *matmkMesh
	vaultArmor     *matmkMesh
	chromeMirror   *matmkMesh
	keypadKeys     *matmkMesh
	screenDisplay  *matmkMesh
	marqueeHeader  *matmkMesh
	cardBezelGreen *matmkMesh
	statusAccent   *matmkMesh
	cameraLens     *matmkMesh
}

func matmkNewParts() *matmkParts {
	return &matmkParts{
		chassisBody:    &matmkMesh{},
		chassisAccent:  &matmkMesh{},
		brushedSteel:   &matmkMesh{},
		darkBezel:      &matmkMesh{},
		vaultArmor:     &matmkMesh{},
		chromeMirror:   &matmkMesh{},
		keypadKeys:     &matmkMesh{},
		screenDisplay:  &matmkMesh{},
		marqueeHeader:  &matmkMesh{},
		cardBezelGreen: &matmkMesh{},
		statusAccent:   &matmkMesh{},
		cameraLens:     &matmkMesh{},
	}
}

func matmkPaletteSpecs(style, material string, lit bool) [12]matmkMatSpec {
	// Base neutral hardware materials.
	body := matmkMatSpec{name: "chassis_body", color: [3]float32{0.10, 0.21, 0.39}, roughness: 0.34, metallic: 0.14}
	accent := matmkMatSpec{name: "chassis_accent", color: [3]float32{0.78, 0.81, 0.85}, roughness: 0.28, metallic: 0.28}
	steel := matmkMatSpec{name: "brushed_steel", color: [3]float32{0.76, 0.78, 0.81}, roughness: 0.28, metallic: 0.88}
	bezel := matmkMatSpec{name: "dark_bezel", color: [3]float32{0.08, 0.09, 0.11}, roughness: 0.46, metallic: 0.10}
	vault := matmkMatSpec{name: "vault_armor", color: [3]float32{0.20, 0.22, 0.25}, roughness: 0.56, metallic: 0.62}
	mirror := matmkMatSpec{name: "chrome_mirror", color: [3]float32{0.92, 0.94, 0.96}, roughness: 0.05, metallic: 0.98}
	keys := matmkMatSpec{name: "keypad_keys", color: [3]float32{0.82, 0.84, 0.87}, roughness: 0.24, metallic: 0.82}
	lens := matmkMatSpec{name: "camera_lens", color: [3]float32{0.02, 0.03, 0.05}, roughness: 0.08, metallic: 0.15}

	switch material {
	case matmkMatBrushedSteel:
		body = matmkMatSpec{name: "chassis_body", color: [3]float32{0.58, 0.61, 0.65}, roughness: 0.32, metallic: 0.78}
		accent = matmkMatSpec{name: "chassis_accent", color: [3]float32{0.14, 0.31, 0.54}, roughness: 0.34, metallic: 0.20}
		vault = matmkMatSpec{name: "vault_armor", color: [3]float32{0.28, 0.30, 0.33}, roughness: 0.48, metallic: 0.72}
	case matmkMatObsidian:
		body = matmkMatSpec{name: "chassis_body", color: [3]float32{0.11, 0.12, 0.14}, roughness: 0.30, metallic: 0.38}
		accent = matmkMatSpec{name: "chassis_accent", color: [3]float32{0.72, 0.58, 0.22}, roughness: 0.26, metallic: 0.76}
		vault = matmkMatSpec{name: "vault_armor", color: [3]float32{0.14, 0.15, 0.17}, roughness: 0.52, metallic: 0.65}
	case matmkMatNeonSlate:
		body = matmkMatSpec{name: "chassis_body", color: [3]float32{0.13, 0.15, 0.20}, roughness: 0.36, metallic: 0.48}
		accent = matmkMatSpec{name: "chassis_accent", color: [3]float32{0.26, 0.29, 0.36}, roughness: 0.30, metallic: 0.62}
		steel = matmkMatSpec{name: "brushed_steel", color: [3]float32{0.62, 0.66, 0.72}, roughness: 0.26, metallic: 0.90}
		vault = matmkMatSpec{name: "vault_armor", color: [3]float32{0.16, 0.18, 0.22}, roughness: 0.50, metallic: 0.70}
	}

	screen := matmkMatSpec{name: "screen_display", color: [3]float32{0.04, 0.08, 0.13}, roughness: 0.10, metallic: 0.12}
	marquee := matmkMatSpec{name: "marquee_header", color: [3]float32{0.78, 0.84, 0.90}, roughness: 0.26, metallic: 0.02}
	cardGreen := matmkMatSpec{name: "card_bezel_green", color: [3]float32{0.06, 0.34, 0.14}, roughness: 0.20, metallic: 0.06}
	status := matmkMatSpec{name: "status_accent", color: [3]float32{0.08, 0.26, 0.42}, roughness: 0.22, metallic: 0.08}

	if lit {
		if style == matmkStyleCyber || material == matmkMatNeonSlate {
			screen = matmkMatSpec{
				name:      "screen_display",
				color:     [3]float32{0.12, 0.88, 0.96},
				emissive:  [3]float32{0.18, 1.35, 1.55},
				roughness: 0.12,
				metallic:  0.0,
			}
			marquee = matmkMatSpec{
				name:      "marquee_header",
				color:     [3]float32{0.96, 0.22, 0.66},
				emissive:  [3]float32{1.55, 0.24, 0.92},
				roughness: 0.18,
				metallic:  0.0,
			}
			status = matmkMatSpec{
				name:      "status_accent",
				color:     [3]float32{0.16, 0.92, 0.98},
				emissive:  [3]float32{0.20, 1.45, 1.65},
				roughness: 0.16,
				metallic:  0.0,
			}
		} else {
			screen = matmkMatSpec{
				name:      "screen_display",
				color:     [3]float32{0.22, 0.64, 0.96},
				emissive:  [3]float32{0.28, 0.88, 1.40},
				roughness: 0.12,
				metallic:  0.0,
			}
			marquee = matmkMatSpec{
				name:      "marquee_header",
				color:     [3]float32{0.94, 0.97, 1.00},
				emissive:  [3]float32{1.25, 1.35, 1.50},
				roughness: 0.18,
				metallic:  0.0,
			}
			status = matmkMatSpec{
				name:      "status_accent",
				color:     [3]float32{0.20, 0.72, 0.98},
				emissive:  [3]float32{0.24, 0.92, 1.35},
				roughness: 0.18,
				metallic:  0.0,
			}
		}
		cardGreen = matmkMatSpec{
			name:      "card_bezel_green",
			color:     [3]float32{0.14, 0.94, 0.36},
			emissive:  [3]float32{0.18, 1.55, 0.44},
			roughness: 0.16,
			metallic:  0.0,
		}
	}

	return [12]matmkMatSpec{
		body,
		accent,
		steel,
		bezel,
		vault,
		mirror,
		keys,
		screen,
		marquee,
		cardGreen,
		status,
		lens,
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Primitives
// -----------------------------------------------------------------------------

type matmkMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func matmkRotPoint(lx, ly, lz, rx, ry, rz float64) [3]float64 {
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

func (m *matmkMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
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

func (m *matmkMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxRot(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *matmkMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		p := matmkRotPoint(lx, ly, lz, rx, ry, rz)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}
	u0, u1 := [2]float64{0, 0}, [2]float64{1, 0}
	u2, u3 := [2]float64{1, 1}, [2]float64{0, 1}

	// +Z front
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), u0, u1, u2, u3)
	// -Z back
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), u0, u1, u2, u3)
	// +X right
	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), u0, u1, u2, u3)
	// -X left
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), u0, u1, u2, u3)
	// +Y top
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), u0, u1, u2, u3)
	// -Y bottom
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), u0, u1, u2, u3)
}

// addTaperedBox adds a vertically oriented frustum/chamfered prism from y0 to y1.
func (m *matmkMesh) addTaperedBox(cx, y0, y1, z0Bot, z1Bot, z0Top, z1Top, wBot, wTop float64) {
	if y1-y0 <= 1e-6 || wBot <= 1e-6 || wTop <= 1e-6 {
		return
	}
	hb, ht := wBot*0.5, wTop*0.5
	bFL := [3]float64{cx - hb, y0, z1Bot}
	bFR := [3]float64{cx + hb, y0, z1Bot}
	bBL := [3]float64{cx - hb, y0, z0Bot}
	bBR := [3]float64{cx + hb, y0, z0Bot}

	tFL := [3]float64{cx - ht, y1, z1Top}
	tFR := [3]float64{cx + ht, y1, z1Top}
	tBL := [3]float64{cx - ht, y1, z0Top}
	tBR := [3]float64{cx + ht, y1, z0Top}

	u0, u1 := [2]float64{0, 0}, [2]float64{1, 0}
	u2, u3 := [2]float64{1, 1}, [2]float64{0, 1}

	m.addQuad(bFL, bFR, tFR, tFL, u0, u1, u2, u3) // front
	m.addQuad(bBR, bBL, tBL, tBR, u0, u1, u2, u3) // back
	m.addQuad(bFR, bBR, tBR, tFR, u0, u1, u2, u3) // right
	m.addQuad(bBL, bFL, tFL, tBL, u0, u1, u2, u3) // left
	m.addQuad(tFL, tFR, tBR, tBL, u0, u1, u2, u3) // top
	m.addQuad(bBL, bBR, bFR, bFL, u0, u1, u2, u3) // bottom
}

// addCylinderY adds a vertical cylinder centered at (cx, cz) from y0 to y1.
func (m *matmkMesh) addCylinderY(cx, y0, y1, cz, rBot, rTop float64, segs int) {
	if y1-y0 <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) || segs < 3 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p2 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p3 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(p1, p0, p3, p2, [2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1})

		if rTop > 1e-6 {
			ct := [3]float64{cx, y1, cz}
			m.addTri(ct, p2, p3, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
		if rBot > 1e-6 {
			cb := [3]float64{cx, y0, cz}
			m.addTri(cb, p0, p1, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

// addCylinderZ adds a horizontal cylinder along Z from z0 to z1.
func (m *matmkMesh) addCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if z1-z0 <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) || segs < 3 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := [3]float64{cx + r0*c0, cy + r0*s0, z0}
		p1 := [3]float64{cx + r0*c1, cy + r0*s1, z0}
		p2 := [3]float64{cx + r1*c1, cy + r1*s1, z1}
		p3 := [3]float64{cx + r1*c0, cy + r1*s0, z1}
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(p0, p1, p2, p3, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})

		if r1 > 1e-6 {
			cf := [3]float64{cx, cy, z1}
			m.addTri(cf, p3, p2, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
		if r0 > 1e-6 {
			cb := [3]float64{cx, cy, z0}
			m.addTri(cb, p1, p0, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
	}
}

// addConvexDomeZ adds a spherical dome bulging toward +Z (for convex security mirrors and camera lenses).
func (m *matmkMesh) addConvexDomeZ(cx, cy, zBase, rx, ry, bulge float64, rings, segs int) {
	if rx <= 1e-6 || ry <= 1e-6 || bulge <= 1e-6 || rings < 2 || segs < 6 {
		return
	}
	for r := 0; r < rings; r++ {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		phi0 := t0 * (math.Pi * 0.5)
		phi1 := t1 * (math.Pi * 0.5)

		sin0, cos0 := math.Sin(phi0), math.Cos(phi0)
		sin1, cos1 := math.Sin(phi1), math.Cos(phi1)

		for s := 0; s < segs; s++ {
			a0 := 2 * math.Pi * float64(s) / float64(segs)
			a1 := 2 * math.Pi * float64(s+1) / float64(segs)
			ca0, sa0 := math.Cos(a0), math.Sin(a0)
			ca1, sa1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + rx*sin0*ca0, cy + ry*sin0*sa0, zBase + bulge*cos0}
			p01 := [3]float64{cx + rx*sin0*ca1, cy + ry*sin0*sa1, zBase + bulge*cos0}
			p11 := [3]float64{cx + rx*sin1*ca1, cy + ry*sin1*sa1, zBase + bulge*cos1}
			p10 := [3]float64{cx + rx*sin1*ca0, cy + ry*sin1*sa0, zBase + bulge*cos1}

			uv00 := [2]float64{0.5 + 0.5*sin0*ca0, 0.5 + 0.5*sin0*sa0}
			uv01 := [2]float64{0.5 + 0.5*sin0*ca1, 0.5 + 0.5*sin0*sa1}
			uv11 := [2]float64{0.5 + 0.5*sin1*ca1, 0.5 + 0.5*sin1*sa1}
			uv10 := [2]float64{0.5 + 0.5*sin1*ca0, 0.5 + 0.5*sin1*sa0}

			if r == 0 {
				m.addTri(p00, p10, p11, uv00, uv10, uv11)
			} else {
				m.addQuad(p00, p10, p11, p01, uv00, uv10, uv11, uv01)
			}
		}
	}
}

func (m *matmkMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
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

// -----------------------------------------------------------------------------
// Shared ATM Functional Sub-Assemblies
// -----------------------------------------------------------------------------

// matmkAddScreenBay builds the recessed glowing touchscreen display, surrounding
// beveled frame, flanking function keys, top pinhole camera, and convex security mirror.
func matmkAddScreenBay(p *matmkParts, cx, cy, zFace, bayW, bayH float64, tiltX float64, rng *matmkRNG) {
	// Outer recessed bezel housing.
	p.darkBezel.addBoxRot(cx, cy, zFace-0.015, bayW, bayH, 0.055, tiltX, 0, 0)

	// Inner bezel walls forming a true physical recess around the touchscreen.
	scrW := bayW * 0.66
	scrH := bayH * 0.68
	scrX := cx - bayW*0.07
	scrY := cy - bayH*0.03
	frameT := 0.022
	recessD := 0.032

	p.darkBezel.addBoxRot(scrX, scrY+scrH*0.5+frameT*0.5, zFace+0.008, scrW+frameT*2, frameT, recessD, tiltX, 0, 0)
	p.darkBezel.addBoxRot(scrX, scrY-scrH*0.5-frameT*0.5, zFace+0.008, scrW+frameT*2, frameT, recessD, tiltX, 0, 0)
	p.darkBezel.addBoxRot(scrX-scrW*0.5-frameT*0.5, scrY, zFace+0.008, frameT, scrH, recessD, tiltX, 0, 0)
	p.darkBezel.addBoxRot(scrX+scrW*0.5+frameT*0.5, scrY, zFace+0.008, frameT, scrH, recessD, tiltX, 0, 0)

	// Recessed glowing touchscreen glass panel.
	p.screenDisplay.addBoxRot(scrX, scrY, zFace+0.001, scrW-0.008, scrH-0.008, 0.010, tiltX, 0, 0)

	// Subtle horizontal UI header bar embossed on the screen bezel edge.
	p.statusAccent.addBoxRot(scrX, scrY+scrH*0.42, zFace+0.007, scrW*0.86, 0.010, 0.004, tiltX, 0, 0)

	// Flanking physical function selection keys (4 left + 4 right of touchscreen).
	btnW, btnH, btnD := 0.024, 0.018, 0.014
	for side := -1; side <= 1; side += 2 {
		bx := scrX + float64(side)*(scrW*0.5+frameT+btnW*0.65)
		for row := 0; row < 4; row++ {
			by := scrY - scrH*0.30 + float64(row)*(scrH*0.20)
			p.keypadKeys.addBoxRot(bx, by, zFace+0.016, btnW, btnH, btnD, tiltX, 0, 0)
		}
	}

	// Top pinhole surveillance camera above the screen center.
	camX := scrX
	camY := cy + bayH*0.41
	camZ := zFace + 0.015
	p.brushedSteel.addCylinderZ(camX, camY, camZ-0.005, camZ+0.009, 0.018, 0.016, 12)
	p.cameraLens.addConvexDomeZ(camX, camY, camZ+0.007, 0.011, 0.011, 0.005, 4, 12)
	// Tiny camera status indicator LED beside lens.
	p.statusAccent.addBox(camX+0.028, camY, camZ+0.006, 0.008, 0.008, 0.006)

	// Wide-angle security convex mirror mounted to the upper-right of the display.
	mirX := cx + bayW*0.37
	mirY := cy + bayH*0.27
	mirZ := zFace + 0.014
	mirRX := bayW * 0.095
	mirRY := bayH * 0.145
	p.darkBezel.addBox(mirX, mirY, mirZ, mirRX*2.25, mirRY*2.25, 0.016)
	p.chromeMirror.addConvexDomeZ(mirX, mirY, mirZ+0.008, mirRX, mirRY, 0.022+rng.rangeF(0, 0.004), 5, 16)
}

// matmkAddCardAndReceipt builds the anti-skimming card-reader slot with glowing
// green bezel, contactless NFC tap pad, and receipt printer chute.
func matmkAddCardAndReceipt(p *matmkParts, cx, cy, zFace float64) {
	// Card reader module with glowing green translucent bezel.
	cardX := cx
	cardY := cy - 0.02
	p.darkBezel.addBox(cardX, cardY, zFace+0.012, 0.115, 0.072, 0.026)
	// Illuminated green card-slot surround collar.
	p.cardBezelGreen.addBox(cardX, cardY+0.016, zFace+0.028, 0.098, 0.014, 0.022)
	p.cardBezelGreen.addBox(cardX, cardY-0.016, zFace+0.028, 0.098, 0.014, 0.022)
	p.cardBezelGreen.addBox(cardX-0.044, cardY, zFace+0.028, 0.012, 0.044, 0.022)
	p.cardBezelGreen.addBox(cardX+0.044, cardY, zFace+0.028, 0.012, 0.044, 0.022)
	// Dark card entry slit.
	p.cameraLens.addBox(cardX, cardY, zFace+0.026, 0.078, 0.008, 0.014)

	// Contactless NFC tap pad below the card slot.
	nfcY := cardY - 0.072
	p.darkBezel.addBox(cardX, nfcY, zFace+0.010, 0.076, 0.056, 0.014)
	p.statusAccent.addBox(cardX, nfcY, zFace+0.018, 0.042, 0.007, 0.004)
	p.statusAccent.addBox(cardX, nfcY+0.013, zFace+0.018, 0.028, 0.006, 0.004)
	p.statusAccent.addBox(cardX, nfcY-0.013, zFace+0.018, 0.028, 0.006, 0.004)

	// Receipt printer exit slot above the card reader.
	recY := cy + 0.078
	p.brushedSteel.addBox(cardX, recY, zFace+0.010, 0.115, 0.052, 0.020)
	p.darkBezel.addBox(cardX, recY, zFace+0.018, 0.092, 0.024, 0.014)
	p.cameraLens.addBox(cardX, recY, zFace+0.022, 0.082, 0.009, 0.008)
}

// matmkAddKeypadDeck builds the angled stainless-steel PIN keypad desk with
// 4x4 tactile keys and a 3-sided shoulder-surfing privacy shield.
func matmkAddKeypadDeck(p *matmkParts, cx, cy, zFront, deckW, deckD float64) {
	// Angled brushed stainless-steel counter shelf.
	tilt := 0.24
	p.brushedSteel.addBoxRot(cx, cy, zFront+deckD*0.42, deckW, 0.046, deckD, tilt, 0, 0)
	// Underside support wedge.
	p.darkBezel.addBox(cx, cy-0.048, zFront+deckD*0.26, deckW*0.92, 0.068, deckD*0.58)

	// Recessed keypad well positioned left-of-center on the stainless deck.
	kpX := cx - deckW*0.13
	kpY := cy + 0.022
	kpZ := zFront + deckD*0.44
	kpW, kpD := 0.175, 0.145
	p.darkBezel.addBoxRot(kpX, kpY, kpZ, kpW, 0.012, kpD, tilt, 0, 0)

	// 4x4 stainless tactile PIN keypad buttons (numeric + Cancel/Clear/Enter column).
	keyW, keyH, keyD := 0.028, 0.014, 0.022
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			lx := (float64(c) - 1.5) * 0.038
			lz := (float64(r) - 1.5) * 0.031
			rot := matmkRotPoint(lx, 0.010, lz, tilt, 0, 0)
			if c == 3 {
				// Right-hand control keys slightly wider/accented.
				p.chassisAccent.addBoxRot(kpX+rot[0], kpY+rot[1], kpZ+rot[2], keyW*1.12, keyH, keyD, tilt, 0, 0)
			} else {
				p.keypadKeys.addBoxRot(kpX+rot[0], kpY+rot[1], kpZ+rot[2], keyW, keyH, keyD, tilt, 0, 0)
			}
		}
	}

	// 3-sided PIN privacy shield hood around the keypad (left, right, and rear-top overhang).
	shH := 0.088
	shT := 0.012
	p.darkBezel.addBoxRot(kpX-kpW*0.52, kpY+shH*0.45, kpZ-0.005, shT, shH, kpD*1.06, tilt, 0, 0)
	p.darkBezel.addBoxRot(kpX+kpW*0.52, kpY+shH*0.45, kpZ-0.005, shT, shH, kpD*1.06, tilt, 0, 0)
	p.darkBezel.addBoxRot(kpX, kpY+shH*0.86, kpZ-kpD*0.24, kpW*1.08, shT, kpD*0.64, tilt-0.12, 0, 0)

	// Audio accessibility headphone jack & tactile Braille guide plate on right side of deck.
	jackX := cx + deckW*0.28
	p.darkBezel.addBoxRot(jackX, kpY+0.004, kpZ, 0.064, 0.012, 0.052, tilt, 0, 0)
	p.chromeMirror.addCylinderY(jackX, kpY+0.008, kpY+0.018, kpZ, 0.009, 0.009, 10)
}

// matmkAddCashDispenser builds the motorized cash dispenser shutter pocket and
// bill/envelope deposit slot.
func matmkAddCashDispenser(p *matmkParts, cx, cy, zFace, bayW float64) {
	// Outer brushed steel dispenser fascia plate.
	p.brushedSteel.addBox(cx, cy, zFace+0.012, bayW, 0.145, 0.028)

	// Left/center cash dispenser pocket with motorized shutter gate.
	cashX := cx - bayW*0.14
	cashW := bayW * 0.54
	p.darkBezel.addBox(cashX, cy, zFace+0.024, cashW, 0.092, 0.026)
	p.cameraLens.addBox(cashX, cy+0.008, zFace+0.032, cashW-0.024, 0.044, 0.012)
	// Motorized shutter door lip and stainless grab sill.
	p.brushedSteel.addBox(cashX, cy+0.014, zFace+0.036, cashW-0.028, 0.022, 0.008)
	p.brushedSteel.addBox(cashX, cy-0.036, zFace+0.034, cashW, 0.014, 0.028)

	// Right-side bill/check deposit shutter.
	depX := cx + bayW*0.30
	depW := bayW * 0.24
	p.darkBezel.addBox(depX, cy+0.010, zFace+0.022, depW, 0.068, 0.020)
	p.cameraLens.addBox(depX, cy+0.010, zFace+0.030, depW-0.022, 0.012, 0.008)
	p.statusAccent.addBox(depX, cy-0.030, zFace+0.024, depW*0.65, 0.008, 0.006)
}

// matmkAddVaultDoor builds the lower armored vault safe door with external barrel
// hinges, recessed seam frame, combination/key lock dial, T-handle, and kickplate.
func matmkAddVaultDoor(p *matmkParts, cx, yBot, yTop, zFace, doorW float64) {
	doorH := yTop - yBot
	if doorH <= 0.15 {
		return
	}
	cy := 0.5 * (yBot + yTop)

	// Recessed dark seam border around the armored vault door.
	p.darkBezel.addBox(cx, cy, zFace+0.006, doorW+0.028, doorH+0.024, 0.016)
	// Heavy reinforced steel vault door slab.
	p.vaultArmor.addBox(cx, cy, zFace+0.016, doorW, doorH, 0.028)

	// Twin external heavy-duty barrel hinges on the right edge.
	hingeX := cx + doorW*0.5 - 0.004
	for _, frac := range []float64{0.24, 0.76} {
		hy := yBot + doorH*frac
		p.brushedSteel.addCylinderY(hingeX, hy-0.042, hy+0.042, zFace+0.030, 0.016, 0.016, 12)
		p.vaultArmor.addBox(hingeX-0.014, hy, zFace+0.026, 0.028, 0.034, 0.018)
	}

	// Recessed combination lock dial & armored T-handle latch on left-center.
	lockX := cx - doorW*0.24
	lockY := cy + doorH*0.10
	p.darkBezel.addBox(lockX, lockY, zFace+0.030, 0.088, 0.115, 0.014)
	p.chromeMirror.addCylinderZ(lockX, lockY+0.022, zFace+0.034, zFace+0.052, 0.024, 0.022, 16)
	// Vertical T-handle latch.
	p.chromeMirror.addCylinderZ(lockX, lockY-0.028, zFace+0.034, zFace+0.054, 0.012, 0.012, 10)
	p.chromeMirror.addBox(lockX, lockY-0.028, zFace+0.056, 0.068, 0.014, 0.012)

	// Reinforced lower stainless kickplate at ground level.
	p.brushedSteel.addBox(cx, yBot+0.032, zFace+0.026, doorW+0.032, 0.064, 0.014)
}

// matmkAddMarqueeHeader builds the overhead backlit ATM marquee lightbox header.
func matmkAddMarqueeHeader(p *matmkParts, cx, cy, zFace, w, h, d float64, style string) {
	// Outer marquee housing frame.
	p.chassisBody.addBox(cx, cy, zFace-d*0.5, w, h, d)
	p.darkBezel.addBox(cx, cy, zFace+0.004, w*0.92, h*0.80, 0.022)
	// Glowing backlit translucent marquee panel.
	p.marqueeHeader.addBox(cx, cy, zFace+0.014, w*0.86, h*0.66, 0.012)

	// Raised geometric "ATM" emblem bars across the marquee face so silhouette reads crisply.
	barH := h * 0.36
	barZ := zFace + 0.022
	if style == matmkStyleCyber {
		// Angular chevron bars for cyber credit transfer header.
		p.darkBezel.addBoxRot(cx-w*0.26, cy, barZ, 0.018, barH, 0.008, 0, 0, 0.32)
		p.darkBezel.addBoxRot(cx+w*0.26, cy, barZ, 0.018, barH, 0.008, 0, 0, -0.32)
		p.darkBezel.addBox(cx, cy, barZ, w*0.36, 0.016, 0.008)
	} else {
		// Clean bank emblem accent stripe + flanking geometric bars.
		p.chassisAccent.addBox(cx-w*0.30, cy, barZ, 0.022, barH, 0.008)
		p.chassisAccent.addBox(cx+w*0.30, cy, barZ, 0.022, barH, 0.008)
		p.chassisAccent.addBox(cx, cy-h*0.18, barZ, w*0.48, 0.012, 0.006)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Freestanding Bank Lobby ATM Terminal with Privacy Hood
// -----------------------------------------------------------------------------

func matmkBuildLobby(p *matmkParts, rng *matmkRNG) {
	const (
		cabW = 0.86
		cabD = 0.78
		cabH = 2.08
	)

	// Ground anchor plinth & heavy floor baseplate (grounded at y=0).
	p.vaultArmor.addBox(0, 0.035, 0, cabW+0.06, 0.070, cabD+0.08)
	// Four corner floor anchor bolts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.chromeMirror.addCylinderY(sx*(cabW*0.5+0.015), 0.068, 0.084, sz*(cabD*0.5+0.020), 0.012, 0.012, 8)
		}
	}

	// Lower armored vault cabinet body (y: 0.07 .. 0.92).
	p.chassisBody.addBox(0, 0.495, -0.02, cabW, 0.85, cabD-0.04)
	matmkAddVaultDoor(p, 0, 0.11, 0.84, cabD*0.5-0.04, cabW*0.80)

	// Mid recessed interaction torso (y: 0.92 .. 1.72) set slightly back for ergonomic knee/hand clearance.
	p.chassisBody.addBox(0, 1.32, -0.07, cabW, 0.80, cabD-0.14)
	// Brushed stainless steel central faceplate backing.
	zFace := cabD*0.5 - 0.14
	p.brushedSteel.addBox(0, 1.34, zFace, cabW*0.88, 0.74, 0.020)

	// Angled stainless PIN keypad shelf with privacy shield.
	matmkAddKeypadDeck(p, 0, 0.99, zFace, cabW*0.84, 0.25)

	// Cash & deposit dispenser bay just below the keypad shelf.
	matmkAddCashDispenser(p, 0, 0.87, cabD*0.5-0.04, cabW*0.80)

	// Recessed touchscreen display + convex mirror + pinhole camera.
	matmkAddScreenBay(p, -0.06, 1.44, zFace+0.012, 0.56, 0.42, -0.10, rng)

	// Card reader with glowing green bezel, NFC pad, and receipt slot on the right column.
	matmkAddCardAndReceipt(p, 0.28, 1.36, zFace+0.012)

	// Side privacy hood wings extending forward around the upper bay.
	hoodD := 0.34
	wingT := 0.048
	for _, side := range []float64{-1, 1} {
		wx := side * (cabW*0.5 - wingT*0.5)
		p.chassisBody.addTaperedBox(wx, 0.92, 1.76, zFace-0.02, zFace+hoodD, zFace-0.02, zFace+hoodD*0.72, wingT, wingT)
		// Contrasting front vertical accent trim strip along privacy wing edge.
		p.chassisAccent.addBox(wx, 1.34, zFace+hoodD*0.86, wingT+0.008, 0.78, 0.026)
	}

	// Overhead sloped canopy & backlit ATM marquee header (y: 1.72 .. 2.08).
	p.chassisBody.addTaperedBox(0, 1.72, 1.82, -cabD*0.5, zFace+hoodD*0.78, -cabD*0.5, zFace+hoodD*0.66, cabW+0.04, cabW+0.04)
	matmkAddMarqueeHeader(p, 0, 1.94, zFace+hoodD*0.56, cabW+0.02, 0.26, cabD*0.76, matmkStyleLobby)
	// Downward canopy task-light strip illuminating the keypad.
	p.statusAccent.addBox(0, 1.715, zFace+0.14, cabW*0.68, 0.012, 0.036)

	// Rear ventilation louvers & service access panel.
	louverCount := 5 + rng.intN(3)
	for i := 0; i < louverCount; i++ {
		ly := 1.18 + float64(i)*0.055
		p.darkBezel.addBox(0, ly, -cabD*0.5-0.006, cabW*0.58, 0.018, 0.014)
	}
	p.vaultArmor.addBox(0, 0.48, -cabD*0.5-0.004, cabW*0.74, 0.68, 0.016)
}

// -----------------------------------------------------------------------------
// Style 2: Recessed Wall-Mount Street Cash Dispenser
// -----------------------------------------------------------------------------

func matmkBuildWall(p *matmkParts, rng *matmkRNG) {
	const (
		frameW = 1.24
		frameH = 1.96
		wallD  = 0.56
	)

	// Exterior architectural surround fascia / mounting wall sleeve (grounded at y=0).
	p.vaultArmor.addBox(0, frameH*0.5, -wallD*0.32, frameW, frameH, wallD*0.36)

	// Raised stainless-steel anti-vandal surround flange around the recessed alcove.
	alcW := 0.88
	alcH := 1.48
	alcBot := 0.28
	alcTop := alcBot + alcH
	flangeT := 0.08
	zWallFront := -wallD * 0.14

	// Left, right, top, and bottom surround pilasters.
	p.chassisBody.addBox(-alcW*0.5-flangeT*0.5, frameH*0.5, zWallFront+0.08, flangeT, frameH, 0.18)
	p.chassisBody.addBox(alcW*0.5+flangeT*0.5, frameH*0.5, zWallFront+0.08, flangeT, frameH, 0.18)
	p.chassisBody.addBox(0, alcTop+0.10, zWallFront+0.08, frameW, 0.20, 0.18)
	p.chassisBody.addBox(0, alcBot*0.5, zWallFront+0.06, frameW, alcBot, 0.14)

	// Weather-protective overhanging street rain hood canopy with drip lip.
	p.chassisAccent.addTaperedBox(0, alcTop+0.02, alcTop+0.12, zWallFront, zWallFront+0.42, zWallFront, zWallFront+0.36, alcW+flangeT*2.2, alcW+flangeT*2.2)
	// Side rain/glare baffles.
	for _, side := range []float64{-1, 1} {
		p.chassisAccent.addTaperedBox(side*(alcW*0.5+0.03), 0.86, alcTop+0.04, zWallFront, zWallFront+0.36, zWallFront, zWallFront+0.38, 0.036, 0.036)
	}

	// Overhead backlit street ATM marquee header integrated above the rain canopy.
	matmkAddMarqueeHeader(p, 0, frameH-0.12, zWallFront+0.18, alcW+0.16, 0.22, 0.22, matmkStyleWall)

	// Recessed through-wall stainless-steel faceplate inside the alcove.
	zRecess := zWallFront + 0.02
	p.brushedSteel.addBox(0, 1.06, zRecess, alcW, alcH-0.04, 0.030)

	// Lower through-wall armored vault safe bezel & deposit chute.
	matmkAddVaultDoor(p, 0, 0.30, 0.78, zRecess+0.010, alcW*0.86)

	// Motorized cash dispenser bay & bill deposit slot.
	matmkAddCashDispenser(p, 0, 0.86, zRecess+0.012, alcW*0.84)

	// Compact angled stainless PIN keypad shelf with privacy hood.
	matmkAddKeypadDeck(p, 0, 1.01, zRecess+0.010, alcW*0.84, 0.22)

	// Recessed touchscreen display + convex street mirror + top pinhole camera.
	matmkAddScreenBay(p, -0.06, 1.40, zRecess+0.016, 0.56, 0.40, -0.08, rng)

	// Card reader with glowing green bezel, NFC tap pad, and receipt slot.
	matmkAddCardAndReceipt(p, 0.29, 1.34, zRecess+0.016)

	// Overhead alcove downlight bar under the rain canopy.
	p.statusAccent.addBox(0, alcTop-0.01, zWallFront+0.22, alcW*0.72, 0.014, 0.030)

	// Heavy corner anti-tamper security bolts on the outer surround frame.
	for _, sx := range []float64{-1, 1} {
		for _, by := range []float64{0.16, 0.96, 1.74} {
			p.chromeMirror.addCylinderZ(sx*(frameW*0.46), by, zWallFront+0.15, zWallFront+0.18, 0.014, 0.012, 8)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Cyberpunk Neon Crypto/Credit Transfer Terminal
// -----------------------------------------------------------------------------

func matmkBuildCyber(p *matmkParts, rng *matmkRNG) {
	const (
		cabW = 0.94
		cabD = 0.84
	)

	// Beveled hexagonal-feel cyber armored plinth grounded at y=0.
	p.vaultArmor.addTaperedBox(0, 0.0, 0.12, -cabD*0.48, cabD*0.50, -cabD*0.44, cabD*0.44, cabW+0.14, cabW+0.04)
	// Glowing under-plinth neon ground trim bar.
	p.statusAccent.addBox(0, 0.055, cabD*0.48, cabW*0.88, 0.018, 0.020)

	// Lower faceted armored crypto-vault base (y: 0.12 .. 0.90).
	p.chassisBody.addTaperedBox(0, 0.12, 0.90, -cabD*0.44, cabD*0.42, -cabD*0.42, cabD*0.36, cabW, cabW*0.96)
	matmkAddVaultDoor(p, 0, 0.16, 0.80, cabD*0.38, cabW*0.76)

	// Cantilevered upper cyber-console chassis (y: 0.90 .. 1.82).
	p.chassisBody.addTaperedBox(0, 0.90, 1.82, -cabD*0.42, cabD*0.24, -cabD*0.46, cabD*0.32, cabW*0.94, cabW*1.02)
	zFace := cabD * 0.28
	p.brushedSteel.addBox(0, 1.36, zFace, cabW*0.84, 0.78, 0.022)

	// Motorized credit/cash dispenser bay.
	matmkAddCashDispenser(p, 0, 0.88, cabD*0.36, cabW*0.78)

	// Angled cyber stainless PIN keypad deck + privacy shield.
	matmkAddKeypadDeck(p, 0, 1.03, zFace, cabW*0.82, 0.26)

	// Recessed glowing cyan touchscreen + security mirror + pinhole camera.
	matmkAddScreenBay(p, -0.06, 1.46, zFace+0.014, 0.58, 0.44, -0.14, rng)

	// Card / credchip reader with glowing green bezel, NFC tap pad, and receipt slot.
	matmkAddCardAndReceipt(p, 0.29, 1.38, zFace+0.014)

	// Angular cantilevered privacy visor wings with vertical glowing neon light rails.
	for _, side := range []float64{-1, 1} {
		wx := side * (cabW * 0.50)
		p.chassisAccent.addTaperedBox(wx, 0.86, 1.88, zFace-0.06, zFace+0.36, zFace-0.06, zFace+0.44, 0.056, 0.044)
		// Vertical full-height glowing neon edge strip along outer visor wing.
		p.statusAccent.addBox(wx+side*0.022, 1.38, zFace+0.38, 0.016, 0.94, 0.022)
		// Lower side cooling rib fins.
		for k := 0; k < 4; k++ {
			fy := 0.28 + float64(k)*0.13
			p.chassisAccent.addBox(wx+side*0.025, fy, 0.0, 0.036, 0.045, cabD*0.62)
		}
	}

	// Swept cantilevered overhead visor hood & dual-fin neon marquee header (y: 1.82 .. 2.24).
	p.chassisBody.addTaperedBox(0, 1.80, 1.92, -cabD*0.48, zFace+0.46, -cabD*0.42, zFace+0.34, cabW+0.10, cabW+0.04)
	matmkAddMarqueeHeader(p, 0, 2.06, zFace+0.26, cabW+0.06, 0.28, 0.34, matmkStyleCyber)
	// Overhead dorsal antenna / satellite uplink fin.
	finX := -0.22 + rng.rangeF(0, 0.44)
	p.chassisAccent.addBox(finX, 2.24, -0.08, 0.042, 0.14, 0.34)
	p.statusAccent.addBox(finX, 2.31, -0.08, 0.014, 0.018, 0.30)

	// Rear server heat-sink fins & twin vertical power/data conduits.
	for i := 0; i < 6; i++ {
		fx := -cabW*0.32 + float64(i)*(cabW*0.64/5.0)
		p.darkBezel.addBox(fx, 1.36, -cabD*0.48, 0.022, 0.82, 0.055)
	}
	for _, sx := range []float64{-0.26, 0.26} {
		p.vaultArmor.addCylinderY(sx, 0.12, 1.84, -cabD*0.49, 0.026, 0.026, 10)
		p.statusAccent.addCylinderY(sx, 0.45, 0.55, -cabD*0.49, 0.030, 0.030, 10)
		p.statusAccent.addCylinderY(sx, 1.35, 1.45, -cabD*0.49, 0.030, 0.030, 10)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly, Scaling, Grounding & GLB Export
// -----------------------------------------------------------------------------

func matmkBuild(opts matmkOptions) (*scenemodel.Built, matmkReport, error) {
	if !matmkValidStyle(opts.Style) {
		return nil, matmkReport{}, fmt.Errorf("gen mesh atmkiosk: invalid style %q", opts.Style)
	}
	if opts.Material == "" {
		opts.Material = matmkDefaultMaterial(opts.Style)
	}
	if !matmkValidMaterial(opts.Material) {
		return nil, matmkReport{}, fmt.Errorf("gen mesh atmkiosk: invalid material %q", opts.Material)
	}

	rng := matmkNewRNG(opts.Seed)
	p := matmkNewParts()

	switch opts.Style {
	case matmkStyleLobby:
		matmkBuildLobby(p, rng)
	case matmkStyleWall:
		matmkBuildWall(p, rng)
	case matmkStyleCyber:
		matmkBuildCyber(p, rng)
	}

	specs := matmkPaletteSpecs(opts.Style, opts.Material, opts.Lit)
	meshes := [12]*matmkMesh{
		p.chassisBody,
		p.chassisAccent,
		p.brushedSteel,
		p.darkBezel,
		p.vaultArmor,
		p.chromeMirror,
		p.keypadKeys,
		p.screenDisplay,
		p.marqueeHeader,
		p.cardBezelGreen,
		p.statusAccent,
		p.cameraLens,
	}

	rawMin, rawMax := matmkComputeBounds(meshes[:])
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
			Name: spec.name,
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
			Mesh: render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("atm_kiosk")
	if err := root.AddChild(node); err != nil {
		return nil, matmkReport{}, fmt.Errorf("gen mesh atmkiosk: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"atm_kiosk": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "atm_kiosk",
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
	bMin, bMax := matmkComputeBounds(meshes[:])
	bMin = matmkCleanVec3(bMin)
	bMax = matmkCleanVec3(bMax)

	rep := matmkReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Width:     matmkRound5(bMax[0] - bMin[0]),
		Depth:     matmkRound5(bMax[2] - bMin[2]),
		Height:    matmkRound5(bMax[1] - bMin[1]),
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

func matmkComputeBounds(meshes []*matmkMesh) ([3]float64, [3]float64) {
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

func matmkRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func matmkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{matmkRound5(v[0]), matmkRound5(v[1]), matmkRound5(v[2])}
}

func matmkWriteGLB(outPath string, opts matmkOptions) (matmkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return matmkReport{}, errors.New("gen mesh atmkiosk: output path is required")
	}

	built, rep, err := matmkBuild(opts)
	if err != nil {
		return matmkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return matmkReport{}, fmt.Errorf("gen mesh atmkiosk: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return matmkReport{}, fmt.Errorf("gen mesh atmkiosk: mkdir: %w", err)
	}
	if err := matmkWriteFileAtomic(outPath, glbBytes); err != nil {
		return matmkReport{}, fmt.Errorf("gen mesh atmkiosk: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func matmkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshatmkiosk-*.tmp")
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
