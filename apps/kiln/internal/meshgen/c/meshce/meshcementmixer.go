package meshce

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshcementmixerCommand = &clikit.Command{
	Name:    "meshcementmixer",
	Summary: "Generate procedural concrete mixer truck, portable construction-site drum mixer, and towable trailer mortar mixer GLBs",
	Define:  mcmxrDefine,
}

const (
	mcmxrDefaultStyle = "truck"
	mcmxrDefaultSpin  = 0.0
	mcmxrDefaultChute = 0.0
	mcmxrDefaultLit   = true
	mcmxrDefaultSeed  = int64(1)

	mcmxrMinChute = -45.0
	mcmxrMaxChute = 45.0
)

type mcmxrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Spin   float64
	Chute  float64
	Lit    bool
	Seed   int64
}

type mcmxrReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Spin        float64    `json:"spin"`
	Chute       float64    `json:"chute"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcmxrResult struct {
	clikit.Result
	mcmxrReport
}

func mcmxrStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case "portable":
		return 0.92, 1.38, 1.35
	case "trailer":
		return 1.72, 2.85, 1.75
	default: // truck
		return 2.55, 8.60, 3.75
	}
}

func mcmxrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		spin    float64
		chute   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcmxrDefaultStyle, "cement mixer `style`: truck, portable, or trailer")
	fs.Float64Var(&width, "width", 0, "overall mixer `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall mixer `depth` (length) in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall mixer `height` in meters (0 uses style default)")
	fs.Float64Var(&spin, "spin", mcmxrDefaultSpin, "mixing drum rotation `angle` in degrees")
	fs.Float64Var(&chute, "chute", mcmxrDefaultChute, "rear discharge chute swing `angle` in degrees (-45..45)")
	fs.BoolVar(&lit, "lit", mcmxrDefaultLit, "emit glowing headlights, taillights, and amber roof strobe beacon")
	fs.Int64Var(&seed, "seed", mcmxrDefaultSeed, "deterministic PRNG `seed` for paint and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cementmixer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cementmixer needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "truck", "portable", "trailer":
		default:
			return clikit.Usagef("-style must be truck, portable, or trailer, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(spin) || math.IsInf(spin, 0) {
			return clikit.Usagef("-spin must be finite, got %v", spin)
		}
		if math.IsNaN(chute) || math.IsInf(chute, 0) || chute < mcmxrMinChute || chute > mcmxrMaxChute {
			return clikit.Usagef("-chute must be finite and in [%.0f, %.0f], got %v", mcmxrMinChute, mcmxrMaxChute, chute)
		}

		opts := mcmxrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Spin:   spin,
			Chute:  chute,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mcmxrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcmxrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcementmixer"},
			mcmxrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, spin=%.1f, chute=%.1f, lit=%t, dims=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Spin, rep.Chute, rep.Lit, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material Palette & Submesh Accumulators ---

type mcmxrPalette struct {
	paint     [3]float64
	stripe    [3]float64
	steel     [3]float64
	rubber    [3]float64
	glass     [3]float64
	concrete  [3]float64
	chrome    [3]float64
	headlight [3]float64
	taillight [3]float64
	beacon    [3]float64
}

func mcmxrMakePalette(style string, rng *mcmxrRNG) mcmxrPalette {
	// Deterministic construction livery choices per style and seed.
	var paint, stripe [3]float64
	variant := int(rng.nextU64() % 3)
	switch style {
	case "portable":
		switch variant {
		case 0:
			paint = mcmxrHexRGB(0xe6, 0x72, 0x16)  // safety orange
			stripe = mcmxrHexRGB(0xf2, 0xc2, 0x1e) // construction yellow
		case 1:
			paint = mcmxrHexRGB(0xe8, 0xb2, 0x1c)  // caterpillar yellow
			stripe = mcmxrHexRGB(0xd2, 0x3a, 0x18) // industrial red-orange
		default:
			paint = mcmxrHexRGB(0xd4, 0x3c, 0x20)  // jobsite red
			stripe = mcmxrHexRGB(0xf0, 0xca, 0x28) // hazard yellow
		}
	case "trailer":
		switch variant {
		case 0:
			paint = mcmxrHexRGB(0xe4, 0xa8, 0x1a)  // heavy equipment yellow
			stripe = mcmxrHexRGB(0xdc, 0x4c, 0x14) // safety orange
		case 1:
			paint = mcmxrHexRGB(0xdc, 0x62, 0x18)  // mortar orange
			stripe = mcmxrHexRGB(0xeb, 0xe8, 0xdc) // off-white stripe
		default:
			paint = mcmxrHexRGB(0xe8, 0xe6, 0xdc)  // fleet white
			stripe = mcmxrHexRGB(0xd8, 0x52, 0x14) // orange stripe
		}
	default: // truck
		switch variant {
		case 0:
			paint = mcmxrHexRGB(0xea, 0xe8, 0xe0)  // transit-mix white
			stripe = mcmxrHexRGB(0xe4, 0x5c, 0x14) // helical safety orange
		case 1:
			paint = mcmxrHexRGB(0xec, 0xb2, 0x1c)  // heavy construction yellow
			stripe = mcmxrHexRGB(0xc8, 0x2c, 0x18) // helical crimson-orange
		default:
			paint = mcmxrHexRGB(0xe6, 0x6a, 0x18)  // commercial orange
			stripe = mcmxrHexRGB(0xf0, 0xec, 0xe2) // helical white
		}
	}

	return mcmxrPalette{
		paint:     paint,
		stripe:    stripe,
		steel:     mcmxrHexRGB(0x2e, 0x34, 0x3c),
		rubber:    mcmxrHexRGB(0x14, 0x16, 0x19),
		glass:     mcmxrHexRGB(0x22, 0x36, 0x46),
		concrete:  mcmxrHexRGB(0x7c, 0x80, 0x7e),
		chrome:    mcmxrHexRGB(0xc4, 0xca, 0xd0),
		headlight: mcmxrHexRGB(0xff, 0xf2, 0xd6),
		taillight: mcmxrHexRGB(0xd6, 0x1c, 0x18),
		beacon:    mcmxrHexRGB(0xff, 0x9c, 0x14),
	}
}

func mcmxrHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mcmxrSRGBToLinear(float64(r) / 255.0),
		mcmxrSRGBToLinear(float64(g) / 255.0),
		mcmxrSRGBToLinear(float64(b) / 255.0),
	}
}

func mcmxrSRGBToLinear(c float64) float64 {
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

type mcmxrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcmxrSubmesh) addVertex(p, n [3]float64, uv [2]float64) uint32 {
	nn := mcmxrNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mcmxrSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcmxrSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mcmxrSub3(p1, p0)
	e2 := mcmxrSub3(p2, p0)
	n := mcmxrCross3(e1, e2)
	if mcmxrLen3(n) < 1e-11 {
		e2 = mcmxrSub3(p3, p0)
		n = mcmxrCross3(e1, e2)
	}
	if mcmxrLen3(n) < 1e-11 {
		return
	}
	n = mcmxrNorm3(n)
	uLen := mcmxrLen3(e1) * uvScale
	vLen := mcmxrLen3(mcmxrSub3(p3, p0)) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{uLen, vLen})
	i3 := s.addVertex(p3, n, [2]float64{0, vLen})
	if !mcmxrDegenerateTri(p0, p1, p2) {
		s.addTri(i0, i1, i2)
	}
	if !mcmxrDegenerateTri(p0, p2, p3) {
		s.addTri(i0, i2, i3)
	}
}

func (s *mcmxrSubmesh) addFlatTri(p0, p1, p2 [3]float64, uvScale float64) {
	if mcmxrDegenerateTri(p0, p1, p2) {
		return
	}
	e1 := mcmxrSub3(p1, p0)
	e2 := mcmxrSub3(p2, p0)
	n := mcmxrNorm3(mcmxrCross3(e1, e2))
	uLen := mcmxrLen3(e1) * uvScale
	vLen := mcmxrLen3(e2) * uvScale
	i0 := s.addVertex(p0, n, [2]float64{0, 0})
	i1 := s.addVertex(p1, n, [2]float64{uLen, 0})
	i2 := s.addVertex(p2, n, [2]float64{0.5 * uLen, vLen})
	s.addTri(i0, i1, i2)
}

type mcmxrMatSet struct {
	paint     *mcmxrSubmesh
	stripe    *mcmxrSubmesh
	steel     *mcmxrSubmesh
	rubber    *mcmxrSubmesh
	glass     *mcmxrSubmesh
	concrete  *mcmxrSubmesh
	chrome    *mcmxrSubmesh
	headlight *mcmxrSubmesh
	taillight *mcmxrSubmesh
	beacon    *mcmxrSubmesh
}

func mcmxrNewMatSet() *mcmxrMatSet {
	return &mcmxrMatSet{
		paint:     &mcmxrSubmesh{},
		stripe:    &mcmxrSubmesh{},
		steel:     &mcmxrSubmesh{},
		rubber:    &mcmxrSubmesh{},
		glass:     &mcmxrSubmesh{},
		concrete:  &mcmxrSubmesh{},
		chrome:    &mcmxrSubmesh{},
		headlight: &mcmxrSubmesh{},
		taillight: &mcmxrSubmesh{},
		beacon:    &mcmxrSubmesh{},
	}
}

func (m *mcmxrMatSet) all() []*mcmxrSubmesh {
	return []*mcmxrSubmesh{
		m.paint, m.stripe, m.steel, m.rubber, m.glass,
		m.concrete, m.chrome, m.headlight, m.taillight, m.beacon,
	}
}

// --- Build & GLB Export ---

func mcmxrBuild(opts mcmxrOptions) (*scenemodel.Built, mcmxrReport, error) {
	defW, defD, defH := mcmxrStyleDefaults(opts.Style)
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

	rng := mcmxrNewRNG(opts.Seed)
	mats := mcmxrNewMatSet()
	spinRad := mcmxrDegToRad(opts.Spin)
	chuteRad := mcmxrDegToRad(opts.Chute)

	switch opts.Style {
	case "portable":
		mcmxrBuildPortable(mats, w, d, h, spinRad, chuteRad, rng)
	case "trailer":
		mcmxrBuildTrailer(mats, w, d, h, spinRad, chuteRad, rng)
	default:
		mcmxrBuildTruck(mats, w, d, h, spinRad, chuteRad, rng)
	}

	// Ground to Y=0 and center horizontally on X and Z.
	mcmxrGroundAndCenter(mats)

	pal := mcmxrMakePalette(opts.Style, rng)
	emHead := math3d.Vec3{}
	emTail := math3d.Vec3{}
	emBeacon := math3d.Vec3{}
	if opts.Lit {
		emHead = math3d.Vec3{
			X: float32(pal.headlight[0] * 2.4),
			Y: float32(pal.headlight[1] * 2.2),
			Z: float32(pal.headlight[2] * 1.8),
		}
		emTail = math3d.Vec3{
			X: float32(pal.taillight[0] * 2.2),
			Y: float32(pal.taillight[1] * 0.4),
			Z: float32(pal.taillight[2] * 0.3),
		}
		emBeacon = math3d.Vec3{
			X: float32(pal.beacon[0] * 2.6),
			Y: float32(pal.beacon[1] * 1.9),
			Z: float32(pal.beacon[2] * 0.4),
		}
	}

	type mcmxrMatDef struct {
		sub *mcmxrSubmesh
		mat scenemodel.Material
	}
	matDefs := []mcmxrMatDef{
		{
			sub: mats.paint,
			mat: scenemodel.Material{
				Name:        "cementmixer_paint",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.paint[0]), Y: float32(pal.paint[1]), Z: float32(pal.paint[2]), W: 1.0},
				Roughness:   0.36,
				Metallic:    0.18,
			},
		},
		{
			sub: mats.stripe,
			mat: scenemodel.Material{
				Name:      "cementmixer_stripe",
				BaseColor: math3d.Vec4{X: float32(pal.stripe[0]), Y: float32(pal.stripe[1]), Z: float32(pal.stripe[2]), W: 1.0},
				Roughness: 0.38,
				Metallic:  0.14,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:        "cementmixer_steel",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.steel[0]), Y: float32(pal.steel[1]), Z: float32(pal.steel[2]), W: 1.0},
				Roughness:   0.48,
				Metallic:    0.82,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "cementmixer_rubber",
				BaseColor: math3d.Vec4{X: float32(pal.rubber[0]), Y: float32(pal.rubber[1]), Z: float32(pal.rubber[2]), W: 1.0},
				Roughness: 0.88,
				Metallic:  0.03,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "cementmixer_glass",
				BaseColor: math3d.Vec4{X: float32(pal.glass[0]), Y: float32(pal.glass[1]), Z: float32(pal.glass[2]), W: 1.0},
				Roughness: 0.12,
				Metallic:  0.25,
			},
		},
		{
			sub: mats.concrete,
			mat: scenemodel.Material{
				Name:        "cementmixer_concrete",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.concrete[0]), Y: float32(pal.concrete[1]), Z: float32(pal.concrete[2]), W: 1.0},
				Roughness:   0.92,
				Metallic:    0.02,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "cementmixer_chrome",
				BaseColor: math3d.Vec4{X: float32(pal.chrome[0]), Y: float32(pal.chrome[1]), Z: float32(pal.chrome[2]), W: 1.0},
				Roughness: 0.18,
				Metallic:  0.94,
			},
		},
		{
			sub: mats.headlight,
			mat: scenemodel.Material{
				Name:      "cementmixer_headlight",
				BaseColor: math3d.Vec4{X: float32(pal.headlight[0]), Y: float32(pal.headlight[1]), Z: float32(pal.headlight[2]), W: 1.0},
				Emissive:  emHead,
				Roughness: 0.14,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.taillight,
			mat: scenemodel.Material{
				Name:      "cementmixer_taillight",
				BaseColor: math3d.Vec4{X: float32(pal.taillight[0]), Y: float32(pal.taillight[1]), Z: float32(pal.taillight[2]), W: 1.0},
				Emissive:  emTail,
				Roughness: 0.20,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.beacon,
			mat: scenemodel.Material{
				Name:      "cementmixer_beacon",
				BaseColor: math3d.Vec4{X: float32(pal.beacon[0]), Y: float32(pal.beacon[1]), Z: float32(pal.beacon[2]), W: 1.0},
				Emissive:  emBeacon,
				Roughness: 0.18,
				Metallic:  0.06,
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cementmixer")
	if err := root.AddChild(node); err != nil {
		return nil, mcmxrReport{}, fmt.Errorf("gen mesh cementmixer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cementmixer": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cementmixer",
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

	rep := mcmxrReport{
		Style:       opts.Style,
		Width:       mcmxrCleanZero(bMax[0] - bMin[0]),
		Depth:       mcmxrCleanZero(bMax[2] - bMin[2]),
		Height:      mcmxrCleanZero(bMax[1] - bMin[1]),
		Spin:        opts.Spin,
		Chute:       opts.Chute,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mcmxrCleanVec3(bMin),
		BoundsMax:   mcmxrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcmxrWriteGLB(outPath string, opts mcmxrOptions) (mcmxrReport, error) {
	built, rep, err := mcmxrBuild(opts)
	if err != nil {
		return mcmxrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcmxrReport{}, fmt.Errorf("gen mesh cementmixer: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcmxrReport{}, fmt.Errorf("gen mesh cementmixer: mkdir: %w", err)
	}
	if err := mcmxrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcmxrReport{}, fmt.Errorf("gen mesh cementmixer: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mcmxrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcementmixer-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func mcmxrGroundAndCenter(mats *mcmxrMatSet) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	any := false
	for _, s := range mats.all() {
		for _, v := range s.positions {
			any = true
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if !any {
		return
	}
	cx := float32((minX + maxX) * 0.5)
	cy := float32(minY)
	cz := float32((minZ + maxZ) * 0.5)
	for _, s := range mats.all() {
		for i := range s.positions {
			s.positions[i].X -= cx
			s.positions[i].Y -= cy
			s.positions[i].Z -= cz
		}
	}
}

// --- Style 1: 3-Axle Commercial Concrete Mixer Truck ---

func mcmxrBuildTruck(mats *mcmxrMatSet, w, d, h, spinRad, chuteRad float64, rng *mcmxrRNG) {
	// Derive clean proportions grounded around wheel radius.
	wheelR := math.Min(h*0.145, d*0.068)
	if wheelR < 0.25 {
		wheelR = 0.25
	}
	wheelW := math.Min(w*0.13, wheelR*0.62)
	chassisY := wheelR * 1.48
	railH := wheelR * 0.42
	railW := w * 0.055
	railSpanX := w * 0.34

	// Longitudinal Z layout (+Z is front, -Z is rear).
	frontZ := d * 0.5
	rearZ := -d * 0.5
	chassisFrontZ := frontZ - d*0.02
	chassisRearZ := rearZ + d*0.08
	chassisLen := chassisFrontZ - chassisRearZ
	chassisMidZ := 0.5 * (chassisFrontZ + chassisRearZ)

	// 1. Twin steel I-beam chassis rails and crossmembers.
	for _, side := range []float64{-1, 1} {
		rx := side * railSpanX
		mcmxrAddBox(mats.steel, [3]float64{rx, chassisY, chassisMidZ}, [3]float64{railW, railH, chassisLen})
		// Upper & lower flange lips.
		mcmxrAddBox(mats.steel, [3]float64{rx, chassisY + railH*0.5, chassisMidZ}, [3]float64{railW * 1.6, railH * 0.16, chassisLen})
		mcmxrAddBox(mats.steel, [3]float64{rx, chassisY - railH*0.5, chassisMidZ}, [3]float64{railW * 1.6, railH * 0.16, chassisLen})
	}
	for i := 0; i <= 5; i++ {
		cz := chassisRearZ + float64(i)*chassisLen/5.0
		mcmxrAddBox(mats.steel, [3]float64{0, chassisY, cz}, [3]float64{railSpanX * 2.0, railH * 0.72, railW * 1.2})
	}

	// 2. Three axles (1 front steer, 2 rear tandem drive) + 10 tires.
	frontAxleZ := frontZ - d*0.165
	rearAxle1Z := rearZ + d*0.305
	rearAxle2Z := rearZ + d*0.155
	outerTrackX := w*0.5 - wheelW*0.52

	// Front steer axle (single wheels).
	mcmxrAddCylinder(mats.steel, [3]float64{-outerTrackX, wheelR, frontAxleZ}, [3]float64{outerTrackX, wheelR, frontAxleZ}, wheelR*0.14, wheelR*0.14, 10, true, true)
	for _, side := range []float64{-1, 1} {
		mcmxrAddWheel(mats.rubber, mats.chrome, [3]float64{side * outerTrackX, wheelR, frontAxleZ}, [3]float64{side, 0, 0}, wheelR, wheelW, 20)
	}

	// Rear tandem drive axles (dual tires per side).
	for _, az := range []float64{rearAxle1Z, rearAxle2Z} {
		mcmxrAddCylinder(mats.steel, [3]float64{-outerTrackX, wheelR, az}, [3]float64{outerTrackX, wheelR, az}, wheelR*0.16, wheelR*0.16, 10, true, true)
		// Differential pumpkin.
		mcmxrAddBox(mats.steel, [3]float64{0, wheelR, az}, [3]float64{wheelR * 0.72, wheelR * 0.68, wheelR * 0.72})
		for _, side := range []float64{-1, 1} {
			// Outer tire
			mcmxrAddWheel(mats.rubber, mats.chrome, [3]float64{side * outerTrackX, wheelR, az}, [3]float64{side, 0, 0}, wheelR, wheelW*0.92, 20)
			// Inner dual tire
			innerX := side * (outerTrackX - wheelW*1.04)
			mcmxrAddWheel(mats.rubber, mats.chrome, [3]float64{innerX, wheelR, az}, [3]float64{side, 0, 0}, wheelR, wheelW*0.92, 20)
		}
	}

	// Tandem rear fenders & mudflaps.
	fenderTopY := wheelR*2.0 + railH*0.35
	fenderZMid := 0.5 * (rearAxle1Z + rearAxle2Z)
	fenderLen := (rearAxle1Z - rearAxle2Z) + wheelR*2.25
	for _, side := range []float64{-1, 1} {
		fx := side * (outerTrackX - wheelW*0.42)
		mcmxrAddBox(mats.steel, [3]float64{fx, fenderTopY, fenderZMid}, [3]float64{wheelW * 2.15, railH * 0.22, fenderLen})
		// Mudflaps behind rear tandem.
		mcmxrAddBox(mats.rubber, [3]float64{fx, wheelR * 0.85, rearAxle2Z - wheelR*1.12}, [3]float64{wheelW * 2.0, wheelR * 1.15, wheelR * 0.08})
	}

	// 3. Heavy front bumper, grille, headlights, and rear bumper/taillights.
	bumperY := chassisY - railH*0.18
	bumperH := railH * 1.35
	mcmxrAddBox(mats.steel, [3]float64{0, bumperY, frontZ - d*0.012}, [3]float64{w * 0.96, bumperH, d * 0.032})
	// Bumper rubber rub-strips & tow hooks.
	for _, side := range []float64{-1, 1} {
		mcmxrAddBox(mats.rubber, [3]float64{side * w * 0.42, bumperY, frontZ + d*0.005}, [3]float64{w * 0.12, bumperH * 0.65, d * 0.014})
		mcmxrAddBox(mats.chrome, [3]float64{side * w * 0.22, bumperY - bumperH*0.15, frontZ + d*0.008}, [3]float64{w * 0.04, bumperH * 0.28, d * 0.024})
		// Headlights
		mcmxrAddBox(mats.headlight, [3]float64{side * w * 0.34, bumperY + bumperH*0.10, frontZ + d*0.006}, [3]float64{w * 0.11, bumperH * 0.44, d * 0.012})
	}

	// Rear bumper & taillights.
	rearBumperZ := chassisRearZ - d*0.01
	mcmxrAddBox(mats.steel, [3]float64{0, chassisY - railH*0.25, rearBumperZ}, [3]float64{w * 0.88, railH * 0.95, d * 0.025})
	for _, side := range []float64{-1, 1} {
		mcmxrAddBox(mats.taillight, [3]float64{side * w * 0.34, chassisY - railH*0.20, rearBumperZ - d*0.015}, [3]float64{w * 0.12, railH * 0.42, d * 0.012})
	}

	// 4. Commercial Cab (Forward).
	cabRearZ := frontZ - d*0.295
	cabFrontZ := frontZ - d*0.115
	cabLen := cabFrontZ - cabRearZ
	cabMidZ := 0.5 * (cabFrontZ + cabRearZ)
	cabW := w * 0.88
	cabBaseY := chassisY + railH*0.5
	cabH := math.Max(h*0.44, wheelR*2.4)
	cabTopY := cabBaseY + cabH

	// Main cab cabin box.
	mcmxrAddBox(mats.paint, [3]float64{0, cabBaseY + cabH*0.5, cabMidZ}, [3]float64{cabW, cabH, cabLen})
	// Accent stripe along cab sides.
	mcmxrAddBox(mats.stripe, [3]float64{0, cabBaseY + cabH*0.26, cabMidZ}, [3]float64{cabW + 0.018, cabH * 0.11, cabLen + 0.012})

	// Hood / engine nose ahead of cab.
	hoodFrontZ := frontZ - d*0.025
	hoodLen := hoodFrontZ - cabFrontZ
	hoodMidZ := 0.5 * (hoodFrontZ + cabFrontZ)
	hoodH := cabH * 0.52
	hoodW := cabW * 0.78
	mcmxrAddBox(mats.paint, [3]float64{0, cabBaseY + hoodH*0.5, hoodMidZ}, [3]float64{hoodW, hoodH, hoodLen})
	// Front wheel fenders flanking hood.
	for _, side := range []float64{-1, 1} {
		fx := side * (cabW*0.5 - w*0.065)
		mcmxrAddBox(mats.paint, [3]float64{fx, cabBaseY + hoodH*0.32, frontAxleZ}, [3]float64{w * 0.15, hoodH * 0.34, wheelR * 2.1})
		// Entry steps below cab doors.
		mcmxrAddBox(mats.steel, [3]float64{side * (cabW*0.5 + 0.03), chassisY - railH*0.35, cabMidZ - cabLen*0.08}, [3]float64{0.12, railH * 0.22, cabLen * 0.45})
	}

	// Radiator grille with chrome surround & horizontal slats.
	grilleZ := hoodFrontZ + 0.012
	mcmxrAddBox(mats.chrome, [3]float64{0, cabBaseY + hoodH*0.48, grilleZ}, [3]float64{hoodW * 0.74, hoodH * 0.72, 0.024})
	mcmxrAddBox(mats.steel, [3]float64{0, cabBaseY + hoodH*0.48, grilleZ + 0.008}, [3]float64{hoodW * 0.66, hoodH * 0.62, 0.016})
	for i := 0; i < 4; i++ {
		sy := cabBaseY + hoodH*(0.24+0.16*float64(i))
		mcmxrAddBox(mats.chrome, [3]float64{0, sy, grilleZ + 0.016}, [3]float64{hoodW * 0.64, hoodH * 0.04, 0.014})
	}

	// Windshield & side door windows (tinted glass).
	winY := cabBaseY + cabH*0.72
	winH := cabH * 0.38
	mcmxrAddBox(mats.glass, [3]float64{0, winY, cabFrontZ + 0.012}, [3]float64{cabW * 0.86, winH, 0.026})
	// Center windshield divider mullion.
	mcmxrAddBox(mats.steel, [3]float64{0, winY, cabFrontZ + 0.022}, [3]float64{cabW * 0.035, winH * 1.02, 0.016})
	// Side windows & side mirrors.
	for _, side := range []float64{-1, 1} {
		mcmxrAddBox(mats.glass, [3]float64{side * (cabW*0.5 + 0.01), winY, cabMidZ + cabLen*0.05}, [3]float64{0.024, winH * 0.92, cabLen * 0.62})
		// Chrome mirror brackets & housing.
		mx := side * (cabW*0.5 + w*0.07)
		mcmxrAddCylinder(mats.chrome, [3]float64{side * cabW * 0.5, winY + winH*0.35, cabFrontZ - cabLen*0.18}, [3]float64{mx, winY + winH*0.35, cabFrontZ - cabLen*0.18}, 0.016, 0.016, 8, true, true)
		mcmxrAddCylinder(mats.chrome, [3]float64{side * cabW * 0.5, winY - winH*0.35, cabFrontZ - cabLen*0.18}, [3]float64{mx, winY - winH*0.35, cabFrontZ - cabLen*0.18}, 0.016, 0.016, 8, true, true)
		mcmxrAddBox(mats.steel, [3]float64{mx, winY, cabFrontZ - cabLen*0.18}, [3]float64{0.045, winH * 0.72, 0.14})
	}

	// Cab roof sun visor, air horns, and amber strobe beacon.
	mcmxrAddOrientedBox(mats.stripe, [3]float64{0, cabTopY - 0.06, cabFrontZ + 0.12}, [3]float64{cabW * 0.94, 0.05, 0.24}, mcmxrDegToRad(18), 0, 0)
	for _, side := range []float64{-1, 1} {
		mcmxrAddCylinder(mats.chrome, [3]float64{side * cabW * 0.26, cabTopY + 0.06, cabMidZ - 0.05}, [3]float64{side * cabW * 0.26, cabTopY + 0.06, cabFrontZ - 0.02}, 0.025, 0.055, 10, true, true)
	}
	// Amber roof strobe beacon (pedestal + dome).
	beaconY := cabTopY + 0.04
	mcmxrAddCylinder(mats.steel, [3]float64{0, cabTopY, cabMidZ + cabLen*0.12}, [3]float64{0, beaconY, cabMidZ + cabLen*0.12}, 0.10, 0.09, 14, true, true)
	mcmxrAddCylinder(mats.beacon, [3]float64{0, beaconY, cabMidZ + cabLen*0.12}, [3]float64{0, beaconY + 0.16, cabMidZ + cabLen*0.12}, 0.085, 0.065, 14, true, true)

	// Vertical chrome exhaust stack behind cab right side.
	exX := cabW*0.5 + 0.09
	exZ := cabRearZ - 0.12
	exTopY := cabTopY + h*0.12
	mcmxrAddCylinder(mats.chrome, [3]float64{exX, chassisY, exZ}, [3]float64{exX, exTopY, exZ}, 0.065, 0.065, 12, true, true)
	// Heat shield shroud.
	mcmxrAddCylinder(mats.steel, [3]float64{exX, chassisY + railH*1.2, exZ}, [3]float64{exX, cabTopY - 0.15, exZ}, 0.095, 0.095, 12, true, true)
	// Angled exhaust tip.
	mcmxrAddCylinder(mats.chrome, [3]float64{exX, exTopY, exZ}, [3]float64{exX + 0.08, exTopY + 0.14, exZ - 0.08}, 0.065, 0.062, 12, true, true)

	// Side-mounted cylindrical chrome fuel tank (left) and tool/hydraulic tank (right).
	tankZ := cabRearZ - d*0.10
	tankLen := d * 0.14
	mcmxrAddCylinder(mats.chrome, [3]float64{-railSpanX - 0.24, chassisY - 0.05, tankZ - tankLen*0.5}, [3]float64{-railSpanX - 0.24, chassisY - 0.05, tankZ + tankLen*0.5}, wheelR*0.42, wheelR*0.42, 16, true, true)
	mcmxrAddBox(mats.steel, [3]float64{railSpanX + 0.22, chassisY - 0.04, tankZ}, [3]float64{0.36, wheelR * 0.72, tankLen * 0.85})

	// 5. Front Drum Pedestal & Elevated Pressurized Water Tank.
	frontPedZ := cabRearZ - d*0.085
	frontPedTopY := cabBaseY + cabH*0.56
	for _, side := range []float64{-1, 1} {
		mcmxrAddCylinder(mats.steel, [3]float64{side * railSpanX, chassisY + railH*0.4, frontPedZ + 0.22}, [3]float64{side * railSpanX * 0.58, frontPedTopY, frontPedZ}, 0.075, 0.07, 10, true, true)
		mcmxrAddCylinder(mats.steel, [3]float64{side * railSpanX, chassisY + railH*0.4, frontPedZ - 0.28}, [3]float64{side * railSpanX * 0.58, frontPedTopY, frontPedZ}, 0.075, 0.07, 10, true, true)
	}
	// Hydraulic gearbox drive housing at front of drum.
	mcmxrAddBox(mats.steel, [3]float64{0, frontPedTopY, frontPedZ}, [3]float64{railSpanX * 1.4, 0.46, 0.44})

	// Pressurized cylindrical water tank mounted crosswise above front pedestal.
	waterY := cabTopY + h*0.02
	waterR := math.Min(h*0.075, 0.28)
	waterSpan := cabW * 0.78
	mcmxrAddCylinder(mats.chrome, [3]float64{-waterSpan * 0.5, waterY, frontPedZ + 0.06}, [3]float64{waterSpan * 0.5, waterY, frontPedZ + 0.06}, waterR, waterR, 16, true, true)
	// Tank saddle supports.
	for _, side := range []float64{-1, 1} {
		mcmxrAddBox(mats.steel, [3]float64{side * waterSpan * 0.30, 0.5 * (frontPedTopY + waterY), frontPedZ + 0.06}, [3]float64{0.08, waterY - frontPedTopY, 0.16})
	}

	// 6. Tilted Biconical Rotating Mixing Drum (Center to Rear).
	drumFront := [3]float64{0, frontPedTopY + 0.08, frontPedZ - 0.20}
	drumLen := (frontPedZ - 0.20) - (rearZ + d*0.145)
	if drumLen < 1.5 {
		drumLen = 1.5
	}
	drumPitch := mcmxrDegToRad(14.5)
	drumAxis := mcmxrNorm3([3]float64{0, math.Sin(drumPitch), -math.Cos(drumPitch)}) // points from front nose to rear mouth
	drumMaxR := math.Min(w*0.44, h*0.30)

	// Biconical profile: (axial distance along drumAxis, radius).
	drumProfile := [][2]float64{
		{0.00 * drumLen, drumMaxR * 0.32},
		{0.08 * drumLen, drumMaxR * 0.56},
		{0.26 * drumLen, drumMaxR * 0.94},
		{0.42 * drumLen, drumMaxR * 1.00},
		{0.56 * drumLen, drumMaxR * 0.96},
		{0.78 * drumLen, drumMaxR * 0.72},
		{0.93 * drumLen, drumMaxR * 0.48},
		{1.00 * drumLen, drumMaxR * 0.51}, // rolled lip
	}
	// Outer painted drum shell (rotated by spinRad).
	mcmxrAddLathe(mats.paint, drumFront, drumAxis, [3]float64{1, 0, 0}, drumProfile, 28, spinRad, true, false)

	// Recessed inner drum mouth & wet gray concrete charge inside.
	mouthCenter := mcmxrAdd3(drumFront, mcmxrScale3(drumAxis, drumLen))
	innerProfile := [][2]float64{
		{1.00 * drumLen, drumMaxR * 0.46},
		{0.82 * drumLen, drumMaxR * 0.44},
		{0.68 * drumLen, drumMaxR * 0.18},
		{0.68 * drumLen, 0.001},
	}
	mcmxrAddLathe(mats.concrete, drumFront, drumAxis, [3]float64{1, 0, 0}, innerProfile, 20, spinRad, false, false)

	// Interior steel mixing fins visible inside mouth (rotate with spinRad).
	uDrum, vDrum := mcmxrOrthoBasis(drumAxis, [3]float64{1, 0, 0})
	for k := 0; k < 2; k++ {
		ang := spinRad + float64(k)*math.Pi
		dir := mcmxrAdd3(mcmxrScale3(uDrum, math.Cos(ang)), mcmxrScale3(vDrum, math.Sin(ang)))
		pIn := mcmxrAdd3(drumFront, mcmxrAdd3(mcmxrScale3(drumAxis, drumLen*0.78), mcmxrScale3(dir, drumMaxR*0.26)))
		pOut := mcmxrAdd3(drumFront, mcmxrAdd3(mcmxrScale3(drumAxis, drumLen*0.97), mcmxrScale3(dir, drumMaxR*0.43)))
		mcmxrAddCylinder(mats.steel, pIn, pOut, 0.04, 0.035, 6, true, true)
	}

	// Raised double-helix painted stripe ribs wrapping around the biconical drum (rotate with spinRad).
	ribW := drumLen * 0.042
	ribH := drumMaxR * 0.045
	mcmxrAddHelixRib(mats.stripe, drumFront, drumAxis, [3]float64{1, 0, 0}, drumProfile, 1.85, ribW, ribH, spinRad, 56)
	mcmxrAddHelixRib(mats.stripe, drumFront, drumAxis, [3]float64{1, 0, 0}, drumProfile, 1.85, ribW, ribH, spinRad+math.Pi, 56)

	// Heavy steel roller track ring around rear taper of drum.
	trackDist := drumLen * 0.80
	trackR := mcmxrSampleProfile(drumProfile, trackDist) + 0.04
	trackCenter := mcmxrAdd3(drumFront, mcmxrScale3(drumAxis, trackDist))
	mcmxrAddTorus(mats.steel, trackCenter, drumAxis, trackR, 0.055, 28, 10)

	// 7. Rear Roller Pedestal, Charge Hopper & Access Ladder.
	rearPedZ := trackCenter[2]
	rollerY := trackCenter[1] - trackR*0.86
	for _, side := range []float64{-1, 1} {
		// Twin drum support rollers.
		rc := [3]float64{side * trackR * 0.56, rollerY, rearPedZ}
		mcmxrAddCylinder(mats.steel,
			mcmxrSub3(rc, mcmxrScale3(drumAxis, 0.14)),
			mcmxrAdd3(rc, mcmxrScale3(drumAxis, 0.14)),
			0.14, 0.14, 14, true, true)
		// Rear A-frame steel legs from chassis to roller cradle.
		mcmxrAddCylinder(mats.steel, [3]float64{side * railSpanX, chassisY + railH*0.4, rearPedZ + 0.45}, rc, 0.07, 0.065, 10, true, true)
		mcmxrAddCylinder(mats.steel, [3]float64{side * railSpanX, chassisY + railH*0.4, rearPedZ - 0.35}, rc, 0.07, 0.065, 10, true, true)
	}
	// Crossbeam under rollers.
	mcmxrAddBox(mats.steel, [3]float64{0, rollerY - 0.10, rearPedZ}, [3]float64{trackR * 1.4, 0.16, 0.24})

	// Upper charge hopper funnel above rear drum mouth.
	hopperBase := [3]float64{0, mouthCenter[1] + drumMaxR*0.26, mouthCenter[2] - 0.24}
	hopperTop := [3]float64{0, hopperBase[1] + h*0.18, hopperBase[2] - 0.06}
	mcmxrAddCylinder(mats.steel, hopperBase, hopperTop, 0.22, 0.46, 12, true, false)
	// Wet concrete inside hopper.
	mcmxrAddCylinder(mats.concrete, mcmxrAdd3(hopperBase, [3]float64{0, 0.06, 0}), mcmxrAdd3(hopperTop, [3]float64{0, -0.05, 0}), 0.18, 0.38, 12, false, true)
	// Hopper support struts down to rear pedestal.
	for _, side := range []float64{-1, 1} {
		mcmxrAddCylinder(mats.steel, [3]float64{side * railSpanX * 0.85, rollerY, rearPedZ - 0.25}, [3]float64{side * 0.36, hopperTop[1] - 0.12, hopperTop[2]}, 0.045, 0.045, 8, true, true)
	}

	// Rear vertical access ladder & small catwalk platform (right rear).
	ladX := railSpanX * 0.92
	ladZ := mouthCenter[2] - 0.44
	ladBotY := chassisY - railH*0.3
	ladTopY := hopperTop[1] - 0.08
	ladW := 0.36
	for _, ox := range []float64{-ladW * 0.5, ladW * 0.5} {
		mcmxrAddCylinder(mats.steel, [3]float64{ladX + ox, ladBotY, ladZ}, [3]float64{ladX + ox, ladTopY, ladZ}, 0.022, 0.022, 8, true, true)
	}
	numRungs := 7
	for i := 0; i < numRungs; i++ {
		ry := ladBotY + 0.18 + float64(i)*(ladTopY-ladBotY-0.28)/float64(numRungs-1)
		mcmxrAddCylinder(mats.steel, [3]float64{ladX - ladW*0.5, ry, ladZ}, [3]float64{ladX + ladW*0.5, ry, ladZ}, 0.016, 0.016, 6, true, true)
	}
	// Top catwalk platform.
	mcmxrAddBox(mats.steel, [3]float64{ladX - 0.06, ladTopY - 0.28, ladZ + 0.18}, [3]float64{0.56, 0.045, 0.42})

	// 8. Hinged Fold-Out Discharge Chute (swings horizontally by chuteRad).
	chutePivot := [3]float64{0, mouthCenter[1] - drumMaxR*0.42, mouthCenter[2] - 0.16}
	// Swivel ring collar under drum mouth.
	mcmxrAddCylinder(mats.steel, [3]float64{0, chutePivot[1] - 0.12, chutePivot[2]}, [3]float64{0, chutePivot[1] + 0.16, chutePivot[2]}, 0.18, 0.22, 12, true, true)
	// Main discharge chute trough + fold-out extension.
	chuteLen := d * 0.20
	chuteW := math.Min(w*0.20, 0.48)
	chuteSlope := mcmxrDegToRad(24.0)
	mcmxrAddTrough(mats.steel, mats.concrete, chutePivot, chuteLen, chuteW, 0.18, chuteSlope, chuteRad, true)
	// Hydraulic chute lift cylinder.
	hydBase := [3]float64{0, chassisY + railH*0.4, chassisRearZ}
	hydDir := [3]float64{math.Sin(chuteRad), -math.Sin(chuteSlope), -math.Cos(chuteRad) * math.Cos(chuteSlope)}
	hydTip := mcmxrAdd3(chutePivot, mcmxrScale3(hydDir, chuteLen*0.42))
	mcmxrAddCylinder(mats.chrome, hydBase, hydTip, 0.032, 0.026, 8, true, true)

	// Spare fold-out chute extension stowed on left fender.
	_ = rng
	mcmxrAddBox(mats.steel, [3]float64{-outerTrackX + 0.08, fenderTopY + 0.12, fenderZMid}, [3]float64{0.22, 0.14, fenderLen * 0.72})
}

// --- Style 2: Portable Construction-Site 2-Wheel Drum Mixer ---

func mcmxrBuildPortable(mats *mcmxrMatSet, w, d, h, spinRad, chuteRad float64, rng *mcmxrRNG) {
	_ = rng
	wheelR := math.Min(h*0.15, d*0.14)
	if wheelR < 0.10 {
		wheelR = 0.10
	}
	wheelW := math.Min(w*0.11, wheelR*0.52)
	tubeR := math.Min(w, h) * 0.024
	if tubeR < 0.014 {
		tubeR = 0.014
	}

	axleZ := -d * 0.24
	frontLegZ := d * 0.30
	frameY := wheelR * 1.45
	frameHalfW := w * 0.36
	trackX := w*0.5 - wheelW*0.55

	// 1. Two pneumatic rubber wheels & rear axle.
	mcmxrAddCylinder(mats.steel, [3]float64{-trackX, wheelR, axleZ}, [3]float64{trackX, wheelR, axleZ}, tubeR*0.95, tubeR*0.95, 10, true, true)
	for _, side := range []float64{-1, 1} {
		mcmxrAddWheel(mats.rubber, mats.chrome, [3]float64{side * trackX, wheelR, axleZ}, [3]float64{side, 0, 0}, wheelR, wheelW, 18)
		// Rear uprights from axle to main frame rail.
		mcmxrAddCylinder(mats.steel, [3]float64{side * frameHalfW, wheelR, axleZ}, [3]float64{side * frameHalfW, frameY, axleZ}, tubeR, tubeR, 10, true, true)
	}

	// 2. Tubular steel chassis frame, front stabilizer leg & twin pull handles.
	// Side rails.
	for _, side := range []float64{-1, 1} {
		mcmxrAddCylinder(mats.steel, [3]float64{side * frameHalfW, frameY, axleZ - d*0.06}, [3]float64{side * frameHalfW, frameY, frontLegZ + d*0.18}, tubeR, tubeR, 10, true, true)
		// Rubber handle grips extending forward (+Z).
		mcmxrAddCylinder(mats.rubber, [3]float64{side * frameHalfW, frameY, frontLegZ + d*0.10}, [3]float64{side * frameHalfW, frameY, frontLegZ + d*0.24}, tubeR*1.35, tubeR*1.35, 10, true, true)
	}
	// Crossbars.
	mcmxrAddCylinder(mats.steel, [3]float64{-frameHalfW, frameY, axleZ}, [3]float64{frameHalfW, frameY, axleZ}, tubeR, tubeR, 10, true, true)
	mcmxrAddCylinder(mats.steel, [3]float64{-frameHalfW, frameY, frontLegZ}, [3]float64{frameHalfW, frameY, frontLegZ}, tubeR, tubeR, 10, true, true)

	// Front stabilizer leg resting at Y=0 with rubber foot pad.
	mcmxrAddCylinder(mats.steel, [3]float64{0, 0.03, frontLegZ}, [3]float64{0, frameY, frontLegZ}, tubeR*1.2, tubeR*1.2, 10, true, true)
	mcmxrAddBox(mats.rubber, [3]float64{0, 0.018, frontLegZ}, [3]float64{w * 0.24, 0.036, 0.12})
	// Diagonal front brace.
	mcmxrAddCylinder(mats.steel, [3]float64{0, frameY * 0.45, frontLegZ}, [3]float64{0, frameY, axleZ + d*0.20}, tubeR*0.85, tubeR*0.85, 8, true, true)

	// 3. Electric/Gas Motor Housing, Control Box & Work Lights.
	motorZ := frontLegZ - d*0.14
	motorW := frameHalfW * 1.45
	motorH := h * 0.22
	motorD := d * 0.24
	motorY := frameY + motorH*0.5 + tubeR
	mcmxrAddBox(mats.paint, [3]float64{0, motorY, motorZ}, [3]float64{motorW, motorH, motorD})
	// Cooling louver panel & chrome exhaust cap.
	mcmxrAddBox(mats.steel, [3]float64{0, motorY, motorZ + motorD*0.51}, [3]float64{motorW * 0.72, motorH * 0.56, 0.018})
	mcmxrAddCylinder(mats.chrome, [3]float64{motorW * 0.28, motorY + motorH*0.5, motorZ}, [3]float64{motorW * 0.28, motorY + motorH*0.5 + 0.09, motorZ}, 0.035, 0.032, 10, true, true)
	// Control switch glass gauge, amber power beacon, LED work light & rear reflector.
	mcmxrAddBox(mats.glass, [3]float64{-motorW * 0.24, motorY + motorH*0.12, motorZ + motorD*0.52}, [3]float64{motorW * 0.20, motorH * 0.24, 0.012})
	mcmxrAddCylinder(mats.beacon, [3]float64{-motorW * 0.24, motorY + motorH*0.5, motorZ}, [3]float64{-motorW * 0.24, motorY + motorH*0.5 + 0.08, motorZ}, 0.038, 0.030, 12, true, true)
	mcmxrAddBox(mats.headlight, [3]float64{0, motorY + motorH*0.32, motorZ + motorD*0.52}, [3]float64{motorW * 0.22, motorH * 0.16, 0.014})
	mcmxrAddBox(mats.taillight, [3]float64{0, frameY, axleZ - d*0.07}, [3]float64{frameHalfW * 0.45, tubeR * 1.4, 0.025})

	// 4. U-Shaped Trunnion Yoke Cradle & Spoked Tilting Handwheel.
	pivotY := frameY + h*0.34
	pivotZ := axleZ + d*0.14
	yokeHalfW := w * 0.41
	// Vertical pedestal posts supporting the yoke pivots.
	for _, side := range []float64{-1, 1} {
		mcmxrAddCylinder(mats.steel, [3]float64{side * frameHalfW, frameY, pivotZ}, [3]float64{side * yokeHalfW, pivotY, pivotZ}, tubeR*1.15, tubeR*1.15, 10, true, true)
		// Pivot bearing collars.
		mcmxrAddCylinder(mats.chrome, [3]float64{side * (yokeHalfW - 0.04), pivotY, pivotZ}, [3]float64{side * (yokeHalfW + 0.05), pivotY, pivotZ}, tubeR*1.6, tubeR*1.6, 12, true, true)
	}
	// Cradle bottom U-bar behind drum base.
	drumPitch := mcmxrDegToRad(34.0)
	drumAxis := mcmxrNorm3([3]float64{0, math.Sin(drumPitch), -math.Cos(drumPitch)})
	cradleBack := mcmxrAdd3([3]float64{0, pivotY, pivotZ}, mcmxrScale3(drumAxis, -d*0.26))
	for _, side := range []float64{-1, 1} {
		mcmxrAddCylinder(mats.steel, [3]float64{side * yokeHalfW, pivotY, pivotZ}, [3]float64{side * yokeHalfW * 0.62, cradleBack[1], cradleBack[2]}, tubeR*1.0, tubeR*1.0, 10, true, true)
	}
	mcmxrAddCylinder(mats.steel, [3]float64{-yokeHalfW * 0.62, cradleBack[1], cradleBack[2]}, [3]float64{yokeHalfW * 0.62, cradleBack[1], cradleBack[2]}, tubeR*1.05, tubeR*1.05, 10, true, true)

	// Spoked handwheel on right (+X) side for tilting the drum.
	hwX := yokeHalfW + 0.09
	hwCenter := [3]float64{hwX, pivotY, pivotZ}
	hwR := math.Min(h*0.19, d*0.18)
	mcmxrAddTorus(mats.stripe, hwCenter, [3]float64{1, 0, 0}, hwR, tubeR*0.85, 24, 10)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		tip := [3]float64{hwX, pivotY + hwR*math.Cos(ang), pivotZ + hwR*math.Sin(ang)}
		mcmxrAddCylinder(mats.steel, hwCenter, tip, tubeR*0.65, tubeR*0.65, 8, true, true)
	}

	// 5. Beveled Steel Barrel Mixing Drum (rotates with spinRad).
	drumLen := math.Min(d*0.62, h*0.68)
	drumR := math.Min(w*0.34, h*0.26)
	drumBase := mcmxrAdd3([3]float64{0, pivotY, pivotZ}, mcmxrScale3(drumAxis, -drumLen*0.38))

	portableProfile := [][2]float64{
		{0.00 * drumLen, drumR * 0.42},
		{0.10 * drumLen, drumR * 0.78},
		{0.34 * drumLen, drumR * 0.98},
		{0.48 * drumLen, drumR * 1.00},
		{0.64 * drumLen, drumR * 0.88},
		{0.92 * drumLen, drumR * 0.58},
		{1.00 * drumLen, drumR * 0.61},
	}
	mcmxrAddLathe(mats.paint, drumBase, drumAxis, [3]float64{1, 0, 0}, portableProfile, 24, spinRad, true, false)

	// Cast-iron toothed ring gear band around drum belly.
	gearCenter := mcmxrAdd3(drumBase, mcmxrScale3(drumAxis, drumLen*0.44))
	mcmxrAddTorus(mats.steel, gearCenter, drumAxis, drumR*1.02, tubeR*1.1, 24, 8)

	// Exterior helical accent stripe ribs (rotate with spinRad).
	mcmxrAddHelixRib(mats.stripe, drumBase, drumAxis, [3]float64{1, 0, 0}, portableProfile, 1.0, drumLen*0.045, drumR*0.035, spinRad, 32)

	// Wet concrete batch & interior mixing paddles inside barrel mouth.
	innerProfile := [][2]float64{
		{1.00 * drumLen, drumR * 0.55},
		{0.72 * drumLen, drumR * 0.52},
		{0.50 * drumLen, drumR * 0.20},
		{0.50 * drumLen, 0.001},
	}
	mcmxrAddLathe(mats.concrete, drumBase, drumAxis, [3]float64{1, 0, 0}, innerProfile, 18, spinRad, false, false)

	uD, vD := mcmxrOrthoBasis(drumAxis, [3]float64{1, 0, 0})
	for k := 0; k < 2; k++ {
		ang := spinRad + float64(k)*math.Pi
		dir := mcmxrAdd3(mcmxrScale3(uD, math.Cos(ang)), mcmxrScale3(vD, math.Sin(ang)))
		p1 := mcmxrAdd3(drumBase, mcmxrAdd3(mcmxrScale3(drumAxis, drumLen*0.58), mcmxrScale3(dir, drumR*0.30)))
		p2 := mcmxrAdd3(drumBase, mcmxrAdd3(mcmxrScale3(drumAxis, drumLen*0.95), mcmxrScale3(dir, drumR*0.48)))
		mcmxrAddCylinder(mats.steel, p1, p2, tubeR*0.8, tubeR*0.7, 6, true, true)
	}

	// Compact removable discharge apron chute below drum mouth (swings with chuteRad).
	mouthPos := mcmxrAdd3(drumBase, mcmxrScale3(drumAxis, drumLen))
	apronPivot := [3]float64{0, mouthPos[1] - drumR*0.56, mouthPos[2] - 0.04}
	mcmxrAddTrough(mats.steel, mats.concrete, apronPivot, d*0.24, drumR*0.82, 0.07, mcmxrDegToRad(26.0), chuteRad, true)
}

// --- Style 3: Towable Tandem-Wheel Jobsite Mortar/Cement Trailer Mixer ---

func mcmxrBuildTrailer(mats *mcmxrMatSet, w, d, h, spinRad, chuteRad float64, rng *mcmxrRNG) {
	_ = rng
	wheelR := math.Min(h*0.185, d*0.115)
	if wheelR < 0.18 {
		wheelR = 0.18
	}
	wheelW := math.Min(w*0.11, wheelR*0.55)
	frameY := wheelR * 1.38
	railH := wheelR * 0.34
	railW := w * 0.048
	frameHalfW := w * 0.34
	trackX := w*0.5 - wheelW*0.52

	// Z layout: +Z is front tow hitch, -Z is rear discharge chute.
	hitchTipZ := d * 0.50
	deckFrontZ := d * 0.18
	deckRearZ := -d * 0.36
	deckLen := deckFrontZ - deckRearZ
	deckMidZ := 0.5 * (deckFrontZ + deckRearZ)

	// 1. Rectangular steel trailer chassis + A-frame tow hitch + tongue jack.
	for _, side := range []float64{-1, 1} {
		// Main deck rails.
		mcmxrAddBox(mats.steel, [3]float64{side * frameHalfW, frameY, deckMidZ}, [3]float64{railW, railH, deckLen})
		// V-shaped A-frame tow tongue converging to hitch tip.
		mcmxrAddCylinder(mats.steel, [3]float64{side * frameHalfW, frameY, deckFrontZ}, [3]float64{0, frameY, hitchTipZ}, railH*0.36, railH*0.32, 8, true, true)
	}
	mcmxrAddBox(mats.steel, [3]float64{0, frameY, deckFrontZ}, [3]float64{frameHalfW * 2.0, railH, railW})
	mcmxrAddBox(mats.steel, [3]float64{0, frameY, deckMidZ}, [3]float64{frameHalfW * 2.0, railH * 0.85, railW})
	mcmxrAddBox(mats.steel, [3]float64{0, frameY, deckRearZ}, [3]float64{frameHalfW * 2.05, railH * 1.05, railW * 1.2})

	// Ball coupler hitch head (chrome) & safety chain ring.
	mcmxrAddBox(mats.chrome, [3]float64{0, frameY + railH*0.15, hitchTipZ + 0.06}, [3]float64{railW * 1.6, railH * 0.9, 0.18})
	mcmxrAddCylinder(mats.chrome, [3]float64{0, frameY + railH*0.55, hitchTipZ + 0.08}, [3]float64{0, frameY + railH*0.95, hitchTipZ + 0.08}, 0.035, 0.025, 10, true, true)

	// Vertical crank tongue jack resting at Y=0.
	jackZ := hitchTipZ - d*0.11
	mcmxrAddCylinder(mats.steel, [3]float64{0, 0.03, jackZ}, [3]float64{0, frameY + railH*1.5, jackZ}, 0.032, 0.032, 10, true, true)
	mcmxrAddBox(mats.rubber, [3]float64{0, 0.018, jackZ}, [3]float64{0.14, 0.036, 0.14})
	// Crank handle on top of jack.
	mcmxrAddCylinder(mats.chrome, [3]float64{0, frameY + railH*1.5, jackZ}, [3]float64{0.11, frameY + railH*1.5, jackZ}, 0.014, 0.014, 8, true, true)

	// 2. Tandem wheels (2 per side = 4 tires) & wheel fenders.
	axle1Z := deckMidZ + wheelR*1.12
	axle2Z := deckMidZ - wheelR*1.12
	for _, az := range []float64{axle1Z, axle2Z} {
		mcmxrAddCylinder(mats.steel, [3]float64{-trackX, wheelR, az}, [3]float64{trackX, wheelR, az}, wheelR*0.14, wheelR*0.14, 10, true, true)
		for _, side := range []float64{-1, 1} {
			mcmxrAddWheel(mats.rubber, mats.chrome, [3]float64{side * trackX, wheelR, az}, [3]float64{side, 0, 0}, wheelR, wheelW, 20)
		}
	}
	fenderTopY := wheelR*2.0 + railH*0.28
	fenderLen := (axle1Z - axle2Z) + wheelR*2.20
	for _, side := range []float64{-1, 1} {
		mcmxrAddBox(mats.steel, [3]float64{side * trackX, fenderTopY, deckMidZ}, [3]float64{wheelW * 1.25, railH * 0.24, fenderLen})
		// DOT rear taillights on rear bumper corners.
		mcmxrAddBox(mats.taillight, [3]float64{side * frameHalfW * 0.85, frameY, deckRearZ - railW*0.7}, [3]float64{w * 0.08, railH * 0.55, 0.025})
	}

	// 3. Sheet-Metal Engine Cowl (Front of Deck).
	cowlLen := deckLen * 0.38
	cowlZ := deckFrontZ - cowlLen*0.52
	cowlW := frameHalfW * 1.72
	cowlH := h * 0.36
	cowlY := frameY + railH*0.5 + cowlH*0.5
	mcmxrAddBox(mats.paint, [3]float64{0, cowlY, cowlZ}, [3]float64{cowlW, cowlH, cowlLen})
	// Accent stripe band around engine cowl.
	mcmxrAddBox(mats.stripe, [3]float64{0, cowlY - cowlH*0.16, cowlZ}, [3]float64{cowlW + 0.016, cowlH * 0.14, cowlLen + 0.014})
	// Side louver vents, inspection glass, chrome muffler, work light & roof strobe beacon.
	for _, side := range []float64{-1, 1} {
		mcmxrAddBox(mats.steel, [3]float64{side * (cowlW*0.5 + 0.01), cowlY + cowlH*0.06, cowlZ}, [3]float64{0.02, cowlH * 0.42, cowlLen * 0.62})
	}
	mcmxrAddBox(mats.glass, [3]float64{0, cowlY + cowlH*0.12, cowlZ + cowlLen*0.51}, [3]float64{cowlW * 0.32, cowlH * 0.26, 0.018})
	mcmxrAddBox(mats.headlight, [3]float64{cowlW * 0.30, cowlY + cowlH*0.26, cowlZ + cowlLen*0.51}, [3]float64{cowlW * 0.16, cowlH * 0.14, 0.018})
	// Vertical chrome exhaust muffler on engine cowl.
	mcmxrAddCylinder(mats.chrome, [3]float64{-cowlW * 0.28, cowlY + cowlH*0.5, cowlZ - cowlLen*0.15}, [3]float64{-cowlW * 0.28, cowlY + cowlH*0.5 + 0.26, cowlZ - cowlLen*0.15}, 0.04, 0.036, 10, true, true)
	// Amber safety strobe beacon on top of engine cowl.
	beaconBaseY := cowlY + cowlH*0.5
	mcmxrAddCylinder(mats.steel, [3]float64{cowlW * 0.20, beaconBaseY, cowlZ}, [3]float64{cowlW * 0.20, beaconBaseY + 0.04, cowlZ}, 0.065, 0.06, 12, true, true)
	mcmxrAddCylinder(mats.beacon, [3]float64{cowlW * 0.20, beaconBaseY + 0.04, cowlZ}, [3]float64{cowlW * 0.20, beaconBaseY + 0.16, cowlZ}, 0.055, 0.042, 12, true, true)

	// 4. Tilting Heavy-Duty Drum, Yoke Cradle & Discharge Lever.
	pivotZ := deckRearZ + deckLen*0.36
	pivotY := frameY + railH*0.5 + h*0.34
	yokeHalfW := frameHalfW * 1.06
	for _, side := range []float64{-1, 1} {
		mcmxrAddCylinder(mats.steel, [3]float64{side * frameHalfW, frameY + railH*0.4, pivotZ + 0.14}, [3]float64{side * yokeHalfW, pivotY, pivotZ}, 0.042, 0.038, 10, true, true)
		mcmxrAddCylinder(mats.steel, [3]float64{side * frameHalfW, frameY + railH*0.4, pivotZ - 0.14}, [3]float64{side * yokeHalfW, pivotY, pivotZ}, 0.042, 0.038, 10, true, true)
	}

	// Long steel discharge/dump lever arm on right side (+X).
	leverPivot := [3]float64{yokeHalfW + 0.06, pivotY, pivotZ}
	leverTop := [3]float64{yokeHalfW + 0.08, pivotY + h*0.26, pivotZ - 0.18}
	mcmxrAddCylinder(mats.steel, leverPivot, leverTop, 0.022, 0.020, 8, true, true)
	mcmxrAddCylinder(mats.rubber, leverTop, mcmxrAdd3(leverTop, [3]float64{0, 0.12, -0.08}), 0.030, 0.028, 8, true, true)
	// Locking quadrant sector plate.
	mcmxrAddBox(mats.steel, [3]float64{yokeHalfW + 0.04, pivotY + 0.08, pivotZ}, [3]float64{0.025, 0.24, 0.30})

	// Tilted biconical mortar/cement drum (rotates with spinRad).
	drumPitch := mcmxrDegToRad(26.0)
	drumAxis := mcmxrNorm3([3]float64{0, math.Sin(drumPitch), -math.Cos(drumPitch)})
	drumLen := math.Min(d*0.42, h*0.68)
	drumR := math.Min(w*0.32, h*0.28)
	drumBase := mcmxrAdd3([3]float64{0, pivotY, pivotZ}, mcmxrScale3(drumAxis, -drumLen*0.36))

	trailerProfile := [][2]float64{
		{0.00 * drumLen, drumR * 0.38},
		{0.10 * drumLen, drumR * 0.72},
		{0.36 * drumLen, drumR * 0.98},
		{0.52 * drumLen, drumR * 1.00},
		{0.72 * drumLen, drumR * 0.82},
		{0.93 * drumLen, drumR * 0.54},
		{1.00 * drumLen, drumR * 0.58},
	}
	mcmxrAddLathe(mats.paint, drumBase, drumAxis, [3]float64{1, 0, 0}, trailerProfile, 26, spinRad, true, false)

	// Cast-iron ring gear band & helical stripe ribs.
	ringC := mcmxrAdd3(drumBase, mcmxrScale3(drumAxis, drumLen*0.44))
	mcmxrAddTorus(mats.steel, ringC, drumAxis, drumR*1.02, 0.038, 26, 8)
	mcmxrAddHelixRib(mats.stripe, drumBase, drumAxis, [3]float64{1, 0, 0}, trailerProfile, 1.35, drumLen*0.045, drumR*0.04, spinRad, 40)
	mcmxrAddHelixRib(mats.stripe, drumBase, drumAxis, [3]float64{1, 0, 0}, trailerProfile, 1.35, drumLen*0.045, drumR*0.04, spinRad+math.Pi, 40)

	// Interior wet concrete & mixing blades.
	innerProfile := [][2]float64{
		{1.00 * drumLen, drumR * 0.52},
		{0.76 * drumLen, drumR * 0.48},
		{0.54 * drumLen, drumR * 0.18},
		{0.54 * drumLen, 0.001},
	}
	mcmxrAddLathe(mats.concrete, drumBase, drumAxis, [3]float64{1, 0, 0}, innerProfile, 18, spinRad, false, false)

	// Rear hinged discharge chute (swings with chuteRad).
	mouthPos := mcmxrAdd3(drumBase, mcmxrScale3(drumAxis, drumLen))
	chutePivot := [3]float64{0, mouthPos[1] - drumR*0.52, mouthPos[2] - 0.08}
	mcmxrAddCylinder(mats.steel, [3]float64{0, frameY + railH*0.4, deckRearZ}, chutePivot, 0.04, 0.04, 8, true, true)
	mcmxrAddTrough(mats.steel, mats.concrete, chutePivot, d*0.24, math.Min(w*0.24, 0.42), 0.12, mcmxrDegToRad(24.0), chuteRad, true)
}

// --- Geometry Primitives ---

func mcmxrAddBox(s *mcmxrSubmesh, center, size [3]float64) {
	mcmxrAddOrientedBox(s, center, size, 0, 0, 0)
}

func mcmxrAddOrientedBox(s *mcmxrSubmesh, center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		p := corners[i]
		if rx != 0 {
			p = mcmxrRotX(p, rx)
		}
		if ry != 0 {
			p = mcmxrRotY(p, ry)
		}
		if rz != 0 {
			p = mcmxrRotZ(p, rz)
		}
		corners[i] = mcmxrAdd3(p, center)
	}
	// 6 outward-facing CCW quads.
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		s.addFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 1.0)
	}
}

func mcmxrAddCylinder(s *mcmxrSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axisVec := mcmxrSub3(p1, p0)
	length := mcmxrLen3(axisVec)
	if length < 1e-7 || segs < 3 {
		return
	}
	axis := mcmxrScale3(axisVec, 1.0/length)
	u, v := mcmxrOrthoBasis(axis, [3]float64{0, 1, 0})

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		dir := mcmxrAdd3(mcmxrScale3(u, math.Cos(ang)), mcmxrScale3(v, math.Sin(ang)))
		ring0[i] = mcmxrAdd3(p0, mcmxrScale3(dir, r0))
		ring1[i] = mcmxrAdd3(p1, mcmxrScale3(dir, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		s.addFlatQuad(ring0[i], ring0[j], ring1[j], ring1[i], 1.0)
	}
	if cap0 && r0 > 1e-6 {
		n0 := mcmxrScale3(axis, -1)
		cIdx := s.addVertex(p0, n0, [2]float64{0.5, 0.5})
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(j) / float64(segs)
			i0 := s.addVertex(ring0[j], n0, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
			i1 := s.addVertex(ring0[i], n0, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
			s.addTri(cIdx, i0, i1)
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := axis
		cIdx := s.addVertex(p1, n1, [2]float64{0.5, 0.5})
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(j) / float64(segs)
			i0 := s.addVertex(ring1[i], n1, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
			i1 := s.addVertex(ring1[j], n1, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
			s.addTri(cIdx, i0, i1)
		}
	}
}

func mcmxrAddLathe(s *mcmxrSubmesh, origin, axis, upRef [3]float64, profile [][2]float64, segs int, spinRad float64, capStart, capEnd bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	axis = mcmxrNorm3(axis)
	u, v := mcmxrOrthoBasis(axis, upRef)

	rings := make([][][3]float64, len(profile))
	for r := range profile {
		z := profile[r][0]
		rad := profile[r][1]
		ring := make([][3]float64, segs)
		base := mcmxrAdd3(origin, mcmxrScale3(axis, z))
		for i := 0; i < segs; i++ {
			ang := spinRad + 2.0*math.Pi*float64(i)/float64(segs)
			dir := mcmxrAdd3(mcmxrScale3(u, math.Cos(ang)), mcmxrScale3(v, math.Sin(ang)))
			ring[i] = mcmxrAdd3(base, mcmxrScale3(dir, rad))
		}
		rings[r] = ring
	}

	for r := 0; r < len(profile)-1; r++ {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addFlatQuad(rings[r][i], rings[r][j], rings[r+1][j], rings[r+1][i], 1.0)
		}
	}

	if capStart && profile[0][1] > 1e-6 {
		p0 := mcmxrAdd3(origin, mcmxrScale3(axis, profile[0][0]))
		n0 := mcmxrScale3(axis, -1)
		cIdx := s.addVertex(p0, n0, [2]float64{0.5, 0.5})
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			i0 := s.addVertex(rings[0][j], n0, [2]float64{0, 0})
			i1 := s.addVertex(rings[0][i], n0, [2]float64{1, 0})
			s.addTri(cIdx, i0, i1)
		}
	}
	if capEnd && profile[len(profile)-1][1] > 1e-6 {
		last := len(profile) - 1
		p1 := mcmxrAdd3(origin, mcmxrScale3(axis, profile[last][0]))
		n1 := axis
		cIdx := s.addVertex(p1, n1, [2]float64{0.5, 0.5})
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			i0 := s.addVertex(rings[last][i], n1, [2]float64{0, 0})
			i1 := s.addVertex(rings[last][j], n1, [2]float64{1, 0})
			s.addTri(cIdx, i0, i1)
		}
	}
}

func mcmxrSampleProfile(profile [][2]float64, z float64) float64 {
	if len(profile) == 0 {
		return 0
	}
	if z <= profile[0][0] {
		return profile[0][1]
	}
	for i := 0; i < len(profile)-1; i++ {
		z0, r0 := profile[i][0], profile[i][1]
		z1, r1 := profile[i+1][0], profile[i+1][1]
		if z <= z1 {
			span := z1 - z0
			if span < 1e-9 {
				return r1
			}
			t := (z - z0) / span
			return r0 + (r1-r0)*t
		}
	}
	return profile[len(profile)-1][1]
}

func mcmxrAddHelixRib(s *mcmxrSubmesh, origin, axis, upRef [3]float64, profile [][2]float64, turns, ribWidth, ribHeight, phaseRad float64, steps int) {
	if len(profile) < 2 || steps < 4 {
		return
	}
	axis = mcmxrNorm3(axis)
	u, v := mcmxrOrthoBasis(axis, upRef)
	zStart := profile[0][0] + (profile[len(profile)-1][0]-profile[0][0])*0.08
	zEnd := profile[len(profile)-1][0] - (profile[len(profile)-1][0]-profile[0][0])*0.07
	halfW := ribWidth * 0.5

	type ribSlice struct {
		inL, inR, outL, outR [3]float64
	}
	slices := make([]ribSlice, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		z := zStart + (zEnd-zStart)*t
		ang := phaseRad + turns*2.0*math.Pi*t
		dir := mcmxrAdd3(mcmxrScale3(u, math.Cos(ang)), mcmxrScale3(v, math.Sin(ang)))
		rIn := mcmxrSampleProfile(profile, z) - 0.004
		rOut := rIn + ribHeight + 0.004

		pInL := mcmxrAdd3(origin, mcmxrAdd3(mcmxrScale3(axis, z-halfW), mcmxrScale3(dir, rIn)))
		pInR := mcmxrAdd3(origin, mcmxrAdd3(mcmxrScale3(axis, z+halfW), mcmxrScale3(dir, rIn)))
		pOutL := mcmxrAdd3(origin, mcmxrAdd3(mcmxrScale3(axis, z-halfW*0.78), mcmxrScale3(dir, rOut)))
		pOutR := mcmxrAdd3(origin, mcmxrAdd3(mcmxrScale3(axis, z+halfW*0.78), mcmxrScale3(dir, rOut)))
		slices[i] = ribSlice{inL: pInL, inR: pInR, outL: pOutL, outR: pOutR}
	}

	for i := 0; i < steps; i++ {
		a := slices[i]
		b := slices[i+1]
		// Outer crest face.
		s.addFlatQuad(a.outL, b.outL, b.outR, a.outR, 1.0)
		// Left flank (-axis side).
		s.addFlatQuad(a.inL, b.inL, b.outL, a.outL, 1.0)
		// Right flank (+axis side).
		s.addFlatQuad(a.outR, b.outR, b.inR, a.inR, 1.0)
	}
	// End caps.
	s.addFlatQuad(slices[0].inL, slices[0].outL, slices[0].outR, slices[0].inR, 1.0)
	last := slices[steps]
	s.addFlatQuad(last.inR, last.outR, last.outL, last.inL, 1.0)
}

func mcmxrAddTorus(s *mcmxrSubmesh, center, axis [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	axis = mcmxrNorm3(axis)
	u, v := mcmxrOrthoBasis(axis, [3]float64{0, 1, 0})

	grid := make([][][3]float64, majSegs)
	for i := 0; i < majSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		radDir := mcmxrAdd3(mcmxrScale3(u, math.Cos(theta)), mcmxrScale3(v, math.Sin(theta)))
		ringCenter := mcmxrAdd3(center, mcmxrScale3(radDir, majorR))
		ring := make([][3]float64, minSegs)
		for j := 0; j < minSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
			off := mcmxrAdd3(mcmxrScale3(radDir, math.Cos(phi)*minorR), mcmxrScale3(axis, math.Sin(phi)*minorR))
			ring[j] = mcmxrAdd3(ringCenter, off)
		}
		grid[i] = ring
	}

	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			s.addFlatQuad(grid[i][j], grid[ni][j], grid[ni][nj], grid[i][nj], 1.0)
		}
	}
}

func mcmxrAddWheel(rubber, chrome *mcmxrSubmesh, center, axisDir [3]float64, radius, width float64, segs int) {
	axis := mcmxrNorm3(axisDir)
	hw := width * 0.5
	// Profiled rubber tire with beveled shoulders.
	tireProfile := [][2]float64{
		{-hw, radius * 0.56},
		{-hw, radius * 0.88},
		{-hw * 0.82, radius},
		{+hw * 0.82, radius},
		{+hw, radius * 0.88},
		{+hw, radius * 0.56},
	}
	mcmxrAddLathe(rubber, center, axis, [3]float64{0, 1, 0}, tireProfile, segs, 0, true, true)

	// Chrome wheel rim & protruding center hubcap.
	pIn := mcmxrAdd3(center, mcmxrScale3(axis, -hw*0.86))
	pOut := mcmxrAdd3(center, mcmxrScale3(axis, +hw*0.92))
	mcmxrAddCylinder(chrome, pIn, pOut, radius*0.58, radius*0.58, segs, true, true)
	pHubEnd := mcmxrAdd3(center, mcmxrScale3(axis, +hw*1.08))
	mcmxrAddCylinder(chrome, pOut, pHubEnd, radius*0.26, radius*0.20, 12, false, true)
}

func mcmxrAddTrough(steel, concrete *mcmxrSubmesh, pivot [3]float64, length, width, wallH, slopeRad, yawRad float64, concreteFill bool) {
	// Local trough runs along -Z (rearward), sloping downward by slopeRad, then rotated around Y by yawRad.
	hw := width * 0.5
	thick := math.Max(width*0.08, 0.018)

	toWorld := func(lx, ly, lz float64) [3]float64 {
		// Apply downward pitch around X (negative Z tilts downward in -Y when rx = +slopeRad).
		p := mcmxrRotX([3]float64{lx, ly, lz}, slopeRad)
		p = mcmxrRotY(p, yawRad)
		return mcmxrAdd3(pivot, p)
	}

	// Build bottom plate, left wall, right wall, and rear end-cap as swept extruded quads.
	addLocalBox := func(s *mcmxrSubmesh, cx, cy, cz, sx, sy, sz float64) {
		hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
		c := [8][3]float64{
			toWorld(cx-hx, cy-hy, cz-hz),
			toWorld(cx+hx, cy-hy, cz-hz),
			toWorld(cx+hx, cy+hy, cz-hz),
			toWorld(cx-hx, cy+hy, cz-hz),
			toWorld(cx-hx, cy-hy, cz+hz),
			toWorld(cx+hx, cy-hy, cz+hz),
			toWorld(cx+hx, cy+hy, cz+hz),
			toWorld(cx-hx, cy+hy, cz+hz),
		}
		faces := [6][4]int{
			{4, 5, 6, 7},
			{1, 0, 3, 2},
			{5, 1, 2, 6},
			{0, 4, 7, 3},
			{7, 6, 2, 3},
			{0, 1, 5, 4},
		}
		for _, f := range faces {
			s.addFlatQuad(c[f[0]], c[f[1]], c[f[2]], c[f[3]], 1.0)
		}
	}

	// Bottom trough plate.
	addLocalBox(steel, 0, -thick*0.5, -length*0.5, width, thick, length)
	// Left & right trough side walls.
	addLocalBox(steel, -hw+thick*0.5, wallH*0.5, -length*0.5, thick, wallH, length)
	addLocalBox(steel, +hw-thick*0.5, wallH*0.5, -length*0.5, thick, wallH, length)
	// Backstop plate at pivot end.
	addLocalBox(steel, 0, wallH*0.5, -thick*0.5, width, wallH, thick)

	// Wet gray concrete flow ribbon inside trough.
	if concreteFill {
		addLocalBox(concrete, 0, wallH*0.22, -length*0.48, width-thick*2.2, wallH*0.36, length*0.92)
	}
}

// --- Vector Math & Deterministic RNG ---

type mcmxrRNG struct {
	state uint64
}

func mcmxrNewRNG(seed int64) *mcmxrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mcmxrRNG{state: s}
}

func (r *mcmxrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func mcmxrDegToRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}

func mcmxrAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mcmxrSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcmxrScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mcmxrDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcmxrCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcmxrLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mcmxrNorm3(a [3]float64) [3]float64 {
	l := mcmxrLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mcmxrOrthoBasis(axis, ref [3]float64) (u, v [3]float64) {
	axis = mcmxrNorm3(axis)
	r := ref
	if math.Abs(mcmxrDot3(axis, mcmxrNorm3(r))) > 0.92 {
		r = [3]float64{1, 0, 0}
		if math.Abs(mcmxrDot3(axis, r)) > 0.92 {
			r = [3]float64{0, 0, 1}
		}
	}
	u = mcmxrNorm3(mcmxrCross3(r, axis))
	v = mcmxrNorm3(mcmxrCross3(axis, u))
	return u, v
}

func mcmxrRotX(p [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{p[0], p[1]*c - p[2]*s, p[1]*s + p[2]*c}
}

func mcmxrRotY(p [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func mcmxrRotZ(p [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{p[0]*c - p[1]*s, p[0]*s + p[1]*c, p[2]}
}

func mcmxrDegenerateTri(a, b, c [3]float64) bool {
	return mcmxrLen3(mcmxrCross3(mcmxrSub3(b, a), mcmxrSub3(c, a))) < 1e-11
}

func mcmxrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mcmxrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcmxrCleanZero(v[0]), mcmxrCleanZero(v[1]), mcmxrCleanZero(v[2])}
}
