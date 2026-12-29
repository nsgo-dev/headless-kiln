package scenespline

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildHairCardsFromGuides grows game hair cards along guide curves rooted on the default head or a custom head mesh, optionally as interpolated or simple child strands with clump, roughness, kink and length variation.
func BuildHairCardsFromGuides(spec scenescatter.HairGuideSpec) (*sceneclothedit1.Scene, scenescatter.HairCardStats, scenescatter.HairGuideStats, error) {
	norm, err := scenescatter.NormalizeHairGuideSpec(spec)
	if err != nil {
		return nil, scenescatter.HairCardStats{}, scenescatter.HairGuideStats{}, err
	}
	baseColor, err := scenescatter.ParseCurveColor(norm.Color)
	if err != nil {
		return nil, scenescatter.HairCardStats{}, scenescatter.HairGuideStats{}, diag.Usagef("-color: %v", err)
	}
	var scalp *scenescatter.ScalpSurface
	if strings.TrimSpace(norm.HeadPath) != "" {
		if scalp, err = newCustomScalp(norm.HeadPath); err != nil {
			return nil, scenescatter.HairCardStats{}, scenescatter.HairGuideStats{}, err
		}
	} else {
		scalp = scenescatter.NewDefaultScalp()
	}
	if norm.ChildRadius == 0 {
		norm.ChildRadius = 0.25 * scalp.MeanR
	}
	width := norm.Width
	if width == 0 {
		width = 0.3 * scalp.MeanR
	}

	guides, err := scenescatter.PrepareHairGuides(norm.Guides, norm.Segments, scalp)
	if err != nil {
		return nil, scenescatter.HairCardStats{}, scenescatter.HairGuideStats{}, err
	}
	strands := scenescatter.GrowHairGuideStrands(norm, guides, scalp)

	const acrossVerts = 3
	totalVerts := len(strands) * (norm.Segments + 1) * acrossVerts
	positions := make([]math3d.Vec3, 0, totalVerts)
	normals := make([]math3d.Vec3, 0, totalVerts)
	uvs := make([]math3d.Vec2, 0, totalVerts)
	vcolors := make([]math3d.Vec4, 0, totalVerts)
	indices := make([]uint32, 0, len(strands)*norm.Segments*(acrossVerts-1)*6)
	boundsMin := scenecore2.Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := scenecore2.Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	groom := &scenescatter.HairGroom{Strands: make([]scenescatter.HairStrand, 0, len(strands))}
	for i, s := range strands {
		groom.Strands = append(groom.Strands, scenescatter.NewHairStrand(s.Spine, width, 0.1, scalp.Center))
		plan := scenescatter.StrandPlan{RootPos: s.Spine[0], RootNormal: s.Normal}
		if len(strands) > 1 {
			plan.StrandID = float64(i) / float64(len(strands)-1)
		}
		scenescatter.EmitHairRibbon(s.Spine, plan, scalp, width, 0.1, &positions, &normals, &uvs, &vcolors, &indices, &boundsMin, &boundsMax)
	}

	mesh := render3d.Mesh{Positions: positions, Normals: normals, UVs: uvs, Indices: indices, LinearColors: vcolors}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, scenescatter.HairCardStats{}, scenescatter.HairGuideStats{}, fmt.Errorf("scene: haircard tangents: %w", err)
	}
	mat := scenemodel.Material{BaseColor: baseColor, Roughness: scenescatter.DefaultHairCardRoughness, DoubleSided: true}

	nodeName := norm.Name
	if nodeName == "" {
		nodeName = "hair_guides"
	}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, scenescatter.HairCardStats{}, scenescatter.HairGuideStats{}, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1, Material: mat, VertexColors: vcolors}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	if norm.Children > 0 {
		for _, g := range guides.Points {
			groom.Guides = append(groom.Guides, scenescatter.NewHairStrand(g, width, 0.1, scalp.Center))
		}
	}
	sc := &sceneclothedit1.Scene{Path: nodeName + ".glb", Built: built, MaterialNames: map[uint32]string{1: nodeName + "_mat"}, InternalHairGroom: groom}

	meanLen := 0.0
	for _, l := range guides.Lengths {
		meanLen += l
	}
	meanLen /= float64(len(guides.Lengths))
	stats := scenescatter.HairCardStats{
		Mode:            scenescatter.HairCardModeCards,
		Style:           scenescatter.HairGuideStyle,
		CustomHead:      scalp.Custom,
		Strands:         len(strands),
		Segments:        norm.Segments,
		Width:           scenescatter.Round6(width),
		Length:          scenescatter.Round6(meanLen),
		Seed:            norm.Seed,
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Bounds:          scenecore4.Box{Min: scenescatter.RoundVec(boundsMin), Max: scenescatter.RoundVec(boundsMax)},
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(mesh.LinearColors) == len(mesh.Positions),
		DoubleSided:     mat.DoubleSided,
	}
	gstats := scenescatter.HairGuideStats{
		Guides:       len(guides.Points),
		Children:     norm.Children,
		Clump:        scenescatter.Round6(norm.Clump),
		Roughness:    scenescatter.Round6(norm.Roughness),
		Kink:         scenescatter.Round6(norm.Kink),
		LengthRandom: scenescatter.Round6(norm.LengthRandom),
		MaxRootSnap:  scenescatter.Round6(guides.MaxSnap),
	}
	if norm.Children > 0 {
		gstats.ChildMode = norm.ChildMode
		gstats.ChildRadius = scenescatter.Round6(norm.ChildRadius)
		gstats.KinkFrequency = scenescatter.Round6(norm.KinkFrequency)
	}
	return sc, stats, gstats, nil
}
