package scenebankgen

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// -----------------------------------------------------------------------------
// BuildBank: Public entry point
// -----------------------------------------------------------------------------

// BuildBank generates a deterministic procedural grand bank & vault prop asset
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildBank(opts scenemarina.BankOptions) (*scenemodel.Built, scenemarina.BankReport, error) {
	norm, err := scenemarina.BnkvResolveOptions(opts)
	if err != nil {
		return nil, scenemarina.BankReport{}, err
	}

	rng := scenemarina.BnkvNewRNG(norm.Seed)
	var bs scenemarina.BnkvBuilderSet

	switch norm.Preset {
	case scenemarina.BankTypeVaultDoor:
		scenemarina.BnkvBuildVaultDoor(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.BankTypeTellerCage:
		scenemarina.BnkvBuildTellerCage(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.BankTypeDepositBoxWall:
		scenemarina.BnkvBuildDepositBoxWall(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.BankTypeBullionCart:
		scenemarina.BnkvBuildBullionCart(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.BankTypeCheckDesk:
		scenemarina.BnkvBuildCheckDesk(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.BankTypeStanchionRope:
		scenemarina.BnkvBuildStanchionRope(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.BankTypeSecurityConsole:
		scenemarina.BnkvBuildSecurityConsole(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	case scenemarina.BankTypeGrandBankVault:
		scenemarina.BnkvBuildGrandBankVault(&bs, norm.DefDims.Width, norm.DefDims.Depth, norm.DefDims.Height, rng)
	}

	sx := norm.Width / norm.DefDims.Width
	sy := norm.Height / norm.DefDims.Height
	sz := norm.Depth / norm.DefDims.Depth

	minY, _ := scenemarina.BnkvSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.Palette
	type bnkvSlot struct {
		name         string
		builder      *scenemarina.BnkvMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []bnkvSlot{
		{
			name:      "vault_steel",
			builder:   &bs.Steel,
			color:     math3d.Vec4{X: pal.SteelRGB[0], Y: pal.SteelRGB[1], Z: pal.SteelRGB[2], W: 1.0},
			roughness: pal.SteelRough,
			metallic:  0.90,
		},
		{
			name:      "polished_chrome",
			builder:   &bs.Chrome,
			color:     math3d.Vec4{X: pal.ChromeRGB[0], Y: pal.ChromeRGB[1], Z: pal.ChromeRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.98,
		},
		{
			name:      "bullion_gold",
			builder:   &bs.Gold,
			color:     math3d.Vec4{X: pal.GoldRGB[0], Y: pal.GoldRGB[1], Z: pal.GoldRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.98,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.Brass,
			color:     math3d.Vec4{X: pal.BrassRGB[0], Y: pal.BrassRGB[1], Z: pal.BrassRGB[2], W: 1.0},
			roughness: pal.BrassRough,
			metallic:  0.92,
		},
		{
			name:      "veined_marble",
			builder:   &bs.Marble,
			color:     math3d.Vec4{X: pal.MarbleRGB[0], Y: pal.MarbleRGB[1], Z: pal.MarbleRGB[2], W: 1.0},
			roughness: pal.MarbleRough,
			metallic:  0.04,
		},
		{
			name:      "dark_mahogany",
			builder:   &bs.Mahogany,
			color:     math3d.Vec4{X: pal.MahoganyRGB[0], Y: pal.MahoganyRGB[1], Z: pal.MahoganyRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.02,
		},
		{
			name:      "velvet_rope",
			builder:   &bs.Velvet,
			color:     math3d.Vec4{X: pal.VelvetRGB[0], Y: pal.VelvetRGB[1], Z: pal.VelvetRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:         "armored_glass",
			builder:      &bs.Glass,
			color:        math3d.Vec4{X: pal.GlassRGB[0], Y: pal.GlassRGB[1], Z: pal.GlassRGB[2], W: 0.36},
			roughness:    0.06,
			metallic:     0.06,
			transmission: 0.82,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "dark_rubber",
			builder:   &bs.Rubber,
			color:     math3d.Vec4{X: pal.RubberRGB[0], Y: pal.RubberRGB[1], Z: pal.RubberRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.02,
		},
		{
			name:      "vault_concrete",
			builder:   &bs.Concrete,
			color:     math3d.Vec4{X: pal.ConcreteRGB[0], Y: pal.ConcreteRGB[1], Z: pal.ConcreteRGB[2], W: 1.0},
			roughness: 0.72,
			metallic:  0.08,
		},
		{
			name:      "security_green",
			builder:   &bs.SecGreen,
			color:     math3d.Vec4{X: pal.SecGreenRGB[0], Y: pal.SecGreenRGB[1], Z: pal.SecGreenRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.SecGreenRGB[0] * pal.SecGreenGain,
				Y: pal.SecGreenRGB[1] * pal.SecGreenGain,
				Z: pal.SecGreenRGB[2] * pal.SecGreenGain,
			},
		},
		{
			name:      "security_red",
			builder:   &bs.SecRed,
			color:     math3d.Vec4{X: pal.SecRedRGB[0], Y: pal.SecRedRGB[1], Z: pal.SecRedRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.SecRedRGB[0] * pal.SecRedGain,
				Y: pal.SecRedRGB[1] * pal.SecRedGain,
				Z: pal.SecRedRGB[2] * pal.SecRedGain,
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
			Indices:   sl.builder.Idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, scenemarina.BankReport{}, fmt.Errorf("scene: bank %s %s tangents: %w", norm.Preset, sl.name, err)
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
		return nil, scenemarina.BankReport{}, fmt.Errorf("scene: bank %q produced no geometry", norm.Preset)
	}

	nodeName := "bank_" + strings.ReplaceAll(norm.Preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, scenemarina.BankReport{}, err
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

	report := scenemarina.BankReport{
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
