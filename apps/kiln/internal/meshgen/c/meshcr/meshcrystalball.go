package meshcr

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

const (
	mcrbDefaultPreset = "oracle"
	mcrbDefaultScale  = 1.0
	mcrbDefaultGlow   = true
	mcrbDefaultColor  = "violet"
	mcrbDefaultRings  = false
	mcrbDefaultSeed   = int64(1)
)

var MeshcrystalballCommand = &clikit.Command{
	Name:    "meshcrystalball",
	Summary: "Generate procedural fortune-teller crystal ball, wizard pedestal, arcane conduit, and tarot centerpiece GLBs",
	Define:  mcrbDefine,
}

type mcrbOptions struct {
	preset   string
	scale    float64
	glow     bool
	color    string
	rings    bool
	ringsSet bool
	finish   string
	seed     int64
}

type mcrbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Glow      bool       `json:"glow"`
	Color     string     `json:"color"`
	Rings     bool       `json:"rings"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrbResult struct {
	clikit.Result
	mcrbReport
}

func mcrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		glow    bool
		color   string
		rings   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcrbDefaultPreset, "crystal ball `style`: oracle, pedestal, fortune, gothic, conduit, or tripod")
	fs.Float64Var(&scale, "scale", mcrbDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&glow, "lit", mcrbDefaultGlow, "include emissive inner swirling arcane core and rune accents")
	fs.StringVar(&color, "color", mcrbDefaultColor, "arcane glow and crystal tint `color`: violet, cyan, emerald, amber, or crimson")
	fs.BoolVar(&rings, "rings", mcrbDefaultRings, "include floating concentric brass astrolabe rings (enabled by default for pedestal)")
	fs.StringVar(&finish, "finish", "", "stand material `finish`: brass, silver, iron, gold, or stone (default: style finish)")
	fs.Int64Var(&seed, "seed", mcrbDefaultSeed, "deterministic PRNG `seed` for nebula swirls, card scatter, and wax drips")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crystalball takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crystalball needs -o <output.glb>")
		}

		ringsSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "rings" {
				ringsSet = true
			}
		})

		opts, err := mcrbNormalizeOptions(mcrbOptions{
			preset:   preset,
			scale:    scale,
			glow:     glow,
			color:    color,
			rings:    rings,
			ringsSet: ringsSet,
			finish:   finish,
			seed:     seed,
		})
		if err != nil {
			return clikit.Usagef("%s", err.Error())
		}

		rep, err := mcrbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcrystalball"},
			mcrbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, finish=%s, glow=%t, rings=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Finish, rep.Glow, rep.Rings, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcrbNormalizeOptions(opts mcrbOptions) (mcrbOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.preset))
	if preset == "" {
		preset = mcrbDefaultPreset
	}
	switch preset {
	case "oracle", "pedestal", "fortune", "gothic", "conduit", "tripod":
	default:
		return mcrbOptions{}, fmt.Errorf("-style must be oracle, pedestal, fortune, gothic, conduit, or tripod, got %q", opts.preset)
	}

	if math.IsNaN(opts.scale) || math.IsInf(opts.scale, 0) || opts.scale <= 0 {
		return mcrbOptions{}, fmt.Errorf("-scale must be finite and > 0, got %v", opts.scale)
	}

	color := strings.ToLower(strings.TrimSpace(opts.color))
	if color == "" {
		color = mcrbDefaultColor
	}
	switch color {
	case "violet", "cyan", "emerald", "amber", "crimson":
	default:
		return mcrbOptions{}, fmt.Errorf("-color must be violet, cyan, emerald, amber, or crimson, got %q", opts.color)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.finish))
	if finish == "" {
		finish = mcrbDefaultFinishForPreset(preset)
	}
	switch finish {
	case "brass", "silver", "iron", "gold", "stone":
	default:
		return mcrbOptions{}, fmt.Errorf("-finish must be brass, silver, iron, gold, or stone, got %q", opts.finish)
	}

	rings := opts.rings
	if !opts.ringsSet && preset == "pedestal" {
		rings = true
	}

	return mcrbOptions{
		preset:   preset,
		scale:    opts.scale,
		glow:     opts.glow,
		color:    color,
		rings:    rings,
		ringsSet: true,
		finish:   finish,
		seed:     opts.seed,
	}, nil
}

func mcrbDefaultFinishForPreset(preset string) string {
	switch preset {
	case "pedestal":
		return "stone"
	case "gothic":
		return "iron"
	case "tripod":
		return "gold"
	default:
		return "brass"
	}
}

// mcrbRNG is a deterministic SplitMix64 generator.
type mcrbRNG struct {
	state uint64
}

func mcrbNewRNG(seed int64) *mcrbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcrbRNG{state: s}
}

func (r *mcrbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mcrbRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// mcrbSubmesh accumulates indexed triangles with unit normals and UVs.
type mcrbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcrbSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, c, b, a, d, c)
}

func (m *mcrbSubmesh) empty() bool {
	return len(m.positions) == 0 || len(m.indices) == 0
}

type mcrbColorPalette struct {
	crystalTint [3]float64
	coreColor   [3]float64
	velvetColor [3]float64
}

func mcrbColorForName(name string) mcrbColorPalette {
	switch name {
	case "cyan":
		return mcrbColorPalette{
			crystalTint: [3]float64{0.68, 0.93, 1.00},
			coreColor:   [3]float64{0.10, 0.85, 0.98},
			velvetColor: [3]float64{0.05, 0.14, 0.24},
		}
	case "emerald":
		return mcrbColorPalette{
			crystalTint: [3]float64{0.68, 0.98, 0.80},
			coreColor:   [3]float64{0.08, 0.90, 0.42},
			velvetColor: [3]float64{0.05, 0.19, 0.11},
		}
	case "amber":
		return mcrbColorPalette{
			crystalTint: [3]float64{1.00, 0.89, 0.65},
			coreColor:   [3]float64{0.98, 0.62, 0.10},
			velvetColor: [3]float64{0.24, 0.08, 0.05},
		}
	case "crimson":
		return mcrbColorPalette{
			crystalTint: [3]float64{0.98, 0.64, 0.72},
			coreColor:   [3]float64{0.94, 0.12, 0.22},
			velvetColor: [3]float64{0.26, 0.03, 0.07},
		}
	default: // violet
		return mcrbColorPalette{
			crystalTint: [3]float64{0.82, 0.72, 1.00},
			coreColor:   [3]float64{0.58, 0.22, 0.98},
			velvetColor: [3]float64{0.18, 0.05, 0.24},
		}
	}
}

type mcrbFinishSpec struct {
	baseColor [3]float64
	metallic  float32
	roughness float32
	trimColor [3]float64
	trimMetal float32
	trimRough float32
}

func mcrbFinishForName(name string) mcrbFinishSpec {
	switch name {
	case "silver":
		return mcrbFinishSpec{
			baseColor: [3]float64{0.76, 0.79, 0.83},
			metallic:  0.92,
			roughness: 0.22,
			trimColor: [3]float64{0.88, 0.80, 0.56},
			trimMetal: 0.94,
			trimRough: 0.20,
		}
	case "iron":
		return mcrbFinishSpec{
			baseColor: [3]float64{0.14, 0.15, 0.17},
			metallic:  0.80,
			roughness: 0.44,
			trimColor: [3]float64{0.46, 0.48, 0.52},
			trimMetal: 0.86,
			trimRough: 0.32,
		}
	case "gold":
		return mcrbFinishSpec{
			baseColor: [3]float64{0.88, 0.66, 0.19},
			metallic:  0.94,
			roughness: 0.20,
			trimColor: [3]float64{0.68, 0.46, 0.15},
			trimMetal: 0.90,
			trimRough: 0.28,
		}
	case "stone":
		return mcrbFinishSpec{
			baseColor: [3]float64{0.34, 0.33, 0.31},
			metallic:  0.04,
			roughness: 0.82,
			trimColor: [3]float64{0.82, 0.62, 0.22},
			trimMetal: 0.92,
			trimRough: 0.24,
		}
	default: // brass
		return mcrbFinishSpec{
			baseColor: [3]float64{0.72, 0.52, 0.21},
			metallic:  0.88,
			roughness: 0.28,
			trimColor: [3]float64{0.86, 0.68, 0.30},
			trimMetal: 0.92,
			trimRough: 0.22,
		}
	}
}

type mcrbSceneMeshes struct {
	crystal   *mcrbSubmesh
	core      *mcrbSubmesh
	stand     *mcrbSubmesh
	trim      *mcrbSubmesh
	velvet    *mcrbSubmesh
	parchment *mcrbSubmesh
	flame     *mcrbSubmesh
}

func mcrbNewSceneMeshes() *mcrbSceneMeshes {
	return &mcrbSceneMeshes{
		crystal:   &mcrbSubmesh{},
		core:      &mcrbSubmesh{},
		stand:     &mcrbSubmesh{},
		trim:      &mcrbSubmesh{},
		velvet:    &mcrbSubmesh{},
		parchment: &mcrbSubmesh{},
		flame:     &mcrbSubmesh{},
	}
}

func (s *mcrbSceneMeshes) all() []*mcrbSubmesh {
	return []*mcrbSubmesh{s.crystal, s.core, s.stand, s.trim, s.velvet, s.parchment, s.flame}
}

func mcrbBuild(opts mcrbOptions) (*scenemodel.Built, mcrbReport, error) {
	cfg, err := mcrbNormalizeOptions(opts)
	if err != nil {
		return nil, mcrbReport{}, err
	}

	meshes := mcrbNewSceneMeshes()
	rng := mcrbNewRNG(cfg.seed)

	var orbCenter [3]float64
	var orbRadius float64

	switch cfg.preset {
	case "oracle":
		orbCenter, orbRadius = mcrbBuildOracle(meshes, cfg, rng)
	case "pedestal":
		orbCenter, orbRadius = mcrbBuildPedestal(meshes, cfg, rng)
	case "fortune":
		orbCenter, orbRadius = mcrbBuildFortune(meshes, cfg, rng)
	case "gothic":
		orbCenter, orbRadius = mcrbBuildGothic(meshes, cfg, rng)
	case "conduit":
		orbCenter, orbRadius = mcrbBuildConduit(meshes, cfg, rng)
	case "tripod":
		orbCenter, orbRadius = mcrbBuildTripod(meshes, cfg, rng)
	}

	// Build crystal sphere.
	mcrbAddSphere(meshes.crystal, orbCenter[0], orbCenter[1], orbCenter[2], orbRadius, orbRadius, orbRadius, 24, 36)

	// Build inner swirling arcane core when glow is enabled.
	if cfg.glow {
		mcrbAddNebulaCore(meshes.core, orbCenter[0], orbCenter[1], orbCenter[2], orbRadius, rng)
	}

	// Build floating concentric brass astrolabe rings when enabled.
	if cfg.rings {
		mcrbAddAstrolabeRings(meshes.trim, meshes.stand, orbCenter[0], orbCenter[1], orbCenter[2], orbRadius, rng)
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range meshes.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shiftY := float32(-minY)
		sc := float32(cfg.scale)
		for _, sub := range meshes.all() {
			for i := range sub.positions {
				sub.positions[i].X *= sc
				sub.positions[i].Y = (sub.positions[i].Y + shiftY) * sc
				sub.positions[i].Z *= sc
			}
		}
	}

	pal := mcrbColorForName(cfg.color)
	fin := mcrbFinishForName(cfg.finish)

	crystalAlpha := float32(0.36)
	crystalTransmission := float32(0.82)
	crystalRough := float32(0.04)
	crystalRGB := pal.crystalTint
	if cfg.preset == "gothic" {
		// Smoky obsidian scrying orb tinted toward the selected arcane hue.
		crystalAlpha = 0.62
		crystalTransmission = 0.42
		crystalRough = 0.06
		crystalRGB = [3]float64{
			crystalRGB[0]*0.32 + 0.05,
			crystalRGB[1]*0.22 + 0.03,
			crystalRGB[2]*0.34 + 0.06,
		}
	}

	crystalMat := scenemodel.Material{
		Name: "crystal_orb",
		BaseColor: math3d.Vec4{
			X: float32(crystalRGB[0]),
			Y: float32(crystalRGB[1]),
			Z: float32(crystalRGB[2]),
			W: crystalAlpha,
		},
		Metallic:           0.0,
		Roughness:          crystalRough,
		Clearcoat:          1.0,
		ClearcoatRoughness: 0.02,
		Transmission:       crystalTransmission,
		IOR:                1.54,
		AlphaMode:          render3d.AlphaBlend,
	}

	coreMat := scenemodel.Material{
		Name: "arcane_core",
		BaseColor: math3d.Vec4{
			X: float32(pal.coreColor[0]),
			Y: float32(pal.coreColor[1]),
			Z: float32(pal.coreColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(pal.coreColor[0]) * 2.5,
			Y: float32(pal.coreColor[1]) * 2.5,
			Z: float32(pal.coreColor[2]) * 2.5,
		},
		Metallic:  0.05,
		Roughness: 0.16,
	}

	standMat := scenemodel.Material{
		Name: "stand_" + cfg.finish,
		BaseColor: math3d.Vec4{
			X: float32(fin.baseColor[0]),
			Y: float32(fin.baseColor[1]),
			Z: float32(fin.baseColor[2]),
			W: 1.0,
		},
		Metallic:  fin.metallic,
		Roughness: fin.roughness,
	}

	trimMat := scenemodel.Material{
		Name: "ornament_trim",
		BaseColor: math3d.Vec4{
			X: float32(fin.trimColor[0]),
			Y: float32(fin.trimColor[1]),
			Z: float32(fin.trimColor[2]),
			W: 1.0,
		},
		Metallic:  fin.trimMetal,
		Roughness: fin.trimRough,
	}

	velvetMat := scenemodel.Material{
		Name: "velvet_drape",
		BaseColor: math3d.Vec4{
			X: float32(pal.velvetColor[0]),
			Y: float32(pal.velvetColor[1]),
			Z: float32(pal.velvetColor[2]),
			W: 1.0,
		},
		Metallic:  0.02,
		Roughness: 0.88,
		Sheen: render3d.SheenFeature{
			Color: [3]float32{
				float32(math.Min(1.0, pal.velvetColor[0]*2.4+0.15)),
				float32(math.Min(1.0, pal.velvetColor[1]*2.4+0.12)),
				float32(math.Min(1.0, pal.velvetColor[2]*2.4+0.18)),
			},
			Roughness: 0.52,
		},
	}

	parchmentMat := scenemodel.Material{
		Name: "parchment_wax",
		BaseColor: math3d.Vec4{
			X: 0.86,
			Y: 0.80,
			Z: 0.66,
			W: 1.0,
		},
		Metallic:  0.0,
		Roughness: 0.68,
	}

	flameMat := scenemodel.Material{
		Name: "candle_flame",
		BaseColor: math3d.Vec4{
			X: 1.0,
			Y: 0.78,
			Z: 0.25,
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: 3.2,
			Y: 1.9,
			Z: 0.45,
		},
		Metallic:  0.0,
		Roughness: 0.14,
	}

	type mcrbSlot struct {
		sub *mcrbSubmesh
		mat scenemodel.Material
	}
	slots := []mcrbSlot{
		{meshes.stand, standMat},
		{meshes.trim, trimMat},
		{meshes.velvet, velvetMat},
		{meshes.parchment, parchmentMat},
		{meshes.flame, flameMat},
		{meshes.core, coreMat},
		{meshes.crystal, crystalMat},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if sl.sub.empty() {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("crystal_ball")
	if err := root.AddChild(node); err != nil {
		return nil, mcrbReport{}, fmt.Errorf("gen mesh crystalball: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crystal_ball": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "crystal_ball",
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

	rep := mcrbReport{
		Preset:    cfg.preset,
		Scale:     cfg.scale,
		Glow:      cfg.glow,
		Color:     cfg.color,
		Rings:     cfg.rings,
		Finish:    cfg.finish,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcrbCleanVec3(bMin),
		BoundsMax: mcrbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrbWriteGLB(outPath string, opts mcrbOptions) (mcrbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrbReport{}, errors.New("gen mesh crystalball: output path is required")
	}

	built, rep, err := mcrbBuild(opts)
	if err != nil {
		return mcrbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrbReport{}, fmt.Errorf("gen mesh crystalball: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrbReport{}, fmt.Errorf("gen mesh crystalball: mkdir: %w", err)
	}
	if err := mcrbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrbReport{}, fmt.Errorf("gen mesh crystalball: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mcrbBuildOracle builds a polished translucent crystal scrying orb cradled by
// 3 curved bronze dragon-claw prongs on an ornate tiered brass pedestal.
func mcrbBuildOracle(m *mcrbSceneMeshes, cfg mcrbOptions, rng *mcrbRNG) ([3]float64, float64) {
	// Tiered ornate pedestal profile (r, y).
	profile := [][2]float64{
		{0.128, 0.000},
		{0.130, 0.012},
		{0.118, 0.022},
		{0.112, 0.036},
		{0.094, 0.050},
		{0.088, 0.062},
		{0.060, 0.078},
		{0.052, 0.096},
		{0.066, 0.114},
		{0.058, 0.128},
		{0.082, 0.144},
		{0.092, 0.156},
		{0.084, 0.162},
		{0.068, 0.152},
	}
	mcrbAddLathe(m.stand, profile, 32, true, true)

	// Gilded collar rings and base perimeter studs.
	mcrbAddTorus(m.trim, 0, 0.036, 0, 0.114, 0.0065, 32, 10, 0, 0, 0)
	mcrbAddTorus(m.trim, 0, 0.114, 0, 0.068, 0.006, 28, 10, 0, 0, 0)
	mcrbAddTorus(m.trim, 0, 0.154, 0, 0.090, 0.0055, 32, 10, 0, 0, 0)
	for i := 0; i < 9; i++ {
		ang := float64(i) * 2.0 * math.Pi / 9.0
		sx := 0.118 * math.Cos(ang)
		sz := 0.118 * math.Sin(ang)
		mcrbAddSphere(m.trim, sx, 0.022, sz, 0.007, 0.006, 0.007, 8, 10)
	}

	// Velvet cushion seat inside the top cup.
	velvetProfile := [][2]float64{
		{0.072, 0.148},
		{0.076, 0.158},
		{0.062, 0.166},
		{0.034, 0.162},
		{0.005, 0.158},
	}
	mcrbAddLathe(m.velvet, velvetProfile, 24, false, true)

	orbY := 0.278
	orbR := 0.125

	// 3 curved dragon-claw prongs spaced 120 degrees apart.
	for i := 0; i < 3; i++ {
		baseAng := float64(i)*2.0*math.Pi/3.0 + rng.rangeF(-0.04, 0.04)
		ca, sa := math.Cos(baseAng), math.Sin(baseAng)

		// Main dragon leg/claw arm sweeping up and hugging the crystal.
		pts := [][3]float64{
			{0.074 * ca, 0.132, 0.074 * sa},
			{0.112 * ca, 0.158, 0.112 * sa},
			{0.138 * ca, 0.202, 0.138 * sa},
			{0.142 * ca, 0.252, 0.142 * sa},
			{0.134 * ca, 0.296, 0.134 * sa},
			{0.118 * ca, 0.326, 0.118 * sa},
		}
		radii := []float64{0.015, 0.013, 0.011, 0.0095, 0.007, 0.003}
		mcrbAddTube(m.stand, pts, radii, 10, true, true)

		// Knuckle collar band mid-claw.
		mcrbAddSphere(m.trim, 0.136*ca, 0.205, 0.136*sa, 0.014, 0.012, 0.014, 8, 10)

		// Two flanking dragon side-talons gripping the lower hemisphere.
		for _, side := range []float64{-1.0, 1.0} {
			sAng := baseAng + side*0.24
			cs, ss := math.Cos(sAng), math.Sin(sAng)
			tPts := [][3]float64{
				{0.128 * ca, 0.215, 0.128 * sa},
				{0.134 * cs, 0.244, 0.134 * ss},
				{0.131 * cs, 0.278, 0.131 * ss},
				{0.122 * cs, 0.302, 0.122 * ss},
			}
			tRadii := []float64{0.008, 0.007, 0.0055, 0.0025}
			mcrbAddTube(m.trim, tPts, tRadii, 8, true, true)
		}
	}

	return [3]float64{0, orbY, 0}, orbR
}

// mcrbBuildPedestal builds a tall wizard-tower carved stone and gilded column
// topped with a grand glowing arcane crystal sphere and hovering brass rings.
func mcrbBuildPedestal(m *mcrbSceneMeshes, cfg mcrbOptions, rng *mcrbRNG) ([3]float64, float64) {
	// Stepped octagonal stone plinth.
	mcrbAddCylinder(m.stand, 0, 0.00, 0, 0, 0.075, 0, 0.32, 0.31, 8, true, true)
	mcrbAddCylinder(m.stand, 0, 0.075, 0, 0, 0.155, 0, 0.26, 0.24, 8, true, true)
	mcrbAddTorus(m.trim, 0, 0.155, 0, 0.235, 0.014, 32, 10, 0, 0, 0)

	// Carved column shaft with molded base and upper necking.
	colProfile := [][2]float64{
		{0.215, 0.155},
		{0.185, 0.205},
		{0.162, 0.260},
		{0.152, 0.560},
		{0.146, 0.880},
		{0.168, 0.945},
		{0.154, 0.990},
		{0.215, 1.055},
		{0.245, 1.115},
		{0.230, 1.145},
		{0.170, 1.135},
	}
	mcrbAddLathe(m.stand, colProfile, 24, true, true)

	// 8 vertical stone flutes/ribs around the column shaft.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		mcrbAddCylinder(m.stand, 0.158*ca, 0.24, 0.158*sa, 0.148*ca, 0.90, 0.148*sa, 0.020, 0.018, 8, true, true)
	}

	// Gilded bands around the column and capital.
	mcrbAddTorus(m.trim, 0, 0.265, 0, 0.168, 0.011, 32, 10, 0, 0, 0)
	mcrbAddTorus(m.trim, 0, 0.945, 0, 0.172, 0.011, 32, 10, 0, 0, 0)
	mcrbAddTorus(m.trim, 0, 1.115, 0, 0.244, 0.012, 32, 10, 0, 0, 0)

	// Optional glowing inlaid rune plaques around upper shaft.
	if cfg.glow {
		for i := 0; i < 8; i++ {
			ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			mcrbAddBox(m.core, 0.156*ca, 0.72, 0.156*sa, 0.012, 0.11, 0.024, 0, -ang, 0)
		}
	}

	orbY := 1.335
	orbR := 0.195

	// 4 gilded corner cradle brackets rising from the capital to hold the sphere.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0 + rng.rangeF(-0.02, 0.02)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := [][3]float64{
			{0.195 * ca, 1.095, 0.195 * sa},
			{0.232 * ca, 1.165, 0.232 * sa},
			{0.228 * ca, 1.245, 0.228 * sa},
			{0.205 * ca, 1.305, 0.205 * sa},
		}
		radii := []float64{0.022, 0.018, 0.014, 0.008}
		mcrbAddTube(m.trim, pts, radii, 10, true, true)
		mcrbAddSphere(m.trim, 0.230*ca, 1.170, 0.230*sa, 0.020, 0.020, 0.020, 8, 10)
	}

	return [3]float64{0, orbY, 0}, orbR
}

// mcrbBuildFortune builds a carnival/parlor velvet-draped round tabletop cushion
// supporting a crystal ball surrounded by fanned tarot cards and tapered candles.
func mcrbBuildFortune(m *mcrbSceneMeshes, cfg mcrbOptions, rng *mcrbRNG) ([3]float64, float64) {
	// Round draped parlor tabletop cloth with organic scalloped rim.
	mcrbAddDrapedDisk(m.velvet, 0.255, 0.024, 48, rng)
	mcrbAddTorus(m.trim, 0, 0.018, 0, 0.254, 0.005, 48, 8, 0, 0, 0)

	// Plump tufted velvet cushion supporting the orb.
	cushionProfile := [][2]float64{
		{0.118, 0.022},
		{0.132, 0.042},
		{0.128, 0.072},
		{0.108, 0.094},
		{0.078, 0.098},
		{0.045, 0.090},
		{0.005, 0.086},
	}
	mcrbAddLathe(m.velvet, cushionProfile, 32, true, true)

	// Braided brass piping ring and 4 corner tassels around the cushion.
	mcrbAddTorus(m.trim, 0, 0.058, 0, 0.132, 0.006, 32, 8, 0, 0, 0)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		mcrbAddSphere(m.trim, 0.138*ca, 0.048, 0.138*sa, 0.011, 0.011, 0.011, 8, 10)
		mcrbAddCylinder(m.trim, 0.142*ca, 0.044, 0.142*sa, 0.156*ca, 0.024, 0.156*sa, 0.007, 0.012, 8, true, true)
	}

	// Low scalloped brass cradle ring on top of the cushion.
	mcrbAddTorus(m.stand, 0, 0.096, 0, 0.072, 0.009, 28, 10, 0, 0, 0)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		mcrbAddSphere(m.trim, 0.076*ca, 0.104, 0.076*sa, 0.008, 0.011, 0.008, 8, 10)
	}

	// 5 fanned tarot cards laid out on the front tabletop arc (+Z side).
	for i := 0; i < 5; i++ {
		t := float64(i-2) / 2.0
		ang := math.Pi/2.0 + t*0.58 + rng.rangeF(-0.03, 0.03)
		dist := 0.175 + math.Abs(t)*0.012 + rng.rangeF(-0.004, 0.004)
		cx := dist * math.Cos(ang)
		cz := dist * math.Sin(ang)
		cy := 0.028 + float64(i)*0.0018
		yaw := -ang + math.Pi/2.0 + rng.rangeF(-0.06, 0.06)
		// Card body.
		mcrbAddBox(m.parchment, cx, cy, cz, 0.044, 0.003, 0.072, 0, yaw, 0)
		// Gilded card inlay frame.
		mcrbAddBox(m.trim, cx, cy+0.0016, cz, 0.034, 0.0012, 0.058, 0, yaw, 0)
	}

	// 3 tapered beeswax candles in brass saucer holders along the rear arc (-Z side).
	candleSpecs := []struct {
		ang    float64
		dist   float64
		height float64
		rad    float64
	}{
		{-math.Pi * 0.72, 0.185, 0.135, 0.014},
		{-math.Pi * 0.50, 0.195, 0.165, 0.015},
		{-math.Pi * 0.28, 0.185, 0.115, 0.013},
	}
	for _, cs := range candleSpecs {
		ang := cs.ang + rng.rangeF(-0.05, 0.05)
		cx := cs.dist * math.Cos(ang)
		cz := cs.dist * math.Sin(ang)
		baseY := 0.024

		// Brass saucer holder.
		mcrbAddCylinder(m.stand, cx, baseY, cz, cx, baseY+0.008, cz, 0.028, 0.032, 16, true, true)
		mcrbAddCylinder(m.stand, cx, baseY+0.008, cz, cx, baseY+0.020, cz, 0.018, 0.017, 14, true, true)

		// Tapered beeswax candle shaft.
		topY := baseY + 0.016 + cs.height
		mcrbAddCylinder(m.parchment, cx, baseY+0.016, cz, cx, topY, cz, cs.rad, cs.rad*0.76, 14, true, true)

		// Small organic wax drip bead.
		dripAng := rng.rangeF(0, 2*math.Pi)
		dripLen := rng.rangeF(0.02, 0.045)
		dx := cx + cs.rad*0.82*math.Cos(dripAng)
		dz := cz + cs.rad*0.82*math.Sin(dripAng)
		mcrbAddCylinder(m.parchment, dx, topY-0.004, dz, dx, topY-dripLen, dz, 0.0032, 0.0042, 6, true, true)

		// Wick and warm glowing flame teardrop.
		mcrbAddCylinder(m.stand, cx, topY, cz, cx, topY+0.008, cz, 0.0014, 0.0010, 6, false, true)
		mcrbAddSphere(m.flame, cx, topY+0.020, cz, 0.007, 0.016, 0.007, 10, 12)
	}

	orbY := 0.205
	orbR := 0.108
	return [3]float64{0, orbY, 0}, orbR
}

// mcrbBuildGothic builds a dark wrought-iron crescent-moon cradle holding a deep
// smoky obsidian scrying orb.
func mcrbBuildGothic(m *mcrbSceneMeshes, cfg mcrbOptions, rng *mcrbRNG) ([3]float64, float64) {
	// Pointed gothic tiered wrought-iron base.
	baseProfile := [][2]float64{
		{0.125, 0.000},
		{0.118, 0.018},
		{0.095, 0.032},
		{0.088, 0.052},
		{0.062, 0.072},
		{0.046, 0.096},
		{0.056, 0.112},
		{0.038, 0.120},
	}
	mcrbAddLathe(m.stand, baseProfile, 8, true, true)

	// 4 gothic arched buttress ribs with pointed finials around the foot.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		ribPts := [][3]float64{
			{0.122 * ca, 0.008, 0.122 * sa},
			{0.108 * ca, 0.048, 0.108 * sa},
			{0.068 * ca, 0.088, 0.068 * sa},
			{0.046 * ca, 0.114, 0.046 * sa},
		}
		mcrbAddTube(m.stand, ribPts, []float64{0.011, 0.010, 0.008, 0.007}, 8, true, true)
		mcrbAddCylinder(m.trim, 0.120*ca, 0.014, 0.120*sa, 0.120*ca, 0.046, 0.120*sa, 0.009, 0.001, 6, true, true)
	}

	orbY := 0.275
	orbR := 0.124

	// Sweeping crescent-moon wrought-iron cradle in the XY plane around the orb.
	crescentR := orbR + 0.036
	const segs = 28
	startAng := -math.Pi * 0.72
	endAng := math.Pi * 0.54
	cPts := make([][3]float64, segs+1)
	cRadii := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := startAng + u*(endAng-startAng)
		cPts[i] = [3]float64{
			crescentR * math.Cos(ang),
			orbY + crescentR*math.Sin(ang),
			0,
		}
		// Thickest near the bottom-right belly, tapering to sharp crescent horns.
		taper := math.Sin(u * math.Pi)
		cRadii[i] = 0.004 + 0.022*math.Pow(taper, 0.75)
	}
	mcrbAddTube(m.stand, cPts, cRadii, 12, true, true)

	// Forged collar bands and inner gothic filigree scrolls.
	for _, u := range []float64{0.25, 0.50, 0.75} {
		ang := startAng + u*(endAng-startAng)
		bx := crescentR * math.Cos(ang)
		by := orbY + crescentR*math.Sin(ang)
		mcrbAddSphere(m.trim, bx, by, 0, 0.020, 0.020, 0.020, 8, 10)
	}

	// Lower crescent support cradle cup connecting the pedestal neck to the orb.
	mcrbAddTorus(m.trim, 0, orbY-orbR-0.004, 0, 0.056, 0.008, 24, 10, 0, 0, 0)
	for _, side := range []float64{-1.0, 1.0} {
		scrollPts := [][3]float64{
			{0, 0.112, 0.032 * side},
			{0.024 * side, 0.132, 0.058 * side},
			{0.012 * side, 0.162, 0.072 * side},
			{0, 0.184, 0.054 * side},
		}
		mcrbAddTube(m.trim, scrollPts, []float64{0.007, 0.006, 0.005, 0.003}, 8, true, true)
	}
	_ = rng

	return [3]float64{0, orbY, 0}, orbR
}

// mcrbBuildConduit builds a floating arcane crystal focus orb suspended between
// upper and lower runic brass prongs inside an open frame.
func mcrbBuildConduit(m *mcrbSceneMeshes, cfg mcrbOptions, rng *mcrbRNG) ([3]float64, float64) {
	// Heavy stepped octagonal runic base.
	mcrbAddCylinder(m.stand, 0, 0.000, 0, 0, 0.042, 0, 0.168, 0.156, 8, true, true)
	mcrbAddCylinder(m.stand, 0, 0.042, 0, 0, 0.078, 0, 0.128, 0.114, 8, true, true)
	mcrbAddTorus(m.trim, 0, 0.078, 0, 0.112, 0.007, 32, 10, 0, 0, 0)

	// Glowing inlaid rune ring on the base deck when glow is enabled.
	if cfg.glow {
		mcrbAddTorus(m.core, 0, 0.080, 0, 0.082, 0.0045, 32, 8, 0, 0, 0)
	}

	orbY := 0.345
	orbR := 0.112

	// 4 lower curved runic prongs pointing upward toward the levitating orb.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + rng.rangeF(-0.02, 0.02)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := [][3]float64{
			{0.095 * ca, 0.072, 0.095 * sa},
			{0.105 * ca, 0.130, 0.105 * sa},
			{0.082 * ca, 0.186, 0.082 * sa},
			{0.048 * ca, 0.214, 0.048 * sa},
		}
		mcrbAddTube(m.stand, pts, []float64{0.014, 0.011, 0.008, 0.003}, 8, true, true)
		mcrbAddSphere(m.trim, 0.104*ca, 0.132, 0.104*sa, 0.013, 0.013, 0.013, 8, 10)
	}

	// 4 outer arched conduit frame ribs carrying the upper crown above the orb.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		ribPts := [][3]float64{
			{0.145 * ca, 0.040, 0.145 * sa},
			{0.192 * ca, 0.175, 0.192 * sa},
			{0.202 * ca, 0.345, 0.202 * sa},
			{0.186 * ca, 0.495, 0.186 * sa},
			{0.105 * ca, 0.560, 0.105 * sa},
		}
		mcrbAddTube(m.stand, ribPts, []float64{0.013, 0.011, 0.010, 0.010, 0.012}, 8, true, true)
		// Runic band node at equator of each rib.
		mcrbAddBox(m.trim, 0.202*ca, 0.345, 0.202*sa, 0.022, 0.042, 0.022, 0, -ang, 0)
	}

	// Upper crown collar and spire finial.
	mcrbAddTorus(m.trim, 0, 0.560, 0, 0.105, 0.011, 32, 10, 0, 0, 0)
	mcrbAddCylinder(m.stand, 0, 0.560, 0, 0, 0.592, 0, 0.068, 0.040, 8, true, true)
	mcrbAddCylinder(m.trim, 0, 0.592, 0, 0, 0.655, 0, 0.022, 0.002, 8, true, true)

	// 4 upper downward-pointing runic prongs framing the top of the floating orb.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := [][3]float64{
			{0.095 * ca, 0.556, 0.095 * sa},
			{0.094 * ca, 0.515, 0.094 * sa},
			{0.072 * ca, 0.486, 0.072 * sa},
			{0.044 * ca, 0.468, 0.044 * sa},
		}
		mcrbAddTube(m.trim, pts, []float64{0.011, 0.009, 0.0065, 0.0025}, 8, true, true)
	}

	return [3]float64{0, orbY, 0}, orbR
}

// mcrbBuildTripod builds an ornate gilded brass zodiac tripod stand holding an
// illuminated crystal globe.
func mcrbBuildTripod(m *mcrbSceneMeshes, cfg mcrbOptions, rng *mcrbRNG) ([3]float64, float64) {
	orbY := 0.320
	orbR := 0.125
	ringY := 0.275
	ringR := 0.150

	// Wide horizontal zodiac ring with 12 raised zodiac plaques.
	mcrbAddTorus(m.stand, 0, ringY, 0, ringR, 0.013, 36, 12, 0, 0, 0)
	mcrbAddTorus(m.trim, 0, ringY+0.008, 0, ringR, 0.004, 36, 8, 0, 0, 0)
	mcrbAddTorus(m.trim, 0, ringY-0.008, 0, ringR, 0.004, 36, 8, 0, 0, 0)

	for i := 0; i < 12; i++ {
		ang := float64(i) * math.Pi / 6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		mcrbAddBox(m.trim, (ringR+0.012)*ca, ringY, (ringR+0.012)*sa, 0.008, 0.018, 0.024, 0, -ang, 0)
	}

	// Lower central decorative finial ring and drop pendant.
	mcrbAddTorus(m.trim, 0, 0.145, 0, 0.068, 0.008, 24, 10, 0, 0, 0)
	mcrbAddSphere(m.trim, 0, 0.145, 0, 0.020, 0.028, 0.020, 10, 12)

	// 3 graceful S-curved tripod legs with scroll feet and inner orb brackets.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + rng.rangeF(-0.02, 0.02)
		ca, sa := math.Cos(ang), math.Sin(ang)

		// S-curved tripod leg from floor foot to zodiac ring.
		legPts := [][3]float64{
			{0.168 * ca, 0.012, 0.168 * sa},
			{0.138 * ca, 0.068, 0.138 * sa},
			{0.074 * ca, 0.145, 0.074 * sa},
			{0.106 * ca, 0.215, 0.106 * sa},
			{0.150 * ca, ringY, 0.150 * sa},
		}
		mcrbAddTube(m.stand, legPts, []float64{0.016, 0.013, 0.011, 0.012, 0.014}, 10, true, true)

		// Scroll foot pad grounded cleanly at y = 0.
		mcrbAddSphere(m.trim, 0.172*ca, 0.012, 0.172*sa, 0.018, 0.012, 0.018, 8, 10)

		// Cross-brace spoke to central pendant.
		mcrbAddCylinder(m.trim, 0.072*ca, 0.145, 0.072*sa, 0, 0.145, 0, 0.006, 0.006, 8, true, true)

		// Inner curved bracket from zodiac ring to lower hemisphere of crystal globe.
		brkPts := [][3]float64{
			{0.146 * ca, ringY, 0.146 * sa},
			{0.122 * ca, ringY - 0.030, 0.122 * sa},
			{0.088 * ca, ringY - 0.042, 0.088 * sa},
			{0.064 * ca, ringY - 0.026, 0.064 * sa},
		}
		mcrbAddTube(m.trim, brkPts, []float64{0.009, 0.008, 0.007, 0.005}, 8, true, true)
	}

	// Small velvet cradle collar beneath the crystal globe.
	mcrbAddTorus(m.velvet, 0, orbY-orbR+0.016, 0, 0.058, 0.009, 24, 10, 0, 0, 0)

	return [3]float64{0, orbY, 0}, orbR
}

// mcrbAddNebulaCore populates the emissive inner swirling arcane core inside
// the crystal sphere.
func mcrbAddNebulaCore(m *mcrbSubmesh, cx, cy, cz, orbR float64, rng *mcrbRNG) {
	// Glowing central nucleus.
	nucR := orbR * 0.24
	mcrbAddSphere(m, cx, cy, cz, nucR*1.05, nucR*0.92, nucR*1.05, 12, 18)

	// 3 intertwined helical swirling nebula ribbons inside the sphere.
	for arm := 0; arm < 3; arm++ {
		phase := float64(arm)*2.0*math.Pi/3.0 + rng.rangeF(0, 0.6)
		tilt := rng.rangeF(-0.55, 0.55)
		ct, st := math.Cos(tilt), math.Sin(tilt)
		const steps = 20
		pts := make([][3]float64, steps+1)
		radii := make([]float64, steps+1)
		for i := 0; i <= steps; i++ {
			u := float64(i) / float64(steps)
			ang := phase + u*2.8*math.Pi
			rad := orbR * (0.18 + 0.48*math.Sin(u*math.Pi))
			lx := rad * math.Cos(ang)
			ly := orbR * (u - 0.5) * 0.85
			lz := rad * math.Sin(ang)
			// Apply arm tilt around X axis.
			ry := ly*ct - lz*st
			rz := ly*st + lz*ct
			pts[i] = [3]float64{cx + lx, cy + ry, cz + rz}
			radii[i] = orbR * (0.018 + 0.055*math.Sin(u*math.Pi))
		}
		mcrbAddTube(m, pts, radii, 7, true, true)
	}

	// Deterministic floating starlight motes suspended inside the crystal.
	for i := 0; i < 10; i++ {
		theta := rng.rangeF(0, 2*math.Pi)
		phi := math.Acos(rng.rangeF(-0.85, 0.85))
		r := orbR * rng.rangeF(0.36, 0.74)
		mx := cx + r*math.Sin(phi)*math.Cos(theta)
		my := cy + r*math.Cos(phi)
		mz := cz + r*math.Sin(phi)*math.Sin(theta)
		mr := orbR * rng.rangeF(0.025, 0.048)
		mcrbAddSphere(m, mx, my, mz, mr, mr, mr, 6, 8)
	}
}

// mcrbAddAstrolabeRings builds floating concentric brass astrolabe rings with
// cardinal studs and planetary beads around the crystal orb.
func mcrbAddAstrolabeRings(ringMesh, beadMesh *mcrbSubmesh, cx, cy, cz, orbR float64, rng *mcrbRNG) {
	specs := []struct {
		rMul       float64
		tubeMul    float64
		rx, ry, rz float64
		beads      int
	}{
		{1.28, 0.042, 0.42, 0.25, 0.18, 4},
		{1.48, 0.036, -0.58, 0.90, -0.32, 6},
		{1.68, 0.030, 0.22, -0.45, 0.72, 4},
	}
	for _, sp := range specs {
		rx := sp.rx + rng.rangeF(-0.08, 0.08)
		ry := sp.ry + rng.rangeF(-0.12, 0.12)
		rz := sp.rz + rng.rangeF(-0.08, 0.08)
		majR := orbR * sp.rMul
		minR := orbR * sp.tubeMul
		mcrbAddTorus(ringMesh, cx, cy, cz, majR, minR, 40, 10, rx, ry, rz)

		for b := 0; b < sp.beads; b++ {
			ang := float64(b) * 2.0 * math.Pi / float64(sp.beads)
			px, py, pz := mcrbRotateEuler(majR*math.Cos(ang), 0, majR*math.Sin(ang), rx, ry, rz)
			br := minR * 1.85
			mcrbAddSphere(beadMesh, cx+px, cy+py, cz+pz, br, br, br, 8, 10)
		}
	}
}

// mcrbAddDrapedDisk builds a round velvet tabletop cloth with gentle organic rim folds.
func mcrbAddDrapedDisk(m *mcrbSubmesh, radius, height float64, segs int, rng *mcrbRNG) {
	phase1 := rng.rangeF(0, 2*math.Pi)
	phase2 := rng.rangeF(0, 2*math.Pi)
	const rings = 5

	ringVerts := make([][]uint32, rings+1)
	for ri := 0; ri <= rings; ri++ {
		rf := float64(ri) / float64(rings)
		r := radius * rf
		ringVerts[ri] = make([]uint32, segs+1)
		for si := 0; si <= segs; si++ {
			ang := float64(si) * 2.0 * math.Pi / float64(segs)
			wave := 0.0
			if ri == rings {
				wave = 0.004 * (math.Sin(ang*7+phase1) + 0.5*math.Cos(ang*11+phase2))
			}
			rr := r + wave
			y := height * (1.0 - 0.12*rf*rf)
			if ri == rings {
				y = 0.008 + 0.003*math.Sin(ang*7+phase1)
			}
			px := rr * math.Cos(ang)
			pz := rr * math.Sin(ang)
			ringVerts[ri][si] = m.addVertex(px, y, pz, 0, 1, 0, 0.5+0.5*rf*math.Cos(ang), 0.5+0.5*rf*math.Sin(ang))
		}
	}
	for ri := 0; ri < rings; ri++ {
		for si := 0; si < segs; si++ {
			a := ringVerts[ri][si]
			b := ringVerts[ri][si+1]
			c := ringVerts[ri+1][si+1]
			d := ringVerts[ri+1][si]
			m.addQuad(a, d, c, b)
		}
	}

	// Skirt edge down to y = 0 and flat bottom cap.
	botVerts := make([]uint32, segs+1)
	for si := 0; si <= segs; si++ {
		ang := float64(si) * 2.0 * math.Pi / float64(segs)
		wave := 0.004 * (math.Sin(ang*7+phase1) + 0.5*math.Cos(ang*11+phase2))
		rr := radius + wave
		px := rr * math.Cos(ang)
		pz := rr * math.Sin(ang)
		botVerts[si] = m.addVertex(px, 0, pz, math.Cos(ang), 0, math.Sin(ang), float64(si)/float64(segs), 0)
	}
	for si := 0; si < segs; si++ {
		m.addQuad(ringVerts[rings][si], botVerts[si], botVerts[si+1], ringVerts[rings][si+1])
	}
	centerBot := m.addVertex(0, 0, 0, 0, -1, 0, 0.5, 0.5)
	for si := 0; si < segs; si++ {
		m.addTri(centerBot, botVerts[si+1], botVerts[si])
	}
}

// mcrbAddLathe revolves a 2D (radius, y) profile around the Y axis.
func mcrbAddLathe(m *mcrbSubmesh, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rows := len(profile)
	grid := make([][]uint32, rows)

	for r := 0; r < rows; r++ {
		rad := profile[r][0]
		y := profile[r][1]

		// Estimate outward normal in the (r, y) plane from neighboring profile segments.
		var dr, dy float64
		switch {
		case r == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case r == rows-1:
			dr = profile[r][0] - profile[r-1][0]
			dy = profile[r][1] - profile[r-1][1]
		default:
			dr = profile[r+1][0] - profile[r-1][0]
			dy = profile[r+1][1] - profile[r-1][1]
		}
		nr := dy
		ny := -dr
		if math.Hypot(nr, ny) < 1e-9 {
			nr, ny = 1, 0
		}

		v := float64(r) / float64(rows-1)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			grid[r][s] = m.addVertex(rad*ca, y, rad*sa, nr*ca, ny, nr*sa, u, v)
		}
	}

	for r := 0; r < rows-1; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r][s+1]
			c := grid[r+1][s+1]
			d := grid[r+1][s]
			m.addQuad(a, b, c, d)
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		y := profile[0][1]
		rad := profile[0][0]
		center := m.addVertex(0, y, 0, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = m.addVertex(rad*ca, y, rad*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(center, ring[s+1], ring[s])
		}
	}

	if capTop && profile[rows-1][0] > 1e-6 {
		y := profile[rows-1][1]
		rad := profile[rows-1][0]
		center := m.addVertex(0, y, 0, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[s] = m.addVertex(rad*ca, y, rad*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(center, ring[s+1], ring[s])
		}
	}
}

// mcrbAddSphere adds a smooth UV ellipsoid centered at (cx, cy, cz).
func mcrbAddSphere(m *mcrbSubmesh, cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 3 {
		return
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			grid[i][j] = m.addVertex(px, py, pz, nx/rx, ny/ry, nz/rz, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				m.addTri(a, d, b)
			}
			if i < stacks-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// mcrbAddTorus adds a smooth torus centered at (cx, cy, cz) rotated by Euler angles.
func mcrbAddTorus(m *mcrbSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, rotX, rotY, rotZ float64) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lx := r * ct
			ly := minorR * sp
			lz := r * st
			lnx := cp * ct
			lny := sp
			lnz := cp * st

			px, py, pz := mcrbRotateEuler(lx, ly, lz, rotX, rotY, rotZ)
			nx, ny, nz := mcrbRotateEuler(lnx, lny, lnz, rotX, rotY, rotZ)
			grid[i][j] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addQuad(a, b, c, d)
		}
	}
}

// mcrbAddTube sweeps a circular cross-section along pts using parallel transport frames.
func mcrbAddTube(m *mcrbSubmesh, pts [][3]float64, radii []float64, radialSegs int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || radialSegs < 3 {
		return
	}

	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var dx, dy, dz float64
		switch {
		case i == 0:
			dx, dy, dz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		case i == n-1:
			dx, dy, dz = pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2]
		default:
			dx, dy, dz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tx, ty, tz := mcrbNormalize3(dx, dy, dz)
		tangents[i] = [3]float64{tx, ty, tz}
	}

	// Build initial frame perpendicular to tangents[0].
	ref := [3]float64{0, 1, 0}
	if math.Abs(tangents[0][1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	nx, ny, nz := mcrbNormalize3(mcrbCross(ref[0], ref[1], ref[2], tangents[0][0], tangents[0][1], tangents[0][2]))
	bx, by, bz := mcrbNormalize3(mcrbCross(tangents[0][0], tangents[0][1], tangents[0][2], nx, ny, nz))

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		t := tangents[i]
		if i > 0 {
			// Project previous normal orthogonal to current tangent.
			dot := nx*t[0] + ny*t[1] + nz*t[2]
			nx, ny, nz = mcrbNormalize3(nx-dot*t[0], ny-dot*t[1], nz-dot*t[2])
			bx, by, bz = mcrbNormalize3(mcrbCross(t[0], t[1], t[2], nx, ny, nz))
		}
		r := radii[i]
		v := float64(i) / float64(n-1)
		rings[i] = make([]uint32, radialSegs+1)
		for s := 0; s <= radialSegs; s++ {
			u := float64(s) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dx := nx*ca + bx*sa
			dy := ny*ca + by*sa
			dz := nz*ca + bz*sa
			rings[i][s] = m.addVertex(
				pts[i][0]+r*dx, pts[i][1]+r*dy, pts[i][2]+r*dz,
				dx, dy, dz,
				u, v,
			)
		}
	}

	for i := 0; i < n-1; i++ {
		for s := 0; s < radialSegs; s++ {
			a := rings[i][s]
			b := rings[i+1][s]
			c := rings[i+1][s+1]
			d := rings[i][s+1]
			m.addQuad(a, b, c, d)
		}
	}

	if capStart && radii[0] > 1e-6 {
		t := tangents[0]
		center := m.addVertex(pts[0][0], pts[0][1], pts[0][2], -t[0], -t[1], -t[2], 0.5, 0.5)
		for s := 0; s < radialSegs; s++ {
			m.addTri(center, rings[0][s+1], rings[0][s])
		}
	}
	if capEnd && radii[n-1] > 1e-6 {
		t := tangents[n-1]
		center := m.addVertex(pts[n-1][0], pts[n-1][1], pts[n-1][2], t[0], t[1], t[2], 0.5, 0.5)
		for s := 0; s < radialSegs; s++ {
			m.addTri(center, rings[n-1][s], rings[n-1][s+1])
		}
	}
}

// mcrbAddCylinder builds a cylinder/frustum from (x0,y0,z0) to (x1,y1,z1).
func mcrbAddCylinder(m *mcrbSubmesh, x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	mcrbAddTube(m, [][3]float64{{x0, y0, z0}, {x1, y1, z1}}, []float64{r0, r1}, segs, cap0, cap1)
}

// mcrbAddBox builds an oriented box centered at (cx, cy, cz) with extents (sx, sy, sz).
func mcrbAddBox(m *mcrbSubmesh, cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := mcrbRotateEuler(f.n[0], f.n[1], f.n[2], rotX, rotY, rotZ)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := mcrbRotateEuler(f.v[i][0], f.v[i][1], f.v[i][2], rotX, rotY, rotZ)
			idx[i] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mcrbRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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
	return x, y, z
}

func mcrbCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mcrbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mcrbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcrystalball-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
