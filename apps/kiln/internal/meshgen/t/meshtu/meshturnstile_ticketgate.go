package meshtu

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

// mtckgCommand builds the flap-gate, tripod and canopy-fullheight styles of kiln gen mesh turnstile, the models kiln gen mesh ticketgate made before it was merged into turnstile.
var mtckgCommand = &clikit.Command{
	Name:   "meshturnstile",
	Define: mtckgDefine,
}

const (
	mtckgDefaultStyle    = "subway"
	mtckgDefaultLanes    = 2
	mtckgDefaultOpen     = 0.0
	mtckgDefaultLit      = true
	mtckgDefaultMaterial = "steel"
	mtckgDefaultSeed     = int64(1)

	mtckgMinLanes = 1
	mtckgMaxLanes = 4

	mtckgMinWidth  = 0.5
	mtckgMaxWidth  = 20.0
	mtckgMinDepth  = 0.4
	mtckgMaxDepth  = 10.0
	mtckgMinHeight = 0.6
	mtckgMaxHeight = 6.0
)

type mtckgOptions struct {
	Style    string
	Lanes    int
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Material string
	Seed     int64
}

type mtckgReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Lanes     int        `json:"lanes"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Material  string     `json:"material"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtckgResult struct {
	clikit.Result
	mtckgReport
}

func mtckgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		lanes    int
		width    float64
		depth    float64
		height   float64
		openFrac float64
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtckgDefaultStyle, "ticket gate `style`: subway, tripod, or fullheight")
	fs.IntVar(&lanes, "lanes", mtckgDefaultLanes, "number of passage `lanes` (1..4)")
	fs.Float64Var(&width, "width", 0, "overall bank `width` along X in meters (0 = style default; 0.5..20.0)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` along Z in meters (0 = style default; 0.4..10.0)")
	fs.Float64Var(&height, "height", 0, "overall `height` along Y in meters (0 = style default; 0.6..6.0)")
	fs.Float64Var(&openFrac, "open", mtckgDefaultOpen, "flap retraction or rotor opening `fraction` (0..1)")
	fs.BoolVar(&lit, "lit", mtckgDefaultLit, "enable glowing IC card tap reader pads, ticket slot guides, and green/red lane arrow indicators")
	fs.StringVar(&material, "material", mtckgDefaultMaterial, "material finish `preset`: steel, dark, brass, or transit")
	fs.Int64Var(&seed, "seed", mtckgDefaultSeed, "deterministic PRNG `seed` for lane indicator direction and rotor variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh turnstile takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh turnstile needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mtckgValidStyle(style) {
			return clikit.Usagef("-style must be subway, tripod, or fullheight, got %q", style)
		}
		if lanes < mtckgMinLanes || lanes > mtckgMaxLanes {
			return clikit.Usagef("-lanes must be in [%d, %d], got %d", mtckgMinLanes, mtckgMaxLanes, lanes)
		}
		if !mtckgValidDim(width, mtckgMinWidth, mtckgMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mtckgMinWidth, mtckgMaxWidth, width)
		}
		if !mtckgValidDim(depth, mtckgMinDepth, mtckgMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mtckgMinDepth, mtckgMaxDepth, depth)
		}
		if !mtckgValidDim(height, mtckgMinHeight, mtckgMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mtckgMinHeight, mtckgMaxHeight, height)
		}
		if math.IsNaN(openFrac) || math.IsInf(openFrac, 0) || openFrac < 0 || openFrac > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", openFrac)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mtckgDefaultMaterial
		}
		if !mtckgValidMaterial(material) {
			return clikit.Usagef("-material must be steel, dark, brass, or transit, got %q", material)
		}

		opts := mtckgOptions{
			Style:    style,
			Lanes:    lanes,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     openFrac,
			Lit:      lit,
			Material: material,
			Seed:     seed,
		}

		rep, err := mtckgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtckgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshturnstile"},
			mtckgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, lanes=%d, size=%.2fx%.2fx%.2f, open=%.2f, lit=%t, material=%s, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Lanes, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Material, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtckgValidStyle(style string) bool {
	switch style {
	case "subway", "tripod", "fullheight":
		return true
	default:
		return false
	}
}

func mtckgValidMaterial(mat string) bool {
	switch mat {
	case "steel", "dark", "brass", "transit":
		return true
	default:
		return false
	}
}

func mtckgValidDim(v, lo, hi float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v == 0 || (v >= lo && v <= hi)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mtckgRNG struct {
	state uint64
}

func mtckgNewRNG(seed int64) *mtckgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtckgRNG{state: s}
}

func (r *mtckgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtckgRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtckgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mtckgMatSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mtckgParts struct {
	stainless  *mtckgMesh
	panel      *mtckgMesh
	darkMetal  *mtckgMesh
	acrylic    *mtckgMesh
	flapTrim   *mtckgMesh
	rubber     *mtckgMesh
	readerPad  *mtckgMesh
	greenLight *mtckgMesh
	redLight   *mtckgMesh
	screenGlow *mtckgMesh
}

func mtckgNewParts() *mtckgParts {
	return &mtckgParts{
		stainless:  &mtckgMesh{},
		panel:      &mtckgMesh{},
		darkMetal:  &mtckgMesh{},
		acrylic:    &mtckgMesh{},
		flapTrim:   &mtckgMesh{},
		rubber:     &mtckgMesh{},
		readerPad:  &mtckgMesh{},
		greenLight: &mtckgMesh{},
		redLight:   &mtckgMesh{},
		screenGlow: &mtckgMesh{},
	}
}

func mtckgPaletteSpecs(preset string, lit bool) [10]mtckgMatSpec {
	stainless := mtckgMatSpec{name: "brushed_stainless", color: [3]float32{0.78, 0.80, 0.83}, roughness: 0.26, metallic: 0.90}
	panel := mtckgMatSpec{name: "cabinet_panel", color: [3]float32{0.22, 0.27, 0.34}, roughness: 0.38, metallic: 0.24}
	darkMetal := mtckgMatSpec{name: "dark_steel", color: [3]float32{0.15, 0.16, 0.18}, roughness: 0.42, metallic: 0.62}
	acrylic := mtckgMatSpec{name: "tempered_acrylic", color: [3]float32{0.58, 0.80, 0.90}, roughness: 0.10, metallic: 0.08}
	flapTrim := mtckgMatSpec{name: "flap_warning_trim", color: [3]float32{0.84, 0.16, 0.14}, roughness: 0.34, metallic: 0.04}
	rubber := mtckgMatSpec{name: "rubber_bumper", color: [3]float32{0.10, 0.10, 0.11}, roughness: 0.86, metallic: 0.0}

	switch preset {
	case "dark":
		stainless = mtckgMatSpec{name: "brushed_stainless", color: [3]float32{0.25, 0.27, 0.30}, roughness: 0.34, metallic: 0.80}
		panel = mtckgMatSpec{name: "cabinet_panel", color: [3]float32{0.12, 0.13, 0.16}, roughness: 0.44, metallic: 0.28}
		darkMetal = mtckgMatSpec{name: "dark_steel", color: [3]float32{0.08, 0.08, 0.09}, roughness: 0.48, metallic: 0.65}
		acrylic = mtckgMatSpec{name: "tempered_acrylic", color: [3]float32{0.36, 0.56, 0.68}, roughness: 0.12, metallic: 0.10}
		flapTrim = mtckgMatSpec{name: "flap_warning_trim", color: [3]float32{0.92, 0.46, 0.08}, roughness: 0.32, metallic: 0.04}
	case "brass":
		stainless = mtckgMatSpec{name: "brushed_stainless", color: [3]float32{0.78, 0.64, 0.36}, roughness: 0.30, metallic: 0.88}
		panel = mtckgMatSpec{name: "cabinet_panel", color: [3]float32{0.14, 0.24, 0.19}, roughness: 0.40, metallic: 0.18}
		darkMetal = mtckgMatSpec{name: "dark_steel", color: [3]float32{0.22, 0.17, 0.12}, roughness: 0.44, metallic: 0.58}
		acrylic = mtckgMatSpec{name: "tempered_acrylic", color: [3]float32{0.78, 0.72, 0.54}, roughness: 0.12, metallic: 0.08}
		flapTrim = mtckgMatSpec{name: "flap_warning_trim", color: [3]float32{0.66, 0.14, 0.14}, roughness: 0.36, metallic: 0.06}
	case "transit":
		stainless = mtckgMatSpec{name: "brushed_stainless", color: [3]float32{0.80, 0.82, 0.85}, roughness: 0.24, metallic: 0.90}
		panel = mtckgMatSpec{name: "cabinet_panel", color: [3]float32{0.11, 0.30, 0.62}, roughness: 0.36, metallic: 0.14}
		darkMetal = mtckgMatSpec{name: "dark_steel", color: [3]float32{0.13, 0.16, 0.22}, roughness: 0.42, metallic: 0.58}
		acrylic = mtckgMatSpec{name: "tempered_acrylic", color: [3]float32{0.50, 0.76, 0.94}, roughness: 0.10, metallic: 0.08}
		flapTrim = mtckgMatSpec{name: "flap_warning_trim", color: [3]float32{0.88, 0.15, 0.15}, roughness: 0.32, metallic: 0.04}
	}

	readerPad := mtckgMatSpec{name: "ic_reader_pad", color: [3]float32{0.10, 0.26, 0.42}, roughness: 0.24, metallic: 0.08}
	greenLight := mtckgMatSpec{name: "lane_indicator_green", color: [3]float32{0.12, 0.42, 0.22}, roughness: 0.22, metallic: 0.04}
	redLight := mtckgMatSpec{name: "lane_indicator_red", color: [3]float32{0.44, 0.10, 0.10}, roughness: 0.22, metallic: 0.04}
	screenGlow := mtckgMatSpec{name: "fare_display_screen", color: [3]float32{0.12, 0.18, 0.22}, roughness: 0.18, metallic: 0.05}

	if lit {
		readerPad.color = [3]float32{0.18, 0.64, 0.96}
		readerPad.emissive = [3]float32{0.14, 0.68, 1.00}
		greenLight.color = [3]float32{0.16, 0.92, 0.40}
		greenLight.emissive = [3]float32{0.12, 0.96, 0.38}
		redLight.color = [3]float32{0.96, 0.18, 0.16}
		redLight.emissive = [3]float32{1.00, 0.16, 0.14}
		screenGlow.color = [3]float32{0.86, 0.95, 0.98}
		screenGlow.emissive = [3]float32{0.48, 0.78, 0.88}
	}

	return [10]mtckgMatSpec{
		stainless,
		panel,
		darkMetal,
		acrylic,
		flapTrim,
		rubber,
		readerPad,
		greenLight,
		redLight,
		screenGlow,
	}
}

// -----------------------------------------------------------------------------
// Geometry Primitives
// -----------------------------------------------------------------------------

type mtckgMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mtckgRotPoint(x, y, z, rx, ry, rz float64) [3]float64 {
	// Z -> X -> Y intrinsic rotation order.
	crz, srz := math.Cos(rz), math.Sin(rz)
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)

	x1 := x*crz - y*srz
	y1 := x*srz + y*crz
	z1 := z

	y2 := y1*crx - z1*srx
	z2 := y1*srx + z1*crx
	x2 := x1

	x3 := x2*cry + z2*sry
	z3 := -x2*sry + z2*cry
	y3 := y2
	return [3]float64{x3, y3, z3}
}

func (m *mtckgMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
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

func (m *mtckgMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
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

func (m *mtckgMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxRot(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mtckgMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		p := mtckgRotPoint(lx, ly, lz, rx, ry, rz)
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
	m.addQuad(p001, p101, p111, p011, u00, u10, u11, u01) // +Z
	m.addQuad(p100, p000, p010, p110, u00, u10, u11, u01) // -Z
	m.addQuad(p101, p100, p110, p111, u00, u10, u11, u01) // +X
	m.addQuad(p000, p001, p011, p010, u00, u10, u11, u01) // -X
	m.addQuad(p011, p111, p110, p010, u00, u10, u11, u01) // +Y
	m.addQuad(p000, p100, p101, p001, u00, u10, u11, u01) // -Y
}

// addChamferedPrism builds a vertical octagonal-chamfered cabinet body along Y.
func (m *mtckgMesh) addChamferedPrism(cx, y0, y1, cz, sx, sz, bevel float64) {
	if sx <= 1e-6 || sz <= 1e-6 || y1 <= y0+1e-6 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	b := math.Min(bevel, math.Min(hx*0.45, hz*0.45))
	if b <= 1e-5 {
		m.addBox(cx, 0.5*(y0+y1), cz, sx, y1-y0, sz)
		return
	}
	// Counter-clockwise perimeter in XZ when viewed from +Y.
	ring := [8][2]float64{
		{cx - hx + b, cz + hz},
		{cx + hx - b, cz + hz},
		{cx + hx, cz + hz - b},
		{cx + hx, cz - hz + b},
		{cx + hx - b, cz - hz},
		{cx - hx + b, cz - hz},
		{cx - hx, cz - hz + b},
		{cx - hx, cz + hz - b},
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		p0 := [3]float64{ring[i][0], y0, ring[i][1]}
		p1 := [3]float64{ring[j][0], y0, ring[j][1]}
		p2 := [3]float64{ring[j][0], y1, ring[j][1]}
		p3 := [3]float64{ring[i][0], y1, ring[i][1]}
		u0 := float64(i) / 8.0
		u1 := float64(i+1) / 8.0
		m.addQuad(p0, p1, p2, p3, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
	}
	topCenter := [3]float64{cx, y1, cz}
	botCenter := [3]float64{cx, y0, cz}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		ti := [3]float64{ring[i][0], y1, ring[i][1]}
		tj := [3]float64{ring[j][0], y1, ring[j][1]}
		bi := [3]float64{ring[i][0], y0, ring[i][1]}
		bj := [3]float64{ring[j][0], y0, ring[j][1]}
		m.addTri(topCenter, ti, tj, [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{1, 1})
		m.addTri(botCenter, bj, bi, [2]float64{0.5, 0.5}, [2]float64{1, 1}, [2]float64{1, 0})
	}
}

func (m *mtckgMesh) addTubeSegment(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	if segs < 4 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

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

// addHorizArcTube sweeps a circular tube along a horizontal arc in the XZ plane at height y.
func (m *mtckgMesh) addHorizArcTube(cx, y, cz, majorR, tubeR, a0, a1 float64, arcSegs, tubeSegs int) {
	if arcSegs < 2 || tubeSegs < 4 || majorR <= 1e-6 || tubeR <= 1e-6 {
		return
	}
	pt := func(a, phi float64) [3]float64 {
		ca, sa := math.Cos(a), math.Sin(a)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rr := majorR + tubeR*cp
		return [3]float64{
			cx + rr*ca,
			y + tubeR*sp,
			cz + rr*sa,
		}
	}
	for i := 0; i < arcSegs; i++ {
		t0 := a0 + (a1-a0)*float64(i)/float64(arcSegs)
		t1 := a0 + (a1-a0)*float64(i+1)/float64(arcSegs)
		u0 := float64(i) / float64(arcSegs)
		u1 := float64(i+1) / float64(arcSegs)
		for j := 0; j < tubeSegs; j++ {
			p0 := 2.0 * math.Pi * float64(j) / float64(tubeSegs)
			p1 := 2.0 * math.Pi * float64(j+1) / float64(tubeSegs)
			v0 := float64(j) / float64(tubeSegs)
			v1 := float64(j+1) / float64(tubeSegs)
			q00 := pt(t0, p0)
			q10 := pt(t1, p0)
			q11 := pt(t1, p1)
			q01 := pt(t0, p1)
			m.addQuad(q00, q01, q11, q10, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Indicator & Hardware Builders
// -----------------------------------------------------------------------------

// mtckgAddLaneIndicator adds a recessed dark indicator housing with either a
// glowing green arrow chevron or a glowing red X cross on a +Z or -Z face.
func mtckgAddLaneIndicator(p *mtckgParts, cx, cy, zFace, dirZ, size float64, isGreen bool) {
	// Dark bezel housing slightly protruding from the face.
	bezelDepth := 0.014
	p.darkMetal.addBox(cx, cy, zFace+dirZ*bezelDepth*0.45, size*1.32, size*1.32, bezelDepth)

	zSym := zFace + dirZ*(bezelDepth+0.004)
	symThick := 0.008
	if isGreen {
		// Vertical arrow shaft + two angled chevron wings pointing down/inward.
		p.greenLight.addBox(cx, cy+size*0.04, zSym, size*0.20, size*0.58, symThick)
		p.greenLight.addBoxRot(cx-size*0.16, cy-size*0.14, zSym, size*0.17, size*0.42, symThick, 0, 0, 0.78)
		p.greenLight.addBoxRot(cx+size*0.16, cy-size*0.14, zSym, size*0.17, size*0.42, symThick, 0, 0, -0.78)
	} else {
		// Red stop X cross.
		p.redLight.addBoxRot(cx, cy, zSym, size*0.18, size*0.84, symThick, 0, 0, 0.785)
		p.redLight.addBoxRot(cx, cy, zSym, size*0.18, size*0.84, symThick, 0, 0, -0.785)
	}
}

// mtckgAddCardReaderDeck adds a sloped contactless IC card tap pad and compact
// fare readout display on top of a stanchion cabinet.
func mtckgAddCardReaderDeck(p *mtckgParts, cx, yTop, zPos, dirZ, cabW float64) {
	padW := cabW * 0.68
	padL := 0.14
	tilt := -dirZ * 0.34 // sloped toward approaching passenger

	// Angled dark bezel pedestal.
	p.darkMetal.addBoxRot(cx, yTop+0.022, zPos, padW+0.026, 0.030, padL+0.026, tilt, 0, 0)
	// Glowing contactless IC card tap pad surface.
	p.readerPad.addBoxRot(cx, yTop+0.038, zPos+dirZ*0.006, padW, 0.010, padL, tilt, 0, 0)
	// Raised inner contactless icon ring bar on the pad.
	p.screenGlow.addBoxRot(cx, yTop+0.044, zPos+dirZ*0.008, padW*0.52, 0.004, padL*0.14, tilt, 0, 0)

	// Small fare/balance LCD display behind the reader pad.
	zDisp := zPos - dirZ*(padL*0.86)
	p.darkMetal.addBoxRot(cx, yTop+0.024, zDisp, padW*0.86, 0.024, 0.072, tilt*0.75, 0, 0)
	p.screenGlow.addBoxRot(cx, yTop+0.036, zDisp+dirZ*0.004, padW*0.72, 0.007, 0.052, tilt*0.75, 0, 0)
}

// mtckgAddTicketSlot adds a recessed magnetic paper ticket insertion slot with
// a dark metal throat bezel and subtle guide LED bar.
func mtckgAddTicketSlot(p *mtckgParts, cx, cy, zFace, dirZ, cabW float64) {
	slotW := cabW * 0.56
	// Outer recessed bezel frame.
	p.darkMetal.addBox(cx, cy, zFace+dirZ*0.010, slotW+0.036, 0.056, 0.020)
	// Upper and lower lip plates forming the horizontal slot mouth.
	p.stainless.addBox(cx, cy+0.016, zFace+dirZ*0.018, slotW+0.012, 0.012, 0.012)
	p.stainless.addBox(cx, cy-0.016, zFace+dirZ*0.018, slotW+0.012, 0.012, 0.012)
	// Illuminated slot guide strip above the mouth.
	p.screenGlow.addBox(cx, cy+0.026, zFace+dirZ*0.021, slotW*0.78, 0.006, 0.006)
}

// -----------------------------------------------------------------------------
// Style 1: Subway Automatic Flap-Barrier Ticket Gate
// -----------------------------------------------------------------------------

func mtckgBuildSubway(p *mtckgParts, opts mtckgOptions, rng *mtckgRNG) {
	cabW := 0.26
	laneW := 0.62
	cabD := 1.56
	cabH := 1.00
	nCabs := opts.Lanes + 1
	pitch := cabW + laneW
	totalW := float64(nCabs)*cabW + float64(opts.Lanes)*laneW
	xStart := -0.5*totalW + 0.5*cabW

	// Decide per-lane green/red direction deterministically so both green and red
	// indicators always appear across the gate bank.
	laneForward := make([]bool, opts.Lanes)
	flipBias := rng.float01() < 0.5
	for l := 0; l < opts.Lanes; l++ {
		if l == 0 {
			laneForward[l] = true
		} else if l%2 == 1 {
			laneForward[l] = !flipBias
		} else {
			laneForward[l] = flipBias
		}
	}

	// Build N+1 stainless-steel stanchion cabinets.
	for i := 0; i < nCabs; i++ {
		cx := xStart + float64(i)*pitch

		// Floor rubber vibration pad & recessed dark toe-kick plinth.
		p.rubber.addBox(cx, 0.006, 0, cabW*0.92, 0.012, cabD*0.95)
		p.darkMetal.addChamferedPrism(cx, 0.012, 0.070, 0, cabW*0.86, cabD*0.92, 0.028)

		// Main chamfered brushed stainless-steel cabinet body.
		p.stainless.addChamferedPrism(cx, 0.070, cabH-0.045, 0, cabW, cabD, 0.042)

		// Top brushed stainless-steel overhanging deck cap with beveled ends.
		p.stainless.addChamferedPrism(cx, cabH-0.045, cabH, 0, cabW+0.014, cabD+0.020, 0.046)
		// Subtle central longitudinal seam trim strip on top deck.
		p.darkMetal.addBox(cx, cabH+0.002, 0, 0.014, 0.005, cabD*0.58)

		// Side recessed service panels on left (-X) and right (+X) cabinet walls.
		panelH := 0.64
		panelY := 0.46
		for _, side := range []float64{-1, 1} {
			px := cx + side*(cabW*0.5+0.003)
			// Front and rear side service panels flanking the central flap pocket.
			p.panel.addBox(px, panelY, 0.42, 0.008, panelH, 0.46)
			p.panel.addBox(px, panelY, -0.42, 0.008, panelH, 0.46)
			// Key-lock cylinder boss on each side panel.
			p.darkMetal.addTubeSegment(
				[3]float64{px, panelY + 0.24, 0.56},
				[3]float64{px + side*0.008, panelY + 0.24, 0.56},
				0.011, 0.011, 8, true,
			)
		}

		// Inner aisle walls: optical infrared passenger sensor lenses + flap recess pocket.
		hasLeftLane := i > 0
		hasRightLane := i < opts.Lanes
		for _, side := range []float64{-1, 1} {
			if (side < 0 && !hasLeftLane) || (side > 0 && !hasRightLane) {
				continue
			}
			wx := cx + side*(cabW*0.5+0.004)
			// Vertical recessed dark pocket throat where the acrylic wing flap retracts.
			p.darkMetal.addBox(wx, 0.54, 0, 0.012, 0.68, 0.056)

			// 4 infrared optical passenger-detection sensor lenses along the aisle wall.
			for _, sz := range []float64{-0.54, -0.22, 0.22, 0.54} {
				for _, sy := range []float64{0.34, 0.64} {
					p.darkMetal.addTubeSegment(
						[3]float64{wx, sy, sz},
						[3]float64{wx + side*0.008, sy, sz},
						0.015, 0.013, 10, true,
					)
					p.rubber.addTubeSegment(
						[3]float64{wx + side*0.006, sy, sz},
						[3]float64{wx + side*0.010, sy, sz},
						0.008, 0.008, 8, true,
					)
				}
			}
		}

		// Sloped IC card tap reader decks and magnetic ticket slots on both +Z and -Z noses.
		mtckgAddCardReaderDeck(p, cx, cabH, cabD*0.37, 1.0, cabW)
		mtckgAddCardReaderDeck(p, cx, cabH, -cabD*0.37, -1.0, cabW)
		mtckgAddTicketSlot(p, cx, 0.80, cabD*0.5, 1.0, cabW)
		mtckgAddTicketSlot(p, cx, 0.80, -cabD*0.5, -1.0, cabW)

		// Front (+Z) and rear (-Z) lane status indicators.
		// Associate cabinet i with its adjacent lane direction.
		fwd := true
		if i < opts.Lanes {
			fwd = laneForward[i]
		} else {
			fwd = laneForward[opts.Lanes-1]
		}
		mtckgAddLaneIndicator(p, cx, 0.58, cabD*0.5, 1.0, 0.115, fwd)
		mtckgAddLaneIndicator(p, cx, 0.58, -cabD*0.5, -1.0, 0.115, !fwd)
	}

	// Build opposing dual tempered-acrylic wing flaps for every lane.
	// At open=0 flaps span nearly to the lane center; at open=1 they retract into the cabinets.
	retract := opts.Open
	fullFlapW := laneW*0.5 - 0.018
	flapH := 0.62
	flapY := 0.55
	flapThick := 0.018
	for l := 0; l < opts.Lanes; l++ {
		leftCabX := xStart + float64(l)*pitch
		rightCabX := leftCabX + pitch

		// Visible protruding width shrinks smoothly from fullFlapW down to 0.026 m at open=1.
		visW := fullFlapW*(1.0-0.91*retract) + 0.022*retract

		for _, dir := range []float64{1, -1} {
			var wallX float64
			if dir > 0 {
				wallX = leftCabX + cabW*0.5
			} else {
				wallX = rightCabX - cabW*0.5
			}
			flapCX := wallX + dir*(visW*0.5)
			leadX := wallX + dir*visW

			// Main tempered acrylic wing blade.
			p.acrylic.addBox(flapCX, flapY, 0, visW, flapH, flapThick)
			// Top & bottom stainless-steel clamp brackets near the cabinet wall.
			bracketW := math.Min(0.055, visW*0.55)
			p.stainless.addBox(wallX+dir*bracketW*0.5, flapY+flapH*0.36, 0, bracketW, 0.065, flapThick+0.010)
			p.stainless.addBox(wallX+dir*bracketW*0.5, flapY-flapH*0.36, 0, bracketW, 0.065, flapThick+0.010)
			// High-visibility warning edge stripe along the leading edge.
			trimW := math.Min(0.032, visW*0.35)
			p.flapTrim.addBox(leadX-dir*trimW*0.5, flapY, 0, trimW, flapH*0.92, flapThick+0.004)
			// Soft anti-pinch rubber bumper strip at the very tip.
			p.rubber.addBox(leadX+dir*0.007, flapY, 0, 0.014, flapH*0.94, flapThick+0.008)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Classic NYC Stainless-Steel 3-Arm Tripod Turnstile
// -----------------------------------------------------------------------------

func mtckgBuildTripod(p *mtckgParts, opts mtckgOptions, rng *mtckgRNG) {
	cabW := 0.28
	laneW := 0.56
	cabD := 1.04
	cabH := 0.98
	nCabs := opts.Lanes + 1
	pitch := cabW + laneW
	totalW := float64(nCabs)*cabW + float64(opts.Lanes)*laneW
	xStart := -0.5*totalW + 0.5*cabW

	laneForward := make([]bool, opts.Lanes)
	flipBias := rng.float01() < 0.5
	for l := 0; l < opts.Lanes; l++ {
		if l == 0 {
			laneForward[l] = true
		} else if l%2 == 1 {
			laneForward[l] = !flipBias
		} else {
			laneForward[l] = flipBias
		}
	}

	// Build N+1 stainless-steel tripod stanchion cabinets.
	for i := 0; i < nCabs; i++ {
		cx := xStart + float64(i)*pitch

		// Heavy floor baseplate & rubber gasket + 4 corner anchor bolts.
		p.rubber.addBox(cx, 0.005, 0, cabW+0.04, 0.010, cabD+0.04)
		p.darkMetal.addBox(cx, 0.018, 0, cabW+0.036, 0.018, cabD+0.036)
		for _, bx := range []float64{-cabW * 0.44, cabW * 0.44} {
			for _, bz := range []float64{-cabD * 0.44, cabD * 0.44} {
				p.stainless.addTubeSegment(
					[3]float64{cx + bx, 0.026, bz},
					[3]float64{cx + bx, 0.044, bz},
					0.011, 0.011, 6, true,
				)
			}
		}

		// Main brushed stainless-steel rectangular stanchion body with chamfered edges.
		p.stainless.addChamferedPrism(cx, 0.027, cabH-0.055, 0, cabW, cabD, 0.032)
		// Top overhanging stainless-steel deck lid.
		p.stainless.addChamferedPrism(cx, cabH-0.055, cabH, 0, cabW+0.016, cabD+0.018, 0.036)

		// Recessed dark-slate side accent panels and lower ventilation louver slats.
		for _, side := range []float64{-1, 1} {
			px := cx + side*(cabW*0.5+0.003)
			p.panel.addBox(px, 0.50, 0, 0.008, 0.68, cabD*0.74)
			for lv := 0; lv < 4; lv++ {
				ly := 0.20 + float64(lv)*0.032
				p.darkMetal.addBox(px+side*0.004, ly, 0, 0.006, 0.012, cabD*0.42)
			}
		}

		// Classic top fare console: contactless IC card tap pad + magnetic swipe/ticket slot.
		mtckgAddCardReaderDeck(p, cx, cabH, cabD*0.28, 1.0, cabW)
		// Longitudinal magnetic MetroCard swipe channel along the top deck.
		p.darkMetal.addBox(cx+cabW*0.26, cabH+0.022, -cabD*0.18, 0.042, 0.044, 0.28)
		p.stainless.addBox(cx+cabW*0.26-0.016, cabH+0.026, -cabD*0.18, 0.008, 0.048, 0.26)
		p.stainless.addBox(cx+cabW*0.26+0.016, cabH+0.026, -cabD*0.18, 0.008, 0.048, 0.26)
		p.screenGlow.addBox(cx+cabW*0.26, cabH+0.046, -cabD*0.18, 0.008, 0.005, 0.20)
		// Front paper ticket insertion slot on the +Z face.
		mtckgAddTicketSlot(p, cx, 0.78, cabD*0.5, 1.0, cabW)

		// Front (+Z) and rear (-Z) lane status indicators.
		fwd := true
		if i < opts.Lanes {
			fwd = laneForward[i]
		} else {
			fwd = laneForward[opts.Lanes-1]
		}
		mtckgAddLaneIndicator(p, cx, 0.56, cabD*0.5, 1.0, 0.11, fwd)
		mtckgAddLaneIndicator(p, cx, 0.56, -cabD*0.5, -1.0, 0.11, !fwd)

		// Low-profile tempered acrylic splash guard on the outer end cabinets.
		if i == 0 || i == nCabs-1 {
			guardSide := -1.0
			if i == nCabs-1 {
				guardSide = 1.0
			}
			gx := cx + guardSide*(cabW*0.44)
			p.acrylic.addBox(gx, cabH+0.12, -cabD*0.10, 0.012, 0.20, cabD*0.48)
			p.stainless.addBox(gx, cabH+0.02, -cabD*0.26, 0.026, 0.04, 0.04)
			p.stainless.addBox(gx, cabH+0.02, cabD*0.06, 0.026, 0.04, 0.04)
		}
	}

	// Build 3-arm stainless-steel tripod rotor hubs for each passage lane.
	// Hub axis points from the right cabinet inner wall into the lane (-X) tilted downward (-Y).
	hubTilt := 0.62 // ~35.5 deg downward tilt
	axis := [3]float64{-math.Cos(hubTilt), -math.Sin(hubTilt), 0}
	// Orthonormal basis (u, v) perpendicular to hub axis:
	// u lies in the XY plane perpendicular to axis (so u has -X and +Y components),
	// v lies along +Z.
	uVec := [3]float64{-math.Sin(hubTilt), math.Cos(hubTilt), 0}
	vVec := [3]float64{0, 0, 1}

	armLen := laneW * 0.88
	armCone := 0.62 // angle off hub axis so the top arm at phase=0 sits nearly horizontal across the aisle
	basePhase := opts.Open * (2.0 * math.Pi / 3.0)

	for l := 0; l < opts.Lanes; l++ {
		rightCabX := xStart + float64(l+1)*pitch
		hubWallX := rightCabX - cabW*0.5
		hubY := 0.78
		hubBase := [3]float64{hubWallX, hubY, 0}
		hubNose := [3]float64{
			hubBase[0] + axis[0]*0.11,
			hubBase[1] + axis[1]*0.11,
			hubBase[2] + axis[2]*0.11,
		}

		// Wall mounting flange collar & conical stainless-steel rotary hub.
		p.darkMetal.addTubeSegment(
			[3]float64{hubWallX + 0.01, hubY, 0},
			[3]float64{hubWallX - 0.02, hubY, 0},
			0.11, 0.105, 16, true,
		)
		p.stainless.addTubeSegment(hubBase, hubNose, 0.088, 0.068, 16, true)

		// Three tubular stainless-steel barrier arms spaced 120 deg apart.
		for a := 0; a < 3; a++ {
			theta := basePhase + float64(a)*(2.0*math.Pi/3.0)
			ct, st := math.Cos(theta), math.Sin(theta)
			// Arm direction vector: cos(armCone)*axis + sin(armCone)*(ct*uVec + st*vVec)
			//Wait: at theta=0, cos(hubTilt)*(-cos)+sin(hubTilt)*(-sin) gives pure -X horizontal!
			// Let's compute dir directly:
			dx := math.Cos(armCone)*axis[0] + math.Sin(armCone)*(ct*uVec[0]+st*vVec[0])
			dy := math.Cos(armCone)*axis[1] + math.Sin(armCone)*(ct*uVec[1]+st*vVec[1])
			dz := math.Cos(armCone)*axis[2] + math.Sin(armCone)*(ct*uVec[2]+st*vVec[2])

			pStart := [3]float64{
				hubBase[0] + axis[0]*0.065 + dx*0.03,
				hubBase[1] + axis[1]*0.065 + dy*0.03,
				hubBase[2] + axis[2]*0.065 + dz*0.03,
			}
			pBand0 := [3]float64{
				pStart[0] + dx*(armLen*0.76),
				pStart[1] + dy*(armLen*0.76),
				pStart[2] + dz*(armLen*0.76),
			}
			pBand1 := [3]float64{
				pStart[0] + dx*(armLen*0.86),
				pStart[1] + dy*(armLen*0.86),
				pStart[2] + dz*(armLen*0.86),
			}
			pEnd := [3]float64{
				pStart[0] + dx*armLen,
				pStart[1] + dy*armLen,
				pStart[2] + dz*armLen,
			}
			pCap := [3]float64{
				pEnd[0] + dx*0.022,
				pEnd[1] + dy*0.022,
				pEnd[2] + dz*0.022,
			}

			// Clamp collar at hub.
			p.darkMetal.addTubeSegment(
				[3]float64{pStart[0] - dx*0.015, pStart[1] - dy*0.015, pStart[2] - dz*0.015},
				[3]float64{pStart[0] + dx*0.035, pStart[1] + dy*0.035, pStart[2] + dz*0.035},
				0.028, 0.026, 10, true,
			)
			// Main stainless-steel tubular barrier arm.
			p.stainless.addTubeSegment(pStart, pEnd, 0.020, 0.020, 12, true)
			// High-visibility warning stripe band near tip.
			p.flapTrim.addTubeSegment(pBand0, pBand1, 0.0215, 0.0215, 12, false)
			// Protective rubber end cap.
			p.rubber.addTubeSegment(pEnd, pCap, 0.022, 0.017, 12, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: High-Security Full-Height Rotating Cage Security Turnstile
// -----------------------------------------------------------------------------

func mtckgBuildFullHeight(p *mtckgParts, opts mtckgOptions, rng *mtckgRNG) {
	unitW := 1.38
	unitD := 1.36
	totalH := 2.28
	headerH := 0.22
	clearH := totalH - headerH // 2.06 m passage clearance
	totalW := float64(opts.Lanes) * unitW
	xStart := -0.5*totalW + 0.5*unitW

	laneForward := make([]bool, opts.Lanes)
	flipBias := rng.float01() < 0.5
	for l := 0; l < opts.Lanes; l++ {
		if l == 0 {
			laneForward[l] = true
		} else if l%2 == 1 {
			laneForward[l] = !flipBias
		} else {
			laneForward[l] = flipBias
		}
	}

	// Continuous heavy overhead drive header beam across all lanes.
	p.stainless.addChamferedPrism(0, clearH, totalH, 0, totalW+0.06, unitD+0.04, 0.035)
	p.panel.addBox(0, clearH+headerH*0.5, unitD*0.5+0.022, totalW-0.04, headerH*0.64, 0.010)
	p.panel.addBox(0, clearH+headerH*0.5, -unitD*0.5-0.022, totalW-0.04, headerH*0.64, 0.010)
	p.darkMetal.addBox(0, clearH-0.008, 0, totalW+0.02, 0.016, unitD)

	// Rotor rotation driven by -open (0..1 maps to 0..120 deg).
	rotorPhase := opts.Open * (2.0 * math.Pi / 3.0)

	for l := 0; l < opts.Lanes; l++ {
		cx := xStart + float64(l)*unitW
		fwd := laneForward[l]

		// Floor anchor threshold plate & non-slip rubber tread strips.
		p.darkMetal.addBox(cx, 0.010, 0, unitW-0.02, 0.020, unitD)
		for _, tz := range []float64{-0.46, 0.46} {
			p.rubber.addBox(cx, 0.022, tz, unitW*0.76, 0.006, 0.14)
		}

		// Overhead green/red lane status indicators & downlight bar.
		mtckgAddLaneIndicator(p, cx, clearH+headerH*0.5, unitD*0.5+0.026, 1.0, 0.115, fwd)
		mtckgAddLaneIndicator(p, cx, clearH+headerH*0.5, -unitD*0.5-0.026, -1.0, 0.115, !fwd)
		p.screenGlow.addBox(cx, clearH-0.018, 0.36, 0.34, 0.008, 0.045)
		p.screenGlow.addBox(cx, clearH-0.018, -0.36, 0.34, 0.008, 0.045)

		// Four structural corner frame columns supporting the header beam.
		colOffX := unitW*0.5 - 0.045
		colOffZ := unitD*0.5 - 0.045
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				px := cx + sx*colOffX
				pz := sz * colOffZ
				p.stainless.addBox(px, clearH*0.5, pz, 0.068, clearH, 0.068)
				p.darkMetal.addBox(px, 0.032, pz, 0.095, 0.044, 0.095)
			}
		}

		// Curved semi-cylindrical outer security cage on the -X side of the rotor.
		cageR := 0.63
		cageA0 := math.Pi * 0.56
		cageA1 := math.Pi * 1.44
		nPickets := 8
		for k := 0; k < nPickets; k++ {
			ang := cageA0 + (cageA1-cageA0)*float64(k)/float64(nPickets-1)
			px := cx + cageR*math.Cos(ang)
			pz := cageR * math.Sin(ang)
			p.stainless.addTubeSegment(
				[3]float64{px, 0.02, pz},
				[3]float64{px, clearH, pz},
				0.018, 0.018, 10, true,
			)
		}
		// Three horizontal curved stainless-steel cage hoop rings.
		for _, hy := range []float64{0.32, 1.06, 1.80} {
			p.stainless.addHorizArcTube(cx, hy, 0, cageR, 0.020, cageA0, cageA1, 16, 8)
		}

		// Stationary interlocking stator comb wall on the +X side.
		statorX := cx + unitW*0.5 - 0.08
		p.darkMetal.addBox(statorX, clearH*0.5, 0, 0.048, clearH-0.06, 0.068)
		nCombs := 9
		for c := 0; c < nCombs; c++ {
			cy := 0.24 + float64(c)*0.195
			p.stainless.addTubeSegment(
				[3]float64{statorX, cy, 0},
				[3]float64{cx + 0.14, cy, 0},
				0.016, 0.016, 8, true,
			)
		}

		// Central full-height rotating rotor shaft with 3 radial comb wings (120 deg apart).
		p.darkMetal.addTubeSegment([3]float64{cx, 0.02, 0}, [3]float64{cx, 0.10, 0}, 0.092, 0.075, 16, true)
		p.darkMetal.addTubeSegment([3]float64{cx, clearH - 0.08, 0}, [3]float64{cx, clearH, 0}, 0.075, 0.092, 16, true)
		p.stainless.addTubeSegment([3]float64{cx, 0.08, 0}, [3]float64{cx, clearH - 0.06, 0}, 0.048, 0.048, 16, true)

		wingLen := 0.56
		for w := 0; w < 3; w++ {
			ang := rotorPhase + float64(w)*(2.0*math.Pi/3.0) + 0.28
			ca, sa := math.Cos(ang), math.Sin(ang)
			// 10 horizontal rotor comb bars staggered vertically between the stator comb bars.
			for b := 0; b < 10; b++ {
				by := 0.145 + float64(b)*0.195
				p0 := [3]float64{cx + ca*0.04, by, sa * 0.04}
				p1 := [3]float64{cx + ca*wingLen, by, sa * wingLen}
				pTip := [3]float64{cx + ca*(wingLen+0.020), by, sa * (wingLen + 0.020)}
				p.stainless.addTubeSegment(p0, p1, 0.016, 0.016, 8, true)
				p.rubber.addTubeSegment(p1, pTip, 0.018, 0.014, 8, true)
				// Warning collar band on waist-height rotor bars.
				if b == 4 || b == 5 {
					pb0 := [3]float64{cx + ca*(wingLen*0.72), by, sa * (wingLen * 0.72)}
					pb1 := [3]float64{cx + ca*(wingLen*0.86), by, sa * (wingLen * 0.86)}
					p.flapTrim.addTubeSegment(pb0, pb1, 0.018, 0.018, 8, false)
				}
			}
			// Vertical stiffening tie-rod linking the rotor bars near their outer ends.
			p.stainless.addTubeSegment(
				[3]float64{cx + ca*(wingLen*0.88), 0.145, sa * (wingLen * 0.88)},
				[3]float64{cx + ca*(wingLen*0.88), 0.145 + 9.0*0.195, sa * (wingLen * 0.88)},
				0.012, 0.012, 8, true,
			)
		}

		// Integrated side access-control reader pedestal on the +X/+Z entry corner.
		pedX := cx + colOffX - 0.08
		pedZ := unitD*0.5 - 0.16
		pedH := 1.06
		p.stainless.addChamferedPrism(pedX, 0.02, pedH, pedZ, 0.18, 0.22, 0.020)
		p.panel.addBox(pedX, 0.52, pedZ+0.112, 0.14, 0.72, 0.008)
		mtckgAddCardReaderDeck(p, pedX, pedH, pedZ+0.04, 1.0, 0.18)
		mtckgAddTicketSlot(p, pedX, 0.84, pedZ+0.11, 1.0, 0.18)

		// Tempered acrylic security side shield panel bridging the +X side wall.
		p.acrylic.addBox(cx+colOffX, 1.12, -0.04, 0.014, 1.56, unitD*0.64)
		p.darkMetal.addBox(cx+colOffX, 1.90, -0.04, 0.028, 0.024, unitD*0.66)
		p.darkMetal.addBox(cx+colOffX, 0.34, -0.04, 0.028, 0.024, unitD*0.66)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly, Scaling & Export
// -----------------------------------------------------------------------------

func mtckgBuild(opts mtckgOptions) (*scenemodel.Built, mtckgReport, error) {
	if !mtckgValidStyle(opts.Style) {
		return nil, mtckgReport{}, fmt.Errorf("gen mesh turnstile: invalid style %q", opts.Style)
	}
	if opts.Lanes < mtckgMinLanes || opts.Lanes > mtckgMaxLanes {
		return nil, mtckgReport{}, fmt.Errorf("gen mesh turnstile: lanes %d out of range", opts.Lanes)
	}
	if opts.Material == "" {
		opts.Material = mtckgDefaultMaterial
	}
	if !mtckgValidMaterial(opts.Material) {
		return nil, mtckgReport{}, fmt.Errorf("gen mesh turnstile: invalid material %q", opts.Material)
	}

	rng := mtckgNewRNG(opts.Seed)
	parts := mtckgNewParts()

	switch opts.Style {
	case "subway":
		mtckgBuildSubway(parts, opts, rng)
	case "tripod":
		mtckgBuildTripod(parts, opts, rng)
	case "fullheight":
		mtckgBuildFullHeight(parts, opts, rng)
	}

	meshes := [10]*mtckgMesh{
		parts.stainless,
		parts.panel,
		parts.darkMetal,
		parts.acrylic,
		parts.flapTrim,
		parts.rubber,
		parts.readerPad,
		parts.greenLight,
		parts.redLight,
		parts.screenGlow,
	}
	specs := mtckgPaletteSpecs(opts.Material, opts.Lit)

	rawMin, rawMax := mtckgComputeBounds(meshes[:])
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

	var sceneParts []scenemodel.Part
	var matNames []string
	for i, sub := range meshes {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := specs[i]
		id := uint32(len(sceneParts))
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
		sceneParts = append(sceneParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ticket_gate")
	if err := root.AddChild(node); err != nil {
		return nil, mtckgReport{}, fmt.Errorf("gen mesh turnstile: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ticket_gate": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ticket_gate",
			Parts:  sceneParts,
		}},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}

	totalVerts := 0
	totalTris := 0
	for _, part := range sceneParts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
	}
	bMin, bMax := mtckgComputeBounds(meshes[:])
	bMin = mtckgCleanVec3(bMin)
	bMax = mtckgCleanVec3(bMax)

	rep := mtckgReport{
		Style:     opts.Style,
		Lanes:     opts.Lanes,
		Width:     mtckgRound5(bMax[0] - bMin[0]),
		Depth:     mtckgRound5(bMax[2] - bMin[2]),
		Height:    mtckgRound5(bMax[1] - bMin[1]),
		Open:      opts.Open,
		Lit:       opts.Lit,
		Material:  opts.Material,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(sceneParts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mtckgComputeBounds(meshes []*mtckgMesh) ([3]float64, [3]float64) {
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

func mtckgRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mtckgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtckgRound5(v[0]), mtckgRound5(v[1]), mtckgRound5(v[2])}
}

func mtckgWriteGLB(outPath string, opts mtckgOptions) (mtckgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtckgReport{}, errors.New("gen mesh turnstile: output path is required")
	}

	built, rep, err := mtckgBuild(opts)
	if err != nil {
		return mtckgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtckgReport{}, fmt.Errorf("gen mesh turnstile: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtckgReport{}, fmt.Errorf("gen mesh turnstile: mkdir: %w", err)
	}
	if err := mtckgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtckgReport{}, fmt.Errorf("gen mesh turnstile: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtckgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshturnstile-*.tmp")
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
