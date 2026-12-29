package authormeshlightmap

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mlibDefaultPreset   = "classical"
	mlibDefaultColumns  = 6
	mlibDefaultSteps    = 6
	mlibDefaultShelves  = 5
	mlibDefaultSegments = 20
	mlibDefaultSeed     = int64(1)

	mlibMinColumns  = 2
	mlibMaxColumns  = 16
	mlibMinSteps    = 1
	mlibMaxSteps    = 20
	mlibMinShelves  = 2
	mlibMaxShelves  = 12
	mlibMinSegments = 8
	mlibMaxSegments = 64
)

// MeshLibraryOptions configures BuildMeshLibrary and WriteMeshLibraryGLB.
type MeshLibraryOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	Columns     int
	Steps       int
	Shelves     int
	Segments    int
	Seed        int64
	StoneColor  string
	RoofColor   string
	WoodColor   string
	GlassColor  string
	AccentColor string
}

// MeshLibraryPresetDefaults returns the default (length, width, height) in meters for a preset.
func MeshLibraryPresetDefaults(preset string) (length, width, height float64) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "gothic":
		return 22.0, 13.0, 10.0
	case "arcane":
		return 16.0, 16.0, 12.0
	case "modern":
		return 24.0, 15.0, 9.5
	case "readingroom":
		return 16.0, 12.0, 8.5
	default: // classical
		return 24.0, 16.0, 10.5
	}
}

// DefaultMeshLibraryOptions returns the default procedural library generator options.
func DefaultMeshLibraryOptions() MeshLibraryOptions {
	l, w, h := MeshLibraryPresetDefaults(mlibDefaultPreset)
	return MeshLibraryOptions{
		Preset:   mlibDefaultPreset,
		Length:   l,
		Width:    w,
		Height:   h,
		Columns:  mlibDefaultColumns,
		Steps:    mlibDefaultSteps,
		Shelves:  mlibDefaultShelves,
		Segments: mlibDefaultSegments,
		Seed:     mlibDefaultSeed,
	}
}

// MeshLibraryReport summarizes a BuildMeshLibrary or WriteMeshLibraryGLB run.
type MeshLibraryReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Columns   int        `json:"columns"`
	Steps     int        `json:"steps"`
	Shelves   int        `json:"shelves"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mlibPalette struct {
	stone  string
	roof   string
	wood   string
	glass  string
	accent string
}

func mlibPresetPalette(preset string) mlibPalette {
	switch preset {
	case "gothic":
		return mlibPalette{
			stone:  "#8b877e",
			roof:   "#3b434d",
			wood:   "#4e3524",
			glass:  "#7aa2be",
			accent: "#d49a45",
		}
	case "arcane":
		return mlibPalette{
			stone:  "#6d6b7a",
			roof:   "#3d4e66",
			wood:   "#4d3126",
			glass:  "#59b8e6",
			accent: "#4ee2ff",
		}
	case "modern":
		return mlibPalette{
			stone:  "#cfc9be",
			roof:   "#3e4247",
			wood:   "#b07b47",
			glass:  "#6fa3bc",
			accent: "#f2c679",
		}
	case "readingroom":
		return mlibPalette{
			stone:  "#d9cdb8",
			roof:   "#4b3526",
			wood:   "#5e3220",
			glass:  "#e6c88a",
			accent: "#2fa85b",
		}
	default: // classical
		return mlibPalette{
			stone:  "#ddd4c4",
			roof:   "#4f8270",
			wood:   "#5c3d28",
			glass:  "#8fb4c9",
			accent: "#c89d46",
		}
	}
}

type mlibNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	columns     int
	steps       int
	shelves     int
	segments    int
	seed        int64
	stoneColor  [3]float64
	roofColor   [3]float64
	woodColor   [3]float64
	glassColor  [3]float64
	accentColor [3]float64
}

func mlibNormalizeOptions(opts MeshLibraryOptions) (mlibNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mlibDefaultPreset
	}
	switch preset {
	case "classical", "gothic", "arcane", "modern", "readingroom":
	default:
		return mlibNormalizedOpts{}, fmt.Errorf("gen mesh library: unsupported preset %q (want classical, gothic, arcane, modern, or readingroom)", opts.Preset)
	}

	if !mlibIsFinite(opts.Length) || opts.Length <= 0 {
		return mlibNormalizedOpts{}, fmt.Errorf("gen mesh library: length must be finite and > 0, got %v", opts.Length)
	}
	if !mlibIsFinite(opts.Width) || opts.Width <= 0 {
		return mlibNormalizedOpts{}, fmt.Errorf("gen mesh library: width must be finite and > 0, got %v", opts.Width)
	}
	if !mlibIsFinite(opts.Height) || opts.Height <= 0 {
		return mlibNormalizedOpts{}, fmt.Errorf("gen mesh library: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Columns < mlibMinColumns || opts.Columns > mlibMaxColumns {
		return mlibNormalizedOpts{}, fmt.Errorf("gen mesh library: columns must be in [%d, %d], got %d", mlibMinColumns, mlibMaxColumns, opts.Columns)
	}
	if opts.Steps < mlibMinSteps || opts.Steps > mlibMaxSteps {
		return mlibNormalizedOpts{}, fmt.Errorf("gen mesh library: steps must be in [%d, %d], got %d", mlibMinSteps, mlibMaxSteps, opts.Steps)
	}
	if opts.Shelves < mlibMinShelves || opts.Shelves > mlibMaxShelves {
		return mlibNormalizedOpts{}, fmt.Errorf("gen mesh library: shelves must be in [%d, %d], got %d", mlibMinShelves, mlibMaxShelves, opts.Shelves)
	}
	if opts.Segments < mlibMinSegments || opts.Segments > mlibMaxSegments {
		return mlibNormalizedOpts{}, fmt.Errorf("gen mesh library: segments must be in [%d, %d], got %d", mlibMinSegments, mlibMaxSegments, opts.Segments)
	}

	pal := mlibPresetPalette(preset)
	parseColor := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mlibParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	stoneCol, err := parseColor("stone-color", opts.StoneColor, pal.stone)
	if err != nil {
		return mlibNormalizedOpts{}, err
	}
	roofCol, err := parseColor("roof-color", opts.RoofColor, pal.roof)
	if err != nil {
		return mlibNormalizedOpts{}, err
	}
	woodCol, err := parseColor("wood-color", opts.WoodColor, pal.wood)
	if err != nil {
		return mlibNormalizedOpts{}, err
	}
	glassCol, err := parseColor("glass-color", opts.GlassColor, pal.glass)
	if err != nil {
		return mlibNormalizedOpts{}, err
	}
	accentCol, err := parseColor("accent-color", opts.AccentColor, pal.accent)
	if err != nil {
		return mlibNormalizedOpts{}, err
	}

	return mlibNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		columns:     opts.Columns,
		steps:       opts.Steps,
		shelves:     opts.Shelves,
		segments:    opts.Segments,
		seed:        opts.Seed,
		stoneColor:  stoneCol,
		roofColor:   roofCol,
		woodColor:   woodCol,
		glassColor:  glassCol,
		accentColor: accentCol,
	}, nil
}

type mlibBuckets struct {
	stone    *mlibSubmesh
	roof     *mlibSubmesh
	wood     *mlibSubmesh
	metal    *mlibSubmesh
	glass    *mlibSubmesh
	emissive *mlibSubmesh
	booksA   *mlibSubmesh
	booksB   *mlibSubmesh
	booksC   *mlibSubmesh
}

func mlibNewBuckets() *mlibBuckets {
	return &mlibBuckets{
		stone:    &mlibSubmesh{},
		roof:     &mlibSubmesh{},
		wood:     &mlibSubmesh{},
		metal:    &mlibSubmesh{},
		glass:    &mlibSubmesh{},
		emissive: &mlibSubmesh{},
		booksA:   &mlibSubmesh{},
		booksB:   &mlibSubmesh{},
		booksC:   &mlibSubmesh{},
	}
}

// BuildMeshLibrary constructs a deterministic procedural library building or interior reading room model.
func BuildMeshLibrary(opts MeshLibraryOptions) (*scenemodel.Built, MeshLibraryReport, error) {
	cfg, err := mlibNormalizeOptions(opts)
	if err != nil {
		return nil, MeshLibraryReport{}, err
	}

	b := mlibNewBuckets()
	rng := mlibNewRNG(cfg.seed)

	switch cfg.preset {
	case "classical":
		mlibBuildClassical(cfg, rng, b)
	case "gothic":
		mlibBuildGothic(cfg, rng, b)
	case "arcane":
		mlibBuildArcane(cfg, rng, b)
	case "modern":
		mlibBuildModern(cfg, rng, b)
	case "readingroom":
		mlibBuildReadingRoom(cfg, rng, b)
	}

	materials := mlibBuildMaterials(cfg)
	entries := []struct {
		mesh *mlibSubmesh
		mat  scenemodel.Material
	}{
		{b.stone, materials.stone},
		{b.roof, materials.roof},
		{b.wood, materials.wood},
		{b.metal, materials.metal},
		{b.glass, materials.glass},
		{b.emissive, materials.emissive},
		{b.booksA, materials.booksA},
		{b.booksB, materials.booksB},
		{b.booksC, materials.booksC},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.mesh.positions) == 0 || len(e.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   authorwinding.FaceOutward(e.mesh.positions, e.mesh.normals, e.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("library")
	if err := root.AddChild(node); err != nil {
		return nil, MeshLibraryReport{}, fmt.Errorf("gen mesh library: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"library": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "library",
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

	rep := MeshLibraryReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		Columns:   cfg.columns,
		Steps:     cfg.steps,
		Shelves:   cfg.shelves,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mlibCleanVec3(bMin),
		BoundsMax: mlibCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshLibraryGLB generates a procedural library model and writes it atomically to outPath.
func WriteMeshLibraryGLB(outPath string, opts MeshLibraryOptions) (MeshLibraryReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshLibraryReport{}, errors.New("gen mesh library: output path is required")
	}

	built, rep, err := BuildMeshLibrary(opts)
	if err != nil {
		return MeshLibraryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshLibraryReport{}, fmt.Errorf("gen mesh library: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshLibraryReport{}, fmt.Errorf("gen mesh library: mkdir: %w", err)
	}
	if err := mlibWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshLibraryReport{}, fmt.Errorf("gen mesh library: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type mlibMaterialSet struct {
	stone    scenemodel.Material
	roof     scenemodel.Material
	wood     scenemodel.Material
	metal    scenemodel.Material
	glass    scenemodel.Material
	emissive scenemodel.Material
	booksA   scenemodel.Material
	booksB   scenemodel.Material
	booksC   scenemodel.Material
}

func mlibBuildMaterials(cfg mlibNormalizedOpts) mlibMaterialSet {
	stoneRough := float32(0.84)
	roofRough := float32(0.42)
	roofMetal := float32(0.58)
	metalBase := [3]float64{0.58, 0.42, 0.18}
	metalRough := float32(0.30)
	metalMetallic := float32(0.86)
	glassEm := math3d.Vec3{
		X: float32(cfg.glassColor[0] * 0.22),
		Y: float32(cfg.glassColor[1] * 0.22),
		Z: float32(cfg.glassColor[2] * 0.22),
	}
	emissiveBoost := 1.65

	switch cfg.preset {
	case "gothic":
		stoneRough = 0.88
		roofRough = 0.68
		roofMetal = 0.08
		metalBase = [3]float64{0.10, 0.10, 0.11}
		metalRough = 0.44
		metalMetallic = 0.82
		glassEm = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 0.28),
			Y: float32(cfg.accentColor[1] * 0.24),
			Z: float32(cfg.accentColor[2] * 0.16),
		}
	case "arcane":
		stoneRough = 0.80
		roofRough = 0.36
		roofMetal = 0.64
		metalBase = [3]float64{0.66, 0.50, 0.22}
		metalRough = 0.26
		metalMetallic = 0.88
		glassEm = math3d.Vec3{
			X: float32(cfg.glassColor[0] * 0.70),
			Y: float32(cfg.glassColor[1] * 0.85),
			Z: float32(cfg.glassColor[2] * 1.15),
		}
		emissiveBoost = 2.4
	case "modern":
		stoneRough = 0.76
		roofRough = 0.46
		roofMetal = 0.55
		metalBase = [3]float64{0.24, 0.26, 0.28}
		metalRough = 0.32
		metalMetallic = 0.84
		glassEm = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 0.18),
			Y: float32(cfg.accentColor[1] * 0.16),
			Z: float32(cfg.accentColor[2] * 0.12),
		}
	case "readingroom":
		stoneRough = 0.82
		roofRough = 0.62
		roofMetal = 0.0
		metalBase = [3]float64{0.72, 0.54, 0.18}
		metalRough = 0.25
		metalMetallic = 0.90
		glassEm = math3d.Vec3{
			X: float32(cfg.glassColor[0] * 0.65),
			Y: float32(cfg.glassColor[1] * 0.58),
			Z: float32(cfg.glassColor[2] * 0.40),
		}
		emissiveBoost = 1.9
	}

	return mlibMaterialSet{
		stone: scenemodel.Material{
			Name:      "library_stone",
			BaseColor: mlibVec4(cfg.stoneColor, 1.0),
			Roughness: stoneRough,
			Metallic:  0.0,
		},
		roof: scenemodel.Material{
			Name:        "library_roof",
			DoubleSided: true,
			BaseColor:   mlibVec4(cfg.roofColor, 1.0),
			Roughness:   roofRough,
			Metallic:    roofMetal,
		},
		wood: scenemodel.Material{
			Name:      "library_wood",
			BaseColor: mlibVec4(cfg.woodColor, 1.0),
			Roughness: 0.58,
			Metallic:  0.0,
		},
		metal: scenemodel.Material{
			Name:      "library_metal",
			BaseColor: mlibVec4(metalBase, 1.0),
			Roughness: metalRough,
			Metallic:  metalMetallic,
		},
		glass: scenemodel.Material{
			Name:      "library_glass",
			BaseColor: mlibVec4(cfg.glassColor, 1.0),
			Roughness: 0.12,
			Metallic:  0.08,
			Emissive:  glassEm,
		},
		emissive: scenemodel.Material{
			Name:      "library_emissive",
			BaseColor: mlibVec4(cfg.accentColor, 1.0),
			Roughness: 0.20,
			Metallic:  0.05,
			Emissive: math3d.Vec3{
				X: float32(cfg.accentColor[0] * emissiveBoost),
				Y: float32(cfg.accentColor[1] * emissiveBoost),
				Z: float32(cfg.accentColor[2] * emissiveBoost),
			},
		},
		booksA: scenemodel.Material{
			Name:      "library_books_crimson",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.045, Z: 0.045, W: 1.0},
			Roughness: 0.72,
			Metallic:  0.0,
		},
		booksB: scenemodel.Material{
			Name:      "library_books_navy",
			BaseColor: math3d.Vec4{X: 0.045, Y: 0.095, Z: 0.24, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.0,
		},
		booksC: scenemodel.Material{
			Name:      "library_books_ochre",
			BaseColor: math3d.Vec4{X: 0.38, Y: 0.25, Z: 0.06, W: 1.0},
			Roughness: 0.68,
			Metallic:  0.05,
		},
	}
}

// --- Preset 1: Classical Beaux-Arts Grand Public Library ---

func mlibBuildClassical(cfg mlibNormalizedOpts, rng *mlibRNG, b *mlibBuckets) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	podiumH := mlibClamp(float64(cfg.steps)*0.19, 0.9, H*0.24)
	bodyW := W * 0.74
	porticoD := W * 0.20
	stairD := W * 0.16

	// Main building body centered slightly toward -Z so portico & stairs project forward (+Z).
	bodyZ0 := -W*0.5 + 0.04*W
	bodyZ1 := bodyZ0 + bodyW
	bodyCZ := 0.5 * (bodyZ0 + bodyZ1)
	porticoZ1 := bodyZ1 + porticoD

	// Rusticated stone podium supporting main hall and portico.
	mlibAddBox(b.stone, -L*0.5, 0, bodyZ0-0.25, L*0.5, podiumH, bodyZ1+0.25)
	porticoW := L * 0.56
	mlibAddBox(b.stone, -porticoW*0.5-0.35, 0, bodyZ1, porticoW*0.5+0.35, podiumH, porticoZ1+0.25)

	// Monumental front entry staircase along +Z.
	stairW := porticoW * 0.86
	mlibAddStairsZ(b.stone, -stairW*0.5, stairW*0.5, 0, podiumH, porticoZ1+0.25, porticoZ1+0.25+stairD, cfg.steps)

	// Flanking stepped cheek walls + bronze plinth lamps.
	cheekW := mlibClamp(L*0.038, 0.45, 1.1)
	for _, sign := range []float64{-1, 1} {
		cx0 := sign*(stairW*0.5) - cheekW*0.5
		if sign < 0 {
			cx0 = -stairW*0.5 - cheekW
		} else {
			cx0 = stairW * 0.5
		}
		cx1 := cx0 + cheekW
		mlibAddBox(b.stone, cx0, 0, porticoZ1+0.15, cx1, podiumH+0.42, porticoZ1+0.25+stairD+0.25)
		// Lamp pedestal & glowing globe at the front end of each cheek wall.
		lx := 0.5 * (cx0 + cx1)
		lz := porticoZ1 + 0.25 + stairD - cheekW*0.35
		lampBaseY := podiumH + 0.42
		mlibAddBox(b.stone, lx-cheekW*0.42, lampBaseY, lz-cheekW*0.42, lx+cheekW*0.42, lampBaseY+0.35, lz+cheekW*0.42)
		mlibAddCylinderY(b.metal, lx, lz, lampBaseY+0.35, lampBaseY+1.45, cheekW*0.14, cheekW*0.09, mlibClampInt(segs/2, 8, 20), true, true)
		mlibAddCylinderY(b.metal, lx, lz, lampBaseY+1.35, lampBaseY+1.52, cheekW*0.24, cheekW*0.18, mlibClampInt(segs/2, 8, 20), true, true)
		mlibAddSphere(b.emissive, lx, lampBaseY+1.78, lz, cheekW*0.28, mlibClampInt(segs/2, 8, 20), 8)
		mlibAddCylinderY(b.metal, lx, lz, lampBaseY+2.02, lampBaseY+2.25, cheekW*0.12, 0.01, 8, true, false)
	}

	// Main reading hall limestone block with rusticated stringcourse and corner pilasters.
	wallTop := H
	mlibAddBox(b.stone, -L*0.48, podiumH, bodyZ0, L*0.48, wallTop, bodyZ1)
	// Horizontal stringcourse molding at mid-height.
	midBandY := podiumH + (wallTop-podiumH)*0.48
	mlibAddBox(b.stone, -L*0.492, midBandY-0.14, bodyZ0-0.12, L*0.492, midBandY+0.14, bodyZ1+0.12)
	// Heavy entablature cornice and rooftop parapet balustrade.
	mlibAddBox(b.stone, -L*0.505, wallTop-0.55, bodyZ0-0.32, L*0.505, wallTop, bodyZ1+0.32)
	mlibAddBox(b.stone, -L*0.515, wallTop, bodyZ0-0.42, L*0.515, wallTop+0.28, bodyZ1+0.42)
	parapetH := 0.72
	parapetT := 0.32
	mlibAddBox(b.stone, -L*0.485, wallTop+0.28, bodyZ0-0.12, L*0.485, wallTop+0.28+parapetH, bodyZ0-0.12+parapetT)
	mlibAddBox(b.stone, -L*0.485, wallTop+0.28, bodyZ1+0.12-parapetT, L*0.485, wallTop+0.28+parapetH, bodyZ1+0.12)
	mlibAddBox(b.stone, -L*0.485, wallTop+0.28, bodyZ0-0.12, -L*0.485+parapetT, wallTop+0.28+parapetH, bodyZ1+0.12)
	mlibAddBox(b.stone, L*0.485-parapetT, wallTop+0.28, bodyZ0-0.12, L*0.485, wallTop+0.28+parapetH, bodyZ1+0.12)

	// Corner pilasters.
	pilW := mlibClamp(L*0.032, 0.45, 0.95)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (L*0.48 - pilW*0.35)
			pz := bodyCZ + sz*(bodyW*0.5-pilW*0.35)
			mlibAddBox(b.stone, px-pilW*0.5, podiumH, pz-pilW*0.5, px+pilW*0.5, wallTop-0.55, pz+pilW*0.5)
		}
	}

	// Corinthian colonnade portico + entablature + triangular pediment.
	colCount := cfg.columns
	colTop := wallTop - 0.75
	colBaseR := mlibClamp(porticoW/float64(colCount)*0.16, 0.22, 0.48)
	colZ := porticoZ1 - colBaseR*1.6
	colSpan := porticoW - colBaseR*4.0
	if colSpan < colBaseR*2.0 {
		colSpan = porticoW * 0.8
	}
	colSegs := mlibClampInt(segs, 10, 28)
	for i := 0; i < colCount; i++ {
		t := 0.5
		if colCount > 1 {
			t = float64(i) / float64(colCount-1)
		}
		cx := -colSpan*0.5 + t*colSpan
		mlibAddCorinthianColumn(b.stone, b.metal, cx, colZ, podiumH, colTop, colBaseR, colSegs)
	}
	// Portico return columns connecting portico corners back to facade.
	if porticoD > colBaseR*5.0 {
		midReturnZ := 0.5 * (bodyZ1 + colZ)
		for _, sign := range []float64{-1, 1} {
			mlibAddCorinthianColumn(b.stone, b.metal, sign*colSpan*0.5, midReturnZ, podiumH, colTop, colBaseR, colSegs)
		}
	}

	// Portico architrave + frieze + triangular pediment.
	mlibAddBox(b.stone, -porticoW*0.52, colTop, bodyZ1, porticoW*0.52, wallTop+0.15, porticoZ1+0.25)
	pedH := mlibClamp(H*0.24, 1.8, 3.6)
	mlibAddTriangularPediment(b.stone, b.roof, -porticoW*0.54, porticoW*0.54, wallTop+0.15, pedH, bodyZ1-0.2, porticoZ1+0.35)

	// Grand recessed bronze entry portal behind the portico.
	doorW := mlibClamp(porticoW*0.26, 2.2, 4.4)
	doorH := mlibClamp((colTop-podiumH)*0.68, 3.2, 5.8)
	mlibAddBox(b.stone, -doorW*0.62, podiumH, bodyZ1-0.05, doorW*0.62, podiumH+doorH+0.48, bodyZ1+0.32)
	mlibAddBox(b.metal, -doorW*0.48, podiumH, bodyZ1+0.02, -0.05, podiumH+doorH, bodyZ1+0.26)
	mlibAddBox(b.metal, 0.05, podiumH, bodyZ1+0.02, doorW*0.48, podiumH+doorH, bodyZ1+0.26)
	// Bronze door handles + arched transom fanlight.
	mlibAddBox(b.emissive, -0.22, podiumH+doorH*0.44, bodyZ1+0.26, -0.14, podiumH+doorH*0.56, bodyZ1+0.36)
	mlibAddBox(b.emissive, 0.14, podiumH+doorH*0.44, bodyZ1+0.26, 0.22, podiumH+doorH*0.56, bodyZ1+0.36)
	mlibAddArchedWindowZ(b.stone, b.glass, b.metal, 0, podiumH+doorH+0.12, bodyZ1+0.14, doorW*0.92, doorW*0.42, 1, 10)

	// Tall arched reading-room windows on front wings, rear facade, and side elevations.
	winY0 := podiumH + (wallTop-podiumH)*0.16
	winH := (wallTop - podiumH) * 0.62
	winW := mlibClamp(L*0.068, 1.1, 2.1)
	archSegs := mlibClampInt(segs/2, 8, 16)

	// Front wings flanking portico.
	wingStart := porticoW*0.52 + winW*0.75
	wingEnd := L*0.48 - pilW - winW*0.55
	if wingEnd > wingStart {
		wingBays := mlibClampInt(int((wingEnd-wingStart)/(winW*1.65))+1, 1, 3)
		for _, sign := range []float64{-1, 1} {
			for i := 0; i < wingBays; i++ {
				t := 0.5
				if wingBays > 1 {
					t = float64(i) / float64(wingBays-1)
				}
				wx := sign * (wingStart + t*(wingEnd-wingStart))
				mlibAddArchedWindowZ(b.stone, b.glass, b.metal, wx, winY0, bodyZ1+0.02, winW, winH, 1, archSegs)
			}
		}
	}

	// Rear facade arched windows.
	rearBays := mlibClampInt(colCount+1, 3, 9)
	rearSpan := L*0.82 - winW
	for i := 0; i < rearBays; i++ {
		t := float64(i) / float64(rearBays-1)
		wx := -rearSpan*0.5 + t*rearSpan
		mlibAddArchedWindowZ(b.stone, b.glass, b.metal, wx, winY0, bodyZ0-0.02, winW, winH, -1, archSegs)
	}

	// Side elevation arched windows (-X and +X).
	sideBays := mlibClampInt(int(bodyW/(winW*2.2)), 2, 6)
	sideSpan := bodyW*0.76 - winW
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < sideBays; i++ {
			t := 0.5
			if sideBays > 1 {
				t = float64(i) / float64(sideBays-1)
			}
			wz := bodyCZ - sideSpan*0.5 + t*sideSpan
			mlibAddArchedWindowX(b.stone, b.glass, b.metal, sign*(L*0.48+0.02), winY0, wz, winW, winH, sign, archSegs)
		}
	}

	// Central copper reading-room dome over stepped drum with clerestory windows and lantern cupola.
	drumR := mlibClamp(math.Min(L, bodyW)*0.28, 2.2, 5.2) * (0.98 + rng.Float64()*0.04)
	drumY0 := wallTop + 0.25
	drumH := mlibClamp(H*0.26, 1.8, 3.4)
	// Square/octagonal plinth transitioning roof to circular drum.
	mlibAddBox(b.stone, -drumR*1.08, drumY0, bodyCZ-drumR*1.08, drumR*1.08, drumY0+drumH*0.28, bodyCZ+drumR*1.08)
	mlibAddCylinderY(b.stone, 0, bodyCZ, drumY0+drumH*0.24, drumY0+drumH, drumR, drumR*0.97, segs, true, true)
	mlibAddCylinderY(b.stone, 0, bodyCZ, drumY0+drumH-0.25, drumY0+drumH+0.12, drumR*1.04, drumR*1.04, segs, true, true)

	// Clerestory windows around the drum.
	drumWinCount := mlibClampInt(segs/2, 6, 12)
	for i := 0; i < drumWinCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(drumWinCount)
		wx := (drumR * 0.99) * math.Cos(ang)
		wz := bodyCZ + (drumR*0.99)*math.Sin(ang)
		p0 := mlibVec3{wx, drumY0 + drumH*0.36, wz}
		p1 := mlibVec3{wx, drumY0 + drumH*0.80, wz}
		mlibAddCylinderOriented(b.glass, p0, p1, drumR*0.10, drumR*0.10, 6, ang, true, true, true)
	}

	// Ribbed copper hemisphere dome + lantern cupola.
	domeY0 := drumY0 + drumH + 0.10
	domeH := drumR * 0.92
	mlibAddDome(b.roof, 0, domeY0, bodyCZ, drumR*0.98, domeH, segs, 10)
	// Standing copper ribs along dome meridians.
	ribCount := mlibClampInt(segs/2, 8, 16)
	for i := 0; i < ribCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(ribCount)
		mlibAddDomeRib(b.metal, 0, domeY0, bodyCZ, drumR*0.995, domeH, ang, drumR*0.026, 8)
	}
	// Cupola lantern with warm glowing core and spire finial.
	cupY0 := domeY0 + domeH*0.92
	cupR := drumR * 0.22
	cupH := domeH * 0.36
	mlibAddCylinderY(b.stone, 0, bodyCZ, cupY0, cupY0+cupH*0.25, cupR*1.15, cupR*1.05, mlibClampInt(segs/2, 8, 16), true, true)
	mlibAddCylinderY(b.emissive, 0, bodyCZ, cupY0+cupH*0.25, cupY0+cupH*0.82, cupR*0.72, cupR*0.72, mlibClampInt(segs/2, 8, 16), true, true)
	for i := 0; i < 6; i++ {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		px := cupR * 0.92 * math.Cos(ang)
		pz := bodyCZ + cupR*0.92*math.Sin(ang)
		mlibAddCylinderY(b.metal, px, pz, cupY0+cupH*0.24, cupY0+cupH*0.84, cupR*0.09, cupR*0.08, 6, true, true)
	}
	mlibAddDome(b.roof, 0, cupY0+cupH*0.80, bodyCZ, cupR*1.05, cupR*0.85, mlibClampInt(segs/2, 8, 16), 6)
	mlibAddCylinderY(b.metal, 0, bodyCZ, cupY0+cupH*0.80+cupR*0.78, cupY0+cupH*0.80+cupR*1.75, cupR*0.08, 0.015, 8, true, false)
}

// --- Preset 2: Medieval Gothic Abbey Collegiate Library ---

func mlibBuildGothic(cfg mlibNormalizedOpts, rng *mlibRNG, b *mlibBuckets) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	plinthH := mlibClamp(float64(cfg.steps)*0.16, 0.65, H*0.18)
	naveW := W * 0.72
	naveL := L * 0.88
	eaveH := H * 0.66
	ridgeH := H

	// Stone foundation plinth + front entry steps on +Z.
	mlibAddBox(b.stone, -naveL*0.5-0.35, 0, -naveW*0.5-0.35, naveL*0.5+0.35, plinthH, naveW*0.5+0.35)
	entryW := mlibClamp(naveL*0.18, 2.4, 4.2)
	stairD := mlibClamp(W*0.14, 1.4, 2.8)
	mlibAddStairsZ(b.stone, -entryW*0.5, entryW*0.5, 0, plinthH, naveW*0.5+0.35, naveW*0.5+0.35+stairD, cfg.steps)

	// Main stone collegiate hall nave.
	mlibAddBox(b.stone, -naveL*0.5, plinthH, -naveW*0.5, naveL*0.5, eaveH, naveW*0.5)
	// Upper stone cornice & crenellated parapet wall.
	mlibAddBox(b.stone, -naveL*0.515, eaveH-0.32, -naveW*0.52, naveL*0.515, eaveH+0.12, naveW*0.52)

	// Steep pitched slate roof + stone gable end walls (-X and +X).
	mlibAddGableRoofX(b.stone, b.roof, -naveL*0.5, naveL*0.5, -naveW*0.5, naveW*0.5, eaveH, ridgeH, 0.45)
	// Ridge cresting and gable stone finials.
	mlibAddBox(b.metal, -naveL*0.51, ridgeH-0.06, -0.08, naveL*0.51, ridgeH+0.26, 0.08)
	for _, sign := range []float64{-1, 1} {
		fx := sign * (naveL*0.5 + 0.05)
		mlibAddCylinderY(b.stone, fx, 0, ridgeH-0.1, ridgeH+0.95, 0.16, 0.04, 6, true, true)
		mlibAddBox(b.stone, fx-0.06, ridgeH+0.42, -0.28, fx+0.06, ridgeH+0.56, 0.28)
	}

	// Buttressed bays along both long facades (+Z and -Z) + pointed lancet windows between bays.
	bays := mlibClampInt(cfg.columns, 3, 12)
	buttressW := mlibClamp(naveL/float64(bays)*0.16, 0.36, 0.72)
	buttressD := mlibClamp(W*0.11, 0.85, 1.65)
	baySpan := naveL - buttressW*1.6
	for i := 0; i <= bays; i++ {
		bx := -baySpan*0.5 + float64(i)/float64(bays)*baySpan
		for _, sign := range []float64{-1, 1} {
			// Skip center buttress on +Z if it blocks the portal.
			if sign > 0 && math.Abs(bx) < entryW*0.62 {
				continue
			}
			zBase := sign * (naveW * 0.5)
			mlibAddGothicButtress(b.stone, bx, zBase, plinthH, eaveH, buttressW, buttressD, sign)
		}
	}

	// Pointed lancet windows in every bay along +Z and -Z.
	lancetH := (eaveH - plinthH) * 0.64
	lancetY := plinthH + (eaveH-plinthH)*0.18
	for i := 0; i < bays; i++ {
		wx := -baySpan*0.5 + (float64(i)+0.5)/float64(bays)*baySpan
		bayWidth := baySpan / float64(bays)
		winW := mlibClamp(bayWidth*0.42, 0.65, 1.45)
		for _, sign := range []float64{-1, 1} {
			if sign > 0 && math.Abs(wx) < entryW*0.65 {
				continue
			}
			mlibAddPointedLancetZ(b.stone, b.glass, b.metal, wx, lancetY, sign*(naveW*0.5+0.02), winW, lancetH, sign)
		}
	}

	// Pointed Gothic oak-and-iron portal on +Z center with flanking iron lanterns.
	portalH := (eaveH - plinthH) * 0.62
	mlibAddBox(b.stone, -entryW*0.58, plinthH, naveW*0.5-0.08, entryW*0.58, plinthH+portalH+0.65, naveW*0.5+0.55)
	mlibAddTriangularPediment(b.stone, b.roof, -entryW*0.62, entryW*0.62, plinthH+portalH+0.55, entryW*0.45, naveW*0.5-0.05, naveW*0.5+0.62)
	mlibAddBox(b.wood, -entryW*0.36, plinthH, naveW*0.5+0.12, entryW*0.36, plinthH+portalH*0.86, naveW*0.5+0.42)
	// Iron strap hinges across oak doors.
	for _, hy := range []float64{0.25, 0.55, 0.78} {
		mlibAddBox(b.metal, -entryW*0.36, plinthH+portalH*hy, naveW*0.5+0.42, entryW*0.36, plinthH+portalH*hy+0.08, naveW*0.5+0.47)
	}
	// Flanking gothic wall lanterns.
	for _, sign := range []float64{-1, 1} {
		lx := sign * (entryW*0.58 + 0.35)
		ly := plinthH + portalH*0.55
		lz := naveW*0.5 + 0.42
		mlibAddBox(b.metal, lx-0.05, ly, naveW*0.5, lx+0.05, ly+0.08, lz+0.18)
		mlibAddCylinderY(b.emissive, lx, lz+0.12, ly-0.36, ly-0.04, 0.14, 0.10, 6, true, true)
		mlibAddCylinderY(b.metal, lx, lz+0.12, ly-0.05, ly+0.12, 0.16, 0.02, 6, true, false)
	}

	// Gable end tall tripartite lancets and rose oculus (-X and +X).
	for _, sign := range []float64{-1, 1} {
		gx := sign * (naveL*0.5 + 0.02)
		for _, offZ := range []float64{-naveW * 0.20, 0, naveW * 0.20} {
			hScale := 0.85
			if offZ == 0 {
				hScale = 1.05
			}
			mlibAddPointedLancetX(b.stone, b.glass, b.metal, gx, lancetY, offZ, mlibClamp(naveW*0.14, 0.75, 1.35), lancetH*hScale, sign)
		}
		// Rose oculus window in upper gable.
		ocY := eaveH + (ridgeH-eaveH)*0.42
		ocR := mlibClamp((ridgeH-eaveH)*0.22, 0.55, 1.25)
		mlibAddCylinderOriented(b.stone, mlibVec3{gx - sign*0.10, ocY, 0}, mlibVec3{gx + sign*0.14, ocY, 0}, ocR*1.16, ocR*1.16, mlibClampInt(segs/2, 10, 20), 0, false, true, true)
		mlibAddCylinderOriented(b.glass, mlibVec3{gx - sign*0.04, ocY, 0}, mlibVec3{gx + sign*0.16, ocY, 0}, ocR*0.92, ocR*0.92, mlibClampInt(segs/2, 10, 20), 0, false, true, true)
	}

	// Corner cylindrical stair turret at (+X, +Z) rising above eaves with conical slate spire.
	turretR := mlibClamp(math.Min(naveL, naveW)*0.16, 1.35, 2.4) * (0.97 + rng.Float64()*0.06)
	turretX := naveL*0.5 - turretR*0.22
	turretZ := naveW*0.5 - turretR*0.22
	turretTop := ridgeH + (ridgeH-eaveH)*0.28
	turretSegs := mlibClampInt(segs, 10, 28)
	mlibAddCylinderY(b.stone, turretX, turretZ, 0, turretTop, turretR, turretR*0.96, turretSegs, true, true)
	// Corbelled stone parapet collar.
	mlibAddCylinderY(b.stone, turretX, turretZ, turretTop-0.55, turretTop+0.25, turretR*0.96, turretR*1.14, turretSegs, true, true)
	// Arrow-slit glowing windows spiralling up the turret.
	for i := 0; i < 4; i++ {
		ang := 0.4 + float64(i)*1.05
		sy := plinthH + 1.4 + float64(i)*(turretTop-plinthH-2.6)/3.5
		sx := turretX + (turretR*0.98)*math.Cos(ang)
		sz := turretZ + (turretR*0.98)*math.Sin(ang)
		mlibAddBox(b.emissive, sx-0.12, sy, sz-0.12, sx+0.12, sy+0.68, sz+0.12)
	}
	// Steep conical slate spire + wrought-iron finial.
	spireH := turretR * 2.35
	mlibAddCylinderY(b.roof, turretX, turretZ, turretTop+0.22, turretTop+0.22+spireH, turretR*1.18, 0.04, turretSegs, true, false)
	mlibAddCylinderY(b.metal, turretX, turretZ, turretTop+0.22+spireH-0.05, turretTop+0.22+spireH+0.95, 0.06, 0.015, 6, true, false)
}

// --- Preset 3: Fantasy Wizard Arcane Scroll-Tower Rotunda ---

func mlibBuildArcane(cfg mlibNormalizedOpts, rng *mlibRNG, b *mlibBuckets) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	outerR := math.Min(L, W) * 0.46
	daisH := mlibClamp(float64(cfg.steps)*0.18, 0.8, H*0.18)
	tier1H := daisH + (H-daisH)*0.52
	tier2H := H * 0.86
	octSegs := 8

	// Stepped octagonal stone platform dais.
	mlibAddCylinderY(b.stone, 0, 0, 0, daisH*0.52, outerR*1.12, outerR*1.10, octSegs, true, true)
	mlibAddCylinderY(b.stone, 0, 0, daisH*0.50, daisH, outerR*1.04, outerR*1.02, octSegs, true, true)

	// Monumental front entry stairs (+Z) with arcane braziers.
	stairW := outerR * 0.56
	mlibAddStairsZ(b.stone, -stairW*0.5, stairW*0.5, 0, daisH, outerR*0.94, outerR*1.26, cfg.steps)
	for _, sign := range []float64{-1, 1} {
		bx := sign * (stairW*0.5 + 0.45)
		bz := outerR * 1.18
		mlibAddCylinderY(b.stone, bx, bz, 0, daisH+0.85, 0.34, 0.26, 8, true, true)
		mlibAddCylinderY(b.metal, bx, bz, daisH+0.85, daisH+1.05, 0.36, 0.28, 8, true, true)
		mlibAddOctahedron(b.emissive, bx, daisH+1.35, bz, 0.24, 0.38)
	}

	// Lower octagonal archive gallery tier.
	tier1R := outerR * 0.88
	mlibAddCylinderY(b.stone, 0, 0, daisH, tier1H, tier1R, tier1R*0.98, octSegs, true, true)
	// Molded stone gallery cornice & balcony ring.
	mlibAddCylinderY(b.stone, 0, 0, tier1H-0.35, tier1H+0.20, tier1R*1.06, tier1R*1.06, octSegs, true, true)

	// Exterior arcane colonnade piers & bronze rings around the lower gallery.
	pierCount := mlibClampInt(cfg.columns, 4, 12)
	for i := 0; i < pierCount; i++ {
		ang := math.Pi/8.0 + 2.0*math.Pi*float64(i)/float64(pierCount)
		px := tier1R * 1.01 * math.Cos(ang)
		pz := tier1R * 1.01 * math.Sin(ang)
		mlibAddCylinderY(b.stone, px, pz, daisH, tier1H+0.55, outerR*0.068, outerR*0.052, 8, true, true)
		mlibAddCylinderY(b.metal, px, pz, tier1H+0.55, tier1H+0.88, outerR*0.056, 0.02, 8, true, false)
	}

	// Tall glowing arcane windows on 7 of the 8 faces; arched oak-and-bronze portal on +Z.
	for i := 0; i < octSegs; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(octSegs) + math.Pi/8.0
		nx, nz := math.Cos(ang), math.Sin(ang)
		faceDist := tier1R * math.Cos(math.Pi/8.0)
		fx, fz := nx*faceDist, nz*faceDist
		// Face facing +Z is the grand portal.
		if nz > 0.85 {
			p0 := mlibVec3{fx, daisH, fz}
			p1 := mlibVec3{fx, daisH + (tier1H-daisH)*0.72, fz}
			mlibAddCylinderOriented(b.metal, p0, p1, outerR*0.20, outerR*0.18, 6, ang, true, true, true)
			mlibAddCylinderOriented(b.wood, mlibVec3{fx + nx*0.08, daisH, fz + nz*0.08}, mlibVec3{fx + nx*0.08, daisH + (tier1H-daisH)*0.64, fz + nz*0.08}, outerR*0.15, outerR*0.14, 6, ang, true, true, true)
			continue
		}
		wY0 := daisH + (tier1H-daisH)*0.18
		wY1 := daisH + (tier1H-daisH)*0.82
		mlibAddCylinderOriented(b.stone, mlibVec3{fx, wY0 - 0.12, fz}, mlibVec3{fx, wY1 + 0.14, fz}, outerR*0.13, outerR*0.11, 6, ang, true, true, true)
		mlibAddCylinderOriented(b.glass, mlibVec3{fx + nx*0.06, wY0, fz + nz*0.06}, mlibVec3{fx + nx*0.06, wY1, fz + nz*0.06}, outerR*0.095, outerR*0.08, 6, ang, true, true, true)
	}

	// Upper recessed octagonal clerestory gallery.
	tier2R := outerR * 0.68
	mlibAddCylinderY(b.stone, 0, 0, tier1H, tier2H, tier2R, tier2R*0.97, octSegs, true, true)
	mlibAddCylinderY(b.metal, 0, 0, tier2H-0.22, tier2H+0.14, tier2R*1.04, tier2R*1.04, octSegs, true, true)

	// Upper gallery slender windows.
	for i := 0; i < octSegs; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(octSegs) + math.Pi/8.0
		nx, nz := math.Cos(ang), math.Sin(ang)
		faceDist := tier2R * math.Cos(math.Pi/8.0)
		fx, fz := nx*faceDist, nz*faceDist
		wY0 := tier1H + (tier2H-tier1H)*0.18
		wY1 := tier1H + (tier2H-tier1H)*0.82
		mlibAddCylinderOriented(b.glass, mlibVec3{fx + nx*0.05, wY0, fz + nz*0.05}, mlibVec3{fx + nx*0.05, wY1, fz + nz*0.05}, outerR*0.075, outerR*0.065, 6, ang, true, true, true)
	}

	// Glowing celestial dome skylight with metallic geodesic ribs.
	domeY0 := tier2H + 0.10
	domeR := tier2R * 0.96
	domeH := domeR * 0.88
	mlibAddDome(b.glass, 0, domeY0, 0, domeR*0.96, domeH*0.96, segs, 10)
	// Metallic structural meridian ribs and latitude rings.
	for i := 0; i < octSegs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(octSegs)
		mlibAddDomeRib(b.roof, 0, domeY0, 0, domeR, domeH, ang, domeR*0.042, 8)
	}
	mlibAddTorusY(b.metal, 0, domeY0+domeH*0.50, 0, domeR*math.Cos(math.Pi*0.25), domeR*0.032, segs, 8)
	mlibAddTorusY(b.metal, 0, domeY0+domeH*0.86, 0, domeR*0.36, domeR*0.045, segs, 8)

	// Floating rune crystal beacon hovering above the celestial dome oculus.
	crystalY := domeY0 + domeH + outerR*0.34
	crystalR := outerR * 0.16
	crystalH := outerR * 0.34
	mlibAddOctahedron(b.emissive, 0, crystalY, 0, crystalR, crystalH)

	// Concentric tilted bronze astrolabe/rune rings around the crystal.
	ringTilt1 := 0.42 + (rng.Float64()-0.5)*0.12
	ringTilt2 := -0.48 + (rng.Float64()-0.5)*0.12
	mlibAddTorusOriented(b.metal, mlibVec3{0, crystalY, 0}, mlibVec3{math.Sin(ringTilt1), math.Cos(ringTilt1), 0.18}, crystalR*1.75, crystalR*0.10, segs, 8)
	mlibAddTorusOriented(b.metal, mlibVec3{0, crystalY, 0}, mlibVec3{-0.22, math.Cos(ringTilt2), math.Sin(ringTilt2)}, crystalR*2.25, crystalR*0.08, segs, 8)

	// Small orbiting glowing rune shards.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + rng.Float64()*0.4
		orbR := crystalR * 2.55
		oy := crystalY + (rng.Float64()-0.5)*crystalH*0.45
		mlibAddOctahedron(b.emissive, orbR*math.Cos(ang), oy, orbR*math.Sin(ang), crystalR*0.22, crystalH*0.22)
	}
}

// --- Preset 4: Modern Cantilevered Glass & Timber Civic Library ---

func mlibBuildModern(cfg mlibNormalizedOpts, rng *mlibRNG, b *mlibBuckets) {
	L := cfg.length
	W := cfg.width
	H := cfg.height

	terraceH := mlibClamp(float64(cfg.steps)*0.15, 0.55, H*0.16)
	groundTop := terraceH + (H-terraceH)*0.44
	upperTop := H

	// Broad sunlit concrete atrium terrace + front architectural steps (+Z).
	mlibAddBox(b.stone, -L*0.52, 0, -W*0.50, L*0.52, terraceH, W*0.50)
	stairW := L * 0.62
	stairD := W * 0.16
	mlibAddStairsZ(b.stone, -stairW*0.5, stairW*0.5, 0, terraceH, W*0.50, W*0.50+stairD, cfg.steps)
	// Warm glowing step-edge LED strip along terrace lip.
	mlibAddBox(b.emissive, -stairW*0.48, terraceH-0.06, W*0.50-0.02, stairW*0.48, terraceH, W*0.50+0.04)

	// Low concrete plaza planters & timber benches flanking the terrace steps.
	for _, sign := range []float64{-1, 1} {
		px0 := sign * (stairW*0.5 + 0.4)
		px1 := sign * (L * 0.48)
		if px0 > px1 {
			px0, px1 = px1, px0
		}
		if px1-px0 > 0.6 {
			mlibAddBox(b.stone, px0, terraceH, W*0.30, px1, terraceH+0.48, W*0.46)
			mlibAddBox(b.wood, px0+0.08, terraceH+0.48, W*0.32, px1-0.08, terraceH+0.56, W*0.44)
		}
	}

	// Recessed ground-floor curtain-glass atrium core.
	coreX0 := -L * 0.38
	coreX1 := L * 0.40
	coreZ0 := -W * 0.36
	coreZ1 := W * 0.16
	mlibAddBox(b.glass, coreX0, terraceH, coreZ0, coreX1, groundTop, coreZ1)
	// Ground-floor structural concrete service core wall on rear-left.
	mlibAddBox(b.stone, coreX0-0.12, terraceH, coreZ0-0.12, coreX0+L*0.22, groundTop, coreZ0+W*0.26)

	// Ground-floor structural steel/concrete columns supporting the dramatic cantilever.
	colCount := mlibClampInt(cfg.columns, 3, 12)
	colR := mlibClamp(L/float64(colCount)*0.065, 0.16, 0.34)
	for i := 0; i < colCount; i++ {
		t := float64(i) / float64(colCount-1)
		cx := coreX0 + 0.4 + t*(coreX1-coreX0-0.8)
		mlibAddCylinderY(b.metal, cx, coreZ1+0.35, terraceH, groundTop, colR, colR, mlibClampInt(cfg.segments/2, 8, 16), true, true)
		// Curtain-wall vertical mullions.
		mlibAddBox(b.metal, cx-0.05, terraceH, coreZ1-0.03, cx+0.05, groundTop, coreZ1+0.05)
	}
	// Glass entry portal frame + interior atrium ceiling light strips.
	mlibAddBox(b.metal, -2.0, terraceH, coreZ1-0.06, 2.0, terraceH+3.0, coreZ1+0.12)
	mlibAddBox(b.emissive, coreX0+1.2, groundTop-0.14, coreZ1+0.25, coreX1-1.2, groundTop-0.04, coreZ1+0.55)

	// Cantilevered upper reading volume projecting boldly over +Z and +X.
	cantX0 := -L * 0.46
	cantX1 := L * 0.50
	cantZ0 := -W * 0.42
	cantZ1 := W * 0.44
	slabT := 0.52
	// Floor slab & soffit of cantilevered upper volume.
	mlibAddBox(b.stone, cantX0, groundTop, cantZ0, cantX1, groundTop+slabT, cantZ1)
	// Solid concrete architectural bookend walls on left and rear.
	mlibAddBox(b.stone, cantX0, groundTop+slabT, cantZ0, cantX0+0.65, upperTop, cantZ1)
	mlibAddBox(b.stone, cantX0, groundTop+slabT, cantZ0, cantX1, upperTop, cantZ0+0.65)
	// Upper floor-to-ceiling curtain-glass box.
	mlibAddBox(b.glass, cantX0+0.62, groundTop+slabT, cantZ0+0.62, cantX1-0.18, upperTop-slabT, cantZ1-0.18)
	// Roof slab + dark anodized metal coping.
	mlibAddBox(b.stone, cantX0-0.25, upperTop-slabT, cantZ0-0.25, cantX1+0.25, upperTop, cantZ1+0.25)
	mlibAddBox(b.roof, cantX0-0.30, upperTop, cantZ0-0.30, cantX1+0.30, upperTop+0.26, cantZ1+0.30)

	// Horizontal timber sun-shading louvers wrapping the cantilevered front (+Z) and right (+X) facades.
	louverCount := mlibClampInt(cfg.shelves*2, 4, 18)
	louverY0 := groundTop + slabT + 0.35
	louverY1 := upperTop - slabT - 0.25
	for i := 0; i < louverCount; i++ {
		t := float64(i) / float64(louverCount-1)
		ly := louverY0 + t*(louverY1-louverY0)
		// Front facade (+Z) timber louver blade.
		mlibAddBox(b.wood, cantX0+0.55, ly, cantZ1-0.12, cantX1+0.05, ly+0.09, cantZ1+0.22)
		// Right facade (+X) timber louver blade.
		mlibAddBox(b.wood, cantX1-0.12, ly, cantZ0+0.55, cantX1+0.22, ly+0.09, cantZ1+0.05)
	}
	// Vertical dark metal louver support fins.
	finCount := mlibClampInt(colCount+1, 4, 12)
	for i := 0; i < finCount; i++ {
		t := float64(i) / float64(finCount-1)
		fx := cantX0 + 0.7 + t*(cantX1-cantX0-0.9)
		mlibAddBox(b.metal, fx-0.04, groundTop+slabT, cantZ1-0.14, fx+0.04, upperTop-slabT, cantZ1+0.20)
	}

	// Rooftop clerestory skylight monitor with subtle seeded offset.
	monShift := (rng.Float64() - 0.5) * L * 0.08
	monX0 := -L*0.26 + monShift
	monX1 := L*0.26 + monShift
	monZ0 := -W * 0.16
	monZ1 := W * 0.14
	monH := mlibClamp(H*0.18, 1.1, 2.2)
	mlibAddBox(b.glass, monX0+0.12, upperTop+0.26, monZ0+0.12, monX1-0.12, upperTop+0.26+monH, monZ1-0.12)
	mlibAddBox(b.roof, monX0-0.25, upperTop+0.26+monH, monZ0-0.25, monX1+0.25, upperTop+0.26+monH+0.28, monZ1+0.25)
	mlibAddBox(b.emissive, monX0+0.35, upperTop+0.26+monH-0.16, monZ0+0.35, monX1-0.35, upperTop+0.26+monH-0.04, monZ1-0.35)
}

// --- Preset 5: Interior Double-Height Victorian Oak-Gallery Reading Room ---

func mlibBuildReadingRoom(cfg mlibNormalizedOpts, rng *mlibRNG, b *mlibBuckets) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	floorT := 0.22
	wallT := 0.36
	mezzY := H * 0.48
	mezzD := mlibClamp(W*0.22, 1.8, 3.0)

	// Polished hardwood reading-room floor slab grounded at Y = 0.
	mlibAddBox(b.wood, -L*0.5, 0, -W*0.5, L*0.5, floorT, W*0.5)
	// Perimeter stone/plaster walls (back -Z, left -X, right +X; open +Z cutaway for interior visibility).
	mlibAddBox(b.stone, -L*0.5, floorT, -W*0.5, L*0.5, H, -W*0.5+wallT)
	mlibAddBox(b.stone, -L*0.5, floorT, -W*0.5, -L*0.5+wallT, H, W*0.5)
	mlibAddBox(b.stone, L*0.5-wallT, floorT, -W*0.5, L*0.5, H, W*0.5)

	// Coffered dark oak ceiling beams framing overhead skylight bays.
	mlibAddBox(b.roof, -L*0.5, H, -W*0.5, L*0.5, H+0.32, W*0.5)
	beamCount := mlibClampInt(cfg.columns, 3, 10)
	for i := 0; i < beamCount; i++ {
		t := float64(i) / float64(beamCount-1)
		bx := -L*0.46 + t*(L*0.92)
		mlibAddBox(b.wood, bx-0.14, H-0.34, -W*0.48, bx+0.14, H, W*0.48)
	}
	mlibAddBox(b.wood, -L*0.48, H-0.34, -0.14, L*0.48, H, 0.14)

	// Tall arched sunlit windows on back wall (-Z) flanking central grand bookcase.
	winW := mlibClamp(L*0.14, 1.4, 2.4)
	winH := (H - floorT) * 0.68
	for _, sign := range []float64{-1, 1} {
		wx := sign * (L * 0.30)
		mlibAddArchedWindowZ(b.stone, b.glass, b.metal, wx, floorT+1.1, -W*0.5+wallT+0.02, winW, winH, 1, mlibClampInt(segs/2, 8, 16))
	}

	// Tiered mahogany bookshelves packed with colorful book rows along left (-X), right (+X), and center back (-Z).
	shelfD := 0.44
	// Ground-floor & upper-mezzanine side bookcases.
	sideZ0 := -W*0.5 + wallT + 0.35
	sideZ1 := W*0.5 - 0.55
	for _, sign := range []float64{-1, 1} {
		wallX := sign * (L*0.5 - wallT)
		// Lower floor bookcase.
		mlibAddBookcaseAlongZ(b, rng, wallX, sign, sideZ0, sideZ1, floorT, mezzY-0.25, shelfD, cfg.shelves)
		// Upper mezzanine bookcase.
		mlibAddBookcaseAlongZ(b, rng, wallX, sign, sideZ0, sideZ1, mezzY+0.22, H-0.45, shelfD, cfg.shelves)
	}
	// Central grand double-height bookcase on back wall (-Z) between the two arched windows.
	backX0 := -L * 0.17
	backX1 := L * 0.17
	mlibAddBookcaseAlongX(b, rng, backX0, backX1, -W*0.5+wallT, floorT, mezzY-0.25, shelfD, cfg.shelves)
	mlibAddBookcaseAlongX(b, rng, backX0, backX1, -W*0.5+wallT, mezzY+0.22, H-0.45, shelfD, cfg.shelves)

	// Mezzanine gallery balcony wrapping left, right, and back walls.
	mezzT := 0.24
	// Left and right gallery decks.
	mlibAddBox(b.wood, -L*0.5+wallT, mezzY-mezzT, -W*0.5+wallT, -L*0.5+wallT+mezzD, mezzY, W*0.5-0.15)
	mlibAddBox(b.wood, L*0.5-wallT-mezzD, mezzY-mezzT, -W*0.5+wallT, L*0.5-wallT, mezzY, W*0.5-0.15)
	// Back gallery deck connecting left and right galleries.
	mlibAddBox(b.wood, -L*0.5+wallT+mezzD, mezzY-mezzT, -W*0.5+wallT, L*0.5-wallT-mezzD, mezzY, -W*0.5+wallT+mezzD)

	// Supporting mahogany columns under the mezzanine edge.
	colPerSide := mlibClampInt(cfg.columns/2, 2, 6)
	for _, sign := range []float64{-1, 1} {
		cx := sign * (L*0.5 - wallT - mezzD + 0.18)
		for i := 0; i < colPerSide; i++ {
			t := float64(i) / float64(colPerSide-1)
			cz := (-W*0.5 + wallT + mezzD) + t*(W-wallT-mezzD-0.6)
			mlibAddCylinderY(b.wood, cx, cz, floorT, mezzY-mezzT, 0.14, 0.12, 10, true, true)
			mlibAddCylinderY(b.metal, cx, cz, mezzY-mezzT-0.14, mezzY-mezzT, 0.18, 0.16, 10, true, true)
		}
	}

	// Ornate brass mezzanine railing along left, right, and back inner balcony edges.
	railH := 0.96
	innerX := L*0.5 - wallT - mezzD + 0.08
	innerZ := -W*0.5 + wallT + mezzD - 0.08
	mlibAddBrassRailingZ(b.metal, -innerX, mezzY, innerZ, W*0.5-0.25, railH)
	mlibAddBrassRailingZ(b.metal, innerX, mezzY, innerZ, W*0.5-0.25, railH)
	mlibAddBrassRailingX(b.metal, -innerX, innerX, mezzY, innerZ, railH)

	// Compact gallery staircase rising from ground floor to left mezzanine near rear-left.
	stairX0 := -innerX + 0.08
	stairX1 := stairX0 + 1.05
	stairZ0 := innerZ + 0.15
	stairZ1 := math.Min(W*0.32, stairZ0+mezzY*1.05)
	if stairZ1 > stairZ0+0.8 && innerX > 2.2 {
		mlibAddStairsZ(b.wood, stairX0, stairX1, floorT, mezzY, stairZ0, stairZ1, mlibClampInt(cfg.steps, 4, 16))
	}

	// Grand mahogany reading tables with glowing green banker lamps & chairs in the central hall.
	hallHalfX := innerX - 1.4
	if hallHalfX > 1.2 {
		tableCount := 2
		if L < 11.0 {
			tableCount = 1
		}
		tableW := mlibClamp(hallHalfX*0.68, 1.2, 2.2)
		tableL := mlibClamp(W*0.42, 2.6, 5.2)
		tableH := 0.78
		for ti := 0; ti < tableCount; ti++ {
			tx := 0.0
			if tableCount == 2 {
				tx = (float64(ti)*2.0 - 1.0) * (hallHalfX * 0.48)
			}
			tz := W * 0.06
			mlibAddReadingTable(b, tx, tz, floorT, tableW, tableL, tableH, mlibClampInt(segs/2, 8, 16))
		}
	}

	// Suspended brass chandelier pendants from the coffered ceiling.
	pendantCount := 2
	if L < 11.0 {
		pendantCount = 1
	}
	for i := 0; i < pendantCount; i++ {
		px := 0.0
		if pendantCount == 2 {
			px = (float64(i)*2.0 - 1.0) * (L * 0.18)
		}
		py := H - 1.45
		mlibAddCylinderY(b.metal, px, 0, py, H-0.2, 0.04, 0.04, 8, true, true)
		mlibAddTorusY(b.metal, px, py, 0, 0.72, 0.045, mlibClampInt(segs/2, 10, 20), 8)
		for g := 0; g < 6; g++ {
			ang := 2.0 * math.Pi * float64(g) / 6.0
			mlibAddSphere(b.emissive, px+0.72*math.Cos(ang), py+0.14, 0.72*math.Sin(ang), 0.11, 8, 6)
		}
	}
}

// --- Architectural Component Helpers ---

func mlibAddCorinthianColumn(stone, metal *mlibSubmesh, x, z, y0, y1, r float64, segs int) {
	h := y1 - y0
	if h <= 0 || r <= 0 {
		return
	}
	// Square stone plinth base.
	plinthH := mlibClamp(h*0.07, 0.18, 0.48)
	mlibAddBox(stone, x-r*1.32, y0, z-r*1.32, x+r*1.32, y0+plinthH, z+r*1.32)
	// Attic torus base molding.
	mlibAddCylinderY(stone, x, z, y0+plinthH, y0+plinthH+r*0.35, r*1.20, r*1.04, segs, true, true)
	// Entasis-tapered shaft.
	shaftY0 := y0 + plinthH + r*0.35
	capH := mlibClamp(h*0.10, 0.35, 0.85)
	shaftY1 := y1 - capH
	mlibAddCylinderY(stone, x, z, shaftY0, shaftY1, r, r*0.86, segs, false, false)
	// Flared Corinthian bell capital + metallic acanthus collar + square abacus.
	mlibAddCylinderY(metal, x, z, shaftY1, shaftY1+capH*0.22, r*0.92, r*0.98, segs, true, true)
	mlibAddCylinderY(stone, x, z, shaftY1+capH*0.20, y1-capH*0.22, r*0.88, r*1.24, segs, false, true)
	mlibAddBox(stone, x-r*1.32, y1-capH*0.22, z-r*1.32, x+r*1.32, y1, z+r*1.32)
}

func mlibAddTriangularPediment(stone, roof *mlibSubmesh, x0, x1, y0, peakH, z0, z1 float64) {
	cx := 0.5 * (x0 + x1)
	topY := y0 + peakH
	// Front & back tympanum triangles.
	a := mlibVec3{x0, y0, z1}
	b := mlibVec3{x1, y0, z1}
	c := mlibVec3{cx, topY, z1}
	mlibAddTriWithNormal(stone, a, b, c, mlibVec3{0, 0, 1}, 0, 0, 1, 0, 0.5, 1)

	a2 := mlibVec3{x0, y0, z0}
	b2 := mlibVec3{x1, y0, z0}
	c2 := mlibVec3{cx, topY, z0}
	mlibAddTriWithNormal(stone, a2, c2, b2, mlibVec3{0, 0, -1}, 0, 0, 0.5, 1, 1, 0)

	// Left and right roof slopes.
	slopeLen := math.Hypot(0.5*(x1-x0), peakH)
	nl := mlibUnit(mlibVec3{-peakH, 0.5 * (x1 - x0), 0})
	nr := mlibUnit(mlibVec3{peakH, 0.5 * (x1 - x0), 0})
	mlibAddQuadWithNormal(roof, a2, a, c, c2, nl, 0, 0, z1-z0, slopeLen)
	mlibAddQuadWithNormal(roof, b, b2, c2, c, nr, 0, 0, z1-z0, slopeLen)
	// Bottom soffit.
	mlibAddQuadWithNormal(stone, a2, b2, b, a, mlibVec3{0, -1, 0}, 0, 0, x1-x0, z1-z0)
}

func mlibAddGableRoofX(stone, roof *mlibSubmesh, x0, x1, z0, z1, yEave, yRidge, overhang float64) {
	cz := 0.5 * (z0 + z1)
	// Stone gable triangles at x0 (-X) and x1 (+X).
	mlibAddTriWithNormal(stone,
		mlibVec3{x0, yEave, z0}, mlibVec3{x0, yEave, z1}, mlibVec3{x0, yRidge, cz},
		mlibVec3{-1, 0, 0}, 0, 0, 1, 0, 0.5, 1)
	mlibAddTriWithNormal(stone,
		mlibVec3{x1, yEave, z1}, mlibVec3{x1, yEave, z0}, mlibVec3{x1, yRidge, cz},
		mlibVec3{1, 0, 0}, 0, 0, 1, 0, 0.5, 1)

	// Overhanging slate roof planes on +Z and -Z slopes.
	rx0, rx1 := x0-overhang, x1+overhang
	rz0, rz1 := z0-overhang, z1+overhang
	dy := yRidge - yEave
	halfW := 0.5 * (z1 - z0)
	eaveDrop := overhang * (dy / halfW)
	yLow := yEave - eaveDrop
	roofThick := 0.24

	// +Z slope (top & underside).
	nPos := mlibUnit(mlibVec3{0, halfW, dy})
	mlibAddQuadWithNormal(roof,
		mlibVec3{rx0, yLow + roofThick, rz1},
		mlibVec3{rx1, yLow + roofThick, rz1},
		mlibVec3{rx1, yRidge + roofThick, cz},
		mlibVec3{rx0, yRidge + roofThick, cz},
		nPos, 0, 0, rx1-rx0, math.Hypot(halfW+overhang, dy+eaveDrop))
	mlibAddQuadWithNormal(roof,
		mlibVec3{rx0, yLow, rz1},
		mlibVec3{rx0, yRidge, cz},
		mlibVec3{rx1, yRidge, cz},
		mlibVec3{rx1, yLow, rz1},
		mlibScale(nPos, -1), 0, 0, rx1-rx0, math.Hypot(halfW+overhang, dy+eaveDrop))

	// -Z slope (top & underside).
	nNeg := mlibUnit(mlibVec3{0, halfW, -dy})
	mlibAddQuadWithNormal(roof,
		mlibVec3{rx1, yLow + roofThick, rz0},
		mlibVec3{rx0, yLow + roofThick, rz0},
		mlibVec3{rx0, yRidge + roofThick, cz},
		mlibVec3{rx1, yRidge + roofThick, cz},
		nNeg, 0, 0, rx1-rx0, math.Hypot(halfW+overhang, dy+eaveDrop))
	mlibAddQuadWithNormal(roof,
		mlibVec3{rx1, yLow, rz0},
		mlibVec3{rx1, yRidge, cz},
		mlibVec3{rx0, yRidge, cz},
		mlibVec3{rx0, yLow, rz0},
		mlibScale(nNeg, -1), 0, 0, rx1-rx0, math.Hypot(halfW+overhang, dy+eaveDrop))

	// Fascia edges along eaves.
	mlibAddBox(roof, rx0, yLow, rz1-0.08, rx1, yLow+roofThick, rz1)
	mlibAddBox(roof, rx0, yLow, rz0, rx1, yLow+roofThick, rz0+0.08)
}

func mlibAddGothicButtress(stone *mlibSubmesh, x, zBase, y0, yTop, w, depth, signZ float64) {
	h := yTop - y0
	zEnd1 := zBase + signZ*depth
	zEnd2 := zBase + signZ*depth*0.64
	zEnd3 := zBase + signZ*depth*0.36

	addSeg := func(ya, yb, za, zb float64) {
		if za > zb {
			za, zb = zb, za
		}
		mlibAddBox(stone, x-w*0.5, ya, za, x+w*0.5, yb, zb)
	}
	addSeg(y0, y0+h*0.42, zBase, zEnd1)
	addSeg(y0+h*0.42, y0+h*0.76, zBase, zEnd2)
	addSeg(y0+h*0.76, yTop+0.25, zBase, zEnd3)
	// Carved spire pinnacle atop buttress.
	px := x
	pz := zBase + signZ*depth*0.20
	mlibAddCylinderY(stone, px, pz, yTop+0.25, yTop+1.35, w*0.42, 0.03, 4, true, false)
}

func mlibAddArchedWindowZ(stone, glass, metal *mlibSubmesh, cx, y0, z, w, h, signZ float64, segs int) {
	halfW := w * 0.5
	archR := halfW * 0.92
	rectH := h - archR
	if rectH < 0.2 {
		rectH = 0.2
	}
	frameT := mlibClamp(w*0.10, 0.08, 0.20)
	zOut := z + signZ*0.16
	zGlass := z + signZ*0.06
	zMin, zMax := z, zOut
	if zMin > zMax {
		zMin, zMax = zMax, zMin
	}

	// Sill & jambs.
	mlibAddBox(stone, cx-halfW-frameT*1.3, y0-frameT, zMin, cx+halfW+frameT*1.3, y0+frameT*0.4, zMax+signZ*0.05)
	mlibAddBox(stone, cx-halfW-frameT, y0, zMin, cx-halfW, y0+rectH, zMax)
	mlibAddBox(stone, cx+halfW, y0, zMin, cx+halfW+frameT, y0+rectH, zMax)

	// Glass rectangular lower pane + vertical/horizontal mullions.
	gMin, gMax := z, zGlass
	if gMin > gMax {
		gMin, gMax = gMax, gMin
	}
	mlibAddBox(glass, cx-halfW, y0+frameT*0.3, gMin, cx+halfW, y0+rectH, gMax)
	mlibAddBox(metal, cx-0.035, y0+frameT*0.3, gMin, cx+0.035, y0+rectH+archR, zMax)
	mlibAddBox(metal, cx-halfW, y0+rectH*0.5-0.03, gMin, cx+halfW, y0+rectH*0.5+0.03, zMax)
	mlibAddBox(metal, cx-halfW, y0+rectH-0.035, gMin, cx+halfW, y0+rectH+0.035, zMax)

	// Semicircular arch head (glass fan + stone voussoir ring).
	cy := y0 + rectH
	n := mlibVec3{0, 0, signZ}
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		// Glass fan triangle.
		mlibAddTriWithNormal(glass,
			mlibVec3{cx, cy, zGlass},
			mlibVec3{cx + archR*c0, cy + archR*s0, zGlass},
			mlibVec3{cx + archR*c1, cy + archR*s1, zGlass},
			n, 0.5, 0, 0.5+0.5*c0, s0, 0.5+0.5*c1, s1)
		// Stone arch surround segment.
		rOut := halfW + frameT
		mlibAddQuadWithNormal(stone,
			mlibVec3{cx + archR*c0, cy + archR*s0, zOut},
			mlibVec3{cx + rOut*c0, cy + rOut*s0, zOut},
			mlibVec3{cx + rOut*c1, cy + rOut*s1, zOut},
			mlibVec3{cx + archR*c1, cy + archR*s1, zOut},
			n, 0, 0, 1, 1)
	}
}

func mlibAddArchedWindowX(stone, glass, metal *mlibSubmesh, x, y0, cz, w, h, signX float64, segs int) {
	halfW := w * 0.5
	archR := halfW * 0.92
	rectH := h - archR
	if rectH < 0.2 {
		rectH = 0.2
	}
	frameT := mlibClamp(w*0.10, 0.08, 0.20)
	xOut := x + signX*0.16
	xGlass := x + signX*0.06
	xMin, xMax := x, xOut
	if xMin > xMax {
		xMin, xMax = xMax, xMin
	}

	mlibAddBox(stone, xMin, y0-frameT, cz-halfW-frameT*1.3, xMax, y0+frameT*0.4, cz+halfW+frameT*1.3)
	mlibAddBox(stone, xMin, y0, cz-halfW-frameT, xMax, y0+rectH, cz-halfW)
	mlibAddBox(stone, xMin, y0, cz+halfW, xMax, y0+rectH, cz+halfW+frameT)

	gMin, gMax := x, xGlass
	if gMin > gMax {
		gMin, gMax = gMax, gMin
	}
	mlibAddBox(glass, gMin, y0+frameT*0.3, cz-halfW, gMax, y0+rectH, cz+halfW)
	mlibAddBox(metal, gMin, y0+frameT*0.3, cz-0.035, xMax, y0+rectH+archR, cz+0.035)
	mlibAddBox(metal, gMin, y0+rectH*0.5-0.03, cz-halfW, xMax, y0+rectH*0.5+0.03, cz+halfW)

	cy := y0 + rectH
	n := mlibVec3{signX, 0, 0}
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		mlibAddTriWithNormal(glass,
			mlibVec3{xGlass, cy, cz},
			mlibVec3{xGlass, cy + archR*s0, cz + archR*c0},
			mlibVec3{xGlass, cy + archR*s1, cz + archR*c1},
			n, 0.5, 0, 0.5+0.5*c0, s0, 0.5+0.5*c1, s1)
		rOut := halfW + frameT
		mlibAddQuadWithNormal(stone,
			mlibVec3{xOut, cy + archR*s0, cz + archR*c0},
			mlibVec3{xOut, cy + rOut*s0, cz + rOut*c0},
			mlibVec3{xOut, cy + rOut*s1, cz + rOut*c1},
			mlibVec3{xOut, cy + archR*s1, cz + archR*c1},
			n, 0, 0, 1, 1)
	}
}

func mlibAddPointedLancetZ(stone, glass, metal *mlibSubmesh, cx, y0, z, w, h, signZ float64) {
	halfW := w * 0.5
	archH := w * 0.72
	rectH := h - archH
	if rectH < 0.25 {
		rectH = 0.25
	}
	frameT := mlibClamp(w*0.12, 0.08, 0.18)
	zOut := z + signZ*0.14
	zGlass := z + signZ*0.05
	zMin, zMax := z, zOut
	if zMin > zMax {
		zMin, zMax = zMax, zMin
	}
	gMin, gMax := z, zGlass
	if gMin > gMax {
		gMin, gMax = gMax, gMin
	}

	mlibAddBox(stone, cx-halfW-frameT, y0-frameT*0.8, zMin, cx+halfW+frameT, y0, zMax)
	mlibAddBox(stone, cx-halfW-frameT, y0, zMin, cx-halfW, y0+rectH, zMax)
	mlibAddBox(stone, cx+halfW, y0, zMin, cx+halfW+frameT, y0+rectH, zMax)
	mlibAddBox(glass, cx-halfW, y0, gMin, cx+halfW, y0+rectH, gMax)
	mlibAddBox(metal, cx-0.03, y0, gMin, cx+0.03, y0+rectH+archH*0.85, zMax)

	// Pointed lancet triangular head.
	n := mlibVec3{0, 0, signZ}
	mlibAddTriWithNormal(glass,
		mlibVec3{cx - halfW, y0 + rectH, zGlass},
		mlibVec3{cx + halfW, y0 + rectH, zGlass},
		mlibVec3{cx, y0 + rectH + archH, zGlass},
		n, 0, 0, 1, 0, 0.5, 1)
	// Pointed stone hood molding.
	mlibAddQuadWithNormal(stone,
		mlibVec3{cx - halfW, y0 + rectH, zOut},
		mlibVec3{cx - halfW - frameT, y0 + rectH, zOut},
		mlibVec3{cx, y0 + rectH + archH + frameT*1.2, zOut},
		mlibVec3{cx, y0 + rectH + archH, zOut},
		n, 0, 0, 1, 1)
	mlibAddQuadWithNormal(stone,
		mlibVec3{cx + halfW + frameT, y0 + rectH, zOut},
		mlibVec3{cx + halfW, y0 + rectH, zOut},
		mlibVec3{cx, y0 + rectH + archH, zOut},
		mlibVec3{cx, y0 + rectH + archH + frameT*1.2, zOut},
		n, 0, 0, 1, 1)
}

func mlibAddPointedLancetX(stone, glass, metal *mlibSubmesh, x, y0, cz, w, h, signX float64) {
	halfW := w * 0.5
	archH := w * 0.72
	rectH := h - archH
	if rectH < 0.25 {
		rectH = 0.25
	}
	frameT := mlibClamp(w*0.12, 0.08, 0.18)
	xOut := x + signX*0.14
	xGlass := x + signX*0.05
	xMin, xMax := x, xOut
	if xMin > xMax {
		xMin, xMax = xMax, xMin
	}
	gMin, gMax := x, xGlass
	if gMin > gMax {
		gMin, gMax = gMax, gMin
	}

	mlibAddBox(stone, xMin, y0-frameT*0.8, cz-halfW-frameT, xMax, y0, cz+halfW+frameT)
	mlibAddBox(stone, xMin, y0, cz-halfW-frameT, xMax, y0+rectH, cz-halfW)
	mlibAddBox(stone, xMin, y0, cz+halfW, xMax, y0+rectH, cz+halfW+frameT)
	mlibAddBox(glass, gMin, y0, cz-halfW, gMax, y0+rectH, cz+halfW)
	mlibAddBox(metal, gMin, y0, cz-0.03, xMax, y0+rectH+archH*0.85, cz+0.03)

	n := mlibVec3{signX, 0, 0}
	mlibAddTriWithNormal(glass,
		mlibVec3{xGlass, y0 + rectH, cz - halfW},
		mlibVec3{xGlass, y0 + rectH, cz + halfW},
		mlibVec3{xGlass, y0 + rectH + archH, cz},
		n, 0, 0, 1, 0, 0.5, 1)
}

func mlibAddStairsZ(m *mlibSubmesh, x0, x1, y0, y1, zTop, zBottom float64, steps int) {
	if steps < 1 || y1 <= y0 {
		return
	}
	dy := (y1 - y0) / float64(steps)
	dz := (zBottom - zTop) / float64(steps)
	for i := 0; i < steps; i++ {
		sy1 := y1 - float64(i)*dy
		sz0 := zTop + float64(i)*dz
		sz1 := sz0 + dz
		if sz0 > sz1 {
			sz0, sz1 = sz1, sz0
		}
		mlibAddBox(m, x0, y0, sz0, x1, sy1, sz1)
	}
}

func mlibAddBookcaseAlongZ(b *mlibBuckets, rng *mlibRNG, wallX, wallSign, z0, z1, y0, y1, depth float64, shelves int) {
	xIn := wallX - wallSign*depth
	xMin, xMax := wallX, xIn
	if xMin > xMax {
		xMin, xMax = xMax, xMin
	}
	// Backboard, top cornice, base plinth.
	mlibAddBox(b.wood, xMin, y0, z0, xMax, y0+0.14, z1)
	mlibAddBox(b.wood, xMin, y1-0.16, z0, xMax, y1, z1)

	// Vertical dividers every ~1.4m.
	bays := mlibClampInt(int((z1-z0)/1.45), 2, 10)
	for i := 0; i <= bays; i++ {
		bz := z0 + float64(i)/float64(bays)*(z1-z0)
		mlibAddBox(b.wood, xMin, y0, bz-0.045, xMax, y1, bz+0.045)
	}

	// Horizontal shelves + rows of colorful books.
	innerH := (y1 - 0.16) - (y0 + 0.14)
	stepY := innerH / float64(shelves)
	bookBuckets := []*mlibSubmesh{b.booksA, b.booksB, b.booksC}
	for s := 0; s < shelves; s++ {
		sy := y0 + 0.14 + float64(s)*stepY
		if s > 0 {
			mlibAddBox(b.wood, xMin, sy-0.035, z0, xMax, sy, z1)
		}
		// Fill each bay with clusters of varied book blocks.
		for bay := 0; bay < bays; bay++ {
			bz0 := z0 + float64(bay)/float64(bays)*(z1-z0) + 0.06
			bz1 := z0 + float64(bay+1)/float64(bays)*(z1-z0) - 0.06
			curZ := bz0
			for curZ < bz1-0.10 {
				bw := 0.09 + rng.Float64()*0.13
				if curZ+bw > bz1 {
					bw = bz1 - curZ
				}
				bh := stepY * (0.58 + rng.Float64()*0.26)
				bd := depth * (0.62 + rng.Float64()*0.24)
				bx0 := wallX - wallSign*bd
				bx1 := wallX - wallSign*0.04
				if bx0 > bx1 {
					bx0, bx1 = bx1, bx0
				}
				bk := bookBuckets[int(rng.NextUint64()%uint64(len(bookBuckets)))]
				mlibAddBox(bk, bx0, sy, curZ, bx1, sy+bh, curZ+bw-0.012)
				curZ += bw
			}
		}
	}
}

func mlibAddBookcaseAlongX(b *mlibBuckets, rng *mlibRNG, x0, x1, wallZ, y0, y1, depth float64, shelves int) {
	zMin, zMax := wallZ, wallZ+depth
	mlibAddBox(b.wood, x0, y0, zMin, x1, y0+0.14, zMax)
	mlibAddBox(b.wood, x0, y1-0.16, zMin, x1, y1, zMax)

	bays := mlibClampInt(int((x1-x0)/1.45), 2, 8)
	for i := 0; i <= bays; i++ {
		bx := x0 + float64(i)/float64(bays)*(x1-x0)
		mlibAddBox(b.wood, bx-0.045, y0, zMin, bx+0.045, y1, zMax)
	}

	innerH := (y1 - 0.16) - (y0 + 0.14)
	stepY := innerH / float64(shelves)
	bookBuckets := []*mlibSubmesh{b.booksA, b.booksB, b.booksC}
	for s := 0; s < shelves; s++ {
		sy := y0 + 0.14 + float64(s)*stepY
		if s > 0 {
			mlibAddBox(b.wood, x0, sy-0.035, zMin, x1, sy, zMax)
		}
		for bay := 0; bay < bays; bay++ {
			bx0 := x0 + float64(bay)/float64(bays)*(x1-x0) + 0.06
			bx1 := x0 + float64(bay+1)/float64(bays)*(x1-x0) - 0.06
			curX := bx0
			for curX < bx1-0.10 {
				bw := 0.09 + rng.Float64()*0.13
				if curX+bw > bx1 {
					bw = bx1 - curX
				}
				bh := stepY * (0.58 + rng.Float64()*0.26)
				bd := depth * (0.62 + rng.Float64()*0.24)
				bk := bookBuckets[int(rng.NextUint64()%uint64(len(bookBuckets)))]
				mlibAddBox(bk, curX, sy, wallZ+0.04, curX+bw-0.012, sy+bh, wallZ+bd)
				curX += bw
			}
		}
	}
}

func mlibAddBrassRailingZ(metal *mlibSubmesh, x, y0, z0, z1, h float64) {
	mlibAddBox(metal, x-0.04, y0+h-0.05, z0, x+0.04, y0+h, z1)
	mlibAddBox(metal, x-0.03, y0+0.08, z0, x+0.03, y0+0.13, z1)
	posts := mlibClampInt(int((z1-z0)/0.42), 4, 24)
	for i := 0; i <= posts; i++ {
		pz := z0 + float64(i)/float64(posts)*(z1-z0)
		r := 0.022
		if i == 0 || i == posts {
			r = 0.045
		}
		mlibAddCylinderY(metal, x, pz, y0, y0+h, r, r, 6, true, true)
	}
}

func mlibAddBrassRailingX(metal *mlibSubmesh, x0, x1, y0, z, h float64) {
	mlibAddBox(metal, x0, y0+h-0.05, z-0.04, x1, y0+h, z+0.04)
	mlibAddBox(metal, x0, y0+0.08, z-0.03, x1, y0+0.13, z+0.03)
	posts := mlibClampInt(int((x1-x0)/0.42), 4, 24)
	for i := 0; i <= posts; i++ {
		px := x0 + float64(i)/float64(posts)*(x1-x0)
		r := 0.022
		if i == 0 || i == posts {
			r = 0.045
		}
		mlibAddCylinderY(metal, px, z, y0, y0+h, r, r, 6, true, true)
	}
}

func mlibAddReadingTable(b *mlibBuckets, cx, cz, y0, w, l, h float64, segs int) {
	// Tabletop + apron + 4 turned legs.
	mlibAddBox(b.wood, cx-w*0.5, y0+h-0.07, cz-l*0.5, cx+w*0.5, y0+h, cz+l*0.5)
	mlibAddBox(b.wood, cx-w*0.44, y0+h-0.18, cz-l*0.46, cx+w*0.44, y0+h-0.07, cz+l*0.46)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := cx + sx*(w*0.42)
			lz := cz + sz*(l*0.43)
			mlibAddCylinderY(b.wood, lx, lz, y0, y0+h-0.07, 0.055, 0.042, 8, true, true)
		}
	}

	// Glowing green banker lamps along the table centerline.
	lamps := 2
	if l < 2.8 {
		lamps = 1
	}
	for i := 0; i < lamps; i++ {
		lz := cz
		if lamps == 2 {
			lz = cz + (float64(i)*2.0-1.0)*(l*0.26)
		}
		ty := y0 + h
		mlibAddCylinderY(b.metal, cx, lz, ty, ty+0.04, 0.11, 0.09, segs, true, true)
		mlibAddCylinderY(b.metal, cx, lz, ty+0.04, ty+0.34, 0.02, 0.018, 8, true, true)
		// Glowing emerald banker shade.
		mlibAddBox(b.emissive, cx-0.14, ty+0.28, lz-0.10, cx+0.14, ty+0.40, lz+0.10)
	}

	// Reading chairs on both sides of the table.
	chairsPerSide := mlibClampInt(int(l/1.35), 1, 3)
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < chairsPerSide; i++ {
			t := 0.5
			if chairsPerSide > 1 {
				t = float64(i) / float64(chairsPerSide-1)
			}
			chX := cx + sx*(w*0.5+0.28)
			chZ := cz - l*0.32 + t*(l*0.64)
			seatH := 0.46
			mlibAddBox(b.wood, chX-0.22, y0+seatH-0.04, chZ-0.22, chX+0.22, y0+seatH, chZ+0.22)
			mlibAddBox(b.wood, chX+sx*0.17, y0+seatH, chZ-0.21, chX+sx*0.22, y0+seatH+0.44, chZ+0.21)
			for _, lx := range []float64{-0.18, 0.18} {
				for _, lz := range []float64{-0.18, 0.18} {
					mlibAddBox(b.wood, chX+lx-0.025, y0, chZ+lz-0.025, chX+lx+0.025, y0+seatH-0.04, chZ+lz+0.025)
				}
			}
		}
	}
}

// --- Core Mesh Primitives ---

type mlibSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mlibSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mlibNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mlibSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mlibVec3 struct {
	x, y, z float64
}

func mlibAdd(a, b mlibVec3) mlibVec3 { return mlibVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mlibSub(a, b mlibVec3) mlibVec3 { return mlibVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mlibScale(a mlibVec3, s float64) mlibVec3 { return mlibVec3{a.x * s, a.y * s, a.z * s} }

func mlibDot(a, b mlibVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mlibCross(a, b mlibVec3) mlibVec3 {
	return mlibVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mlibUnit(a mlibVec3) mlibVec3 {
	nx, ny, nz := mlibNormalize3(a.x, a.y, a.z)
	return mlibVec3{nx, ny, nz}
}

func mlibOrthoBasis(axis mlibVec3) (mlibVec3, mlibVec3, mlibVec3) {
	w := mlibUnit(axis)
	ref := mlibVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mlibVec3{1, 0, 0}
	}
	u := mlibUnit(mlibCross(ref, w))
	v := mlibUnit(mlibCross(w, u))
	return u, v, w
}

func mlibAddTriWithNormal(m *mlibSubmesh, a, b, c, desiredN mlibVec3, au, av, bu, bv, cu, cv float64) {
	n := mlibUnit(desiredN)
	gn := mlibCross(mlibSub(b, a), mlibSub(c, a))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, cu, cv)
	if mlibDot(gn, n) < 0 {
		m.AddTri(ia, ic, ib)
	} else {
		m.AddTri(ia, ib, ic)
	}
}

func mlibAddQuadWithNormal(m *mlibSubmesh, a, b, c, d, desiredN mlibVec3, u0, v0, u1, v1 float64) {
	n := mlibUnit(desiredN)
	gn := mlibCross(mlibSub(b, a), mlibSub(c, a))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	if mlibDot(gn, n) < 0 {
		m.AddTri(ia, ic, ib)
		m.AddTri(ia, id, ic)
	} else {
		m.AddTri(ia, ib, ic)
		m.AddTri(ia, ic, id)
	}
}

func mlibAddBox(m *mlibSubmesh, x0, y0, z0, x1, y1, z1 float64) {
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
	if dx < 1e-7 || dy < 1e-7 || dz < 1e-7 {
		return
	}
	p000 := mlibVec3{x0, y0, z0}
	p100 := mlibVec3{x1, y0, z0}
	p110 := mlibVec3{x1, y1, z0}
	p010 := mlibVec3{x0, y1, z0}
	p001 := mlibVec3{x0, y0, z1}
	p101 := mlibVec3{x1, y0, z1}
	p111 := mlibVec3{x1, y1, z1}
	p011 := mlibVec3{x0, y1, z1}

	mlibAddQuadWithNormal(m, p001, p101, p111, p011, mlibVec3{0, 0, 1}, 0, 0, dx, dy)
	mlibAddQuadWithNormal(m, p100, p000, p010, p110, mlibVec3{0, 0, -1}, 0, 0, dx, dy)
	mlibAddQuadWithNormal(m, p101, p100, p110, p111, mlibVec3{1, 0, 0}, 0, 0, dz, dy)
	mlibAddQuadWithNormal(m, p000, p001, p011, p010, mlibVec3{-1, 0, 0}, 0, 0, dz, dy)
	mlibAddQuadWithNormal(m, p011, p111, p110, p010, mlibVec3{0, 1, 0}, 0, 0, dx, dz)
	mlibAddQuadWithNormal(m, p000, p100, p101, p001, mlibVec3{0, -1, 0}, 0, 0, dx, dz)
}

func mlibAddCylinderY(m *mlibSubmesh, cx, cz, y0, y1, r0, r1 float64, sides int, capBottom, capTop bool) {
	mlibAddCylinderOriented(m, mlibVec3{cx, y0, cz}, mlibVec3{cx, y1, cz}, r0, r1, sides, 0, sides <= 8, capBottom, capTop)
}

func mlibAddCylinderOriented(m *mlibSubmesh, p0, p1 mlibVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mlibSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mlibOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mlibVec3, rad, angle float64) mlibVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mlibAdd(base, mlibAdd(mlibScale(uAxis, rad*c), mlibScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mlibVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mlibAdd(mlibScale(uAxis, c), mlibScale(vAxis, s))
		return mlibUnit(mlibAdd(mlibScale(radDir, nr), mlibScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			mlibAddQuadWithNormal(m, a, b, c, d, n, u0, 0, u1, 1)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			gn := mlibCross(mlibSub(b, a), mlibSub(c, a))
			if mlibDot(gn, n0) < 0 {
				m.AddTri(va, vc, vb)
				m.AddTri(va, vd, vc)
			} else {
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			}
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mlibScale(wAxis, -1)
		for s := 0; s < sides; s++ {
			t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
			mlibAddTriWithNormal(m, p0, ringPt(p0, r0, t1), ringPt(p0, r0, t0), nStart,
				0.5, 0.5, 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1), 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0))
		}
	}
	if capEnd && r1 > 1e-6 {
		for s := 0; s < sides; s++ {
			t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
			mlibAddTriWithNormal(m, p1, ringPt(p1, r1, t0), ringPt(p1, r1, t1), wAxis,
				0.5, 0.5, 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0), 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1))
		}
	}
}

func mlibAddDome(m *mlibSubmesh, cx, y0, cz, r, h float64, segs, rings int) {
	if segs < 6 || rings < 3 || r <= 0 || h <= 0 {
		return
	}
	for ri := 0; ri < rings; ri++ {
		phi0 := (math.Pi * 0.5) * float64(ri) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(ri+1) / float64(rings)
		r0, yy0 := r*math.Cos(phi0), y0+h*math.Sin(phi0)
		r1, yy1 := r*math.Cos(phi1), y0+h*math.Sin(phi1)
		v0 := float64(ri) / float64(rings)
		v1 := float64(ri+1) / float64(rings)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			p00 := mlibVec3{cx + r0*c0, yy0, cz + r0*s0}
			p10 := mlibVec3{cx + r0*c1, yy0, cz + r0*s1}
			p11 := mlibVec3{cx + r1*c1, yy1, cz + r1*s1}
			p01 := mlibVec3{cx + r1*c0, yy1, cz + r1*s0}

			n00 := mlibUnit(mlibVec3{math.Cos(phi0) * c0 / r, math.Sin(phi0) / h, math.Cos(phi0) * s0 / r})
			n10 := mlibUnit(mlibVec3{math.Cos(phi0) * c1 / r, math.Sin(phi0) / h, math.Cos(phi0) * s1 / r})
			n11 := mlibUnit(mlibVec3{math.Cos(phi1) * c1 / r, math.Sin(phi1) / h, math.Cos(phi1) * s1 / r})
			n01 := mlibUnit(mlibVec3{math.Cos(phi1) * c0 / r, math.Sin(phi1) / h, math.Cos(phi1) * s0 / r})

			if ri == rings-1 {
				mlibAddTriWithNormal(m, p00, p01, p10, n00, u0, v0, u0, v1, u1, v0)
			} else {
				va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
				vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
				vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
				vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)
				gn := mlibCross(mlibSub(p10, p00), mlibSub(p11, p00))
				if mlibDot(gn, n00) < 0 {
					m.AddTri(va, vc, vb)
					m.AddTri(va, vd, vc)
				} else {
					m.AddTri(va, vb, vc)
					m.AddTri(va, vc, vd)
				}
			}
		}
	}
}

func mlibAddDomeRib(m *mlibSubmesh, cx, y0, cz, r, h, ang, ribR float64, steps int) {
	ca, sa := math.Cos(ang), math.Sin(ang)
	for i := 0; i < steps; i++ {
		phi0 := (math.Pi * 0.48) * float64(i) / float64(steps)
		phi1 := (math.Pi * 0.48) * float64(i+1) / float64(steps)
		p0 := mlibVec3{cx + r*math.Cos(phi0)*ca, y0 + h*math.Sin(phi0), cz + r*math.Cos(phi0)*sa}
		p1 := mlibVec3{cx + r*math.Cos(phi1)*ca, y0 + h*math.Sin(phi1), cz + r*math.Cos(phi1)*sa}
		mlibAddCylinderOriented(m, p0, p1, ribR, ribR, 6, 0, true, i == 0, i == steps-1)
	}
}

func mlibAddSphere(m *mlibSubmesh, cx, cy, cz, r float64, segs, rings int) {
	if segs < 6 || rings < 4 || r <= 0 {
		return
	}
	for ri := 0; ri < rings; ri++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(ri)/float64(rings)
		phi1 := -math.Pi*0.5 + math.Pi*float64(ri+1)/float64(rings)
		r0, y0 := r*math.Cos(phi0), cy+r*math.Sin(phi0)
		r1, y1 := r*math.Cos(phi1), cy+r*math.Sin(phi1)
		v0 := float64(ri) / float64(rings)
		v1 := float64(ri+1) / float64(rings)
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			p00 := mlibVec3{cx + r0*c0, y0, cz + r0*s0}
			p10 := mlibVec3{cx + r0*c1, y0, cz + r0*s1}
			p11 := mlibVec3{cx + r1*c1, y1, cz + r1*s1}
			p01 := mlibVec3{cx + r1*c0, y1, cz + r1*s0}

			n00 := mlibUnit(mlibSub(p00, mlibVec3{cx, cy, cz}))
			n10 := mlibUnit(mlibSub(p10, mlibVec3{cx, cy, cz}))
			n11 := mlibUnit(mlibSub(p11, mlibVec3{cx, cy, cz}))
			n01 := mlibUnit(mlibSub(p01, mlibVec3{cx, cy, cz}))

			if ri == 0 {
				mlibAddTriWithNormal(m, p00, p11, p01, n11, u0, v0, u1, v1, u0, v1)
			} else if ri == rings-1 {
				mlibAddTriWithNormal(m, p00, p10, p01, n00, u0, v0, u1, v0, u0, v1)
			} else {
				va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
				vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
				vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
				vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)
				gn := mlibCross(mlibSub(p10, p00), mlibSub(p11, p00))
				if mlibDot(gn, n00) < 0 {
					m.AddTri(va, vc, vb)
					m.AddTri(va, vd, vc)
				} else {
					m.AddTri(va, vb, vc)
					m.AddTri(va, vc, vd)
				}
			}
		}
	}
}

func mlibAddOctahedron(m *mlibSubmesh, cx, cy, cz, r, h float64) {
	top := mlibVec3{cx, cy + h, cz}
	bot := mlibVec3{cx, cy - h, cz}
	pts := [4]mlibVec3{
		{cx + r, cy, cz},
		{cx, cy, cz + r},
		{cx - r, cy, cz},
		{cx, cy, cz - r},
	}
	for i := 0; i < 4; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%4]
		nTop := mlibUnit(mlibCross(mlibSub(p1, p0), mlibSub(top, p0)))
		if mlibDot(nTop, mlibSub(mlibScale(mlibAdd(mlibAdd(p0, p1), top), 1.0/3.0), mlibVec3{cx, cy, cz})) < 0 {
			nTop = mlibScale(nTop, -1)
		}
		mlibAddTriWithNormal(m, p0, p1, top, nTop, 0, 0, 1, 0, 0.5, 1)

		nBot := mlibUnit(mlibCross(mlibSub(p0, p1), mlibSub(bot, p1)))
		if mlibDot(nBot, mlibSub(mlibScale(mlibAdd(mlibAdd(p0, p1), bot), 1.0/3.0), mlibVec3{cx, cy, cz})) < 0 {
			nBot = mlibScale(nBot, -1)
		}
		mlibAddTriWithNormal(m, p1, p0, bot, nBot, 0, 0, 1, 0, 0.5, 1)
	}
}

func mlibAddTorusY(m *mlibSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	mlibAddTorusOriented(m, mlibVec3{cx, cy, cz}, mlibVec3{0, 1, 0}, majorR, minorR, majorSegs, minorSegs)
}

func mlibAddTorusOriented(m *mlibSubmesh, center, axis mlibVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mlibOrthoBasis(axis)
	ringPtNorm := func(a, b float64) (mlibVec3, mlibVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mlibAdd(mlibScale(uAxis, ca), mlibScale(vAxis, sa))
		n := mlibUnit(mlibAdd(mlibScale(radDir, cb), mlibScale(wAxis, sb)))
		p := mlibAdd(center, mlibAdd(mlibScale(radDir, majorR+minorR*cb), mlibScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			gn := mlibCross(mlibSub(p10, p00), mlibSub(p11, p00))
			if mlibDot(gn, n00) < 0 {
				m.AddTri(va, vc, vb)
				m.AddTri(va, vd, vc)
			} else {
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// --- Numeric, Color, RNG, and IO Utilities ---

func mlibNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mlibClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mlibClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mlibVec4(rgb [3]float64, a float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: a}
}

type mlibRNG struct {
	state uint64
}

func mlibNewRNG(seed int64) *mlibRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlibRNG{state: s}
}

func (r *mlibRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlibRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mlibCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mlibCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlibCleanZero(v[0]), mlibCleanZero(v[1]), mlibCleanZero(v[2])}
}

func mlibIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mlibParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mlibSRGBToLinear(float64(r) / 255.0),
		mlibSRGBToLinear(float64(g) / 255.0),
		mlibSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mlibSRGBToLinear(c float64) float64 {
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

func mlibWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshlibrary-*.tmp")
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
