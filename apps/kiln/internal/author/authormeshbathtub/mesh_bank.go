package authormeshbathtub

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mbankDefaultPreset    = "classical"
	mbankDefaultVaultOpen = 0.0
	mbankDefaultSegments  = 24
	mbankDefaultSeed      = int64(1)

	mbankMinColumns  = 2
	mbankMaxColumns  = 16
	mbankMinSteps    = 1
	mbankMaxSteps    = 12
	mbankMinSegments = 8
	mbankMaxSegments = 64
)

// MeshBankOptions configures BuildMeshBank and WriteMeshBankGLB.
type MeshBankOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	Height      float64
	Columns     int
	Steps       int
	VaultOpen   float64
	Segments    int
	Seed        int64
	StoneColor  string
	MetalColor  string
	GoldColor   string
	GlassColor  string
	AccentColor string
}

// MeshBankPresetDefaults returns the default dimensions, column/fin count, and step count for a bank preset.
func MeshBankPresetDefaults(preset string) (width, depth, height float64, columns, steps int) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "frontier":
		return 11.0, 9.5, 7.2, 4, 3
	case "artdeco":
		return 14.0, 11.0, 13.5, 6, 4
	case "vault":
		return 8.0, 8.0, 4.6, 8, 2
	case "cyberpunk":
		return 15.0, 12.0, 14.0, 6, 3
	default: // classical
		return 16.0, 12.0, 10.5, 6, 5
	}
}

// DefaultMeshBankOptions returns the default neoclassical grand bank generator options.
func DefaultMeshBankOptions() MeshBankOptions {
	w, d, h, cols, steps := MeshBankPresetDefaults(mbankDefaultPreset)
	return MeshBankOptions{
		Preset:    mbankDefaultPreset,
		Width:     w,
		Depth:     d,
		Height:    h,
		Columns:   cols,
		Steps:     steps,
		VaultOpen: mbankDefaultVaultOpen,
		Segments:  mbankDefaultSegments,
		Seed:      mbankDefaultSeed,
	}
}

// MeshBankReport summarizes a BuildMeshBank or WriteMeshBankGLB run.
type MeshBankReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Columns   int        `json:"columns"`
	Steps     int        `json:"steps"`
	VaultOpen float64    `json:"vaultOpen"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbankPaletteHex struct {
	stone  string
	metal  string
	gold   string
	glass  string
	accent string
}

func mbankPresetPalette(preset string) mbankPaletteHex {
	switch preset {
	case "frontier":
		return mbankPaletteHex{
			stone:  "#8e3e2f", // weathered red brick
			metal:  "#4c5056", // stamped tin & wrought iron
			gold:   "#c89d3c", // tarnished brass signage
			glass:  "#293b47", // dark saloon/teller glass
			accent: "#7a5434", // timber boardwalk planks
		}
	case "artdeco":
		return mbankPaletteHex{
			stone:  "#c9c1b2", // warm carved limestone
			metal:  "#3b3630", // patinated architectural bronze
			gold:   "#d4af37", // gilded Art Deco brass
			glass:  "#20303c", // recessed dark lobby glass
			accent: "#f4c97a", // warm uplight sconce glow
		}
	case "vault":
		return mbankPaletteHex{
			stone:  "#5d6166", // reinforced vault concrete
			metal:  "#9aa4ad", // brushed hardened steel
			gold:   "#cfa23a", // brass locking wheel & deposit boxes
			glass:  "#3a5668", // armored day-gate glass
			accent: "#28d67a", // vault status indicator LED
		}
	case "cyberpunk":
		return mbankPaletteHex{
			stone:  "#262b33", // dark armored composite
			metal:  "#3e4754", // brushed dark titanium
			gold:   "#e0a82e", // corporate gold trim
			glass:  "#1a3c4d", // reinforced cyan-tinted atrium glass
			accent: "#1ce8ff", // holographic ticker cyan
		}
	default: // classical
		return mbankPaletteHex{
			stone:  "#d8d2c6", // monumental marble & granite
			metal:  "#4a3c2e", // heavy architectural bronze & iron bars
			gold:   "#d4af46", // gilded brass clock & trim
			glass:  "#243542", // dark tinted teller glass
			accent: "#8c867c", // darker granite plinth & steps
		}
	}
}

type mbankNormalizedOpts struct {
	preset      string
	width       float64
	depth       float64
	height      float64
	columns     int
	steps       int
	vaultOpen   float64
	segments    int
	seed        int64
	stoneColor  [3]float64
	metalColor  [3]float64
	goldColor   [3]float64
	glassColor  [3]float64
	accentColor [3]float64
}

func mbankNormalizeOptions(opts MeshBankOptions) (mbankNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mbankDefaultPreset
	}
	switch preset {
	case "classical", "frontier", "artdeco", "vault", "cyberpunk":
	default:
		return mbankNormalizedOpts{}, fmt.Errorf("gen mesh bank: unsupported preset %q (want classical, frontier, artdeco, vault, or cyberpunk)", opts.Preset)
	}

	if !mbankIsFinite(opts.Width) || opts.Width <= 0 {
		return mbankNormalizedOpts{}, fmt.Errorf("gen mesh bank: width must be finite and > 0, got %v", opts.Width)
	}
	if !mbankIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mbankNormalizedOpts{}, fmt.Errorf("gen mesh bank: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mbankIsFinite(opts.Height) || opts.Height <= 0 {
		return mbankNormalizedOpts{}, fmt.Errorf("gen mesh bank: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Columns < mbankMinColumns || opts.Columns > mbankMaxColumns {
		return mbankNormalizedOpts{}, fmt.Errorf("gen mesh bank: columns must be in [%d, %d], got %d", mbankMinColumns, mbankMaxColumns, opts.Columns)
	}
	if opts.Steps < mbankMinSteps || opts.Steps > mbankMaxSteps {
		return mbankNormalizedOpts{}, fmt.Errorf("gen mesh bank: steps must be in [%d, %d], got %d", mbankMinSteps, mbankMaxSteps, opts.Steps)
	}
	if !mbankIsFinite(opts.VaultOpen) || opts.VaultOpen < 0 || opts.VaultOpen > 1 {
		return mbankNormalizedOpts{}, fmt.Errorf("gen mesh bank: vault-open must be in [0, 1], got %v", opts.VaultOpen)
	}
	if opts.Segments < mbankMinSegments || opts.Segments > mbankMaxSegments {
		return mbankNormalizedOpts{}, fmt.Errorf("gen mesh bank: segments must be in [%d, %d], got %d", mbankMinSegments, mbankMaxSegments, opts.Segments)
	}

	pal := mbankPresetPalette(preset)
	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mbankParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := parseOrDefault(opts.StoneColor, pal.stone, "stone-color")
	if err != nil {
		return mbankNormalizedOpts{}, err
	}
	metalColor, err := parseOrDefault(opts.MetalColor, pal.metal, "metal-color")
	if err != nil {
		return mbankNormalizedOpts{}, err
	}
	goldColor, err := parseOrDefault(opts.GoldColor, pal.gold, "gold-color")
	if err != nil {
		return mbankNormalizedOpts{}, err
	}
	glassColor, err := parseOrDefault(opts.GlassColor, pal.glass, "glass-color")
	if err != nil {
		return mbankNormalizedOpts{}, err
	}
	accentColor, err := parseOrDefault(opts.AccentColor, pal.accent, "accent-color")
	if err != nil {
		return mbankNormalizedOpts{}, err
	}

	return mbankNormalizedOpts{
		preset:      preset,
		width:       opts.Width,
		depth:       opts.Depth,
		height:      opts.Height,
		columns:     opts.Columns,
		steps:       opts.Steps,
		vaultOpen:   opts.VaultOpen,
		segments:    opts.Segments,
		seed:        opts.Seed,
		stoneColor:  stoneColor,
		metalColor:  metalColor,
		goldColor:   goldColor,
		glassColor:  glassColor,
		accentColor: accentColor,
	}, nil
}

// BuildMeshBank constructs a deterministic procedural bank building or vault chamber model.
func BuildMeshBank(opts MeshBankOptions) (*scenemodel.Built, MeshBankReport, error) {
	cfg, err := mbankNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBankReport{}, err
	}

	rng := mbankNewRNG(cfg.seed)
	mats := mbankMakeMaterials(cfg)

	stone := mbankNewSubmesh(mats.stone)
	metal := mbankNewSubmesh(mats.metal)
	gold := mbankNewSubmesh(mats.gold)
	glass := mbankNewSubmesh(mats.glass)
	accent := mbankNewSubmesh(mats.accent)

	switch cfg.preset {
	case "classical":
		mbankBuildClassical(cfg, rng, stone, metal, gold, glass, accent)
	case "frontier":
		mbankBuildFrontier(cfg, rng, stone, metal, gold, glass, accent)
	case "artdeco":
		mbankBuildArtDeco(cfg, rng, stone, metal, gold, glass, accent)
	case "vault":
		mbankBuildVault(cfg, rng, stone, metal, gold, glass, accent)
	case "cyberpunk":
		mbankBuildCyberpunk(cfg, rng, stone, metal, gold, glass, accent)
	}

	allSubmeshes := []*mbankSubmesh{stone, metal, gold, glass, accent}
	parts := make([]scenemodel.Part, 0, len(allSubmeshes))
	matNames := make([]string, 0, len(allSubmeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range allSubmeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, p := range sm.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   sm.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sm.indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshBankReport{}, fmt.Errorf("gen mesh bank: preset %q produced no geometry", cfg.preset)
	}

	nodeName := "bank_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBankReport{}, fmt.Errorf("gen mesh bank: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshBankReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Columns:   cfg.columns,
		Steps:     cfg.steps,
		VaultOpen: cfg.vaultOpen,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbankCleanVec3(bMin),
		BoundsMax: mbankCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBankGLB generates a procedural bank building or vault model and writes it atomically to outPath.
func WriteMeshBankGLB(outPath string, opts MeshBankOptions) (MeshBankReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBankReport{}, errors.New("gen mesh bank: output path is required")
	}

	built, rep, err := BuildMeshBank(opts)
	if err != nil {
		return MeshBankReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBankReport{}, fmt.Errorf("gen mesh bank: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBankReport{}, fmt.Errorf("gen mesh bank: mkdir: %w", err)
	}
	if err := mbankWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBankReport{}, fmt.Errorf("gen mesh bank: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type mbankMaterialSet struct {
	stone  scenemodel.Material
	metal  scenemodel.Material
	gold   scenemodel.Material
	glass  scenemodel.Material
	accent scenemodel.Material
}

func mbankMakeMaterials(cfg mbankNormalizedOpts) mbankMaterialSet {
	stoneRough := float32(0.84)
	stoneMetal := float32(0.0)
	metalRough := float32(0.32)
	metalMetal := float32(0.88)
	goldRough := float32(0.24)
	goldMetal := float32(0.92)
	glassRough := float32(0.10)
	glassMetal := float32(0.15)
	accentRough := float32(0.75)
	accentMetal := float32(0.0)
	accentEmissive := math3d.Vec3{}

	stoneName := "bank_marble_stone"
	metalName := "bank_bronze_steel"
	goldName := "bank_gilded_brass"
	glassName := "bank_tinted_glass"
	accentName := "bank_granite_trim"

	switch cfg.preset {
	case "frontier":
		stoneName = "bank_red_brick"
		stoneRough = 0.88
		metalName = "bank_stamped_tin"
		metalRough = 0.40
		metalMetal = 0.82
		goldName = "bank_brass_signage"
		accentName = "bank_timber_boardwalk"
		accentRough = 0.86
	case "artdeco":
		stoneName = "bank_limestone"
		stoneRough = 0.80
		metalName = "bank_deco_bronze"
		metalRough = 0.34
		goldName = "bank_deco_brass"
		accentName = "bank_deco_sconce"
		accentRough = 0.25
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 1.4),
			Y: float32(cfg.accentColor[1] * 1.3),
			Z: float32(cfg.accentColor[2] * 1.0),
		}
	case "vault":
		stoneName = "bank_vault_concrete"
		stoneRough = 0.90
		metalName = "bank_brushed_steel"
		metalRough = 0.26
		metalMetal = 0.92
		goldName = "bank_vault_brass"
		glassName = "bank_armored_glass"
		accentName = "bank_vault_status"
		accentRough = 0.20
		// Status glow intensifies when vault is open.
		gain := 1.4 + 0.8*cfg.vaultOpen
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * gain),
			Y: float32(cfg.accentColor[1] * gain),
			Z: float32(cfg.accentColor[2] * gain),
		}
	case "cyberpunk":
		stoneName = "bank_armored_composite"
		stoneRough = 0.56
		stoneMetal = 0.22
		metalName = "bank_dark_titanium"
		metalRough = 0.30
		metalMetal = 0.90
		goldName = "bank_credit_gold"
		glassName = "bank_atrium_glass"
		glassRough = 0.08
		accentName = "bank_holo_ticker"
		accentRough = 0.18
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 2.2),
			Y: float32(cfg.accentColor[1] * 2.2),
			Z: float32(cfg.accentColor[2] * 2.2),
		}
	}

	return mbankMaterialSet{
		stone: scenemodel.Material{
			Name:      stoneName,
			BaseColor: mbankVec4Color(cfg.stoneColor),
			Roughness: stoneRough,
			Metallic:  stoneMetal,
		},
		metal: scenemodel.Material{
			Name:      metalName,
			BaseColor: mbankVec4Color(cfg.metalColor),
			Roughness: metalRough,
			Metallic:  metalMetal,
		},
		gold: scenemodel.Material{
			Name:      goldName,
			BaseColor: mbankVec4Color(cfg.goldColor),
			Roughness: goldRough,
			Metallic:  goldMetal,
		},
		glass: scenemodel.Material{
			Name:      glassName,
			BaseColor: mbankVec4Color(cfg.glassColor),
			Roughness: glassRough,
			Metallic:  glassMetal,
		},
		accent: scenemodel.Material{
			Name:      accentName,
			BaseColor: mbankVec4Color(cfg.accentColor),
			Roughness: accentRough,
			Metallic:  accentMetal,
			Emissive:  accentEmissive,
		},
	}
}

// ============================================================================
// Preset 1: Classical (Neoclassical Marble & Granite Grand Bank)
// ============================================================================

func mbankBuildClassical(cfg mbankNormalizedOpts, rng *mbankRNG, stone, metal, gold, glass, accent *mbankSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	podiumH := H * 0.13
	entabH := H * 0.11
	pedimentH := H * 0.19
	colH := H - podiumH - entabH - pedimentH
	if colH < H*0.35 {
		colH = H * 0.35
	}

	porticoD := D * 0.22
	hallD := D - porticoD
	hallZCenter := -porticoD * 0.5
	frontHallZ := hallZCenter + hallD*0.5
	porticoFrontZ := D * 0.5

	// 1. Stepped granite entry podium & main plinth.
	mbankAddBox(accent, 0, podiumH*0.5, hallZCenter, W, podiumH, hallD)
	// Portico floor slab at podium height.
	mbankAddBox(accent, 0, podiumH*0.5, frontHallZ+porticoD*0.5, W*0.98, podiumH, porticoD)

	// Stepped front stairs projecting forward from portico edge (kept inside depth footprint by recessing portico slightly or stepping down inside portico front).
	stairW := W * 0.68
	stairRun := porticoD * 0.65
	stepRise := podiumH / float64(cfg.steps)
	stepTread := stairRun / float64(cfg.steps)
	for i := 0; i < cfg.steps; i++ {
		hStep := stepRise * float64(cfg.steps-i)
		zStep := porticoFrontZ + stepTread*(float64(i)+0.5)
		mbankAddBox(accent, 0, hStep*0.5, zStep, stairW, hStep, stepTread*1.02)
	}
	// Flanking cheek walls beside the steps with bronze pedestal lamps.
	cheekW := (W*0.98 - stairW) * 0.42
	if cheekW < 0.35 {
		cheekW = 0.35
	}
	cheekX := stairW*0.5 + cheekW*0.5
	cheekZ := porticoFrontZ + stairRun*0.5
	for _, side := range []float64{-1, 1} {
		mbankAddBox(stone, side*cheekX, podiumH*0.55, cheekZ, cheekW, podiumH*1.10, stairRun)
		mbankAddBox(accent, side*cheekX, podiumH*1.12, cheekZ, cheekW*1.08, podiumH*0.08, stairRun*1.04)
		// Bronze & brass entry lantern on each cheek wall front.
		lx := side * cheekX
		lz := porticoFrontZ + stairRun*0.82
		ly := podiumH * 1.16
		mbankAddCylinder(metal, lx, ly, lz, cheekW*0.24, cheekW*0.18, 0.22, 8, 0, 0, true, true)
		mbankAddCylinder(glass, lx, ly+0.22, lz, cheekW*0.16, cheekW*0.18, 0.32, 8, 0, 0, true, true)
		mbankAddCylinder(gold, lx, ly+0.54, lz, cheekW*0.20, 0.04, 0.16, 8, 0, 0, true, true)
	}

	// 2. Main banking hall block (marble & rusticated base band).
	hallYBase := podiumH
	hallH := colH + entabH*0.85
	mbankAddBox(stone, 0, hallYBase+hallH*0.5, hallZCenter, W*0.94, hallH, hallD*0.96)
	// Rusticated horizontal belt course & upper cornice around hall.
	mbankAddBox(accent, 0, hallYBase+hallH*0.18, hallZCenter, W*0.96, hallH*0.04, hallD*0.98)
	mbankAddBox(stone, 0, hallYBase+hallH-entabH*0.25, hallZCenter, W*0.99, entabH*0.5, hallD*1.01)

	// 3. Fluted Ionic columns across the portico front.
	colZ := porticoFrontZ - porticoD*0.24
	colSpan := W * 0.84
	colR := math.Min(colH*0.068, colSpan/(float64(cfg.columns)*3.1))
	if colR < 0.18 {
		colR = 0.18
	}
	for i := 0; i < cfg.columns; i++ {
		t := 0.5
		if cfg.columns > 1 {
			t = float64(i) / float64(cfg.columns-1)
		}
		cx := -colSpan*0.5 + t*colSpan
		mbankAddIonicColumn(stone, gold, cx, podiumH, colZ, colR, colH, cfg.segments)
	}

	// 4. Entablature (architrave + frieze + dentil cornice) and carved triangular pediment.
	entabY := podiumH + colH
	entabZ := (frontHallZ + porticoFrontZ) * 0.5
	entabD := porticoD * 1.10
	// Architrave
	mbankAddBox(stone, 0, entabY+entabH*0.25, entabZ, W*0.97, entabH*0.50, entabD)
	// Frieze with gilded brass lettering plaque
	mbankAddBox(accent, 0, entabY+entabH*0.65, entabZ, W*0.95, entabH*0.30, entabD*0.96)
	mbankAddBox(gold, 0, entabY+entabH*0.65, porticoFrontZ+0.03, W*0.52, entabH*0.16, 0.08)
	// Projecting cornice
	mbankAddBox(stone, 0, entabY+entabH*0.90, entabZ, W*1.02, entabH*0.22, entabD*1.08)

	// Triangular pediment spanning full building depth (gable roof + recessed tympanum).
	pedY := entabY + entabH
	pedZMin := hallZCenter - hallD*0.50
	pedZMax := porticoFrontZ + 0.06
	mbankAddPrismTri(stone, -W*0.50, W*0.50, pedY, pedY+pedimentH, pedZMin, pedZMax)
	// Slightly recessed dark tympanum backing on front face.
	mbankAddPrismTri(accent, -W*0.42, W*0.42, pedY+pedimentH*0.08, pedY+pedimentH*0.84, pedZMax-0.02, pedZMax+0.04)

	// Carved gilded-brass clock medallion centered in the pediment tympanum.
	clockR := math.Min(pedimentH*0.30, W*0.075)
	clockCY := pedY + pedimentH*0.40
	clockCZ := pedZMax + 0.06
	mbankAddAxisCylinder(gold, mbankVec3{0, clockCY, clockCZ - 0.04}, mbankVec3{0, clockCY, clockCZ + 0.08}, clockR*1.06, clockR*1.06, cfg.segments, true, true)
	mbankAddAxisCylinder(stone, mbankVec3{0, clockCY, clockCZ + 0.06}, mbankVec3{0, clockCY, clockCZ + 0.11}, clockR*0.88, clockR*0.88, cfg.segments, true, true)
	mbankAddTorus(gold, mbankVec3{0, clockCY, clockCZ + 0.10}, mbankVec3{0, 0, 1}, clockR*0.98, clockR*0.10, cfg.segments, 8)
	// Clock hands (seed-driven hour/minute position).
	hourAngle := rng.RangeFloat(0, 2*math.Pi)
	minAngle := rng.RangeFloat(0, 2*math.Pi)
	mbankAddAxisCylinder(metal, mbankVec3{0, clockCY, clockCZ + 0.13},
		mbankVec3{math.Sin(hourAngle) * clockR * 0.52, clockCY + math.Cos(hourAngle)*clockR*0.52, clockCZ + 0.13},
		clockR*0.055, clockR*0.035, 8, true, true)
	mbankAddAxisCylinder(metal, mbankVec3{0, clockCY, clockCZ + 0.15},
		mbankVec3{math.Sin(minAngle) * clockR * 0.74, clockCY + math.Cos(minAngle)*clockR*0.74, clockCZ + 0.15},
		clockR*0.04, clockR*0.025, 8, true, true)

	// 5. Heavy bronze double doors centered on the front hall facade.
	doorW := math.Min(W*0.20, 3.2)
	doorH := math.Min(colH*0.66, 4.2)
	doorZ := frontHallZ + 0.04
	// Stone portal surround & lintel
	mbankAddBox(stone, 0, podiumH+doorH+0.28, doorZ+0.08, doorW+0.80, 0.56, 0.36)
	mbankAddBox(stone, -(doorW*0.5 + 0.22), podiumH+doorH*0.5, doorZ+0.06, 0.44, doorH, 0.30)
	mbankAddBox(stone, doorW*0.5+0.22, podiumH+doorH*0.5, doorZ+0.06, 0.44, doorH, 0.30)
	// Recessed bronze door leaves + brass handles & coffered trim
	leafW := doorW*0.5 - 0.04
	for _, side := range []float64{-1, 1} {
		lx := side * (leafW*0.5 + 0.02)
		mbankAddBox(metal, lx, podiumH+doorH*0.5, doorZ+0.02, leafW, doorH, 0.14)
		// Raised decorative panels
		mbankAddBox(gold, lx, podiumH+doorH*0.30, doorZ+0.10, leafW*0.66, doorH*0.30, 0.05)
		mbankAddBox(gold, lx, podiumH+doorH*0.70, doorZ+0.10, leafW*0.66, doorH*0.30, 0.05)
		// Vertical pull handle
		hx := side * 0.16
		mbankAddAxisCylinder(gold, mbankVec3{hx, podiumH + doorH*0.42, doorZ + 0.16}, mbankVec3{hx, podiumH + doorH*0.58, doorZ + 0.16}, 0.035, 0.035, 8, true, true)
	}
	// Transom glass above doors
	mbankAddBox(glass, 0, podiumH+doorH+0.78, doorZ+0.02, doorW*0.92, 0.55, 0.08)
	mbankAddBox(metal, 0, podiumH+doorH+0.78, doorZ+0.08, doorW*0.96, 0.08, 0.06)

	// 6. Barred ground-floor teller windows (front flanking & side facades).
	winW := math.Min(W*0.11, 1.65)
	winH := colH * 0.48
	winCY := podiumH + colH*0.44
	// Front flanking teller windows
	for _, side := range []float64{-1, 1} {
		wx := side * (doorW*0.5 + W*0.19)
		if math.Abs(wx)+winW*0.5 < W*0.44 {
			mbankAddBarredWindowZ(stone, metal, glass, wx, winCY, frontHallZ+0.02, winW, winH, 5)
		}
	}
	// Side facade teller windows
	sideCount := 3
	if hallD < 7.0 {
		sideCount = 2
	}
	for _, sideX := range []float64{-1, 1} {
		fx := sideX * (W*0.47 + 0.02)
		for i := 0; i < sideCount; i++ {
			t := (float64(i) + 0.5) / float64(sideCount)
			wz := (hallZCenter - hallD*0.38) + t*(hallD*0.76)
			mbankAddBarredWindowX(stone, metal, glass, fx, winCY, wz, winW, winH, sideX, 4)
		}
	}
}

func mbankAddIonicColumn(stone, gold *mbankSubmesh, cx, y0, cz, r, h float64, segs int) {
	baseH := h * 0.09
	capH := h * 0.09
	shaftH := h - baseH - capH
	// Square plinth & Attic torus base
	mbankAddBox(stone, cx, y0+baseH*0.28, cz, r*2.7, baseH*0.56, r*2.7)
	mbankAddTorus(stone, mbankVec3{cx, y0 + baseH*0.72, cz}, mbankVec3{0, 1, 0}, r*1.12, baseH*0.22, segs, 8)
	// Fluted tapered shaft (16 flutes)
	mbankAddCylinder(stone, cx, y0+baseH, cz, r, r*0.86, shaftH, segs, 16, r*0.045, true, true)
	// Ionic capital: astragal collar, twin scroll volutes, abacus slab
	capY := y0 + baseH + shaftH
	mbankAddTorus(gold, mbankVec3{cx, capY + capH*0.12, cz}, mbankVec3{0, 1, 0}, r*0.92, capH*0.10, segs, 6)
	volR := r * 0.42
	for _, sx := range []float64{-1, 1} {
		mbankAddAxisCylinder(stone,
			mbankVec3{cx + sx*r*1.02, capY + capH*0.48, cz - r*0.78},
			mbankVec3{cx + sx*r*1.02, capY + capH*0.48, cz + r*0.78},
			volR, volR, 12, true, true)
		mbankAddAxisCylinder(gold,
			mbankVec3{cx + sx*r*1.02, capY + capH*0.48, cz + r*0.78},
			mbankVec3{cx + sx*r*1.02, capY + capH*0.48, cz + r*0.84},
			volR*0.42, volR*0.42, 10, true, true)
	}
	mbankAddBox(stone, cx, capY+capH*0.82, cz, r*2.45, capH*0.36, r*2.45)
}

func mbankAddBarredWindowZ(stone, metal, glass *mbankSubmesh, cx, cy, fz, w, h float64, barCount int) {
	// Recessed glass pane
	mbankAddBox(glass, cx, cy, fz+0.02, w, h, 0.06)
	// Stone sill & lintel
	mbankAddBox(stone, cx, cy-h*0.5-0.10, fz+0.12, w+0.32, 0.20, 0.28)
	mbankAddBox(stone, cx, cy+h*0.5+0.12, fz+0.12, w+0.36, 0.24, 0.28)
	// Metal outer frame
	mbankAddBox(metal, cx-w*0.5, cy, fz+0.06, 0.08, h, 0.12)
	mbankAddBox(metal, cx+w*0.5, cy, fz+0.06, 0.08, h, 0.12)
	// Vertical security bars + horizontal crossbar
	for i := 1; i <= barCount; i++ {
		bx := cx - w*0.5 + w*float64(i)/float64(barCount+1)
		mbankAddAxisCylinder(metal, mbankVec3{bx, cy - h*0.48, fz + 0.09}, mbankVec3{bx, cy + h*0.48, fz + 0.09}, 0.022, 0.022, 6, true, true)
	}
	mbankAddBox(metal, cx, cy, fz+0.09, w*0.98, 0.05, 0.05)
}

func mbankAddBarredWindowX(stone, metal, glass *mbankSubmesh, fx, cy, cz, w, h, sideX float64, barCount int) {
	out := sideX
	mbankAddBox(glass, fx+out*0.02, cy, cz, 0.06, h, w)
	mbankAddBox(stone, fx+out*0.12, cy-h*0.5-0.10, cz, 0.28, 0.20, w+0.32)
	mbankAddBox(stone, fx+out*0.12, cy+h*0.5+0.12, cz, 0.28, 0.24, w+0.36)
	for i := 1; i <= barCount; i++ {
		bz := cz - w*0.5 + w*float64(i)/float64(barCount+1)
		mbankAddAxisCylinder(metal, mbankVec3{fx + out*0.09, cy - h*0.48, bz}, mbankVec3{fx + out*0.09, cy + h*0.48, bz}, 0.022, 0.022, 6, true, true)
	}
	mbankAddBox(metal, fx+out*0.09, cy, cz, 0.05, 0.05, w*0.98)
}

// ============================================================================
// Preset 2: Frontier (1880s Wild West Corner Red-Brick Bank)
// ============================================================================

func mbankBuildFrontier(cfg mbankNormalizedOpts, rng *mbankRNG, stone, metal, gold, glass, accent *mbankSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	porchH := math.Min(0.55, H*0.08)
	porchW := math.Min(1.75, D*0.19)
	parapetH := H * 0.17
	bodyH := H - porchH - parapetH

	bodyW := W - porchW*0.85
	bodyD := D - porchW*0.85
	bodyCX := -porchW * 0.42
	bodyCZ := -porchW * 0.42
	frontZ := bodyCZ + bodyD*0.5
	rightX := bodyCX + bodyW*0.5

	// 1. Timber boardwalk porch wrapping front (+Z) and right (+X) sides.
	mbankAddBox(accent, 0, porchH*0.5, frontZ+porchW*0.5, W, porchH, porchW)
	mbankAddBox(accent, rightX+porchW*0.5, porchH*0.5, bodyCZ, porchW, porchH, bodyD)
	// Boardwalk plank ribs (subtle seed-driven variation).
	plankCount := 8
	for i := 0; i < plankCount; i++ {
		px := -W*0.46 + (float64(i)+0.5)*W*0.92/float64(plankCount)
		jitter := rng.RangeFloat(-0.015, 0.015)
		mbankAddBox(accent, px, porchH+0.02+jitter, frontZ+porchW*0.5, W*0.92/float64(plankCount)-0.04, 0.04, porchW*0.96)
	}
	// Wooden entry steps at the front-right corner.
	stepRise := porchH / float64(cfg.steps)
	for i := 0; i < cfg.steps; i++ {
		hStep := stepRise * float64(cfg.steps-i)
		zStep := frontZ + porchW + 0.28*(float64(i)+0.5)
		mbankAddBox(accent, rightX-0.6, hStep*0.5, zStep, 2.4, hStep, 0.30)
	}

	// 2. Red-brick corner bank masonry body with chamfered front-right corner entry.
	mbankAddBox(stone, bodyCX, porchH+bodyH*0.5, bodyCZ, bodyW, bodyH, bodyD)
	// Chamfered 45-degree corner entry turret/vestibule at (+X, +Z) corner.
	chamferSize := math.Min(bodyW, bodyD) * 0.28
	cX := rightX - chamferSize*0.22
	cZ := frontZ - chamferSize*0.22
	mbankAddRotBox(stone, cX, porchH+bodyH*0.52, cZ, chamferSize*1.25, bodyH*1.04, chamferSize*1.25, math.Pi/4)
	// Recessed corner double doors + gilded brass "BANK" transom plaque on the chamfered face.
	doorH := math.Min(bodyH*0.46, 2.6)
	mbankAddRotBox(metal, cX+chamferSize*0.36, porchH+doorH*0.5, cZ+chamferSize*0.36, chamferSize*0.72, doorH, 0.16, math.Pi/4)
	mbankAddRotBox(glass, cX+chamferSize*0.39, porchH+doorH*0.64, cZ+chamferSize*0.39, chamferSize*0.54, doorH*0.38, 0.08, math.Pi/4)
	mbankAddRotBox(gold, cX+chamferSize*0.42, porchH+doorH+0.36, cZ+chamferSize*0.42, chamferSize*0.90, 0.36, 0.12, math.Pi/4)

	// 3. Porch posts & sloped corrugated-tin awning along front and right sides.
	awningY := porchH + bodyH*0.50
	postCount := cfg.columns
	if postCount < 3 {
		postCount = 3
	}
	for i := 0; i < postCount; i++ {
		t := float64(i) / float64(postCount-1)
		px := -W*0.46 + t*(W*0.92)
		pz := frontZ + porchW*0.86
		mbankAddBox(accent, px, porchH+(awningY-porchH)*0.5, pz, 0.16, awningY-porchH, 0.16)
		mbankAddBox(metal, px, porchH+0.08, pz, 0.22, 0.16, 0.22)
	}
	// Front and side tin awning decks.
	mbankAddBox(metal, 0, awningY, frontZ+porchW*0.52, W*0.99, 0.14, porchW*1.06)
	mbankAddBox(metal, rightX+porchW*0.52, awningY, bodyCZ, porchW*1.06, 0.14, bodyD*0.98)

	// 4. Stamped-tin cornice parapet & stepped false-front crown.
	paraY := porchH + bodyH
	// Main front & right parapet walls
	mbankAddBox(stone, bodyCX, paraY+parapetH*0.42, frontZ-0.25, bodyW, parapetH*0.84, 0.50)
	mbankAddBox(stone, rightX-0.25, paraY+parapetH*0.42, bodyCZ, 0.50, parapetH*0.84, bodyD)
	// Stamped-tin overhanging cornice molding + decorative brackets
	mbankAddBox(metal, bodyCX, paraY+parapetH*0.86, frontZ+0.08, bodyW+0.40, parapetH*0.24, 0.72)
	mbankAddBox(metal, rightX+0.08, paraY+parapetH*0.86, bodyCZ, 0.72, parapetH*0.24, bodyD+0.40)
	// Central stepped false-front crest with gilded brass medallion
	mbankAddBox(metal, bodyCX, paraY+parapetH*1.02, frontZ+0.12, bodyW*0.36, parapetH*0.34, 0.48)
	mbankAddBox(gold, bodyCX, paraY+parapetH*0.50, frontZ+0.06, bodyW*0.58, parapetH*0.26, 0.10)

	// 5. Arched windows on ground floor (with security bars) and upper story.
	winW := 1.25
	winH := bodyH * 0.30
	winCols := 2
	if bodyW > 10.0 {
		winCols = 3
	}
	for i := 0; i < winCols; i++ {
		t := (float64(i) + 0.5) / float64(winCols)
		wx := (bodyCX - bodyW*0.42) + t*(bodyW*0.64)
		// Ground floor arched barred window
		mbankAddArchedWindowZ(stone, metal, glass, wx, porchH+bodyH*0.27, frontZ+0.02, winW, winH, cfg.segments/2, true)
		// Second floor arched window
		mbankAddArchedWindowZ(stone, metal, glass, wx, porchH+bodyH*0.74, frontZ+0.02, winW*0.92, winH*0.90, cfg.segments/2, false)
	}
	// Side arched windows on right facade
	for i := 0; i < 2; i++ {
		t := (float64(i) + 0.5) / 2.0
		wz := (bodyCZ - bodyD*0.38) + t*(bodyD*0.56)
		mbankAddBarredWindowX(stone, metal, glass, rightX+0.02, porchH+bodyH*0.27, wz, winW, winH, 1, 3)
		mbankAddBarredWindowX(stone, metal, glass, rightX+0.02, porchH+bodyH*0.74, wz, winW*0.90, winH*0.85, 1, 0)
	}
}

func mbankAddArchedWindowZ(stone, metal, glass *mbankSubmesh, cx, cy, fz, w, h float64, archSegs int, barred bool) {
	if archSegs < 6 {
		archSegs = 6
	}
	rectH := h * 0.68
	archR := w * 0.5
	archBaseY := cy - h*0.5 + rectH

	// Rectangular glass + arched lunette fan
	mbankAddBox(glass, cx, cy-h*0.5+rectH*0.5, fz+0.02, w, rectH, 0.06)
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		x0 := cx + math.Cos(a0)*archR
		y0 := archBaseY + math.Sin(a0)*archR
		x1 := cx + math.Cos(a1)*archR
		y1 := archBaseY + math.Sin(a1)*archR
		glass.AddFlatTri(cx, archBaseY, fz+0.05, x0, y0, fz+0.05, x1, y1, fz+0.05, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		// Stone arch hood segments
		ox0 := cx + math.Cos(a0)*(archR+0.16)
		oy0 := archBaseY + math.Sin(a0)*(archR+0.16)
		ox1 := cx + math.Cos(a1)*(archR+0.16)
		oy1 := archBaseY + math.Sin(a1)*(archR+0.16)
		mbankAddQuad(stone,
			mbankVec3{x0, y0, fz + 0.14}, mbankVec3{ox0, oy0, fz + 0.14},
			mbankVec3{ox1, oy1, fz + 0.14}, mbankVec3{x1, y1, fz + 0.14}, 1.0)
	}
	// Sill & frame
	mbankAddBox(stone, cx, cy-h*0.5-0.08, fz+0.10, w+0.24, 0.16, 0.24)
	mbankAddBox(metal, cx, archBaseY, fz+0.06, w, 0.06, 0.08)
	if barred {
		for i := 1; i <= 3; i++ {
			bx := cx - w*0.5 + w*float64(i)/4.0
			mbankAddAxisCylinder(metal, mbankVec3{bx, cy - h*0.48, fz + 0.08}, mbankVec3{bx, archBaseY + archR*0.72, fz + 0.08}, 0.02, 0.02, 6, true, true)
		}
	}
}

// ============================================================================
// Preset 3: Art Deco (1930s Stepped Limestone & Gilded-Brass Financial Bank)
// ============================================================================

func mbankBuildArtDeco(cfg mbankNormalizedOpts, rng *mbankRNG, stone, metal, gold, glass, accent *mbankSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	baseH := H * 0.08
	tier1H := H * 0.58
	tier2H := H * 0.22
	crownH := H - baseH - tier1H - tier2H

	// 1. Stepped granite/limestone entry podium & stairs.
	mbankAddBox(stone, 0, baseH*0.5, 0, W, baseH, D)
	stairW := W * 0.44
	stepRise := baseH / float64(cfg.steps)
	for i := 0; i < cfg.steps; i++ {
		hStep := stepRise * float64(cfg.steps-i)
		zStep := D*0.5 + 0.34*(float64(i)+0.5)
		mbankAddBox(stone, 0, hStep*0.5, zStep, stairW, hStep, 0.36)
	}

	// 2. Stepped Art Deco ziggurat limestone tiers.
	y1 := baseH
	mbankAddBox(stone, 0, y1+tier1H*0.5, 0, W*0.94, tier1H, D*0.92)
	y2 := y1 + tier1H
	mbankAddBox(stone, 0, y2+tier2H*0.5, -D*0.03, W*0.76, tier2H, D*0.76)
	y3 := y2 + tier2H
	mbankAddBox(stone, 0, y3+crownH*0.5-0.01, -D*0.05, W*0.52, crownH-0.02, D*0.54)
	// Gilded brass setback cornice bands.
	mbankAddBox(gold, 0, y2, 0, W*0.96, 0.24, D*0.94)
	mbankAddBox(gold, 0, y3, -D*0.03, W*0.78, 0.22, D*0.78)
	mbankAddBox(gold, 0, y3+crownH-0.12, -D*0.05, W*0.54, 0.24, D*0.56)

	// 3. Fluted vertical limestone & brass fins across front & side facades.
	frontZ := D * 0.46
	finCount := cfg.columns
	if finCount < 4 {
		finCount = 4
	}
	finSpan := W * 0.86
	for i := 0; i < finCount; i++ {
		t := float64(i) / float64(finCount-1)
		fx := -finSpan*0.5 + t*finSpan
		// Skip the centermost slot where the monumental bronze portal sits.
		if math.Abs(fx) < W*0.16 {
			continue
		}
		finH := tier1H + tier2H*0.35*(1.0-math.Abs(2*t-1))
		mbankAddBox(stone, fx, y1+finH*0.5, frontZ+0.24, 0.42, finH, 0.52)
		mbankAddBox(gold, fx, y1+finH*0.5, frontZ+0.52, 0.14, finH*0.96, 0.10)
		// Stepped chevron brass finial cap
		mbankAddBox(gold, fx, y1+finH+0.18, frontZ+0.30, 0.28, 0.36, 0.34)
	}

	// Recessed vertical lobby window bays between outer fins.
	for _, side := range []float64{-1, 1} {
		bx := side * W * 0.33
		mbankAddBox(glass, bx, y1+tier1H*0.52, frontZ+0.03, W*0.18, tier1H*0.78, 0.08)
		// Horizontal geometric brass spandrel plates
		for floor := 1; floor <= 3; floor++ {
			sy := y1 + tier1H*float64(floor)*0.24
			mbankAddBox(gold, bx, sy, frontZ+0.10, W*0.19, 0.28, 0.12)
		}
	}

	// 4. Monumental recessed bronze portal grille & lobby glass.
	portalW := W * 0.30
	portalH := tier1H * 0.72
	// Stepped limestone & bronze portal architrave
	mbankAddBox(metal, 0, y1+portalH*0.5, frontZ+0.14, portalW+0.64, portalH+0.40, 0.36)
	mbankAddBox(glass, 0, y1+portalH*0.5, frontZ+0.04, portalW, portalH, 0.08)
	// Geometric bronze portal grille (vertical mullions + sunburst brass bars in upper transom)
	for i := 1; i <= 4; i++ {
		gx := -portalW*0.5 + portalW*float64(i)/5.0
		mbankAddBox(metal, gx, y1+portalH*0.5, frontZ+0.12, 0.08, portalH, 0.10)
	}
	mbankAddBox(gold, 0, y1+portalH*0.68, frontZ+0.14, portalW, 0.18, 0.14)
	// Sunburst chevron rays in portal transom
	rayCount := 5
	sunCY := y1 + portalH*0.68
	for i := 0; i < rayCount; i++ {
		ang := -0.35*math.Pi + 0.70*math.Pi*float64(i)/float64(rayCount-1)
		lenRay := portalH * 0.28
		mbankAddAxisCylinder(gold,
			mbankVec3{0, sunCY, frontZ + 0.16},
			mbankVec3{math.Sin(ang) * lenRay, sunCY + math.Cos(ang)*lenRay, frontZ + 0.16},
			0.035, 0.035, 6, true, true)
	}

	// 5. Warm Art Deco uplight sconces flanking the portal (seed-driven height offset).
	sconceY := y1 + portalH*0.36 + rng.RangeFloat(-0.15, 0.15)
	for _, side := range []float64{-1, 1} {
		sx := side * (portalW*0.5 + 0.56)
		mbankAddBox(gold, sx, sconceY, frontZ+0.34, 0.26, 0.72, 0.24)
		mbankAddBox(accent, sx, sconceY+0.18, frontZ+0.38, 0.18, 0.42, 0.18)
	}
}

// ============================================================================
// Preset 4: Vault (Heist-Ready Circular Steel Vault Door & Chamber)
// ============================================================================

func mbankBuildVault(cfg mbankNormalizedOpts, rng *mbankRNG, stone, metal, gold, glass, accent *mbankSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	wallT := math.Min(0.65, W*0.09)
	floorH := math.Min(0.36, H*0.09)
	roofH := math.Min(0.40, H*0.10)
	intH := H - floorH - roofH
	frontZ := D * 0.5

	// 1. Reinforced-concrete vault chamber (floor, roof, rear & side walls, front bulkhead with opening).
	mbankAddBox(stone, 0, floorH*0.5, 0, W, floorH, D)
	mbankAddBox(stone, 0, H-roofH*0.5, 0, W, roofH, D)
	mbankAddBox(stone, 0, floorH+intH*0.5, -D*0.5+wallT*0.5, W, intH, wallT)
	mbankAddBox(stone, -W*0.5+wallT*0.5, floorH+intH*0.5, 0, wallT, intH, D)
	mbankAddBox(stone, W*0.5-wallT*0.5, floorH+intH*0.5, 0, wallT, intH, D)

	// Stepped entry approach treads in front of the vault portal.
	stepRise := floorH / float64(cfg.steps)
	for i := 0; i < cfg.steps; i++ {
		hStep := stepRise * float64(cfg.steps-i)
		zStep := frontZ + 0.30*(float64(i)+0.5)
		mbankAddBox(metal, 0, hStep*0.5, zStep, W*0.48, hStep, 0.32)
	}

	// Vault circular portal geometry: opening radius fits cleanly inside interior height & width.
	doorR := math.Min(intH*0.40, W*0.28)
	doorCY := floorH + intH*0.50
	// Front concrete bulkhead left/right/top/bottom blocks around the circular portal.
	sideBulkW := (W - doorR*2.05) * 0.5
	if sideBulkW > 0.2 {
		mbankAddBox(stone, -(W*0.5 - sideBulkW*0.5), floorH+intH*0.5, frontZ-wallT*0.5, sideBulkW, intH, wallT)
		mbankAddBox(stone, W*0.5-sideBulkW*0.5, floorH+intH*0.5, frontZ-wallT*0.5, sideBulkW, intH, wallT)
	}
	topBulkH := (floorH + intH) - (doorCY + doorR*0.95)
	if topBulkH > 0.15 {
		mbankAddBox(stone, 0, H-roofH-topBulkH*0.5, frontZ-wallT*0.5, W, topBulkH, wallT)
	}

	// Heavy circular brushed-steel doorframe ring embedded in the front bulkhead.
	mbankAddTorus(metal, mbankVec3{0, doorCY, frontZ - 0.04}, mbankVec3{0, 0, 1}, doorR*1.08, doorR*0.13, cfg.segments, 10)
	mbankAddTorus(gold, mbankVec3{0, doorCY, frontZ + 0.08}, mbankVec3{0, 0, 1}, doorR*1.12, doorR*0.035, cfg.segments, 6)

	// 2. Heavy steel hinge crane on the right side of the vault portal.
	hingeX := doorR * 1.18
	hingeZ := frontZ + 0.24
	mbankAddAxisCylinder(metal, mbankVec3{hingeX, doorCY - doorR*0.78, hingeZ}, mbankVec3{hingeX, doorCY + doorR*0.78, hingeZ}, doorR*0.09, doorR*0.09, 12, true, true)
	mbankAddBox(metal, hingeX, doorCY+doorR*0.76, frontZ+0.08, doorR*0.26, doorR*0.18, 0.42)
	mbankAddBox(metal, hingeX, doorCY-doorR*0.76, frontZ+0.08, doorR*0.26, doorR*0.18, 0.42)
	mbankAddAxisCylinder(gold, mbankVec3{hingeX, doorCY + doorR*0.86, hingeZ}, mbankVec3{hingeX, doorCY + doorR*0.94, hingeZ}, doorR*0.07, doorR*0.07, 10, true, true)
	mbankAddAxisCylinder(gold, mbankVec3{hingeX, doorCY - doorR*0.94, hingeZ}, mbankVec3{hingeX, doorCY - doorR*0.86, hingeZ}, doorR*0.07, doorR*0.07, 10, true, true)

	// 3. Massive circular brushed-steel vault door (swings around hingeX, hingeZ by vaultOpen * 115 deg).
	openAngle := cfg.vaultOpen * (115.0 * math.Pi / 180.0)
	doorThick := math.Min(0.46, wallT*0.75)
	// Transform helper: maps local door coordinates (lx, ly, lz where door center is (0, doorCY, frontZ+0.02)) into world space rotated around vertical hinge axis.
	toWorld := func(lx, ly, lz float64) mbankVec3 {
		dx := lx - hingeX
		dz := lz - hingeZ
		ca := math.Cos(openAngle)
		sa := math.Sin(openAngle)
		return mbankVec3{
			x: hingeX + dx*ca + dz*sa,
			y: ly,
			z: hingeZ - dx*sa + dz*ca,
		}
	}

	// Crane arms connecting hinge pin to door center.
	for _, sy := range []float64{-0.46, 0.46} {
		pHinge := mbankVec3{hingeX, doorCY + sy*doorR, hingeZ}
		pDoor := toWorld(0, doorCY+sy*doorR*0.55, frontZ+doorThick*0.55)
		mbankAddAxisCylinder(metal, pHinge, pDoor, doorR*0.06, doorR*0.055, 8, true, true)
	}

	// Main circular vault door slab & stepped inner plug.
	mbankAddAxisCylinder(metal,
		toWorld(0, doorCY, frontZ-doorThick*0.45),
		toWorld(0, doorCY, frontZ+doorThick*0.55),
		doorR*0.96, doorR*0.96, cfg.segments, true, true)
	mbankAddAxisCylinder(metal,
		toWorld(0, doorCY, frontZ-doorThick*0.75),
		toWorld(0, doorCY, frontZ-doorThick*0.42),
		doorR*0.84, doorR*0.84, cfg.segments, true, true)

	// Heavy radial steel locking bolts around the door perimeter.
	boltCount := cfg.columns
	if boltCount < 6 {
		boltCount = 6
	}
	boltRetract := 0.08 * cfg.vaultOpen
	for i := 0; i < boltCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(boltCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := toWorld(ca*doorR*0.66, doorCY+sa*doorR*0.66, frontZ-doorThick*0.10)
		p1 := toWorld(ca*doorR*(1.04-boltRetract), doorCY+sa*doorR*(1.04-boltRetract), frontZ-doorThick*0.10)
		mbankAddAxisCylinder(metal, p0, p1, doorR*0.048, doorR*0.048, 8, true, true)
	}

	// Spoked brass & steel locking wheel on outer door face.
	wheelR := doorR * 0.44
	wheelZ := frontZ + doorThick*0.55 + 0.24
	doorNormal := mbankUnit(mbankSub(toWorld(0, doorCY, frontZ+1.0), toWorld(0, doorCY, frontZ)))
	wheelCenter := toWorld(0, doorCY, wheelZ)
	mbankAddAxisCylinder(metal, toWorld(0, doorCY, frontZ+doorThick*0.50), wheelCenter, doorR*0.10, doorR*0.08, 12, true, true)
	mbankAddTorus(gold, wheelCenter, doorNormal, wheelR, doorR*0.042, cfg.segments, 8)
	wheelPhase := cfg.vaultOpen*1.8 + rng.RangeFloat(0, 0.5)
	for i := 0; i < 6; i++ {
		ang := wheelPhase + 2.0*math.Pi*float64(i)/6.0
		pRim := toWorld(math.Cos(ang)*wheelR, doorCY+math.Sin(ang)*wheelR, wheelZ)
		mbankAddAxisCylinder(gold, wheelCenter, pRim, doorR*0.026, doorR*0.024, 8, true, true)
	}
	// Combination dial locks beside the wheel.
	for _, sy := range []float64{-0.26, 0.26} {
		dial0 := toWorld(-doorR*0.58, doorCY+sy*doorR, frontZ+doorThick*0.54)
		dial1 := toWorld(-doorR*0.58, doorCY+sy*doorR, frontZ+doorThick*0.54+0.09)
		mbankAddAxisCylinder(gold, dial0, dial1, doorR*0.085, doorR*0.075, 12, true, true)
	}

	// 4. Interior safety-deposit box wall, armored glass day-gate & vault status indicator.
	boxWallZ := -D*0.5 + wallT + 0.24
	cols := 6
	rows := 4
	boxAreaW := (W - wallT*2.4) * 0.88
	boxAreaH := intH * 0.72
	cellW := boxAreaW / float64(cols)
	cellH := boxAreaH / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			bx := -boxAreaW*0.5 + (float64(c)+0.5)*cellW
			by := floorH + intH*0.14 + (float64(r)+0.5)*cellH
			sm := gold
			if (r+c)%2 == 0 {
				sm = metal
			}
			mbankAddBox(sm, bx, by, boxWallZ, cellW*0.86, cellH*0.84, 0.36)
		}
	}
	// Armored glass day-gate panel inside the threshold.
	mbankAddBox(glass, -doorR*0.42, doorCY, frontZ-wallT-0.16, doorR*0.78, doorR*1.55, 0.06)
	mbankAddBox(metal, -doorR*0.42, doorCY+doorR*0.78, frontZ-wallT-0.16, doorR*0.82, 0.08, 0.10)

	// Emissive vault status beacon & keypad panel on the left bulkhead face.
	panelX := -(doorR*1.28 + 0.10)
	if math.Abs(panelX) < W*0.46 {
		mbankAddBox(metal, panelX, doorCY+0.15, frontZ+0.05, 0.34, 0.56, 0.10)
		mbankAddBox(accent, panelX, doorCY+0.32, frontZ+0.11, 0.22, 0.14, 0.04)
	}
	// Overhead status light bar above portal.
	mbankAddBox(metal, 0, doorCY+doorR*1.24, frontZ+0.06, 0.85, 0.16, 0.14)
	mbankAddBox(accent, 0, doorCY+doorR*1.24, frontZ+0.14, 0.68, 0.08, 0.04)
}

// ============================================================================
// Preset 5: Cyberpunk (Armored Corporate Credit-Exchange Tower Base)
// ============================================================================

func mbankBuildCyberpunk(cfg mbankNormalizedOpts, rng *mbankRNG, stone, metal, gold, glass, accent *mbankSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plazaH := math.Min(0.75, H*0.07)
	atriumH := H * 0.42
	mezzH := H * 0.12
	upperH := H - plazaH - atriumH - mezzH

	// 1. Dark armored base plinth & illuminated entry steps.
	mbankAddBox(stone, 0, plazaH*0.5, 0, W, plazaH, D)
	stairW := W * 0.42
	stepRise := plazaH / float64(cfg.steps)
	for i := 0; i < cfg.steps; i++ {
		hStep := stepRise * float64(cfg.steps-i)
		zStep := D*0.5 + 0.36*(float64(i)+0.5)
		mbankAddBox(metal, 0, hStep*0.5, zStep, stairW, hStep, 0.36)
		// Glowing cyan riser strip on each step
		mbankAddBox(accent, 0, hStep-0.03, zStep+0.19, stairW*0.94, 0.04, 0.03)
	}

	// 2. Reinforced glass atrium framed by armored corner buttresses & exo-columns.
	yAtrium := plazaH
	mbankAddBox(glass, 0, yAtrium+atriumH*0.5, 0, W*0.86, atriumH, D*0.82)
	// Four heavy chamfered corner fortress piers
	pierW := W * 0.12
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbankAddRotBox(stone, sx*W*0.44, yAtrium+(H-plazaH)*0.5, sz*D*0.42, pierW, H-plazaH, pierW, math.Pi/4)
			mbankAddBox(gold, sx*W*0.44, yAtrium+(H-plazaH)*0.5, sz*D*0.48, 0.14, H-plazaH-0.4, 0.10)
		}
	}
	// Structural exo-columns across the glass atrium front
	colSpan := W * 0.72
	for i := 0; i < cfg.columns; i++ {
		t := 0.5
		if cfg.columns > 1 {
			t = float64(i) / float64(cfg.columns-1)
		}
		cx := -colSpan*0.5 + t*colSpan
		mbankAddBox(metal, cx, yAtrium+atriumH*0.5, D*0.43, 0.32, atriumH, 0.44)
		mbankAddBox(gold, cx, yAtrium+atriumH*0.5, D*0.46, 0.10, atriumH*0.92, 0.08)
	}

	// 3. Cantilevered mezzanine canopy & illuminated holographic ticker bands.
	yMezz := yAtrium + atriumH
	mbankAddBox(metal, 0, yMezz+mezzH*0.5, D*0.04, W*0.98, mezzH, D*0.96)
	// Continuous holographic cyan ticker band wrapping front & sides, framed by gold trim rails.
	mbankAddBox(accent, 0, yMezz+mezzH*0.5, D*0.53, W*0.94, mezzH*0.42, 0.08)
	mbankAddBox(gold, 0, yMezz+mezzH*0.82, D*0.54, W*0.96, 0.12, 0.10)
	mbankAddBox(gold, 0, yMezz+mezzH*0.18, D*0.54, W*0.96, 0.12, 0.10)
	for _, sideX := range []float64{-1, 1} {
		mbankAddBox(accent, sideX*W*0.50, yMezz+mezzH*0.5, D*0.04, 0.08, mezzH*0.42, D*0.88)
	}
	// Seed-driven segmented holo ticker data bars floating slightly proud of the canopy.
	barCount := 9
	for i := 0; i < barCount; i++ {
		bx := -W*0.40 + (float64(i)+0.5)*W*0.80/float64(barCount)
		bh := mezzH * rng.RangeFloat(0.18, 0.36)
		mbankAddBox(gold, bx, yMezz+mezzH*0.5, D*0.58, W*0.05, bh, 0.04)
	}

	// 4. Upper armored corporate credit-exchange tower base + vertical neon fins.
	yUpper := yMezz + mezzH
	mbankAddBox(stone, 0, yUpper+upperH*0.5, -D*0.04, W*0.82, upperH, D*0.80)
	// Horizontal armored louver ribs & glass slits
	ribCount := 4
	for i := 0; i < ribCount; i++ {
		ry := yUpper + (float64(i)+0.5)*upperH/float64(ribCount)
		mbankAddBox(metal, 0, ry, D*0.37, W*0.74, 0.24, 0.18)
		mbankAddBox(glass, 0, ry+upperH*0.10, D*0.36, W*0.70, 0.20, 0.08)
	}
	// Upper crown holographic band & corporate spire fins
	mbankAddBox(accent, 0, H-0.45, D*0.39, W*0.78, 0.26, 0.08)
	for _, sideX := range []float64{-1, 1} {
		mbankAddBox(metal, sideX*W*0.26, H+0.55, -D*0.04, 0.30, 1.10, D*0.48)
		mbankAddBox(gold, sideX*W*0.26, H+0.55, D*0.21, 0.12, 1.00, 0.10)
	}

	// 5. Security bollards guarding the front plaza.
	bollardZ := D*0.5 + 0.36*float64(cfg.steps) + 0.65
	bollardCount := 6
	for i := 0; i < bollardCount; i++ {
		t := float64(i) / float64(bollardCount-1)
		bx := -W*0.42 + t*W*0.84
		// Leave a clear entry gap in the middle
		if math.Abs(bx) < stairW*0.24 {
			continue
		}
		mbankAddCylinder(metal, bx, 0, bollardZ, 0.16, 0.13, 0.92, 10, 0, 0, true, true)
		mbankAddCylinder(accent, bx, 0.72, bollardZ, 0.15, 0.15, 0.10, 10, 0, 0, true, true)
		mbankAddCylinder(gold, bx, 0.92, bollardZ, 0.13, 0.08, 0.08, 10, 0, 0, true, true)
	}
}

// ============================================================================
// Geometry & Submesh Primitives (mbank-prefixed)
// ============================================================================

type mbankSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mbankNewSubmesh(mat scenemodel.Material) *mbankSubmesh {
	return &mbankSubmesh{material: mat}
}

func (m *mbankSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbankNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbankSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbankSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mbankTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

type mbankVec3 struct {
	x, y, z float64
}

func mbankAdd(a, b mbankVec3) mbankVec3 { return mbankVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mbankSub(a, b mbankVec3) mbankVec3 { return mbankVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mbankScale(a mbankVec3, s float64) mbankVec3 { return mbankVec3{a.x * s, a.y * s, a.z * s} }

func mbankLen(a mbankVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mbankCross(a, b mbankVec3) mbankVec3 {
	return mbankVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbankUnit(a mbankVec3) mbankVec3 {
	nx, ny, nz := mbankNormalize3(a.x, a.y, a.z)
	return mbankVec3{nx, ny, nz}
}

func mbankOrthoBasis(axis mbankVec3) (mbankVec3, mbankVec3, mbankVec3) {
	w := mbankUnit(axis)
	ref := mbankVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mbankVec3{1, 0, 0}
	}
	u := mbankUnit(mbankCross(ref, w))
	v := mbankUnit(mbankCross(w, u))
	return u, v, w
}

func mbankAddQuad(m *mbankSubmesh, a, b, c, d mbankVec3, uvScale float64) {
	nx, ny, nz := mbankTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	uLen := mbankLen(mbankSub(b, a)) * uvScale
	vLen := mbankLen(mbankSub(d, a)) * uvScale
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, uLen, 0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, uLen, vLen)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, vLen)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func mbankAddBox(m *mbankSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	p000 := mbankVec3{x0, y0, z0}
	p100 := mbankVec3{x1, y0, z0}
	p110 := mbankVec3{x1, y1, z0}
	p010 := mbankVec3{x0, y1, z0}
	p001 := mbankVec3{x0, y0, z1}
	p101 := mbankVec3{x1, y0, z1}
	p111 := mbankVec3{x1, y1, z1}
	p011 := mbankVec3{x0, y1, z1}

	mbankAddQuad(m, p001, p101, p111, p011, 0.5) // +Z front
	mbankAddQuad(m, p100, p000, p010, p110, 0.5) // -Z back
	mbankAddQuad(m, p101, p100, p110, p111, 0.5) // +X right
	mbankAddQuad(m, p000, p001, p011, p010, 0.5) // -X left
	mbankAddQuad(m, p011, p111, p110, p010, 0.5) // +Y top
	mbankAddQuad(m, p000, p100, p101, p001, 0.5) // -Y bottom
}

func mbankAddRotBox(m *mbankSubmesh, cx, cy, cz, sx, sy, sz, yawRad float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ca, sa := math.Cos(yawRad), math.Sin(yawRad)
	xf := func(lx, ly, lz float64) mbankVec3 {
		return mbankVec3{
			x: cx + lx*ca + lz*sa,
			y: cy + ly,
			z: cz - lx*sa + lz*ca,
		}
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	mbankAddQuad(m, p001, p101, p111, p011, 0.5)
	mbankAddQuad(m, p100, p000, p010, p110, 0.5)
	mbankAddQuad(m, p101, p100, p110, p111, 0.5)
	mbankAddQuad(m, p000, p001, p011, p010, 0.5)
	mbankAddQuad(m, p011, p111, p110, p010, 0.5)
	mbankAddQuad(m, p000, p100, p101, p001, 0.5)
}

// mbankAddPrismTri adds a triangular gable/pediment prism extruded along Z from z0 to z1.
func mbankAddPrismTri(m *mbankSubmesh, x0, x1, yBase, yApex, z0, z1 float64) {
	xm := (x0 + x1) * 0.5
	fL := mbankVec3{x0, yBase, z1}
	fR := mbankVec3{x1, yBase, z1}
	fT := mbankVec3{xm, yApex, z1}
	bL := mbankVec3{x0, yBase, z0}
	bR := mbankVec3{x1, yBase, z0}
	bT := mbankVec3{xm, yApex, z0}

	// Front (+Z) and back (-Z) triangles
	m.AddFlatTri(fL.x, fL.y, fL.z, fR.x, fR.y, fR.z, fT.x, fT.y, fT.z, 0, 0, 1, 0, 0.5, 1)
	m.AddFlatTri(bR.x, bR.y, bR.z, bL.x, bL.y, bL.z, bT.x, bT.y, bT.z, 0, 0, 1, 0, 0.5, 1)
	// Left and right sloped roof faces + bottom
	mbankAddQuad(m, bL, fL, fT, bT, 0.5)
	mbankAddQuad(m, fR, bR, bT, fT, 0.5)
	mbankAddQuad(m, bL, bR, fR, fL, 0.5)
}

func mbankAddCylinder(m *mbankSubmesh, cx, y0, cz, r0, r1, h float64, segs, flutes int, fluteAmp float64, capBot, capTop bool) {
	if segs < 3 || h <= 0 {
		return
	}
	y1 := y0 + h
	evalR := func(baseR, theta float64) float64 {
		r := baseR
		if flutes > 0 && fluteAmp != 0 {
			r += fluteAmp * math.Cos(float64(flutes)*theta)
		}
		if r < 1e-4 {
			r = 1e-4
		}
		return r
	}

	dr := r1 - r0
	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		rb0, rt0 := evalR(r0, t0), evalR(r1, t0)
		rb1, rt1 := evalR(r0, t1), evalR(r1, t1)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		n0x, n0y, n0z := mbankNormalize3(c0*h, -dr, s0*h)
		n1x, n1y, n1z := mbankNormalize3(c1*h, -dr, s1*h)

		i0 := m.AddVertex(cx+rb0*c0, y0, cz+rb0*s0, n0x, n0y, n0z, u0, 0)
		i1 := m.AddVertex(cx+rb1*c1, y0, cz+rb1*s1, n1x, n1y, n1z, u1, 0)
		i2 := m.AddVertex(cx+rt1*c1, y1, cz+rt1*s1, n1x, n1y, n1z, u1, 1)
		i3 := m.AddVertex(cx+rt0*c0, y1, cz+rt0*s0, n0x, n0y, n0z, u0, 1)
		// CCW outward: viewed from outside +X/+Z, t increases clockwise around +Y, so reverse winding to (i0, i3, i2) / (i0, i2, i1).
		m.AddTri(i0, i3, i2)
		m.AddTri(i0, i2, i1)
	}

	if capBot {
		ic := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			rb0, rb1 := evalR(r0, t0), evalR(r0, t1)
			ia := m.AddVertex(cx+rb0*math.Cos(t0), y0, cz+rb0*math.Sin(t0), 0, -1, 0, 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0))
			ib := m.AddVertex(cx+rb1*math.Cos(t1), y0, cz+rb1*math.Sin(t1), 0, -1, 0, 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1))
			m.AddTri(ic, ia, ib)
		}
	}
	if capTop {
		ic := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			rt0, rt1 := evalR(r1, t0), evalR(r1, t1)
			ia := m.AddVertex(cx+rt0*math.Cos(t0), y1, cz+rt0*math.Sin(t0), 0, 1, 0, 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0))
			ib := m.AddVertex(cx+rt1*math.Cos(t1), y1, cz+rt1*math.Sin(t1), 0, 1, 0, 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1))
			m.AddTri(ic, ib, ia)
		}
	}
}

func mbankAddAxisCylinder(m *mbankSubmesh, p0, p1 mbankVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mbankSub(p1, p0)
	length := mbankLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, w := mbankOrthoBasis(axis)
	dr := r1 - r0

	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		dir0 := mbankAdd(mbankScale(u, math.Cos(t0)), mbankScale(v, math.Sin(t0)))
		dir1 := mbankAdd(mbankScale(u, math.Cos(t1)), mbankScale(v, math.Sin(t1)))

		n0 := mbankUnit(mbankAdd(mbankScale(dir0, length), mbankScale(w, -dr)))
		n1 := mbankUnit(mbankAdd(mbankScale(dir1, length), mbankScale(w, -dr)))

		a0 := mbankAdd(p0, mbankScale(dir0, r0))
		a1 := mbankAdd(p0, mbankScale(dir1, r0))
		b1 := mbankAdd(p1, mbankScale(dir1, r1))
		b0 := mbankAdd(p1, mbankScale(dir0, r1))

		i0 := m.AddVertex(a0.x, a0.y, a0.z, n0.x, n0.y, n0.z, u0, 0)
		i1 := m.AddVertex(a1.x, a1.y, a1.z, n1.x, n1.y, n1.z, u1, 0)
		i2 := m.AddVertex(b1.x, b1.y, b1.z, n1.x, n1.y, n1.z, u1, 1)
		i3 := m.AddVertex(b0.x, b0.y, b0.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddTri(i0, i1, i2)
		m.AddTri(i0, i2, i3)
	}

	if cap0 {
		nw := mbankScale(w, -1)
		ic := m.AddVertex(p0.x, p0.y, p0.z, nw.x, nw.y, nw.z, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			dir0 := mbankAdd(mbankScale(u, math.Cos(t0)), mbankScale(v, math.Sin(t0)))
			dir1 := mbankAdd(mbankScale(u, math.Cos(t1)), mbankScale(v, math.Sin(t1)))
			a0 := mbankAdd(p0, mbankScale(dir0, r0))
			a1 := mbankAdd(p0, mbankScale(dir1, r0))
			ia := m.AddVertex(a0.x, a0.y, a0.z, nw.x, nw.y, nw.z, 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0))
			ib := m.AddVertex(a1.x, a1.y, a1.z, nw.x, nw.y, nw.z, 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1))
			m.AddTri(ic, ib, ia)
		}
	}
	if cap1 {
		ic := m.AddVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			dir0 := mbankAdd(mbankScale(u, math.Cos(t0)), mbankScale(v, math.Sin(t0)))
			dir1 := mbankAdd(mbankScale(u, math.Cos(t1)), mbankScale(v, math.Sin(t1)))
			b0 := mbankAdd(p1, mbankScale(dir0, r1))
			b1 := mbankAdd(p1, mbankScale(dir1, r1))
			ia := m.AddVertex(b0.x, b0.y, b0.z, w.x, w.y, w.z, 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0))
			ib := m.AddVertex(b1.x, b1.y, b1.z, w.x, w.y, w.z, 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1))
			m.AddTri(ic, ia, ib)
		}
	}
}

func mbankAddTorus(m *mbankSubmesh, center, axis mbankVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	u, v, w := mbankOrthoBasis(axis)
	evalPt := func(theta, phi float64) (mbankVec3, mbankVec3) {
		radDir := mbankAdd(mbankScale(u, math.Cos(theta)), mbankScale(v, math.Sin(theta)))
		n := mbankAdd(mbankScale(radDir, math.Cos(phi)), mbankScale(w, math.Sin(phi)))
		p := mbankAdd(center, mbankAdd(mbankScale(radDir, majorR), mbankScale(n, minorR)))
		return p, mbankUnit(n)
	}

	for i := 0; i < majSegs; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(majSegs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(majSegs)
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			p0 := 2.0 * math.Pi * float64(j) / float64(minSegs)
			p1 := 2.0 * math.Pi * float64(j+1) / float64(minSegs)
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)

			pos00, n00 := evalPt(t0, p0)
			pos10, n10 := evalPt(t1, p0)
			pos11, n11 := evalPt(t1, p1)
			pos01, n01 := evalPt(t0, p1)

			i00 := m.AddVertex(pos00.x, pos00.y, pos00.z, n00.x, n00.y, n00.z, u0, v0)
			i10 := m.AddVertex(pos10.x, pos10.y, pos10.z, n10.x, n10.y, n10.z, u1, v0)
			i11 := m.AddVertex(pos11.x, pos11.y, pos11.z, n11.x, n11.y, n11.z, u1, v1)
			i01 := m.AddVertex(pos01.x, pos01.y, pos01.z, n01.x, n01.y, n01.z, u0, v1)
			m.AddTri(i00, i10, i11)
			m.AddTri(i00, i11, i01)
		}
	}
}

// ============================================================================
// Math, Color, PRNG, and Atomic File Utilities
// ============================================================================

type mbankRNG struct {
	state uint64
}

func mbankNewRNG(seed int64) *mbankRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbankRNG{state: s}
}

func (r *mbankRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbankRNG) NextFloat() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mbankRNG) RangeFloat(lo, hi float64) float64 {
	return lo + r.NextFloat()*(hi-lo)
}

func mbankIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbankNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbankTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mbankNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mbankVec4Color(c [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0}
}

func mbankSRGBToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func mbankParseHexRGBLinear(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	if !strings.HasPrefix(raw, "#") || len(raw) != 7 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw[1:], 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mbankSRGBToLinear(r), mbankSRGBToLinear(g), mbankSRGBToLinear(b)}, nil
}

func mbankCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbankWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbank-*.tmp")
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
