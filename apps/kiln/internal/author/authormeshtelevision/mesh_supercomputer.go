package authormeshtelevision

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
	mspcDefaultPreset       = "cray"
	mspcDefaultRadius       = 1.35
	mspcDefaultHeight       = 2.15
	mspcDefaultColumns      = 12
	mspcDefaultStages       = 5
	mspcDefaultCables       = 16
	mspcDefaultSegments     = 24
	mspcDefaultSeed         = int64(1)
	mspcDefaultChassisColor = "#232830"
	mspcDefaultAccentColor  = "#b8252a"
	mspcDefaultGoldColor    = "#d4a63a"
	mspcDefaultBenchColor   = "#3a2c26"
	mspcDefaultGlowColor    = "#2ef2ff"

	mspcMinColumns  = 4
	mspcMaxColumns  = 24
	mspcMinStages   = 2
	mspcMaxStages   = 10
	mspcMinCables   = 0
	mspcMaxCables   = 48
	mspcMinSegments = 8
	mspcMaxSegments = 64
)

// MeshSupercomputerOptions configures BuildMeshSupercomputer and WriteMeshSupercomputerGLB.
type MeshSupercomputerOptions struct {
	Preset       string
	Radius       float64
	Height       float64
	Columns      int
	Stages       int
	Cables       int
	Segments     int
	Seed         int64
	ChassisColor string
	AccentColor  string
	GoldColor    string
	BenchColor   string
	GlowColor    string
}

// DefaultMeshSupercomputerOptions returns the default procedural supercomputer centerpiece options.
func DefaultMeshSupercomputerOptions() MeshSupercomputerOptions {
	return MeshSupercomputerOptions{
		Preset:       mspcDefaultPreset,
		Radius:       mspcDefaultRadius,
		Height:       mspcDefaultHeight,
		Columns:      mspcDefaultColumns,
		Stages:       mspcDefaultStages,
		Cables:       mspcDefaultCables,
		Segments:     mspcDefaultSegments,
		Seed:         mspcDefaultSeed,
		ChassisColor: mspcDefaultChassisColor,
		AccentColor:  mspcDefaultAccentColor,
		GoldColor:    mspcDefaultGoldColor,
		BenchColor:   mspcDefaultBenchColor,
		GlowColor:    mspcDefaultGlowColor,
	}
}

// MeshSupercomputerReport summarizes a BuildMeshSupercomputer or WriteMeshSupercomputerGLB run.
type MeshSupercomputerReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Radius    float64    `json:"radius"`
	Height    float64    `json:"height"`
	Columns   int        `json:"columns"`
	Stages    int        `json:"stages"`
	Cables    int        `json:"cables"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mspcNormalizedOpts struct {
	preset       string
	radius       float64
	height       float64
	columns      int
	stages       int
	cables       int
	segments     int
	seed         int64
	chassisColor [3]float64
	accentColor  [3]float64
	goldColor    [3]float64
	benchColor   [3]float64
	glowColor    [3]float64
}

func mspcNormalizeOptions(opts MeshSupercomputerOptions) (mspcNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mspcDefaultPreset
	}
	switch preset {
	case "cray", "quantum", "exascale", "aicore", "nasa":
	default:
		return mspcNormalizedOpts{}, fmt.Errorf("gen mesh supercomputer: unsupported preset %q (want cray, quantum, exascale, aicore, or nasa)", opts.Preset)
	}

	if !mspcIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mspcNormalizedOpts{}, fmt.Errorf("gen mesh supercomputer: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mspcIsFinite(opts.Height) || opts.Height <= 0 {
		return mspcNormalizedOpts{}, fmt.Errorf("gen mesh supercomputer: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Columns < mspcMinColumns || opts.Columns > mspcMaxColumns {
		return mspcNormalizedOpts{}, fmt.Errorf("gen mesh supercomputer: columns must be in [%d, %d], got %d", mspcMinColumns, mspcMaxColumns, opts.Columns)
	}
	if opts.Stages < mspcMinStages || opts.Stages > mspcMaxStages {
		return mspcNormalizedOpts{}, fmt.Errorf("gen mesh supercomputer: stages must be in [%d, %d], got %d", mspcMinStages, mspcMaxStages, opts.Stages)
	}
	if opts.Cables < mspcMinCables || opts.Cables > mspcMaxCables {
		return mspcNormalizedOpts{}, fmt.Errorf("gen mesh supercomputer: cables must be in [%d, %d], got %d", mspcMinCables, mspcMaxCables, opts.Cables)
	}
	if opts.Segments < mspcMinSegments || opts.Segments > mspcMaxSegments {
		return mspcNormalizedOpts{}, fmt.Errorf("gen mesh supercomputer: segments must be in [%d, %d], got %d", mspcMinSegments, mspcMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mspcParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	chassisColor, err := parseColor(opts.ChassisColor, mspcDefaultChassisColor, "chassis-color")
	if err != nil {
		return mspcNormalizedOpts{}, err
	}
	accentColor, err := parseColor(opts.AccentColor, mspcDefaultAccentColor, "accent-color")
	if err != nil {
		return mspcNormalizedOpts{}, err
	}
	goldColor, err := parseColor(opts.GoldColor, mspcDefaultGoldColor, "gold-color")
	if err != nil {
		return mspcNormalizedOpts{}, err
	}
	benchColor, err := parseColor(opts.BenchColor, mspcDefaultBenchColor, "bench-color")
	if err != nil {
		return mspcNormalizedOpts{}, err
	}
	glowColor, err := parseColor(opts.GlowColor, mspcDefaultGlowColor, "glow-color")
	if err != nil {
		return mspcNormalizedOpts{}, err
	}

	return mspcNormalizedOpts{
		preset:       preset,
		radius:       opts.Radius,
		height:       opts.Height,
		columns:      opts.Columns,
		stages:       opts.Stages,
		cables:       opts.Cables,
		segments:     opts.Segments,
		seed:         opts.Seed,
		chassisColor: chassisColor,
		accentColor:  accentColor,
		goldColor:    goldColor,
		benchColor:   benchColor,
		glowColor:    glowColor,
	}, nil
}

type mspcMaterials struct {
	chassis *mspcSubmesh
	accent  *mspcSubmesh
	gold    *mspcSubmesh
	bench   *mspcSubmesh
	glow    *mspcSubmesh
}

// BuildMeshSupercomputer constructs a deterministic procedural supercomputer centerpiece model.
func BuildMeshSupercomputer(opts MeshSupercomputerOptions) (*scenemodel.Built, MeshSupercomputerReport, error) {
	cfg, err := mspcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSupercomputerReport{}, err
	}

	mats := &mspcMaterials{
		chassis: &mspcSubmesh{},
		accent:  &mspcSubmesh{},
		gold:    &mspcSubmesh{},
		bench:   &mspcSubmesh{},
		glow:    &mspcSubmesh{},
	}
	rng := mspcNewRNG(cfg.seed)

	switch cfg.preset {
	case "cray":
		mspcBuildCray(cfg, rng, mats)
	case "quantum":
		mspcBuildQuantum(cfg, rng, mats)
	case "exascale":
		mspcBuildExascale(cfg, rng, mats)
	case "aicore":
		mspcBuildAICore(cfg, rng, mats)
	case "nasa":
		mspcBuildNASA(cfg, rng, mats)
	}

	// Ground to Y=0 and scale vertically to exact target height if needed.
	allMeshes := []*mspcSubmesh{mats.chassis, mats.accent, mats.gold, mats.bench, mats.glow}
	mspcNormalizeVerticalBounds(allMeshes, cfg.height)

	chassisRough := float32(0.38)
	chassisMetal := float32(0.64)
	accentRough := float32(0.22)
	accentMetal := float32(0.18)
	goldRough := float32(0.16)
	goldMetal := float32(0.94)
	benchRough := float32(0.66)
	benchMetal := float32(0.04)
	glowGain := float32(2.4)

	switch cfg.preset {
	case "quantum":
		chassisRough = 0.28
		chassisMetal = 0.82
		goldRough = 0.13
		goldMetal = 0.97
		glowGain = 2.8
	case "exascale":
		chassisRough = 0.34
		chassisMetal = 0.72
		accentRough = 0.26
		accentMetal = 0.45
		glowGain = 2.6
	case "aicore":
		chassisRough = 0.30
		chassisMetal = 0.78
		accentRough = 0.20
		accentMetal = 0.52
		glowGain = 3.0
	case "nasa":
		chassisRough = 0.46
		chassisMetal = 0.48
		accentRough = 0.32
		accentMetal = 0.14
		benchRough = 0.58
		glowGain = 2.1
	}

	chassisMat := scenemodel.Material{
		Name: "supercomputer_chassis",
		BaseColor: math3d.Vec4{
			X: float32(cfg.chassisColor[0]),
			Y: float32(cfg.chassisColor[1]),
			Z: float32(cfg.chassisColor[2]),
			W: 1.0,
		},
		Roughness: chassisRough,
		Metallic:  chassisMetal,
	}
	accentMat := scenemodel.Material{
		Name: "supercomputer_accent",
		BaseColor: math3d.Vec4{
			X: float32(cfg.accentColor[0]),
			Y: float32(cfg.accentColor[1]),
			Z: float32(cfg.accentColor[2]),
			W: 1.0,
		},
		Roughness: accentRough,
		Metallic:  accentMetal,
	}
	goldMat := scenemodel.Material{
		Name: "supercomputer_gold",
		BaseColor: math3d.Vec4{
			X: float32(cfg.goldColor[0]),
			Y: float32(cfg.goldColor[1]),
			Z: float32(cfg.goldColor[2]),
			W: 1.0,
		},
		Roughness: goldRough,
		Metallic:  goldMetal,
	}
	benchMat := scenemodel.Material{
		Name: "supercomputer_bench",
		BaseColor: math3d.Vec4{
			X: float32(cfg.benchColor[0]),
			Y: float32(cfg.benchColor[1]),
			Z: float32(cfg.benchColor[2]),
			W: 1.0,
		},
		Roughness: benchRough,
		Metallic:  benchMetal,
	}
	glowMat := scenemodel.Material{
		Name: "supercomputer_glow",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glowColor[0]),
			Y: float32(cfg.glowColor[1]),
			Z: float32(cfg.glowColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.glowColor[0]) * glowGain,
			Y: float32(cfg.glowColor[1]) * glowGain,
			Z: float32(cfg.glowColor[2]) * glowGain,
		},
		Roughness: 0.14,
		Metallic:  0.05,
	}

	type mspcPartSpec struct {
		mesh *mspcSubmesh
		mat  scenemodel.Material
	}
	specs := []mspcPartSpec{
		{mats.chassis, chassisMat},
		{mats.accent, accentMat},
		{mats.gold, goldMat},
		{mats.bench, benchMat},
		{mats.glow, glowMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sp.mesh.positions, sp.mesh.normals, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("supercomputer")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSupercomputerReport{}, fmt.Errorf("gen mesh supercomputer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"supercomputer": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "supercomputer",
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

	rep := MeshSupercomputerReport{
		Preset:    cfg.preset,
		Radius:    cfg.radius,
		Height:    cfg.height,
		Columns:   cfg.columns,
		Stages:    cfg.stages,
		Cables:    cfg.cables,
		Segments:  cfg.segments,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mspcCleanVec3(bMin),
		BoundsMax: mspcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSupercomputerGLB generates a procedural supercomputer centerpiece and writes it atomically to outPath.
func WriteMeshSupercomputerGLB(outPath string, opts MeshSupercomputerOptions) (MeshSupercomputerReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSupercomputerReport{}, errors.New("gen mesh supercomputer: output path is required")
	}

	built, rep, err := BuildMeshSupercomputer(opts)
	if err != nil {
		return MeshSupercomputerReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSupercomputerReport{}, fmt.Errorf("gen mesh supercomputer: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSupercomputerReport{}, fmt.Errorf("gen mesh supercomputer: mkdir: %w", err)
	}
	if err := mspcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSupercomputerReport{}, fmt.Errorf("gen mesh supercomputer: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset 1: 1976 Cray-1 C-shaped Vector Supercomputer with Circular Bench
// -----------------------------------------------------------------------------

func mspcBuildCray(cfg mspcNormalizedOpts, rng *mspcRNG, mats *mspcMaterials) {
	R := cfg.radius
	H := cfg.height
	cols := cfg.columns

	// C-shape spans 270 degrees (3*pi/2), leaving a 90-degree walk-in maintenance gap facing +Z.
	arcStart := math.Pi * 0.75
	arcSpan := math.Pi * 1.5
	step := arcSpan / float64(cols)

	innerR := R * 0.44
	midR := R * 0.72
	benchInnerR := R * 0.71
	benchOuterR := R * 1.00
	plinthH := H * 0.055
	benchSeatY := H * 0.23
	cushionH := H * 0.055
	towerTopY := H * 0.94

	// Central floor deck inside the C-core (dark chassis plate).
	mats.chassis.addArcWedge(0, innerR*1.04, 0, plinthH*0.65, arcStart-0.06, arcStart+arcSpan+0.06, cfg.segments)

	// Recessed base toe-kick plinth under the cabinets and bench.
	mats.chassis.addArcWedge(innerR*0.95, benchOuterR*0.95, 0, plinthH, arcStart, arcStart+arcSpan, cfg.segments)

	// Power-supply skirt housing beneath the leather seating bench.
	mats.chassis.addArcWedge(benchInnerR, benchOuterR*0.96, plinthH, benchSeatY-cushionH, arcStart, arcStart+arcSpan, cfg.segments)

	// Build each of the C-shaped radial vertical cabinet columns.
	for i := 0; i < cols; i++ {
		a0 := arcStart + float64(i)*step
		a1 := a0 + step
		aMid := 0.5 * (a0 + a1)
		gap := step * 0.06

		// Main vertical trapezoidal chassis wedge.
		mats.chassis.addArcWedge(innerR, midR, plinthH, towerTopY, a0+gap, a1-gap, 2)

		// Glossy outer wrap accent door panels (segmented into stages vertically).
		panelMinY := benchSeatY + H*0.02
		panelMaxY := towerTopY - H*0.03
		stageH := (panelMaxY - panelMinY) / float64(cfg.stages)
		for s := 0; s < cfg.stages; s++ {
			y0 := panelMinY + float64(s)*stageH + stageH*0.04
			y1 := panelMinY + float64(s+1)*stageH - stageH*0.04
			// Alternate subtle crimson/gold trim strips on the outer glossy doors.
			mats.accent.addArcWedge(midR*0.99, midR*1.035, y0, y1, a0+gap*1.3, a1-gap*1.3, 2)
		}

		// Vertical gold trim mullions between panels.
		mats.gold.addArcWedge(midR*1.00, midR*1.045, panelMinY, panelMaxY, a0+gap*0.6, a0+gap*1.25, 1)

		// Top crown louver shroud & ventilation header.
		mats.chassis.addArcWedge(innerR*0.98, midR*1.02, towerTopY, H, a0+gap*0.5, a1-gap*0.5, 2)
		mats.accent.addArcWedge(midR*1.00, midR*1.045, towerTopY+H*0.012, H-H*0.012, a0+gap*1.1, a1-gap*1.1, 2)

		// Emissive diagnostic status light bar near the top of each column.
		ledWidth := (a1 - a0) * (0.28 + 0.12*rng.Float64())
		mats.glow.addArcWedge(midR*1.03, midR*1.055, towerTopY-H*0.025, towerTopY-H*0.008, aMid-ledWidth*0.5, aMid+ledWidth*0.5, 1)

		// Tufted circular leather bench cushion segment around the base.
		cGap := step * 0.035
		mats.bench.addArcWedge(benchInnerR, benchOuterR, benchSeatY-cushionH, benchSeatY, a0+cGap, a1-cGap, 3)
		// Rounded bolster lip along the outer rim of the leather seat.
		bolsterR := cushionH * 0.42
		bolsterY := benchSeatY - cushionH*0.48
		mats.bench.AddTorusArc(benchOuterR-bolsterR*0.35, bolsterY, bolsterR, a0+cGap, a1-cGap, 3, 8)
		// Subtle tufted button dimple detail (accent/gold brass tack at seat center).
		bx := (benchInnerR + benchOuterR) * 0.5 * math.Cos(aMid)
		bz := (benchInnerR + benchOuterR) * 0.5 * math.Sin(aMid)
		mats.gold.AddCylinder(bx, benchSeatY, bz, R*0.014, R*0.014, H*0.006, 8, true)

		// Inner C-core backplane vertical copper/gold busbars (visible inside the walk-in C).
		inX := (innerR - R*0.025) * math.Cos(aMid)
		inZ := (innerR - R*0.025) * math.Sin(aMid)
		mats.gold.AddCylinder(inX, plinthH, inZ, R*0.012, R*0.012, towerTopY-plinthH-H*0.04, 8, true)
	}

	// Horizontal gold power-distribution rings inside the C-core.
	for s := 0; s < cfg.stages; s++ {
		ry := plinthH + (towerTopY-plinthH)*(float64(s)+0.5)/float64(cfg.stages)
		mats.gold.AddTorusArc(innerR-R*0.032, ry, R*0.011, arcStart+0.05, arcStart+arcSpan-0.05, cfg.segments, 8)
	}

	// Optional internal interconnect cables bundled along the inner C-core backplane.
	if cfg.cables > 0 {
		for c := 0; c < cfg.cables; c++ {
			t := (float64(c) + 0.5) / float64(cfg.cables)
			ang := arcStart + 0.08 + t*(arcSpan-0.16)
			rBus := innerR - R*(0.045+0.025*rng.Float64())
			y0 := plinthH + H*0.04
			y1 := towerTopY - H*(0.08+0.12*rng.Float64())
			pts := make([][3]float64, 0, 8)
			for k := 0; k < 8; k++ {
				u := float64(k) / 7.0
				aOff := ang + 0.04*math.Sin(u*math.Pi*2.0+float64(c))
				rr := rBus - R*0.015*math.Sin(u*math.Pi)
				pts = append(pts, [3]float64{rr * math.Cos(aOff), y0 + u*(y1-y0), rr * math.Sin(aOff)})
			}
			mats.gold.addTubeAlongPoints(pts, R*0.0085, 6)
		}
	}

	// Top circular exhaust cap rim.
	mats.gold.AddTorusArc((innerR+midR)*0.5, H-H*0.006, H*0.006, arcStart, arcStart+arcSpan, cfg.segments, 8)
}

// -----------------------------------------------------------------------------
// Preset 2: Golden Chandelier Dilution-Refrigerator Quantum Computer
// -----------------------------------------------------------------------------

func mspcBuildQuantum(cfg mspcNormalizedOpts, rng *mspcRNG, mats *mspcMaterials) {
	R := cfg.radius
	H := cfg.height
	stages := cfg.stages
	segs := cfg.segments

	// Grounded cryo-laboratory vibration-isolation base pad & damping ring.
	baseH := H * 0.045
	mats.chassis.AddCylinder(0, 0, 0, R*0.92, R*0.88, baseH, segs, true)
	mats.bench.AddCylinder(0, baseH, 0, R*0.80, R*0.78, H*0.018, segs, true)

	// Overhead cryostat mounting flange crown at y = H, supported by 3 slender brushed-steel gantry struts.
	flangeY := H * 0.90
	flangeH := H - flangeY
	mats.chassis.AddCylinder(0, flangeY, 0, R*0.86, R*0.84, flangeH*0.65, segs, true)
	mats.accent.AddCylinder(0, flangeY+flangeH*0.65, 0, R*0.68, R*0.62, flangeH*0.35, segs, true)
	// Cryostat vacuum port collars on top crown.
	for p := 0; p < 4; p++ {
		ang := float64(p)*math.Pi*0.5 + math.Pi*0.25
		px := R * 0.56 * math.Cos(ang)
		pz := R * 0.56 * math.Sin(ang)
		mats.gold.AddCylinder(px, flangeY-H*0.02, pz, R*0.06, R*0.055, flangeH*0.85, 12, true)
	}

	// 3 outer gantry suspension pillars connecting grounded base to top cryostat flange.
	for g := 0; g < 3; g++ {
		ang := float64(g)*2.0*math.Pi/3.0 + math.Pi/6.0
		gx := R * 0.80 * math.Cos(ang)
		gz := R * 0.80 * math.Sin(ang)
		mats.chassis.AddCylinder(gx, baseH, gz, R*0.045, R*0.038, flangeY-baseH+flangeH*0.2, 12, true)
		// Foot damper pad.
		mats.bench.AddCylinder(gx, baseH, gz, R*0.075, R*0.065, H*0.03, 12, true)
		// Upper brace collar.
		mats.accent.AddCylinder(gx, flangeY-H*0.05, gz, R*0.065, R*0.065, H*0.045, 12, true)
	}

	// Concentric gold-plated OFHC copper thermal stages descending from the flange.
	topStageY := flangeY - H*0.06
	botStageY := H * 0.24
	stageRadii := make([]float64, stages)
	stageYs := make([]float64, stages)

	for s := 0; s < stages; s++ {
		t := float64(s) / float64(stages-1)
		// Taper radius smoothly from 0.58*R (50K stage) down to 0.24*R (15mK mixing chamber).
		sr := R * (0.58 - 0.34*math.Pow(t, 0.85))
		sy := topStageY - t*(topStageY-botStageY)
		plateH := H * (0.022 - 0.005*t)
		stageRadii[s] = sr
		stageYs[s] = sy

		// Polished gold thermal plate.
		mats.gold.AddCylinder(0, sy-plateH, 0, sr, sr, plateH, segs, true)
		// Beveled accent thermal-shield rim lip.
		mats.gold.AddTorusArc(sr, sy-plateH*0.5, plateH*0.52, 0, 2*math.Pi, segs, 8)

		// Vertical gold structural support rods between stages.
		if s > 0 {
			rodCount := 6
			if s == stages-1 {
				rodCount = 4
			}
			rodR := sr * 0.82
			rodThick := R * 0.015
			yBot := sy
			yTop := stageYs[s-1] - H*0.018
			for r := 0; r < rodCount; r++ {
				ang := float64(r)*2.0*math.Pi/float64(rodCount) + float64(s)*0.22
				rx := rodR * math.Cos(ang)
				rz := rodR * math.Sin(ang)
				mats.gold.AddCylinder(rx, yBot, rz, rodThick, rodThick, yTop-yBot, 8, true)
			}
		} else {
			// Suspend first stage from top cryostat flange.
			for r := 0; r < 6; r++ {
				ang := float64(r) * 2.0 * math.Pi / 6.0
				rx := sr * 0.84 * math.Cos(ang)
				rz := sr * 0.84 * math.Sin(ang)
				mats.gold.AddCylinder(rx, sy, rz, R*0.018, R*0.018, flangeY-sy, 8, true)
			}
		}

		// Attenuator / cryogenic amplifier blocks around each stage perimeter.
		blockCount := cfg.columns / 2
		if blockCount < 4 {
			blockCount = 4
		}
		for b := 0; b < blockCount; b++ {
			ang := float64(b)*2.0*math.Pi/float64(blockCount) + float64(s)*0.31
			bx := sr * 0.64 * math.Cos(ang)
			bz := sr * 0.64 * math.Sin(ang)
			mats.accent.AddCylinder(bx, sy, bz, R*0.022, R*0.022, H*0.036, 8, true)
		}
	}

	// Central mixing-chamber core column.
	mats.gold.AddCylinder(0, botStageY, 0, R*0.075, R*0.10, topStageY-botStageY, segs, true)

	// Coiled coaxial microwave lines descending across the stages.
	if cfg.cables > 0 {
		for c := 0; c < cfg.cables; c++ {
			baseAng := float64(c) * 2.0 * math.Pi / float64(cfg.cables)
			twist := (0.45 + 0.35*rng.Float64()) * math.Pi
			if c%2 == 1 {
				twist = -twist
			}
			pts := make([][3]float64, 0, stages*4)
			totalSteps := stages * 4
			for k := 0; k < totalSteps; k++ {
				u := float64(k) / float64(totalSteps-1)
				y := flangeY - u*(flangeY-(botStageY-H*0.04))
				// Interpolate radius envelope slightly inside the tapering stages with sinusoidal coil loops.
				rEnv := R * (0.50 - 0.30*math.Pow(u, 0.85))
				rCoil := rEnv + R*0.032*math.Sin(u*float64(stages)*math.Pi*2.0)
				ang := baseAng + u*twist
				pts = append(pts, [3]float64{rCoil * math.Cos(ang), y, rCoil * math.Sin(ang)})
			}
			mats.gold.addTubeAlongPoints(pts, R*0.0085, 6)
		}
	}

	// Quantum processor sample puck & glowing QPU chip at the chandelier tip.
	qpuTopY := botStageY - H*0.02
	qpuBotY := H * 0.115
	mats.gold.AddCylinder(0, qpuBotY+H*0.03, 0, R*0.14, R*0.19, qpuTopY-(qpuBotY+H*0.03), segs, true)
	mats.chassis.AddBox(0, qpuBotY+H*0.025, 0, R*0.14, H*0.022, R*0.14)
	// Glowing quantum chip die & micro-resonator halo.
	mats.glow.AddBox(0, qpuBotY+H*0.012, 0, R*0.11, H*0.016, R*0.11)
	mats.glow.AddTorusArc(R*0.16, qpuBotY+H*0.025, R*0.014, 0, 2*math.Pi, segs, 8)
	// Subtle cryo-status telemetry ring on top cryostat flange.
	mats.glow.AddTorusArc(R*0.855, flangeY+flangeH*0.32, H*0.008, 0, 2*math.Pi, segs, 8)
}

// -----------------------------------------------------------------------------
// Preset 3: Curved Double-Sided Modern Liquid-Cooled Exascale GPU Aisle Cluster
// -----------------------------------------------------------------------------

func mspcBuildExascale(cfg mspcNormalizedOpts, rng *mspcRNG, mats *mspcMaterials) {
	R := cfg.radius
	H := cfg.height
	// Distribute columns across two facing curved rows of the GPU aisle.
	perSide := cfg.columns / 2
	if perSide < 2 {
		perSide = 2
	}

	floorH := H * 0.055
	rackBotY := floorH
	rackTopY := H * 0.88
	rackH := rackTopY - rackBotY
	rackDepth := R * 0.42
	aisleHalfW := R * 0.48
	arcSpan := math.Pi * 0.56 // graceful curved aisle sweep

	// Grounded raised-floor containment deck & anti-static central aisle runner.
	mats.chassis.AddBox(0, floorH*0.5, 0, R*2.05, floorH, R*2.10)
	mats.bench.AddBox(0, floorH+H*0.006, 0, aisleHalfW*1.65, H*0.012, R*1.92)

	// Two facing curved banks: left (-X side) and right (+X side).
	for side := -1; side <= 1; side += 2 {
		s := float64(side)
		// Center of curvature sits outward so the two banks bow gracefully around the aisle.
		curveR := R * 2.15
		centerX := s * (aisleHalfW + rackDepth*0.5 + curveR)

		for i := 0; i < perSide; i++ {
			t := 0.0
			if perSide > 1 {
				t = float64(i)/float64(perSide-1) - 0.5
			}
			ang := t * arcSpan
			// Point along arc facing inward toward aisle center.
			nx := -s * math.Cos(ang)
			nz := math.Sin(ang)
			cx := centerX + nx*curveR
			cz := nz * curveR
			// Tangent direction along the row.
			tx := -nz * s
			tz := -nx * s

			rackW := (arcSpan * curveR / float64(perSide)) * 0.88
			yaw := math.Atan2(nx, nz) // front faces inward along (nx, 0, nz)

			// Main anodized server rack cabinet.
			mats.chassis.AddOrientedBox(cx, rackBotY+rackH*0.5, cz, rackW, rackH, rackDepth, yaw)

			// Stacked GPU compute blade trays on front face.
			bladeH := (rackH * 0.86) / float64(cfg.stages)
			for b := 0; b < cfg.stages; b++ {
				by := rackBotY + rackH*0.07 + (float64(b)+0.5)*bladeH
				fx := cx + nx*(rackDepth*0.5+R*0.012)
				fz := cz + nz*(rackDepth*0.5+R*0.012)
				mats.accent.AddOrientedBox(fx, by, fz, rackW*0.86, bladeH*0.72, R*0.024, yaw)

				// Emissive status telemetry strip on alternating/seeded blades.
				if (i+b)%2 == 0 || rng.Float64() > 0.35 {
					lx := cx + nx*(rackDepth*0.5+R*0.028)
					lz := cz + nz*(rackDepth*0.5+R*0.028)
					mats.glow.AddOrientedBox(lx, by, lz, rackW*0.62, bladeH*0.14, R*0.012, yaw)
				}
			}

			// Vertical glowing edge light bars framing each rack front.
			for _, edge := range []float64{-0.46, 0.46} {
				ex := cx + nx*(rackDepth*0.5+R*0.016) + tx*(rackW*edge)
				ez := cz + nz*(rackDepth*0.5+R*0.016) + tz*(rackW*edge)
				mats.glow.AddOrientedBox(ex, rackBotY+rackH*0.5, ez, R*0.018, rackH*0.92, R*0.018, yaw)
			}

			// Rear vertical gold/copper liquid-cooling distribution manifold pipes.
			for _, off := range []float64{-0.22, 0.22} {
				mx := cx - nx*(rackDepth*0.5+R*0.05) + tx*(rackW*off)
				mz := cz - nz*(rackDepth*0.5+R*0.05) + tz*(rackW*off)
				mats.gold.AddCylinder(mx, rackBotY, mz, R*0.024, R*0.024, rackH*1.04, 10, true)
			}

			// Top coolant header quick-disconnect couplings.
			hx := cx + nx*0.05
			hz := cz + nz*0.05
			mats.gold.AddCylinder(hx, rackTopY, hz, R*0.04, R*0.04, H*0.045, 10, true)
		}
	}

	// Overhead power busway & hot-aisle containment bridge spanning between both curved banks.
	busY := H * 0.935
	busH := H - (H * 0.895)
	mats.chassis.AddBox(0, busY, 0, aisleHalfW*2.25, busH, R*1.90)
	mats.accent.AddBox(0, H-busH*0.15, 0, aisleHalfW*1.95, busH*0.30, R*1.82)
	// Overhead glowing aisle status strips.
	mats.glow.AddBox(0, busY-busH*0.48, 0, aisleHalfW*0.26, H*0.014, R*1.76)

	// Overhead gold liquid-cooling trunk pipes & drop whips (`cables`).
	for _, xOff := range []float64{-aisleHalfW * 0.72, aisleHalfW * 0.72} {
		pts := [][3]float64{
			{xOff, busY + busH*0.2, -R * 0.92},
			{xOff, busY + busH*0.2, R * 0.92},
		}
		mats.gold.addTubeAlongPoints(pts, R*0.036, 10)
	}
	if cfg.cables > 0 {
		for c := 0; c < cfg.cables; c++ {
			side := -1.0
			if c%2 == 1 {
				side = 1.0
			}
			u := (float64(c/2) + 0.5) / float64((cfg.cables+1)/2)
			z := (u - 0.5) * R * 1.65
			xStart := side * aisleHalfW * 0.72
			xEnd := side * (aisleHalfW + rackDepth*0.35)
			pts := [][3]float64{
				{xStart, busY, z},
				{xStart + side*R*0.14, busY - H*0.03, z},
				{xEnd, rackTopY + H*0.02, z},
				{xEnd, rackTopY - H*0.04, z},
			}
			mats.gold.addTubeAlongPoints(pts, R*0.014, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Sci-Fi Suspended Glowing Crystalline AI Core Mainframe
// -----------------------------------------------------------------------------

func mspcBuildAICore(cfg mspcNormalizedOpts, rng *mspcRNG, mats *mspcMaterials) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments

	// Grounded octagonal/circular armored containment dais.
	daisH := H * 0.08
	mats.chassis.AddCylinder(0, 0, 0, R*1.00, R*0.92, daisH, 8, true)
	mats.bench.AddCylinder(0, daisH, 0, R*0.76, R*0.74, H*0.018, 8, true)
	// Lower magnetic emitter ring & pedestal dish.
	mats.gold.AddTorusArc(R*0.44, daisH+H*0.04, H*0.022, 0, 2*math.Pi, segs, 10)
	mats.glow.AddTorusArc(R*0.36, daisH+H*0.028, H*0.012, 0, 2*math.Pi, segs, 8)

	// 4 armored cooling pylons at 45, 135, 225, 315 degrees leaning inward toward the core.
	for p := 0; p < 4; p++ {
		ang := float64(p)*math.Pi*0.5 + math.Pi*0.25
		dx := math.Cos(ang)
		dz := math.Sin(ang)
		yaw := math.Atan2(-dx, -dz)

		// Radial floor data conduit connecting dais center to pylon base.
		cStart := R * 0.34
		cEnd := R * 0.90
		cMid := 0.5 * (cStart + cEnd)
		mats.chassis.AddOrientedBox(dx*cMid, daisH+H*0.012, dz*cMid, R*0.11, H*0.022, cEnd-cStart, yaw)
		mats.glow.AddOrientedBox(dx*cMid, daisH+H*0.026, dz*cMid, R*0.036, H*0.010, cEnd-cStart, yaw)

		// Stepped inward-leaning armored pylon tower.
		steps := cfg.stages
		for s := 0; s < steps; s++ {
			t := float64(s) / float64(steps)
			y0 := daisH + t*(H*0.86-daisH)
			y1 := daisH + (t+1.0/float64(steps))*(H*0.86-daisH)
			yMid := 0.5 * (y0 + y1)
			// Lean inward as pylon rises.
			rad := R * (0.84 - 0.16*t)
			w := R * (0.22 - 0.06*t)
			d := R * (0.24 - 0.05*t)
			mats.chassis.AddOrientedBox(dx*rad, yMid, dz*rad, w, (y1-y0)*0.94, d, yaw)
			// Outer accent armor heat-sink plate.
			mats.accent.AddOrientedBox(dx*(rad+d*0.48), yMid, dz*(rad+d*0.48), w*0.82, (y1-y0)*0.76, d*0.24, yaw)
			// Inner facing emissive energy transfer strip.
			mats.glow.AddOrientedBox(dx*(rad-d*0.50), yMid, dz*(rad-d*0.50), w*0.24, (y1-y0)*0.82, d*0.10, yaw)
		}

		// Upper pylon emitter cap & cryo-coolant gold pipe running up the side.
		capRad := R * 0.64
		mats.accent.AddOrientedBox(dx*capRad, H*0.91, dz*capRad, R*0.16, H*0.09, R*0.22, yaw)
		px := dx*R*0.88 - dz*R*0.10
		pz := dz*R*0.88 + dx*R*0.10
		pts := [][3]float64{
			{px, daisH, pz},
			{dx*R*0.80 - dz*R*0.09, H * 0.45, dz*R*0.80 + dx*R*0.09},
			{dx*R*0.66 - dz*R*0.08, H * 0.88, dz*R*0.66 + dx*R*0.08},
		}
		mats.gold.addTubeAlongPoints(pts, R*0.018, 8)
	}

	// Upper containment halo crown bridging the 4 pylons at y = H.
	crownY := H * 0.945
	mats.chassis.AddTorusArc(R*0.64, crownY, H*0.038, 0, 2*math.Pi, segs, 10)
	mats.gold.AddTorusArc(R*0.52, crownY-H*0.02, H*0.016, 0, 2*math.Pi, segs, 8)
	// Crown apex spire ring to reach exact H.
	mats.accent.AddCylinder(0, crownY, 0, R*0.24, R*0.14, H-crownY, 8, true)

	// Suspended glowing crystalline / holographic neural-lattice monolith at center.
	coreBotY := H * 0.22
	coreTopY := H * 0.82
	coreMidY := 0.5 * (coreBotY + coreTopY)
	coreHalfH := 0.5 * (coreTopY - coreBotY)
	coreR := R * 0.28

	// Lower and upper crystalline bipyramid core (octagonal crystal monolith).
	mats.glow.AddCylinder(0, coreBotY, 0, R*0.02, coreR, coreHalfH, 8, true)
	mats.glow.AddCylinder(0, coreMidY, 0, coreR, R*0.02, coreHalfH, 8, true)

	// Concentric floating gold containment gimbal rings around the crystal.
	for s := 0; s < cfg.stages; s++ {
		t := (float64(s) + 0.5) / float64(cfg.stages)
		ry := coreBotY + t*(coreTopY-coreBotY)
		profile := math.Sin(t * math.Pi)
		ringR := coreR*(0.65+0.68*profile) + R*0.04
		mats.gold.AddTorusArc(ringR, ry, R*0.014, 0, 2*math.Pi, segs, 8)

		// Glowing neural nodes distributed around each lattice ring.
		nodeCount := cfg.columns
		for n := 0; n < nodeCount; n++ {
			ang := float64(n)*2.0*math.Pi/float64(nodeCount) + float64(s)*0.35
			nx := ringR * math.Cos(ang)
			nz := ringR * math.Sin(ang)
			mats.glow.AddSphere(nx, ry, nz, R*0.022, 8, 6)
		}
	}

	// Neural-lattice helical data tendrils (`cables`) arcing between lower emitter and upper crown.
	if cfg.cables > 0 {
		for c := 0; c < cfg.cables; c++ {
			baseAng := float64(c) * 2.0 * math.Pi / float64(cfg.cables)
			dir := 1.0
			if c%2 == 1 {
				dir = -1.0
			}
			pts := make([][3]float64, 0, 10)
			for k := 0; k < 10; k++ {
				u := float64(k) / 9.0
				y := (daisH + H*0.04) + u*(crownY-H*0.04-(daisH+H*0.04))
				bulge := math.Sin(u * math.Pi)
				rr := R*(0.30+0.14*rng.Float64()*bulge) + coreR*0.45*bulge
				ang := baseAng + dir*u*math.Pi*0.85
				pts = append(pts, [3]float64{rr * math.Cos(ang), y, rr * math.Sin(ang)})
			}
			mats.glow.addTubeAlongPoints(pts, R*0.008, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 5: 1960s NASA Mission-Control Room-Scale Mainframe Bank
// -----------------------------------------------------------------------------

func mspcBuildNASA(cfg mspcNormalizedOpts, rng *mspcRNG, mats *mspcMaterials) {
	R := cfg.radius
	H := cfg.height
	bays := cfg.columns
	if bays > 14 {
		bays = 14
	}

	// Curved semicircular bank (160 degrees) facing +Z.
	arcSpan := math.Pi * 0.88
	arcStart := -math.Pi*0.5 - arcSpan*0.5
	step := arcSpan / float64(bays)

	innerR := R * 0.58
	outerR := R * 1.00
	plinthH := H * 0.06
	hoodBotY := H * 0.90
	cabTopY := hoodBotY

	// Raised steel plinth under the curved cabinet bank.
	mats.chassis.addArcWedge(innerR*0.92, outerR, 0, plinthH, arcStart-0.04, arcStart+arcSpan+0.04, cfg.segments)

	// Overhead curved ventilation hood spanning the entire mainframe bank.
	mats.chassis.addArcWedge(innerR*0.94, outerR*1.02, hoodBotY, H, arcStart-0.03, arcStart+arcSpan+0.03, cfg.segments)
	mats.accent.addArcWedge(innerR*0.91, innerR*0.96, hoodBotY+H*0.015, H-H*0.015, arcStart-0.02, arcStart+arcSpan+0.02, cfg.segments)

	// Angled operator console desk shelf protruding in front of the curved bank.
	consoleY := H * 0.34
	mats.chassis.addArcWedge(innerR*0.66, innerR*0.98, consoleY-H*0.045, consoleY, arcStart+0.04, arcStart+arcSpan-0.04, cfg.segments)
	mats.bench.addArcWedge(innerR*0.63, innerR*0.72, consoleY-H*0.025, consoleY+H*0.018, arcStart+0.04, arcStart+arcSpan-0.04, cfg.segments)

	// Build each curved mainframe bay: alternating reel-to-reel tape bays and matrix light panels.
	for i := 0; i < bays; i++ {
		a0 := arcStart + float64(i)*step
		a1 := a0 + step
		aMid := 0.5 * (a0 + a1)
		gap := step * 0.05

		// Main cabinet body wedge.
		mats.chassis.addArcWedge(innerR, outerR, plinthH, cabTopY, a0+gap, a1-gap, 2)
		// Retro painted accent door panel on lower cabinet.
		mats.accent.addArcWedge(innerR*0.97, innerR*1.01, plinthH+H*0.02, consoleY-H*0.05, a0+gap*1.5, a1-gap*1.5, 2)

		// Front face center and inward-facing basis (facing origin from arc).
		fx := innerR * math.Cos(aMid)
		fz := innerR * math.Sin(aMid)
		nx := -math.Cos(aMid)
		nz := -math.Sin(aMid)
		tx := -nz
		tz := nx
		yaw := math.Atan2(nx, nz)
		bayW := innerR * step * 0.78

		if i%2 == 0 {
			// Reel-to-reel magnetic tape bay: recessed bezel + dual spoked metallic reels + tape head.
			tapeCenterY := H * 0.68
			reelR := math.Min(bayW*0.24, H*0.095)
			reelOff := bayW * 0.25

			// Recessed accent bezel frame.
			mats.accent.AddOrientedBox(fx+nx*R*0.015, tapeCenterY, fz+nz*R*0.015, bayW*0.92, H*0.30, R*0.03, yaw)

			// Left and right spoked metallic tape reels (oriented along inward normal).
			for _, side := range []float64{-1, 1} {
				rx := fx + nx*R*0.042 + tx*(side*reelOff)
				rz := fz + nz*R*0.042 + tz*(side*reelOff)
				mats.gold.addDiskOriented(rx, tapeCenterY+H*0.045, rz, nx, nz, reelR, R*0.022, 16)
				// Dark hub center cap.
				mats.chassis.addDiskOriented(rx+nx*R*0.014, tapeCenterY+H*0.045, rz+nz*R*0.014, nx, nz, reelR*0.34, R*0.018, 12)
			}
			// Read/write magnetic head assembly & vacuum column indicator lights below reels.
			mats.gold.AddOrientedBox(fx+nx*R*0.038, tapeCenterY-H*0.065, fz+nz*R*0.038, bayW*0.36, H*0.045, R*0.028, yaw)
			mats.glow.AddOrientedBox(fx+nx*R*0.036, tapeCenterY-H*0.115, fz+nz*R*0.036, bayW*0.58, H*0.018, R*0.016, yaw)
		} else {
			// Blinking matrix light panel + CRT status monitor bay.
			panelY := H * 0.68
			mats.accent.AddOrientedBox(fx+nx*R*0.015, panelY, fz+nz*R*0.015, bayW*0.90, H*0.32, R*0.028, yaw)

			// Grid of individual glowing matrix annunciator lights (rows = stages).
			rows := cfg.stages
			colsGrid := 4
			for r := 0; r < rows; r++ {
				ly := panelY - H*0.10 + (float64(r)+0.5)*(H*0.22/float64(rows))
				for c := 0; c < colsGrid; c++ {
					if rng.Float64() < 0.25 {
						continue
					}
					u := (float64(c)+0.5)/float64(colsGrid) - 0.5
					lx := fx + nx*R*0.034 + tx*(u*bayW*0.70)
					lz := fz + nz*R*0.034 + tz*(u*bayW*0.70)
					mats.glow.AddOrientedBox(lx, ly, lz, bayW*0.11, H*0.018, R*0.014, yaw)
				}
			}
		}

		// Operator console toggle-switch bank & glowing CRT scope on the desk shelf.
		deskX := (innerR * 0.80) * math.Cos(aMid)
		deskZ := (innerR * 0.80) * math.Sin(aMid)
		mats.gold.AddOrientedBox(deskX, consoleY+H*0.016, deskZ, bayW*0.64, H*0.018, R*0.08, yaw)
		if i%3 == 1 {
			// Vintage CRT status monitor housing resting on the console shelf.
			mats.chassis.AddOrientedBox(deskX, consoleY+H*0.075, deskZ, bayW*0.54, H*0.11, R*0.11, yaw)
			mats.glow.AddOrientedBox(deskX+nx*R*0.056, consoleY+H*0.078, deskZ+nz*R*0.056, bayW*0.42, H*0.078, R*0.014, yaw)
		}
	}

	// Rear copper-gold power & data trunk cables running along the outer back of the curved bank.
	if cfg.cables > 0 {
		for c := 0; c < cfg.cables; c++ {
			t := (float64(c) + 0.5) / float64(cfg.cables)
			ang := arcStart + 0.05 + t*(arcSpan-0.10)
			rBack := outerR + R*(0.02+0.025*rng.Float64())
			pts := [][3]float64{
				{rBack * math.Cos(ang), plinthH, rBack * math.Sin(ang)},
				{(rBack + R*0.03) * math.Cos(ang), H * 0.48, (rBack + R*0.03) * math.Sin(ang)},
				{rBack * math.Cos(ang), hoodBotY, rBack * math.Sin(ang)},
			}
			mats.gold.addTubeAlongPoints(pts, R*0.012, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Vertical Normalization Helper
// -----------------------------------------------------------------------------

func mspcNormalizeVerticalBounds(meshes []*mspcSubmesh, targetHeight float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, m := range meshes {
		for _, p := range m.positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if !mspcIsFinite(minY) || !mspcIsFinite(maxY) || maxY <= minY {
		return
	}
	curH := maxY - minY
	scaleY := targetHeight / curH
	for _, m := range meshes {
		for i := range m.positions {
			y := (float64(m.positions[i].Y) - minY) * scaleY
			m.positions[i].Y = float32(y)
		}
	}
}

// -----------------------------------------------------------------------------
// Submesh & Procedural Geometry Primitives
// -----------------------------------------------------------------------------

type mspcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mspcSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mspcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mspcSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mspcSubmesh) AddFlatQuad(p0, p1, p2, p3 [3]float64, u0, v0, u1, v1 float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
	nx, ny, nz = mspcNormalize3(nx, ny, nz)
	a := m.AddVertex(p0[0], p0[1], p0[2], nx, ny, nz, u0, v0)
	b := m.AddVertex(p1[0], p1[1], p1[2], nx, ny, nz, u1, v0)
	c := m.AddVertex(p2[0], p2[1], p2[2], nx, ny, nz, u1, v1)
	d := m.AddVertex(p3[0], p3[1], p3[2], nx, ny, nz, u0, v1)
	m.AddTri(a, b, c)
	m.AddTri(a, c, d)
}

func (m *mspcSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	m.AddOrientedBox(cx, cy, cz, sx, sy, sz, 0)
}

func (m *mspcSubmesh) AddOrientedBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*cyaw + lz*syaw,
			cy + ly,
			cz - lx*syaw + lz*cyaw,
		}
	}
	// +Z front
	m.AddFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 0, 0, 1, 1)
	// -Z back
	m.AddFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 0, 0, 1, 1)
	// +X right
	m.AddFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 0, 0, 1, 1)
	// -X left
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 0, 0, 1, 1)
	// +Y top
	m.AddFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 0, 0, 1, 1)
	// -Y bottom
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 0, 0, 1, 1)
}

// addCylinder builds a vertical cylinder or frustum from y0 to y0+h with outward normals.
func (m *mspcSubmesh) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capped bool) {
	if segs < 3 || h <= 0 {
		return
	}
	y1 := y0 + h
	slopeY := (rBot - rTop) / h
	ringBot := make([]uint32, segs+1)
	ringTop := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mspcNormalize3(ca, slopeY, sa)
		ringBot[i] = m.AddVertex(cx+rBot*ca, y0, cz+rBot*sa, nx, ny, nz, u, 0)
		ringTop[i] = m.AddVertex(cx+rTop*ca, y1, cz+rTop*sa, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ringBot[i], ringTop[i], ringTop[i+1])
		m.AddTri(ringBot[i], ringTop[i+1], ringBot[i+1])
	}
	if capped {
		if rTop > 1e-6 {
			cTop := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
			capRing := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) * 2.0 * math.Pi / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				capRing[i] = m.AddVertex(cx+rTop*ca, y1, cz+rTop*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.AddTri(cTop, capRing[i+1], capRing[i])
			}
		}
		if rBot > 1e-6 {
			cBot := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
			capRing := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := float64(i) * 2.0 * math.Pi / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				capRing[i] = m.AddVertex(cx+rBot*ca, y0, cz+rBot*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.AddTri(cBot, capRing[i], capRing[i+1])
			}
		}
	}
}

// addDiskOriented adds a horizontal-axis cylinder/disk centered at (cx,cy,cz) with axis along (nx, 0, nz).
func (m *mspcSubmesh) addDiskOriented(cx, cy, cz, nx, nz, r, thickness float64, segs int) {
	if segs < 3 || r <= 0 || thickness <= 0 {
		return
	}
	nx, _, nz = mspcNormalize3(nx, 0, nz)
	tx, tz := -nz, nx
	half := thickness * 0.5

	ringFront := make([]uint32, segs+1)
	ringBack := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := tx * ca
		ry := sa
		rz := tz * ca
		ringFront[i] = m.AddVertex(cx+nx*half+rx*r, cy+ry*r, cz+nz*half+rz*r, rx, ry, rz, u, 1)
		ringBack[i] = m.AddVertex(cx-nx*half+rx*r, cy+ry*r, cz-nz*half+rz*r, rx, ry, rz, u, 0)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ringBack[i], ringFront[i], ringFront[i+1])
		m.AddTri(ringBack[i], ringFront[i+1], ringBack[i+1])
	}

	// Front cap (+axis) and back cap (-axis).
	cF := m.AddVertex(cx+nx*half, cy, cz+nz*half, nx, 0, nz, 0.5, 0.5)
	cB := m.AddVertex(cx-nx*half, cy, cz-nz*half, -nx, 0, -nz, 0.5, 0.5)
	capF := make([]uint32, segs+1)
	capB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := tx * ca * r
		ry := sa * r
		rz := tz * ca * r
		capF[i] = m.AddVertex(cx+nx*half+rx, cy+ry, cz+nz*half+rz, nx, 0, nz, 0.5+0.5*ca, 0.5+0.5*sa)
		capB[i] = m.AddVertex(cx-nx*half+rx, cy+ry, cz-nz*half+rz, -nx, 0, -nz, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(cF, capF[i+1], capF[i])
		m.AddTri(cB, capB[i], capB[i+1])
	}
}

// addArcWedge builds a solid annular sector (or pie wedge when rIn == 0) from y0 to y1 over [a0, a1].
func (m *mspcSubmesh) addArcWedge(rIn, rOut, y0, y1, a0, a1 float64, segs int) {
	if segs < 1 || y1 <= y0 || rOut <= rIn || a1 <= a0 {
		return
	}
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		ang0 := a0 + t0*(a1-a0)
		ang1 := a0 + t1*(a1-a0)
		c0, s0 := math.Cos(ang0), math.Sin(ang0)
		c1, s1 := math.Cos(ang1), math.Sin(ang1)

		o0b := [3]float64{rOut * c0, y0, rOut * s0}
		o1b := [3]float64{rOut * c1, y0, rOut * s1}
		o0t := [3]float64{rOut * c0, y1, rOut * s0}
		o1t := [3]float64{rOut * c1, y1, rOut * s1}

		i0b := [3]float64{rIn * c0, y0, rIn * s0}
		i1b := [3]float64{rIn * c1, y0, rIn * s1}
		i0t := [3]float64{rIn * c0, y1, rIn * s0}
		i1t := [3]float64{rIn * c1, y1, rIn * s1}

		// Outer curved wall (+radial normal).
		m.AddFlatQuad(o0b, o0t, o1t, o1b, t0, 0, t1, 1)
		// Inner curved wall (-radial normal) if hollow.
		if rIn > 1e-6 {
			m.AddFlatQuad(i1b, i1t, i0t, i0b, t0, 0, t1, 1)
		}
		// Top cap (+Y).
		m.AddFlatQuad(i0t, o0t, o1t, i1t, t0, 0, t1, 1)
		// Bottom cap (-Y).
		m.AddFlatQuad(o0b, i0b, i1b, o1b, t0, 0, t1, 1)
	}

	// Start end cap at a0.
	c0, s0 := math.Cos(a0), math.Sin(a0)
	m.AddFlatQuad(
		[3]float64{rIn * c0, y0, rIn * s0},
		[3]float64{rIn * c0, y1, rIn * s0},
		[3]float64{rOut * c0, y1, rOut * s0},
		[3]float64{rOut * c0, y0, rOut * s0},
		0, 0, 1, 1,
	)
	// End cap at a1.
	c1, s1 := math.Cos(a1), math.Sin(a1)
	m.AddFlatQuad(
		[3]float64{rOut * c1, y0, rOut * s1},
		[3]float64{rOut * c1, y1, rOut * s1},
		[3]float64{rIn * c1, y1, rIn * s1},
		[3]float64{rIn * c1, y0, rIn * s1},
		0, 0, 1, 1,
	)
}

// addTorusArc builds a horizontal torus ring or arc centered at (0, y, 0).
func (m *mspcSubmesh) AddTorusArc(majorR, y, minorR, a0, a1 float64, majorSegs, minorSegs int) {
	if majorSegs < 2 || minorSegs < 3 || minorR <= 0 || majorR <= 0 || a1 <= a0 {
		return
	}
	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		ang := a0 + u*(a1-a0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rings[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			px := rr * ca
			py := y + minorR*sp
			pz := rr * sa
			nx := cp * ca
			ny := sp
			nz := cp * sa
			rings[i][j] = m.AddVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}
	}
}

// addTubeAlongPoints sweeps a circular tube along a 3D polyline.
func (m *mspcSubmesh) addTubeAlongPoints(pts [][3]float64, radius float64, radialSegs int) {
	if len(pts) < 2 || radius <= 0 || radialSegs < 3 {
		return
	}
	rings := make([][]uint32, len(pts))
	for i, p := range pts {
		var tx, ty, tz float64
		if i == 0 {
			tx, ty, tz = pts[1][0]-p[0], pts[1][1]-p[1], pts[1][2]-p[2]
		} else if i == len(pts)-1 {
			tx, ty, tz = p[0]-pts[i-1][0], p[1]-pts[i-1][1], p[2]-pts[i-1][2]
		} else {
			tx, ty, tz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tx, ty, tz = mspcNormalize3(tx, ty, tz)

		// Stable reference vector not parallel to tangent.
		ux, uy, uz := 0.0, 1.0, 0.0
		if math.Abs(ty) > 0.9 {
			ux, uy, uz = 1.0, 0.0, 0.0
		}
		// bx = normalize(T x U)
		bx, by, bz := mspcNormalize3(ty*uz-tz*uy, tz*ux-tx*uz, tx*uy-ty*ux)
		// nx = B x T
		nx, ny, nz := mspcNormalize3(by*tz-bz*ty, bz*tx-bx*tz, bx*ty-by*tx)

		vCoord := float64(i) / float64(len(pts)-1)
		rings[i] = make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			uCoord := float64(j) / float64(radialSegs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dx := bx*ca + nx*sa
			dy := by*ca + ny*sa
			dz := bz*ca + nz*sa
			rings[i][j] = m.AddVertex(p[0]+dx*radius, p[1]+dy*radius, p[2]+dz*radius, dx, dy, dz, uCoord, vCoord)
		}
	}
	for i := 0; i < len(pts)-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}
	}
}

// addSphere adds a UV sphere with outward normals.
func (m *mspcSubmesh) AddSphere(cx, cy, cz, r float64, segs, rings int) {
	if segs < 4 || rings < 3 || r <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			grid[j][i] = m.AddVertex(cx+r*nx, cy+r*ny, cz+r*nz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := grid[j][i]
			b := grid[j+1][i]
			c := grid[j+1][i+1]
			d := grid[j][i+1]
			if j > 0 {
				m.AddTri(a, d, b)
			}
			if j < rings-1 {
				m.AddTri(b, d, c)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & Atomic IO Helpers
// -----------------------------------------------------------------------------

type mspcRNG struct {
	state uint64
}

func mspcNewRNG(seed int64) *mspcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mspcRNG{state: s}
}

func (r *mspcRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mspcRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func mspcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mspcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || !mspcIsFinite(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mspcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mspcSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mspcParseHexRGBLinear(s string) ([3]float64, error) {
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	r, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	g, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	b, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		mspcSRGBToLinear(float64(r) / 255.0),
		mspcSRGBToLinear(float64(g) / 255.0),
		mspcSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mspcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsupercomputer-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
