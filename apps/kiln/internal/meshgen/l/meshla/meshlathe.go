package meshla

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mlthDefaultPreset    = "engine"
	mlthDefaultScale     = 1.0
	mlthDefaultWorkpiece = true
	mlthDefaultGuard     = true
	mlthDefaultColor     = "industrial"
	mlthDefaultSeed      = int64(1)
)

var MeshlatheCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshlathe",
	Summary: "Generate procedural industrial engine, CNC, vintage, woodworking, benchtop, sci-fi, manual, turret, and CNC turning-center lathe GLBs",
	Define:  mlthLatheDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"manual", "manual"}, {"turning-center", "cnc"}, {"turret", "turret"}},
	Command: mcnclCommand,
})

type mlthOptions struct {
	Preset    string
	Scale     float64
	Workpiece bool
	Guard     bool
	Color     string
	Seed      int64
}

type mlthReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Workpiece bool       `json:"workpiece"`
	Guard     bool       `json:"guard"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mlthLatheResult struct {
	clikit.Result
	mlthReport
}

func mlthLatheDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		workpiece bool
		guard     bool
		color     string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mlthDefaultPreset, "lathe `style`: engine, cnc, vintage, wood, bench, or scifi; the last three take -length, -width, -height, -material and -open instead of -scale and -color")
	fs.Float64Var(&scale, "scale", mlthDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&workpiece, "workpiece", mlthDefaultWorkpiece, "include mounted metal or wood workpiece in chuck")
	fs.BoolVar(&guard, "guard", mlthDefaultGuard, "include chuck or splash safety guard")
	fs.StringVar(&color, "color", mlthDefaultColor, "finish `color` scheme: industrial, green, blue, rusted, or scifi")
	fs.Int64Var(&seed, "seed", mlthDefaultSeed, "deterministic PRNG `seed` for carriage, chuck, and workpiece variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lathe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lathe needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mlthValidPreset(preset) {
			return clikit.Usagef("-style must be engine, cnc, vintage, wood, bench, or scifi, got %q", preset)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if !mlthValidColor(color) {
			return clikit.Usagef("-color must be industrial, green, blue, rusted, or scifi, got %q", color)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := mlthOptions{
			Preset:    preset,
			Scale:     scale,
			Workpiece: workpiece,
			Guard:     guard,
			Color:     color,
			Seed:      seed,
		}

		built, rep, err := mlthBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh lathe: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return err
		}
		rep.Output = outPath

		doc := mlthLatheResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlathe"},
			mlthReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, workpiece=%t, guard=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Workpiece, rep.Guard, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlthValidPreset(p string) bool {
	switch p {
	case "engine", "cnc", "vintage", "wood", "bench", "scifi":
		return true
	default:
		return false
	}
}

func mlthValidColor(c string) bool {
	switch c {
	case "industrial", "green", "blue", "rusted", "scifi":
		return true
	default:
		return false
	}
}

type mlthRNG struct {
	state uint64
}

func mlthNewRNG(seed int64) *mlthRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlthRNG{state: s}
}

func (r *mlthRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlthRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mlthRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mlthSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mlthMaterials struct {
	body      *mlthSubmesh
	steel     *mlthSubmesh
	chuck     *mlthSubmesh
	chrome    *mlthSubmesh
	handle    *mlthSubmesh
	safety    *mlthSubmesh
	workpiece *mlthSubmesh
	glass     *mlthSubmesh
	emissive  *mlthSubmesh
}

func mlthNewMaterials() *mlthMaterials {
	return &mlthMaterials{
		body:      &mlthSubmesh{},
		steel:     &mlthSubmesh{},
		chuck:     &mlthSubmesh{},
		chrome:    &mlthSubmesh{},
		handle:    &mlthSubmesh{},
		safety:    &mlthSubmesh{},
		workpiece: &mlthSubmesh{},
		glass:     &mlthSubmesh{},
		emissive:  &mlthSubmesh{},
	}
}

func (m *mlthMaterials) all() []*mlthSubmesh {
	return []*mlthSubmesh{
		m.body, m.steel, m.chuck, m.chrome, m.handle,
		m.safety, m.workpiece, m.glass, m.emissive,
	}
}

type mlthPalette struct {
	bodyRGB      [3]float64
	bodyRough    float32
	bodyMetal    float32
	steelRGB     [3]float64
	steelRough   float32
	chuckRGB     [3]float64
	chuckRough   float32
	chromeRGB    [3]float64
	chromeRough  float32
	handleRGB    [3]float64
	safetyRGB    [3]float64
	workpieceRGB [3]float64
	workRough    float32
	workMetal    float32
	glassRGBA    [4]float64
	emissiveRGB  [3]float64
}

func mlthSRGBToLinear(c float64) float64 {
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

func mlthHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mlthSRGBToLinear(float64(r) / 255.0),
		mlthSRGBToLinear(float64(g) / 255.0),
		mlthSRGBToLinear(float64(b) / 255.0),
	}
}

func mlthSelectPalette(preset, color string) mlthPalette {
	p := mlthPalette{
		bodyRGB:      mlthHex(98, 108, 116),
		bodyRough:    0.50,
		bodyMetal:    0.38,
		steelRGB:     mlthHex(202, 210, 218),
		steelRough:   0.20,
		chuckRGB:     mlthHex(48, 54, 62),
		chuckRough:   0.36,
		chromeRGB:    mlthHex(222, 228, 234),
		chromeRough:  0.14,
		handleRGB:    mlthHex(26, 29, 34),
		safetyRGB:    mlthHex(230, 178, 28),
		workpieceRGB: mlthHex(212, 166, 74),
		workRough:    0.24,
		workMetal:    0.88,
		glassRGBA:    [4]float64{0.58, 0.74, 0.80, 0.42},
		emissiveRGB:  mlthHex(62, 226, 138),
	}

	switch preset {
	case "cnc":
		p.bodyRGB = mlthHex(214, 219, 224)
		p.bodyRough = 0.34
		p.bodyMetal = 0.22
		p.workpieceRGB = mlthHex(192, 200, 208)
		p.workRough = 0.20
		p.workMetal = 0.92
		p.emissiveRGB = mlthHex(68, 212, 255)
	case "vintage":
		p.bodyRGB = mlthHex(56, 62, 66)
		p.bodyRough = 0.62
		p.bodyMetal = 0.48
		p.chromeRGB = mlthHex(204, 162, 72) // aged brass hardware and oil cups
		p.chromeRough = 0.26
		p.safetyRGB = mlthHex(184, 52, 42)
		p.workpieceRGB = mlthHex(196, 146, 62)
	case "wood":
		p.bodyRGB = mlthHex(76, 98, 92)
		p.bodyRough = 0.56
		p.bodyMetal = 0.32
		p.workpieceRGB = mlthHex(166, 114, 66)
		p.workRough = 0.64
		p.workMetal = 0.02
	case "bench":
		p.bodyRGB = mlthHex(174, 48, 44)
		p.bodyRough = 0.40
		p.bodyMetal = 0.34
		p.emissiveRGB = mlthHex(255, 76, 56)
	case "scifi":
		p.bodyRGB = mlthHex(54, 64, 78)
		p.bodyRough = 0.30
		p.bodyMetal = 0.72
		p.safetyRGB = mlthHex(244, 152, 34)
		p.workpieceRGB = mlthHex(148, 178, 198)
		p.workRough = 0.22
		p.workMetal = 0.90
		p.emissiveRGB = mlthHex(42, 226, 255)
	}

	switch color {
	case "green":
		p.bodyRGB = mlthHex(62, 104, 82)
		p.bodyRough = 0.52
		p.bodyMetal = 0.34
	case "blue":
		p.bodyRGB = mlthHex(56, 92, 132)
		p.bodyRough = 0.46
		p.bodyMetal = 0.36
	case "rusted":
		p.bodyRGB = mlthHex(112, 72, 52)
		p.bodyRough = 0.80
		p.bodyMetal = 0.30
		p.steelRGB = mlthHex(148, 138, 128)
		p.steelRough = 0.54
		p.chuckRGB = mlthHex(68, 52, 44)
		p.chuckRough = 0.68
	case "scifi":
		p.bodyRGB = mlthHex(42, 50, 64)
		p.bodyRough = 0.28
		p.bodyMetal = 0.78
		p.emissiveRGB = mlthHex(42, 226, 255)
	}

	return p
}

func mlthBuild(opts mlthOptions) (*scenemodel.Built, mlthReport, error) {
	if !mlthValidPreset(opts.Preset) {
		return nil, mlthReport{}, fmt.Errorf("gen mesh lathe: invalid style %q", opts.Preset)
	}
	if !mlthValidColor(opts.Color) {
		return nil, mlthReport{}, fmt.Errorf("gen mesh lathe: invalid color %q", opts.Color)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mlthReport{}, fmt.Errorf("gen mesh lathe: invalid scale %v", opts.Scale)
	}

	mats := mlthNewMaterials()
	rng := mlthNewRNG(opts.Seed)

	switch opts.Preset {
	case "engine":
		mlthBuildEngine(mats, rng, opts.Workpiece, opts.Guard)
	case "cnc":
		mlthBuildCNC(mats, rng, opts.Workpiece, opts.Guard)
	case "vintage":
		mlthBuildVintage(mats, rng, opts.Workpiece, opts.Guard)
	case "wood":
		mlthBuildWood(mats, rng, opts.Workpiece, opts.Guard)
	case "bench":
		mlthBuildBench(mats, rng, opts.Workpiece, opts.Guard)
	case "scifi":
		mlthBuildSciFi(mats, rng, opts.Workpiece, opts.Guard)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	scaleF := float32(opts.Scale)
	shiftY := float32(-minY)
	for _, sub := range mats.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: p.X * scaleF,
				Y: (p.Y + shiftY) * scaleF,
				Z: p.Z * scaleF,
			}
		}
	}

	pal := mlthSelectPalette(opts.Preset, opts.Color)
	matDefs := []struct {
		sub *mlthSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "lathe_body",
				BaseColor: math3d.Vec4{X: float32(pal.bodyRGB[0]), Y: float32(pal.bodyRGB[1]), Z: float32(pal.bodyRGB[2]), W: 1},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "lathe_steel",
				BaseColor: math3d.Vec4{X: float32(pal.steelRGB[0]), Y: float32(pal.steelRGB[1]), Z: float32(pal.steelRGB[2]), W: 1},
				Roughness: pal.steelRough,
				Metallic:  0.92,
			},
		},
		{
			sub: mats.chuck,
			mat: scenemodel.Material{
				Name:      "lathe_chuck",
				BaseColor: math3d.Vec4{X: float32(pal.chuckRGB[0]), Y: float32(pal.chuckRGB[1]), Z: float32(pal.chuckRGB[2]), W: 1},
				Roughness: pal.chuckRough,
				Metallic:  0.85,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "lathe_chrome",
				BaseColor: math3d.Vec4{X: float32(pal.chromeRGB[0]), Y: float32(pal.chromeRGB[1]), Z: float32(pal.chromeRGB[2]), W: 1},
				Roughness: pal.chromeRough,
				Metallic:  0.95,
			},
		},
		{
			sub: mats.handle,
			mat: scenemodel.Material{
				Name:      "lathe_handle",
				BaseColor: math3d.Vec4{X: float32(pal.handleRGB[0]), Y: float32(pal.handleRGB[1]), Z: float32(pal.handleRGB[2]), W: 1},
				Roughness: 0.42,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.safety,
			mat: scenemodel.Material{
				Name:      "lathe_safety",
				BaseColor: math3d.Vec4{X: float32(pal.safetyRGB[0]), Y: float32(pal.safetyRGB[1]), Z: float32(pal.safetyRGB[2]), W: 1},
				Roughness: 0.36,
				Metallic:  0.15,
			},
		},
		{
			sub: mats.workpiece,
			mat: scenemodel.Material{
				Name:      "lathe_workpiece",
				BaseColor: math3d.Vec4{X: float32(pal.workpieceRGB[0]), Y: float32(pal.workpieceRGB[1]), Z: float32(pal.workpieceRGB[2]), W: 1},
				Roughness: pal.workRough,
				Metallic:  pal.workMetal,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "lathe_glass",
				BaseColor: math3d.Vec4{X: float32(pal.glassRGBA[0]), Y: float32(pal.glassRGBA[1]), Z: float32(pal.glassRGBA[2]), W: float32(pal.glassRGBA[3])},
				Roughness: 0.10,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "lathe_emissive",
				BaseColor: math3d.Vec4{X: float32(pal.emissiveRGB[0]), Y: float32(pal.emissiveRGB[1]), Z: float32(pal.emissiveRGB[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.emissiveRGB[0] * 1.8),
					Y: float32(pal.emissiveRGB[1] * 1.8),
					Z: float32(pal.emissiveRGB[2] * 1.8),
				},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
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
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lathe")
	if err := root.AddChild(node); err != nil {
		return nil, mlthReport{}, fmt.Errorf("gen mesh lathe: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lathe": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lathe",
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

	rep := mlthReport{
		Preset:    opts.Preset,
		Color:     opts.Color,
		Scale:     opts.Scale,
		Workpiece: opts.Workpiece,
		Guard:     opts.Guard,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlthCleanVec3(bMin),
		BoundsMax: mlthCleanVec3(bMax),
	}

	return built, rep, nil
}

func mlthCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mlthCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlthCleanZero(v[0]), mlthCleanZero(v[1]), mlthCleanZero(v[2])}
}

// --- Geometry primitives ---

func (s *mlthSubmesh) addQuad(p0, p1, p2, p3 [3]float64, n [3]float64, uScale, vScale float64) {
	base := uint32(len(s.positions))
	nf := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{{0, 0}, {uScale, 0}, {uScale, vScale}, {0, vScale}}
	for i := 0; i < 4; i++ {
		s.positions = append(s.positions, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
		s.normals = append(s.normals, nf)
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func mlthAddBox(s *mlthSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx <= 1e-6 || dy <= 1e-6 || dz <= 1e-6 {
		return
	}
	// +Z front
	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, dx, dy)
	// -Z back
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, dx, dy)
	// +X right
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, dz, dy)
	// -X left
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, dz, dy)
	// +Y top
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, dx, dz)
	// -Y bottom
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, dx, dz)
}

func mlthAddCylX(s *mlthSubmesh, x0, x1, cy, cz, r0, r1 float64, segs int) {
	if x1 < x0 {
		x0, x1 = x1, x0
		r0, r1 = r1, r0
	}
	if segs < 6 {
		segs = 6
	}
	dx := x1 - x0
	if dx <= 1e-6 {
		return
	}
	slope := (r0 - r1) / dx
	nLen := math.Hypot(1, slope)
	nx := slope / nLen
	nr := 1.0 / nLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(nx), Y: float32(ca * nr), Z: float32(sa * nr)}
		s.positions = append(s.positions,
			math3d.Vec3{X: float32(x0), Y: float32(cy + r0*ca), Z: float32(cz + r0*sa)},
			math3d.Vec3{X: float32(x1), Y: float32(cy + r1*ca), Z: float32(cz + r1*sa)},
		)
		s.normals = append(s.normals, n, n)
		s.uvs = append(s.uvs,
			math3d.Vec2{X: float32(t), Y: 0},
			math3d.Vec2{X: float32(t), Y: float32(dx)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i1, i1, i2, i3)
	}

	// End caps.
	if r0 > 1e-5 {
		cIdx := uint32(len(s.positions))
		n := math3d.Vec3{X: -1, Y: 0, Z: 0}
		s.positions = append(s.positions, math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)})
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, math3d.Vec3{X: float32(x0), Y: float32(cy + r0*ca), Z: float32(cz + r0*sa)})
			s.normals = append(s.normals, n)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+2+uint32(i), cIdx+1+uint32(i))
		}
	}
	if r1 > 1e-5 {
		cIdx := uint32(len(s.positions))
		n := math3d.Vec3{X: 1, Y: 0, Z: 0}
		s.positions = append(s.positions, math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)})
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, math3d.Vec3{X: float32(x1), Y: float32(cy + r1*ca), Z: float32(cz + r1*sa)})
			s.normals = append(s.normals, n)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+1+uint32(i), cIdx+2+uint32(i))
		}
	}
}

func mlthAddCylY(s *mlthSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int) {
	if y1 < y0 {
		y0, y1 = y1, y0
		r0, r1 = r1, r0
	}
	if segs < 6 {
		segs = 6
	}
	dy := y1 - y0
	if dy <= 1e-6 {
		return
	}
	slope := (r0 - r1) / dy
	nLen := math.Hypot(1, slope)
	ny := slope / nLen
	nr := 1.0 / nLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca * nr), Y: float32(ny), Z: float32(sa * nr)}
		s.positions = append(s.positions,
			math3d.Vec3{X: float32(cx + r0*ca), Y: float32(y0), Z: float32(cz + r0*sa)},
			math3d.Vec3{X: float32(cx + r1*ca), Y: float32(y1), Z: float32(cz + r1*sa)},
		)
		s.normals = append(s.normals, n, n)
		s.uvs = append(s.uvs,
			math3d.Vec2{X: float32(t), Y: 0},
			math3d.Vec2{X: float32(t), Y: float32(dy)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i1, i2, i1, i3, i2)
	}

	if r0 > 1e-5 {
		cIdx := uint32(len(s.positions))
		n := math3d.Vec3{X: 0, Y: -1, Z: 0}
		s.positions = append(s.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, math3d.Vec3{X: float32(cx + r0*ca), Y: float32(y0), Z: float32(cz + r0*sa)})
			s.normals = append(s.normals, n)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+1+uint32(i), cIdx+2+uint32(i))
		}
	}
	if r1 > 1e-5 {
		cIdx := uint32(len(s.positions))
		n := math3d.Vec3{X: 0, Y: 1, Z: 0}
		s.positions = append(s.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, math3d.Vec3{X: float32(cx + r1*ca), Y: float32(y1), Z: float32(cz + r1*sa)})
			s.normals = append(s.normals, n)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+2+uint32(i), cIdx+1+uint32(i))
		}
	}
}

func mlthAddCylZ(s *mlthSubmesh, cx, cy, z0, z1, r0, r1 float64, segs int) {
	if z1 < z0 {
		z0, z1 = z1, z0
		r0, r1 = r1, r0
	}
	if segs < 6 {
		segs = 6
	}
	dz := z1 - z0
	if dz <= 1e-6 {
		return
	}
	slope := (r0 - r1) / dz
	nLen := math.Hypot(1, slope)
	nz := slope / nLen
	nr := 1.0 / nLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca * nr), Y: float32(sa * nr), Z: float32(nz)}
		s.positions = append(s.positions,
			math3d.Vec3{X: float32(cx + r0*ca), Y: float32(cy + r0*sa), Z: float32(z0)},
			math3d.Vec3{X: float32(cx + r1*ca), Y: float32(cy + r1*sa), Z: float32(z1)},
		)
		s.normals = append(s.normals, n, n)
		s.uvs = append(s.uvs,
			math3d.Vec2{X: float32(t), Y: 0},
			math3d.Vec2{X: float32(t), Y: float32(dz)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i1, i1, i2, i3)
	}

	if r0 > 1e-5 {
		cIdx := uint32(len(s.positions))
		n := math3d.Vec3{X: 0, Y: 0, Z: -1}
		s.positions = append(s.positions, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)})
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, math3d.Vec3{X: float32(cx + r0*ca), Y: float32(cy + r0*sa), Z: float32(z0)})
			s.normals = append(s.normals, n)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+2+uint32(i), cIdx+1+uint32(i))
		}
	}
	if r1 > 1e-5 {
		cIdx := uint32(len(s.positions))
		n := math3d.Vec3{X: 0, Y: 0, Z: 1}
		s.positions = append(s.positions, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)})
		s.normals = append(s.normals, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, math3d.Vec3{X: float32(cx + r1*ca), Y: float32(cy + r1*sa), Z: float32(z1)})
			s.normals = append(s.normals, n)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+1+uint32(i), cIdx+2+uint32(i))
		}
	}
}

func mlthAddTorusAxis(s *mlthSubmesh, cx, cy, cz, majorR, minorR float64, axis byte, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	base := uint32(len(s.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			var px, py, pz, nx, ny, nz float64
			switch axis {
			case 'x':
				px = cx + minorR*sp
				py = cy + rr*ct
				pz = cz + rr*st
				nx = sp
				ny = cp * ct
				nz = cp * st
			case 'y':
				px = cx + rr*ct
				py = cy + minorR*sp
				pz = cz + rr*st
				nx = cp * ct
				ny = sp
				nz = cp * st
			default: // 'z'
				px = cx + rr*ct
				py = cy + rr*st
				pz = cz + minorR*sp
				nx = cp * ct
				ny = cp * st
				nz = sp
			}
			s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			s.indices = append(s.indices, a, b, d, b, c, d)
		}
	}
}

// mlthAddHandwheel adds a spoked chrome handwheel with a bakelite crank handle facing +Z or +X.
func mlthAddHandwheel(mats *mlthMaterials, cx, cy, cz, radius float64, axis byte, phase float64) {
	minorR := radius * 0.14
	hubR := radius * 0.24
	mlthAddTorusAxis(mats.chrome, cx, cy, cz, radius, minorR, axis, 20, 8)

	// Hub and 3 spokes.
	if axis == 'z' {
		mlthAddCylZ(mats.chrome, cx, cy, cz-minorR*1.6, cz+minorR*1.2, hubR, hubR*0.85, 12)
		for k := 0; k < 3; k++ {
			ang := phase + float64(k)*2*math.Pi/3
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Spoke approximated with oriented slim box via 2-step cylinder or thin rod.
			mlthAddRod(mats.chrome,
				[3]float64{cx + hubR*0.5*ca, cy + hubR*0.5*sa, cz},
				[3]float64{cx + radius*ca, cy + radius*sa, cz},
				minorR*0.65, 8)
		}
		// Crank handle protruding +Z.
		hx := cx + radius*math.Cos(phase)
		hy := cy + radius*math.Sin(phase)
		mlthAddCylZ(mats.handle, hx, hy, cz+minorR*0.6, cz+radius*0.62, minorR*0.75, minorR*1.0, 10)
	} else { // 'x' (tailstock rear wheel)
		mlthAddCylX(mats.chrome, cx-minorR*1.6, cx+minorR*1.2, cy, cz, hubR, hubR*0.85, 12)
		for k := 0; k < 3; k++ {
			ang := phase + float64(k)*2*math.Pi/3
			ca, sa := math.Cos(ang), math.Sin(ang)
			mlthAddRod(mats.chrome,
				[3]float64{cx, cy + hubR*0.5*ca, cz + hubR*0.5*sa},
				[3]float64{cx, cy + radius*ca, cz + radius*sa},
				minorR*0.65, 8)
		}
		hy := cy + radius*math.Cos(phase)
		hz := cz + radius*math.Sin(phase)
		mlthAddCylX(mats.handle, cx+minorR*0.6, cx+radius*0.62, hy, hz, minorR*0.75, minorR*1.0, 10)
	}
}

// mlthAddRod adds a capped cylinder between arbitrary 3D endpoints a and b.
func mlthAddRod(s *mlthSubmesh, a, b [3]float64, radius float64, segs int) {
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-6 || radius <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Build orthonormal basis (u, v) perpendicular to axis.
	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		ux, uy, uz = az, 0, -ax
	} else {
		ux, uy, uz = 0, -az, ay
	}
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ca*ux + sa*vx
		ny := ca*uy + sa*vy
		nz := ca*uz + sa*vz
		nf := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		s.positions = append(s.positions,
			math3d.Vec3{X: float32(a[0] + radius*nx), Y: float32(a[1] + radius*ny), Z: float32(a[2] + radius*nz)},
			math3d.Vec3{X: float32(b[0] + radius*nx), Y: float32(b[1] + radius*ny), Z: float32(b[2] + radius*nz)},
		)
		s.normals = append(s.normals, nf, nf)
		s.uvs = append(s.uvs,
			math3d.Vec2{X: float32(t), Y: 0},
			math3d.Vec2{X: float32(t), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i1, i1, i2, i3)
	}
}

// mlthAddChuck3Jaw builds a 3-jaw scroll chuck centered at (x0..x1, cy, cz) with stepped jaws.
func mlthAddChuck3Jaw(mats *mlthMaterials, x0, x1, cy, cz, radius, phase float64) {
	mlthAddCylX(mats.chuck, x0, x1, cy, cz, radius, radius, 24)
	// Mounting backplate & spindle nose collar.
	mlthAddCylX(mats.steel, x0-0.025, x0, cy, cz, radius*0.72, radius*0.76, 18)
	// Inner bore recess rim.
	mlthAddCylX(mats.steel, x1, x1+0.006, cy, cz, radius*0.32, radius*0.30, 16)
	// 3 radial stepped jaws extending along +X.
	jawLen := (x1 - x0) * 0.65
	for j := 0; j < 3; j++ {
		ang := phase + float64(j)*2*math.Pi/3
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Outer jaw step.
		rMid := radius * 0.62
		mlthAddRod(mats.chuck,
			[3]float64{x1 + jawLen*0.35, cy + radius*0.30*ca, cz + radius*0.30*sa},
			[3]float64{x1 + jawLen*0.35, cy + radius*0.92*ca, cz + radius*0.92*sa},
			radius*0.14, 8)
		// Front grip nose.
		mlthAddRod(mats.steel,
			[3]float64{x1 + jawLen*0.80, cy + radius*0.26*ca, cz + radius*0.26*sa},
			[3]float64{x1 + jawLen*0.80, cy + rMid*ca, cz + rMid*sa},
			radius*0.11, 8)
	}
}

// mlthAddLatheProfileX builds a surface of revolution around X from (x, radius) pairs.
func mlthAddLatheProfileX(s *mlthSubmesh, cy, cz float64, pts [][2]float64, segs int) {
	if len(pts) < 2 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	for i := 0; i < len(pts)-1; i++ {
		mlthAddCylX(s, pts[i][0], pts[i+1][0], cy, cz, pts[i][1], pts[i+1][1], segs)
	}
}

// --- Preset builders ---

// mlthBuildEngine constructs a classic cast-iron industrial metalworking engine lathe.
func mlthBuildEngine(mats *mlthMaterials, rng *mlthRNG, workpiece, guard bool) {
	spindleY := 1.08
	carriageX := rng.rangeF(-0.08, 0.24)
	chuckPhase := rng.rangeF(0, math.Pi*2/3)
	wheelPhase := rng.rangeF(0, math.Pi*2)

	// Leveling feet on y=0.
	for _, fx := range []float64{-0.96, -0.44, 0.56, 0.96} {
		for _, fz := range []float64{-0.28, 0.28} {
			mlthAddCylY(mats.handle, fx, fz, 0.0, 0.03, 0.045, 0.04, 12)
		}
	}

	// Twin cast-iron cabinet pedestals.
	mlthAddBox(mats.body, -1.00, 0.03, -0.32, -0.38, 0.72, 0.32)
	mlthAddBox(mats.body, 0.52, 0.03, -0.30, 1.00, 0.72, 0.30)
	// Cabinet front recessed door trims & chrome handles.
	mlthAddBox(mats.chuck, -0.92, 0.12, 0.32, -0.46, 0.64, 0.335)
	mlthAddBox(mats.chrome, -0.52, 0.36, 0.335, -0.49, 0.48, 0.355)
	mlthAddBox(mats.chuck, 0.58, 0.12, 0.30, 0.94, 0.64, 0.315)
	mlthAddBox(mats.chrome, 0.61, 0.36, 0.315, 0.64, 0.48, 0.335)

	// Foot brake treadle bar between pedestals.
	mlthAddBox(mats.chuck, -0.38, 0.06, 0.18, 0.52, 0.10, 0.26)
	mlthAddBox(mats.safety, -0.10, 0.10, 0.19, 0.22, 0.115, 0.25)

	// Chip pan / coolant tray spanning full length.
	mlthAddBox(mats.body, -1.04, 0.72, -0.36, 1.04, 0.77, 0.36)
	mlthAddBox(mats.body, -1.04, 0.77, 0.33, 1.04, 0.81, 0.36)
	mlthAddBox(mats.body, -1.04, 0.77, -0.36, 1.04, 0.81, -0.33)
	mlthAddBox(mats.body, -1.04, 0.77, -0.33, -1.01, 0.81, 0.33)
	mlthAddBox(mats.body, 1.01, 0.77, -0.33, 1.04, 0.81, 0.33)

	// Ribbed cast-iron bed and precision ground steel ways.
	mlthAddBox(mats.body, -0.96, 0.77, -0.17, 0.96, 0.91, 0.17)
	mlthAddBox(mats.steel, -0.42, 0.91, -0.16, 0.96, 0.945, -0.08)
	mlthAddBox(mats.steel, -0.42, 0.91, 0.08, 0.96, 0.945, 0.16)
	// Bed cross-webbing ribs visible inside bed slot.
	for rx := -0.30; rx <= 0.85; rx += 0.22 {
		mlthAddBox(mats.body, rx, 0.80, -0.08, rx+0.04, 0.90, 0.08)
	}

	// Geared headstock casting on left.
	mlthAddBox(mats.body, -0.98, 0.91, -0.22, -0.42, 1.28, 0.22)
	mlthAddBox(mats.body, -0.95, 1.28, -0.20, -0.45, 1.33, 0.20)
	// Quick-change feed gearbox below headstock front.
	mlthAddBox(mats.body, -0.96, 0.79, 0.17, -0.46, 0.97, 0.27)
	mlthAddBox(mats.chrome, -0.90, 0.85, 0.27, -0.54, 0.94, 0.28) // feed chart plate
	// Speed selector dials & levers on headstock front.
	for i, lx := range []float64{-0.84, -0.68, -0.54} {
		mlthAddCylZ(mats.chrome, lx, 1.12, 0.22, 0.255, 0.032, 0.028, 12)
		ang := 0.4 + float64(i)*0.7
		mlthAddRod(mats.chrome,
			[3]float64{lx, 1.12, 0.25},
			[3]float64{lx + 0.07*math.Cos(ang), 1.12 + 0.07*math.Sin(ang), 0.27},
			0.008, 8)
		mlthAddCylZ(mats.handle, lx+0.07*math.Cos(ang), 1.12+0.07*math.Sin(ang), 0.26, 0.295, 0.016, 0.014, 10)
	}
	// Emergency stop button and pilot lamp on headstock top-front.
	mlthAddBox(mats.safety, -0.96, 1.18, 0.22, -0.88, 1.26, 0.25)
	mlthAddCylZ(mats.safety, -0.92, 1.22, 0.25, 0.28, 0.022, 0.026, 12)
	mlthAddCylZ(mats.emissive, -0.82, 1.23, 0.22, 0.24, 0.012, 0.012, 10)

	// Spindle & 3-jaw chuck.
	mlthAddCylX(mats.steel, -0.42, -0.34, spindleY, 0, 0.055, 0.055, 16)
	mlthAddChuck3Jaw(mats, -0.34, -0.22, spindleY, 0, 0.115, chuckPhase)

	// Leadscrew, feed rod & end bearing block.
	mlthAddCylX(mats.steel, -0.46, 0.94, 0.86, 0.21, 0.016, 0.016, 12)
	mlthAddCylX(mats.steel, -0.46, 0.94, 0.81, 0.21, 0.011, 0.011, 10)
	mlthAddBox(mats.chuck, 0.90, 0.79, 0.17, 0.96, 0.90, 0.24)

	// Carriage saddle, apron, cross-slide, compound rest, and 4-way toolpost.
	mlthAddBox(mats.body, carriageX-0.14, 0.935, -0.20, carriageX+0.14, 0.985, 0.21)
	mlthAddBox(mats.body, carriageX-0.13, 0.79, 0.17, carriageX+0.13, 0.95, 0.26)
	// Cross-slide & compound rest.
	mlthAddBox(mats.steel, carriageX-0.08, 0.985, -0.14, carriageX+0.08, 1.025, 0.24)
	mlthAddBox(mats.chuck, carriageX-0.06, 1.025, 0.05, carriageX+0.06, 1.065, 0.18)
	// 4-way turret toolpost + cutting bit pointing toward spindle axis.
	mlthAddBox(mats.chuck, carriageX-0.045, 1.065, 0.07, carriageX+0.045, 1.145, 0.16)
	mlthAddCylY(mats.chrome, carriageX, 0.115, 1.145, 1.19, 0.016, 0.014, 10)
	mlthAddRod(mats.chrome, [3]float64{carriageX, 1.18, 0.115}, [3]float64{carriageX + 0.09, 1.21, 0.14}, 0.008, 8)
	mlthAddBox(mats.steel, carriageX-0.012, 1.075, 0.02, carriageX+0.012, 1.095, 0.11) // cutting tool bit
	// Apron longitudinal & cross-feed handwheels.
	mlthAddHandwheel(mats, carriageX-0.08, 0.86, 0.295, 0.075, 'z', wheelPhase)
	mlthAddHandwheel(mats, carriageX, 1.005, 0.285, 0.052, 'z', wheelPhase+1.1)

	// Tailstock at right end.
	mlthAddBox(mats.body, 0.58, 0.945, -0.16, 0.88, 1.04, 0.16)
	mlthAddBox(mats.body, 0.60, 1.04, -0.10, 0.86, 1.16, 0.10)
	mlthAddCylX(mats.steel, 0.50, 0.60, spindleY, 0, 0.032, 0.032, 14) // quill
	mlthAddCylX(mats.steel, 0.44, 0.50, spindleY, 0, 0.005, 0.026, 14) // live center cone
	mlthAddHandwheel(mats, 0.92, spindleY, 0, 0.085, 'x', wheelPhase+2.0)

	// Optional mounted workpiece.
	if workpiece {
		step := rng.rangeF(0.034, 0.048)
		profile := [][2]float64{
			{-0.22, step},
			{carriageX - 0.02, step},
			{carriageX, step * 0.78},
			{0.34, step * 0.78},
			{0.36, step * 0.56},
			{0.44, step * 0.56},
		}
		mlthAddLatheProfileX(mats.workpiece, spindleY, 0, profile, 22)
	}

	// Optional rear splash guard & hinged chuck safety shield.
	if guard {
		mlthAddBox(mats.body, -0.96, 0.81, -0.355, 0.96, 1.40, -0.33)
		mlthAddBox(mats.safety, -0.96, 1.36, -0.33, 0.96, 1.40, -0.322)
		// Hinged chuck guard frame & clear visor.
		mlthAddBox(mats.safety, -0.38, 1.22, -0.14, -0.18, 1.245, 0.16)
		mlthAddBox(mats.safety, -0.38, 1.04, 0.14, -0.18, 1.245, 0.16)
		mlthAddBox(mats.glass, -0.36, 1.06, 0.135, -0.20, 1.225, 0.155)
	}
}

// mlthBuildCNC constructs a modern enclosed CNC turning center.
func mlthBuildCNC(mats *mlthMaterials, rng *mlthRNG, workpiece, guard bool) {
	spindleY := 1.06
	doorSlide := rng.rangeF(0.0, 0.22)
	chuckPhase := rng.rangeF(0, math.Pi*2/3)

	// Base leveling pads.
	for _, fx := range []float64{-1.08, -0.36, 0.36, 1.08} {
		for _, fz := range []float64{-0.54, 0.54} {
			mlthAddCylY(mats.handle, fx, fz, 0.0, 0.04, 0.055, 0.05, 12)
		}
	}

	// Heavy welded machine base skid & coolant tank.
	mlthAddBox(mats.chuck, -1.16, 0.04, -0.60, 1.16, 0.58, 0.60)
	mlthAddBox(mats.body, -1.18, 0.06, 0.56, 1.18, 0.56, 0.62)

	// Right-side angled chip conveyor chute.
	mlthAddBox(mats.chuck, 1.16, 0.16, -0.26, 1.56, 0.44, 0.26)
	mlthAddBox(mats.body, 1.48, 0.44, -0.24, 1.66, 0.88, 0.24)
	mlthAddBox(mats.safety, 1.50, 0.82, -0.25, 1.66, 0.88, 0.25)

	// Full sheet-metal enclosure (left cabinet, right cabinet, rear wall, top canopy).
	mlthAddBox(mats.body, -1.18, 0.58, -0.62, -0.46, 1.82, 0.62)
	mlthAddBox(mats.body, 0.48, 0.58, -0.62, 1.18, 1.82, 0.62)
	mlthAddBox(mats.body, -0.46, 0.58, -0.62, 0.48, 1.82, -0.46)
	mlthAddBox(mats.body, -1.16, 1.68, -0.62, 1.16, 1.86, 0.62)
	// Dark interior chamber backing.
	mlthAddBox(mats.chuck, -0.46, 0.58, -0.46, 0.48, 1.68, -0.42)

	// Internal slant-bed linear ways, CNC chuck, and 8-station indexed turret.
	mlthAddBox(mats.steel, -0.44, 0.78, -0.28, 0.46, 0.84, -0.16)
	mlthAddBox(mats.steel, -0.44, 0.90, -0.38, 0.46, 0.96, -0.26)
	mlthAddChuck3Jaw(mats, -0.44, -0.30, spindleY, -0.06, 0.135, chuckPhase)
	// Multi-station turret disc.
	mlthAddCylZ(mats.chuck, 0.10, 1.24, -0.24, -0.10, 0.15, 0.15, 12)
	for k := 0; k < 6; k++ {
		ang := float64(k) * math.Pi / 3
		tx := 0.10 + 0.16*math.Cos(ang)
		ty := 1.24 + 0.16*math.Sin(ang)
		mlthAddBox(mats.steel, tx-0.018, ty-0.018, -0.20, tx+0.018, ty+0.018, -0.12)
	}
	// Hydraulic tailstock quill.
	mlthAddCylX(mats.steel, 0.34, 0.48, spindleY, -0.06, 0.036, 0.036, 14)
	mlthAddCylX(mats.steel, 0.28, 0.34, spindleY, -0.06, 0.006, 0.030, 14)

	// Operator CNC control pendant on right front.
	mlthAddBox(mats.handle, 0.58, 1.00, 0.62, 1.06, 1.56, 0.72)
	mlthAddBox(mats.emissive, 0.64, 1.28, 0.715, 1.00, 1.50, 0.73) // glowing CNC screen
	// Keypad buttons & MPG handwheel.
	mlthAddBox(mats.chuck, 0.64, 1.06, 0.715, 0.88, 1.24, 0.73)
	mlthAddHandwheel(mats, 0.96, 1.14, 0.74, 0.048, 'z', 0.5)
	// Red emergency stop mushroom button.
	mlthAddBox(mats.safety, 0.58, 0.92, 0.62, 0.70, 1.00, 0.68)
	mlthAddCylZ(mats.safety, 0.64, 0.96, 0.68, 0.72, 0.024, 0.028, 12)

	// Top status beacon tower light.
	mlthAddCylY(mats.chrome, 0.98, 0.44, 1.86, 1.98, 0.018, 0.018, 10)
	mlthAddCylY(mats.safety, 0.98, 0.44, 1.98, 2.06, 0.036, 0.036, 12)
	mlthAddCylY(mats.emissive, 0.98, 0.44, 2.06, 2.14, 0.036, 0.036, 12)

	if workpiece {
		profile := [][2]float64{
			{-0.30, 0.065},
			{-0.18, 0.065},
			{-0.16, 0.046},
			{0.02, 0.046},
			{0.04, 0.056},
			{0.12, 0.056},
			{0.14, 0.036},
			{0.28, 0.036},
		}
		mlthAddLatheProfileX(mats.workpiece, spindleY, -0.06, profile, 24)
	}

	if guard {
		// Sliding safety door with tinted glass window & vertical chrome handle.
		dx := doorSlide
		mlthAddBox(mats.body, -0.46+dx, 0.64, 0.56, -0.34+dx, 1.66, 0.62)
		mlthAddBox(mats.body, 0.36+dx, 0.64, 0.56, 0.48+dx, 1.66, 0.62)
		mlthAddBox(mats.body, -0.34+dx, 0.64, 0.56, 0.36+dx, 0.84, 0.62)
		mlthAddBox(mats.body, -0.34+dx, 1.50, 0.56, 0.36+dx, 1.66, 0.62)
		mlthAddBox(mats.glass, -0.34+dx, 0.84, 0.575, 0.36+dx, 1.50, 0.605)
		mlthAddCylY(mats.chrome, 0.41+dx, 0.65, 1.02, 1.32, 0.012, 0.012, 10)
		mlthAddBox(mats.safety, -0.46+dx, 0.64, 0.62, 0.48+dx, 0.68, 0.628)
	}
}

// mlthBuildVintage constructs a 1920s flat-belt driven cast-iron factory lathe.
func mlthBuildVintage(mats *mlthMaterials, rng *mlthRNG, workpiece, guard bool) {
	spindleY := 1.06
	carriageX := rng.rangeF(-0.04, 0.26)
	chuckPhase := rng.rangeF(0, math.Pi*2/3)
	wheelPhase := rng.rangeF(0, math.Pi*2)

	// Bolted cast-iron A-frame legs (distinct vintage silhouette).
	for _, lx := range []float64{-0.82, 0.78} {
		// Foot pads on y=0.
		mlthAddBox(mats.body, lx-0.10, 0.0, -0.34, lx+0.10, 0.04, 0.34)
		// Splayed front and back legs.
		mlthAddRod(mats.body, [3]float64{lx, 0.04, -0.26}, [3]float64{lx, 0.78, -0.12}, 0.055, 10)
		mlthAddRod(mats.body, [3]float64{lx, 0.04, 0.26}, [3]float64{lx, 0.78, 0.12}, 0.055, 10)
		// Cross stretcher bar.
		mlthAddBox(mats.body, lx-0.04, 0.28, -0.22, lx+0.04, 0.34, 0.22)
	}
	// Longitudinal lower tie rod between A-frames.
	mlthAddCylX(mats.chuck, -0.82, 0.78, 0.31, 0.0, 0.018, 0.018, 10)

	// Cast-iron bed & ground steel ways.
	mlthAddBox(mats.body, -0.96, 0.76, -0.15, 0.94, 0.90, 0.15)
	mlthAddBox(mats.steel, -0.44, 0.90, -0.14, 0.94, 0.935, -0.07)
	mlthAddBox(mats.steel, -0.44, 0.90, 0.07, 0.94, 0.935, 0.14)

	// Open-frame headstock casting with twin bearing pedestals.
	mlthAddBox(mats.body, -0.92, 0.90, -0.16, -0.80, 1.14, 0.16)
	mlthAddBox(mats.body, -0.52, 0.90, -0.16, -0.42, 1.14, 0.16)
	mlthAddBox(mats.body, -0.92, 0.90, -0.16, -0.42, 0.97, 0.16)
	// Brass oil cups on top of spindle bearings.
	mlthAddCylY(mats.chrome, -0.86, 0.0, 1.14, 1.21, 0.014, 0.020, 10)
	mlthAddCylY(mats.chrome, -0.47, 0.0, 1.14, 1.21, 0.014, 0.020, 10)

	// 4-stepped cone pulley & bull gear inside headstock.
	mlthAddCylX(mats.chuck, -0.80, -0.73, spindleY, 0, 0.115, 0.115, 20)
	mlthAddCylX(mats.chuck, -0.73, -0.66, spindleY, 0, 0.098, 0.098, 20)
	mlthAddCylX(mats.chuck, -0.66, -0.59, spindleY, 0, 0.082, 0.082, 20)
	mlthAddCylX(mats.chuck, -0.59, -0.52, spindleY, 0, 0.068, 0.068, 20)
	// Flat leather drive belt rising to overhead countershaft bracket.
	mlthAddBox(mats.handle, -0.72, 1.12, -0.09, -0.67, 1.56, -0.065)
	mlthAddBox(mats.handle, -0.72, 1.12, 0.065, -0.67, 1.56, 0.09)
	mlthAddCylX(mats.chuck, -0.75, -0.64, 1.56, 0, 0.075, 0.075, 16)
	// Exposed change-gear cluster on far left.
	mlthAddCylX(mats.chuck, -0.98, -0.94, spindleY, 0, 0.09, 0.09, 18)
	mlthAddCylX(mats.chuck, -0.98, -0.94, 0.90, 0.06, 0.075, 0.075, 16)

	// Spindle & 3-jaw chuck.
	mlthAddCylX(mats.steel, -0.42, -0.34, spindleY, 0, 0.046, 0.046, 16)
	mlthAddChuck3Jaw(mats, -0.34, -0.23, spindleY, 0, 0.105, chuckPhase)

	// Leadscrew.
	mlthAddCylX(mats.steel, -0.94, 0.92, 0.84, 0.18, 0.015, 0.015, 12)

	// Carriage, lantern toolpost, and brass handwheels.
	mlthAddBox(mats.body, carriageX-0.12, 0.925, -0.17, carriageX+0.12, 0.975, 0.18)
	mlthAddBox(mats.body, carriageX-0.11, 0.79, 0.15, carriageX+0.11, 0.94, 0.23)
	mlthAddBox(mats.steel, carriageX-0.06, 0.975, -0.12, carriageX+0.06, 1.015, 0.20)
	// Lantern toolpost.
	mlthAddCylY(mats.chuck, carriageX, 0.09, 1.015, 1.14, 0.024, 0.024, 12)
	mlthAddBox(mats.steel, carriageX-0.01, 1.06, 0.01, carriageX+0.01, 1.08, 0.12)
	mlthAddHandwheel(mats, carriageX-0.06, 0.85, 0.265, 0.072, 'z', wheelPhase)
	mlthAddHandwheel(mats, carriageX, 0.995, 0.245, 0.048, 'z', wheelPhase+1.3)

	// Tailstock with brass oil cup.
	mlthAddBox(mats.body, 0.56, 0.935, -0.14, 0.84, 1.03, 0.14)
	mlthAddBox(mats.body, 0.58, 1.03, -0.085, 0.82, 1.14, 0.085)
	mlthAddCylY(mats.chrome, 0.70, 0.0, 1.14, 1.18, 0.010, 0.015, 10)
	mlthAddCylX(mats.steel, 0.48, 0.58, spindleY, 0, 0.028, 0.028, 14)
	mlthAddCylX(mats.steel, 0.42, 0.48, spindleY, 0, 0.005, 0.022, 14)
	mlthAddHandwheel(mats, 0.88, spindleY, 0, 0.082, 'x', wheelPhase+0.8)

	if workpiece {
		profile := [][2]float64{
			{-0.23, 0.042},
			{-0.08, 0.042},
			{-0.06, 0.032},
			{0.18, 0.032},
			{0.20, 0.024},
			{0.42, 0.024},
		}
		mlthAddLatheProfileX(mats.workpiece, spindleY, 0, profile, 20)
	}

	if guard {
		// Riveted vintage gear-guard housing on far left & brass-trimmed chip visor.
		mlthAddBox(mats.safety, -1.03, 0.80, -0.13, -0.99, 1.18, 0.15)
		mlthAddBox(mats.safety, -1.03, 1.16, -0.13, -0.93, 1.19, 0.15)
		mlthAddBox(mats.glass, -0.35, 1.04, 0.13, -0.21, 1.20, 0.145)
	}
}

// mlthBuildWood constructs a carpenter's open-bed woodturning lathe.
func mlthBuildWood(mats *mlthMaterials, rng *mlthRNG, workpiece, guard bool) {
	spindleY := 1.06
	banjoX := rng.rangeF(-0.08, 0.20)
	wheelPhase := rng.rangeF(0, math.Pi*2)

	// Splayed trestle stand with rubber feet & lower chisel shelf.
	for _, lx := range []float64{-0.68, 0.68} {
		for _, fz := range []float64{-0.26, 0.26} {
			mlthAddCylY(mats.handle, lx, fz, 0.0, 0.025, 0.032, 0.028, 10)
			mlthAddRod(mats.body, [3]float64{lx, 0.025, fz}, [3]float64{lx * 0.92, 0.82, fz * 0.45}, 0.034, 8)
		}
		mlthAddBox(mats.body, lx-0.03, 0.24, -0.22, lx+0.03, 0.28, 0.22)
	}
	mlthAddBox(mats.body, -0.68, 0.26, -0.18, 0.68, 0.29, 0.18) // lower tool shelf

	// Open twin-rail cast-iron bed.
	mlthAddBox(mats.body, -0.78, 0.82, -0.11, 0.78, 0.90, -0.04)
	mlthAddBox(mats.body, -0.78, 0.82, 0.04, 0.78, 0.90, 0.11)
	mlthAddBox(mats.steel, -0.78, 0.90, -0.11, 0.78, 0.92, -0.045)
	mlthAddBox(mats.steel, -0.78, 0.90, 0.045, 0.78, 0.92, 0.11)
	// End bridges connecting twin rails.
	mlthAddBox(mats.body, -0.78, 0.82, -0.11, -0.66, 0.90, 0.11)
	mlthAddBox(mats.body, 0.66, 0.82, -0.11, 0.78, 0.90, 0.11)

	// Compact woodturning headstock with outboard handwheel & spur drive center.
	mlthAddBox(mats.body, -0.76, 0.92, -0.13, -0.44, 1.18, 0.13)
	mlthAddBox(mats.safety, -0.64, 0.98, 0.13, -0.56, 1.06, 0.15) // power switch
	mlthAddCylZ(mats.handle, -0.50, 1.04, 0.13, 0.16, 0.020, 0.018, 10)
	// Outboard handwheel on left.
	mlthAddHandwheel(mats, -0.80, spindleY, 0, 0.068, 'x', wheelPhase)
	// Spur drive center.
	mlthAddCylX(mats.chuck, -0.44, -0.35, spindleY, 0, 0.032, 0.024, 14)
	mlthAddCylX(mats.steel, -0.35, -0.31, spindleY, 0, 0.020, 0.008, 12)

	// Tool rest banjo & T-shaped polished steel tool rest bar.
	mlthAddBox(mats.chuck, banjoX-0.07, 0.92, -0.10, banjoX+0.07, 0.96, 0.18)
	mlthAddCylY(mats.chuck, banjoX, 0.14, 0.96, 1.04, 0.022, 0.022, 12)
	mlthAddCylX(mats.steel, banjoX-0.14, banjoX+0.14, 1.045, 0.14, 0.012, 0.012, 12)
	// Banjo eccentric locking handle.
	mlthAddRod(mats.handle, [3]float64{banjoX + 0.05, 0.94, 0.18}, [3]float64{banjoX + 0.14, 0.94, 0.24}, 0.010, 8)

	// Woodturning tailstock.
	mlthAddBox(mats.body, 0.48, 0.92, -0.10, 0.72, 1.00, 0.10)
	mlthAddBox(mats.body, 0.50, 1.00, -0.065, 0.70, 1.12, 0.065)
	mlthAddCylX(mats.steel, 0.42, 0.50, spindleY, 0, 0.022, 0.022, 12)
	mlthAddCylX(mats.steel, 0.37, 0.42, spindleY, 0, 0.006, 0.018, 12)
	mlthAddHandwheel(mats, 0.76, spindleY, 0, 0.068, 'x', wheelPhase+1.2)

	if workpiece {
		// Turned hardwood baluster / table leg spindle with beads and coves.
		profile := [][2]float64{
			{-0.31, 0.044},
			{-0.22, 0.044},
			{-0.18, 0.026},
			{-0.12, 0.048},
			{-0.06, 0.024},
			{0.04, 0.052},
			{0.12, 0.042},
			{0.20, 0.024},
			{0.26, 0.040},
			{0.31, 0.036},
			{0.37, 0.036},
		}
		mlthAddLatheProfileX(mats.workpiece, spindleY, 0, profile, 22)
	}

	if guard {
		// Clear wood-shaving flip shield & rear dust hood scoop.
		mlthAddBox(mats.safety, -0.34, 1.18, -0.11, 0.30, 1.20, 0.13)
		mlthAddBox(mats.glass, -0.32, 1.06, 0.115, 0.28, 1.18, 0.13)
		mlthAddBox(mats.chuck, -0.12, 0.92, -0.24, 0.14, 1.14, -0.13)
	}
}

// mlthBuildBench constructs a compact benchtop mini metal lathe on a steel stand.
func mlthBuildBench(mats *mlthMaterials, rng *mlthRNG, workpiece, guard bool) {
	spindleY := 0.98
	carriageX := rng.rangeF(-0.04, 0.14)
	chuckPhase := rng.rangeF(0, math.Pi*2/3)
	wheelPhase := rng.rangeF(0, math.Pi*2)

	// Compact steel workbench stand (y=0..0.74).
	for _, fx := range []float64{-0.48, 0.48} {
		for _, fz := range []float64{-0.20, 0.20} {
			mlthAddCylY(mats.handle, fx, fz, 0.0, 0.02, 0.026, 0.024, 10)
			mlthAddBox(mats.chuck, fx-0.022, 0.02, fz-0.022, fx+0.022, 0.72, fz+0.022)
		}
	}
	mlthAddBox(mats.body, -0.52, 0.72, -0.24, 0.52, 0.76, 0.24)  // benchtop plate
	mlthAddBox(mats.chuck, -0.46, 0.22, -0.18, 0.46, 0.25, 0.18) // lower shelf

	// Mini chip tray & prismatic bed.
	mlthAddBox(mats.body, -0.46, 0.76, -0.16, 0.46, 0.79, 0.16)
	mlthAddBox(mats.body, -0.44, 0.79, -0.09, 0.44, 0.87, 0.09)
	mlthAddBox(mats.steel, -0.20, 0.87, -0.085, 0.44, 0.895, -0.04)
	mlthAddBox(mats.steel, -0.20, 0.87, 0.04, 0.44, 0.895, 0.085)

	// Mini variable-speed headstock with digital RPM display & E-stop.
	mlthAddBox(mats.body, -0.44, 0.87, -0.11, -0.18, 1.09, 0.11)
	mlthAddBox(mats.handle, -0.40, 0.96, 0.11, -0.24, 1.05, 0.125)
	mlthAddBox(mats.emissive, -0.38, 1.00, 0.125, -0.30, 1.035, 0.13) // RPM LED readout
	mlthAddCylZ(mats.chrome, -0.27, 0.99, 0.125, 0.145, 0.014, 0.012, 10)
	mlthAddBox(mats.safety, -0.42, 0.90, 0.11, -0.36, 0.95, 0.135)

	// Mini 3-jaw chuck.
	mlthAddChuck3Jaw(mats, -0.18, -0.11, spindleY, 0, 0.062, chuckPhase)

	// Leadscrew.
	mlthAddCylX(mats.steel, -0.18, 0.42, 0.835, 0.115, 0.009, 0.009, 10)

	// Mini carriage, cross-slide, and quick-change toolpost.
	mlthAddBox(mats.body, carriageX-0.07, 0.89, -0.10, carriageX+0.07, 0.92, 0.12)
	mlthAddBox(mats.steel, carriageX-0.04, 0.92, -0.06, carriageX+0.04, 0.945, 0.11)
	mlthAddBox(mats.chuck, carriageX-0.025, 0.945, 0.03, carriageX+0.025, 1.01, 0.085)
	mlthAddHandwheel(mats, carriageX-0.04, 0.84, 0.145, 0.036, 'z', wheelPhase)
	mlthAddHandwheel(mats, carriageX, 0.935, 0.14, 0.028, 'z', wheelPhase+1.0)

	// Mini tailstock.
	mlthAddBox(mats.body, 0.24, 0.895, -0.08, 0.40, 0.95, 0.08)
	mlthAddBox(mats.body, 0.26, 0.95, -0.05, 0.39, 1.02, 0.05)
	mlthAddCylX(mats.steel, 0.19, 0.26, spindleY, 0, 0.015, 0.015, 12)
	mlthAddHandwheel(mats, 0.43, spindleY, 0, 0.038, 'x', wheelPhase+2.0)

	if workpiece {
		profile := [][2]float64{
			{-0.11, 0.024},
			{0.02, 0.024},
			{0.03, 0.018},
			{0.19, 0.018},
		}
		mlthAddLatheProfileX(mats.workpiece, spindleY, 0, profile, 18)
	}

	if guard {
		mlthAddBox(mats.body, -0.44, 0.79, -0.16, 0.44, 1.12, -0.145)
		mlthAddBox(mats.safety, -0.20, 1.06, -0.08, -0.09, 1.075, 0.09)
		mlthAddBox(mats.glass, -0.19, 0.94, 0.08, -0.10, 1.06, 0.092)
	}
}

// mlthBuildSciFi constructs a futuristic automated plasma-milling / laser lathe.
func mlthBuildSciFi(mats *mlthMaterials, rng *mlthRNG, workpiece, guard bool) {
	spindleY := 1.08
	emitterX := rng.rangeF(-0.12, 0.22)
	chuckPhase := rng.rangeF(0, math.Pi*2/3)

	// 4 hydraulic stabilizer feet on y=0.
	for _, fx := range []float64{-1.05, 1.05} {
		for _, fz := range []float64{-0.46, 0.46} {
			mlthAddCylY(mats.handle, fx, fz, 0.0, 0.06, 0.085, 0.065, 12)
			mlthAddCylY(mats.chrome, fx, fz, 0.06, 0.16, 0.042, 0.042, 10)
		}
	}

	// Armored lower chassis with glowing cyan floor trim.
	mlthAddBox(mats.body, -1.16, 0.16, -0.52, 1.16, 0.74, 0.52)
	mlthAddBox(mats.emissive, -1.10, 0.22, 0.52, 1.10, 0.26, 0.535)
	mlthAddBox(mats.emissive, -1.10, 0.22, -0.535, 1.10, 0.26, -0.52)
	mlthAddBox(mats.chuck, -0.96, 0.74, -0.34, 0.96, 0.84, 0.34)

	// Dual magnetic-levitation linear rails.
	mlthAddBox(mats.steel, -0.52, 0.84, -0.20, 0.88, 0.90, -0.12)
	mlthAddBox(mats.steel, -0.52, 0.84, 0.12, 0.88, 0.90, 0.20)
	mlthAddBox(mats.emissive, -0.50, 0.86, -0.12, 0.86, 0.885, -0.105)
	mlthAddBox(mats.emissive, -0.50, 0.86, 0.105, 0.86, 0.885, 0.12)

	// Armored plasma-drive headstock core on left.
	mlthAddBox(mats.body, -1.14, 0.74, -0.40, -0.52, 1.46, 0.40)
	mlthAddTorusAxis(mats.emissive, -0.52, spindleY, 0, 0.18, 0.022, 'x', 24, 8)
	mlthAddChuck3Jaw(mats, -0.50, -0.36, spindleY, 0, 0.145, chuckPhase)

	// Overhead gantry frame & plasma/laser machining head carriage.
	mlthAddBox(mats.chuck, -1.04, 1.46, -0.42, -0.88, 1.78, 0.42)
	mlthAddBox(mats.chuck, 0.88, 0.74, -0.42, 1.04, 1.78, 0.42)
	mlthAddBox(mats.body, -1.04, 1.66, -0.38, 1.04, 1.78, -0.14)
	mlthAddBox(mats.steel, -0.88, 1.62, -0.14, 0.88, 1.68, -0.06)

	// Plasma emitter head & glowing machining beam aimed at workpiece.
	mlthAddBox(mats.chuck, emitterX-0.10, 1.46, -0.16, emitterX+0.10, 1.66, 0.08)
	mlthAddCylY(mats.chrome, emitterX, 0, 1.36, 1.46, 0.024, 0.042, 12)
	mlthAddCylY(mats.emissive, emitterX, 0, spindleY+0.04, 1.36, 0.012, 0.016, 10) // plasma beam

	// Articulated robotic loader arm on right.
	mlthAddCylY(mats.chuck, 0.78, 0.24, 0.84, 1.02, 0.065, 0.055, 12)
	mlthAddRod(mats.safety, [3]float64{0.78, 1.02, 0.24}, [3]float64{0.62, 1.34, 0.12}, 0.036, 10)
	mlthAddRod(mats.steel, [3]float64{0.62, 1.34, 0.12}, [3]float64{0.46, 1.18, 0.04}, 0.026, 10)
	// Automated tailstock stabilizer.
	mlthAddBox(mats.body, 0.56, 0.90, -0.16, 0.82, 1.18, 0.16)
	mlthAddCylX(mats.steel, 0.44, 0.56, spindleY, 0, 0.036, 0.036, 14)

	// Angled holographic diagnostic console on front-left.
	mlthAddBox(mats.handle, -1.04, 1.04, 0.40, -0.62, 1.36, 0.48)
	mlthAddBox(mats.emissive, -1.00, 1.10, 0.48, -0.66, 1.32, 0.495)

	if workpiece {
		profile := [][2]float64{
			{-0.36, 0.068},
			{-0.18, 0.068},
			{-0.15, 0.052},
			{0.18, 0.052},
			{0.21, 0.064},
			{0.34, 0.064},
			{0.36, 0.042},
			{0.44, 0.042},
		}
		mlthAddLatheProfileX(mats.workpiece, spindleY, 0, profile, 24)
		// Glowing plasma cut ring at emitter X.
		mlthAddTorusAxis(mats.emissive, emitterX, spindleY, 0, 0.056, 0.008, 'x', 20, 6)
	}

	if guard {
		// Armored safety containment canopy ribs & tinted shield.
		mlthAddBox(mats.safety, -0.52, 1.56, 0.34, 0.56, 1.64, 0.40)
		mlthAddBox(mats.safety, -0.52, 0.84, 0.36, -0.46, 1.62, 0.42)
		mlthAddBox(mats.safety, 0.50, 0.84, 0.36, 0.56, 1.62, 0.42)
		mlthAddBox(mats.glass, -0.46, 0.88, 0.37, 0.50, 1.56, 0.395)
	}
}
