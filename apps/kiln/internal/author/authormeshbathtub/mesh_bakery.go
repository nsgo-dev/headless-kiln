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
	mbkrDefaultPreset      = "parisian"
	mbkrDefaultWidth       = 6.4
	mbkrDefaultDepth       = 4.8
	mbkrDefaultHeight      = 4.2
	mbkrDefaultAwningDepth = 1.15
	mbkrDefaultChimney     = true
	mbkrDefaultTables      = 2
	mbkrDefaultSegments    = 16
	mbkrDefaultSeed        = int64(1)

	mbkrMinSegments = 6
	mbkrMaxSegments = 48
	mbkrMinTables   = 0
	mbkrMaxTables   = 6
)

// MeshBakeryOptions configures BuildMeshBakery and WriteMeshBakeryGLB.
type MeshBakeryOptions struct {
	Preset       string
	Width        float64
	Depth        float64
	Height       float64
	AwningDepth  float64
	Chimney      bool
	Tables       int
	Segments     int
	Seed         int64
	WallColor    string
	AwningAColor string
	AwningBColor string
	RoofColor    string
	GlassColor   string
	GlowColor    string
}

// DefaultMeshBakeryOptions returns the default procedural bakery shopfront generator options.
func DefaultMeshBakeryOptions() MeshBakeryOptions {
	return MeshBakeryOptions{
		Preset:      mbkrDefaultPreset,
		Width:       mbkrDefaultWidth,
		Depth:       mbkrDefaultDepth,
		Height:      mbkrDefaultHeight,
		AwningDepth: mbkrDefaultAwningDepth,
		Chimney:     mbkrDefaultChimney,
		Tables:      mbkrDefaultTables,
		Segments:    mbkrDefaultSegments,
		Seed:        mbkrDefaultSeed,
	}
}

// MeshBakeryReport summarizes a BuildMeshBakery or WriteMeshBakeryGLB run.
type MeshBakeryReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	AwningDepth float64    `json:"awningDepth"`
	Chimney     bool       `json:"chimney"`
	Tables      int        `json:"tables"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbkrPalette struct {
	wall    string
	trim    string
	awningA string
	awningB string
	roof    string
	glass   string
	glow    string
	wood    string
	metal   string
}

func mbkrPresetPalette(preset string) mbkrPalette {
	switch preset {
	case "medieval":
		return mbkrPalette{
			wall:    "#d8cbb4",
			trim:    "#4a3222",
			awningA: "#8c3b2b",
			awningB: "#dfd2b8",
			roof:    "#5a4232",
			glass:   "#7fa3b2",
			glow:    "#ff9e42",
			wood:    "#7d502d",
			metal:   "#2b2d30",
		}
	case "victorian":
		return mbkrPalette{
			wall:    "#9c4333",
			trim:    "#244738",
			awningA: "#1e4d3a",
			awningB: "#f2e8d4",
			roof:    "#3c4048",
			glass:   "#8eb8cc",
			glow:    "#ffc56b",
			wood:    "#8a5832",
			metal:   "#2a2e33",
		}
	case "pizzeria":
		return mbkrPalette{
			wall:    "#d47a4a",
			trim:    "#e6d5b8",
			awningA: "#b83228",
			awningB: "#f5efe2",
			roof:    "#b35232",
			glass:   "#88b2c4",
			glow:    "#ff8c38",
			wood:    "#8f5c34",
			metal:   "#2d3035",
		}
	case "modern":
		return mbkrPalette{
			wall:    "#383c42",
			trim:    "#202328",
			awningA: "#2a2e34",
			awningB: "#c49a6c",
			roof:    "#4a4f56",
			glass:   "#9ec6d8",
			glow:    "#ffd48a",
			wood:    "#b88754",
			metal:   "#363b42",
		}
	default: // parisian
		return mbkrPalette{
			wall:    "#e8dcc8",
			trim:    "#cfc0a5",
			awningA: "#9e242c",
			awningB: "#f4ecdc",
			roof:    "#3d4550",
			glass:   "#8db8cc",
			glow:    "#ffbe66",
			wood:    "#966238",
			metal:   "#26292e",
		}
	}
}

type mbkrNormalizedOpts struct {
	preset      string
	width       float64
	depth       float64
	height      float64
	awningDepth float64
	chimney     bool
	tables      int
	segments    int
	seed        int64

	wallColor    [3]float64
	trimColor    [3]float64
	awningAColor [3]float64
	awningBColor [3]float64
	roofColor    [3]float64
	glassColor   [3]float64
	glowColor    [3]float64
	woodColor    [3]float64
	metalColor   [3]float64
}

func mbkrResolveHex(raw, fallback, field string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	c, err := mbkrParseHexRGBLinear(s)
	if err != nil {
		return [3]float64{}, diag.Usagef("-%s: %v", field, err)
	}
	return c, nil
}

func mbkrNormalizeOptions(opts MeshBakeryOptions) (mbkrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mbkrDefaultPreset
	}
	switch preset {
	case "parisian", "medieval", "victorian", "pizzeria", "modern":
	default:
		return mbkrNormalizedOpts{}, fmt.Errorf("gen mesh bakery: unsupported preset %q (want parisian, medieval, victorian, pizzeria, or modern)", opts.Preset)
	}

	if !mbkrIsFinite(opts.Width) || opts.Width <= 0 {
		return mbkrNormalizedOpts{}, fmt.Errorf("gen mesh bakery: width must be finite and > 0, got %v", opts.Width)
	}
	if !mbkrIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mbkrNormalizedOpts{}, fmt.Errorf("gen mesh bakery: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mbkrIsFinite(opts.Height) || opts.Height <= 0 {
		return mbkrNormalizedOpts{}, fmt.Errorf("gen mesh bakery: height must be finite and > 0, got %v", opts.Height)
	}
	if !mbkrIsFinite(opts.AwningDepth) || opts.AwningDepth < 0 {
		return mbkrNormalizedOpts{}, fmt.Errorf("gen mesh bakery: awning-depth must be finite and >= 0, got %v", opts.AwningDepth)
	}
	if opts.Tables < mbkrMinTables || opts.Tables > mbkrMaxTables {
		return mbkrNormalizedOpts{}, fmt.Errorf("gen mesh bakery: tables must be in [%d, %d], got %d", mbkrMinTables, mbkrMaxTables, opts.Tables)
	}
	if opts.Segments < mbkrMinSegments || opts.Segments > mbkrMaxSegments {
		return mbkrNormalizedOpts{}, fmt.Errorf("gen mesh bakery: segments must be in [%d, %d], got %d", mbkrMinSegments, mbkrMaxSegments, opts.Segments)
	}

	pal := mbkrPresetPalette(preset)
	wallC, err := mbkrResolveHex(opts.WallColor, pal.wall, "wall-color")
	if err != nil {
		return mbkrNormalizedOpts{}, err
	}
	trimC, err := mbkrResolveHex("", pal.trim, "trim-color")
	if err != nil {
		return mbkrNormalizedOpts{}, err
	}
	awnAC, err := mbkrResolveHex(opts.AwningAColor, pal.awningA, "awning-a-color")
	if err != nil {
		return mbkrNormalizedOpts{}, err
	}
	awnBC, err := mbkrResolveHex(opts.AwningBColor, pal.awningB, "awning-b-color")
	if err != nil {
		return mbkrNormalizedOpts{}, err
	}
	roofC, err := mbkrResolveHex(opts.RoofColor, pal.roof, "roof-color")
	if err != nil {
		return mbkrNormalizedOpts{}, err
	}
	glassC, err := mbkrResolveHex(opts.GlassColor, pal.glass, "glass-color")
	if err != nil {
		return mbkrNormalizedOpts{}, err
	}
	glowC, err := mbkrResolveHex(opts.GlowColor, pal.glow, "glow-color")
	if err != nil {
		return mbkrNormalizedOpts{}, err
	}
	woodC, err := mbkrResolveHex("", pal.wood, "wood-color")
	if err != nil {
		return mbkrNormalizedOpts{}, err
	}
	metalC, err := mbkrResolveHex("", pal.metal, "metal-color")
	if err != nil {
		return mbkrNormalizedOpts{}, err
	}

	return mbkrNormalizedOpts{
		preset:       preset,
		width:        opts.Width,
		depth:        opts.Depth,
		height:       opts.Height,
		awningDepth:  opts.AwningDepth,
		chimney:      opts.Chimney,
		tables:       opts.Tables,
		segments:     opts.Segments,
		seed:         opts.Seed,
		wallColor:    wallC,
		trimColor:    trimC,
		awningAColor: awnAC,
		awningBColor: awnBC,
		roofColor:    roofC,
		glassColor:   glassC,
		glowColor:    glowC,
		woodColor:    woodC,
		metalColor:   metalC,
	}, nil
}

type mbkrBuckets struct {
	wall    *mbkrSubmesh
	trim    *mbkrSubmesh
	awningA *mbkrSubmesh
	awningB *mbkrSubmesh
	roof    *mbkrSubmesh
	glass   *mbkrSubmesh
	glow    *mbkrSubmesh
	wood    *mbkrSubmesh
	metal   *mbkrSubmesh
}

func mbkrNewBuckets() *mbkrBuckets {
	return &mbkrBuckets{
		wall:    &mbkrSubmesh{},
		trim:    &mbkrSubmesh{},
		awningA: &mbkrSubmesh{},
		awningB: &mbkrSubmesh{},
		roof:    &mbkrSubmesh{},
		glass:   &mbkrSubmesh{},
		glow:    &mbkrSubmesh{},
		wood:    &mbkrSubmesh{},
		metal:   &mbkrSubmesh{},
	}
}

// BuildMeshBakery constructs a deterministic procedural bakery shopfront building model.
func BuildMeshBakery(opts MeshBakeryOptions) (*scenemodel.Built, MeshBakeryReport, error) {
	cfg, err := mbkrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBakeryReport{}, err
	}

	b := mbkrNewBuckets()
	rng := mbkrNewRNG(cfg.seed)

	switch cfg.preset {
	case "parisian":
		mbkrBuildParisian(cfg, rng, b)
	case "medieval":
		mbkrBuildMedieval(cfg, rng, b)
	case "victorian":
		mbkrBuildVictorian(cfg, rng, b)
	case "pizzeria":
		mbkrBuildPizzeria(cfg, rng, b)
	case "modern":
		mbkrBuildModern(cfg, rng, b)
	}

	awningRough := float32(0.86)
	awningMetal := float32(0.0)
	if cfg.preset == "modern" {
		awningRough = 0.44
		awningMetal = 0.25
	}

	wallRough := float32(0.82)
	if cfg.preset == "modern" {
		wallRough = 0.72
	}

	roofRough := float32(0.74)
	roofMetal := float32(0.04)
	if cfg.preset == "modern" {
		roofRough = 0.42
		roofMetal = 0.55
	}

	type mbkrSlot struct {
		mesh *mbkrSubmesh
		mat  scenemodel.Material
	}
	slots := []mbkrSlot{
		{
			mesh: b.wall,
			mat: scenemodel.Material{
				Name:      "bakery_wall",
				BaseColor: mbkrVec4Color(cfg.wallColor),
				Roughness: wallRough,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.trim,
			mat: scenemodel.Material{
				Name:      "bakery_trim",
				BaseColor: mbkrVec4Color(cfg.trimColor),
				Roughness: 0.64,
				Metallic:  0.05,
			},
		},
		{
			mesh: b.awningA,
			mat: scenemodel.Material{
				Name:      "bakery_awning_a",
				BaseColor: mbkrVec4Color(cfg.awningAColor),
				Roughness: awningRough,
				Metallic:  awningMetal,
			},
		},
		{
			mesh: b.awningB,
			mat: scenemodel.Material{
				Name:      "bakery_awning_b",
				BaseColor: mbkrVec4Color(cfg.awningBColor),
				Roughness: awningRough,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.roof,
			mat: scenemodel.Material{
				Name:      "bakery_roof",
				BaseColor: mbkrVec4Color(cfg.roofColor),
				Roughness: roofRough,
				Metallic:  roofMetal,
			},
		},
		{
			mesh: b.glass,
			mat: scenemodel.Material{
				Name:      "bakery_glass",
				BaseColor: mbkrVec4Color(cfg.glassColor),
				Roughness: 0.08,
				Metallic:  0.14,
			},
		},
		{
			mesh: b.glow,
			mat: scenemodel.Material{
				Name:      "bakery_glow",
				BaseColor: mbkrVec4Color(cfg.glowColor),
				Roughness: 0.30,
				Metallic:  0.0,
				Emissive: math3d.Vec3{
					X: float32(cfg.glowColor[0] * 1.6),
					Y: float32(cfg.glowColor[1] * 1.5),
					Z: float32(cfg.glowColor[2] * 1.3),
				},
			},
		},
		{
			mesh: b.wood,
			mat: scenemodel.Material{
				Name:      "bakery_wood",
				BaseColor: mbkrVec4Color(cfg.woodColor),
				Roughness: 0.72,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.metal,
			mat: scenemodel.Material{
				Name:      "bakery_metal",
				BaseColor: mbkrVec4Color(cfg.metalColor),
				Roughness: 0.34,
				Metallic:  0.82,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.WithArea(sl.mesh.positions, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bakery")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBakeryReport{}, fmt.Errorf("gen mesh bakery: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bakery": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bakery",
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

	rep := MeshBakeryReport{
		Preset:      cfg.preset,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		AwningDepth: cfg.awningDepth,
		Chimney:     cfg.chimney,
		Tables:      cfg.tables,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mbkrCleanVec3(bMin),
		BoundsMax:   mbkrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBakeryGLB generates a procedural bakery shopfront GLB and writes it atomically to outPath.
func WriteMeshBakeryGLB(outPath string, opts MeshBakeryOptions) (MeshBakeryReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBakeryReport{}, errors.New("gen mesh bakery: output path is required")
	}

	built, rep, err := BuildMeshBakery(opts)
	if err != nil {
		return MeshBakeryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBakeryReport{}, fmt.Errorf("gen mesh bakery: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBakeryReport{}, fmt.Errorf("gen mesh bakery: mkdir: %w", err)
	}
	if err := mbkrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBakeryReport{}, fmt.Errorf("gen mesh bakery: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset 1: Parisian Corner Boulangerie Patisserie ---

func mbkrBuildParisian(cfg mbkrNormalizedOpts, rng *mbkrRNG, b *mbkrBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	zf := d * 0.5
	plinthH := 0.12
	apronD := 0.55
	if cfg.tables > 0 {
		apronD = math.Max(1.65, cfg.awningDepth+0.65)
	}

	// Grounded sidewalk plinth + building limestone base.
	mbkrAddBox(b.trim, 0, plinthH*0.5, apronD*0.5, w+0.40, plinthH, d+apronD+0.20)
	mbkrAddBox(b.wall, 0, plinthH+(h-plinthH)*0.5, 0, w, h-plinthH, d)

	// Corner rusticated limestone quoins.
	quoinN := int(math.Max(5, math.Round((h-plinthH)/0.42)))
	quoinStep := (h - plinthH - 0.25) / float64(quoinN)
	for i := 0; i < quoinN; i++ {
		qy := plinthH + 0.14 + (float64(i)+0.5)*quoinStep
		qw := 0.24
		if i%2 == 1 {
			qw = 0.16
		}
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mbkrAddBox(b.trim, sx*(w*0.5-qw*0.42), qy, sz*(d*0.5-0.06), qw+0.06, quoinStep*0.76, 0.20)
			}
		}
	}

	// Decorative mid-facade belt course and stepped upper cornice.
	shopTopY := math.Min(h*0.70, 3.05)
	mbkrAddBox(b.trim, 0, shopTopY+0.12, 0, w+0.16, 0.14, d+0.16)
	mbkrAddBox(b.trim, 0, h-0.08, 0, w+0.26, 0.16, d+0.26)
	mbkrAddBox(b.trim, 0, h+0.04, 0, w+0.36, 0.08, d+0.36)

	// Painted boulangerie fascia frieze above the shopfront.
	mbkrAddBox(b.trim, 0, shopTopY-0.16, zf+0.04, w*0.86, 0.34, 0.10)
	mbkrAddBox(b.metal, 0, shopTopY-0.16, zf+0.10, w*0.72, 0.05, 0.03)
	// Decorative emblem disc in fascia center.
	mbkrAddCylinderBetween(b.wood,
		mbkrVec3{0, shopTopY - 0.16, zf + 0.08},
		mbkrVec3{0, shopTopY - 0.16, zf + 0.14},
		0.14, 0.14, cfg.segments, true, true)

	// Central double-leaf shop door with arched transom.
	doorW := math.Min(1.36, w*0.24)
	doorH := math.Min(shopTopY-0.52, 2.30)
	mbkrAddBox(b.trim, 0, plinthH+doorH*0.5, zf+0.02, doorW+0.16, doorH, 0.12)
	mbkrAddBox(b.wood, -doorW*0.24, plinthH+doorH*0.5, zf+0.05, doorW*0.45, doorH-0.08, 0.08)
	mbkrAddBox(b.wood, doorW*0.24, plinthH+doorH*0.5, zf+0.05, doorW*0.45, doorH-0.08, 0.08)
	// Upper door glass panes + warm interior glow.
	for _, side := range []float64{-1, 1} {
		px := side * doorW * 0.24
		mbkrAddBox(b.glow, px, plinthH+doorH*0.66, zf+0.08, doorW*0.30, doorH*0.44, 0.03)
		mbkrAddBox(b.glass, px, plinthH+doorH*0.66, zf+0.10, doorW*0.30, doorH*0.44, 0.02)
		mbkrAddBox(b.metal, side*0.07, plinthH+doorH*0.46, zf+0.12, 0.03, 0.22, 0.05)
	}
	// Transom arch above door.
	mbkrAddArchFrame(b.trim, 0, plinthH+doorH-0.02, zf+0.06, doorW*0.46, 0.12, 0.08, cfg.segments)

	// Flanking warm-lit pastry display bay windows.
	baySpan := (w*0.5 - doorW*0.5 - 0.36)
	if baySpan > 0.55 {
		for _, side := range []float64{-1, 1} {
			bx := side * (doorW*0.5 + 0.16 + baySpan*0.5)
			bayW := baySpan
			sillY := plinthH + 0.62
			winH := math.Max(1.0, doorH-0.66)
			mbkrAddBox(b.trim, bx, plinthH+0.31, zf+0.08, bayW, 0.62, 0.20)
			mbkrAddBox(b.trim, bx, sillY+0.04, zf+0.11, bayW+0.08, 0.08, 0.26)
			// Glowing pastry showcase interior + glass front.
			mbkrAddBox(b.glow, bx, sillY+0.08+winH*0.5, zf+0.03, bayW-0.14, winH-0.06, 0.05)
			mbkrAddBox(b.glass, bx, sillY+0.08+winH*0.5, zf+0.16, bayW-0.10, winH-0.06, 0.03)
			// Window mullions.
			mbkrAddBox(b.trim, bx-bayW*0.5+0.04, sillY+0.08+winH*0.5, zf+0.14, 0.08, winH, 0.14)
			mbkrAddBox(b.trim, bx+bayW*0.5-0.04, sillY+0.08+winH*0.5, zf+0.14, 0.08, winH, 0.14)
			mbkrAddBox(b.trim, bx, sillY+0.08+winH, zf+0.14, bayW+0.04, 0.09, 0.16)
			mbkrAddBox(b.trim, bx, sillY+0.08+winH*0.5, zf+0.17, 0.04, winH, 0.05)
			// Tiered pastry display shelf with bread loaves & croissants.
			mbkrAddPastryDisplay(b, rng, bx, sillY+0.10, zf+0.09, bayW-0.28, cfg.segments)
		}
	}

	// Upper story French windows above the shopfront if wall height allows.
	if h-shopTopY > 0.85 {
		uwY := shopTopY + 0.22 + (h-shopTopY-0.36)*0.5
		uwH := math.Min(1.20, (h-shopTopY-0.42)*0.82)
		winXs := []float64{-w * 0.30, 0, w * 0.30}
		for _, wx := range winXs {
			mbkrAddBox(b.trim, wx, uwY, zf+0.03, 0.92, uwH+0.14, 0.10)
			mbkrAddBox(b.glow, wx, uwY, zf+0.06, 0.74, uwH-0.04, 0.03)
			mbkrAddBox(b.glass, wx, uwY, zf+0.08, 0.74, uwH-0.04, 0.02)
			// Juliet wrought-iron balcony railing.
			mbkrAddBox(b.metal, wx, uwY-uwH*0.44, zf+0.14, 0.86, 0.04, 0.12)
			mbkrAddBox(b.metal, wx, uwY-uwH*0.18, zf+0.18, 0.86, 0.03, 0.03)
			for k := -3; k <= 3; k++ {
				mbkrAddBox(b.metal, wx+float64(k)*0.12, uwY-uwH*0.31, zf+0.18, 0.022, uwH*0.26, 0.022)
			}
		}
	}

	// Scalloped striped cloth shopfront awning.
	if cfg.awningDepth > 0 {
		stripes := int(math.Max(6, math.Round(w/0.46)))
		if stripes%2 == 1 {
			stripes++
		}
		mbkrAddStripedAwning(b.awningA, b.awningB, b.metal, -w*0.46, w*0.46, shopTopY-0.34, zf+0.04, cfg.awningDepth, 0.42, stripes, cfg.segments, true)
	}

	// Hanging wrought-iron pretzel/bread shop sign on the front-right corner.
	signX := w*0.5 + 0.02
	signY := shopTopY - 0.10
	signZ := zf - 0.10
	mbkrAddBox(b.metal, signX+0.36, signY, signZ, 0.76, 0.045, 0.045)
	mbkrAddOrientedBox(b.metal, mbkrVec3{signX, signY - 0.34, signZ}, mbkrVec3{signX + 0.44, signY, signZ}, 0.035, 0.035)
	// Hanging pretzel/bread medallion rings.
	mbkrAddTorus(b.metal, signX+0.48, signY-0.36, signZ, 0.26, 0.028, cfg.segments, 8, 'z')
	mbkrAddTorus(b.wood, signX+0.48, signY-0.36, signZ, 0.15, 0.036, cfg.segments, 8, 'z')
	mbkrAddOrientedBox(b.wood, mbkrVec3{signX + 0.36, signY - 0.46, signZ}, mbkrVec3{signX + 0.60, signY - 0.26, signZ}, 0.05, 0.04)
	mbkrAddOrientedBox(b.wood, mbkrVec3{signX + 0.36, signY - 0.26, signZ}, mbkrVec3{signX + 0.60, signY - 0.46, signZ}, 0.05, 0.04)

	// Mansard slate roof with dormers.
	mansardH := math.Max(1.10, h*0.30)
	mbkrAddMansardRoof(b.roof, 0, h+0.06, 0, w+0.12, d+0.12, mansardH, 0.18, 0.72)
	// Front dormers on mansard slope.
	dormerXs := []float64{-w * 0.28, w * 0.28}
	if w > 6.8 {
		dormerXs = []float64{-w * 0.32, 0, w * 0.32}
	}
	for _, dx := range dormerXs {
		dy := h + 0.12 + mansardH*0.42
		dz := zf - 0.16
		mbkrAddBox(b.trim, dx, dy, dz, 0.84, 0.82, 0.68)
		mbkrAddBox(b.glow, dx, dy-0.02, dz+0.33, 0.56, 0.56, 0.03)
		mbkrAddBox(b.glass, dx, dy-0.02, dz+0.35, 0.56, 0.56, 0.02)
		mbkrAddGableRoof(b.roof, dx, dy+0.41, dz+0.02, 0.92, 0.78, 0.30, 0.05, 0.08)
	}

	// Parisian stone chimney stack with terracotta pots.
	if cfg.chimney {
		cx := -w * 0.32
		cz := -d * 0.18
		cy := h + mansardH + 0.16
		mbkrAddBox(b.wall, cx, cy+0.50, cz, 0.86, 1.05, 0.52)
		mbkrAddBox(b.trim, cx, cy+1.04, cz, 0.96, 0.10, 0.62)
		for _, px := range []float64{-0.22, 0.22} {
			mbkrAddCylinder(b.roof, cx+px, cy+1.09, cz, 0.11, 0.085, 0.38, cfg.segments, false, true)
		}
	}

	// Sidewalk bistro tables.
	if cfg.tables > 0 {
		mbkrAddBistroTables(b, rng, cfg.tables, w*0.84, plinthH, zf+math.Max(0.95, cfg.awningDepth*0.72), cfg.segments)
	}
}

// --- Preset 2: Medieval Stone-Oven Village Bakehouse ---

func mbkrBuildMedieval(cfg mbkrNormalizedOpts, rng *mbkrRNG, b *mbkrBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	zf := d * 0.5
	plinthH := 0.28

	// Cobblestone / rubble stone foundation plinth.
	mbkrAddBox(b.trim, 0, plinthH*0.5, 0.25, w+0.42, plinthH, d+0.90)
	// Plaster main walls.
	mbkrAddBox(b.wall, 0, plinthH+(h-plinthH)*0.5, 0, w, h-plinthH, d)

	// Half-timbered framing: vertical posts, sill/mid/plate beams, and diagonal braces.
	beamT := 0.15
	midY := plinthH + (h-plinthH)*0.52
	for _, sz := range []float64{-1, 1} {
		z := sz * (d*0.5 + 0.02)
		mbkrAddBox(b.trim, 0, plinthH+beamT*0.5, z, w+0.10, beamT, beamT)
		mbkrAddBox(b.trim, 0, midY, z, w+0.10, beamT, beamT)
		mbkrAddBox(b.trim, 0, h-beamT*0.5, z, w+0.10, beamT, beamT)
		postN := int(math.Max(4, math.Round(w/1.4)))
		for i := 0; i <= postN; i++ {
			px := -w*0.5 + float64(i)*w/float64(postN)
			mbkrAddBox(b.trim, px, plinthH+(h-plinthH)*0.5, z, beamT, h-plinthH, beamT)
		}
		// Corner diagonal braces.
		mbkrAddOrientedBox(b.trim, mbkrVec3{-w*0.5 + 0.05, midY, z}, mbkrVec3{-w*0.5 + 0.85, h - 0.10, z}, beamT*0.8, beamT*0.8)
		mbkrAddOrientedBox(b.trim, mbkrVec3{w*0.5 - 0.05, midY, z}, mbkrVec3{w*0.5 - 0.85, h - 0.10, z}, beamT*0.8, beamT*0.8)
	}
	for _, sx := range []float64{-1, 1} {
		x := sx * (w*0.5 + 0.02)
		mbkrAddBox(b.trim, x, plinthH+beamT*0.5, 0, beamT, beamT, d+0.10)
		mbkrAddBox(b.trim, x, midY, 0, beamT, beamT, d+0.10)
		mbkrAddBox(b.trim, x, h-beamT*0.5, 0, beamT, beamT, d+0.10)
		for _, pz := range []float64{-d * 0.5, 0, d * 0.5} {
			mbkrAddBox(b.trim, x, plinthH+(h-plinthH)*0.5, pz, beamT, h-plinthH, beamT)
		}
	}

	// Protruding domed brick bread oven on the left side.
	ovenR := math.Min(1.15, d*0.32)
	ovenX := -w*0.5 - ovenR*0.58
	ovenZ := 0.15
	hearthH := plinthH + 0.88
	mbkrAddBox(b.wall, ovenX, hearthH*0.5, ovenZ, ovenR*1.9, hearthH, ovenR*1.9)
	mbkrAddBox(b.trim, ovenX, hearthH+0.05, ovenZ, ovenR*2.05, 0.10, ovenR*2.05)
	mbkrAddDome(b.roof, ovenX, hearthH+0.10, ovenZ, ovenR*0.95, ovenR*0.92, ovenR*0.95, cfg.segments, max(4, cfg.segments/2))
	// Glowing oven mouth facing front.
	mbkrAddArchFrame(b.trim, ovenX, hearthH+0.10, ovenZ+ovenR*0.78, ovenR*0.36, 0.24, 0.12, cfg.segments)
	mbkrAddBox(b.glow, ovenX, hearthH+0.32, ovenZ+ovenR*0.72, ovenR*0.52, ovenR*0.42, 0.12)
	mbkrAddBox(b.metal, ovenX-ovenR*0.34, hearthH+0.32, ovenZ+ovenR*0.92, 0.06, ovenR*0.44, 0.28)

	// Smoking brick chimney rising from the bread oven.
	if cfg.chimney {
		chBaseY := hearthH + ovenR*0.75
		chTopY := h + math.Max(1.6, h*0.42) + 0.85
		chH := chTopY - chBaseY
		mbkrAddBox(b.roof, ovenX+0.18, chBaseY+chH*0.5, ovenZ-0.12, 0.64, chH, 0.64)
		mbkrAddBox(b.trim, ovenX+0.18, chTopY+0.06, ovenZ-0.12, 0.78, 0.12, 0.78)
		mbkrAddCylinder(b.metal, ovenX+0.18, chTopY+0.12, ovenZ-0.12, 0.16, 0.13, 0.34, cfg.segments, false, true)
	}

	// Stacked firewood pile under a small lean-to on the right flank.
	fwX := w*0.5 + 0.44
	fwRows := 4
	logR := 0.085
	for row := 0; row < fwRows; row++ {
		cols := 6 - row
		for col := 0; col < cols; col++ {
			lz := -0.75 + float64(col)*logR*2.05 + float64(row)*logR + rng.Range(-0.012, 0.012)
			rVar := logR * rng.Range(0.88, 1.08)
			ly := rVar + float64(row)*logR*1.75
			lLen := 0.72 * rng.Range(0.92, 1.08)
			mbkrAddCylinderBetween(b.wood,
				mbkrVec3{fwX - lLen*0.5, ly, lz},
				mbkrVec3{fwX + lLen*0.5, ly, lz},
				rVar, rVar*0.96, max(6, cfg.segments/2), true, true)
		}
	}
	// Small timber firewood lean-to roof.
	mbkrAddOrientedBox(b.roof, mbkrVec3{w * 0.5, 1.25, 0}, mbkrVec3{w*0.5 + 0.92, 0.96, 0}, 1.85, 0.08)
	mbkrAddBox(b.trim, w*0.5+0.84, 0.48, -0.82, 0.08, 0.96, 0.08)
	mbkrAddBox(b.trim, w*0.5+0.84, 0.48, 0.82, 0.08, 0.96, 0.08)

	// Front planked bakehouse door on the left-center.
	doorX := -w * 0.24
	doorW := math.Min(1.12, w*0.20)
	doorH := math.Min(2.05, h*0.52)
	mbkrAddBox(b.trim, doorX, plinthH+doorH*0.5, zf+0.04, doorW+0.16, doorH+0.08, 0.14)
	mbkrAddBox(b.wood, doorX, plinthH+doorH*0.5, zf+0.07, doorW, doorH, 0.08)
	mbkrAddBox(b.metal, doorX-doorW*0.18, plinthH+doorH*0.72, zf+0.12, doorW*0.56, 0.05, 0.03)
	mbkrAddBox(b.metal, doorX-doorW*0.18, plinthH+doorH*0.28, zf+0.12, doorW*0.56, 0.05, 0.03)
	mbkrAddBox(b.metal, doorX+doorW*0.32, plinthH+doorH*0.48, zf+0.13, 0.04, 0.14, 0.05)

	// Wooden bread counter shutter on the right-center.
	cntX := w * 0.18
	cntW := math.Min(2.15, w*0.42)
	cntY := plinthH + 0.96
	mbkrAddBox(b.trim, cntX, cntY+0.52, zf+0.04, cntW+0.18, 1.18, 0.14)
	mbkrAddBox(b.glow, cntX, cntY+0.52, zf+0.06, cntW-0.06, 1.02, 0.05)
	mbkrAddBox(b.glass, cntX, cntY+0.82, zf+0.09, cntW-0.08, 0.36, 0.02)
	// Projecting wooden bread serving counter + brackets.
	mbkrAddBox(b.wood, cntX, cntY, zf+0.26, cntW+0.16, 0.09, 0.48)
	mbkrAddOrientedBox(b.trim, mbkrVec3{cntX - cntW*0.42, cntY - 0.36, zf + 0.04}, mbkrVec3{cntX - cntW*0.42, cntY - 0.03, zf + 0.42}, 0.07, 0.07)
	mbkrAddOrientedBox(b.trim, mbkrVec3{cntX + cntW*0.42, cntY - 0.36, zf + 0.04}, mbkrVec3{cntX + cntW*0.42, cntY - 0.03, zf + 0.42}, 0.07, 0.07)
	// Crusty round bread loaves sitting on the counter.
	mbkrAddPastryDisplay(b, rng, cntX, cntY+0.05, zf+0.24, cntW-0.20, cfg.segments)

	// Propped-up striped awning / shutter canopy over the bread counter.
	if cfg.awningDepth > 0 {
		mbkrAddStripedAwning(b.awningA, b.awningB, b.trim, cntX-cntW*0.56, cntX+cntW*0.56, cntY+1.18, zf+0.05, cfg.awningDepth, 0.38, 6, cfg.segments, false)
	}

	// Steep pitched medieval shingle roof.
	ridgeH := math.Max(1.65, h*0.42)
	mbkrAddGableRoof(b.roof, 0, h, 0, w, d, ridgeH, 0.34, 0.36)
	mbkrAddBox(b.trim, 0, h+ridgeH+0.03, 0, w+0.78, 0.12, 0.14)

	// Outdoor bakehouse seating tables.
	if cfg.tables > 0 {
		mbkrAddBistroTables(b, rng, cfg.tables, w*0.80, 0, zf+math.Max(1.15, cfg.awningDepth+0.45), cfg.segments)
	}
}

// --- Preset 3: Victorian Brick Cupcake & Bread Shop ---

func mbkrBuildVictorian(cfg mbkrNormalizedOpts, rng *mbkrRNG, b *mbkrBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	zf := d * 0.5
	plinthH := 0.16

	// Stone sidewalk plinth + red-brick main building volume.
	mbkrAddBox(b.trim, 0, plinthH*0.5, 0.40, w+0.36, plinthH, d+1.10)
	mbkrAddBox(b.wall, 0, plinthH+(h-plinthH)*0.5, 0, w, h-plinthH, d)

	// Victorian brick parapet wall & stone coping along the roofline.
	parapetH := 0.46
	mbkrAddBox(b.wall, 0, h+parapetH*0.5, zf-0.14, w+0.04, parapetH, 0.28)
	mbkrAddBox(b.trim, 0, h+parapetH+0.05, zf-0.14, w+0.18, 0.10, 0.36)
	mbkrAddBox(b.trim, 0, h+0.04, 0, w+0.20, 0.12, d+0.20)

	// Painted timber Victorian fascia signboard with console corbels.
	shopTopY := math.Min(h*0.66, 2.95)
	mbkrAddBox(b.trim, 0, shopTopY, zf+0.08, w+0.08, 0.44, 0.16)
	mbkrAddBox(b.wood, 0, shopTopY, zf+0.15, w*0.88, 0.30, 0.04)
	// Decorative signboard cornice & side corbels.
	mbkrAddBox(b.trim, 0, shopTopY+0.24, zf+0.13, w+0.18, 0.08, 0.24)
	for _, sx := range []float64{-1, 1} {
		mbkrAddBox(b.trim, sx*(w*0.5-0.10), shopTopY-0.18, zf+0.12, 0.18, 0.52, 0.20)
	}

	// Recessed central transom door.
	doorW := math.Min(1.24, w*0.22)
	doorH := math.Min(shopTopY-0.30, 2.38)
	mbkrAddBox(b.trim, 0, plinthH+doorH*0.5, zf+0.02, doorW+0.18, doorH, 0.14)
	mbkrAddBox(b.wood, 0, plinthH+doorH*0.36, zf+0.05, doorW-0.06, doorH*0.70, 0.08)
	mbkrAddBox(b.glow, 0, plinthH+doorH*0.58, zf+0.08, doorW*0.64, doorH*0.36, 0.03)
	mbkrAddBox(b.glass, 0, plinthH+doorH*0.58, zf+0.10, doorW*0.64, doorH*0.36, 0.02)
	// Rectangular transom window above door.
	mbkrAddBox(b.glow, 0, plinthH+doorH*0.88, zf+0.08, doorW-0.12, doorH*0.16, 0.03)
	mbkrAddBox(b.glass, 0, plinthH+doorH*0.88, zf+0.10, doorW-0.12, doorH*0.16, 0.02)
	mbkrAddBox(b.metal, doorW*0.32, plinthH+doorH*0.42, zf+0.12, 0.04, 0.18, 0.05)

	// Bowed multi-pane Victorian bay display windows flanking the door.
	baySpan := w*0.5 - doorW*0.5 - 0.34
	if baySpan > 0.60 {
		bowSegs := max(4, cfg.segments/3)
		for _, side := range []float64{-1, 1} {
			bx := side * (doorW*0.5 + 0.17 + baySpan*0.5)
			sillY := plinthH + 0.64
			winH := math.Max(1.0, doorH-0.72)
			bowDepth := 0.36
			mbkrAddBowedBayWindow(b, bx, plinthH, sillY, winH, zf, baySpan, bowDepth, bowSegs)
			mbkrAddPastryDisplay(b, rng, bx, sillY+0.08, zf+bowDepth*0.45, baySpan*0.72, cfg.segments)
		}
	}

	// Upper-story Victorian sash windows with stone lintels.
	if h-shopTopY > 0.90 {
		uwY := shopTopY + 0.32 + (h-shopTopY-0.44)*0.5
		uwH := math.Min(1.18, (h-shopTopY-0.50)*0.80)
		for _, wx := range []float64{-w * 0.30, 0, w * 0.30} {
			mbkrAddBox(b.trim, wx, uwY+uwH*0.5+0.06, zf+0.05, 0.96, 0.12, 0.14)
			mbkrAddBox(b.trim, wx, uwY-uwH*0.5-0.04, zf+0.06, 0.94, 0.09, 0.16)
			mbkrAddBox(b.glow, wx, uwY, zf+0.03, 0.76, uwH, 0.03)
			mbkrAddBox(b.glass, wx, uwY, zf+0.05, 0.76, uwH, 0.02)
			mbkrAddBox(b.trim, wx, uwY, zf+0.07, 0.76, 0.04, 0.04)
			mbkrAddBox(b.trim, wx, uwY, zf+0.07, 0.04, uwH, 0.04)
		}
	}

	// Striped cloth awning beneath the fascia board.
	if cfg.awningDepth > 0 {
		stripes := int(math.Max(6, math.Round(w/0.50)))
		if stripes%2 == 1 {
			stripes++
		}
		mbkrAddStripedAwning(b.awningA, b.awningB, b.metal, -w*0.46, w*0.46, shopTopY-0.22, zf+0.06, cfg.awningDepth, 0.38, stripes, cfg.segments, true)
	}

	// Pitched slate roof behind the front parapet.
	ridgeH := math.Max(1.15, h*0.28)
	mbkrAddGableRoof(b.roof, 0, h+0.04, -0.08, w-0.08, d-0.20, ridgeH, 0.10, 0.12)

	// Rooftop red-brick chimney stack with twin clay chimney pots.
	if cfg.chimney {
		cx := w * 0.30
		cz := -d * 0.16
		cy := h + ridgeH*0.65
		mbkrAddBox(b.wall, cx, cy+0.68, cz, 0.92, 1.38, 0.54)
		mbkrAddBox(b.trim, cx, cy+1.38, cz, 1.04, 0.10, 0.64)
		for _, px := range []float64{-0.22, 0.22} {
			mbkrAddCylinder(b.roof, cx+px, cy+1.43, cz, 0.11, 0.09, 0.42, cfg.segments, false, true)
		}
	}

	// Outdoor bistro tables.
	if cfg.tables > 0 {
		mbkrAddBistroTables(b, rng, cfg.tables, w*0.82, 0, zf+math.Max(1.10, cfg.awningDepth+0.42), cfg.segments)
	}
}

// --- Preset 4: Mediterranean Wood-Fired Pizza Bakery ---

func mbkrBuildPizzeria(cfg mbkrNormalizedOpts, rng *mbkrRNG, b *mbkrBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	zf := d * 0.5
	plinthH := 0.14

	// Travertine plinth + Mediterranean terracotta stucco volume.
	mbkrAddBox(b.trim, 0, plinthH*0.5, 0.42, w+0.36, plinthH, d+1.10)
	mbkrAddBox(b.wall, 0, plinthH+(h-plinthH)*0.5, 0, w, h-plinthH, d)

	// Corner stucco pilasters and stepped cornice.
	for _, sx := range []float64{-1, 1} {
		mbkrAddBox(b.trim, sx*(w*0.5-0.12), plinthH+(h-plinthH)*0.5, zf+0.03, 0.28, h-plinthH, 0.14)
	}
	mbkrAddBox(b.trim, 0, h-0.06, 0, w+0.24, 0.14, d+0.24)

	// Arched wood-fired pizza oven alcove on the front-left.
	alcX := -w * 0.24
	alcR := math.Min(1.05, w*0.18)
	hearthY := plinthH + 0.88
	mbkrAddBox(b.trim, alcX, plinthH+0.44, zf+0.12, alcR*2.2, 0.88, 0.40)
	mbkrAddBox(b.wood, alcX, hearthY+0.04, zf+0.18, alcR*2.28, 0.08, 0.52)
	mbkrAddArchFrame(b.trim, alcX, hearthY+0.08, zf+0.12, alcR, 0.34, 0.18, cfg.segments)
	// Recessed domed oven mouth glowing warm inside alcove.
	mbkrAddDome(b.roof, alcX, hearthY+0.08, zf-0.04, alcR*0.76, alcR*0.72, 0.42, cfg.segments, max(4, cfg.segments/2))
	mbkrAddBox(b.glow, alcX, hearthY+0.36, zf+0.06, alcR*0.92, alcR*0.56, 0.10)
	// Pizza peel leaning by the oven counter.
	mbkrAddCylinderBetween(b.wood,
		mbkrVec3{alcX - alcR*0.92, plinthH, zf + 0.36},
		mbkrVec3{alcX - alcR*0.84, hearthY + 0.92, zf + 0.24},
		0.022, 0.022, max(6, cfg.segments/2), true, true)
	mbkrAddBox(b.wood, alcX-alcR*0.84, hearthY+1.06, zf+0.24, 0.28, 0.28, 0.03)

	// Brick oven flue rising from the arched oven alcove up through the roof.
	if cfg.chimney {
		flueH := h - hearthY + 1.55
		mbkrAddCylinder(b.roof, alcX, hearthY+alcR*0.85, zf-0.06, 0.34, 0.26, flueH, cfg.segments, false, true)
		mbkrAddCylinder(b.metal, alcX, h+0.35, zf-0.06, 0.30, 0.30, 0.08, cfg.segments, true, true)
		mbkrAddCylinder(b.metal, alcX, hearthY+alcR*0.85+flueH, zf-0.06, 0.34, 0.06, 0.24, cfg.segments, true, true)
	}

	// Arched entry door & serving window on the right side.
	doorX := w * 0.24
	doorW := math.Min(1.22, w*0.21)
	doorH := math.Min(2.24, h*0.56)
	mbkrAddBox(b.trim, doorX, plinthH+doorH*0.5, zf+0.03, doorW+0.18, doorH, 0.14)
	mbkrAddBox(b.wood, doorX, plinthH+doorH*0.44, zf+0.06, doorW-0.06, doorH*0.86, 0.08)
	mbkrAddBox(b.glow, doorX, plinthH+doorH*0.64, zf+0.09, doorW*0.58, doorH*0.36, 0.03)
	mbkrAddBox(b.glass, doorX, plinthH+doorH*0.64, zf+0.11, doorW*0.58, doorH*0.36, 0.02)
	mbkrAddArchFrame(b.trim, doorX, plinthH+doorH-0.04, zf+0.06, doorW*0.48, 0.14, 0.10, cfg.segments)

	// Striped Mediterranean awning across the shopfront.
	if cfg.awningDepth > 0 {
		stripes := int(math.Max(6, math.Round(w/0.48)))
		if stripes%2 == 1 {
			stripes++
		}
		mbkrAddStripedAwning(b.awningA, b.awningB, b.metal, -w*0.46, w*0.46, math.Min(h*0.72, 3.00), zf+0.05, cfg.awningDepth, 0.40, stripes, cfg.segments, true)
	}

	// Low-pitched Mediterranean terracotta tile roof with barrel ridge tiles.
	ridgeH := math.Max(0.95, h*0.24)
	mbkrAddGableRoof(b.roof, 0, h+0.02, 0, w, d, ridgeH, 0.30, 0.32)
	// Decorative barrel ridge cap.
	mbkrAddCylinderBetween(b.roof,
		mbkrVec3{-w*0.5 - 0.30, h + ridgeH + 0.04, 0},
		mbkrVec3{w*0.5 + 0.30, h + ridgeH + 0.04, 0},
		0.11, 0.11, max(8, cfg.segments/2), true, true)

	// Outdoor A-frame menu chalkboard near the front-right entrance.
	cbX := w*0.44 + rng.Range(-0.08, 0.08)
	cbZ := zf + 0.85
	cbYaw := -0.28 + rng.Range(-0.08, 0.08)
	mbkrAddMenuChalkboard(b, cbX, plinthH, cbZ, cbYaw)

	// Outdoor pizzeria tables.
	if cfg.tables > 0 {
		mbkrAddBistroTables(b, rng, cfg.tables, w*0.74, 0, zf+math.Max(1.20, cfg.awningDepth+0.48), cfg.segments)
	}
}

// --- Preset 5: Modern Glass-Front Artisan Sourdough Bakery Cafe ---

func mbkrBuildModern(cfg mbkrNormalizedOpts, rng *mbkrRNG, b *mbkrBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	zf := d * 0.5
	plinthH := 0.10

	// Concrete sidewalk plinth.
	mbkrAddBox(b.wall, 0, plinthH*0.5, 0.45, w+0.36, plinthH, d+1.20)
	// Recessed rear & side structural shell so the front is an open glass storefront.
	shellD := d - 0.55
	mbkrAddBox(b.wall, 0, plinthH+(h-plinthH)*0.5, -0.275, w, h-plinthH, shellD)
	// Warm glowing interior back wall visible through the glass storefront.
	mbkrAddBox(b.glow, 0, plinthH+(h-plinthH)*0.48, zf-0.52, w-0.36, (h-plinthH)*0.86, 0.06)

	// Side framing piers + upper timber slat cladding band.
	pierW := 0.34
	for _, sx := range []float64{-1, 1} {
		mbkrAddBox(b.wall, sx*(w*0.5-pierW*0.5), plinthH+(h-plinthH)*0.5, zf-0.25, pierW, h-plinthH, 0.54)
	}
	fasciaH := math.Min(0.95, h*0.24)
	fasciaY := h - fasciaH*0.5
	mbkrAddBox(b.wall, 0, fasciaY, zf-0.20, w, fasciaH, 0.44)
	// Vertical artisan timber slats across the upper fascia.
	slatN := int(math.Max(12, math.Round((w-0.4)/0.18)))
	for i := 0; i < slatN; i++ {
		sx := -(w*0.5 - 0.24) + (float64(i)+0.5)*(w-0.48)/float64(slatN)
		mbkrAddBox(b.wood, sx, fasciaY, zf+0.04, 0.075, fasciaH-0.14, 0.06)
	}

	// Floor-to-ceiling frameless/slim-mullion glass storefront.
	glassH := h - plinthH - fasciaH
	glassW := w - pierW*2
	mbkrAddBox(b.glass, 0, plinthH+glassH*0.5, zf-0.02, glassW, glassH, 0.04)
	// Slim dark aluminum mullions & entry door frame.
	mullionN := 4
	for i := 0; i <= mullionN; i++ {
		mx := -glassW*0.5 + float64(i)*glassW/float64(mullionN)
		mbkrAddBox(b.trim, mx, plinthH+glassH*0.5, zf, 0.055, glassH, 0.09)
	}
	mbkrAddBox(b.trim, 0, plinthH+glassH-0.03, zf, glassW, 0.06, 0.09)
	mbkrAddBox(b.trim, 0, plinthH+0.03, zf, glassW, 0.06, 0.09)
	// Glass door vertical stainless pull handles.
	doorCenterX := -glassW * 0.25
	mbkrAddCylinder(b.metal, doorCenterX+0.12, plinthH+0.88, zf+0.08, 0.016, 0.016, 0.52, max(6, cfg.segments/2), true, true)
	mbkrAddCylinder(b.metal, doorCenterX-0.12, plinthH+0.88, zf+0.08, 0.016, 0.016, 0.52, max(6, cfg.segments/2), true, true)

	// Interior artisan sourdough counter display behind the glass.
	cntW := glassW * 0.58
	cntX := glassW * 0.16
	mbkrAddBox(b.wood, cntX, plinthH+0.48, zf-0.28, cntW, 0.96, 0.42)
	mbkrAddBox(b.glass, cntX, plinthH+1.16, zf-0.28, cntW-0.08, 0.40, 0.36)
	mbkrAddPastryDisplay(b, rng, cntX, plinthH+0.98, zf-0.28, cntW-0.22, cfg.segments)

	// Warm interior pendant lights suspended inside behind the storefront glass.
	pendantN := int(math.Max(3, math.Round(glassW/1.35)))
	pendTopY := plinthH + glassH - 0.06
	pendY := pendTopY - 0.62
	for i := 0; i < pendantN; i++ {
		px := -glassW*0.40 + (float64(i)+0.5)*glassW*0.80/float64(pendantN)
		mbkrAddCylinder(b.metal, px, pendY+0.12, zf-0.24, 0.012, 0.012, pendTopY-(pendY+0.12), max(6, cfg.segments/2), true, true)
		mbkrAddCylinder(b.trim, px, pendY, zf-0.24, 0.14, 0.04, 0.15, cfg.segments, false, true)
		mbkrAddDome(b.glow, px, pendY-0.03, zf-0.24, 0.075, 0.075, 0.075, cfg.segments, max(4, cfg.segments/2))
	}

	// Minimalist cantilevered canopy with timber soffit and recessed light strip.
	if cfg.awningDepth > 0 {
		canY := plinthH + glassH + 0.04
		mbkrAddBox(b.awningA, 0, canY+0.06, zf+cfg.awningDepth*0.5, w+0.12, 0.12, cfg.awningDepth)
		mbkrAddBox(b.awningB, 0, canY-0.01, zf+cfg.awningDepth*0.5, w-0.04, 0.04, cfg.awningDepth-0.08)
		mbkrAddBox(b.glow, 0, canY-0.035, zf+cfg.awningDepth*0.5, w*0.78, 0.02, 0.08)
		// Tension tie rods back to upper facade.
		for _, sx := range []float64{-w * 0.38, w * 0.38} {
			mbkrAddCylinderBetween(b.metal,
				mbkrVec3{sx, canY + 0.10, zf + cfg.awningDepth*0.78},
				mbkrVec3{sx, h - 0.16, zf + 0.02},
				0.018, 0.018, max(6, cfg.segments/2), true, true)
		}
	}

	// Standing-seam flat roof with parapet coping.
	mbkrAddBox(b.roof, 0, h+0.08, 0, w+0.14, 0.16, d+0.14)
	mbkrAddBox(b.trim, 0, h+0.18, 0, w+0.20, 0.06, d+0.20)

	// Rooftop stainless/dark-steel bakery exhaust flue.
	if cfg.chimney {
		fx := w * 0.28
		fz := -d * 0.20
		mbkrAddBox(b.trim, fx, h+0.32, fz, 0.56, 0.34, 0.56)
		mbkrAddCylinder(b.metal, fx, h+0.48, fz, 0.16, 0.16, 1.05, cfg.segments, false, true)
		mbkrAddCylinder(b.metal, fx, h+1.53, fz, 0.24, 0.06, 0.18, cfg.segments, true, true)
	}

	// Sidewalk cafe tables.
	if cfg.tables > 0 {
		mbkrAddBistroTables(b, rng, cfg.tables, w*0.84, 0, zf+math.Max(1.05, cfg.awningDepth+0.35), cfg.segments)
	}
}

// --- Shared Architectural Props & Details ---

func mbkrAddPastryDisplay(b *mbkrBuckets, rng *mbkrRNG, cx, baseY, cz, spanW float64, segs int) {
	if spanW <= 0.25 {
		return
	}
	mbkrAddBox(b.wood, cx, baseY+0.02, cz, spanW, 0.04, 0.22)
	count := int(math.Max(3, math.Round(spanW/0.32)))
	step := spanW / float64(count)
	loafSegs := max(6, segs/2)
	for i := 0; i < count; i++ {
		lx := cx - spanW*0.5 + (float64(i)+0.5)*step + rng.Range(-0.02, 0.02)
		if i%2 == 0 {
			// Round artisan sourdough boule.
			r := 0.095 * rng.Range(0.88, 1.12)
			mbkrAddDome(b.wood, lx, baseY+0.04, cz+rng.Range(-0.02, 0.02), r, r*0.72, r, loafSegs, max(3, loafSegs/2))
		} else {
			// Angled baguette / pastry loaf.
			yaw := rng.Range(-0.35, 0.35)
			mbkrAddBoxRotY(b.wood, lx, baseY+0.08, cz+rng.Range(-0.02, 0.02), 0.18, 0.075, 0.085, yaw)
		}
	}
}

func mbkrAddStripedAwning(matA, matB, metal *mbkrSubmesh, x0, x1, yTop, zWall, depth, drop float64, stripes, segs int, scalloped bool) {
	if depth <= 0 || x1 <= x0 || stripes < 1 {
		return
	}
	totalW := x1 - x0
	sw := totalW / float64(stripes)
	valanceH := 0.20
	thickness := 0.032

	for i := 0; i < stripes; i++ {
		dst := matA
		if i%2 == 1 {
			dst = matB
		}
		sx0 := x0 + float64(i)*sw
		sx1 := sx0 + sw
		midX := 0.5 * (sx0 + sx1)

		// Sloped canopy panel from (zWall, yTop) to (zWall+depth, yTop-drop).
		a := mbkrVec3{midX, yTop, zWall}
		b := mbkrVec3{midX, yTop - drop, zWall + depth}
		mbkrAddOrientedBox(dst, a, b, sw+0.002, thickness)

		// Front valance flap.
		if scalloped {
			// Rectangular upper valance + semicircular scallop tongue.
			mbkrAddBox(dst, midX, yTop-drop-valanceH*0.35, zWall+depth, sw+0.002, valanceH*0.70, thickness)
			mbkrAddCylinderBetween(dst,
				mbkrVec3{midX, yTop - drop - valanceH*0.65, zWall + depth - thickness*0.5},
				mbkrVec3{midX, yTop - drop - valanceH*0.65, zWall + depth + thickness*0.5},
				sw*0.48, sw*0.48, max(6, segs/2), true, true)
		} else {
			mbkrAddBox(dst, midX, yTop-drop-valanceH*0.5, zWall+depth, sw+0.002, valanceH, thickness)
		}
	}

	// Side wrought-iron support arms.
	for _, bx := range []float64{x0 + 0.04, x1 - 0.04} {
		mbkrAddOrientedBox(metal,
			mbkrVec3{bx, yTop - drop - 0.04, zWall + depth*0.92},
			mbkrVec3{bx, yTop - drop - 0.42, zWall},
			0.036, 0.036)
	}
}

func mbkrAddBowedBayWindow(b *mbkrBuckets, cx, groundY, sillY, winH, zWall, spanW, bowDepth float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	halfW := spanW * 0.5
	// Build a curved/polygonal projecting bay along angle [-pi/2 .. +pi/2].
	for i := 0; i < segs; i++ {
		t0 := -math.Pi*0.5 + math.Pi*float64(i)/float64(segs)
		t1 := -math.Pi*0.5 + math.Pi*float64(i+1)/float64(segs)
		x0 := cx + halfW*math.Sin(t0)
		z0 := zWall + bowDepth*math.Cos(t0)
		x1 := cx + halfW*math.Sin(t1)
		z1 := zWall + bowDepth*math.Cos(t1)
		mx, mz := 0.5*(x0+x1), 0.5*(z0+z1)
		segLen := math.Hypot(x1-x0, z1-z0)
		yaw := math.Atan2(z1-z0, x1-x0)

		// Painted timber knee wall panel.
		kneeH := sillY - groundY
		mbkrAddBoxRotY(b.trim, mx, groundY+kneeH*0.5, mz, segLen+0.02, kneeH, 0.12, -yaw)
		// Sill ledge.
		mbkrAddBoxRotY(b.trim, mx, sillY+0.03, mz+0.02, segLen+0.05, 0.07, 0.18, -yaw)
		// Window glass + warm recessed glow.
		mbkrAddBoxRotY(b.glass, mx, sillY+0.06+winH*0.5, mz, segLen+0.01, winH, 0.03, -yaw)
		// Mullion post at segment start.
		mbkrAddBox(b.trim, x0, sillY+0.06+winH*0.5, z0, 0.055, winH, 0.07)
		// Horizontal transom bar.
		mbkrAddBoxRotY(b.trim, mx, sillY+0.06+winH*0.66, mz+0.01, segLen+0.02, 0.04, 0.06, -yaw)
		// Top cornice cap.
		mbkrAddBoxRotY(b.trim, mx, sillY+0.06+winH+0.04, mz+0.02, segLen+0.06, 0.09, 0.20, -yaw)
	}
	// Glowing showcase backdrop behind the bowed glass.
	mbkrAddBox(b.glow, cx, sillY+0.06+winH*0.5, zWall+0.04, spanW-0.16, winH-0.06, 0.05)
}

func mbkrAddMenuChalkboard(b *mbkrBuckets, cx, groundY, cz, yaw float64) {
	boardH := 0.96
	boardW := 0.58
	spread := 0.34
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	rot := func(lx, ly, lz float64) mbkrVec3 {
		return mbkrVec3{
			x: cx + lx*cosY + lz*sinY,
			y: groundY + ly,
			z: cz - lx*sinY + lz*cosY,
		}
	}
	// Front and back A-frame panels.
	mbkrAddOrientedBox(b.wood, rot(0, 0, spread*0.5), rot(0, boardH, 0.02), boardW, 0.04)
	mbkrAddOrientedBox(b.wood, rot(0, 0, -spread*0.5), rot(0, boardH, -0.02), boardW, 0.04)
	// Dark slate writing face on front.
	mbkrAddOrientedBox(b.trim, rot(0, 0.14, spread*0.46), rot(0, boardH-0.08, 0.06), boardW-0.10, 0.02)
}

func mbkrAddBistroTables(b *mbkrBuckets, rng *mbkrRNG, count int, spanW, baseY, cz float64, segs int) {
	if count <= 0 {
		return
	}
	tableR := 0.36
	tableH := 0.74
	step := spanW / float64(count)
	for i := 0; i < count; i++ {
		tx := -spanW*0.5 + (float64(i)+0.5)*step + rng.Range(-0.08, 0.08)
		tz := cz + rng.Range(-0.08, 0.08)

		// Cast-iron pedestal base + column + tabletop.
		mbkrAddCylinder(b.metal, tx, baseY, tz, 0.22, 0.12, 0.05, segs, true, true)
		mbkrAddCylinder(b.metal, tx, baseY+0.05, tz, 0.036, 0.030, tableH-0.09, max(6, segs/2), false, true)
		mbkrAddCylinder(b.wood, tx, baseY+tableH-0.04, tz, tableR, tableR, 0.04, segs, true, true)

		// Tiny pastry plate & coffee cup on tabletop.
		cupX := tx + rng.Range(-0.12, 0.12)
		cupZ := tz + rng.Range(-0.12, 0.12)
		mbkrAddCylinder(b.trim, cupX, baseY+tableH, cupZ, 0.08, 0.07, 0.015, max(6, segs/2), true, true)
		mbkrAddCylinder(b.awningB, cupX+0.10, baseY+tableH, cupZ-0.04, 0.032, 0.036, 0.065, max(6, segs/2), true, true)

		// Two flanking bistro chairs.
		for _, side := range []float64{-1, 1} {
			cx := tx + side*(tableR+0.26)
			chairYaw := side*math.Pi*0.5 + rng.Range(-0.22, 0.22)
			mbkrAddBistroChair(b, cx, baseY, tz+rng.Range(-0.06, 0.06), chairYaw, segs)
		}
	}
}

func mbkrAddBistroChair(b *mbkrBuckets, cx, baseY, cz, yaw float64, segs int) {
	seatH := 0.45
	seatR := 0.19
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	rot := func(lx, lz float64) (float64, float64) {
		return cx + lx*cosY + lz*sinY, cz - lx*sinY + lz*cosY
	}
	// Round timber seat.
	mbkrAddCylinder(b.wood, cx, baseY+seatH-0.03, cz, seatR, seatR, 0.03, max(8, segs/2), true, true)
	// Four slender iron legs.
	for _, lx := range []float64{-0.13, 0.13} {
		for _, lz := range []float64{-0.13, 0.13} {
			px, pz := rot(lx, lz)
			mbkrAddCylinder(b.metal, px, baseY, pz, 0.014, 0.014, seatH-0.03, 6, true, true)
		}
	}
	// Backrest uprights + curved top rail.
	for _, lx := range []float64{-0.13, 0.13} {
		px, pz := rot(lx, -0.15)
		mbkrAddCylinder(b.metal, px, baseY+seatH, pz, 0.014, 0.014, 0.40, 6, true, true)
	}
	bx, bz := rot(0, -0.15)
	mbkrAddBoxRotY(b.wood, bx, baseY+seatH+0.34, bz, 0.30, 0.11, 0.03, yaw)
}

// --- Low-Level Mesh Primitives ---

type mbkrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbkrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbkrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbkrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbkrSubmesh) AddFlatQuad(a, b, c, d mbkrVec3, su, sv float64) {
	nx, ny, nz := mbkrTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, su, 0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, su, sv)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, sv)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mbkrSubmesh) AddFlatTri(a, b, c mbkrVec3, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mbkrTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

type mbkrVec3 struct {
	x, y, z float64
}

func mbkrAdd(a, b mbkrVec3) mbkrVec3 { return mbkrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mbkrSub(a, b mbkrVec3) mbkrVec3 { return mbkrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mbkrScale(a mbkrVec3, s float64) mbkrVec3 { return mbkrVec3{a.x * s, a.y * s, a.z * s} }

func mbkrCross(a, b mbkrVec3) mbkrVec3 {
	return mbkrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbkrUnit(a mbkrVec3) mbkrVec3 {
	nx, ny, nz := mbkrNormalize3(a.x, a.y, a.z)
	return mbkrVec3{nx, ny, nz}
}

func mbkrOrthoBasis(axis mbkrVec3) (mbkrVec3, mbkrVec3, mbkrVec3) {
	w := mbkrUnit(axis)
	ref := mbkrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mbkrVec3{1, 0, 0}
	}
	u := mbkrUnit(mbkrCross(ref, w))
	v := mbkrUnit(mbkrCross(w, u))
	return u, v, w
}

func mbkrAddBox(m *mbkrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mbkrAddBoxRotY(m, cx, cy, cz, sx, sy, sz, 0)
}

func mbkrAddBoxRotY(m *mbkrSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) mbkrVec3 {
		return mbkrVec3{
			x: cx + lx*cosY + lz*sinY,
			y: cy + ly,
			z: cz - lx*sinY + lz*cosY,
		}
	}
	// +Z front
	m.AddFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), sx, sy)
	// -Z back
	m.AddFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), sx, sy)
	// +X right
	m.AddFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), sz, sy)
	// -X left
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), sz, sy)
	// +Y top
	m.AddFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), sx, sz)
	// -Y bottom
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), sx, sz)
}

func mbkrAddOrientedBox(m *mbkrSubmesh, a, b mbkrVec3, width, height float64) {
	dir := mbkrSub(b, a)
	length := math.Sqrt(dir.x*dir.x + dir.y*dir.y + dir.z*dir.z)
	if length < 1e-6 || width <= 0 || height <= 0 {
		return
	}
	u, v, w := mbkrOrthoBasis(dir)
	hw, hh := width*0.5, height*0.5
	c := func(along, du, dv float64) mbkrVec3 {
		return mbkrAdd(
			mbkrAdd(a, mbkrScale(w, along)),
			mbkrAdd(mbkrScale(u, du), mbkrScale(v, dv)),
		)
	}
	p000 := c(0, -hw, -hh)
	p010 := c(0, hw, -hh)
	p011 := c(0, hw, hh)
	p001 := c(0, -hw, hh)
	p100 := c(length, -hw, -hh)
	p110 := c(length, hw, -hh)
	p111 := c(length, hw, hh)
	p101 := c(length, -hw, hh)

	m.AddFlatQuad(p000, p001, p011, p010, width, height)
	m.AddFlatQuad(p100, p110, p111, p101, width, height)
	m.AddFlatQuad(p001, p101, p111, p011, length, width)
	m.AddFlatQuad(p010, p110, p100, p000, length, width)
	m.AddFlatQuad(p011, p111, p110, p010, length, height)
	m.AddFlatQuad(p000, p100, p101, p001, length, height)
}

func mbkrAddCylinder(m *mbkrSubmesh, cx, y0, cz, r0, r1, height float64, segs int, capBottom, capTop bool) {
	mbkrAddCylinderBetween(m, mbkrVec3{cx, y0, cz}, mbkrVec3{cx, y0 + height, cz}, r0, r1, segs, capBottom, capTop)
}

func mbkrAddCylinderBetween(m *mbkrSubmesh, a, b mbkrVec3, r0, r1 float64, segs int, capA, capB bool) {
	dir := mbkrSub(b, a)
	length := math.Sqrt(dir.x*dir.x + dir.y*dir.y + dir.z*dir.z)
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, w := mbkrOrthoBasis(dir)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mbkrAdd(mbkrScale(u, ct), mbkrScale(v, st))
		n := mbkrUnit(mbkrAdd(radial, mbkrScale(w, slope)))
		p0 := mbkrAdd(a, mbkrScale(radial, r0))
		p1 := mbkrAdd(b, mbkrScale(radial, r1))
		uCoord := float64(i) / float64(segs)
		m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, uCoord, 0)
		m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uCoord, length)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.AddTri(i0, i2, i3)
		m.AddTri(i0, i3, i1)
	}

	if capA && r0 > 1e-6 {
		nA := mbkrScale(w, -1)
		cIdx := m.AddVertex(a.x, a.y, a.z, nA.x, nA.y, nA.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			theta := 2.0 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			p := mbkrAdd(a, mbkrAdd(mbkrScale(u, ct*r0), mbkrScale(v, st*r0)))
			m.AddVertex(p.x, p.y, p.z, nA.x, nA.y, nA.z, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if capB && r1 > 1e-6 {
		cIdx := m.AddVertex(b.x, b.y, b.z, w.x, w.y, w.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			theta := 2.0 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			p := mbkrAdd(b, mbkrAdd(mbkrScale(u, ct*r1), mbkrScale(v, st*r1)))
			m.AddVertex(p.x, p.y, p.z, w.x, w.y, w.z, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func mbkrAddDome(m *mbkrSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 3 || rings < 2 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	baseIdx := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		phi := (math.Pi * 0.5) * float64(r) / float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		vCoord := float64(r) / float64(rings)
		for s := 0; s <= segs; s++ {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := cy + ry*sp
			pz := cz + rz*cp*st
			nx := cp * ct / rx
			ny := sp / ry
			nz := cp * st / rz
			if r == rings {
				nx, ny, nz = 0, 1, 0
			}
			m.AddVertex(px, py, pz, nx, ny, nz, float64(s)/float64(segs), vCoord)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := baseIdx + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.AddTri(i0, i2, i1)
			m.AddTri(i1, i2, i3)
		}
	}
}

func mbkrAddArchFrame(m *mbkrSubmesh, cx, y0, zCenter, radius, depth, thickness float64, segs int) {
	if segs < 4 || radius <= 0 || thickness <= 0 || depth <= 0 {
		return
	}
	rIn := math.Max(0.05, radius-thickness)
	rOut := radius
	hz := depth * 0.5
	for i := 0; i < segs; i++ {
		t0 := math.Pi * float64(i) / float64(segs)
		t1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		in0F := mbkrVec3{cx + rIn*c0, y0 + rIn*s0, zCenter + hz}
		in1F := mbkrVec3{cx + rIn*c1, y0 + rIn*s1, zCenter + hz}
		out0F := mbkrVec3{cx + rOut*c0, y0 + rOut*s0, zCenter + hz}
		out1F := mbkrVec3{cx + rOut*c1, y0 + rOut*s1, zCenter + hz}

		in0B := mbkrVec3{cx + rIn*c0, y0 + rIn*s0, zCenter - hz}
		in1B := mbkrVec3{cx + rIn*c1, y0 + rIn*s1, zCenter - hz}
		out0B := mbkrVec3{cx + rOut*c0, y0 + rOut*s0, zCenter - hz}
		out1B := mbkrVec3{cx + rOut*c1, y0 + rOut*s1, zCenter - hz}

		// Front face
		m.AddFlatQuad(in0F, out0F, out1F, in1F, thickness, 0.25)
		// Back face
		m.AddFlatQuad(out0B, in0B, in1B, out1B, thickness, 0.25)
		// Outer extrados
		m.AddFlatQuad(out0F, out0B, out1B, out1F, depth, 0.25)
		// Inner intrados
		m.AddFlatQuad(in0B, in0F, in1F, in1B, depth, 0.25)
	}
}

func mbkrAddTorus(m *mbkrSubmesh, cx, cy, cz, majorR, minorR float64, segs, tubeSegs int, axis byte) {
	if segs < 4 || tubeSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	baseIdx := uint32(len(m.positions))
	stride := uint32(tubeSegs + 1)
	for i := 0; i <= segs; i++ {
		u := 2.0 * math.Pi * float64(i) / float64(segs)
		cu, su := math.Cos(u), math.Sin(u)
		for j := 0; j <= tubeSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(tubeSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			r := majorR + minorR*cv
			var lx, ly, lz, nx, ny, nz float64
			if axis == 'z' {
				lx, ly, lz = r*cu, r*su, minorR*sv
				nx, ny, nz = cv*cu, cv*su, sv
			} else {
				lx, ly, lz = r*cu, minorR*sv, r*su
				nx, ny, nz = cv*cu, sv, cv*su
			}
			m.AddVertex(cx+lx, cy+ly, cz+lz, nx, ny, nz, float64(i)/float64(segs), float64(j)/float64(tubeSegs))
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			i0 := baseIdx + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.AddTri(i0, i2, i1)
			m.AddTri(i1, i2, i3)
		}
	}
}

func mbkrAddGableRoof(m *mbkrSubmesh, cx, yEave, cz, spanX, spanZ, ridgeH, overhangX, overhangZ float64) {
	hx := spanX*0.5 + overhangX
	hz := spanZ*0.5 + overhangZ
	yTop := yEave + ridgeH

	fl := mbkrVec3{cx - hx, yEave, cz + hz}
	fr := mbkrVec3{cx + hx, yEave, cz + hz}
	bl := mbkrVec3{cx - hx, yEave, cz - hz}
	br := mbkrVec3{cx + hx, yEave, cz - hz}
	rl := mbkrVec3{cx - hx, yTop, cz}
	rr := mbkrVec3{cx + hx, yTop, cz}

	slopeLen := math.Hypot(hz, ridgeH)
	// Front slope (+Z)
	m.AddFlatQuad(fl, fr, rr, rl, 2*hx, slopeLen)
	// Back slope (-Z)
	m.AddFlatQuad(br, bl, rl, rr, 2*hx, slopeLen)
	// Left gable triangle (-X)
	m.AddFlatTri(bl, fl, rl, 0, 0, 2*hz, 0, hz, ridgeH)
	// Right gable triangle (+X)
	m.AddFlatTri(fr, br, rr, 0, 0, 2*hz, 0, hz, ridgeH)
	// Bottom soffit (-Y)
	m.AddFlatQuad(bl, br, fr, fl, 2*hx, 2*hz)
}

func mbkrAddMansardRoof(m *mbkrSubmesh, cx, yBase, cz, w, d, lowerH, upperH, inset float64) {
	hx0, hz0 := w*0.5, d*0.5
	hx1 := math.Max(0.25, hx0-inset)
	hz1 := math.Max(0.25, hz0-inset)
	yMid := yBase + lowerH
	yTop := yMid + upperH

	bFL := mbkrVec3{cx - hx0, yBase, cz + hz0}
	bFR := mbkrVec3{cx + hx0, yBase, cz + hz0}
	bBR := mbkrVec3{cx + hx0, yBase, cz - hz0}
	bBL := mbkrVec3{cx - hx0, yBase, cz - hz0}

	mFL := mbkrVec3{cx - hx1, yMid, cz + hz1}
	mFR := mbkrVec3{cx + hx1, yMid, cz + hz1}
	mBR := mbkrVec3{cx + hx1, yMid, cz - hz1}
	mBL := mbkrVec3{cx - hx1, yMid, cz - hz1}

	hx2 := math.Max(0.10, hx1-0.25)
	hz2 := math.Max(0.10, hz1-0.25)
	tFL := mbkrVec3{cx - hx2, yTop, cz + hz2}
	tFR := mbkrVec3{cx + hx2, yTop, cz + hz2}
	tBR := mbkrVec3{cx + hx2, yTop, cz - hz2}
	tBL := mbkrVec3{cx - hx2, yTop, cz - hz2}

	// Lower steep mansard faces
	m.AddFlatQuad(bFL, bFR, mFR, mFL, w, lowerH)
	m.AddFlatQuad(bFR, bBR, mBR, mFR, d, lowerH)
	m.AddFlatQuad(bBR, bBL, mBL, mBR, w, lowerH)
	m.AddFlatQuad(bBL, bFL, mFL, mBL, d, lowerH)

	// Upper shallow cap slopes
	m.AddFlatQuad(mFL, mFR, tFR, tFL, w, 0.4)
	m.AddFlatQuad(mFR, mBR, tBR, tFR, d, 0.4)
	m.AddFlatQuad(mBR, mBL, tBL, tBR, w, 0.4)
	m.AddFlatQuad(mBL, mFL, tFL, tBL, d, 0.4)

	// Flat roof deck
	m.AddFlatQuad(tFL, tFR, tBR, tBL, hx2*2, hz2*2)
}

// --- Math, Color, RNG, and File Utilities ---

type mbkrRNG struct {
	state uint64
}

func mbkrNewRNG(seed int64) *mbkrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbkrRNG{state: s}
}

func (r *mbkrRNG) Next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbkrRNG) Float64() float64 {
	return float64(r.Next()>>11) / float64(uint64(1)<<53)
}

func (r *mbkrRNG) Range(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func mbkrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbkrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || !mbkrIsFinite(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbkrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mbkrNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mbkrSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbkrParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	r, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid red channel in %q", s)
	}
	g, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid green channel in %q", s)
	}
	b, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid blue channel in %q", s)
	}
	return [3]float64{
		mbkrSRGBToLinear(float64(r) / 255.0),
		mbkrSRGBToLinear(float64(g) / 255.0),
		mbkrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbkrVec4Color(c [3]float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(c[0]),
		Y: float32(c[1]),
		Z: float32(c[2]),
		W: 1.0,
	}
}

func mbkrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbkrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbakery-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}
