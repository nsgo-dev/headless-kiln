package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeMergeTestCubeGLB(t *testing.T, path, name string, color math3d.Vec4) {
	t.Helper()
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	const h = float32(0.5)
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)
	quadUVs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, quadUVs[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode(name)
	n.SetParent(root, false)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					Name:      name + "_mat",
					BaseColor: color,
					Roughness: 0.5,
				},
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	raw, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", name, err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestMergeCLI(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.glb")
	pathB := filepath.Join(dir, "b.glb")
	outOrigin := filepath.Join(dir, "combined.glb")
	outRow := filepath.Join(dir, "row.glb")

	sharedColor := math3d.Vec4{X: 0.5, Y: 0.6, Z: 0.7, W: 1}
	writeMergeTestCubeGLB(t, pathA, "cube_a", sharedColor)
	writeMergeTestCubeGLB(t, pathB, "cube_b", sharedColor)

	// 1. Default origin merge with -json.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"merge", pathA, pathB, "-o", outOrigin, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("merge -json exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mergeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal merge JSON: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("merge JSON ok=false: %+v", doc)
	}
	if doc.Inputs != 2 || doc.PrimitivesBefore != 2 || doc.PrimitivesAfter != 1 {
		t.Fatalf("unexpected primitive counts: %+v", doc.MeshMergeReport)
	}
	if doc.MaterialsBefore != 2 || doc.MaterialsAfter != 1 {
		t.Fatalf("unexpected material counts: %+v", doc.MeshMergeReport)
	}
	if doc.TrianglesTotal != 24 {
		t.Fatalf("TrianglesTotal = %d, want 24", doc.TrianglesTotal)
	}

	raw, err := os.ReadFile(outOrigin)
	if err != nil {
		t.Fatalf("read combined GLB: %v", err)
	}
	gd, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load combined GLB: %v", err)
	}
	if len(gd.Materials) != 1 {
		t.Fatalf("loaded glTF materials = %d, want 1", len(gd.Materials))
	}

	// 2. Row layout with -spacing 1.0.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"merge", pathA, pathB, "-layout", "row", "-spacing", "1.0", "-o", outRow, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("merge -layout row exited %d: stderr=%s", code, stderr.String())
	}
	var rowDoc mergeResult
	if err := json.Unmarshal(stdout.Bytes(), &rowDoc); err != nil {
		t.Fatalf("unmarshal row JSON: %v", err)
	}
	if rowDoc.Layout != "row" {
		t.Fatalf("layout = %q, want row", rowDoc.Layout)
	}
	if rowDoc.Bounds == nil || math.Abs(rowDoc.Bounds.Size[0]-3.0) > 1e-4 {
		t.Fatalf("row bounds = %+v, want Size.X ≈ 3.0", rowDoc.Bounds)
	}

	// 3. Usage error when fewer than 2 inputs.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"merge", pathA, "-o", outOrigin}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("merge with 1 input exited %d, want ExitUsage (%d)", code, ExitUsage)
	}

	// 4. Usage error when missing -o.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"merge", pathA, pathB}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("merge without -o exited %d, want ExitUsage (%d)", code, ExitUsage)
	}

	// 5. Usage error on invalid -layout.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"merge", pathA, pathB, "-layout", "bogus", "-o", outOrigin}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("merge with invalid -layout exited %d, want ExitUsage (%d)", code, ExitUsage)
	}
}
