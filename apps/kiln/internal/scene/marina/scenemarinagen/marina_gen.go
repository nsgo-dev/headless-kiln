package scenemarinagen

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

// BuildMarina builds a procedural coastal marina, yacht pier, or fishing village prop asset
// aligned flush to Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildMarina(opts scenemarina.MarinaOptions) (*scenemodel.Built, scenemarina.MarinaReport, error) {
	norm, err := scenemarina.MrnaResolveOptions(opts)
	if err != nil {
		return nil, scenemarina.MarinaReport{}, err
	}

	rng := scenemarina.MrnaNewRNG(norm.Seed)
	var bs scenemarina.MrnaBuilderSet

	switch norm.Preset {
	case scenemarina.MarinaTypeFishingTrawler:
		scenemarina.MrnaBuildFishingTrawler(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MarinaTypeWoodenPier:
		scenemarina.MrnaBuildWoodenPier(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MarinaTypeFishStall:
		scenemarina.MrnaBuildFishStall(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MarinaTypeLobsterTraps:
		scenemarina.MrnaBuildLobsterTraps(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MarinaTypeNetRack:
		scenemarina.MrnaBuildNetRack(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MarinaTypeFuelDock:
		scenemarina.MrnaBuildFuelDock(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MarinaTypeBoathouse:
		scenemarina.MrnaBuildBoathouse(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.MarinaTypeMarinaCove:
		scenemarina.MrnaBuildMarinaCove(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	}

	sx := norm.Width / norm.DefDims.Width
	sy := norm.Height / norm.DefDims.Height
	sz := norm.Depth / norm.DefDims.Depth

	minY, _ := scenemarina.MrnaBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range scenemarina.MrnaAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.Palette
	type mrnaSlot struct {
		name    string
		builder *scenemarina.MrnaMeshBuilder
		mat     scenemarina.MrnaMatDef
	}
	slots := []mrnaSlot{
		{name: "pier_timber", builder: &bs.PierTimber, mat: pal.PierTimber},
		{name: "dark_piling", builder: &bs.DarkPiling, mat: pal.DarkPiling},
		{name: "hull_paint", builder: &bs.HullPaint, mat: pal.HullPaint},
		{name: "trim_white", builder: &bs.TrimWhite, mat: pal.TrimWhite},
		{name: "roof_shingle", builder: &bs.RoofShingle, mat: pal.RoofShingle},
		{name: "awning_stripe", builder: &bs.AwningStripe, mat: pal.AwningStripe},
		{name: "rope_fiber", builder: &bs.RopeFiber, mat: pal.RopeFiber},
		{name: "brass_hardware", builder: &bs.BrassHardware, mat: pal.BrassHardware},
		{name: "iron_steel", builder: &bs.IronSteel, mat: pal.IronSteel},
		{name: "rubber_fender", builder: &bs.RubberFender, mat: pal.RubberFender},
		{name: "glass_float", builder: &bs.GlassFloat, mat: pal.GlassFloat},
		{name: "ice_shimmer", builder: &bs.IceShimmer, mat: pal.IceShimmer},
		{name: "fish_catch", builder: &bs.FishCatch, mat: pal.FishCatch},
		{name: "lantern_glow", builder: &bs.LanternGlow, mat: pal.LanternGlow},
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
			return nil, scenemarina.MarinaReport{}, fmt.Errorf("scene: marina %s %s tangents: %w", norm.Preset, sl.name, err)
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
		return nil, scenemarina.MarinaReport{}, fmt.Errorf("scene: marina %q produced no geometry", norm.Preset)
	}

	nodeName := "marina_" + strings.ReplaceAll(norm.Preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, scenemarina.MarinaReport{}, err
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

	report := scenemarina.MarinaReport{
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
