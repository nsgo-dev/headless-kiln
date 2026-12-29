package authormeshhydrant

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
	mgrmDefaultPreset     = "victorian"
	mgrmDefaultBaseWidth  = 0.36
	mgrmDefaultBaseHeight = 0.18
	mgrmDefaultHornLength = 0.48
	mgrmDefaultHornRadius = 0.22
	mgrmDefaultHornFlutes = 8
	mgrmDefaultCrankAngle = 35.0
	mgrmDefaultSegments   = 24
	mgrmDefaultSeed       = int64(1)
	mgrmDefaultWoodColor  = "#5c2e16"
	mgrmDefaultBrassColor = "#d4a63a"
	mgrmDefaultVinylColor = "#141418"
	mgrmDefaultFeltColor  = "#1d5e3a"
	mgrmDefaultLabelColor = "#b82028"

	mgrmMinSegments = 8
	mgrmMaxSegments = 64
	mgrmMinFlutes   = 0
	mgrmMaxFlutes   = 24
)

// MeshGramophoneOptions configures BuildMeshGramophone and WriteMeshGramophoneGLB.
type MeshGramophoneOptions struct {
	Preset     string
	BaseWidth  float64
	BaseHeight float64
	HornLength float64
	HornRadius float64
	HornFlutes int
	CrankAngle float64
	Segments   int
	Seed       int64
	WoodColor  string
	BrassColor string
	VinylColor string
	FeltColor  string
	LabelColor string
}

// DefaultMeshGramophoneOptions returns the default Victorian antique gramophone generator options.
func DefaultMeshGramophoneOptions() MeshGramophoneOptions {
	return MeshGramophoneOptions{
		Preset:     mgrmDefaultPreset,
		BaseWidth:  mgrmDefaultBaseWidth,
		BaseHeight: mgrmDefaultBaseHeight,
		HornLength: mgrmDefaultHornLength,
		HornRadius: mgrmDefaultHornRadius,
		HornFlutes: mgrmDefaultHornFlutes,
		CrankAngle: mgrmDefaultCrankAngle,
		Segments:   mgrmDefaultSegments,
		Seed:       mgrmDefaultSeed,
		WoodColor:  mgrmDefaultWoodColor,
		BrassColor: mgrmDefaultBrassColor,
		VinylColor: mgrmDefaultVinylColor,
		FeltColor:  mgrmDefaultFeltColor,
		LabelColor: mgrmDefaultLabelColor,
	}
}

// MeshGramophoneReport summarizes a BuildMeshGramophone or WriteMeshGramophoneGLB run.
type MeshGramophoneReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	BaseWidth   float64    `json:"baseWidth"`
	BaseHeight  float64    `json:"baseHeight"`
	HornLength  float64    `json:"hornLength"`
	HornRadius  float64    `json:"hornRadius"`
	HornFlutes  int        `json:"hornFlutes"`
	CrankAngle  float64    `json:"crankAngle"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mgrmNormalizedOpts struct {
	preset     string
	baseWidth  float64
	baseHeight float64
	hornLength float64
	hornRadius float64
	hornFlutes int
	crankAngle float64
	segments   int
	seed       int64
	woodColor  [3]float64
	brassColor [3]float64
	vinylColor [3]float64
	feltColor  [3]float64
	labelColor [3]float64
}

func mgrmNormalizeOptions(opts MeshGramophoneOptions) (mgrmNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgrmDefaultPreset
	}
	switch preset {
	case "victorian", "cylinder", "victrola", "portable", "steampunk":
	default:
		return mgrmNormalizedOpts{}, fmt.Errorf("gen mesh gramophone: unsupported preset %q (want victorian, cylinder, victrola, portable, or steampunk)", opts.Preset)
	}

	if !mgrmIsFinite(opts.BaseWidth) || opts.BaseWidth <= 0 {
		return mgrmNormalizedOpts{}, fmt.Errorf("gen mesh gramophone: base-width must be finite and > 0, got %v", opts.BaseWidth)
	}
	if !mgrmIsFinite(opts.BaseHeight) || opts.BaseHeight <= 0 {
		return mgrmNormalizedOpts{}, fmt.Errorf("gen mesh gramophone: base-height must be finite and > 0, got %v", opts.BaseHeight)
	}
	if !mgrmIsFinite(opts.HornLength) || opts.HornLength <= 0 {
		return mgrmNormalizedOpts{}, fmt.Errorf("gen mesh gramophone: horn-length must be finite and > 0, got %v", opts.HornLength)
	}
	if !mgrmIsFinite(opts.HornRadius) || opts.HornRadius <= 0 {
		return mgrmNormalizedOpts{}, fmt.Errorf("gen mesh gramophone: horn-radius must be finite and > 0, got %v", opts.HornRadius)
	}
	if opts.HornFlutes < mgrmMinFlutes || opts.HornFlutes > mgrmMaxFlutes {
		return mgrmNormalizedOpts{}, fmt.Errorf("gen mesh gramophone: horn-flutes must be in [%d, %d], got %d", mgrmMinFlutes, mgrmMaxFlutes, opts.HornFlutes)
	}
	if !mgrmIsFinite(opts.CrankAngle) {
		return mgrmNormalizedOpts{}, fmt.Errorf("gen mesh gramophone: crank-angle must be finite, got %v", opts.CrankAngle)
	}
	if opts.Segments < mgrmMinSegments || opts.Segments > mgrmMaxSegments {
		return mgrmNormalizedOpts{}, fmt.Errorf("gen mesh gramophone: segments must be in [%d, %d], got %d", mgrmMinSegments, mgrmMaxSegments, opts.Segments)
	}

	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = mgrmDefaultWoodColor
	}
	woodColor, err := mgrmParseHexRGBLinear(woodHex)
	if err != nil {
		return mgrmNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}

	brassHex := strings.TrimSpace(opts.BrassColor)
	if brassHex == "" {
		brassHex = mgrmDefaultBrassColor
	}
	brassColor, err := mgrmParseHexRGBLinear(brassHex)
	if err != nil {
		return mgrmNormalizedOpts{}, diag.Usagef("-brass-color: %v", err)
	}

	vinylHex := strings.TrimSpace(opts.VinylColor)
	if vinylHex == "" {
		vinylHex = mgrmDefaultVinylColor
	}
	vinylColor, err := mgrmParseHexRGBLinear(vinylHex)
	if err != nil {
		return mgrmNormalizedOpts{}, diag.Usagef("-vinyl-color: %v", err)
	}

	feltHex := strings.TrimSpace(opts.FeltColor)
	if feltHex == "" {
		feltHex = mgrmDefaultFeltColor
	}
	feltColor, err := mgrmParseHexRGBLinear(feltHex)
	if err != nil {
		return mgrmNormalizedOpts{}, diag.Usagef("-felt-color: %v", err)
	}

	labelHex := strings.TrimSpace(opts.LabelColor)
	if labelHex == "" {
		labelHex = mgrmDefaultLabelColor
	}
	labelColor, err := mgrmParseHexRGBLinear(labelHex)
	if err != nil {
		return mgrmNormalizedOpts{}, diag.Usagef("-label-color: %v", err)
	}

	return mgrmNormalizedOpts{
		preset:     preset,
		baseWidth:  opts.BaseWidth,
		baseHeight: opts.BaseHeight,
		hornLength: opts.HornLength,
		hornRadius: opts.HornRadius,
		hornFlutes: opts.HornFlutes,
		crankAngle: opts.CrankAngle,
		segments:   opts.Segments,
		seed:       opts.Seed,
		woodColor:  woodColor,
		brassColor: brassColor,
		vinylColor: vinylColor,
		feltColor:  feltColor,
		labelColor: labelColor,
	}, nil
}

type mgrmBuilders struct {
	wood     *mgrmSubmesh
	brass    *mgrmSubmesh
	vinyl    *mgrmSubmesh
	felt     *mgrmSubmesh
	label    *mgrmSubmesh
	emissive *mgrmSubmesh
}

// BuildMeshGramophone constructs a deterministic procedural antique gramophone or phonograph prop.
func BuildMeshGramophone(opts MeshGramophoneOptions) (*scenemodel.Built, MeshGramophoneReport, error) {
	cfg, err := mgrmNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGramophoneReport{}, err
	}

	b := &mgrmBuilders{
		wood:     &mgrmSubmesh{},
		brass:    &mgrmSubmesh{},
		vinyl:    &mgrmSubmesh{},
		felt:     &mgrmSubmesh{},
		label:    &mgrmSubmesh{},
		emissive: &mgrmSubmesh{},
	}
	rng := mgrmNewRNG(cfg.seed)

	switch cfg.preset {
	case "victorian":
		mgrmBuildVictorian(cfg, rng, b)
	case "cylinder":
		mgrmBuildCylinder(cfg, rng, b)
	case "victrola":
		mgrmBuildVictrola(cfg, rng, b)
	case "portable":
		mgrmBuildPortable(cfg, rng, b)
	case "steampunk":
		mgrmBuildSteampunk(cfg, rng, b)
	}

	// Ground the entire assembly at Y = 0.
	allMeshes := []*mgrmSubmesh{b.wood, b.brass, b.vinyl, b.felt, b.label, b.emissive}
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range allMeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	woodRough := float32(0.34)
	woodMetal := float32(0.04)
	brassRough := float32(0.22)
	brassMetal := float32(0.88)
	vinylRough := float32(0.16)
	vinylMetal := float32(0.08)

	switch cfg.preset {
	case "portable":
		// Textured leatherette case and brushed chrome hardware.
		woodRough = 0.56
		woodMetal = 0.02
		brassRough = 0.18
		brassMetal = 0.92
	case "cylinder":
		// Satin wax cylinder and warm oiled oak.
		woodRough = 0.40
		vinylRough = 0.30
		vinylMetal = 0.04
	case "victrola":
		// French-polished parlor mahogany.
		woodRough = 0.26
		woodMetal = 0.05
	case "steampunk":
		// Dark oiled walnut and burnished copper-brass.
		woodRough = 0.30
		brassRough = 0.24
		brassMetal = 0.90
	}

	type matSpec struct {
		sub *mgrmSubmesh
		mat scenemodel.Material
	}
	specs := []matSpec{
		{
			sub: b.wood,
			mat: scenemodel.Material{
				Name: "gramophone_wood",
				BaseColor: math3d.Vec4{
					X: float32(cfg.woodColor[0]),
					Y: float32(cfg.woodColor[1]),
					Z: float32(cfg.woodColor[2]),
					W: 1.0,
				},
				Roughness: woodRough,
				Metallic:  woodMetal,
			},
		},
		{
			sub: b.brass,
			mat: scenemodel.Material{
				Name: "gramophone_brass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.brassColor[0]),
					Y: float32(cfg.brassColor[1]),
					Z: float32(cfg.brassColor[2]),
					W: 1.0,
				},
				Roughness: brassRough,
				Metallic:  brassMetal,
			},
		},
		{
			sub: b.vinyl,
			mat: scenemodel.Material{
				Name: "gramophone_vinyl",
				BaseColor: math3d.Vec4{
					X: float32(cfg.vinylColor[0]),
					Y: float32(cfg.vinylColor[1]),
					Z: float32(cfg.vinylColor[2]),
					W: 1.0,
				},
				Roughness: vinylRough,
				Metallic:  vinylMetal,
			},
		},
		{
			sub: b.felt,
			mat: scenemodel.Material{
				Name: "gramophone_felt",
				BaseColor: math3d.Vec4{
					X: float32(cfg.feltColor[0]),
					Y: float32(cfg.feltColor[1]),
					Z: float32(cfg.feltColor[2]),
					W: 1.0,
				},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: b.label,
			mat: scenemodel.Material{
				Name: "gramophone_label",
				BaseColor: math3d.Vec4{
					X: float32(cfg.labelColor[0]),
					Y: float32(cfg.labelColor[1]),
					Z: float32(cfg.labelColor[2]),
					W: 1.0,
				},
				Roughness: 0.68,
				Metallic:  0.0,
			},
		},
		{
			sub: b.emissive,
			mat: scenemodel.Material{
				Name: "gramophone_emissive",
				BaseColor: math3d.Vec4{
					X: 0.96,
					Y: 0.72,
					Z: 0.28,
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: 1.55,
					Y: 0.92,
					Z: 0.26,
				},
				Roughness: 0.18,
				Metallic:  0.06,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.sub.positions,
				Normals:   s.sub.normals,
				UVs:       s.sub.uvs,
				Indices:   authorwinding.FaceOutward(s.sub.positions, s.sub.normals, s.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gramophone")
	if err := root.AddChild(node); err != nil {
		return nil, MeshGramophoneReport{}, fmt.Errorf("gen mesh gramophone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gramophone": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gramophone",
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

	rep := MeshGramophoneReport{
		Preset:      cfg.preset,
		BaseWidth:   cfg.baseWidth,
		BaseHeight:  cfg.baseHeight,
		HornLength:  cfg.hornLength,
		HornRadius:  cfg.hornRadius,
		HornFlutes:  cfg.hornFlutes,
		CrankAngle:  cfg.crankAngle,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		HasEmissive: hasEmissive,
		Materials:   matNames,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mgrmCleanVec3(bMin),
		BoundsMax:   mgrmCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGramophoneGLB generates a procedural gramophone prop and writes it atomically to outPath.
func WriteMeshGramophoneGLB(outPath string, opts MeshGramophoneOptions) (MeshGramophoneReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGramophoneReport{}, errors.New("gen mesh gramophone: output path is required")
	}

	built, rep, err := BuildMeshGramophone(opts)
	if err != nil {
		return MeshGramophoneReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGramophoneReport{}, fmt.Errorf("gen mesh gramophone: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGramophoneReport{}, fmt.Errorf("gen mesh gramophone: mkdir: %w", err)
	}
	if err := mgrmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGramophoneReport{}, fmt.Errorf("gen mesh gramophone: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mgrmBuildVictorian builds a classic beveled oak/mahogany plinth box with corner
// pilasters, side brass wind-up crank, felt-topped rotating platter, 78-RPM vinyl
// record with crimson center label, articulated tonearm & reproducer needle box,
// curved brass bracket arm, and large fluted brass morning-glory acoustic horn.
func mgrmBuildVictorian(cfg mgrmNormalizedOpts, rng *mgrmRNG, b *mgrmBuilders) {
	w := cfg.baseWidth
	h := cfg.baseHeight
	d := w
	segs := cfg.segments

	// Stepped beveled wooden plinth with recessed side panels and corner pilasters.
	mgrmAddBeveledPlinth(b.wood, 0, 0, 0, w, h, d)
	mgrmAddCornerPilasters(b.wood, b.brass, 0, 0, 0, w, h, d, segs)

	// Front brass maker's escutcheon plaque and speed-control lever.
	b.brass.AddBox(0, h*0.52, d*0.5+0.003, w*0.24, h*0.16, 0.006)
	b.label.AddBox(0, h*0.52, d*0.5+0.007, w*0.18, h*0.10, 0.003)
	// Brake / speed dial on top-front right corner of plinth.
	b.brass.AddCylinderY(w*0.35, h, h+0.012, d*0.35, 0.014, 0.012, max(8, segs/2), false, true)
	b.brass.addCylinderAxis(
		[3]float64{w * 0.35, h + 0.010, d * 0.35},
		[3]float64{w * 0.42, h + 0.016, d * 0.32},
		0.004, 0.004, max(8, segs/3), true, true,
	)

	// Side wind-up brass crank on +X wall.
	crankRad := cfg.crankAngle * math.Pi / 180.0
	mgrmAddWindupCrank(b.brass, b.wood, w*0.5, h*0.52, 0.02*w, w*0.28, crankRad, segs)

	// Turntable platter, green felt mat, 78-RPM shellac vinyl record, crimson center label, spindle.
	platterR := w * 0.37
	mgrmAddTurntable(b, 0, h, 0, platterR, segs, rng)

	// Rear-left horn mounting bracket & articulated tonearm + reproducer.
	bracketBase := [3]float64{-w * 0.36, h, -d * 0.36}
	mgrmAddHornBracketAndTonearm(b, cfg, bracketBase, platterR, h, segs, false, rng)
}

// mgrmBuildCylinder builds an early Edison tabletop phonograph with stepped oak
// plinth, cast-iron/brass bedplate, horizontal brass mandrel holding a dark wax
// cylinder, geared belt wheel, carriage rod & reproducer, and straight conical brass horn.
func mgrmBuildCylinder(cfg mgrmNormalizedOpts, rng *mgrmRNG, b *mgrmBuilders) {
	w := cfg.baseWidth * 1.15
	h := cfg.baseHeight * 0.88
	d := cfg.baseWidth * 0.72
	segs := cfg.segments

	// Stepped oak tabletop box with mitered moldings.
	mgrmAddBeveledPlinth(b.wood, 0, 0, 0, w, h, d)
	// Front decorative brass nameplate & crimson Edison-style banner.
	b.brass.AddBox(0, h*0.50, d*0.5+0.003, w*0.34, h*0.22, 0.006)
	b.label.AddBox(0, h*0.50, d*0.5+0.007, w*0.26, h*0.13, 0.003)

	// Top recessed felt deck strip and cast bedplate.
	b.felt.AddBox(0, h+0.002, 0, w*0.86, 0.004, d*0.80)
	bedY := h + 0.012
	b.brass.AddBox(0, h+0.008, 0, w*0.82, 0.010, d*0.72)

	// Side wind-up crank on +X.
	crankRad := cfg.crankAngle * math.Pi / 180.0
	mgrmAddWindupCrank(b.brass, b.wood, w*0.5, h*0.52, 0, w*0.24, crankRad, segs)

	// Mandrel pillar standards on left and right of bedplate.
	axisY := bedY + h*0.42
	leftX := -w * 0.28
	rightX := w * 0.24
	pillarR := w * 0.032
	b.brass.AddCylinderY(leftX, bedY, axisY+pillarR*1.1, 0, pillarR*1.3, pillarR*0.95, max(10, segs/2), false, true)
	b.brass.AddCylinderY(rightX, bedY, axisY+pillarR*1.1, 0, pillarR*1.3, pillarR*0.95, max(10, segs/2), false, true)

	// Horizontal brass mandrel shaft spanning between standards.
	mandrelR := h * 0.22
	b.brass.addCylinderAxis(
		[3]float64{leftX - 0.02, axisY, 0},
		[3]float64{rightX + 0.02, axisY, 0},
		mandrelR*0.32, mandrelR*0.32, max(10, segs/2), true, true,
	)
	// Tapered brass mandrel core.
	cylStart := leftX + w*0.07
	cylEnd := rightX - w*0.07
	b.brass.addCylinderAxis(
		[3]float64{cylStart - 0.01, axisY, 0},
		[3]float64{cylEnd + 0.01, axisY, 0},
		mandrelR*0.82, mandrelR*0.76, segs, true, true,
	)

	// Dark grooved wax cylinder mounted on the mandrel.
	b.vinyl.addCylinderAxis(
		[3]float64{cylStart, axisY, 0},
		[3]float64{cylEnd, axisY, 0},
		mandrelR*1.04, mandrelR*0.98, segs, true, true,
	)
	// Subtle groove rings along wax cylinder.
	grooveCount := 5
	for i := 1; i <= grooveCount; i++ {
		t := float64(i) / float64(grooveCount+1)
		gx := cylStart + (cylEnd-cylStart)*t
		gr := mandrelR * (1.04 - 0.06*t)
		b.vinyl.addCylinderAxis(
			[3]float64{gx - 0.002, axisY, 0},
			[3]float64{gx + 0.002, axisY, 0},
			gr*1.02, gr*1.02, segs, false, false,
		)
	}

	// Geared belt drive wheel on right side of mandrel + lower drive pulley.
	gearX := rightX + w*0.045
	gearR := h * 0.34
	b.brass.addGear([3]float64{gearX, axisY, 0}, [3]float64{1, 0, 0}, gearR, 0.012, 16)
	b.brass.addCylinderAxis(
		[3]float64{gearX - 0.015, axisY, 0},
		[3]float64{gearX + 0.015, axisY, 0},
		gearR*0.35, gearR*0.35, max(10, segs/2), true, true,
	)
	// Lower meshing pinion gear.
	pinionY := bedY + h*0.14
	b.brass.addGear([3]float64{gearX, pinionY, d * 0.14}, [3]float64{1, 0, 0}, gearR*0.48, 0.012, 10)
	// Drive belt strap connecting pulley to bedplate.
	b.vinyl.AddOrientedBox(
		[3]float64{gearX - 0.012, axisY, -gearR * 0.35},
		[3]float64{gearX - 0.012, pinionY, d*0.14 - gearR*0.18},
		0.008, 0.004,
	)
	b.vinyl.AddOrientedBox(
		[3]float64{gearX - 0.012, axisY, gearR * 0.35},
		[3]float64{gearX - 0.012, pinionY, d*0.14 + gearR*0.18},
		0.008, 0.004,
	)

	// Horizontal carriage guide rod in front of the wax cylinder + reproducer carriage.
	rodZ := d * 0.28
	b.brass.addCylinderAxis(
		[3]float64{leftX, axisY - mandrelR*0.2, rodZ},
		[3]float64{rightX, axisY - mandrelR*0.2, rodZ},
		0.008, 0.008, max(8, segs/3), true, true,
	)
	carX := (cylStart+cylEnd)*0.5 + (rng.Float64()-0.5)*0.03*w
	reproY := axisY + mandrelR*1.12
	b.brass.AddBox(carX, axisY-mandrelR*0.2, rodZ, 0.036, 0.024, 0.024)
	b.brass.AddOrientedBox(
		[3]float64{carX, axisY - mandrelR*0.1, rodZ},
		[3]float64{carX, reproY, 0},
		0.014, 0.010,
	)
	// Reducer / diaphragm puck resting over the wax cylinder.
	b.brass.AddCylinderY(carX, reproY-0.012, reproY+0.014, 0, 0.022, 0.022, max(12, segs/2), true, true)
	b.label.AddCylinderY(carX, reproY+0.014, reproY+0.016, 0, 0.015, 0.015, max(12, segs/2), false, true)

	// Crane support rod behind the cylinder holding the straight conical brass horn.
	craneX := carX - w*0.16
	craneZ := -d * 0.28
	craneTopY := reproY + cfg.hornLength*0.42
	b.brass.AddCylinderY(craneX, bedY, craneTopY, craneZ, 0.007, 0.006, max(8, segs/3), false, true)
	b.brass.AddSphere(craneX, craneTopY, craneZ, 0.010, max(8, segs/3))

	// Straight conical brass horn extending forward-and-up from the reproducer.
	hornOrigin := [3]float64{carX, reproY + 0.016, 0.0}
	hornDir := mgrmNormalizeVec3([3]float64{0.08, 0.36, 0.93})
	// Conical horn uses gentle or zero fluting unless user explicitly requested flutes.
	flutes := cfg.hornFlutes
	if flutes > 12 {
		flutes = 12
	}
	b.brass.addFlutedHorn(hornOrigin, hornDir, cfg.hornLength, cfg.hornRadius*0.72, 0.013, flutes, 0.035, segs, false)
	// Support chain/rod from crane top to horn midpoint.
	hornMid := [3]float64{
		hornOrigin[0] + hornDir[0]*cfg.hornLength*0.48,
		hornOrigin[1] + hornDir[1]*cfg.hornLength*0.48,
		hornOrigin[2] + hornDir[2]*cfg.hornLength*0.48,
	}
	b.brass.addCylinderAxis([3]float64{craneX, craneTopY, craneZ}, hornMid, 0.0035, 0.0035, max(8, segs/3), true, true)
}

// mgrmBuildVictrola builds a tall 1920s floor-standing mahogany parlor phonograph
// cabinet on turned cabriole legs with louvered speaker doors, hinged open lid,
// internal turntable with felt mat, vinyl record + crimson label, tonearm, and side crank.
func mgrmBuildVictrola(cfg mgrmNormalizedOpts, rng *mgrmRNG, b *mgrmBuilders) {
	w := cfg.baseWidth * 1.28
	d := cfg.baseWidth * 1.24
	// Floor-standing parlor cabinet height scales with baseHeight.
	totalCabH := math.Max(cfg.baseHeight*5.2, 0.82)
	legH := totalCabH * 0.24
	bodyH := totalCabH - legH
	segs := cfg.segments

	// Four turned cabriole-style parlor legs with brass caster ferrules.
	legInsetX := w * 0.41
	legInsetZ := d * 0.41
	legProfile := [][2]float64{
		{w * 0.030, 0.0},
		{w * 0.036, legH * 0.14},
		{w * 0.028, legH * 0.30},
		{w * 0.044, legH * 0.56},
		{w * 0.056, legH * 0.80},
		{w * 0.062, legH},
	}
	corners := [4][2]float64{
		{-legInsetX, -legInsetZ},
		{legInsetX, -legInsetZ},
		{-legInsetX, legInsetZ},
		{legInsetX, legInsetZ},
	}
	for _, c := range corners {
		b.wood.AddLathe(c[0], c[1], legProfile, max(10, segs/2))
		// Brass caster foot ferrule.
		b.brass.AddCylinderY(c[0], 0, legH*0.12, c[1], w*0.033, w*0.037, max(10, segs/2), true, true)
	}
	// Lower record-storage stretcher shelf connecting the four legs.
	b.wood.AddBox(0, legH*0.42, 0, w*0.86, 0.022, d*0.84)

	// Main mahogany cabinet carcass (four walls + bottom floor + motor board).
	wallT := w * 0.055
	cabY0 := legH
	cabTopY := legH + bodyH
	// Lower molded skirt and upper cornice.
	b.wood.AddBox(0, cabY0+0.022, 0, w*1.04, 0.044, d*1.04)
	b.wood.AddBox(0, cabTopY-0.020, 0, w*1.05, 0.040, d*1.05)
	// Side and back panels.
	b.wood.AddBox(-w*0.5+wallT*0.5, cabY0+bodyH*0.5, 0, wallT, bodyH, d)
	b.wood.AddBox(w*0.5-wallT*0.5, cabY0+bodyH*0.5, 0, wallT, bodyH, d)
	b.wood.AddBox(0, cabY0+bodyH*0.5, -d*0.5+wallT*0.5, w, bodyH, wallT)
	// Bottom floor and horizontal divider shelf between record storage and horn chamber.
	b.wood.AddBox(0, cabY0+wallT*0.5, 0, w-wallT, wallT, d-wallT)
	midShelfY := cabY0 + bodyH*0.44
	b.wood.AddBox(0, midShelfY, 0, w-wallT, 0.022, d-wallT)
	// Motor board deck recessed slightly below the top rim.
	deckY := cabTopY - 0.065
	b.wood.AddBox(0, deckY, 0, w-wallT*1.6, 0.020, d-wallT*1.6)

	// Decorative corner pilasters on front of cabinet.
	pilW := w * 0.06
	b.wood.AddBox(-w*0.47, cabY0+bodyH*0.5, d*0.49, pilW, bodyH*0.92, pilW)
	b.wood.AddBox(w*0.47, cabY0+bodyH*0.5, d*0.49, pilW, bodyH*0.92, pilW)

	// Lower record-storage double doors (closed) with brass knobs.
	lowDoorH := (midShelfY - cabY0) * 0.86
	lowDoorY := cabY0 + (midShelfY-cabY0)*0.52
	doorW := w * 0.41
	b.wood.AddBox(-doorW*0.52, lowDoorY, d*0.48, doorW, lowDoorH, 0.020)
	b.wood.AddBox(doorW*0.52, lowDoorY, d*0.48, doorW, lowDoorH, 0.020)
	b.brass.AddSphere(-w*0.05, lowDoorY, d*0.505, 0.012, max(8, segs/3))
	b.brass.AddSphere(w*0.05, lowDoorY, d*0.505, 0.012, max(8, segs/3))

	// Upper acoustic speaker chamber with dark fabric backing and angled mahogany louvers.
	spkrY0 := midShelfY + 0.025
	spkrY1 := deckY - 0.035
	spkrH := spkrY1 - spkrY0
	spkrY := (spkrY0 + spkrY1) * 0.5
	b.felt.AddBox(0, spkrY, d*0.42, w*0.80, spkrH*0.92, 0.010)
	louverCount := 6
	for i := 0; i < louverCount; i++ {
		t := (float64(i) + 0.5) / float64(louverCount)
		ly := spkrY0 + spkrH*t
		b.wood.AddOrientedBox(
			[3]float64{-w * 0.39, ly + 0.008, d * 0.45},
			[3]float64{w * 0.39, ly + 0.008, d * 0.45},
			0.028, 0.009,
		)
	}
	// Slightly ajar left and right upper speaker doors flanking the louvers.
	openAngle := 0.58 + (rng.Float64()-0.5)*0.12
	b.wood.AddBoxRotY(-w*0.46-math.Sin(openAngle)*doorW*0.42, spkrY, d*0.48+math.Cos(openAngle)*doorW*0.42, doorW*0.82, spkrH*0.94, 0.018, -openAngle)
	b.wood.AddBoxRotY(w*0.46+math.Sin(openAngle)*doorW*0.42, spkrY, d*0.48+math.Cos(openAngle)*doorW*0.42, doorW*0.82, spkrH*0.94, 0.018, openAngle)

	// Hinged domed lid propped open at ~62 degrees at the rear edge.
	lidAngle := 1.08 // ~62 degrees from closed horizontal
	lidLen := d * 1.02
	hingeY := cabTopY
	hingeZ := -d * 0.50
	lidTipY := hingeY + math.Sin(lidAngle)*lidLen
	lidTipZ := hingeZ + math.Cos(lidAngle)*lidLen
	b.wood.AddOrientedBox(
		[3]float64{0, hingeY, hingeZ},
		[3]float64{0, lidTipY, lidTipZ},
		w*1.02, 0.042,
	)
	// Brass lid hinges and curved brass lid support stay.
	b.brass.addCylinderAxis([3]float64{-w * 0.35, hingeY, hingeZ}, [3]float64{-w * 0.25, hingeY, hingeZ}, 0.008, 0.008, max(8, segs/3), true, true)
	b.brass.addCylinderAxis([3]float64{w * 0.25, hingeY, hingeZ}, [3]float64{w * 0.35, hingeY, hingeZ}, 0.008, 0.008, max(8, segs/3), true, true)
	b.brass.addCylinderAxis(
		[3]float64{-w * 0.42, deckY + 0.02, -d * 0.08},
		[3]float64{-w * 0.42, hingeY + math.Sin(lidAngle)*lidLen*0.58, hingeZ + math.Cos(lidAngle)*lidLen*0.58},
		0.005, 0.005, max(8, segs/3), true, true,
	)
	// Victrola gold-and-crimson crest inside the open lid.
	b.label.AddOrientedBox(
		[3]float64{0, hingeY + math.Sin(lidAngle)*lidLen*0.42, hingeZ + math.Cos(lidAngle)*lidLen*0.42 + 0.024},
		[3]float64{0, hingeY + math.Sin(lidAngle)*lidLen*0.58, hingeZ + math.Cos(lidAngle)*lidLen*0.58 + 0.024},
		w*0.24, 0.004,
	)

	// Side wind-up brass crank on +X upper side.
	crankRad := cfg.crankAngle * math.Pi / 180.0
	mgrmAddWindupCrank(b.brass, b.wood, w*0.5, deckY-0.06, 0, w*0.24, crankRad, segs)

	// Recessed turntable platter, felt mat, 78-RPM vinyl record, crimson label, and internal tonearm.
	platterR := w * 0.33
	mgrmAddTurntable(b, -w*0.03, deckY+0.010, 0.01*d, platterR, segs, rng)
	mgrmAddTonearmOnly(b, [3]float64{w * 0.32, deckY + 0.010, -d * 0.30}, [3]float64{-w * 0.03, deckY + 0.010, 0.01 * d}, platterR, segs)
}

// mgrmBuildPortable builds a compact 1930s leatherette-wrapped suitcase picnic
// wind-up gramophone with open lid, carry handle, chrome clasps, corner bumpers,
// felt platter, 78-RPM vinyl record with label, tonearm, and side crank.
func mgrmBuildPortable(cfg mgrmNormalizedOpts, rng *mgrmRNG, b *mgrmBuilders) {
	w := cfg.baseWidth * 1.18
	h := cfg.baseHeight * 0.72
	d := cfg.baseWidth * 0.94
	segs := cfg.segments

	// Compact leatherette-wrapped suitcase lower body.
	b.wood.AddBox(0, h*0.5, 0, w, h, d)
	// Chrome/brass corner bumpers on all four bottom and top corners.
	bump := math.Min(w, h) * 0.16
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.brass.AddBox(sx*(w*0.5-bump*0.35), bump*0.45, sz*(d*0.5-bump*0.35), bump, bump*0.9, bump)
			b.brass.AddBox(sx*(w*0.5-bump*0.35), h-bump*0.35, sz*(d*0.5-bump*0.35), bump, bump*0.7, bump)
		}
	}

	// Front leatherette/brass carry handle and twin suitcase toggle clasps.
	handleW := w * 0.34
	handleZ := d*0.5 + 0.032
	b.brass.AddBox(-handleW*0.5, h*0.5, d*0.5+0.008, 0.018, 0.022, 0.016)
	b.brass.AddBox(handleW*0.5, h*0.5, d*0.5+0.008, 0.018, 0.022, 0.016)
	handlePts := [][3]float64{
		{-handleW * 0.5, h * 0.5, d*0.5 + 0.010},
		{-handleW * 0.42, h * 0.5, handleZ},
		{handleW * 0.42, h * 0.5, handleZ},
		{handleW * 0.5, h * 0.5, d*0.5 + 0.010},
	}
	handleR := []float64{0.009, 0.011, 0.011, 0.009}
	b.wood.AddTubePath(handlePts, handleR, max(8, segs/3), true, true)
	// Twin chrome latches flanking the handle.
	for _, sx := range []float64{-1, 1} {
		b.brass.AddBox(sx*w*0.32, h*0.78, d*0.5+0.006, 0.028, 0.036, 0.012)
	}

	// Open hinged suitcase lid tilted ~85 degrees at rear edge with internal acoustic baffle.
	lidAngle := 1.44 + (rng.Float64()-0.5)*0.08
	lidH := d
	lidThick := h * 0.42
	hingeY := h
	hingeZ := -d * 0.5
	lidTipY := hingeY + math.Sin(lidAngle)*lidH
	lidTipZ := hingeZ + math.Cos(lidAngle)*lidH
	b.wood.AddOrientedBox(
		[3]float64{0, hingeY, hingeZ},
		[3]float64{0, lidTipY, lidTipZ},
		w, lidThick,
	)
	// Internal record-holder pocket / acoustic reflector disc mounted inside the lid.
	midLidY := hingeY + math.Sin(lidAngle)*lidH*0.52
	midLidZ := hingeZ + math.Cos(lidAngle)*lidH*0.52 + lidThick*0.52
	b.felt.AddOrientedBox(
		[3]float64{0, midLidY - lidH*0.26, midLidZ},
		[3]float64{0, midLidY + lidH*0.26, midLidZ},
		w*0.78, 0.006,
	)
	b.brass.addCylinderAxis(
		[3]float64{0, midLidY, midLidZ},
		[3]float64{0, midLidY, midLidZ + 0.014},
		w*0.09, w*0.07, max(12, segs/2), false, true,
	)
	// Brass lid hinges and stay arm.
	b.brass.addCylinderAxis([3]float64{-w * 0.34, hingeY, hingeZ}, [3]float64{-w * 0.24, hingeY, hingeZ}, 0.007, 0.007, max(8, segs/3), true, true)
	b.brass.addCylinderAxis([3]float64{w * 0.24, hingeY, hingeZ}, [3]float64{w * 0.34, hingeY, hingeZ}, 0.007, 0.007, max(8, segs/3), true, true)
	b.brass.addCylinderAxis(
		[3]float64{-w * 0.44, h, -d * 0.06},
		[3]float64{-w * 0.44, hingeY + math.Sin(lidAngle)*lidH*0.48, hingeZ + math.Cos(lidAngle)*lidH*0.48},
		0.004, 0.004, max(8, segs/3), true, true,
	)

	// Side wind-up crank on +X wall.
	crankRad := cfg.crankAngle * math.Pi / 180.0
	mgrmAddWindupCrank(b.brass, b.wood, w*0.5, h*0.52, 0, w*0.22, crankRad, segs)

	// Recessed metallic motor board + turntable platter + felt + vinyl + label + tonearm.
	b.brass.AddBox(0, h+0.003, 0, w*0.90, 0.006, d*0.86)
	platterR := math.Min(w, d) * 0.34
	mgrmAddTurntable(b, -w*0.08, h+0.006, 0.02*d, platterR, segs, rng)
	mgrmAddTonearmOnly(b, [3]float64{w * 0.34, h + 0.006, -d * 0.28}, [3]float64{-w * 0.08, h + 0.006, 0.02 * d}, platterR, segs)
}

// mgrmBuildSteampunk builds an ornate dark-walnut and copper-brass gramophone
// with glowing vacuum-tube amp bulbs, exposed meshing clockwork gears, riveted
// corner columns, turntable, and a double-flared brass acoustic horn with arcane glow rings.
func mgrmBuildSteampunk(cfg mgrmNormalizedOpts, rng *mgrmRNG, b *mgrmBuilders) {
	w := cfg.baseWidth * 1.12
	h := cfg.baseHeight * 1.12
	d := w
	segs := cfg.segments

	// Tiered dark-walnut plinth with brass corner columns and rivet bands.
	mgrmAddBeveledPlinth(b.wood, 0, 0, 0, w, h, d)
	mgrmAddCornerPilasters(b.wood, b.brass, 0, 0, 0, w, h, d, segs)
	// Brass perimeter reinforcement straps around plinth waist.
	b.brass.AddBox(0, h*0.24, 0, w*1.03, h*0.06, d*1.03)
	b.brass.AddBox(0, h*0.78, 0, w*1.03, h*0.06, d*1.03)

	// Exposed meshing clockwork gears mounted on front (+Z) and left (-X) plinth faces.
	frontZ := d*0.5 + 0.012
	b.brass.addGear([3]float64{-w * 0.14, h * 0.50, frontZ}, [3]float64{0, 0, 1}, h*0.24, 0.012, 14)
	b.brass.addGear([3]float64{w * 0.14, h * 0.44, frontZ}, [3]float64{0, 0, 1}, h*0.18, 0.012, 10)
	b.brass.addGear([3]float64{w * 0.02, h * 0.68, frontZ}, [3]float64{0, 0, 1}, h*0.12, 0.010, 8)
	// Left side clockwork train.
	leftX := -w*0.5 - 0.012
	b.brass.addGear([3]float64{leftX, h * 0.52, -d * 0.12}, [3]float64{-1, 0, 0}, h*0.22, 0.012, 12)
	b.brass.addGear([3]float64{leftX, h * 0.44, d * 0.14}, [3]float64{-1, 0, 0}, h*0.16, 0.012, 10)

	// Glowing vacuum-tube amplifier bulbs along the front-right and rear-right corners.
	tubePositions := [3][2]float64{
		{w * 0.36, d * 0.36},
		{w * 0.38, d * 0.16},
		{-w * 0.36, d * 0.36},
	}
	tubeH := h * 0.46
	tubeR := w * 0.048
	for _, tp := range tubePositions {
		// Brass socket collar.
		b.brass.AddCylinderY(tp[0], h, h+tubeH*0.24, tp[1], tubeR*1.25, tubeR*1.12, max(10, segs/2), false, true)
		// Glowing vacuum tube bulb + dome.
		b.emissive.AddCylinderY(tp[0], h+tubeH*0.24, h+tubeH*0.80, tp[1], tubeR*0.92, tubeR*0.92, max(10, segs/2), false, false)
		b.emissive.AddSphere(tp[0], h+tubeH*0.80, tp[1], tubeR*0.92, max(10, segs/2))
		// Brass top anode cap.
		b.brass.AddCylinderY(tp[0], h+tubeH*0.80+tubeR*0.75, h+tubeH*0.80+tubeR*1.05, tp[1], tubeR*0.38, tubeR*0.26, max(8, segs/3), false, true)
	}

	// Side brass wind-up crank on +X wall.
	crankRad := cfg.crankAngle * math.Pi / 180.0
	mgrmAddWindupCrank(b.brass, b.wood, w*0.5, h*0.52, 0, w*0.28, crankRad, segs)

	// Turntable platter, felt mat, vinyl record, crimson label.
	platterR := w * 0.34
	mgrmAddTurntable(b, 0, h, 0, platterR, segs, rng)

	// Rear-left horn bracket, articulated tonearm, and double-flared steampunk brass horn.
	bracketBase := [3]float64{-w * 0.36, h, -d * 0.36}
	mgrmAddHornBracketAndTonearm(b, cfg, bracketBase, platterR, h, segs, true, rng)
}

// -----------------------------------------------------------------------------
// Shared sub-assembly helpers
// -----------------------------------------------------------------------------

func mgrmAddBeveledPlinth(wood *mgrmSubmesh, cx, y0, cz, w, h, d float64) {
	// Bottom molded foot skirt (wider).
	skirtH := h * 0.16
	wood.AddBox(cx, y0+skirtH*0.5, cz, w*1.08, skirtH, d*1.08)
	// Lower bevel step.
	stepH := h * 0.08
	wood.AddBox(cx, y0+skirtH+stepH*0.5, cz, w*1.03, stepH, d*1.03)
	// Main plinth body.
	bodyH := h * 0.56
	bodyY := y0 + skirtH + stepH + bodyH*0.5
	wood.AddBox(cx, bodyY, cz, w*0.94, bodyH, d*0.94)
	// Upper bevel collar.
	wood.AddBox(cx, y0+skirtH+stepH+bodyH+stepH*0.5, cz, w*1.02, stepH, d*1.02)
	// Top overhanging cornice deck.
	topH := h - skirtH - 2*stepH - bodyH
	wood.AddBox(cx, y0+h-topH*0.5, cz, w*1.06, topH, d*1.06)
}

func mgrmAddCornerPilasters(wood, brass *mgrmSubmesh, cx, y0, cz, w, h, d float64, segs int) {
	px := w * 0.47
	pz := d * 0.47
	pilR := math.Min(w, d) * 0.055
	pilY0 := y0 + h*0.18
	pilY1 := y0 + h*0.84
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			x := cx + sx*px
			z := cz + sz*pz
			wood.AddCylinderY(x, pilY0, pilY1, z, pilR, pilR, max(8, segs/3), true, true)
			brass.AddCylinderY(x, pilY0, pilY0+h*0.06, z, pilR*1.22, pilR*1.12, max(8, segs/3), true, true)
			brass.AddCylinderY(x, pilY1-h*0.06, pilY1, z, pilR*1.12, pilR*1.22, max(8, segs/3), true, true)
		}
	}
}

func mgrmAddWindupCrank(brass, wood *mgrmSubmesh, wallX, wallY, wallZ, armLen, angleRad float64, segs int) {
	// Brass escutcheon collar on cabinet wall.
	brass.addCylinderAxis(
		[3]float64{wallX - 0.004, wallY, wallZ},
		[3]float64{wallX + 0.012, wallY, wallZ},
		0.016, 0.013, max(10, segs/2), false, true,
	)
	// Horizontal shaft protruding along +X.
	shaftEndX := wallX + armLen*0.42
	brass.addCylinderAxis(
		[3]float64{wallX, wallY, wallZ},
		[3]float64{shaftEndX, wallY, wallZ},
		0.006, 0.006, max(8, segs/3), false, true,
	)
	// Crank elbow offset in YZ plane according to crankAngle.
	elbowY := wallY + math.Sin(angleRad)*armLen
	elbowZ := wallZ + math.Cos(angleRad)*armLen
	brass.addCylinderAxis(
		[3]float64{shaftEndX, wallY, wallZ},
		[3]float64{shaftEndX, elbowY, elbowZ},
		0.006, 0.0055, max(8, segs/3), true, true,
	)
	// Turned wooden grip handle extending along +X from the elbow.
	gripLen := armLen * 0.46
	brass.addCylinderAxis(
		[3]float64{shaftEndX, elbowY, elbowZ},
		[3]float64{shaftEndX + gripLen*0.22, elbowY, elbowZ},
		0.0055, 0.0055, max(8, segs/3), true, true,
	)
	wood.addCylinderAxis(
		[3]float64{shaftEndX + gripLen*0.20, elbowY, elbowZ},
		[3]float64{shaftEndX + gripLen, elbowY, elbowZ},
		0.009, 0.012, max(10, segs/2), true, true,
	)
	brass.AddSphere(shaftEndX+gripLen+0.004, elbowY, elbowZ, 0.008, max(8, segs/3))
}

func mgrmAddTurntable(b *mgrmBuilders, cx, baseY, cz, platterR float64, segs int, rng *mgrmRNG) {
	// Brass turntable pedestal neck and beveled rim platter.
	platterY0 := baseY + 0.014
	platterY1 := platterY0 + 0.016
	b.brass.AddCylinderY(cx, baseY, platterY0, cz, platterR*0.26, platterR*0.20, max(12, segs/2), false, false)
	b.brass.AddCylinderY(cx, platterY0, platterY1, cz, platterR*1.02, platterR, segs, true, true)

	// Green velvet/felt turntable mat slightly recessed inside the brass rim.
	feltY1 := platterY1 + 0.004
	b.felt.AddCylinderY(cx, platterY1, feltY1, cz, platterR*0.94, platterR*0.94, segs, false, true)

	// Glossy black 78-RPM shellac vinyl record resting on the felt.
	recR := platterR * (0.88 + (rng.Float64()-0.5)*0.03)
	recY1 := feltY1 + 0.005
	b.vinyl.AddCylinderY(cx, feltY1, recY1, cz, recR, recR, segs, true, true)
	// Subtle concentric groove ridge on the record surface.
	b.vinyl.AddCylinderY(cx, recY1, recY1+0.0012, cz, recR*0.96, recR*0.94, segs, false, true)

	// Crimson paper center label.
	labelR := recR * 0.34
	labelY1 := recY1 + 0.0022
	b.label.AddCylinderY(cx, recY1+0.001, labelY1, cz, labelR, labelR, max(12, segs/2), false, true)

	// Central brass turntable spindle pin.
	b.brass.AddCylinderY(cx, labelY1, labelY1+0.016, cz, 0.0045, 0.0032, max(8, segs/3), false, true)
}

func mgrmAddTonearmOnly(b *mgrmBuilders, pivot [3]float64, platterCenter [3]float64, platterR float64, segs int) {
	// Pivot pedestal on motor board.
	pedTop := pivot[1] + 0.048
	b.brass.AddCylinderY(pivot[0], pivot[1], pivot[1]+0.012, pivot[2], 0.022, 0.018, max(10, segs/2), false, true)
	b.brass.AddCylinderY(pivot[0], pivot[1]+0.012, pedTop, pivot[2], 0.011, 0.010, max(10, segs/2), false, true)

	// Target groove point on record.
	groovePt := [3]float64{
		platterCenter[0] + platterR*0.46,
		platterCenter[1] + 0.044,
		platterCenter[2] + platterR*0.26,
	}
	midPt := [3]float64{
		(pivot[0]+groovePt[0])*0.5 + 0.02,
		pedTop + 0.012,
		(pivot[2]+groovePt[2])*0.5 - 0.01,
	}
	pts := [][3]float64{
		{pivot[0], pedTop, pivot[2]},
		midPt,
		{groovePt[0], groovePt[1] + 0.016, groovePt[2]},
	}
	radii := []float64{0.010, 0.0085, 0.007}
	b.brass.AddTubePath(pts, radii, max(10, segs/2), true, true)

	// Round reproducer sound-box & needle stylus resting on the vinyl groove.
	b.brass.addCylinderAxis(
		[3]float64{groovePt[0] - 0.008, groovePt[1] + 0.016, groovePt[2] - 0.006},
		[3]float64{groovePt[0] + 0.008, groovePt[1] + 0.016, groovePt[2] + 0.006},
		0.020, 0.020, max(12, segs/2), true, true,
	)
	b.brass.addCylinderAxis(
		[3]float64{groovePt[0], groovePt[1] + 0.004, groovePt[2]},
		[3]float64{groovePt[0], platterCenter[1] + 0.036, groovePt[2]},
		0.0025, 0.0010, max(8, segs/3), true, true,
	)
}

func mgrmAddHornBracketAndTonearm(b *mgrmBuilders, cfg mgrmNormalizedOpts, base [3]float64, platterR, plinthH float64, segs int, steampunk bool, rng *mgrmRNG) {
	// Ornate curved brass support bracket bolted to rear-left corner of the plinth.
	b.brass.AddCylinderY(base[0], base[1], base[1]+0.016, base[2], 0.028, 0.022, max(12, segs/2), false, true)

	neckY := base[1] + math.Max(plinthH*0.72, 0.13)
	elbow := [3]float64{base[0] * 0.92, neckY, base[2] * 0.92}

	bracketPts := [][3]float64{
		{base[0], base[1] + 0.012, base[2]},
		{base[0] * 1.12, base[1] + (neckY-base[1])*0.45, base[2] * 1.12},
		{base[0] * 1.06, base[1] + (neckY-base[1])*0.82, base[2] * 1.06},
		elbow,
	}
	bracketR := []float64{0.014, 0.012, 0.011, 0.016}
	b.brass.AddTubePath(bracketPts, bracketR, max(10, segs/2), true, true)
	// Decorative spherical knuckle at the horn elbow.
	b.brass.AddSphere(elbow[0], elbow[1], elbow[2], 0.024, max(10, segs/2))

	// Articulated brass tonearm curving from elbow to record groove + reproducer box.
	groovePt := [3]float64{
		platterR * 0.42,
		base[1] + 0.044,
		platterR * 0.28,
	}
	armPts := [][3]float64{
		elbow,
		{elbow[0] * 0.35, neckY - 0.018, elbow[2] * 0.35},
		{groovePt[0] * 0.55, base[1] + 0.072, groovePt[2] * 0.45},
		{groovePt[0], groovePt[1] + 0.016, groovePt[2]},
	}
	armR := []float64{0.015, 0.012, 0.0095, 0.008}
	b.brass.AddTubePath(armPts, armR, max(10, segs/2), true, true)

	// Reproducer sound-box disc + needle.
	b.brass.addCylinderAxis(
		[3]float64{groovePt[0] - 0.009, groovePt[1] + 0.016, groovePt[2] - 0.006},
		[3]float64{groovePt[0] + 0.009, groovePt[1] + 0.016, groovePt[2] + 0.006},
		0.022, 0.022, max(12, segs/2), true, true,
	)
	b.label.addCylinderAxis(
		[3]float64{groovePt[0] + 0.009, groovePt[1] + 0.016, groovePt[2] + 0.006},
		[3]float64{groovePt[0] + 0.011, groovePt[1] + 0.016, groovePt[2] + 0.007},
		0.014, 0.014, max(10, segs/2), false, true,
	)
	b.brass.addCylinderAxis(
		[3]float64{groovePt[0], groovePt[1] + 0.004, groovePt[2]},
		[3]float64{groovePt[0], base[1] + 0.036, groovePt[2]},
		0.0028, 0.0010, max(8, segs/3), true, true,
	)

	// Fluted brass morning-glory (or steampunk double-flared) acoustic horn rising from elbow.
	yawJitter := (rng.Float64() - 0.5) * 0.06
	hornDir := mgrmNormalizeVec3([3]float64{0.34 + yawJitter, 0.62, 0.70})
	throatR := 0.016
	fluteAmp := 0.065
	if steampunk {
		fluteAmp = 0.075
	}
	b.brass.addFlutedHorn(elbow, hornDir, cfg.hornLength, cfg.hornRadius, throatR, cfg.hornFlutes, fluteAmp, segs, steampunk)

	// Steampunk glowing arcane resonator ring & crystal core at the horn collar.
	if steampunk {
		ringPos := [3]float64{
			elbow[0] + hornDir[0]*cfg.hornLength*0.34,
			elbow[1] + hornDir[1]*cfg.hornLength*0.34,
			elbow[2] + hornDir[2]*cfg.hornLength*0.34,
		}
		ringEnd := [3]float64{
			elbow[0] + hornDir[0]*cfg.hornLength*0.40,
			elbow[1] + hornDir[1]*cfg.hornLength*0.40,
			elbow[2] + hornDir[2]*cfg.hornLength*0.40,
		}
		b.emissive.addCylinderAxis(ringPos, ringEnd, cfg.hornRadius*0.34, cfg.hornRadius*0.40, segs, true, true)
		// Glowing arcane crystal suspended near horn throat.
		corePos := [3]float64{
			elbow[0] + hornDir[0]*cfg.hornLength*0.18,
			elbow[1] + hornDir[1]*cfg.hornLength*0.18,
			elbow[2] + hornDir[2]*cfg.hornLength*0.18,
		}
		b.emissive.AddSphere(corePos[0], corePos[1], corePos[2], 0.022, max(10, segs/2))
	}
}

// -----------------------------------------------------------------------------
// Low-level mesh builder primitives (mgrmSubmesh)
// -----------------------------------------------------------------------------

type mgrmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgrmSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgrmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgrmSubmesh) AddTri(i0, i1, i2 uint32) {
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mgrmSubmesh) AddQuad(i0, i1, i2, i3 uint32) {
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mgrmSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	m.AddBoxRotY(cx, cy, cz, sx, sy, sz, 0)
}

func (m *mgrmSubmesh) AddBoxRotY(cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	xform := func(x, y, z float64) (float64, float64, float64) {
		return cx + x*c + z*s, cy + y, cz - x*s + z*c
	}
	nform := func(x, y, z float64) (float64, float64, float64) {
		return x*c + z*s, y, -x*s + z*c
	}

	type face struct {
		n    [3]float64
		quad [4][3]float64
	}
	faces := [6]face{
		{n: [3]float64{0, 1, 0}, quad: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, -1, 0}, quad: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		{n: [3]float64{0, 0, 1}, quad: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float64{0, 0, -1}, quad: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{n: [3]float64{1, 0, 0}, quad: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: [3]float64{-1, 0, 0}, quad: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := nform(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for k := 0; k < 4; k++ {
			px, py, pz := xform(f.quad[k][0], f.quad[k][1], f.quad[k][2])
			idx[k] = m.AddVertex(px, py, pz, nx, ny, nz, uvs[k][0], uvs[k][1])
		}
		m.AddQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (m *mgrmSubmesh) AddOrientedBox(p0, p1 [3]float64, width, height float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	fwd := [3]float64{dx / length, dy / length, dz / length}
	right, up := mgrmOrthoBasis(fwd)
	hw, hh := width*0.5, height*0.5
	mid := [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5}
	hl := length * 0.5

	pt := func(u, v, w float64) [3]float64 {
		return [3]float64{
			mid[0] + right[0]*u + up[0]*v + fwd[0]*w,
			mid[1] + right[1]*u + up[1]*v + fwd[1]*w,
			mid[2] + right[2]*u + up[2]*v + fwd[2]*w,
		}
	}
	addFace := func(n [3]float64, c0, c1, c2, c3 [3]float64) {
		i0 := m.AddVertex(c0[0], c0[1], c0[2], n[0], n[1], n[2], 0, 0)
		i1 := m.AddVertex(c1[0], c1[1], c1[2], n[0], n[1], n[2], 1, 0)
		i2 := m.AddVertex(c2[0], c2[1], c2[2], n[0], n[1], n[2], 1, 1)
		i3 := m.AddVertex(c3[0], c3[1], c3[2], n[0], n[1], n[2], 0, 1)
		m.AddQuad(i0, i1, i2, i3)
	}
	// Right (+right), Left (-right), Top (+up), Bottom (-up), Front (+fwd), Back (-fwd).
	addFace(right, pt(hw, -hh, hl), pt(hw, -hh, -hl), pt(hw, hh, -hl), pt(hw, hh, hl))
	addFace([3]float64{-right[0], -right[1], -right[2]}, pt(-hw, -hh, -hl), pt(-hw, -hh, hl), pt(-hw, hh, hl), pt(-hw, hh, -hl))
	addFace(up, pt(-hw, hh, hl), pt(hw, hh, hl), pt(hw, hh, -hl), pt(-hw, hh, -hl))
	addFace([3]float64{-up[0], -up[1], -up[2]}, pt(-hw, -hh, -hl), pt(hw, -hh, -hl), pt(hw, -hh, hl), pt(-hw, -hh, hl))
	addFace(fwd, pt(-hw, -hh, hl), pt(hw, -hh, hl), pt(hw, hh, hl), pt(-hw, hh, hl))
	addFace([3]float64{-fwd[0], -fwd[1], -fwd[2]}, pt(hw, -hh, -hl), pt(-hw, -hh, -hl), pt(-hw, hh, -hl), pt(hw, hh, -hl))
}

func (m *mgrmSubmesh) AddCylinderY(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	m.addCylinderAxis([3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, rBot, rTop, segs, capBot, capTop)
}

func (m *mgrmSubmesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	fwd := [3]float64{dx / length, dy / length, dz / length}
	right, up := mgrmOrthoBasis(fwd)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radX := right[0]*ct + up[0]*st
		radY := right[1]*ct + up[1]*st
		radZ := right[2]*ct + up[2]*st
		nx := radX + fwd[0]*slope
		ny := radY + fwd[1]*slope
		nz := radZ + fwd[2]*slope

		ring0[i] = m.AddVertex(p0[0]+radX*r0, p0[1]+radY*r0, p0[2]+radZ*r0, nx, ny, nz, u, 0)
		ring1[i] = m.AddVertex(p1[0]+radX*r1, p1[1]+radY*r1, p1[2]+radZ*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.AddQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		cIdx := m.AddVertex(p0[0], p0[1], p0[2], -fwd[0], -fwd[1], -fwd[2], 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			radX := right[0]*ct + up[0]*st
			radY := right[1]*ct + up[1]*st
			radZ := right[2]*ct + up[2]*st
			capRing[i] = m.AddVertex(p0[0]+radX*r0, p0[1]+radY*r0, p0[2]+radZ*r0, -fwd[0], -fwd[1], -fwd[2], 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := m.AddVertex(p1[0], p1[1], p1[2], fwd[0], fwd[1], fwd[2], 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			radX := right[0]*ct + up[0]*st
			radY := right[1]*ct + up[1]*st
			radZ := right[2]*ct + up[2]*st
			capRing[i] = m.AddVertex(p1[0]+radX*r1, p1[1]+radY*r1, p1[2]+radZ*r1, fwd[0], fwd[1], fwd[2], 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func (m *mgrmSubmesh) AddLathe(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rows := len(profile)
	rings := make([][]uint32, rows)
	for r := 0; r < rows; r++ {
		rad := profile[r][0]
		y := profile[r][1]
		var dr, dy float64
		if r == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if r == rows-1 {
			dr = profile[r][0] - profile[r-1][0]
			dy = profile[r][1] - profile[r-1][1]
		} else {
			dr = profile[r+1][0] - profile[r-1][0]
			dy = profile[r+1][1] - profile[r-1][1]
		}
		v := float64(r) / float64(rows-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := dy * ct
			ny := -dr
			nz := dy * st
			ring[i] = m.AddVertex(cx+ct*rad, y, cz+st*rad, nx, ny, nz, u, v)
		}
		rings[r] = ring
	}
	for r := 0; r < rows-1; r++ {
		for i := 0; i < segs; i++ {
			// Outward winding around +Y axis: (bot0, top0, top1, bot1).
			m.AddQuad(rings[r][i], rings[r+1][i], rings[r+1][i+1], rings[r][i+1])
		}
	}
}

func (m *mgrmSubmesh) AddTubePath(pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}
	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var d [3]float64
		if i == 0 {
			d = mgrmSub3(pts[1], pts[0])
		} else if i == n-1 {
			d = mgrmSub3(pts[n-1], pts[n-2])
		} else {
			d = mgrmSub3(pts[i+1], pts[i-1])
		}
		tangents[i] = mgrmNormalizeVec3(d)
	}

	rights := make([][3]float64, n)
	ups := make([][3]float64, n)
	rights[0], ups[0] = mgrmOrthoBasis(tangents[0])
	for i := 1; i < n; i++ {
		// Parallel transport previous right vector onto new tangent plane.
		dot := mgrmDot3(rights[i-1], tangents[i])
		proj := [3]float64{
			rights[i-1][0] - tangents[i][0]*dot,
			rights[i-1][1] - tangents[i][1]*dot,
			rights[i-1][2] - tangents[i][2]*dot,
		}
		if mgrmLen3(proj) < 1e-6 {
			rights[i], ups[i] = mgrmOrthoBasis(tangents[i])
		} else {
			rights[i] = mgrmNormalizeVec3(proj)
			ups[i] = mgrmNormalizeVec3(mgrmCross3(tangents[i], rights[i]))
		}
	}

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		v := float64(i) / float64(n-1)
		r := radii[i]
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := rights[i][0]*ct + ups[i][0]*st
			ny := rights[i][1]*ct + ups[i][1]*st
			nz := rights[i][2]*ct + ups[i][2]*st
			ring[j] = m.AddVertex(pts[i][0]+nx*r, pts[i][1]+ny*r, pts[i][2]+nz*r, nx, ny, nz, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			m.AddQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}
	if capStart && radii[0] > 1e-7 {
		f := tangents[0]
		cIdx := m.AddVertex(pts[0][0], pts[0][1], pts[0][2], -f[0], -f[1], -f[2], 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.AddTri(cIdx, rings[0][j+1], rings[0][j])
		}
	}
	if capEnd && radii[n-1] > 1e-7 {
		f := tangents[n-1]
		cIdx := m.AddVertex(pts[n-1][0], pts[n-1][1], pts[n-1][2], f[0], f[1], f[2], 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.AddTri(cIdx, rings[n-1][j], rings[n-1][j+1])
		}
	}
}

// addFlutedHorn builds a double-walled acoustic gramophone horn (exterior shell,
// interior bell cavity, and rolled brass mouth lip) with exponential morning-glory
// flare and optional fluted petals or steampunk double-flare bulge.
func (m *mgrmSubmesh) addFlutedHorn(origin, dir [3]float64, length, mouthRadius, throatRadius float64, flutes int, fluteAmp float64, segs int, doubleFlare bool) {
	fwd := mgrmNormalizeVec3(dir)
	right, up := mgrmOrthoBasis(fwd)

	// Ensure angular resolution captures the flutes cleanly.
	angSegs := segs
	if flutes > 0 && angSegs < flutes*3 {
		angSegs = flutes * 3
		if angSegs > 72 {
			angSegs = 72
		}
	}
	steps := 18
	wallT := math.Max(mouthRadius*0.022, 0.003)

	evalRadius := func(t, theta float64) float64 {
		// Exponential horn flare curve from throatRadius to mouthRadius.
		base := throatRadius + (mouthRadius-throatRadius)*math.Pow(t, 2.35)
		if doubleFlare {
			// Steampunk double-flared resonance bulge around mid-horn.
			bulge := math.Exp(-math.Pow((t-0.46)/0.14, 2)) * mouthRadius * 0.16
			base += bulge
		}
		if flutes > 0 && fluteAmp > 0 {
			// Flutes emerge progressively toward the bell mouth.
			petal := math.Pow(t, 1.35) * fluteAmp * math.Cos(float64(flutes)*theta)
			base *= 1.0 + petal
		}
		return base
	}

	outerRings := make([][]uint32, steps+1)
	innerRings := make([][]uint32, steps+1)
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		zPos := t * length
		// Slight gentle upward curve along the horn axis for Victorian elegance.
		curveLift := math.Pow(t, 1.8) * length * 0.04
		cx := origin[0] + fwd[0]*zPos + up[0]*curveLift
		cy := origin[1] + fwd[1]*zPos + up[1]*curveLift
		cz := origin[2] + fwd[2]*zPos + up[2]*curveLift

		dt := 0.01
		tPrev := math.Max(0, t-dt)
		tNext := math.Min(1, t+dt)

		oRing := make([]uint32, angSegs+1)
		iRing := make([]uint32, angSegs+1)
		for j := 0; j <= angSegs; j++ {
			u := float64(j) / float64(angSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			radX := right[0]*ct + up[0]*st
			radY := right[1]*ct + up[1]*st
			radZ := right[2]*ct + up[2]*st

			rOut := evalRadius(t, theta)
			rIn := math.Max(rOut-wallT, throatRadius*0.35)
			drdt := (evalRadius(tNext, theta) - evalRadius(tPrev, theta)) / ((tNext - tPrev) * length)

			// Outward normal on exterior wall.
			onx := radX - fwd[0]*drdt
			ony := radY - fwd[1]*drdt
			onz := radZ - fwd[2]*drdt
			oRing[j] = m.AddVertex(cx+radX*rOut, cy+radY*rOut, cz+radZ*rOut, onx, ony, onz, u, t)

			// Inward normal on interior bell wall.
			iRing[j] = m.AddVertex(cx+radX*rIn, cy+radY*rIn, cz+radZ*rIn, -onx, -ony, -onz, u, t)
		}
		outerRings[s] = oRing
		innerRings[s] = iRing
	}

	for s := 0; s < steps; s++ {
		for j := 0; j < angSegs; j++ {
			m.AddQuad(outerRings[s][j], outerRings[s][j+1], outerRings[s+1][j+1], outerRings[s+1][j])
			// Inner wall has reversed winding so normals face into the bell.
			m.AddQuad(innerRings[s][j], innerRings[s+1][j], innerRings[s+1][j+1], innerRings[s][j+1])
		}
	}

	// Rolled mouth rim joining outerRings[steps] and innerRings[steps].
	for j := 0; j < angSegs; j++ {
		m.AddQuad(outerRings[steps][j], outerRings[steps][j+1], innerRings[steps][j+1], innerRings[steps][j])
	}
	// Close throat collar at s=0.
	for j := 0; j < angSegs; j++ {
		m.AddQuad(innerRings[0][j], innerRings[0][j+1], outerRings[0][j+1], outerRings[0][j])
	}
}

func (m *mgrmSubmesh) addGear(center, axis [3]float64, pitchR, thickness float64, teeth int) {
	if teeth < 6 {
		teeth = 6
	}
	fwd := mgrmNormalizeVec3(axis)
	right, up := mgrmOrthoBasis(fwd)
	halfT := thickness * 0.5
	p0 := [3]float64{center[0] - fwd[0]*halfT, center[1] - fwd[1]*halfT, center[2] - fwd[2]*halfT}
	p1 := [3]float64{center[0] + fwd[0]*halfT, center[1] + fwd[1]*halfT, center[2] + fwd[2]*halfT}

	// Main gear body disc and central hub boss.
	rootR := pitchR * 0.84
	m.addCylinderAxis(p0, p1, rootR, rootR, teeth*2, true, true)
	h0 := [3]float64{center[0] - fwd[0]*halfT*1.35, center[1] - fwd[1]*halfT*1.35, center[2] - fwd[2]*halfT*1.35}
	h1 := [3]float64{center[0] + fwd[0]*halfT*1.35, center[1] + fwd[1]*halfT*1.35, center[2] + fwd[2]*halfT*1.35}
	m.addCylinderAxis(h0, h1, pitchR*0.30, pitchR*0.30, max(8, teeth), true, true)

	// Radial gear teeth.
	toothW := (2.0 * math.Pi * pitchR / float64(teeth)) * 0.44
	for i := 0; i < teeth; i++ {
		theta := float64(i) / float64(teeth) * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := [3]float64{right[0]*ct + up[0]*st, right[1]*ct + up[1]*st, right[2]*ct + up[2]*st}
		t0 := [3]float64{center[0] + rad[0]*rootR*0.92, center[1] + rad[1]*rootR*0.92, center[2] + rad[2]*rootR*0.92}
		t1 := [3]float64{center[0] + rad[0]*pitchR*1.08, center[1] + rad[1]*pitchR*1.08, center[2] + rad[2]*pitchR*1.08}
		m.AddOrientedBox(t0, t1, thickness*0.92, toothW)
	}
}

func (m *mgrmSubmesh) AddSphere(cx, cy, cz, r float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rings := max(5, segs/2)
	grid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := cp * ct
			ny := sp
			nz := cp * st
			row[j] = m.AddVertex(cx+nx*r, cy+ny*r, cz+nz*r, nx, ny, nz, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			m.AddQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Math, color, RNG, and file utilities
// -----------------------------------------------------------------------------

func mgrmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgrmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgrmNormalizeVec3(v [3]float64) [3]float64 {
	x, y, z := mgrmNormalize3(v[0], v[1], v[2])
	return [3]float64{x, y, z}
}

func mgrmSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mgrmDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mgrmCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgrmLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mgrmOrthoBasis(fwd [3]float64) (right, up [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right = mgrmNormalizeVec3(mgrmCross3(ref, fwd))
	up = mgrmNormalizeVec3(mgrmCross3(fwd, right))
	return right, up
}

func mgrmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mgrmParseHexRGBLinear(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	if !strings.HasPrefix(raw, "#") || len(raw) != 7 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	r, err := strconv.ParseUint(raw[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	g, err := strconv.ParseUint(raw[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	b, err := strconv.ParseUint(raw[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		mgrmSRGBToLinear(float64(r) / 255.0),
		mgrmSRGBToLinear(float64(g) / 255.0),
		mgrmSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mgrmSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type mgrmRNG struct {
	state uint64
}

func mgrmNewRNG(seed int64) *mgrmRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mgrmRNG{state: s}
}

func (r *mgrmRNG) NextUint64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mgrmRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / float64(1<<53)
}

func mgrmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgramophone-*.tmp")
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
