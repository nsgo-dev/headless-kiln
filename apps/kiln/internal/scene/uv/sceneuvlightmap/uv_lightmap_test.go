package sceneuvlightmap

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// makeWeldedBoxMesh builds an 8-vertex shared-corner cube so UV2 Smart charting
// must split vertices along every 90-degree seam.
func makeWeldedBoxMesh() render3d.Mesh {
	positions := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: 0.5, Z: 0.5},
		{X: -0.5, Y: 0.5, Z: 0.5},
	}
	normals := make([]math3d.Vec3, 8)
	tangents := make([]math3d.Vec4, 8)
	uvs := make([]math3d.Vec2, 8)
	colors := make([]core.Color, 8)
	linColors := make([]math3d.Vec4, 8)
	for i, p := range positions {
		n := p.Norm()
		normals[i] = n
		tangents[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
		uvs[i] = math3d.Vec2{X: float32(i) * 0.25, Y: float32(i%3) * 0.5}
		colors[i] = core.RGBA(uint32(0x204060+i*0x111111), 1.0)
		linColors[i] = math3d.Vec4{X: float32(i) * 0.1, Y: 0.5, Z: 1.0 - float32(i)*0.1, W: 1}
	}
	indices := []uint32{
		// +Z
		4, 5, 6, 4, 6, 7,
		// -Z
		1, 0, 3, 1, 3, 2,
		// +X
		5, 1, 2, 5, 2, 6,
		// -X
		0, 4, 7, 0, 7, 3,
		// +Y
		7, 6, 2, 7, 2, 3,
		// -Y
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		Tangents:     tangents,
		UVs:          uvs,
		Colors:       colors,
		LinearColors: linColors,
		Indices:      indices,
	}
}

func TestUV2GenerateSeamSplitPreservesAllAttributes(t *testing.T) {
	orig := makeWeldedBoxMesh()
	nOrig := len(orig.Positions)

	vcols := make([]math3d.Vec4, nOrig)
	joints := make([][4]uint16, nOrig)
	weights := make([]math3d.Vec4, nOrig)
	morphPos := make([]math3d.Vec3, nOrig)
	morphNorm := make([]math3d.Vec3, nOrig)
	for i := range nOrig {
		vcols[i] = math3d.Vec4{X: float32(i) * 0.1, Y: 0.25, Z: 0.75, W: 1}
		joints[i] = [4]uint16{uint16(i % 2), uint16((i + 1) % 2), 0, 0}
		weights[i] = math3d.Vec4{X: 0.7, Y: 0.3, Z: 0, W: 0}
		morphPos[i] = math3d.Vec3{X: float32(i) * 0.01, Y: 0.02, Z: -0.01}
		morphNorm[i] = math3d.Vec3{X: 0, Y: 0.1, Z: 0}
	}

	node := scene3d.NewNode("welded")
	joint0 := scene3d.NewNode("j0")
	joint1 := scene3d.NewNode("j1")
	skin := &scenemodel.Skin{
		Joints:      []*scene3d.Node{joint0, joint1},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()},
	}
	d := &scenemodel.Drawable{
		Object: "welded",
		Node:   node,
		Skin:   skin,
		Parts: []scenemodel.Part{{
			Mesh:         scenecore2.CloneMesh(orig),
			VertexColors: append([]math3d.Vec4(nil), vcols...),
			Skin: &scenemodel.PartSkin{
				Joints:  append([][4]uint16(nil), joints...),
				Weights: append([]math3d.Vec4(nil), weights...),
			},
		}},
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{
		Name:      "puff",
		Positions: append([]math3d.Vec3(nil), morphPos...),
		Normals:   append([]math3d.Vec3(nil), morphNorm...),
	}}); err != nil {
		t.Fatalf("SetMorphTargets: %v", err)
	}
	b := &scenemodel.Built{
		Objects:   map[string]*scene3d.Node{"welded": node},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
	}

	rep, err := GenerateBuiltUV2(b, "", UV2GenerateOptions{Size: 512, Margin: 4, AngleLimit: 66})
	if err != nil {
		t.Fatalf("GenerateBuiltUV2 welded: %v", err)
	}
	if rep.Charts != 6 {
		t.Errorf("charts = %d, want 6", rep.Charts)
	}

	p := &d.Parts[0]
	m := p.Mesh
	if len(m.Positions) != 24 {
		t.Fatalf("expected 8 welded vertices to split into 24 across 6 face seams, got %d", len(m.Positions))
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("split mesh invalid: %v", err)
	}
	if len(p.VertexColors) != len(m.Positions) {
		t.Fatalf("VertexColors len = %d, want %d", len(p.VertexColors), len(m.Positions))
	}
	if len(p.Skin.Joints) != len(m.Positions) || len(p.Skin.Weights) != len(m.Positions) {
		t.Fatalf("Skin len = %d/%d, want %d", len(p.Skin.Joints), len(p.Skin.Weights), len(m.Positions))
	}
	mts := d.MorphTargets(0)
	if len(mts) != 1 || len(mts[0].Positions) != len(m.Positions) || len(mts[0].Normals) != len(m.Positions) {
		t.Fatalf("MorphTargets not expanded properly: %+v", mts)
	}

	// Every triangle corner must carry the exact original vertex attributes.
	triCount := len(orig.Indices) / 3
	for ti := range triCount {
		for k := range 3 {
			src := int(orig.Indices[ti*3+k])
			dst := int(m.Indices[ti*3+k])
			if m.Positions[dst] != orig.Positions[src] {
				t.Fatalf("tri %d corner %d pos mismatch", ti, k)
			}
			if m.Normals[dst] != orig.Normals[src] {
				t.Fatalf("tri %d corner %d normal mismatch", ti, k)
			}
			if m.Tangents[dst] != orig.Tangents[src] {
				t.Fatalf("tri %d corner %d tangent mismatch", ti, k)
			}
			if m.UVs[dst] != orig.UVs[src] {
				t.Fatalf("tri %d corner %d UV0 mismatch", ti, k)
			}
			if m.Colors[dst] != orig.Colors[src] {
				t.Fatalf("tri %d corner %d Color mismatch", ti, k)
			}
			if m.LinearColors[dst] != orig.LinearColors[src] {
				t.Fatalf("tri %d corner %d LinearColor mismatch", ti, k)
			}
			if p.VertexColors[dst] != vcols[src] {
				t.Fatalf("tri %d corner %d VertexColor mismatch", ti, k)
			}
			if p.Skin.Joints[dst] != joints[src] || p.Skin.Weights[dst] != weights[src] {
				t.Fatalf("tri %d corner %d Skin mismatch", ti, k)
			}
			if mts[0].Positions[dst] != morphPos[src] || mts[0].Normals[dst] != morphNorm[src] {
				t.Fatalf("tri %d corner %d MorphTarget mismatch", ti, k)
			}
		}
	}
}
