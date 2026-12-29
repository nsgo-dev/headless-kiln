package scenemallgen

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildMall builds a procedural shopping mall, atrium, or retail storefront prop asset
// aligned flush to Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildMall(opts scenemarina.MallOptions) (*scenemodel.Built, scenemarina.MallReport, error) {
	norm, err := scenemarina.MallResolveOptions(opts)
	if err != nil {
		return nil, scenemarina.MallReport{}, err
	}

	rng := scenemarina.MallNewRNG(norm.Seed)
	var bs scenemarina.MallBuilderSet

	switch norm.Preset {
	case scenemarina.MallTypeGlassKiosk:
		scenemarina.MallBuildGlassKiosk(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MallTypeMannequinDisplay:
		scenemarina.MallBuildMannequinDisplay(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MallTypeCheckoutLane:
		scenemarina.MallBuildCheckoutLane(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MallTypeAtriumFountain:
		scenemarina.MallBuildAtriumFountain(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MallTypeDirectoryTotem:
		scenemarina.MallBuildDirectoryTotem(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MallTypeFoodcourtTable:
		scenemarina.MallBuildFoodcourtTable(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MallTypePlanterBench:
		scenemarina.MallBuildPlanterBench(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MallTypeMallConcourse:
		scenemarina.MallBuildMallConcourse(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	}

	sx := norm.Width / norm.DefDims.Width
	sy := norm.Height / norm.DefDims.Height
	sz := norm.Depth / norm.DefDims.Depth

	minY, _ := scenemarina.MallBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range scenemarina.MallAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.Palette
	type mallSlot struct {
		name    string
		builder *scenemarina.MallMeshBuilder
		mat     scenemarina.MallMatDef
	}
	slots := []mallSlot{
		{name: "terrazzo_stone", builder: &bs.TerrazzoStone, mat: pal.TerrazzoStone},
		{name: "dark_granite", builder: &bs.DarkGranite, mat: pal.DarkGranite},
		{name: "brushed_metal", builder: &bs.BrushedMetal, mat: pal.BrushedMetal},
		{name: "brass_trim", builder: &bs.BrassTrim, mat: pal.BrassTrim},
		{name: "display_glass", builder: &bs.DisplayGlass, mat: pal.DisplayGlass},
		{name: "fountain_water", builder: &bs.FountainWater, mat: pal.FountainWater},
		{name: "slatted_wood", builder: &bs.SlattedWood, mat: pal.SlattedWood},
		{name: "molded_plastic", builder: &bs.MoldedPlastic, mat: pal.MoldedPlastic},
		{name: "conveyor_rubber", builder: &bs.ConveyorRubber, mat: pal.ConveyorRubber},
		{name: "retail_fabric", builder: &bs.RetailFabric, mat: pal.RetailFabric},
		{name: "ornamental_foliage", builder: &bs.OrnamentalFoliage, mat: pal.OrnamentalFoliage},
		{name: "planter_soil", builder: &bs.PlanterSoil, mat: pal.PlanterSoil},
		{name: "screen_glow", builder: &bs.ScreenGlow, mat: pal.ScreenGlow},
		{name: "neon_sign", builder: &bs.NeonSign, mat: pal.NeonSign},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, scenemarina.MallReport{}, fmt.Errorf("scene: mall %s %s tangents: %w", norm.Preset, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.mat.Color,
			Roughness: sl.mat.Roughness,
			Metallic:  sl.mat.Metallic,
			Emissive:  sl.mat.Emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, scenemarina.MallReport{}, fmt.Errorf("scene: mall %q produced no geometry", norm.Preset)
	}

	nodeName := "mall_" + strings.ReplaceAll(norm.Preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, scenemarina.MallReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	report := scenemarina.MallReport{
		Type:        norm.Preset,
		Style:       norm.Style,
		Width:       scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       scenescatter.Round6(bounds.Max[2] - bounds.Min[2]),
		Height:      scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}
