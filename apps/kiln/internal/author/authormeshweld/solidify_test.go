package authormeshweld

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeSolidifyFlatPlane() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: -0.5},
			{X: -0.5, Y: 0, Z: 0.5},
			{X: 0.5, Y: 0, Z: 0.5},
			{X: 0.5, Y: 0, Z: -0.5},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func solidSignedVolume(m render3d.Mesh) float64 {
	var vol6 float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a := m.Positions[m.Indices[i]]
		b := m.Positions[m.Indices[i+1]]
		c := m.Positions[m.Indices[i+2]]
		ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
		bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
		cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
		vol6 += ax*(by*cz-bz*cy) + ay*(bz*cx-bx*cz) + az*(bx*cy-by*cx)
	}
	return vol6 / 6.0
}

func TestSolidifyFlatPlaneOffsetsAndVolume(t *testing.T) {
	plane := makeSolidifyFlatPlane()

	// Default offset = -1 extrudes inward: y in [-0.1, 0.0], positive signed volume ~ 0.1 m^3.
	opts := authorsolidify.DefaultSolidifyOptions()
	opts.Thickness = 0.1
	opts.Offset = -1.0

	out, rep, err := authorsolidify.SolidifyMesh(plane, opts)
	if err != nil {
		t.Fatalf("SolidifyMesh(-1): %v", err)
	}
	if rep.VerticesBefore != 4 || rep.TrianglesBefore != 2 {
		t.Fatalf("before = (%d verts, %d tris), want (4, 2)", rep.VerticesBefore, rep.TrianglesBefore)
	}
	if rep.BoundaryEdges != 4 || rep.RimQuads != 4 {
		t.Fatalf("boundary=%d rimQuads=%d, want 4 and 4", rep.BoundaryEdges, rep.RimQuads)
	}
	if rep.TrianglesAfter != 12 {
		t.Fatalf("trianglesAfter = %d, want 12 (2 outer + 2 inner + 8 rim)", rep.TrianglesAfter)
	}
	if math.Abs(rep.Bounds.Min[1]-(-0.1)) > 1e-5 || math.Abs(rep.Bounds.Max[1]-0.0) > 1e-5 {
		t.Fatalf("offset=-1 y bounds = [%v, %v], want [-0.1, 0.0]", rep.Bounds.Min[1], rep.Bounds.Max[1])
	}
	vol := solidSignedVolume(out)
	if math.Abs(vol-0.1) > 1e-4 {
		t.Fatalf("signed volume = %v, want ~0.1", vol)
	}
	if len(out.Normals) != len(out.Positions) {
		t.Fatalf("normals count %d != positions count %d", len(out.Normals), len(out.Positions))
	}
	for i, n := range out.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] not unit length: %v (len=%v)", i, n, l)
		}
	}
	if len(out.Tangents) != len(out.Positions) {
		t.Fatalf("tangents count %d != positions count %d", len(out.Tangents), len(out.Positions))
	}

	// Offset = 0 centers slab to y in [-0.05, +0.05].
	opts.Offset = 0.0
	out0, rep0, err := authorsolidify.SolidifyMesh(plane, opts)
	if err != nil {
		t.Fatalf("SolidifyMesh(0): %v", err)
	}
	if math.Abs(rep0.Bounds.Min[1]-(-0.05)) > 1e-5 || math.Abs(rep0.Bounds.Max[1]-0.05) > 1e-5 {
		t.Fatalf("offset=0 y bounds = [%v, %v], want [-0.05, +0.05]", rep0.Bounds.Min[1], rep0.Bounds.Max[1])
	}
	if vol0 := solidSignedVolume(out0); math.Abs(vol0-0.1) > 1e-4 {
		t.Fatalf("offset=0 signed volume = %v, want ~0.1", vol0)
	}

	// Offset = +1 extrudes outward to y in [0.0, +0.1].
	opts.Offset = 1.0
	out1, rep1, err := authorsolidify.SolidifyMesh(plane, opts)
	if err != nil {
		t.Fatalf("SolidifyMesh(+1): %v", err)
	}
	if math.Abs(rep1.Bounds.Min[1]-0.0) > 1e-5 || math.Abs(rep1.Bounds.Max[1]-0.1) > 1e-5 {
		t.Fatalf("offset=+1 y bounds = [%v, %v], want [0.0, +0.1]", rep1.Bounds.Min[1], rep1.Bounds.Max[1])
	}
	if vol1 := solidSignedVolume(out1); math.Abs(vol1-0.1) > 1e-4 {
		t.Fatalf("offset=+1 signed volume = %v, want ~0.1", vol1)
	}
}

func TestSolidifyRimOnlyRimAndFlipNormals(t *testing.T) {
	plane := makeSolidifyFlatPlane()

	// -rim=false: zero rim quads, trianglesAfter == 2 * trianglesBefore.
	optsNoRim := authorsolidify.DefaultSolidifyOptions()
	optsNoRim.Thickness = 0.1
	optsNoRim.Rim = false
	_, repNoRim, err := authorsolidify.SolidifyMesh(plane, optsNoRim)
	if err != nil {
		t.Fatalf("SolidifyMesh(rim=false): %v", err)
	}
	if repNoRim.RimQuads != 0 {
		t.Fatalf("rimQuads = %d, want 0", repNoRim.RimQuads)
	}
	if repNoRim.TrianglesAfter != 2*repNoRim.TrianglesBefore {
		t.Fatalf("trianglesAfter = %d, want %d", repNoRim.TrianglesAfter, 2*repNoRim.TrianglesBefore)
	}

	// -only-rim=true: emits only the rim triangles.
	optsOnlyRim := authorsolidify.DefaultSolidifyOptions()
	optsOnlyRim.Thickness = 0.1
	optsOnlyRim.OnlyRim = true
	outOnlyRim, repOnlyRim, err := authorsolidify.SolidifyMesh(plane, optsOnlyRim)
	if err != nil {
		t.Fatalf("SolidifyMesh(only-rim=true): %v", err)
	}
	if repOnlyRim.RimQuads != 4 || repOnlyRim.TrianglesAfter != 8 {
		t.Fatalf("only-rim: rimQuads=%d tris=%d, want 4 and 8", repOnlyRim.RimQuads, repOnlyRim.TrianglesAfter)
	}
	if repOnlyRim.VerticesAfter != 16 || len(outOnlyRim.Positions) != 16 {
		t.Fatalf("only-rim: verts=%d (positions=%d), want 16", repOnlyRim.VerticesAfter, len(outOnlyRim.Positions))
	}

	// -flip-normals=true: reverses signed volume and flips outer normals to -Y.
	optsFlip := authorsolidify.DefaultSolidifyOptions()
	optsFlip.Thickness = 0.1
	optsFlip.FlipNormals = true
	outFlip, _, err := authorsolidify.SolidifyMesh(plane, optsFlip)
	if err != nil {
		t.Fatalf("SolidifyMesh(flip-normals=true): %v", err)
	}
	if vol := solidSignedVolume(outFlip); math.Abs(vol-(-0.1)) > 1e-4 {
		t.Fatalf("flip-normals signed volume = %v, want ~-0.1", vol)
	}
	if outFlip.Normals[0].Y > -0.99 {
		t.Fatalf("flip-normals outer normal[0] = %v, want ~-Y", outFlip.Normals[0])
	}
}

func TestSolidifyBuiltSkinningGLBRoundTripAndDeterminism(t *testing.T) {
	makeBuilt := func() *scenemodel.Built {
		plane := makeSolidifyFlatPlane()
		n := len(plane.Positions)
		vColors := make([]math3d.Vec4, n)
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			vColors[i] = math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.9, W: 1.0}
			joints[i] = [4]uint16{0, 1, 0, 0}
			weights[i] = math3d.Vec4{X: 0.75, Y: 0.25, Z: 0, W: 0}
		}
		root := scene3d.NewNode("root")
		meshNode := scene3d.NewNode("panel")
		root.AddChild(meshNode)
		joint0 := scene3d.NewNode("root_joint")
		joint1 := scene3d.NewNode("tip_joint")
		joint0.AddChild(joint1)
		root.AddChild(joint0)

		skin := &scenemodel.Skin{
			Joints: []*scene3d.Node{joint0, joint1},
			InverseBind: []math3d.Mat4{
				math3d.Mat4Identity(),
				math3d.Mat4Identity(),
			},
		}
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"panel": meshNode},
			Skins:   []*scenemodel.Skin{skin},
			Drawables: []*scenemodel.Drawable{
				{
					Node:   meshNode,
					Object: "panel",
					Skin:   skin,
					Parts: []scenemodel.Part{
						{
							Mesh:         plane,
							MeshID:       1,
							MaterialID:   1,
							Material:     scenemodel.Material{Name: "panel_mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5},
							VertexColors: vColors,
							Skin: &scenemodel.PartSkin{
								Joints:  joints,
								Weights: weights,
							},
						},
					},
				},
			},
		}
	}

	opts := authorsolidify.DefaultSolidifyOptions()
	opts.Thickness = 0.05
	opts.Offset = -1.0

	b1 := makeBuilt()
	rep1, err := authorsolidify.SolidifyBuilt(b1, opts)
	if err != nil {
		t.Fatalf("SolidifyBuilt(1): %v", err)
	}
	part1 := b1.Drawables[0].Parts[0]
	if len(part1.VertexColors) != rep1.VerticesAfter {
		t.Fatalf("vertexColors len = %d, want %d", len(part1.VertexColors), rep1.VerticesAfter)
	}
	if part1.Skin == nil || len(part1.Skin.Joints) != rep1.VerticesAfter || len(part1.Skin.Weights) != rep1.VerticesAfter {
		t.Fatalf("skin not duplicated cleanly onto inner shell & rim: %+v", part1.Skin)
	}
	for i, w := range part1.Skin.Weights {
		if math.Abs(float64(w.X-0.75)) > 1e-6 || math.Abs(float64(w.Y-0.25)) > 1e-6 {
			t.Fatalf("skin weight[%d] = %v, want (0.75, 0.25, 0, 0)", i, w)
		}
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB(1): %v", err)
	}
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("reloaded GLB has no meshes")
	}

	// Byte determinism check.
	b2 := makeBuilt()
	if _, err := authorsolidify.SolidifyBuilt(b2, opts); err != nil {
		t.Fatalf("SolidifyBuilt(2): %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB(2): %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}
