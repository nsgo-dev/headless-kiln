package scenelighthousegen

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildLighthouse generates a deterministic procedural coastal lighthouse,
// Fresnel lens lantern room, or foghorn station prop asset aligned flush to y = 0
// with clean UVs, outward unit normals, tangents, and multi-material PBR slots.
func BuildLighthouse(opts scenemarina.LighthouseOptions) (*scenemodel.Built, scenemarina.LighthouseReport, error) {
	norm, err := scenemarina.LghtResolveOptions(opts)
	if err != nil {
		return nil, scenemarina.LighthouseReport{}, err
	}

	rng := scenemarina.LghtNewRNG(norm.Seed)
	var bs scenemarina.LghtBuilderSet

	switch norm.Preset {
	case scenemarina.LighthouseTypeBeaconTower:
		scenemarina.LghtBuildBeaconTower(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.LighthouseTypeFresnelLantern:
		scenemarina.LghtBuildFresnelLantern(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.LighthouseTypeFoghornShed:
		scenemarina.LghtBuildFoghornShed(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.LighthouseTypeKeeperDesk:
		scenemarina.LghtBuildKeeperDesk(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.LighthouseTypeLifeboatDavit:
		scenemarina.LghtBuildLifeboatDavit(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.LighthouseTypeMooringBollard:
		scenemarina.LghtBuildMooringBollard(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.LighthouseTypeChannelBuoy:
		scenemarina.LghtBuildChannelBuoy(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.LighthouseTypeCoastalStation:
		scenemarina.LghtBuildCoastalStation(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	}

	sx := norm.Width / norm.DefDims.Width
	sy := norm.Height / norm.DefDims.Height
	sz := norm.Depth / norm.DefDims.Depth

	minY, _ := scenemarina.LghtSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.Palette
	type lghtSlot struct {
		name         string
		builder      *scenemarina.LghtMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []lghtSlot{
		{
			name:      "whitewash_masonry",
			builder:   &bs.Whitewash,
			color:     math3d.Vec4{X: pal.WhitewashRGB[0], Y: pal.WhitewashRGB[1], Z: pal.WhitewashRGB[2], W: 1.0},
			roughness: pal.WhitewashRgh,
			metallic:  0.02,
		},
		{
			name:      "signal_red",
			builder:   &bs.SignalRed,
			color:     math3d.Vec4{X: pal.SignalRedRGB[0], Y: pal.SignalRedRGB[1], Z: pal.SignalRedRGB[2], W: 1.0},
			roughness: pal.SignalRedRgh,
			metallic:  0.06,
		},
		{
			name:      "coastal_granite",
			builder:   &bs.Granite,
			color:     math3d.Vec4{X: pal.GraniteRGB[0], Y: pal.GraniteRGB[1], Z: pal.GraniteRGB[2], W: 1.0},
			roughness: pal.GraniteRgh,
			metallic:  0.03,
		},
		{
			name:      "verdigris_copper",
			builder:   &bs.Copper,
			color:     math3d.Vec4{X: pal.CopperRGB[0], Y: pal.CopperRGB[1], Z: pal.CopperRGB[2], W: 1.0},
			roughness: pal.CopperRgh,
			metallic:  pal.CopperMet,
		},
		{
			name:      "polished_brass",
			builder:   &bs.Brass,
			color:     math3d.Vec4{X: pal.BrassRGB[0], Y: pal.BrassRGB[1], Z: pal.BrassRGB[2], W: 1.0},
			roughness: pal.BrassRgh,
			metallic:  pal.BrassMet,
		},
		{
			name:         "prism_glass",
			builder:      &bs.PrismGlass,
			color:        math3d.Vec4{X: pal.GlassRGB[0], Y: pal.GlassRGB[1], Z: pal.GlassRGB[2], W: 0.36},
			roughness:    0.05,
			metallic:     0.06,
			transmission: 0.80,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "beacon_lamp",
			builder:   &bs.BeaconLamp,
			color:     math3d.Vec4{X: pal.LampRGB[0], Y: pal.LampRGB[1], Z: pal.LampRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.LampRGB[0] * pal.LampGain,
				Y: pal.LampRGB[1] * pal.LampGain,
				Z: pal.LampRGB[2] * pal.LampGain,
			},
		},
		{
			name:      "cedar_shingle",
			builder:   &bs.Cedar,
			color:     math3d.Vec4{X: pal.CedarRGB[0], Y: pal.CedarRGB[1], Z: pal.CedarRGB[2], W: 1.0},
			roughness: pal.CedarRgh,
			metallic:  0.02,
		},
		{
			name:      "rusted_iron",
			builder:   &bs.Iron,
			color:     math3d.Vec4{X: pal.IronRGB[0], Y: pal.IronRGB[1], Z: pal.IronRGB[2], W: 1.0},
			roughness: pal.IronRgh,
			metallic:  pal.IronMet,
		},
		{
			name:      "nautical_chart",
			builder:   &bs.Chart,
			color:     math3d.Vec4{X: pal.ChartRGB[0], Y: pal.ChartRGB[1], Z: pal.ChartRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.00,
		},
		{
			name:        "beacon_glow",
			builder:     &bs.BeaconGlow,
			color:       math3d.Vec4{X: pal.GlowRGB[0], Y: pal.GlowRGB[1], Z: pal.GlowRGB[2], W: 0.42},
			roughness:   0.08,
			metallic:    0.04,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
			emissive: math3d.Vec3{
				X: pal.GlowRGB[0] * pal.GlowGain,
				Y: pal.GlowRGB[1] * pal.GlowGain,
				Z: pal.GlowRGB[2] * pal.GlowGain,
			},
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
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
			return nil, scenemarina.LighthouseReport{}, fmt.Errorf("scene: lighthouse %s %s tangents: %w", norm.Preset, sl.name, err)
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

		mat := scenemodel.Material{
			Name:         sl.name,
			BaseColor:    sl.color,
			Roughness:    sl.roughness,
			Metallic:     sl.metallic,
			Emissive:     sl.emissive,
			Transmission: sl.transmission,
			IOR:          sl.ior,
			AlphaMode:    sl.alphaMode,
			DoubleSided:  sl.doubleSided,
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
		return nil, scenemarina.LighthouseReport{}, fmt.Errorf("scene: lighthouse %q produced no geometry", norm.Preset)
	}

	nodeName := "lighthouse_" + strings.ReplaceAll(norm.Preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, scenemarina.LighthouseReport{}, err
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

	report := scenemarina.LighthouseReport{
		Type:        norm.Preset,
		Style:       norm.Style,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Seed:        norm.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}
