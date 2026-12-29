package meshme

import (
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
	mmchlStyleReverse = "reverse"
	mmchlStyleBiped   = "biped"
	mmchlStyleQuad    = "quad"

	mmchlMatMilitary   = "military"
	mmchlMatIndustrial = "industrial"
	mmchlMatDesert     = "desert"
	mmchlMatArctic     = "arctic"
	mmchlMatStealth    = "stealth"
	mmchlMatCrimson    = "crimson"

	mmchlDefaultStyle  = mmchlStyleReverse
	mmchlDefaultStride = 0.0
	mmchlDefaultLit    = true
	mmchlDefaultSeed   = int64(1)

	mmchlMinDim = 0.5
	mmchlMaxDim = 40.0
)

var MeshmechlegsCommand = &clikit.Command{
	Name:    "meshmechlegs",
	Summary: "Generate procedural bipedal and quadruped mech lower-chassis walker legs GLBs (reverse, biped, quad), or a single leg with -side",
	Define:  mmchlDefine,
}

type mmchlOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Stride   float64
	Material string
	Lit      bool
	Seed     int64
}

type mmchlReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Stride      float64    `json:"stride"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mmchlResult struct {
	clikit.Result
	mmchlReport
}

func mmchlStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case mmchlStyleBiped:
		return 3.40, 2.60, 5.20
	case mmchlStyleQuad:
		return 5.40, 5.40, 3.60
	default: // reverse
		return 3.60, 3.40, 4.80
	}
}

func mmchlDefaultMaterialForStyle(style string) string {
	switch style {
	case mmchlStyleBiped:
		return mmchlMatStealth
	case mmchlStyleQuad:
		return mmchlMatIndustrial
	default:
		return mmchlMatMilitary
	}
}

func mmchlValidStyle(s string) bool {
	switch s {
	case mmchlStyleReverse, mmchlStyleBiped, mmchlStyleQuad:
		return true
	default:
		return false
	}
}

func mmchlValidMaterial(s string) bool {
	switch s {
	case mmchlMatMilitary, mmchlMatIndustrial, mmchlMatDesert, mmchlMatArctic, mmchlMatStealth, mmchlMatCrimson:
		return true
	default:
		return false
	}
}

func mmchlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		stride   float64
		material string
		lit      bool
		seed     int64
		asJSON   bool

		side       string
		segments   int
		armor      bool
		hydraulics bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmchlDefaultStyle, "mech legs `style`: reverse, biped, or quad")
	fs.Float64Var(&width, "width", 0, "overall stance `width` in meters (0 uses style default; otherwise 0.5..40.0)")
	fs.Float64Var(&depth, "depth", 0, "overall stance `depth` in meters (0 uses style default; otherwise 0.5..40.0)")
	fs.Float64Var(&height, "height", 0, "overall mech legs `height` to turret ring in meters (0 uses style default; otherwise 0.5..40.0)")
	fs.Float64Var(&stride, "stride", mmchlDefaultStride, "walking `stride` pose offset in [0.0, 1.0] (0 = neutral stance, 1 = full stride)")
	fs.StringVar(&material, "material", "", "armor material `preset`: military, industrial, desert, arctic, stealth, or crimson, or olive, gunmetal, desert, arctic or industrial paint with -side (default depends on style)")
	fs.StringVar(&side, "side", "", "build a single leg, `right` or left (mirrored across X), instead of the whole chassis: the reverse-joint chicken leg, heavy assault walker leg or spider strut for reverse, biped and quad")
	fs.IntVar(&segments, "segments", mmlgDefaultSegments, "radial `segments` for drums, pistons and cables with -side (8..32)")
	fs.BoolVar(&armor, "armor", true, "include armor plates, kneecap shields and thigh shrouds with -side")
	fs.BoolVar(&hydraulics, "hydraulics", true, "include hydraulic shock pistons and cable conduits with -side")
	fs.BoolVar(&lit, "lit", mmchlDefaultLit, "enable glowing servo status rings and chassis warning indicators")
	fs.Int64Var(&seed, "seed", mmchlDefaultSeed, "deterministic PRNG `seed` for armor panel and conduit variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mechlegs takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mechlegs needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mmchlValidStyle(styleNorm) {
			return clikit.Usagef("-style must be reverse, biped, or quad, got %q", style)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["side"] {
			return mmlgRun(a, set, mmlgArgs{style: styleNorm, side: side, material: material, width: width, depth: depth, height: height, segments: segments, armor: armor, hydraulics: hydraulics, seed: seed, out: outPath, asJSON: asJSON})
		}
		for _, name := range []string{"segments", "armor", "hydraulics"} {
			if set[name] {
				return clikit.Usagef("-%s applies only with -side", name)
			}
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 || (width > 0 && (width < mmchlMinDim || width > mmchlMaxDim)) {
			return clikit.Usagef("-width must be 0 or finite in [%.1f, %.1f], got %v", mmchlMinDim, mmchlMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 || (depth > 0 && (depth < mmchlMinDim || depth > mmchlMaxDim)) {
			return clikit.Usagef("-depth must be 0 or finite in [%.1f, %.1f], got %v", mmchlMinDim, mmchlMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (height > 0 && (height < mmchlMinDim || height > mmchlMaxDim)) {
			return clikit.Usagef("-height must be 0 or finite in [%.1f, %.1f], got %v", mmchlMinDim, mmchlMaxDim, height)
		}
		if math.IsNaN(stride) || math.IsInf(stride, 0) || stride < 0.0 || stride > 1.0 {
			return clikit.Usagef("-stride must be finite and in [0.0, 1.0], got %v", stride)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm == "" {
			matNorm = mmchlDefaultMaterialForStyle(styleNorm)
		} else if !mmchlValidMaterial(matNorm) {
			return clikit.Usagef("-material must be military, industrial, desert, arctic, stealth, or crimson, got %q", material)
		}

		opts := mmchlOptions{
			Style:    styleNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Stride:   stride,
			Material: matNorm,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mmchlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmchlResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshmechlegs"},
			mmchlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, stride=%.2f, lit=%t, dims=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Stride, rep.Lit, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Material Palette & Submesh Accumulators
// -----------------------------------------------------------------------------

type mmchlPalette struct {
	armor       [3]float64
	armorTrim   [3]float64
	frame       [3]float64
	joint       [3]float64
	chrome      [3]float64
	hydraulic   [3]float64
	hose        [3]float64
	rubber      [3]float64
	glowPrimary [3]float64
	glowAccent  [3]float64
}

func mmchlMakePalette(preset string) mmchlPalette {
	p := mmchlPalette{
		armor:       mmchlHexRGB(0x4b, 0x57, 0x3e),
		armorTrim:   mmchlHexRGB(0x6d, 0x76, 0x56),
		frame:       mmchlHexRGB(0x23, 0x27, 0x2d),
		joint:       mmchlHexRGB(0x36, 0x3c, 0x44),
		chrome:      mmchlHexRGB(0xd8, 0xe0, 0xe8),
		hydraulic:   mmchlHexRGB(0x3d, 0x45, 0x4e),
		hose:        mmchlHexRGB(0x16, 0x18, 0x1c),
		rubber:      mmchlHexRGB(0x1b, 0x1d, 0x20),
		glowPrimary: mmchlHexRGB(0x28, 0xe0, 0x8a),
		glowAccent:  mmchlHexRGB(0xff, 0x9b, 0x1a),
	}
	switch preset {
	case mmchlMatIndustrial:
		p.armor = mmchlHexRGB(0xe5, 0x9b, 0x16)
		p.armorTrim = mmchlHexRGB(0x28, 0x2b, 0x30)
		p.frame = mmchlHexRGB(0x22, 0x25, 0x2a)
		p.joint = mmchlHexRGB(0x43, 0x48, 0x50)
		p.hydraulic = mmchlHexRGB(0xc4, 0x7a, 0x12)
		p.glowPrimary = mmchlHexRGB(0xff, 0xb0, 0x1f)
		p.glowAccent = mmchlHexRGB(0xff, 0x3c, 0x1e)
	case mmchlMatDesert:
		p.armor = mmchlHexRGB(0xc2, 0xa7, 0x78)
		p.armorTrim = mmchlHexRGB(0x88, 0x6f, 0x4e)
		p.frame = mmchlHexRGB(0x2c, 0x28, 0x24)
		p.joint = mmchlHexRGB(0x46, 0x40, 0x3a)
		p.hydraulic = mmchlHexRGB(0x5b, 0x4d, 0x3e)
		p.glowPrimary = mmchlHexRGB(0xff, 0xb4, 0x2e)
		p.glowAccent = mmchlHexRGB(0xe8, 0x50, 0x18)
	case mmchlMatArctic:
		p.armor = mmchlHexRGB(0xd8, 0xdf, 0xe6)
		p.armorTrim = mmchlHexRGB(0x5b, 0x70, 0x84)
		p.frame = mmchlHexRGB(0x27, 0x2f, 0x38)
		p.joint = mmchlHexRGB(0x47, 0x52, 0x5e)
		p.hydraulic = mmchlHexRGB(0x3b, 0x4a, 0x59)
		p.glowPrimary = mmchlHexRGB(0x2a, 0xd4, 0xff)
		p.glowAccent = mmchlHexRGB(0xff, 0x8e, 0x24)
	case mmchlMatStealth:
		p.armor = mmchlHexRGB(0x28, 0x2d, 0x35)
		p.armorTrim = mmchlHexRGB(0x3f, 0x48, 0x54)
		p.frame = mmchlHexRGB(0x18, 0x1b, 0x20)
		p.joint = mmchlHexRGB(0x30, 0x36, 0x40)
		p.chrome = mmchlHexRGB(0xa6, 0xb2, 0xbe)
		p.hydraulic = mmchlHexRGB(0x24, 0x2a, 0x33)
		p.glowPrimary = mmchlHexRGB(0x24, 0xd8, 0xff)
		p.glowAccent = mmchlHexRGB(0xff, 0x38, 0x48)
	case mmchlMatCrimson:
		p.armor = mmchlHexRGB(0x9b, 0x22, 0x26)
		p.armorTrim = mmchlHexRGB(0x32, 0x35, 0x3c)
		p.frame = mmchlHexRGB(0x1e, 0x20, 0x25)
		p.joint = mmchlHexRGB(0x3a, 0x3e, 0x46)
		p.hydraulic = mmchlHexRGB(0x5c, 0x1e, 0x22)
		p.glowPrimary = mmchlHexRGB(0xff, 0x9e, 0x22)
		p.glowAccent = mmchlHexRGB(0xff, 0x2c, 0x24)
	}
	return p
}

func mmchlHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mmchlSRGBToLinear(float64(r) / 255.0),
		mmchlSRGBToLinear(float64(g) / 255.0),
		mmchlSRGBToLinear(float64(b) / 255.0),
	}
}

func mmchlSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type mmchlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mmchlSubmesh) addVertex(p, n [3]float64, uv [2]float64) uint32 {
	nn := mmchlNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mmchlSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mmchlSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mmchlSub3(p1, p0)
	e2 := mmchlSub3(p2, p0)
	n := mmchlCross3(e1, e2)
	if mmchlLen3(n) < 1e-11 {
		e2 = mmchlSub3(p3, p0)
		n = mmchlCross3(e1, e2)
	}
	if mmchlLen3(n) < 1e-11 {
		return
	}
	n = mmchlNorm3(n)
	uLen := mmchlLen3(e1) * uvScale
	vLen := mmchlLen3(mmchlSub3(p3, p0)) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{uLen, vLen})
	i3 := s.addVertex(p3, n, [2]float64{0, vLen})
	if !mmchlDegenerateTri(p0, p1, p2) {
		s.addTri(i0, i1, i2)
	}
	if !mmchlDegenerateTri(p0, p2, p3) {
		s.addTri(i0, i2, i3)
	}
}

func (s *mmchlSubmesh) addFlatTri(p0, p1, p2 [3]float64, uvScale float64) {
	if mmchlDegenerateTri(p0, p1, p2) {
		return
	}
	e1 := mmchlSub3(p1, p0)
	e2 := mmchlSub3(p2, p0)
	n := mmchlNorm3(mmchlCross3(e1, e2))
	uLen := mmchlLen3(e1) * uvScale
	vLen := mmchlLen3(e2) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{0.5 * uLen, vLen})
	s.addTri(i0, i1, i2)
}

type mmchlMatSet struct {
	armor       *mmchlSubmesh
	armorTrim   *mmchlSubmesh
	frame       *mmchlSubmesh
	joint       *mmchlSubmesh
	chrome      *mmchlSubmesh
	hydraulic   *mmchlSubmesh
	hose        *mmchlSubmesh
	rubber      *mmchlSubmesh
	glowPrimary *mmchlSubmesh
	glowAccent  *mmchlSubmesh
}

func mmchlNewMatSet() *mmchlMatSet {
	return &mmchlMatSet{
		armor:       &mmchlSubmesh{},
		armorTrim:   &mmchlSubmesh{},
		frame:       &mmchlSubmesh{},
		joint:       &mmchlSubmesh{},
		chrome:      &mmchlSubmesh{},
		hydraulic:   &mmchlSubmesh{},
		hose:        &mmchlSubmesh{},
		rubber:      &mmchlSubmesh{},
		glowPrimary: &mmchlSubmesh{},
		glowAccent:  &mmchlSubmesh{},
	}
}

func (m *mmchlMatSet) all() []*mmchlSubmesh {
	return []*mmchlSubmesh{
		m.armor, m.armorTrim, m.frame, m.joint, m.chrome,
		m.hydraulic, m.hose, m.rubber, m.glowPrimary, m.glowAccent,
	}
}

// -----------------------------------------------------------------------------
// Build & GLB Export
// -----------------------------------------------------------------------------

func mmchlBuildScene(opts mmchlOptions) (*scenemodel.Built, mmchlReport, error) {
	style := opts.Style
	if !mmchlValidStyle(style) {
		style = mmchlDefaultStyle
	}
	matPreset := opts.Material
	if matPreset == "" {
		matPreset = mmchlDefaultMaterialForStyle(style)
	}
	defW, defD, defH := mmchlStyleDefaults(style)
	w := opts.Width
	if w <= 0 {
		w = defW
	}
	d := opts.Depth
	if d <= 0 {
		d = defD
	}
	h := opts.Height
	if h <= 0 {
		h = defH
	}

	rng := mmchlNewRNG(opts.Seed)
	mats := mmchlNewMatSet()

	switch style {
	case mmchlStyleBiped:
		mmchlBuildBiped(mats, w, d, h, opts.Stride, rng)
	case mmchlStyleQuad:
		mmchlBuildQuad(mats, w, d, h, opts.Stride, rng)
	default:
		mmchlBuildReverse(mats, w, d, h, opts.Stride, rng)
	}

	mmchlGroundAndCenter(mats)

	pal := mmchlMakePalette(matPreset)
	glowPriEm := 0.0
	glowAccEm := 0.0
	if opts.Lit {
		glowPriEm = 3.2
		glowAccEm = 2.8
	}

	type mmchlMatDef struct {
		sub *mmchlSubmesh
		mat scenemodel.Material
	}
	matDefs := []mmchlMatDef{
		{
			sub: mats.armor,
			mat: scenemodel.Material{
				Name:      "mechlegs_armor",
				BaseColor: math3d.Vec4{X: float32(pal.armor[0]), Y: float32(pal.armor[1]), Z: float32(pal.armor[2]), W: 1},
				Roughness: 0.44,
				Metallic:  0.32,
			},
		},
		{
			sub: mats.armorTrim,
			mat: scenemodel.Material{
				Name:      "mechlegs_armor_trim",
				BaseColor: math3d.Vec4{X: float32(pal.armorTrim[0]), Y: float32(pal.armorTrim[1]), Z: float32(pal.armorTrim[2]), W: 1},
				Roughness: 0.48,
				Metallic:  0.42,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "mechlegs_frame",
				BaseColor: math3d.Vec4{X: float32(pal.frame[0]), Y: float32(pal.frame[1]), Z: float32(pal.frame[2]), W: 1},
				Roughness: 0.58,
				Metallic:  0.68,
			},
		},
		{
			sub: mats.joint,
			mat: scenemodel.Material{
				Name:      "mechlegs_joint",
				BaseColor: math3d.Vec4{X: float32(pal.joint[0]), Y: float32(pal.joint[1]), Z: float32(pal.joint[2]), W: 1},
				Roughness: 0.38,
				Metallic:  0.82,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "mechlegs_chrome",
				BaseColor: math3d.Vec4{X: float32(pal.chrome[0]), Y: float32(pal.chrome[1]), Z: float32(pal.chrome[2]), W: 1},
				Roughness: 0.14,
				Metallic:  0.95,
			},
		},
		{
			sub: mats.hydraulic,
			mat: scenemodel.Material{
				Name:      "mechlegs_hydraulic",
				BaseColor: math3d.Vec4{X: float32(pal.hydraulic[0]), Y: float32(pal.hydraulic[1]), Z: float32(pal.hydraulic[2]), W: 1},
				Roughness: 0.36,
				Metallic:  0.72,
			},
		},
		{
			sub: mats.hose,
			mat: scenemodel.Material{
				Name:      "mechlegs_hose",
				BaseColor: math3d.Vec4{X: float32(pal.hose[0]), Y: float32(pal.hose[1]), Z: float32(pal.hose[2]), W: 1},
				Roughness: 0.84,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "mechlegs_rubber",
				BaseColor: math3d.Vec4{X: float32(pal.rubber[0]), Y: float32(pal.rubber[1]), Z: float32(pal.rubber[2]), W: 1},
				Roughness: 0.90,
				Metallic:  0.03,
			},
		},
		{
			sub: mats.glowPrimary,
			mat: scenemodel.Material{
				Name:      "mechlegs_glow_primary",
				BaseColor: math3d.Vec4{X: float32(pal.glowPrimary[0]), Y: float32(pal.glowPrimary[1]), Z: float32(pal.glowPrimary[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.glowPrimary[0] * glowPriEm), Y: float32(pal.glowPrimary[1] * glowPriEm), Z: float32(pal.glowPrimary[2] * glowPriEm)},
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.glowAccent,
			mat: scenemodel.Material{
				Name:      "mechlegs_glow_accent",
				BaseColor: math3d.Vec4{X: float32(pal.glowAccent[0]), Y: float32(pal.glowAccent[1]), Z: float32(pal.glowAccent[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.glowAccent[0] * glowAccEm), Y: float32(pal.glowAccent[1] * glowAccEm), Z: float32(pal.glowAccent[2] * glowAccEm)},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mechlegs")
	if err := root.AddChild(node); err != nil {
		return nil, mmchlReport{}, fmt.Errorf("gen mesh mechlegs: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mechlegs": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mechlegs",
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

	rep := mmchlReport{
		Style:       style,
		Material:    matPreset,
		Width:       mmchlCleanZero(bMax[0] - bMin[0]),
		Depth:       mmchlCleanZero(bMax[2] - bMin[2]),
		Height:      mmchlCleanZero(bMax[1] - bMin[1]),
		Stride:      opts.Stride,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mmchlCleanVec3(bMin),
		BoundsMax:   mmchlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmchlWriteGLB(outPath string, opts mmchlOptions) (mmchlReport, error) {
	built, rep, err := mmchlBuildScene(opts)
	if err != nil {
		return mmchlReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmchlReport{}, fmt.Errorf("gen mesh mechlegs: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmchlReport{}, fmt.Errorf("gen mesh mechlegs: mkdir output dir: %w", err)
	}
	if err := mmchlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmchlReport{}, fmt.Errorf("gen mesh mechlegs: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mmchlGroundAndCenter(mats *mmchlMatSet) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	anyVert := false
	for _, s := range mats.all() {
		for _, v := range s.positions {
			anyVert = true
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
	if !anyVert {
		return
	}
	cx := 0.5 * (bMin[0] + bMax[0])
	cy := bMin[1]
	cz := 0.5 * (bMin[2] + bMax[2])
	for _, s := range mats.all() {
		for i := range s.positions {
			s.positions[i].X = float32(float64(s.positions[i].X) - cx)
			s.positions[i].Y = float32(float64(s.positions[i].Y) - cy)
			s.positions[i].Z = float32(float64(s.positions[i].Z) - cz)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 1: Heavy Armored Reverse-Joint Chicken-Walker Mech Legs
// -----------------------------------------------------------------------------

func mmchlBuildReverse(mats *mmchlMatSet, w, d, h, stride float64, rng *mmchlRNG) {
	unit := math.Min(w, math.Min(d, h)) * 0.24
	pelvisY := h * 0.84
	pelvisW := w * 0.42
	pelvisD := d * 0.38
	pelvisH := h * 0.14
	turretH := h * 0.10
	turretR := math.Min(pelvisW, pelvisD) * 0.44

	// Subtle deterministic seed variations for panel trim and hose slack.
	panelJitter := (rng.float64() - 0.5) * 0.04
	hoseSlack := 0.14 + rng.float64()*0.06

	// Pelvis tilts slightly with stride.
	pelvisPitch := stride * 0.06
	pelvisRoll := stride * 0.03
	pR, pU, pF := mmchlEulerBasis(pelvisPitch, 0, pelvisRoll)
	pelvisC := [3]float64{0, pelvisY, 0}

	// Main armored pelvis hull and lower structural block.
	mmchlAddChamferBox(mats.armor, pelvisC, [3]float64{pelvisW, pelvisH, pelvisD}, pelvisH*0.18, pR, pU, pF)
	mmchlAddBox(mats.frame, mmchlAdd3(pelvisC, mmchlScale3(pU, -pelvisH*0.42)), [3]float64{pelvisW * 0.72, pelvisH * 0.45, pelvisD * 0.78}, pR, pU, pF)

	// Sloped front groin armor glacis and status beacon bar.
	groinC := mmchlAdd3(pelvisC, mmchlAdd3(mmchlScale3(pF, pelvisD*0.46), mmchlScale3(pU, -pelvisH*0.26)))
	gR, gU, gF := mmchlRotBasisX(pR, pU, pF, 0.28)
	mmchlAddChamferBox(mats.armorTrim, groinC, [3]float64{pelvisW * 0.52, pelvisH * 0.92, pelvisD * 0.22}, pelvisH*0.10, gR, gU, gF)
	beaconC := mmchlAdd3(groinC, mmchlAdd3(mmchlScale3(gF, pelvisD*0.12), mmchlScale3(gU, pelvisH*0.22)))
	mmchlAddBox(mats.glowAccent, beaconC, [3]float64{pelvisW * 0.26, pelvisH * 0.11, pelvisD * 0.05}, gR, gU, gF)

	// Rear coolant exhaust louver pack.
	rearC := mmchlAdd3(pelvisC, mmchlScale3(pF, -pelvisD*0.52))
	mmchlAddBox(mats.frame, rearC, [3]float64{pelvisW * 0.64, pelvisH * 0.76, pelvisD * 0.20}, pR, pU, pF)
	for i := -2; i <= 2; i++ {
		ly := float64(i) * pelvisH * 0.12
		lc := mmchlAdd3(rearC, mmchlAdd3(mmchlScale3(pU, ly), mmchlScale3(pF, -pelvisD*0.11)))
		mmchlAddBox(mats.armorTrim, lc, [3]float64{pelvisW * 0.56, pelvisH * 0.055, pelvisD * 0.06}, pR, pU, pF)
	}

	// Turret-ring mounting collar on top of pelvis.
	turretBase := mmchlAdd3(pelvisC, mmchlScale3(pU, pelvisH*0.50))
	mmchlAddTurretRing(mats, turretBase, pU, turretR, turretH, 24)

	// Build Left (-1) and Right (+1) reverse-joint legs.
	hipSpanX := w * 0.34
	footSpanX := w * 0.36
	for _, side := range []float64{-1, 1} {
		// Left steps forward (+Z), right trails back (-Z) when stride > 0.
		phase := -side * stride
		footZ := phase * d * 0.30
		footLiftY := 0.0
		if phase > 0 {
			footLiftY = phase * h * 0.015
		}

		hipPos := [3]float64{side * hipSpanX, pelvisY - pelvisH*0.18, -d * 0.02}
		hipIn := [3]float64{side * (pelvisW * 0.46), pelvisY - pelvisH*0.18, -d * 0.02}

		// Heavy horizontal hip trunnion axle & rotary servo drum.
		mmchlAddCylinder(mats.frame, hipIn, hipPos, unit*0.26, unit*0.24, 14)
		mmchlAddServoDrum(mats, hipPos, [3]float64{side, 0, 0}, unit*0.34, unit*0.32, 16, true)

		// Armored hip fender guard.
		fenderC := [3]float64{side * (hipSpanX + unit*0.24), pelvisY + pelvisH*0.04, 0}
		fR, fU, fF := mmchlEulerBasis(0, 0, -side*0.22)
		mmchlAddChamferBox(mats.armor, fenderC, [3]float64{unit * 0.16, unit * 0.56, d * 0.28 * (1 + panelJitter)}, unit*0.04, fR, fU, fF)

		// Compute 3-segment reverse-joint chain: Hip -> Forward Knee -> Rear Hock -> Ankle.
		kneePos := [3]float64{
			side * (hipSpanX + unit*0.12),
			h*0.56 + phase*h*0.05,
			d*0.22 + phase*d*0.20,
		}
		hockPos := [3]float64{
			side * (footSpanX + unit*0.04),
			h*0.30 + phase*h*0.03,
			-d*0.20 + phase*d*0.24,
		}
		anklePos := [3]float64{
			side * footSpanX,
			h*0.075 + footLiftY,
			footZ + d*0.04,
		}

		// Segment 1: Femur (Hip -> Forward Knee) with sloped armor carapace & structural beam.
		mmchlAddStrutArmored(mats, hipPos, kneePos, unit*0.22, unit*0.36, side, true)
		// Rear hip-to-knee hydraulic recoil piston.
		pistonHipA := [3]float64{side * (hipSpanX - unit*0.12), pelvisY - pelvisH*0.42, -d * 0.14}
		pistonHipB := mmchlLerp3(hipPos, kneePos, 0.62)
		pistonHipB[1] -= unit * 0.16
		mmchlAddPiston(mats, pistonHipA, pistonHipB, unit*0.095, unit*0.052, 10)

		// Forward Knee rotary servo drum.
		mmchlAddServoDrum(mats, kneePos, [3]float64{side, 0, 0}, unit*0.32, unit*0.38, 16, true)

		// Segment 2: Reverse-knee Tibia (Forward Knee -> Rear Hock) with dual hydraulic dampers.
		mmchlAddStrutArmored(mats, kneePos, hockPos, unit*0.19, unit*0.30, side, false)
		for _, offX := range []float64{-unit * 0.18, unit * 0.18} {
			pA := mmchlAdd3(kneePos, [3]float64{offX, -unit * 0.16, -unit * 0.12})
			pB := mmchlAdd3(hockPos, [3]float64{offX, unit * 0.18, unit * 0.14})
			mmchlAddPiston(mats, pA, pB, unit*0.072, unit*0.040, 10)
		}

		// Rear Hock rotary servo drum with rear armor bumper.
		mmchlAddServoDrum(mats, hockPos, [3]float64{side, 0, 0}, unit*0.28, unit*0.34, 16, true)
		hockCap := [3]float64{hockPos[0], hockPos[1], hockPos[2] - unit*0.30}
		mmchlAddChamferBox(mats.armorTrim, hockCap, [3]float64{unit * 0.36, unit * 0.32, unit * 0.16}, unit*0.04,
			[3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1})

		// Segment 3: Lower Metatarsus (Rear Hock -> Ankle) + front shock piston.
		mmchlAddStrutArmored(mats, hockPos, anklePos, unit*0.16, unit*0.25, side, true)
		pistonAnkA := mmchlAdd3(hockPos, [3]float64{0, -unit * 0.08, unit * 0.24})
		pistonAnkB := mmchlAdd3(anklePos, [3]float64{0, unit * 0.22, unit * 0.14})
		mmchlAddPiston(mats, pistonAnkA, pistonAnkB, unit*0.078, unit*0.044, 10)

		// Exposed flexible power conduit hoses routing Pelvis -> Knee and Knee -> Hock.
		hose1Start := [3]float64{side * (pelvisW * 0.44), pelvisY - pelvisH*0.28, -d * 0.12}
		hose1Mid := [3]float64{side * (hipSpanX - unit*0.24), (pelvisY+kneePos[1])*0.5 - unit*hoseSlack, kneePos[2]*0.35 - d*0.06}
		hose1End := mmchlAdd3(kneePos, [3]float64{-side * unit * 0.20, unit * 0.05, -unit * 0.12})
		mmchlAddConduitHose(mats.hose, [][3]float64{hose1Start, hose1Mid, hose1End}, unit*0.055, 8, 14, 12)

		hose2Start := mmchlAdd3(kneePos, [3]float64{side * unit * 0.22, -unit * 0.06, -unit * 0.14})
		hose2Mid := mmchlAdd3(mmchlLerp3(kneePos, hockPos, 0.5), [3]float64{side * unit * 0.26, -unit * hoseSlack * 1.1, unit * 0.12})
		hose2End := mmchlAdd3(hockPos, [3]float64{side * unit * 0.20, unit * 0.08, unit * 0.06})
		mmchlAddConduitHose(mats.hose, [][3]float64{hose2Start, hose2Mid, hose2End}, unit*0.048, 8, 12, 10)

		// Ankle drum and 3-claw splayed chicken-walker foot.
		mmchlAddServoDrum(mats, anklePos, [3]float64{side, 0, 0}, unit*0.22, unit*0.28, 14, false)
		mmchlAddReverseFoot(mats, anklePos, unit, d*0.30, w*0.24)
	}
}

func mmchlAddReverseFoot(mats *mmchlMatSet, ankle [3]float64, unit, footLen, footWid float64) {
	groundY := ankle[1] - unit*0.26
	padH := unit * 0.10
	hubC := [3]float64{ankle[0], groundY + padH + unit*0.10, ankle[2]}
	idR, idU, idF := [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}

	// Armored ankle hub & rubber base block.
	mmchlAddChamferBox(mats.armor, hubC, [3]float64{footWid * 0.48, unit * 0.22, footLen * 0.34}, unit*0.04, idR, idU, idF)
	mmchlAddBox(mats.rubber, [3]float64{ankle[0], groundY + padH*0.5, ankle[2]}, [3]float64{footWid * 0.42, padH, footLen * 0.30}, idR, idU, idF)

	// Two splayed forward armored toe claws.
	for _, splay := range []float64{-1, 1} {
		yaw := splay * 0.34
		tR, tU, tF := mmchlEulerBasis(0, yaw, 0)
		knuckle := mmchlAdd3(hubC, [3]float64{splay * footWid * 0.18, -unit * 0.04, footLen * 0.16})
		mmchlAddCylinder(mats.joint, mmchlSub3(knuckle, mmchlScale3(tR, unit*0.10)), mmchlAdd3(knuckle, mmchlScale3(tR, unit*0.10)), unit*0.08, unit*0.08, 10)

		toeMid := mmchlAdd3(knuckle, mmchlScale3(tF, footLen*0.28))
		toeMid[1] = groundY + padH + unit*0.07
		mmchlAddChamferBox(mats.armor, toeMid, [3]float64{footWid * 0.22, unit * 0.16, footLen * 0.44}, unit*0.03, tR, tU, tF)

		// Toe claw tip & rubberized sole pad.
		toeTip := mmchlAdd3(knuckle, mmchlScale3(tF, footLen*0.54))
		toeTip[1] = groundY + padH*0.65
		mmchlAddChamferBox(mats.frame, toeTip, [3]float64{footWid * 0.16, unit * 0.12, footLen * 0.16}, unit*0.025, tR, tU, tF)
		soleC := mmchlAdd3(knuckle, mmchlScale3(tF, footLen*0.30))
		soleC[1] = groundY + padH*0.5
		mmchlAddBox(mats.rubber, soleC, [3]float64{footWid * 0.20, padH, footLen * 0.44}, tR, tU, tF)
	}

	// Heavy rear stabilizing heel spur.
	heelC := [3]float64{ankle[0], groundY + padH + unit*0.07, ankle[2] - footLen*0.34}
	mmchlAddChamferBox(mats.armorTrim, heelC, [3]float64{footWid * 0.26, unit * 0.15, footLen * 0.42}, unit*0.03, idR, idU, idF)
	mmchlAddBox(mats.rubber, [3]float64{ankle[0], groundY + padH*0.5, ankle[2] - footLen*0.36}, [3]float64{footWid * 0.24, padH, footLen * 0.40}, idR, idU, idF)
}

// -----------------------------------------------------------------------------
// Style 2: Humanoid Assault-Mech Bipedal Leg Assembly
// -----------------------------------------------------------------------------

func mmchlBuildBiped(mats *mmchlMatSet, w, d, h, stride float64, rng *mmchlRNG) {
	unit := math.Min(w, math.Min(d, h)) * 0.26
	pelvisY := h * 0.85
	pelvisW := w * 0.56
	pelvisD := d * 0.46
	pelvisH := h * 0.13
	turretH := h * 0.09
	turretR := math.Min(pelvisW, pelvisD) * 0.42

	hoseSlack := 0.12 + rng.float64()*0.06
	skirtTilt := 0.16 + rng.float64()*0.04

	pelvisPitch := stride * 0.04
	pelvisYaw := -stride * 0.07
	pR, pU, pF := mmchlEulerBasis(pelvisPitch, pelvisYaw, 0)
	pelvisC := [3]float64{0, pelvisY, 0}

	// Core pelvis frame + central codpiece armor block.
	mmchlAddBox(mats.frame, pelvisC, [3]float64{pelvisW * 0.88, pelvisH * 0.82, pelvisD * 0.80}, pR, pU, pF)
	codC := mmchlAdd3(pelvisC, mmchlAdd3(mmchlScale3(pF, pelvisD*0.34), mmchlScale3(pU, -pelvisH*0.18)))
	mmchlAddChamferBox(mats.armor, codC, [3]float64{pelvisW * 0.34, pelvisH * 1.18, pelvisD * 0.44}, pelvisH*0.14, pR, pU, pF)
	// Front codpiece status strip.
	mmchlAddBox(mats.glowPrimary, mmchlAdd3(codC, mmchlAdd3(mmchlScale3(pF, pelvisD*0.23), mmchlScale3(pU, pelvisH*0.22))),
		[3]float64{pelvisW * 0.20, pelvisH * 0.10, pelvisD * 0.04}, pR, pU, pF)

	// Hinged front & side armored skirt plates (tassets).
	for _, side := range []float64{-1, 1} {
		phase := -side * stride
		frontSkirtPitch := -skirtTilt - math.Max(0, phase)*0.22
		fsR, fsU, fsF := mmchlRotBasisX(pR, pU, pF, frontSkirtPitch)
		fsC := mmchlAdd3(pelvisC, mmchlAdd3(mmchlScale3(pR, side*pelvisW*0.32), mmchlAdd3(mmchlScale3(pF, pelvisD*0.44), mmchlScale3(pU, -pelvisH*0.30))))
		mmchlAddChamferBox(mats.armor, fsC, [3]float64{pelvisW * 0.32, pelvisH * 1.05, pelvisD * 0.14}, pelvisH*0.08, fsR, fsU, fsF)

		sideSkirtRoll := side * (0.18 + stride*0.06)
		ssR, ssU, ssF := mmchlRotBasisZ(pR, pU, pF, sideSkirtRoll)
		ssC := mmchlAdd3(pelvisC, mmchlAdd3(mmchlScale3(pR, side*pelvisW*0.54), mmchlScale3(pU, -pelvisH*0.28)))
		mmchlAddChamferBox(mats.armorTrim, ssC, [3]float64{pelvisW * 0.10, pelvisH * 1.10, pelvisD * 0.72}, pelvisH*0.07, ssR, ssU, ssF)
	}

	// Rear thruster/coolant manifold block.
	rearC := mmchlAdd3(pelvisC, mmchlScale3(pF, -pelvisD*0.48))
	mmchlAddChamferBox(mats.armorTrim, rearC, [3]float64{pelvisW * 0.68, pelvisH * 0.90, pelvisD * 0.26}, pelvisH*0.09, pR, pU, pF)
	for _, side := range []float64{-1, 1} {
		nozStart := mmchlAdd3(rearC, mmchlAdd3(mmchlScale3(pR, side*pelvisW*0.20), mmchlScale3(pF, -pelvisD*0.10)))
		nozEnd := mmchlAdd3(nozStart, mmchlAdd3(mmchlScale3(pF, -pelvisD*0.14), mmchlScale3(pU, -pelvisH*0.18)))
		mmchlAddCylinder(mats.joint, nozStart, nozEnd, unit*0.12, unit*0.16, 12)
	}

	// Heavy circular waist turret-ring mounting collar.
	turretBase := mmchlAdd3(pelvisC, mmchlScale3(pU, pelvisH*0.46))
	mmchlAddTurretRing(mats, turretBase, pU, turretR, turretH, 24)

	// Build Left (-1) and Right (+1) humanoid assault legs.
	hipSpanX := w * 0.30
	footSpanX := w * 0.32
	for _, side := range []float64{-1, 1} {
		phase := -side * stride
		footZ := phase * d * 0.42
		footLiftY := 0.0
		if phase > 0 {
			footLiftY = phase * h * 0.012
		}

		hipPos := [3]float64{side * hipSpanX, pelvisY - pelvisH*0.36, 0}
		hipIn := [3]float64{side * (pelvisW * 0.36), pelvisY - pelvisH*0.36, 0}
		mmchlAddCylinder(mats.frame, hipIn, hipPos, unit*0.26, unit*0.24, 14)
		mmchlAddServoDrum(mats, hipPos, [3]float64{side, 0, 0}, unit*0.32, unit*0.30, 16, false)

		kneePos := [3]float64{
			side * (hipSpanX + unit*0.04),
			h*0.47 + phase*h*0.03,
			d*0.08 + phase*d*0.34,
		}
		anklePos := [3]float64{
			side * footSpanX,
			h*0.09 + footLiftY,
			footZ - d*0.02,
		}

		// Thigh structural frame + bulky assault armor shell.
		mmchlAddStrutArmored(mats, hipPos, kneePos, unit*0.28, unit*0.46, side, true)
		// Dual front/rear thigh hydraulic actuators from pelvis to mid-thigh.
		thighMid := mmchlLerp3(hipPos, kneePos, 0.56)
		mmchlAddPiston(mats, [3]float64{side * (hipSpanX - unit*0.16), pelvisY - pelvisH*0.46, d * 0.14},
			mmchlAdd3(thighMid, [3]float64{-side * unit * 0.14, 0, unit * 0.24}), unit*0.08, unit*0.045, 10)
		mmchlAddPiston(mats, [3]float64{side * (hipSpanX - unit*0.14), pelvisY - pelvisH*0.42, -d * 0.16},
			mmchlAdd3(thighMid, [3]float64{-side * unit * 0.12, 0, -unit * 0.24}), unit*0.08, unit*0.045, 10)

		// Knee double-hinged rotary servo drum + projecting patella knee armor shield.
		mmchlAddServoDrum(mats, kneePos, [3]float64{side, 0, 0}, unit*0.34, unit*0.46, 16, true)
		kneeShieldC := mmchlAdd3(kneePos, [3]float64{0, unit * 0.10, unit * 0.36})
		kR, kU, kF := mmchlEulerBasis(-0.18, 0, 0)
		mmchlAddChamferBox(mats.armor, kneeShieldC, [3]float64{unit * 0.52, unit * 0.68, unit * 0.22}, unit*0.06, kR, kU, kF)
		mmchlAddBox(mats.glowAccent, mmchlAdd3(kneeShieldC, [3]float64{0, unit * 0.22, unit * 0.12}),
			[3]float64{unit * 0.26, unit * 0.08, unit * 0.04}, kR, kU, kF)

		// Lower leg (heavy flared assault greave/shin).
		mmchlAddStrutArmored(mats, kneePos, anklePos, unit*0.26, unit*0.48, side, true)
		// Heavy front glacis shin plate & calf stabilizer fin.
		shinMid := mmchlLerp3(kneePos, anklePos, 0.52)
		shinDir := mmchlNorm3(mmchlSub3(kneePos, anklePos))
		sR, sU, sF := mmchlBasisFromUp(shinDir)
		glacisC := mmchlAdd3(shinMid, mmchlScale3(sF, unit*0.34))
		mmchlAddChamferBox(mats.armorTrim, glacisC, [3]float64{unit * 0.44, mmchlLen3(mmchlSub3(kneePos, anklePos)) * 0.66, unit * 0.16}, unit*0.05, sR, sU, sF)
		calfFinC := mmchlAdd3(shinMid, mmchlScale3(sF, -unit*0.36))
		mmchlAddChamferBox(mats.armor, calfFinC, [3]float64{unit * 0.36, mmchlLen3(mmchlSub3(kneePos, anklePos)) * 0.58, unit * 0.20}, unit*0.05, sR, sU, sF)

		// Dual heavy hydraulic dampers flanking the lower leg.
		for _, offX := range []float64{-unit * 0.28, unit * 0.28} {
			pA := mmchlAdd3(kneePos, [3]float64{offX, -unit * 0.14, -unit * 0.18})
			pB := mmchlAdd3(anklePos, [3]float64{offX, unit * 0.18, -unit * 0.16})
			mmchlAddPiston(mats, pA, pB, unit*0.082, unit*0.046, 10)
		}

		// Exposed inner-leg power conduit hose from pelvis to shin.
		h0 := [3]float64{side * (pelvisW * 0.32), pelvisY - pelvisH*0.50, -d * 0.08}
		h1 := [3]float64{side * (hipSpanX - unit*0.30), kneePos[1] + unit*0.10, kneePos[2] - unit*hoseSlack*1.4}
		h2 := mmchlAdd3(shinMid, [3]float64{-side * unit * 0.24, unit * 0.14, -unit * 0.16})
		mmchlAddConduitHose(mats.hose, [][3]float64{h0, h1, h2}, unit*0.058, 8, 16, 14)

		// Ankle servo drum & broad articulated humanoid assault foot.
		mmchlAddServoDrum(mats, anklePos, [3]float64{side, 0, 0}, unit*0.26, unit*0.36, 14, true)
		mmchlAddBipedFoot(mats, anklePos, unit, d*0.42, w*0.30)
	}
}

func mmchlAddBipedFoot(mats *mmchlMatSet, ankle [3]float64, unit, footLen, footWid float64) {
	groundY := ankle[1] - unit*0.32
	padH := unit * 0.11
	idR, idU, idF := [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}

	// Main armored foot bridge & ankle guard.
	bridgeC := [3]float64{ankle[0], groundY + padH + unit*0.14, ankle[2] + footLen*0.05}
	mmchlAddChamferBox(mats.armor, bridgeC, [3]float64{footWid * 0.72, unit * 0.28, footLen * 0.50}, unit*0.05, idR, idU, idF)
	mmchlAddBox(mats.rubber, [3]float64{ankle[0], groundY + padH*0.5, ankle[2] + footLen*0.04}, [3]float64{footWid * 0.68, padH, footLen * 0.46}, idR, idU, idF)

	// Articulated split front armored toe-pads (left/right wide toes).
	for _, s := range []float64{-1, 1} {
		yaw := s * 0.10
		tR, tU, tF := mmchlEulerBasis(0, yaw, 0)
		toeC := [3]float64{ankle[0] + s*footWid*0.22, groundY + padH + unit*0.10, ankle[2] + footLen*0.40}
		mmchlAddChamferBox(mats.armor, toeC, [3]float64{footWid * 0.36, unit * 0.20, footLen * 0.34}, unit*0.04, tR, tU, tF)
		mmchlAddBox(mats.rubber, [3]float64{toeC[0], groundY + padH*0.5, toeC[2]}, [3]float64{footWid * 0.34, padH, footLen * 0.32}, tR, tU, tF)
	}

	// Heavy armored heel counterweight block.
	heelC := [3]float64{ankle[0], groundY + padH + unit*0.11, ankle[2] - footLen*0.32}
	mmchlAddChamferBox(mats.armorTrim, heelC, [3]float64{footWid * 0.62, unit * 0.22, footLen * 0.28}, unit*0.04, idR, idU, idF)
	mmchlAddBox(mats.rubber, [3]float64{heelC[0], groundY + padH*0.5, heelC[2]}, [3]float64{footWid * 0.58, padH, footLen * 0.26}, idR, idU, idF)

	// Lateral foot stabilizer outrigger bumpers.
	for _, s := range []float64{-1, 1} {
		latC := [3]float64{ankle[0] + s*footWid*0.42, groundY + padH + unit*0.08, ankle[2] + footLen*0.02}
		mmchlAddChamferBox(mats.frame, latC, [3]float64{footWid * 0.16, unit * 0.16, footLen * 0.28}, unit*0.03, idR, idU, idF)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Industrial Spider-Walker Quadruped Mech Chassis
// -----------------------------------------------------------------------------

func mmchlBuildQuad(mats *mmchlMatSet, w, d, h, stride float64, rng *mmchlRNG) {
	unit := math.Min(w, math.Min(d, h)) * 0.24
	hullY := h * 0.62
	hullR := math.Min(w, d) * 0.22
	hullH := h * 0.20
	turretH := h * 0.14
	turretR := hullR * 0.72

	hoseSlack := 0.14 + rng.float64()*0.06

	// Subtle chassis pitch/roll sway during diagonal spider gait.
	chassisPitch := stride * 0.035
	chassisRoll := -stride * 0.035
	cR, cU, cF := mmchlEulerBasis(chassisPitch, 0, chassisRoll)
	hullC := [3]float64{0, hullY, 0}

	// Octagonal central armored hull + heavy belly skid-plate.
	mmchlAddCylinder(mats.armor, mmchlAdd3(hullC, mmchlScale3(cU, -hullH*0.46)), mmchlAdd3(hullC, mmchlScale3(cU, hullH*0.46)), hullR*1.04, hullR*0.92, 8)
	mmchlAddCylinder(mats.frame, mmchlAdd3(hullC, mmchlScale3(cU, -hullH*0.64)), mmchlAdd3(hullC, mmchlScale3(cU, -hullH*0.44)), hullR*0.76, hullR*0.98, 8)

	// Four cardinal bumper plates + warning beacons on the central hull.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		bR, bU, bF := mmchlRotBasisY(cR, cU, cF, ang)
		bC := mmchlAdd3(hullC, mmchlScale3(bF, hullR*0.96))
		mmchlAddChamferBox(mats.armorTrim, bC, [3]float64{hullR * 0.68, hullH * 0.66, unit * 0.22}, unit*0.04, bR, bU, bF)
		lampC := mmchlAdd3(bC, mmchlAdd3(mmchlScale3(bF, unit*0.12), mmchlScale3(bU, hullH*0.14)))
		mmchlAddBox(mats.glowAccent, lampC, [3]float64{hullR * 0.34, hullH * 0.12, unit * 0.05}, bR, bU, bF)
	}

	// Wide central turret-ring mounting collar on top of hull.
	turretBase := mmchlAdd3(hullC, mmchlScale3(cU, hullH*0.46))
	mmchlAddTurretRing(mats, turretBase, cU, turretR, turretH, 28)

	// 4 Spider Legs at diagonal corners (45°, 135°, 225°, 315°).
	// Alternating diagonal gait: legs 0 & 2 advance, legs 1 & 3 sweep back.
	reachX := w * 0.44
	reachZ := d * 0.44
	for legIdx := 0; legIdx < 4; legIdx++ {
		baseAz := (float64(legIdx)*90.0 + 45.0) * math.Pi / 180.0
		diagSign := 1.0
		if legIdx%2 == 1 {
			diagSign = -1.0
		}
		az := baseAz + diagSign*stride*0.18
		ca, sa := math.Cos(az), math.Sin(az)
		radDir := [3]float64{ca, 0, sa}
		tanDir := [3]float64{-sa, 0, ca}

		// Hip sponson outrigger & vertical yaw turret drum.
		sponsonC := mmchlAdd3(hullC, mmchlScale3(radDir, hullR*0.92))
		mmchlAddCylinder(mats.frame, hullC, sponsonC, unit*0.26, unit*0.24, 12)
		mmchlAddServoDrum(mats, sponsonC, [3]float64{0, 1, 0}, unit*0.30, unit*0.38, 14, false)

		hipPos := mmchlAdd3(sponsonC, mmchlScale3(radDir, unit*0.34))
		mmchlAddServoDrum(mats, hipPos, tanDir, unit*0.28, unit*0.36, 14, true)

		// High arched knee position (rises above hull height for classic spider silhouette).
		kneeReachX := reachX * (0.64 + diagSign*stride*0.04)
		kneeReachZ := reachZ * (0.64 + diagSign*stride*0.04)
		kneePos := [3]float64{
			ca * kneeReachX,
			h * (0.86 + diagSign*stride*0.03),
			sa * kneeReachZ,
		}

		// Ankle & grounded foot pad at outer perimeter.
		footLiftY := 0.0
		if diagSign > 0 {
			footLiftY = stride * h * 0.015
		}
		anklePos := [3]float64{
			ca * reachX,
			h*0.09 + footLiftY,
			sa * reachZ,
		}

		// Upper Femur (Hip -> High Knee) with heavy top armor carapace.
		mmchlAddStrutArmored(mats, hipPos, kneePos, unit*0.22, unit*0.36, 1.0, true)
		// Underneath hydraulic lift piston from lower hull sponson to mid-femur.
		liftA := mmchlAdd3(sponsonC, [3]float64{0, -hullH * 0.42, 0})
		liftB := mmchlLerp3(hipPos, kneePos, 0.58)
		liftB[1] -= unit * 0.14
		mmchlAddPiston(mats, liftA, liftB, unit*0.095, unit*0.052, 10)

		// High Knee rotary servo drum.
		mmchlAddServoDrum(mats, kneePos, tanDir, unit*0.34, unit*0.42, 16, true)

		// Lower Tibia Stilt (High Knee -> Ankle) with outer shield plate.
		mmchlAddStrutArmored(mats, kneePos, anklePos, unit*0.18, unit*0.30, 1.0, false)
		// Dual hydraulic knee-angle damper pistons bridging femur-underside to mid-tibia.
		tibiaMid := mmchlLerp3(kneePos, anklePos, 0.44)
		femurNear := mmchlLerp3(hipPos, kneePos, 0.72)
		for _, offT := range []float64{-unit * 0.20, unit * 0.20} {
			pA := mmchlAdd3(femurNear, mmchlAdd3(mmchlScale3(tanDir, offT), [3]float64{0, -unit * 0.16, 0}))
			pB := mmchlAdd3(tibiaMid, mmchlAdd3(mmchlScale3(tanDir, offT), mmchlScale3(radDir, -unit*0.14)))
			mmchlAddPiston(mats, pA, pB, unit*0.072, unit*0.040, 10)
		}

		// Exposed flexible power conduit hose arching from hull over hip into knee.
		h0 := mmchlAdd3(hullC, mmchlAdd3(mmchlScale3(radDir, hullR*0.86), [3]float64{0, hullH * 0.24, 0}))
		h1 := mmchlAdd3(mmchlLerp3(hipPos, kneePos, 0.5), [3]float64{0, unit * (0.28 + hoseSlack), 0})
		h2 := mmchlAdd3(kneePos, mmchlAdd3(mmchlScale3(tanDir, unit*0.20), [3]float64{0, unit * 0.12, 0}))
		mmchlAddConduitHose(mats.hose, [][3]float64{h0, h1, h2}, unit*0.052, 8, 14, 12)

		// Ankle collar & 3-claw radial industrial spider foot pad.
		mmchlAddServoDrum(mats, anklePos, tanDir, unit*0.20, unit*0.26, 12, false)
		mmchlAddQuadFoot(mats, anklePos, radDir, unit)
	}
}

func mmchlAddQuadFoot(mats *mmchlMatSet, ankle, radDir [3]float64, unit float64) {
	groundY := ankle[1] - unit*0.28
	padH := unit * 0.10
	baseAz := math.Atan2(radDir[2], radDir[0])

	// Central circular shock foot hub & rubber sole.
	mmchlAddCylinder(mats.armor, [3]float64{ankle[0], groundY + padH, ankle[2]}, [3]float64{ankle[0], groundY + padH + unit*0.20, ankle[2]}, unit*0.30, unit*0.22, 12)
	mmchlAddCylinder(mats.rubber, [3]float64{ankle[0], groundY, ankle[2]}, [3]float64{ankle[0], groundY + padH, ankle[2]}, unit*0.28, unit*0.28, 12)

	// 3 radial splayed industrial gripper claws at 120° intervals.
	for i := 0; i < 3; i++ {
		ang := baseAz + float64(i)*(2.0*math.Pi/3.0)
		cR, cU, cF := mmchlEulerBasis(0, ang, 0)
		clawDir := cF
		clawMid := mmchlAdd3([3]float64{ankle[0], groundY + padH + unit*0.09, ankle[2]}, mmchlScale3(clawDir, unit*0.36))
		mmchlAddChamferBox(mats.armorTrim, clawMid, [3]float64{unit * 0.18, unit * 0.16, unit * 0.36}, unit*0.03, cR, cU, cF)
		clawPad := mmchlAdd3([3]float64{ankle[0], groundY + padH*0.5, ankle[2]}, mmchlScale3(clawDir, unit*0.42))
		mmchlAddBox(mats.rubber, clawPad, [3]float64{unit * 0.16, padH, unit * 0.24}, cR, cU, cF)
	}
}

// -----------------------------------------------------------------------------
// Composite Mechanical Sub-Assemblies
// -----------------------------------------------------------------------------

// mmchlAddTurretRing builds a stepped circular turret-ring mounting collar with
// bolted bearing flange, internal gear ring teeth, central power coupling shaft,
// and status indicator segments.
func mmchlAddTurretRing(mats *mmchlMatSet, base, up [3]float64, outerR, height float64, segs int) {
	u := mmchlNorm3(up)
	p0 := base
	p1 := mmchlAdd3(base, mmchlScale3(u, height*0.36))
	p2 := mmchlAdd3(base, mmchlScale3(u, height*0.74))
	p3 := mmchlAdd3(base, mmchlScale3(u, height))

	// Stepped armor base flange, machined bearing race, and upper mounting lip.
	mmchlAddCylinder(mats.armorTrim, p0, p1, outerR*1.08, outerR*1.02, segs)
	mmchlAddCylinder(mats.joint, p1, p2, outerR*0.92, outerR*0.92, segs)
	mmchlAddCylinder(mats.armor, p2, p3, outerR*0.98, outerR*0.86, segs)
	// Central power-coupling column inside the ring.
	mmchlAddCylinder(mats.frame, p1, mmchlAdd3(p3, mmchlScale3(u, height*0.18)), outerR*0.42, outerR*0.36, 16)
	mmchlAddCylinder(mats.chrome, p3, mmchlAdd3(p3, mmchlScale3(u, height*0.26)), outerR*0.16, outerR*0.16, 12)

	// Perimeter mounting bolts and glowing status ring segments.
	rVec, _, fVec := mmchlBasisFromUp(u)
	boltCount := 12
	for i := 0; i < boltCount; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(boltCount)
		dir := mmchlAdd3(mmchlScale3(rVec, math.Cos(ang)), mmchlScale3(fVec, math.Sin(ang)))
		bBase := mmchlAdd3(p1, mmchlScale3(dir, outerR*0.96))
		bTop := mmchlAdd3(bBase, mmchlScale3(u, height*0.12))
		mmchlAddCylinder(mats.chrome, bBase, bTop, outerR*0.045, outerR*0.045, 6)

		if i%3 == 0 {
			tan := mmchlNorm3(mmchlCross3(u, dir))
			glowC := mmchlAdd3(mmchlLerp3(p1, p2, 0.5), mmchlScale3(dir, outerR*0.94))
			mmchlAddBox(mats.glowPrimary, glowC, [3]float64{outerR * 0.24, height * 0.14, outerR * 0.06}, tan, u, dir)
		}
	}
}

// mmchlAddServoDrum builds a rotary servo drum with machined hub, stepped bearing
// end-caps, bolt heads, and optional glowing status rings.
func mmchlAddServoDrum(mats *mmchlMatSet, center, axis [3]float64, radius, length float64, segs int, addGlow bool) {
	ax := mmchlNorm3(axis)
	half := length * 0.5
	p0 := mmchlAdd3(center, mmchlScale3(ax, -half))
	p1 := mmchlAdd3(center, mmchlScale3(ax, half))

	// Main servo housing drum.
	mmchlAddCylinder(mats.joint, p0, p1, radius, radius, segs)
	// Center flange ring.
	mmchlAddCylinder(mats.armorTrim, mmchlAdd3(center, mmchlScale3(ax, -length*0.14)), mmchlAdd3(center, mmchlScale3(ax, length*0.14)), radius*1.08, radius*1.08, segs)

	// End caps with stepped chrome axle pin & optional glowing status ring.
	for _, s := range []float64{-1, 1} {
		capIn := mmchlAdd3(center, mmchlScale3(ax, s*half))
		capOut := mmchlAdd3(center, mmchlScale3(ax, s*(half+length*0.14)))
		mmchlAddCylinder(mats.frame, capIn, capOut, radius*0.76, radius*0.64, segs)
		pinOut := mmchlAdd3(center, mmchlScale3(ax, s*(half+length*0.22)))
		mmchlAddCylinder(mats.chrome, capOut, pinOut, radius*0.26, radius*0.22, 10)

		if addGlow {
			gIn := mmchlAdd3(center, mmchlScale3(ax, s*(half+length*0.02)))
			gOut := mmchlAdd3(center, mmchlScale3(ax, s*(half+length*0.09)))
			mmchlAddCylinder(mats.glowPrimary, gIn, gOut, radius*0.84, radius*0.84, segs)
		}
	}
}

// mmchlAddPiston builds a hydraulic actuator spanning p0 -> p1 with clevis lugs,
// anodized outer cylinder barrel, seal collar, and chrome piston rod.
func mmchlAddPiston(mats *mmchlMatSet, p0, p1 [3]float64, outerR, rodR float64, segs int) {
	span := mmchlSub3(p1, p0)
	length := mmchlLen3(span)
	if length < 1e-4 {
		return
	}
	dir := mmchlScale3(span, 1.0/length)
	sleeveEnd := mmchlAdd3(p0, mmchlScale3(dir, length*0.58))
	collarEnd := mmchlAdd3(p0, mmchlScale3(dir, length*0.64))

	// End clevis collars.
	mmchlAddCylinder(mats.joint, p0, mmchlAdd3(p0, mmchlScale3(dir, length*0.08)), outerR*1.22, outerR*1.22, segs)
	mmchlAddCylinder(mats.joint, mmchlAdd3(p1, mmchlScale3(dir, -length*0.07)), p1, rodR*1.55, rodR*1.55, segs)
	// Outer hydraulic barrel, wiper seal collar, and polished chrome piston rod.
	mmchlAddCylinder(mats.hydraulic, mmchlAdd3(p0, mmchlScale3(dir, length*0.06)), sleeveEnd, outerR, outerR, segs)
	mmchlAddCylinder(mats.frame, sleeveEnd, collarEnd, outerR*1.12, outerR*1.04, segs)
	mmchlAddCylinder(mats.chrome, sleeveEnd, mmchlAdd3(p1, mmchlScale3(dir, -length*0.05)), rodR, rodR, segs)
}

// mmchlAddStrutArmored builds a structural leg beam from p0 to p1 wrapped in
// beveled armor plating and side reinforcement ribs.
func mmchlAddStrutArmored(mats *mmchlMatSet, p0, p1 [3]float64, coreR, armorW, side float64, heavyCap bool) {
	span := mmchlSub3(p1, p0)
	length := mmchlLen3(span)
	if length < 1e-4 {
		return
	}
	up := mmchlScale3(span, 1.0/length)
	r, u, f := mmchlBasisFromUp(up)
	mid := mmchlLerp3(p0, p1, 0.5)

	// Load-bearing dark steel inner core column.
	mmchlAddCylinder(mats.frame, p0, p1, coreR, coreR*0.92, 12)
	// Chamfered main armor housing around the middle 74% of the strut.
	armorLen := length * 0.74
	armorD := armorW * 0.92
	mmchlAddChamferBox(mats.armor, mid, [3]float64{armorW, armorLen, armorD}, coreR*0.24, r, u, f)

	// Side trim reinforcement plate.
	sidePlateC := mmchlAdd3(mid, mmchlScale3(r, side*armorW*0.52))
	mmchlAddChamferBox(mats.armorTrim, sidePlateC, [3]float64{coreR * 0.36, armorLen * 0.78, armorD * 0.62}, coreR*0.08, r, u, f)

	if heavyCap {
		capC := mmchlAdd3(mid, mmchlScale3(f, armorD*0.50))
		mmchlAddChamferBox(mats.armorTrim, capC, [3]float64{armorW * 0.74, armorLen * 0.64, coreR * 0.36}, coreR*0.09, r, u, f)
	}
}

// mmchlAddConduitHose sweeps a ribbed flexible power conduit hose along a
// quadratic Bezier curve defined by 3 control points.
func mmchlAddConduitHose(sub *mmchlSubmesh, ctrl [][3]float64, radius float64, radialSegs, pathSegs, ribCount int) {
	if len(ctrl) < 3 || radialSegs < 4 || pathSegs < 2 || radius <= 1e-6 {
		return
	}
	p0, p1, p2 := ctrl[0], ctrl[1], ctrl[2]
	pts := make([][3]float64, pathSegs+1)
	tans := make([][3]float64, pathSegs+1)
	for i := 0; i <= pathSegs; i++ {
		t := float64(i) / float64(pathSegs)
		u := 1.0 - t
		pts[i] = [3]float64{
			u*u*p0[0] + 2*u*t*p1[0] + t*t*p2[0],
			u*u*p0[1] + 2*u*t*p1[1] + t*t*p2[1],
			u*u*p0[2] + 2*u*t*p1[2] + t*t*p2[2],
		}
		tan := [3]float64{
			2*u*(p1[0]-p0[0]) + 2*t*(p2[0]-p1[0]),
			2*u*(p1[1]-p0[1]) + 2*t*(p2[1]-p1[1]),
			2*u*(p1[2]-p0[2]) + 2*t*(p2[2]-p1[2]),
		}
		tans[i] = mmchlNorm3(tan)
	}

	rings := make([][][3]float64, pathSegs+1)
	norms := make([][][3]float64, pathSegs+1)
	curU, curV := mmchlBasis(tans[0])

	for i := 0; i <= pathSegs; i++ {
		if i > 0 {
			// Parallel-transport frame to prevent twisting.
			tDir := tans[i]
			dotU := mmchlDot3(curU, tDir)
			projU := mmchlSub3(curU, mmchlScale3(tDir, dotU))
			if mmchlLen3(projU) > 1e-6 {
				curU = mmchlNorm3(projU)
				curV = mmchlNorm3(mmchlCross3(tDir, curU))
			} else {
				curU, curV = mmchlBasis(tDir)
			}
		}
		t := float64(i) / float64(pathSegs)
		rib := 1.0 + 0.14*math.Sin(t*float64(ribCount)*2.0*math.Pi)
		r := radius * rib

		rings[i] = make([][3]float64, radialSegs)
		norms[i] = make([][3]float64, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := float64(j) * 2.0 * math.Pi / float64(radialSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mmchlNorm3([3]float64{
				curU[0]*ca + curV[0]*sa,
				curU[1]*ca + curV[1]*sa,
				curU[2]*ca + curV[2]*sa,
			})
			norms[i][j] = n
			rings[i][j] = mmchlAdd3(pts[i], mmchlScale3(n, r))
		}
	}

	for i := 0; i < pathSegs; i++ {
		v0 := float64(i) / float64(pathSegs)
		v1 := float64(i+1) / float64(pathSegs)
		for j := 0; j < radialSegs; j++ {
			jn := (j + 1) % radialSegs
			u0 := float64(j) / float64(radialSegs)
			u1 := float64(j+1) / float64(radialSegs)
			a := sub.addVertex(rings[i][j], norms[i][j], [2]float64{u0, v0})
			b := sub.addVertex(rings[i][jn], norms[i][jn], [2]float64{u1, v0})
			c := sub.addVertex(rings[i+1][jn], norms[i+1][jn], [2]float64{u1, v1})
			d := sub.addVertex(rings[i+1][j], norms[i+1][j], [2]float64{u0, v1})
			sub.addTri(a, b, c)
			sub.addTri(a, c, d)
		}
	}
	// Cap ends cleanly.
	for j := 0; j < radialSegs; j++ {
		jn := (j + 1) % radialSegs
		sub.addFlatTri(pts[0], rings[0][jn], rings[0][j], 1.0)
		sub.addFlatTri(pts[pathSegs], rings[pathSegs][j], rings[pathSegs][jn], 1.0)
	}
}

// -----------------------------------------------------------------------------
// Primitive Mesh Builders
// -----------------------------------------------------------------------------

func mmchlAddBox(sub *mmchlSubmesh, center, size [3]float64, right, up, fwd [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + right[0]*sx*hx + up[0]*sy*hy + fwd[0]*sz*hz,
			center[1] + right[1]*sx*hx + up[1]*sy*hy + fwd[1]*sz*hz,
			center[2] + right[2]*sx*hx + up[2]*sy*hy + fwd[2]*sz*hz,
		}
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	sub.addFlatQuad(p001, p101, p111, p011, 1.0) // +fwd
	sub.addFlatQuad(p100, p000, p010, p110, 1.0) // -fwd
	sub.addFlatQuad(p101, p100, p110, p111, 1.0) // +right
	sub.addFlatQuad(p000, p001, p011, p010, 1.0) // -right
	sub.addFlatQuad(p011, p111, p110, p010, 1.0) // +up
	sub.addFlatQuad(p000, p100, p101, p001, 1.0) // -up
}

// mmchlAddChamferBox builds a 3-tier beveled armor block (tapered top and bottom
// caps around a central straight band) for angular mechanical silhouettes.
func mmchlAddChamferBox(sub *mmchlSubmesh, center, size [3]float64, bevel float64, right, up, fwd [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	b := math.Min(bevel, math.Min(hx, math.Min(hy, hz))*0.42)
	if b <= 1e-5 {
		mmchlAddBox(sub, center, size, right, up, fwd)
		return
	}

	ring := func(y, rx, rz float64) [4][3]float64 {
		mk := func(sx, sz float64) [3]float64 {
			return [3]float64{
				center[0] + right[0]*sx*rx + up[0]*y + fwd[0]*sz*rz,
				center[1] + right[1]*sx*rx + up[1]*y + fwd[1]*sz*rz,
				center[2] + right[2]*sx*rx + up[2]*y + fwd[2]*sz*rz,
			}
		}
		return [4][3]float64{
			mk(-1, 1),
			mk(1, 1),
			mk(1, -1),
			mk(-1, -1),
		}
	}

	rBot := ring(-hy, hx-b, hz-b)
	rMidBot := ring(-hy+b, hx, hz)
	rMidTop := ring(hy-b, hx, hz)
	rTop := ring(hy, hx-b, hz-b)

	// Bottom and top caps.
	sub.addFlatQuad(rBot[3], rBot[2], rBot[1], rBot[0], 1.0)
	sub.addFlatQuad(rTop[0], rTop[1], rTop[2], rTop[3], 1.0)

	// Connect the 3 ring bands.
	bands := [][2][4][3]float64{
		{rBot, rMidBot},
		{rMidBot, rMidTop},
		{rMidTop, rTop},
	}
	for _, band := range bands {
		lo, hi := band[0], band[1]
		for i := 0; i < 4; i++ {
			in := (i + 1) % 4
			sub.addFlatQuad(lo[i], lo[in], hi[in], hi[i], 1.0)
		}
	}
}

func mmchlAddCylinder(sub *mmchlSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 3 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	axis := mmchlSub3(p1, p0)
	length := mmchlLen3(axis)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	u, v := mmchlBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		norms[i] = mmchlNorm3(mmchlAdd3(rad, mmchlScale3(dir, slope)))
		ring0[i] = mmchlAdd3(p0, mmchlScale3(rad, r0))
		ring1[i] = mmchlAdd3(p1, mmchlScale3(rad, r1))
	}

	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a := sub.addVertex(ring0[i], norms[i], [2]float64{u0, 0})
		b := sub.addVertex(ring0[in], norms[in], [2]float64{u1, 0})
		c := sub.addVertex(ring1[in], norms[in], [2]float64{u1, length})
		d := sub.addVertex(ring1[i], norms[i], [2]float64{u0, length})
		sub.addTri(a, b, c)
		sub.addTri(a, c, d)
	}
	if r0 > 1e-9 {
		for i := 0; i < segs; i++ {
			in := (i + 1) % segs
			sub.addFlatTri(p0, ring0[in], ring0[i], 1.0)
		}
	}
	if r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			in := (i + 1) % segs
			sub.addFlatTri(p1, ring1[i], ring1[in], 1.0)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, Basis, PRNG & File Utilities
// -----------------------------------------------------------------------------

func mmchlEulerBasis(pitch, yaw, roll float64) (right, up, fwd [3]float64) {
	right, up, fwd = [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}
	right, up, fwd = mmchlRotBasisY(right, up, fwd, yaw)
	right, up, fwd = mmchlRotBasisX(right, up, fwd, pitch)
	right, up, fwd = mmchlRotBasisZ(right, up, fwd, roll)
	return right, up, fwd
}

func mmchlRotBasisX(r, u, f [3]float64, rad float64) ([3]float64, [3]float64, [3]float64) {
	c, s := math.Cos(rad), math.Sin(rad)
	u2 := mmchlNorm3(mmchlAdd3(mmchlScale3(u, c), mmchlScale3(f, s)))
	f2 := mmchlNorm3(mmchlAdd3(mmchlScale3(u, -s), mmchlScale3(f, c)))
	return r, u2, f2
}

func mmchlRotBasisY(r, u, f [3]float64, rad float64) ([3]float64, [3]float64, [3]float64) {
	c, s := math.Cos(rad), math.Sin(rad)
	r2 := mmchlNorm3(mmchlAdd3(mmchlScale3(r, c), mmchlScale3(f, -s)))
	f2 := mmchlNorm3(mmchlAdd3(mmchlScale3(r, s), mmchlScale3(f, c)))
	return r2, u, f2
}

func mmchlRotBasisZ(r, u, f [3]float64, rad float64) ([3]float64, [3]float64, [3]float64) {
	c, s := math.Cos(rad), math.Sin(rad)
	r2 := mmchlNorm3(mmchlAdd3(mmchlScale3(r, c), mmchlScale3(u, s)))
	u2 := mmchlNorm3(mmchlAdd3(mmchlScale3(r, -s), mmchlScale3(u, c)))
	return r2, u2, f
}

func mmchlBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := mmchlNorm3(mmchlCross3(up, dir))
	v := mmchlNorm3(mmchlCross3(dir, u))
	return u, v
}

func mmchlBasisFromUp(up [3]float64) (right, u, fwd [3]float64) {
	u = mmchlNorm3(up)
	ref := [3]float64{0, 0, 1}
	if math.Abs(u[2]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right = mmchlNorm3(mmchlCross3(u, ref))
	fwd = mmchlNorm3(mmchlCross3(right, u))
	return right, u, fwd
}

func mmchlAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mmchlSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mmchlScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mmchlLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mmchlDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mmchlCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mmchlLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mmchlNorm3(v [3]float64) [3]float64 {
	l := mmchlLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mmchlDegenerateTri(a, b, c [3]float64) bool {
	return mmchlLen3(mmchlCross3(mmchlSub3(b, a), mmchlSub3(c, a))) < 1e-11
}

func mmchlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mmchlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmchlCleanZero(v[0]), mmchlCleanZero(v[1]), mmchlCleanZero(v[2])}
}

type mmchlRNG struct {
	state uint64
}

func mmchlNewRNG(seed int64) *mmchlRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mmchlRNG{state: s}
}

func (r *mmchlRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmchlRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mmchlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmechlegs-*.tmp")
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
