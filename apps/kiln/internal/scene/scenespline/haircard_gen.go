package scenespline

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenehaircardgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func newCustomScalp(headPath string) (*scenescatter.ScalpSurface, error) {
	verts, tris, err := sceneclothedit3.LoadMeshTriangles(headPath)
	if err != nil {
		return nil, fmt.Errorf("scene: load head mesh %q: %w", headPath, err)
	}
	return scenehaircardgen.NewScalpFromTriangles(verts, tris)
}

// BuildHairCards generates layered, curved, tapered game hair-card ribbons draped cleanly over the default head ellipsoid or a custom head mesh (-head) via surfaceBVH. Each vertex colour holds the shader masks (root-to-tip t, strand ID, root AO), not a colour; export with ExportHairGLB, which moves them to HairMaskAttribute.
func BuildHairCards(spec scenescatter.HairCardSpec) (*sceneclothedit1.Scene, scenescatter.HairCardStats, error) {
	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = scenescatter.HairStyleBob
	}
	defs, err := scenescatter.HairStyleDefaults(style)
	if err != nil {
		return nil, scenescatter.HairCardStats{}, err
	}

	strands := spec.Strands
	if strands == 0 {
		strands = scenescatter.DefaultHairCardStrands
	}
	if strands < 1 || strands > scenescatter.MaxHairCardStrands {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: strands must be between 1 and %d, got %d", scenescatter.MaxHairCardStrands, strands)
	}

	segments := spec.Segments
	if segments == 0 {
		segments = scenescatter.DefaultHairCardSegments
	}
	if segments < scenescatter.MinHairCardSegments || segments > scenescatter.MaxHairCardSegments {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: segments must be between %d and %d, got %d", scenescatter.MinHairCardSegments, scenescatter.MaxHairCardSegments, segments)
	}

	if math.IsNaN(spec.Width) || math.IsInf(spec.Width, 0) || spec.Width < 0 {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: width must be finite and >= 0, got %v", spec.Width)
	}
	if math.IsNaN(spec.Length) || math.IsInf(spec.Length, 0) || spec.Length < 0 {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: length must be finite and >= 0, got %v", spec.Length)
	}

	curl := defs.Curl
	if spec.Curl != nil {
		curl = *spec.Curl
	}
	if math.IsNaN(curl) || math.IsInf(curl, 0) || curl < 0 {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: curl must be finite and >= 0, got %v", curl)
	}

	gravity := defs.Gravity
	if spec.Gravity != nil {
		gravity = *spec.Gravity
	}
	if math.IsNaN(gravity) || math.IsInf(gravity, 0) {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: gravity must be finite, got %v", gravity)
	}

	tiles := spec.AtlasTiles
	if tiles < 0 || tiles > scenescatter.MaxHairCardAtlasTiles {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: atlas tiles must be between 0 and %d, got %d", scenescatter.MaxHairCardAtlasTiles, tiles)
	}
	atlasPath := strings.TrimSpace(spec.AtlasPath)
	colorStr := spec.Color
	if colorStr == "" {
		colorStr = scenescatter.DefaultHairCardColor
		if atlasPath != "" {
			colorStr = "#ffffff"
		}
	}
	baseColor, err := scenescatter.ParseCurveColor(colorStr)
	if err != nil {
		return nil, scenescatter.HairCardStats{}, diag.Usagef("-color: %v", err)
	}

	var scalp *scenescatter.ScalpSurface
	if strings.TrimSpace(spec.HeadPath) != "" {
		scalp, err = newCustomScalp(spec.HeadPath)
		if err != nil {
			return nil, scenescatter.HairCardStats{}, err
		}
	} else {
		scalp = scenescatter.NewDefaultScalp()
	}

	width := spec.Width
	if width == 0 {
		width = scalp.MeanR * defs.WidthRatio
	}
	length := spec.Length
	if length == 0 {
		length = scalp.MeanR * defs.LengthRatio
	}

	rng := scenescatter.NewHairRNG(spec.Seed)
	plans := scenescatter.PlanHairStrands(style, strands, scalp, rng)

	const acrossVerts = 3 // left, arched center, right
	nRings := segments + 1
	totalVerts := len(plans) * nRings * acrossVerts
	totalTris := len(plans) * segments * (acrossVerts - 1) * 2

	positions := make([]math3d.Vec3, 0, totalVerts)
	normals := make([]math3d.Vec3, 0, totalVerts)
	uvs := make([]math3d.Vec2, 0, totalVerts)
	vcolors := make([]math3d.Vec4, 0, totalVerts)
	indices := make([]uint32, 0, totalTris*3)

	boundsMin := scenecore2.Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := scenecore2.Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	groom := &scenescatter.HairGroom{Strands: make([]scenescatter.HairStrand, 0, len(plans))}
	for _, plan := range plans {
		spine := scenescatter.TraceHairStrand(plan, style, scalp, length*plan.LengthScale, segments, curl, gravity, rng)
		groom.Strands = append(groom.Strands, scenescatter.NewHairStrand(spine, width*plan.WidthScale, defs.TipTaper, scalp.Center))
		scenescatter.EmitHairRibbon(
			spine, plan, scalp, width*plan.WidthScale, defs.TipTaper,
			&positions, &normals, &uvs, &vcolors, &indices,
			&boundsMin, &boundsMax,
		)
	}

	var tileStrands []int
	if tiles > 1 {
		// Every strand emits nRings*acrossVerts vertices in plan order; its random strandID picks the tile, so the seed decides the layout.
		tileStrands = make([]int, tiles)
		per := nRings * acrossVerts
		for i, plan := range plans {
			tile := min(tiles-1, int(plan.StrandID*float64(tiles)))
			tileStrands[tile]++
			for v := i * per; v < (i+1)*per; v++ {
				uvs[v].X = (float32(tile) + uvs[v].X) / float32(tiles)
			}
		}
	}

	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: vcolors,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: haircard tangents: %w", err)
	}

	mat := scenemodel.Material{
		BaseColor:   baseColor,
		Roughness:   scenescatter.DefaultHairCardRoughness,
		Metallic:    0,
		DoubleSided: true,
	}
	if atlasPath != "" {
		tex, err := scenelod.LoadTextureFile(atlasPath)
		if err != nil {
			return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: hair atlas: %w", err)
		}
		// Clamp, so the outer tiles do not wrap into each other at U 0 and 1.
		tex.Sampler = render3d.SamplerLinearClamp()
		mat.BaseColorTexture = tex
		mat.AlphaMode = render3d.AlphaMask
		mat.AlphaCutoff = 0.5
	}

	nodeName := spec.Name
	if nodeName == "" {
		nodeName = "hair_" + style
	}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, scenescatter.HairCardStats{}, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	sc := &sceneclothedit1.Scene{
		Path:              nodeName + ".glb",
		Built:             built,
		MaterialNames:     map[uint32]string{1: nodeName + "_mat"},
		InternalHairGroom: groom,
	}
	stats := scenescatter.HairCardStats{
		Mode:            scenescatter.HairCardModeCards,
		Style:           style,
		CustomHead:      scalp.Custom,
		Strands:         len(plans),
		Segments:        segments,
		Width:           scenescatter.Round6(width),
		Length:          scenescatter.Round6(length),
		Curl:            scenescatter.Round6(curl),
		Gravity:         scenescatter.Round6(gravity),
		Seed:            spec.Seed,
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Bounds:          scenecore4.Box{Min: scenescatter.RoundVec(boundsMin), Max: scenescatter.RoundVec(boundsMax)},
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(mesh.LinearColors) == len(mesh.Positions),
		DoubleSided:     mat.DoubleSided,
		TileStrands:     tileStrands,
		Atlas:           atlasPath,
	}
	if tiles > 1 {
		stats.AtlasTiles = tiles
	}
	return sc, stats, nil
}
