package authornormal

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func nxferMakeBuilt(name string, mesh render3d.Mesh, withAttrs bool) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	root.AddChild(node)
	part := scenemodel.Part{
		Mesh: nxferCloneMesh(mesh),
	}
	var skin *scenemodel.Skin
	if withAttrs {
		n := len(part.Mesh.Positions)
		part.VertexColors = make([]math3d.Vec4, n)
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			part.VertexColors[i] = math3d.Vec4{X: 0.2, Y: 0.8, Z: 0.3, W: 1.0}
			joints[i] = [4]uint16{0, 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
		}
		part.Skin = &scenemodel.PartSkin{
			Joints:  joints,
			Weights: weights,
		}
		jNode := scene3d.NewNode("joint0")
		root.AddChild(jNode)
		skin = &scenemodel.Skin{
			Joints:      []*scene3d.Node{jNode},
			InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
		}
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: name,
				Skin:   skin,
				Parts:  []scenemodel.Part{part},
			},
		},
	}
	if skin != nil {
		b.Skins = []*scenemodel.Skin{skin}
	}
	return b
}

func TestNormalTransferNearestSurface(t *testing.T) {
	sphere := makeTestUVSphere(1.0, 24, 32)
	cube := makeShrinkwrapCube(0.8, 4)

	out, rep, err := NormalTransferMesh(cube, &sphere, NormalTransferOptions{
		Mode: NormalTransferNearestSurface,
	})
	if err != nil {
		t.Fatalf("NormalTransferMesh nearest-surface: %v", err)
	}
	if rep.Mode != string(NormalTransferNearestSurface) {
		t.Fatalf("mode = %q, want %q", rep.Mode, NormalTransferNearestSurface)
	}
	if rep.VerticesTotal != len(cube.Positions) || rep.VerticesTransferred != len(cube.Positions) || rep.VerticesSkipped != 0 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.MeanAngleDeltaDeg <= 5.0 {
		t.Fatalf("expected meanAngleDeltaDeg > 5, got %.3f", rep.MeanAngleDeltaDeg)
	}
	if len(out.Tangents) != len(out.Positions) {
		t.Fatalf("expected recalculated tangents (%d), got %d", len(out.Positions), len(out.Tangents))
	}

	// Every cube vertex normal should closely align radially with the enclosing sphere normal.
	for i, pos := range out.Positions {
		radial := nxferNorm3([3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}, [3]float64{0, 1, 0})
		nm := out.Normals[i]
		got := nxferNorm3([3]float64{float64(nm.X), float64(nm.Y), float64(nm.Z)}, [3]float64{0, 1, 0})
		dot := nxferDot3(radial, got)
		if dot <= 0.95 {
			t.Fatalf("vertex %d: dot(normal, radial) = %.4f, want > 0.95 (pos=%v, norm=%v)", i, dot, pos, nm)
		}
	}
}

func TestNormalTransferNearestVertexAndMaxDist(t *testing.T) {
	// Proxy has two vertices at (0,0,0) with normal (0,1,0) and (1,0,0) with normal (1,0,0).
	proxy := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 1},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 1, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 1},
		},
		Indices: []uint32{0, 1, 2},
	}

	// Target has two near vertices and one distant vertex at X=10.
	target := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0.05, Y: 0, Z: 0},
			{X: 0.95, Y: 0, Z: 0},
			{X: 10.0, Y: 0, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: -1},
			{X: 0, Y: 0, Z: -1},
			{X: 0, Y: -1, Z: 0},
		},
		Indices: []uint32{0, 1, 2},
	}

	out, rep, err := NormalTransferMesh(target, &proxy, NormalTransferOptions{
		Mode:              NormalTransferNearestVertex,
		MaxDist:           0.5,
		RecalcTangents:    false,
		RecalcTangentsSet: true,
	})
	if err != nil {
		t.Fatalf("NormalTransferMesh nearest-vertex: %v", err)
	}
	if rep.VerticesTotal != 3 || rep.VerticesTransferred != 2 || rep.VerticesSkipped != 1 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if math.Abs(float64(out.Normals[0].Y)-1.0) > 1e-5 {
		t.Fatalf("v0 normal = %v, want (0,1,0)", out.Normals[0])
	}
	if math.Abs(float64(out.Normals[1].X)-1.0) > 1e-5 {
		t.Fatalf("v1 normal = %v, want (1,0,0)", out.Normals[1])
	}
	// v2 was farther than max-dist 0.5 and must retain its original normal (0,-1,0).
	if math.Abs(float64(out.Normals[2].Y)+1.0) > 1e-5 {
		t.Fatalf("v2 skipped normal = %v, want original (0,-1,0)", out.Normals[2])
	}
}

func TestNormalTransferRadial(t *testing.T) {
	cube := makeShrinkwrapCube(1.0, 2)

	out, rep, err := NormalTransferMesh(cube, nil, NormalTransferOptions{
		Mode: NormalTransferRadial,
	})
	if err != nil {
		t.Fatalf("NormalTransferMesh radial: %v", err)
	}
	if rep.Mode != string(NormalTransferRadial) || rep.VerticesTransferred != len(cube.Positions) || rep.VerticesSkipped != 0 {
		t.Fatalf("unexpected radial report: %+v", rep)
	}

	for i, pos := range out.Positions {
		expected := nxferNorm3([3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}, [3]float64{0, 1, 0})
		nm := out.Normals[i]
		got := [3]float64{float64(nm.X), float64(nm.Y), float64(nm.Z)}
		dot := nxferDot3(expected, got)
		if dot <= 0.999 {
			t.Fatalf("vertex %d: dot(N, normalize(P-C)) = %.6f, want > 0.999", i, dot)
		}
	}

	// Custom center override.
	customCenter := [3]float64{0, -2, 0}
	outCustom, _, err := NormalTransferMesh(cube, nil, NormalTransferOptions{
		Mode:      NormalTransferRadial,
		Center:    customCenter,
		CenterSet: true,
	})
	if err != nil {
		t.Fatalf("NormalTransferMesh radial custom center: %v", err)
	}
	for i, pos := range outCustom.Positions {
		dir := [3]float64{float64(pos.X) - customCenter[0], float64(pos.Y) - customCenter[1], float64(pos.Z) - customCenter[2]}
		expected := nxferNorm3(dir, [3]float64{0, 1, 0})
		nm := outCustom.Normals[i]
		dot := nxferDot3(expected, [3]float64{float64(nm.X), float64(nm.Y), float64(nm.Z)})
		if dot <= 0.999 {
			t.Fatalf("custom center vertex %d: dot = %.6f, want > 0.999", i, dot)
		}
	}
}

func TestNormalTransferHemisphere(t *testing.T) {
	cube := makeShrinkwrapCube(1.0, 2)

	out, rep, err := NormalTransferMesh(cube, nil, NormalTransferOptions{
		Mode:      NormalTransferHemisphere,
		UpBias:    0.35,
		UpBiasSet: true,
	})
	if err != nil {
		t.Fatalf("NormalTransferMesh hemisphere: %v", err)
	}
	if rep.Mode != string(NormalTransferHemisphere) || rep.VerticesTransferred != len(cube.Positions) {
		t.Fatalf("unexpected hemisphere report: %+v", rep)
	}
	for i, nm := range out.Normals {
		if nm.Y <= 0 {
			t.Fatalf("vertex %d: hemisphere normal Y = %.6f, want > 0 (normal=%v)", i, nm.Y, nm)
		}
		l := math.Sqrt(float64(nm.X)*float64(nm.X) + float64(nm.Y)*float64(nm.Y) + float64(nm.Z)*float64(nm.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("vertex %d: non-unit normal length %.6f", i, l)
		}
	}
}

func TestNormalTransferBlend(t *testing.T) {
	cube := makeShrinkwrapCube(1.0, 2)

	_, repFull, err := NormalTransferMesh(cube, nil, NormalTransferOptions{
		Mode:     NormalTransferRadial,
		Blend:    1.0,
		BlendSet: true,
	})
	if err != nil {
		t.Fatalf("blend 1.0: %v", err)
	}
	_, repHalf, err := NormalTransferMesh(cube, nil, NormalTransferOptions{
		Mode:     NormalTransferRadial,
		Blend:    0.5,
		BlendSet: true,
	})
	if err != nil {
		t.Fatalf("blend 0.5: %v", err)
	}

	if repFull.MeanAngleDeltaDeg <= 5.0 {
		t.Fatalf("expected non-trivial full angle delta, got %.3f", repFull.MeanAngleDeltaDeg)
	}
	ratio := repHalf.MeanAngleDeltaDeg / repFull.MeanAngleDeltaDeg
	if math.Abs(ratio-0.5) > 0.02 {
		t.Fatalf("blend 0.5 / blend 1.0 mean angle ratio = %.4f (half=%.3f, full=%.3f), want ~0.5",
			ratio, repHalf.MeanAngleDeltaDeg, repFull.MeanAngleDeltaDeg)
	}
}

func TestNormalTransferGLBRoundTripAndDeterminism(t *testing.T) {
	sphere := makeTestUVSphere(1.2, 16, 24)
	cube := makeShrinkwrapCube(0.8, 3)

	b1 := nxferMakeBuilt("cube", cube, true)
	b2 := nxferMakeBuilt("cube", cube, true)
	srcBuilt := nxferMakeBuilt("sphere", sphere, false)

	opts := NormalTransferOptions{
		Mode:              NormalTransferNearestSurface,
		Blend:             1.0,
		BlendSet:          true,
		RecalcTangents:    true,
		RecalcTangentsSet: true,
	}

	rep1, err := NormalTransferBuilt(b1, srcBuilt, opts)
	if err != nil {
		t.Fatalf("NormalTransferBuilt 1: %v", err)
	}
	rep2, err := NormalTransferBuilt(b2, srcBuilt, opts)
	if err != nil {
		t.Fatalf("NormalTransferBuilt 2: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("non-deterministic reports:\n1=%+v\n2=%+v", rep1, rep2)
	}

	// Verify positions, UVs, vertex colors, and skinning are preserved.
	p1 := b1.Drawables[0].Parts[0]
	if len(p1.Mesh.Positions) != len(cube.Positions) {
		t.Fatalf("positions count changed: got %d, want %d", len(p1.Mesh.Positions), len(cube.Positions))
	}
	for i := range cube.Positions {
		if p1.Mesh.Positions[i] != cube.Positions[i] {
			t.Fatalf("position %d mutated: got %v, want %v", i, p1.Mesh.Positions[i], cube.Positions[i])
		}
	}
	if len(p1.Mesh.UVs) != len(cube.UVs) {
		t.Fatalf("UVs lost: got %d, want %d", len(p1.Mesh.UVs), len(cube.UVs))
	}
	if len(p1.VertexColors) != len(cube.Positions) {
		t.Fatalf("VertexColors lost: got %d, want %d", len(p1.VertexColors), len(cube.Positions))
	}
	if p1.Skin == nil || len(p1.Skin.Joints) != len(cube.Positions) || len(p1.Skin.Weights) != len(cube.Positions) {
		t.Fatalf("Skin lost or mismatched")
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(glb1), len(glb2))
	}

	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("reloaded GLB has no mesh primitives")
	}
}
