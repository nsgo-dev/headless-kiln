package authormeshcolorbake

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func cldrTestWriteBoxGLB(t *testing.T, path string, boxes []struct {
	center [3]float64
	size   [3]float64
	rotY   float64 // radians
}) [][3]float64 {
	t.Helper()
	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(boxes))
	drawables := make([]*scenemodel.Drawable, 0, len(boxes))
	var allVerts [][3]float64

	for bi, b := range boxes {
		hx, hy, hz := b.size[0]*0.5, b.size[1]*0.5, b.size[2]*0.5
		cosY, sinY := math.Cos(b.rotY), math.Sin(b.rotY)
		xform := func(x, y, z float64) [3]float64 {
			rx := x*cosY + z*sinY + b.center[0]
			ry := y + b.center[1]
			rz := -x*sinY + z*cosY + b.center[2]
			return [3]float64{rx, ry, rz}
		}

		// 8 corners of the box.
		corners := [8][3]float64{
			xform(-hx, -hy, -hz), // 0
			xform(hx, -hy, -hz),  // 1
			xform(hx, hy, -hz),   // 2
			xform(-hx, hy, -hz),  // 3
			xform(-hx, -hy, hz),  // 4
			xform(hx, -hy, hz),   // 5
			xform(hx, hy, hz),    // 6
			xform(-hx, hy, hz),   // 7
		}
		allVerts = append(allVerts, corners[:]...)

		pos := make([]math3d.Vec3, 8)
		for i, c := range corners {
			pos[i] = math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])}
		}
		// Outward-wound 12 triangles.
		idx := []uint32{
			4, 5, 6, 4, 6, 7, // +Z
			1, 0, 3, 1, 3, 2, // -Z
			5, 1, 2, 5, 2, 6, // +X
			0, 4, 7, 0, 7, 3, // -X
			7, 6, 2, 7, 2, 3, // +Y
			0, 1, 5, 0, 5, 4, // -Y
		}

		name := "box_" + string(rune('a'+bi))
		node := scene3d.NewNode(name)
		if err := root.AddChild(node); err != nil {
			t.Fatalf("AddChild: %v", err)
		}
		objects[name] = node
		id := uint32(bi + 1)
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: pos,
					Indices:   idx,
				},
				MeshID:     id,
				MaterialID: id,
				Material: scenemodel.Material{
					Name:      "mat_" + name,
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
					Roughness: 0.5,
				},
			}},
		})
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    len(drawables),
		Materials: len(drawables),
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return allVerts
}

func cldrAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func TestColliderParseAndListShapes(t *testing.T) {
	shapes := ListColliderShapes()
	if len(shapes) != 5 {
		t.Fatalf("ListColliderShapes len = %d, want 5", len(shapes))
	}
	for _, s := range shapes {
		parsed, err := ParseColliderShape(s)
		if err != nil {
			t.Fatalf("ParseColliderShape(%q): %v", s, err)
		}
		if string(parsed) != s {
			t.Fatalf("ParseColliderShape(%q) = %q", s, parsed)
		}
	}
	def, err := ParseColliderShape("")
	if err != nil || def != ColliderShapeAABB {
		t.Fatalf("ParseColliderShape(\"\") = %q, %v; want aabb", def, err)
	}
	if _, err := ParseColliderShape("convex-hull"); err == nil {
		t.Fatal("expected error for unknown collider shape")
	}
}

func TestColliderAABBAndMargin(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box241.glb")
	outGLB := filepath.Join(dir, "box_aabb.glb")
	outJSON := filepath.Join(dir, "box_aabb.json")

	cldrTestWriteBoxGLB(t, inPath, []struct {
		center [3]float64
		size   [3]float64
		rotY   float64
	}{
		{center: [3]float64{1, 2, -0.5}, size: [3]float64{2, 4, 1}, rotY: 0},
	})

	rep, err := GenerateColliderGLB(inPath, outGLB, outJSON, ColliderOptions{
		Shape: ColliderShapeAABB,
	})
	if err != nil {
		t.Fatalf("GenerateColliderGLB(aabb): %v", err)
	}
	if rep.PrimitiveCount != 1 || len(rep.Primitives) != 1 {
		t.Fatalf("PrimitiveCount = %d, want 1", rep.PrimitiveCount)
	}
	p := rep.Primitives[0]
	if p.Type != "box" {
		t.Fatalf("type = %q, want box", p.Type)
	}
	cldrAssertNear(t, "center.x", p.Center[0], 1.0, 1e-4)
	cldrAssertNear(t, "center.y", p.Center[1], 2.0, 1e-4)
	cldrAssertNear(t, "center.z", p.Center[2], -0.5, 1e-4)
	cldrAssertNear(t, "halfExtents.x", p.HalfExtents[0], 1.0, 1e-4)
	cldrAssertNear(t, "halfExtents.y", p.HalfExtents[1], 2.0, 1e-4)
	cldrAssertNear(t, "halfExtents.z", p.HalfExtents[2], 0.5, 1e-4)
	cldrAssertNear(t, "volume", p.Volume, 8.0, 1e-3)
	cldrAssertNear(t, "tightness", rep.TightnessRatio, 1.0, 1e-3)

	// Verify GLB round-trip via gltf.Load.
	rawGLB, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatalf("read preview glb: %v", err)
	}
	doc, err := gltf.Load(rawGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load preview glb: %v", err)
	}
	if len(doc.Meshes) != 1 {
		t.Fatalf("preview glb meshes = %d, want 1", len(doc.Meshes))
	}

	// Verify JSON descriptor round-trip.
	rawJSON, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read collider.json: %v", err)
	}
	var decoded ColliderReport
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("unmarshal collider.json: %v", err)
	}
	if decoded.PrimitiveCount != 1 || decoded.Shape != ColliderShapeAABB {
		t.Fatalf("decoded json mismatch: %+v", decoded)
	}
	cldrAssertNear(t, "decoded halfExtents.y", decoded.Primitives[0].HalfExtents[1], 2.0, 1e-4)

	// Verify margin 0.05 inflation.
	repM, err := GenerateColliderGLB(inPath, "", "", ColliderOptions{
		Shape:  ColliderShapeAABB,
		Margin: 0.05,
	})
	if err != nil {
		t.Fatalf("GenerateColliderGLB(margin): %v", err)
	}
	pm := repM.Primitives[0]
	cldrAssertNear(t, "margin halfExtents.x", pm.HalfExtents[0], 1.05, 1e-4)
	cldrAssertNear(t, "margin halfExtents.y", pm.HalfExtents[1], 2.05, 1e-4)
	cldrAssertNear(t, "margin halfExtents.z", pm.HalfExtents[2], 0.55, 1e-4)
}

func TestColliderOBBStrictlySmallerThanAABBOnRotatedBox(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rot45.glb")
	outGLB := filepath.Join(dir, "rot45_obb.glb")

	verts := cldrTestWriteBoxGLB(t, inPath, []struct {
		center [3]float64
		size   [3]float64
		rotY   float64
	}{
		{center: [3]float64{0, 0, 0}, size: [3]float64{2, 4, 1}, rotY: math.Pi / 4.0},
	})

	aabbRep, err := GenerateColliderGLB(inPath, "", "", ColliderOptions{Shape: ColliderShapeAABB})
	if err != nil {
		t.Fatalf("aabb: %v", err)
	}
	obbRep, err := GenerateColliderGLB(inPath, outGLB, "", ColliderOptions{Shape: ColliderShapeOBB})
	if err != nil {
		t.Fatalf("obb: %v", err)
	}

	if obbRep.TotalVolume >= aabbRep.TotalVolume {
		t.Fatalf("expected OBB volume (%.4f) < AABB volume (%.4f)", obbRep.TotalVolume, aabbRep.TotalVolume)
	}
	// Exact volume of a 2x4x1 box is 8.0, whereas 45°-rotated AABB has volume ~18.0.
	cldrAssertNear(t, "obb volume", obbRep.TotalVolume, 8.0, 1e-2)

	// Verify quaternion is unit length and OBB encloses every vertex.
	p := obbRep.Primitives[0]
	q := p.Rotation
	qLen := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	cldrAssertNear(t, "quat length", qLen, 1.0, 1e-6)

	invQ := [4]float64{-q[0], -q[1], -q[2], q[3]}
	for i, v := range verts {
		rel := cldrSub(cldrVec3(v), cldrVec3(p.Center))
		local := cldrRotateByQuat(rel, invQ)
		for axis := range 3 {
			if math.Abs(local[axis]) > p.HalfExtents[axis]+1e-4 {
				t.Fatalf("vertex %d outside OBB on axis %d: |%.6f| > %.6f", i, axis, local[axis], p.HalfExtents[axis])
			}
		}
	}

	raw, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatalf("read obb glb: %v", err)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load obb glb: %v", err)
	}
}

func TestColliderSphereEnclosesAllVertices(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outGLB := filepath.Join(dir, "sphere.glb")

	verts := cldrTestWriteBoxGLB(t, inPath, []struct {
		center [3]float64
		size   [3]float64
		rotY   float64
	}{
		{center: [3]float64{2, -1, 3}, size: [3]float64{2, 4, 1}, rotY: math.Pi / 6.0},
	})

	rep, err := GenerateColliderGLB(inPath, outGLB, "", ColliderOptions{
		Shape:    ColliderShapeSphere,
		Segments: 16,
	})
	if err != nil {
		t.Fatalf("sphere: %v", err)
	}
	p := rep.Primitives[0]
	if p.Type != "sphere" || p.Radius <= 0 {
		t.Fatalf("unexpected sphere primitive: %+v", p)
	}
	for i, v := range verts {
		d := cldrLen(cldrSub(cldrVec3(v), cldrVec3(p.Center)))
		if d > p.Radius+1e-4 {
			t.Fatalf("vertex %d outside sphere: dist=%.6f > radius=%.6f", i, d, p.Radius)
		}
	}

	raw, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatalf("read sphere glb: %v", err)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load sphere glb: %v", err)
	}
}

func TestColliderCapsuleEnclosesAllVertices(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "tall.glb")
	outGLB := filepath.Join(dir, "capsule.glb")

	verts := cldrTestWriteBoxGLB(t, inPath, []struct {
		center [3]float64
		size   [3]float64
		rotY   float64
	}{
		{center: [3]float64{0.5, 2.0, -0.5}, size: [3]float64{1.0, 4.0, 1.0}, rotY: 0},
	})

	rep, err := GenerateColliderGLB(inPath, outGLB, "", ColliderOptions{
		Shape:    ColliderShapeCapsule,
		Segments: 16,
	})
	if err != nil {
		t.Fatalf("capsule: %v", err)
	}
	p := rep.Primitives[0]
	if p.Type != "capsule" || p.Radius <= 0 || p.Height < 2*p.Radius-1e-6 {
		t.Fatalf("unexpected capsule primitive: %+v", p)
	}

	halfCyl := 0.5 * math.Max(0, p.Height-2*p.Radius)
	yBot := p.Center[1] - halfCyl
	yTop := p.Center[1] + halfCyl
	for i, v := range verts {
		cy := math.Max(yBot, math.Min(yTop, v[1]))
		d := cldrLen(cldrSub(cldrVec3(v), cldrVec3{p.Center[0], cy, p.Center[2]}))
		if d > p.Radius+1e-4 {
			t.Fatalf("vertex %d outside capsule: dist=%.6f > radius=%.6f", i, d, p.Radius)
		}
	}

	raw, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatalf("read capsule glb: %v", err)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load capsule glb: %v", err)
	}
}

func TestColliderMultiBoxSeparatedCubes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "two_cubes.glb")
	outGLB := filepath.Join(dir, "multi.glb")

	cldrTestWriteBoxGLB(t, inPath, []struct {
		center [3]float64
		size   [3]float64
		rotY   float64
	}{
		{center: [3]float64{-3, 0, 0}, size: [3]float64{1, 1, 1}, rotY: 0},
		{center: [3]float64{3, 0, 0}, size: [3]float64{2, 2, 2}, rotY: 0},
	})

	rep, err := GenerateColliderGLB(inPath, outGLB, "", ColliderOptions{
		Shape:    ColliderShapeMultiBox,
		MaxBoxes: 8,
	})
	if err != nil {
		t.Fatalf("multi-box: %v", err)
	}
	if rep.PrimitiveCount != 2 || len(rep.Primitives) != 2 {
		t.Fatalf("multi-box PrimitiveCount = %d, want 2", rep.PrimitiveCount)
	}
	// Sorted by volume descending: 2x2x2 (vol 8) then 1x1x1 (vol 1).
	cldrAssertNear(t, "prim[0].Volume", rep.Primitives[0].Volume, 8.0, 1e-3)
	cldrAssertNear(t, "prim[1].Volume", rep.Primitives[1].Volume, 1.0, 1e-3)

	// Cap to MaxBoxes=1 merges them back into 1 AABB.
	rep1, err := GenerateColliderGLB(inPath, "", "", ColliderOptions{
		Shape:    ColliderShapeMultiBox,
		MaxBoxes: 1,
	})
	if err != nil {
		t.Fatalf("multi-box max=1: %v", err)
	}
	if rep1.PrimitiveCount != 1 {
		t.Fatalf("multi-box max=1 PrimitiveCount = %d, want 1", rep1.PrimitiveCount)
	}

	raw, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatalf("read multi glb: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load multi glb: %v", err)
	}
	if len(doc.Meshes) != 2 {
		t.Fatalf("multi glb meshes = %d, want 2", len(doc.Meshes))
	}
}

func TestColliderByteDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.glb")
	cldrTestWriteBoxGLB(t, inPath, []struct {
		center [3]float64
		size   [3]float64
		rotY   float64
	}{
		{center: [3]float64{0, 1, 0}, size: [3]float64{2, 4, 1}, rotY: math.Pi / 4.0},
	})

	for _, shape := range []ColliderShape{ColliderShapeAABB, ColliderShapeOBB, ColliderShapeSphere, ColliderShapeCapsule, ColliderShapeMultiBox} {
		glb1 := filepath.Join(dir, string(shape)+"_1.glb")
		glb2 := filepath.Join(dir, string(shape)+"_2.glb")
		js1 := filepath.Join(dir, string(shape)+"_1.json")
		js2 := filepath.Join(dir, string(shape)+"_2.json")

		opts := ColliderOptions{Shape: shape, Margin: 0.02, MaxBoxes: 4, Segments: 12}
		if _, err := GenerateColliderGLB(inPath, glb1, js1, opts); err != nil {
			t.Fatalf("%s run1: %v", shape, err)
		}
		if _, err := GenerateColliderGLB(inPath, glb2, js2, opts); err != nil {
			t.Fatalf("%s run2: %v", shape, err)
		}
		b1, _ := os.ReadFile(glb1)
		b2, _ := os.ReadFile(glb2)
		if !bytes.Equal(b1, b2) {
			t.Fatalf("%s preview GLB is not byte-deterministic", shape)
		}
		j1, _ := os.ReadFile(js1)
		j2, _ := os.ReadFile(js2)
		// Normalize output paths before comparing JSON bytes.
		j1Norm := bytes.ReplaceAll(bytes.ReplaceAll(j1, []byte("_1.glb"), []byte(".glb")), []byte("_1.json"), []byte(".json"))
		j2Norm := bytes.ReplaceAll(bytes.ReplaceAll(j2, []byte("_2.glb"), []byte(".glb")), []byte("_2.json"), []byte(".json"))
		if !bytes.Equal(j1Norm, j2Norm) {
			t.Fatalf("%s collider JSON is not byte-deterministic", shape)
		}
	}
}
