package author

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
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

// makeSolidifyLBracket builds a 90-degree open L-bracket with hard-edge split vertices at the crease (x=0, y=0):
// - Horizontal panel: x in [-1, 0], y = 0, z in [-0.5, 0.5], outward normal +Y.
// - Vertical panel:   x = 0, y in [-1, 0], z in [-0.5, 0.5], outward normal +X.
func makeSolidifyLBracket() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			// Horizontal panel (+Y normal)
			{X: -1, Y: 0, Z: -0.5}, // 0
			{X: -1, Y: 0, Z: 0.5},  // 1
			{X: 0, Y: 0, Z: 0.5},   // 2 (crease)
			{X: 0, Y: 0, Z: -0.5},  // 3 (crease)
			// Vertical panel (+X normal), split vertices at crease (0, 0, ±0.5)
			{X: 0, Y: 0, Z: -0.5},  // 4 (crease, coincident with 3)
			{X: 0, Y: 0, Z: 0.5},   // 5 (crease, coincident with 2)
			{X: 0, Y: -1, Z: 0.5},  // 6
			{X: 0, Y: -1, Z: -0.5}, // 7
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
			{X: 1}, {X: 1}, {X: 1}, {X: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 0.5, Y: 1}, {X: 0.5, Y: 0},
			{X: 0.5, Y: 0}, {X: 0.5, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0},
		},
		Indices: []uint32{
			0, 1, 2, 0, 2, 3,
			4, 5, 6, 4, 6, 7,
		},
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
	opts := DefaultSolidifyOptions()
	opts.Thickness = 0.1
	opts.Offset = -1.0

	out, rep, err := SolidifyMesh(plane, opts)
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
	out0, rep0, err := SolidifyMesh(plane, opts)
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
	out1, rep1, err := SolidifyMesh(plane, opts)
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
	optsNoRim := DefaultSolidifyOptions()
	optsNoRim.Thickness = 0.1
	optsNoRim.Rim = false
	_, repNoRim, err := SolidifyMesh(plane, optsNoRim)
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
	optsOnlyRim := DefaultSolidifyOptions()
	optsOnlyRim.Thickness = 0.1
	optsOnlyRim.OnlyRim = true
	outOnlyRim, repOnlyRim, err := SolidifyMesh(plane, optsOnlyRim)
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
	optsFlip := DefaultSolidifyOptions()
	optsFlip.Thickness = 0.1
	optsFlip.FlipNormals = true
	outFlip, _, err := SolidifyMesh(plane, optsFlip)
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

func TestSolidifyEvenThicknessLBracket(t *testing.T) {
	bracket := makeSolidifyLBracket()
	thickness := 0.1

	// Even = true: inner crease vertex must sit at (-thickness, -thickness, ±0.5),
	// preserving exact wall thickness of 0.1 on both legs, and split crease vertices must stay watertight.
	optsEven := DefaultSolidifyOptions()
	optsEven.Thickness = thickness
	optsEven.Offset = -1.0
	optsEven.Even = true
	outEven, repEven, err := SolidifyMesh(bracket, optsEven)
	if err != nil {
		t.Fatalf("SolidifyMesh(even=true): %v", err)
	}
	// Outer L-bracket has 6 geometric boundary edges (2 on horizontal end/sides + 2 on vertical end/sides; crease is shared!).
	if repEven.BoundaryEdges != 6 || repEven.RimQuads != 6 {
		t.Fatalf("L-bracket boundaryEdges=%d rimQuads=%d, want 6 and 6", repEven.BoundaryEdges, repEven.RimQuads)
	}

	// Inner crease vertices are origN + 2 (horizontal crease) and origN + 5 (vertical crease).
	origN := len(bracket.Positions)
	innerCreaseH := outEven.Positions[origN+2]
	innerCreaseV := outEven.Positions[origN+5]
	// Both split vertices at the crease must displace identically (watertight corner, no tearing).
	if math.Abs(float64(innerCreaseH.X-innerCreaseV.X)) > 1e-5 ||
		math.Abs(float64(innerCreaseH.Y-innerCreaseV.Y)) > 1e-5 ||
		math.Abs(float64(innerCreaseH.Z-innerCreaseV.Z)) > 1e-5 {
		t.Fatalf("even=true crease tore apart: H=%v V=%v", innerCreaseH, innerCreaseV)
	}
	if math.Abs(float64(innerCreaseH.X)-(-thickness)) > 1e-4 || math.Abs(float64(innerCreaseH.Y)-(-thickness)) > 1e-4 {
		t.Fatalf("even=true inner crease = (%v, %v), want (-%v, -%v)", innerCreaseH.X, innerCreaseH.Y, thickness, thickness)
	}

	// Even = false: inner crease vertex only displaces by thickness/sqrt(2) (~0.0707), pinching the corner.
	optsUneven := optsEven
	optsUneven.Even = false
	outUneven, _, err := SolidifyMesh(bracket, optsUneven)
	if err != nil {
		t.Fatalf("SolidifyMesh(even=false): %v", err)
	}
	pinched := outUneven.Positions[origN+2]
	wantPinch := -thickness / math.Sqrt2
	if math.Abs(float64(pinched.X)-wantPinch) > 1e-4 || math.Abs(float64(pinched.Y)-wantPinch) > 1e-4 {
		t.Fatalf("even=false inner crease = (%v, %v), want (%v, %v)", pinched.X, pinched.Y, wantPinch, wantPinch)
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

	opts := DefaultSolidifyOptions()
	opts.Thickness = 0.05
	opts.Offset = -1.0

	b1 := makeBuilt()
	rep1, err := SolidifyBuilt(b1, opts)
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

	glb1, _, err := scene.ExportGLB(b1, nil)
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
	if _, err := SolidifyBuilt(b2, opts); err != nil {
		t.Fatalf("SolidifyBuilt(2): %v", err)
	}
	glb2, _, err := scene.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB(2): %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}
