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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mldrDefaultStyle       = "wood"
	mldrDefaultHeight      = 3.0
	mldrDefaultWidth       = 0.5
	mldrDefaultRungSpacing = 0.30
	mldrDefaultLeanDeg     = 0.0
	mldrDefaultSeed        = int64(1)

	mldrMinHeight  = 0.6
	mldrMaxHeight  = 30.0
	mldrMinWidth   = 0.25
	mldrMaxWidth   = 2.0
	mldrMinRungs   = 2
	mldrMaxRungs   = 100
	mldrMinLeanDeg = 0.0
	mldrMaxLeanDeg = 25.0
)

// MeshLadderOptions configures BuildMeshLadder and WriteMeshLadderGLB.
type MeshLadderOptions struct {
	// Style selects the ladder archetype: wood, steel, caged, rope, or step (default wood).
	Style string
	// Height is the overall vertical ladder height in meters (0.6..30.0, default 3.0).
	Height float64
	// Width is the ladder width between rail centers in meters (0.25..2.0, default 0.5).
	Width float64
	// Rungs is the number of rungs; 0 auto-calculates at ~0.3m traversal spacing.
	Rungs int
	// Lean is the lean angle in degrees for wood and steel ladders (0..25, default 0).
	Lean float64
	// Brackets enables wall standoff mounting brackets on steel and caged ladders (default true).
	Brackets bool
	// RailColor overrides the rail/frame material sRGB #RRGGBB hex color (empty uses style default).
	RailColor string
	// RungColor overrides the rung/tread material sRGB #RRGGBB hex color (empty uses style default).
	RungColor string
	// Seed controls deterministic organic variation on wood and rope ladders (default 1).
	Seed int64
}

// DefaultMeshLadderOptions returns the default procedural ladder generator options.
func DefaultMeshLadderOptions() MeshLadderOptions {
	return MeshLadderOptions{
		Style:    mldrDefaultStyle,
		Height:   mldrDefaultHeight,
		Width:    mldrDefaultWidth,
		Rungs:    0,
		Lean:     mldrDefaultLeanDeg,
		Brackets: true,
		Seed:     mldrDefaultSeed,
	}
}

// MeshLadderReport summarizes a BuildMeshLadder or WriteMeshLadderGLB run.
type MeshLadderReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Height      float64    `json:"height"`
	Width       float64    `json:"width"`
	Rungs       int        `json:"rungs"`
	RungSpacing float64    `json:"rungSpacing"`
	LeanDeg     float64    `json:"leanDeg"`
	Brackets    bool       `json:"brackets"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mldrNormalizedOpts struct {
	style     string
	height    float64
	width     float64
	rungs     int
	leanDeg   float64
	brackets  bool
	railColor [3]float64
	rungColor [3]float64
	seed      int64
}

type mldrStylePalette struct {
	railName      string
	railHex       string
	railMetallic  float32
	railRoughness float32
	rungName      string
	rungHex       string
	rungMetallic  float32
	rungRoughness float32
	accName       string
	accHex        string
	accMetallic   float32
	accRoughness  float32
}

func mldrPaletteForStyle(style string) mldrStylePalette {
	switch style {
	case "steel":
		return mldrStylePalette{
			railName: "ladder_steel_rail", railHex: "#4a525a", railMetallic: 0.85, railRoughness: 0.38,
			rungName: "ladder_steel_rung", rungHex: "#6e7680", rungMetallic: 0.88, rungRoughness: 0.42,
			accName: "ladder_steel_bracket", accHex: "#383e45", accMetallic: 0.85, accRoughness: 0.45,
		}
	case "caged":
		return mldrStylePalette{
			railName: "ladder_cage_rail", railHex: "#d4a017", railMetallic: 0.55, railRoughness: 0.42,
			rungName: "ladder_cage_rung", rungHex: "#5a626a", rungMetallic: 0.88, rungRoughness: 0.40,
			accName: "ladder_cage_hoop", accHex: "#b88914", accMetallic: 0.65, accRoughness: 0.45,
		}
	case "rope":
		return mldrStylePalette{
			railName: "ladder_rope_cord", railHex: "#a88b5a", railMetallic: 0.0, railRoughness: 0.92,
			rungName: "ladder_rope_rung", rungHex: "#7c5634", rungMetallic: 0.0, rungRoughness: 0.80,
		}
	case "step":
		return mldrStylePalette{
			railName: "ladder_step_rail", railHex: "#c0c6cc", railMetallic: 0.88, railRoughness: 0.32,
			rungName: "ladder_step_tread", rungHex: "#464c54", rungMetallic: 0.35, rungRoughness: 0.65,
			accName: "ladder_step_brace", accHex: "#8e969e", accMetallic: 0.85, accRoughness: 0.38,
		}
	default: // wood
		return mldrStylePalette{
			railName: "ladder_wood_rail", railHex: "#6f4b2a", railMetallic: 0.0, railRoughness: 0.82,
			rungName: "ladder_wood_rung", rungHex: "#8b6239", rungMetallic: 0.0, rungRoughness: 0.78,
			accName: "ladder_iron_strap", accHex: "#3b3f44", accMetallic: 0.85, accRoughness: 0.48,
		}
	}
}

func mldrNormalizeOptions(opts MeshLadderOptions) (mldrNormalizedOpts, mldrStylePalette, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mldrDefaultStyle
	}
	switch style {
	case "wood", "steel", "caged", "rope", "step":
	default:
		return mldrNormalizedOpts{}, mldrStylePalette{}, fmt.Errorf("gen mesh ladder: unsupported style %q (want wood, steel, caged, rope, or step)", opts.Style)
	}

	if !mldrIsFinite(opts.Height) || opts.Height < mldrMinHeight || opts.Height > mldrMaxHeight {
		return mldrNormalizedOpts{}, mldrStylePalette{}, fmt.Errorf("gen mesh ladder: height must be in [%.1f, %.1f], got %v", mldrMinHeight, mldrMaxHeight, opts.Height)
	}
	if !mldrIsFinite(opts.Width) || opts.Width < mldrMinWidth || opts.Width > mldrMaxWidth {
		return mldrNormalizedOpts{}, mldrStylePalette{}, fmt.Errorf("gen mesh ladder: width must be in [%.2f, %.2f], got %v", mldrMinWidth, mldrMaxWidth, opts.Width)
	}
	if !mldrIsFinite(opts.Lean) || opts.Lean < mldrMinLeanDeg || opts.Lean > mldrMaxLeanDeg {
		return mldrNormalizedOpts{}, mldrStylePalette{}, fmt.Errorf("gen mesh ladder: lean must be in [%.0f, %.0f], got %v", mldrMinLeanDeg, mldrMaxLeanDeg, opts.Lean)
	}
	if opts.Lean > 0 && style != "wood" && style != "steel" {
		return mldrNormalizedOpts{}, mldrStylePalette{}, fmt.Errorf("gen mesh ladder: lean angle is only supported for wood and steel styles, got style %q with lean %v", style, opts.Lean)
	}

	rungs := opts.Rungs
	if rungs < 0 {
		return mldrNormalizedOpts{}, mldrStylePalette{}, fmt.Errorf("gen mesh ladder: rungs must be >= 0, got %d", rungs)
	}
	if rungs == 0 {
		auto := int(math.Round(opts.Height / mldrDefaultRungSpacing))
		if style == "step" {
			auto--
		}
		if auto < mldrMinRungs {
			auto = mldrMinRungs
		}
		if auto > mldrMaxRungs {
			auto = mldrMaxRungs
		}
		rungs = auto
	} else if rungs < mldrMinRungs || rungs > mldrMaxRungs {
		return mldrNormalizedOpts{}, mldrStylePalette{}, fmt.Errorf("gen mesh ladder: rungs must be in [%d, %d], got %d", mldrMinRungs, mldrMaxRungs, rungs)
	}

	pal := mldrPaletteForStyle(style)
	railHex := strings.TrimSpace(opts.RailColor)
	if railHex == "" {
		railHex = pal.railHex
	}
	railCol, err := mldrParseHexRGBLinear(railHex)
	if err != nil {
		return mldrNormalizedOpts{}, mldrStylePalette{}, diag.Usagef("-rail-color: %v", err)
	}

	rungHex := strings.TrimSpace(opts.RungColor)
	if rungHex == "" {
		rungHex = pal.rungHex
	}
	rungCol, err := mldrParseHexRGBLinear(rungHex)
	if err != nil {
		return mldrNormalizedOpts{}, mldrStylePalette{}, diag.Usagef("-rung-color: %v", err)
	}

	brackets := opts.Brackets && (style == "steel" || style == "caged")

	return mldrNormalizedOpts{
		style:     style,
		height:    opts.Height,
		width:     opts.Width,
		rungs:     rungs,
		leanDeg:   opts.Lean,
		brackets:  brackets,
		railColor: railCol,
		rungColor: rungCol,
		seed:      opts.Seed,
	}, pal, nil
}

// BuildMeshLadder constructs a deterministic procedural ladder scene model according to opts.
func BuildMeshLadder(opts MeshLadderOptions) (*scenemodel.Built, MeshLadderReport, error) {
	cfg, pal, err := mldrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshLadderReport{}, err
	}

	railB := &mldrMeshBuilder{}
	rungB := &mldrMeshBuilder{}
	accB := &mldrMeshBuilder{}

	var rungSpacing float64
	switch cfg.style {
	case "wood":
		rungSpacing = mldrBuildWood(cfg, railB, rungB, accB)
	case "steel":
		rungSpacing = mldrBuildSteel(cfg, railB, rungB, accB)
	case "caged":
		rungSpacing = mldrBuildCaged(cfg, railB, rungB, accB)
	case "rope":
		rungSpacing = mldrBuildRope(cfg, railB, rungB)
	case "step":
		rungSpacing = mldrBuildStep(cfg, railB, rungB, accB)
	}

	// Apply lean rotation around X for wood and steel ladders (top leans toward -Z wall).
	if cfg.leanDeg > 0 && (cfg.style == "wood" || cfg.style == "steel") {
		rad := -cfg.leanDeg * math.Pi / 180.0
		railB.RotateX(rad)
		rungB.RotateX(rad)
		accB.RotateX(rad)
	}

	// Ground strictly at Y = 0 across all sub-meshes.
	builders := []*mldrMeshBuilder{railB, rungB, accB}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 0 {
		shift := float32(-minY)
		for _, b := range builders {
			for i := range b.positions {
				b.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, 3)
	matNames := make([]string, 0, 3)
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	addPart := func(b *mldrMeshBuilder, mat scenemodel.Material) {
		if len(b.positions) == 0 || len(b.indices) == 0 {
			return
		}
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.positions,
				Normals:   b.normals,
				UVs:       b.uvs,
				Indices:   b.indices,
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(b.indices) / 3
		for _, p := range b.positions {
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
	}

	addPart(railB, scenemodel.Material{
		Name: pal.railName,
		BaseColor: math3d.Vec4{
			X: float32(cfg.railColor[0]),
			Y: float32(cfg.railColor[1]),
			Z: float32(cfg.railColor[2]),
			W: 1.0,
		},
		Metallic:  pal.railMetallic,
		Roughness: pal.railRoughness,
	})
	addPart(rungB, scenemodel.Material{
		Name: pal.rungName,
		BaseColor: math3d.Vec4{
			X: float32(cfg.rungColor[0]),
			Y: float32(cfg.rungColor[1]),
			Z: float32(cfg.rungColor[2]),
			W: 1.0,
		},
		Metallic:  pal.rungMetallic,
		Roughness: pal.rungRoughness,
	})
	if len(accB.positions) > 0 && pal.accName != "" {
		accCol, _ := mldrParseHexRGBLinear(pal.accHex)
		addPart(accB, scenemodel.Material{
			Name: pal.accName,
			BaseColor: math3d.Vec4{
				X: float32(accCol[0]),
				Y: float32(accCol[1]),
				Z: float32(accCol[2]),
				W: 1.0,
			},
			Metallic:  pal.accMetallic,
			Roughness: pal.accRoughness,
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "ladder_" + cfg.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshLadderReport{}, fmt.Errorf("gen mesh ladder: build scene graph: %w", err)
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

	rep := MeshLadderReport{
		Style:       cfg.style,
		Height:      cfg.height,
		Width:       cfg.width,
		Rungs:       cfg.rungs,
		RungSpacing: mldrRound6(rungSpacing),
		LeanDeg:     cfg.leanDeg,
		Brackets:    cfg.brackets,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   matNames,
		BoundsMin:   mldrCleanVec3(bMin),
		BoundsMax:   mldrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshLadderGLB generates a procedural ladder mesh and writes it atomically to outPath.
func WriteMeshLadderGLB(outPath string, opts MeshLadderOptions) (MeshLadderReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshLadderReport{}, errors.New("gen mesh ladder: output path is required")
	}

	built, rep, err := BuildMeshLadder(opts)
	if err != nil {
		return MeshLadderReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshLadderReport{}, fmt.Errorf("gen mesh ladder: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshLadderReport{}, fmt.Errorf("gen mesh ladder: mkdir: %w", err)
	}
	if err := mldrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshLadderReport{}, fmt.Errorf("gen mesh ladder: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mldrBuildWood constructs a classic rustic timber ladder with rectangular side rails,
// subtly irregular dowel rungs, and iron reinforcement straps.
func mldrBuildWood(cfg mldrNormalizedOpts, railB, rungB, accB *mldrMeshBuilder) float64 {
	rng := mldrNewRNG(cfg.seed)
	cosLean := math.Cos(cfg.leanDeg * math.Pi / 180.0)
	length := cfg.height / cosLean
	halfW := cfg.width * 0.5
	railW := 0.044
	railD := 0.074

	// Rectangular timber side rails with subtle rustic taper/offset from seed.
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		jitterW := railW * (1.0 + (rng.Float64()*2-1)*0.04)
		jitterD := railD * (1.0 + (rng.Float64()*2-1)*0.04)
		railB.AddBox([3]float64{x, length * 0.5, 0}, [3]float64{jitterW, length, jitterD}, mldrIdentity3())
	}

	// Compute rung positions along rail length.
	margin := math.Min(0.24, length/(float64(cfg.rungs)+1.5))
	span := length - 2*margin
	spacing := span / float64(cfg.rungs-1)
	baseR := 0.017

	for i := 0; i < cfg.rungs; i++ {
		y := margin + float64(i)*spacing
		yJit := (rng.Float64()*2 - 1) * math.Min(0.004, spacing*0.04)
		zJit := (rng.Float64()*2 - 1) * 0.003
		rL := baseR * (1.0 + (rng.Float64()*2-1)*0.08)
		rR := baseR * (1.0 + (rng.Float64()*2-1)*0.08)
		a := [3]float64{-halfW - railW*0.32, y + yJit, zJit}
		b := [3]float64{halfW + railW*0.32, y - yJit*0.5, -zJit * 0.5}
		rungB.AddTube(a, b, rL, rR, 10, true, true)
	}

	// Iron reinforcement straps wrapping each rail at bottom, top, and optional mid-span.
	strapYs := []float64{math.Min(0.14, margin*0.65), length - math.Min(0.14, margin*0.65)}
	if length >= 2.4 {
		strapYs = append(strapYs, length*0.5)
	}
	strapH := 0.036
	strapPad := 0.006
	for _, sy := range strapYs {
		for _, side := range []float64{-1, 1} {
			x := side * halfW
			accB.AddBox([3]float64{x, sy, 0}, [3]float64{railW + strapPad, strapH, railD + strapPad}, mldrIdentity3())
			// Bolt head on outer face of the rail.
			boltX := x + side*(railW*0.5+strapPad*0.5+0.004)
			accB.AddBox([3]float64{boltX, sy, 0}, [3]float64{0.008, 0.014, 0.014}, mldrIdentity3())
		}
	}

	return spacing * cosLean
}

// mldrBuildSteel constructs an industrial wall-mounted steel ladder with tubular side rails,
// knurled cylindrical rungs, and optional wall standoff mounting brackets.
func mldrBuildSteel(cfg mldrNormalizedOpts, railB, rungB, accB *mldrMeshBuilder) float64 {
	cosLean := math.Cos(cfg.leanDeg * math.Pi / 180.0)
	length := cfg.height / cosLean
	halfW := cfg.width * 0.5
	railR := 0.022

	for _, side := range []float64{-1, 1} {
		x := side * halfW
		railB.AddTube([3]float64{x, 0, 0}, [3]float64{x, length, 0}, railR, railR, 12, true, true)
	}

	margin := math.Min(0.22, length/(float64(cfg.rungs)+1.5))
	span := length - 2*margin
	spacing := span / float64(cfg.rungs-1)
	rungR := 0.013

	for i := 0; i < cfg.rungs; i++ {
		y := margin + float64(i)*spacing
		rungB.AddTube([3]float64{-halfW, y, 0}, [3]float64{halfW, y, 0}, rungR, rungR, 10, false, false)
		// Knurled anti-slip grip collars along the central section of each rung.
		gripSpan := (cfg.width - 2*railR) * 0.72
		if gripSpan > 0.08 {
			ribs := 5
			ribW := gripSpan / float64(ribs*2)
			for r := 0; r < ribs; r++ {
				t := (float64(r) + 0.5) / float64(ribs)
				cx := -gripSpan*0.5 + t*gripSpan
				rungB.AddTube(
					[3]float64{cx - ribW*0.45, y, 0},
					[3]float64{cx + ribW*0.45, y, 0},
					rungR*1.22, rungR*1.22, 10, true, true,
				)
			}
		}
	}

	if cfg.brackets {
		mldrAddWallBrackets(accB, halfW, length, railR)
	}

	return spacing * cosLean
}

// mldrAddWallBrackets places pairs of wall standoff mounting brackets extending toward -Z.
func mldrAddWallBrackets(b *mldrMeshBuilder, halfW, length, railR float64) {
	standoff := 0.18
	armH := 0.032
	armW := 0.016
	plateW := 0.065
	plateH := 0.095
	plateT := 0.012

	bYs := []float64{math.Min(0.25, length*0.18), length - math.Min(0.25, length*0.18)}
	if length >= 2.2 {
		interior := int(math.Floor((length - 0.6) / 1.4))
		if interior > 0 {
			step := (bYs[1] - bYs[0]) / float64(interior+1)
			for i := 1; i <= interior; i++ {
				bYs = append(bYs, bYs[0]+float64(i)*step)
			}
		}
	}

	for _, by := range bYs {
		for _, side := range []float64{-1, 1} {
			x := side * halfW
			// Collar around rail.
			b.AddTube([3]float64{x, by - armH*0.6, 0}, [3]float64{x, by + armH*0.6, 0}, railR*1.28, railR*1.28, 10, true, true)
			// Standoff arm extending toward -Z wall.
			b.AddBox([3]float64{x, by, -standoff * 0.5}, [3]float64{armW, armH, standoff}, mldrIdentity3())
			// Wall flange plate at -standoff.
			b.AddBox([3]float64{x, by, -standoff - plateT*0.5}, [3]float64{plateW, plateH, plateT}, mldrIdentity3())
		}
	}
}

// mldrBuildCaged constructs an OSHA-style industrial vertical ladder with arched safety cage hoops
// and vertical guard bars starting above head clearance.
func mldrBuildCaged(cfg mldrNormalizedOpts, railB, rungB, accB *mldrMeshBuilder) float64 {
	// Base vertical industrial steel ladder.
	spacing := mldrBuildSteel(cfg, railB, rungB, accB)

	halfW := cfg.width * 0.5
	cageStart := 2.1
	if cfg.height < 2.6 {
		cageStart = cfg.height * 0.45
	}
	if cageStart > cfg.height-0.35 {
		cageStart = math.Max(0.25, cfg.height*0.45)
	}
	cageTop := cfg.height
	cageSpan := cageTop - cageStart
	hoopCount := int(math.Ceil(cageSpan/0.85)) + 1
	if hoopCount < 2 {
		hoopCount = 2
	}

	// Cage hoop radius encloses the climber on the +Z side of the ladder.
	baseR := math.Max(cfg.width*0.75, 0.36)
	hoopTubeR := 0.014
	centerZ := baseR * 0.65

	hoopYs := make([]float64, hoopCount)
	hoopRs := make([]float64, hoopCount)
	for i := 0; i < hoopCount; i++ {
		t := float64(i) / float64(hoopCount-1)
		y := cageStart + t*cageSpan
		r := baseR
		if i == 0 {
			// Bottom entry hoop flares outward slightly for easier climb-in.
			r = baseR * 1.12
		}
		hoopYs[i] = y
		hoopRs[i] = r

		// Build horseshoe arc from left rail (-halfW, y, 0) around +Z to right rail (+halfW, y, 0).
		arcSegs := 16
		pts := make([][3]float64, 0, arcSegs+3)
		pts = append(pts, [3]float64{-halfW, y, 0})
		for s := 0; s <= arcSegs; s++ {
			// Angle from -Pi/2 - 0.35 to +Pi/2 + 0.35 around +Z.
			frac := float64(s) / float64(arcSegs)
			ang := -math.Pi*0.62 + frac*(math.Pi*1.24)
			px := math.Sin(ang) * r
			pz := centerZ + math.Cos(ang)*r
			pts = append(pts, [3]float64{px, y, pz})
		}
		pts = append(pts, [3]float64{halfW, y, 0})
		accB.addPolyTube(pts, hoopTubeR, 8, true)
	}

	// Vertical guard bars connecting all hoops along the front arc.
	barAngles := []float64{-0.95, -0.48, 0.0, 0.48, 0.95}
	barR := 0.010
	for _, ang := range barAngles {
		pts := make([][3]float64, hoopCount)
		for i := 0; i < hoopCount; i++ {
			r := hoopRs[i]
			pts[i] = [3]float64{
				math.Sin(ang) * r,
				hoopYs[i],
				centerZ + math.Cos(ang)*r,
			}
		}
		accB.addPolyTube(pts, barR, 6, true)
	}

	return spacing
}

// mldrBuildRope constructs a flexible nautical/treehouse rope ladder with twin helically twisted
// vertical side ropes, knotted wooden dowel rungs, and top hanging eye loops.
func mldrBuildRope(cfg mldrNormalizedOpts, railB, rungB *mldrMeshBuilder) float64 {
	rng := mldrNewRNG(cfg.seed)
	halfW := cfg.width * 0.5
	loopH := math.Min(0.16, cfg.height*0.12)
	bodyH := cfg.height - loopH

	// Organic subtle sway profile along Y for each side rope.
	swayAmpX := 0.012 * (0.5 + rng.Float64())
	swayAmpZ := 0.015 * (0.5 + rng.Float64())
	phaseL := rng.Float64() * 2 * math.Pi
	phaseR := rng.Float64() * 2 * math.Pi

	ropeCenter := func(side float64, y float64) (float64, float64) {
		t := y / bodyH
		env := math.Sin(t * math.Pi) // zero at bottom & top anchor
		ph := phaseL
		if side > 0 {
			ph = phaseR
		}
		ox := env * swayAmpX * math.Sin(t*2.0*math.Pi+ph)
		oz := env * swayAmpZ * math.Cos(t*1.5*math.Pi+ph)
		return side*halfW + ox, oz
	}

	// Twin helically twisted rope strands per side.
	steps := int(math.Max(24, math.Round(bodyH*14)))
	strandR := 0.0085
	helixR := 0.0065
	turns := bodyH * 3.5

	for _, side := range []float64{-1, 1} {
		for sIdx := 0; sIdx < 2; sIdx++ {
			pts := make([][3]float64, steps+1)
			baseAng := float64(sIdx) * math.Pi
			for i := 0; i <= steps; i++ {
				t := float64(i) / float64(steps)
				y := t * bodyH
				cx, cz := ropeCenter(side, y)
				ang := baseAng + t*turns*2*math.Pi
				pts[i] = [3]float64{
					cx + math.Cos(ang)*helixR,
					y,
					cz + math.Sin(ang)*helixR,
				}
			}
			railB.addPolyTube(pts, strandR, 6, true)
		}

		// Top hanging eye loop above bodyH up to cfg.height.
		topX, topZ := ropeCenter(side, bodyH)
		loopSegs := 14
		loopPts := make([][3]float64, loopSegs+1)
		loopRX := 0.032
		loopRY := loopH * 0.5
		for i := 0; i <= loopSegs; i++ {
			ang := -math.Pi*0.5 + float64(i)/float64(loopSegs)*2*math.Pi
			loopPts[i] = [3]float64{
				topX + math.Cos(ang)*loopRX,
				bodyH + loopRY + math.Sin(ang)*loopRY,
				topZ,
			}
		}
		railB.addPolyTube(loopPts, 0.011, 6, false)
	}

	// Wooden dowel rungs with rope stopper knots above and below each rail attachment.
	margin := math.Min(0.20, bodyH/(float64(cfg.rungs)+1.5))
	span := bodyH - 2*margin
	spacing := span / float64(cfg.rungs-1)
	dowelR := 0.018
	overhang := 0.042

	for i := 0; i < cfg.rungs; i++ {
		y := margin + float64(i)*spacing
		lx, lz := ropeCenter(-1, y)
		rx, rz := ropeCenter(1, y)
		tilt := (rng.Float64()*2 - 1) * 0.005
		a := [3]float64{lx - overhang, y + tilt, lz}
		b := [3]float64{rx + overhang, y - tilt, rz}
		rungB.AddTube(a, b, dowelR, dowelR, 10, true, true)

		// Stopper/lashing knots on both ropes under and over each dowel.
		for _, kp := range [][2]float64{{lx, lz}, {rx, rz}} {
			railB.AddTube(
				[3]float64{kp[0], y - dowelR - 0.022, kp[1]},
				[3]float64{kp[0], y - dowelR + 0.004, kp[1]},
				0.020, 0.017, 8, true, true,
			)
			railB.AddTube(
				[3]float64{kp[0], y + dowelR - 0.004, kp[1]},
				[3]float64{kp[0], y + dowelR + 0.018, kp[1]},
				0.016, 0.018, 8, true, true,
			)
		}
	}

	return spacing
}

// mldrBuildStep constructs a freestanding A-frame folding step ladder with flat angled stair treads,
// hinged top cap platform, rear cross-braced support legs, and side spreader lock arms.
func mldrBuildStep(cfg mldrNormalizedOpts, railB, rungB, accB *mldrMeshBuilder) float64 {
	capThick := 0.036
	legTopY := cfg.height - capThick
	frontAngle := 12.0 * math.Pi / 180.0
	rearAngle := 10.0 * math.Pi / 180.0

	capHalfZ := 0.085
	frontTopZ := capHalfZ * 0.65
	rearTopZ := -capHalfZ * 0.65
	frontBotZ := frontTopZ + legTopY*math.Tan(frontAngle)
	rearBotZ := rearTopZ - legTopY*math.Tan(rearAngle)

	// Slight outward splay from top to bottom for stability.
	topHalfW := cfg.width * 0.5
	botHalfW := topHalfW * 1.12

	frontPos := func(side, t float64) [3]float64 {
		hw := botHalfW + t*(topHalfW-botHalfW)
		return [3]float64{side * hw, t * legTopY, frontBotZ + t*(frontTopZ-frontBotZ)}
	}
	rearPos := func(side, t float64) [3]float64 {
		hw := botHalfW + t*(topHalfW-botHalfW)
		return [3]float64{side * hw, t * legTopY, rearBotZ + t*(rearTopZ-rearBotZ)}
	}

	// Front and rear A-frame side rails (rectangular aluminum channel profiles approximated as angled beams).
	for _, side := range []float64{-1, 1} {
		mldrAddBeam(railB, frontPos(side, 0), frontPos(side, 1), 0.026, 0.056)
		mldrAddBeam(railB, rearPos(side, 0), rearPos(side, 1), 0.022, 0.042)
	}

	// Molded hinged top cap platform spanning front and rear tops.
	capW := topHalfW*2 + 0.06
	capD := capHalfZ*2 + 0.04
	rungB.AddBox([3]float64{0, cfg.height - capThick*0.5, 0}, [3]float64{capW, capThick, capD}, mldrIdentity3())

	// Flat horizontal stair treads along the front legs.
	botMargin := math.Min(0.24, legTopY/(float64(cfg.rungs)+1.5))
	topMargin := math.Min(0.22, legTopY/(float64(cfg.rungs)+1.5))
	span := legTopY - botMargin - topMargin
	spacing := span / float64(cfg.rungs-1)
	treadD := 0.090
	treadT := 0.022

	for i := 0; i < cfg.rungs; i++ {
		y := botMargin + float64(i)*spacing
		t := y / legTopY
		lp := frontPos(-1, t)
		rp := frontPos(1, t)
		treadW := (rp[0] - lp[0]) - 0.016
		rungB.AddBox([3]float64{0, y, lp[2]}, [3]float64{treadW, treadT, treadD}, mldrIdentity3())
		// Subtle front anti-slip lip on each tread.
		rungB.AddBox([3]float64{0, y - treadT*0.35, lp[2] + treadD*0.5 - 0.006}, [3]float64{treadW, treadT * 0.9, 0.012}, mldrIdentity3())
	}

	// Rear horizontal tie bars and X-bracing diagonal struts.
	rearBars := []float64{0.18, 0.55, 0.85}
	for _, t := range rearBars {
		accB.AddTube(rearPos(-1, t), rearPos(1, t), 0.010, 0.010, 8, true, true)
	}
	// X-brace between lower and middle rear tie bars.
	accB.AddTube(rearPos(-1, 0.18), rearPos(1, 0.55), 0.008, 0.008, 6, true, true)
	accB.AddTube(rearPos(1, 0.18), rearPos(-1, 0.55), 0.008, 0.008, 6, true, true)
	// Upper X-brace if tall enough.
	if cfg.height >= 1.5 {
		accB.AddTube(rearPos(-1, 0.55), rearPos(1, 0.85), 0.008, 0.008, 6, true, true)
		accB.AddTube(rearPos(1, 0.55), rearPos(-1, 0.85), 0.008, 0.008, 6, true, true)
	}

	// Side folding spreader lock arms at mid-height connecting front and rear legs.
	spreadT := 0.45
	for _, side := range []float64{-1, 1} {
		fp := frontPos(side, spreadT)
		rp := rearPos(side, spreadT)
		mid := [3]float64{(fp[0] + rp[0]) * 0.5, (fp[1]+rp[1])*0.5 + 0.015, (fp[2] + rp[2]) * 0.5}
		accB.AddTube(fp, mid, 0.008, 0.008, 6, true, true)
		accB.AddTube(mid, rp, 0.008, 0.008, 6, true, true)
	}

	return spacing
}

// mldrAddBeam appends a rectangular beam from point a to point b with width w (along X) and depth d.
func mldrAddBeam(b *mldrMeshBuilder, a, end [3]float64, w, d float64) {
	dx, dy, dz := end[0]-a[0], end[1]-a[1], end[2]-a[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	ty := [3]float64{dx / length, dy / length, dz / length}
	// Choose local X as perpendicular to ty and world Z.
	tx := mldrCross(ty, [3]float64{0, 0, 1})
	if mldrLen3(tx) < 1e-6 {
		tx = [3]float64{1, 0, 0}
	} else {
		tx = mldrNorm3(tx)
	}
	tz := mldrNorm3(mldrCross(tx, ty))
	center := [3]float64{(a[0] + end[0]) * 0.5, (a[1] + end[1]) * 0.5, (a[2] + end[2]) * 0.5}
	rot := [3][3]float64{
		{tx[0], ty[0], tz[0]},
		{tx[1], ty[1], tz[1]},
		{tx[2], ty[2], tz[2]},
	}
	b.AddBox(center, [3]float64{w, length, d}, rot)
}

type mldrMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mldrMeshBuilder) RotateX(rad float64) {
	c, s := math.Cos(rad), math.Sin(rad)
	for i := range b.positions {
		y := float64(b.positions[i].Y)
		z := float64(b.positions[i].Z)
		b.positions[i].Y = float32(y*c - z*s)
		b.positions[i].Z = float32(y*s + z*c)
	}
	for i := range b.normals {
		y := float64(b.normals[i].Y)
		z := float64(b.normals[i].Z)
		ny, nz := y*c-z*s, y*s+z*c
		nx := float64(b.normals[i].X)
		n := mldrNorm3([3]float64{nx, ny, nz})
		b.normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

func (b *mldrMeshBuilder) AddBox(center, size [3]float64, rot [3][3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	type face struct {
		n [3]float64
		p [4][3]float64
	}
	faces := [6]face{
		{n: [3]float64{1, 0, 0}, p: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: [3]float64{-1, 0, 0}, p: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, 1, 0}, p: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, -1, 0}, p: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		{n: [3]float64{0, 0, 1}, p: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float64{0, 0, -1}, p: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(b.positions))
		wn := mldrNorm3(mldrMul3(rot, f.n))
		nv := math3d.Vec3{X: float32(wn[0]), Y: float32(wn[1]), Z: float32(wn[2])}
		for i := 0; i < 4; i++ {
			wp := mldrMul3(rot, f.p[i])
			b.positions = append(b.positions, math3d.Vec3{
				X: float32(center[0] + wp[0]),
				Y: float32(center[1] + wp[1]),
				Z: float32(center[2] + wp[2]),
			})
			b.normals = append(b.normals, nv)
			b.uvs = append(b.uvs, uvs[i])
		}
		b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
	}
}

func (b *mldrMeshBuilder) AddTube(a, end [3]float64, rA, rB float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 3
	}
	t := [3]float64{end[0] - a[0], end[1] - a[1], end[2] - a[2]}
	length := mldrLen3(t)
	if length <= 1e-9 {
		return
	}
	t = [3]float64{t[0] / length, t[1] / length, t[2] / length}
	u, v := mldrBasis(t)

	ringStride := segs + 1
	base := uint32(len(b.positions))

	for r := 0; r < 2; r++ {
		c := a
		rad := rA
		vCoord := float32(0)
		if r == 1 {
			c = end
			rad = rB
			vCoord = 1
		}
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := ca*u[0] + sa*v[0]
			ny := ca*u[1] + sa*v[1]
			nz := ca*u[2] + sa*v[2]
			n := mldrNorm3([3]float64{nx, ny, nz})
			b.positions = append(b.positions, math3d.Vec3{
				X: float32(c[0] + rad*n[0]),
				Y: float32(c[1] + rad*n[1]),
				Z: float32(c[2] + rad*n[2]),
			})
			b.normals = append(b.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			b.uvs = append(b.uvs, math3d.Vec2{X: float32(s) / float32(segs), Y: vCoord})
		}
	}

	for s := 0; s < segs; s++ {
		i00 := base + uint32(s)
		i10 := i00 + 1
		i01 := base + uint32(ringStride+s)
		i11 := i01 + 1
		b.indices = append(b.indices, i00, i10, i11, i00, i11, i01)
	}

	if capA && rA > 1e-9 {
		b.addDiskCap(a, u, v, [3]float64{-t[0], -t[1], -t[2]}, rA, segs, true)
	}
	if capB && rB > 1e-9 {
		b.addDiskCap(end, u, v, t, rB, segs, false)
	}
}

func (b *mldrMeshBuilder) addPolyTube(pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 1e-9 {
		return
	}
	if segs < 3 {
		segs = 3
	}

	// Compute tangents per point.
	tangents := make([][3]float64, len(pts))
	for i := range pts {
		var d [3]float64
		switch i {
		case 0:
			d = mldrSub(pts[1], pts[0])
		case len(pts) - 1:
			d = mldrSub(pts[i], pts[i-1])
		default:
			d1 := mldrNorm3(mldrSub(pts[i], pts[i-1]))
			d2 := mldrNorm3(mldrSub(pts[i+1], pts[i]))
			d = [3]float64{d1[0] + d2[0], d1[1] + d2[1], d1[2] + d2[2]}
			if mldrLen3(d) < 1e-6 {
				d = d2
			}
		}
		tangents[i] = mldrNorm3(d)
	}

	// Parallel transport frames along polyline to prevent twisting.
	us := make([][3]float64, len(pts))
	vs := make([][3]float64, len(pts))
	us[0], vs[0] = mldrBasis(tangents[0])
	for i := 1; i < len(pts); i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		dot := mldrDot(tPrev, tCur)
		if dot > 0.999999 {
			us[i], vs[i] = us[i-1], vs[i-1]
		} else {
			// Project previous U onto plane orthogonal to tCur.
			uProj := mldrSub(us[i-1], mldrScale(tCur, mldrDot(us[i-1], tCur)))
			if mldrLen3(uProj) < 1e-6 {
				us[i], vs[i] = mldrBasis(tCur)
			} else {
				us[i] = mldrNorm3(uProj)
				vs[i] = mldrNorm3(mldrCross(tCur, us[i]))
			}
		}
	}

	ringStride := segs + 1
	base := uint32(len(b.positions))
	for i, p := range pts {
		u, v := us[i], vs[i]
		vCoord := float32(i) / float32(len(pts)-1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mldrNorm3([3]float64{
				ca*u[0] + sa*v[0],
				ca*u[1] + sa*v[1],
				ca*u[2] + sa*v[2],
			})
			b.positions = append(b.positions, math3d.Vec3{
				X: float32(p[0] + radius*n[0]),
				Y: float32(p[1] + radius*n[1]),
				Z: float32(p[2] + radius*n[2]),
			})
			b.normals = append(b.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			b.uvs = append(b.uvs, math3d.Vec2{X: float32(s) / float32(segs), Y: vCoord})
		}
	}

	for i := 0; i < len(pts)-1; i++ {
		row0 := base + uint32(i*ringStride)
		row1 := base + uint32((i+1)*ringStride)
		for s := 0; s < segs; s++ {
			i00 := row0 + uint32(s)
			i10 := i00 + 1
			i01 := row1 + uint32(s)
			i11 := i01 + 1
			b.indices = append(b.indices, i00, i10, i11, i00, i11, i01)
		}
	}

	if capEnds {
		t0 := tangents[0]
		b.addDiskCap(pts[0], us[0], vs[0], [3]float64{-t0[0], -t0[1], -t0[2]}, radius, segs, true)
		last := len(pts) - 1
		b.addDiskCap(pts[last], us[last], vs[last], tangents[last], radius, segs, false)
	}
}

func (b *mldrMeshBuilder) addDiskCap(center, u, v, normal [3]float64, radius float64, segs int, reverse bool) {
	n := mldrNorm3(normal)
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	centerIdx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
	b.normals = append(b.normals, nv)
	b.uvs = append(b.uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	ringStart := uint32(len(b.positions))
	for s := 0; s < segs; s++ {
		ang := float64(s) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		b.positions = append(b.positions, math3d.Vec3{
			X: float32(center[0] + radius*(ca*u[0]+sa*v[0])),
			Y: float32(center[1] + radius*(ca*u[1]+sa*v[1])),
			Z: float32(center[2] + radius*(ca*u[2]+sa*v[2])),
		})
		b.normals = append(b.normals, nv)
		b.uvs = append(b.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}

	for s := 0; s < segs; s++ {
		cur := ringStart + uint32(s)
		nxt := ringStart + uint32((s+1)%segs)
		if reverse {
			b.indices = append(b.indices, centerIdx, nxt, cur)
		} else {
			b.indices = append(b.indices, centerIdx, cur, nxt)
		}
	}
}

func mldrIdentity3() [3][3]float64 {
	return [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
}

func mldrMul3(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

func mldrSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mldrScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mldrDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mldrCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mldrLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mldrNorm3(v [3]float64) [3]float64 {
	l := mldrLen3(v)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mldrBasis(t [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 0, 1}
	if math.Abs(mldrDot(t, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mldrNorm3(mldrCross(ref, t))
	v := mldrNorm3(mldrCross(t, u))
	return u, v
}

type mldrRNG struct {
	state uint64
}

func mldrNewRNG(seed int64) *mldrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mldrRNG{state: s}
}

func (r *mldrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mldrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mldrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mldrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mldrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mldrCleanZero(v[0]), mldrCleanZero(v[1]), mldrCleanZero(v[2])}
}

func mldrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func mldrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mldrSRGBToLinear(float64(r) / 255.0),
		mldrSRGBToLinear(float64(g) / 255.0),
		mldrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mldrSRGBToLinear(c float64) float64 {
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

func mldrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshladder-*.tmp")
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
