package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func makeCLIBoxMesh(lo, hi math3d.Vec3) render3d.Mesh {
	x0, y0, z0 := lo.X, lo.Y, lo.Z
	x1, y1, z1 := hi.X, hi.Y, hi.Z
	pos := []math3d.Vec3{
		{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1},
		{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0},
		{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
		{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1},
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0},
	}
	nrm := []math3d.Vec3{
		{X: 1}, {X: 1}, {X: 1}, {X: 1},
		{X: -1}, {X: -1}, {X: -1}, {X: -1},
		{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		{Y: -1}, {Y: -1}, {Y: -1}, {Y: -1},
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
	}
	var idx []uint32
	for f := range 6 {
		base := uint32(f * 4)
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx}
}

func writeTransformedTestGLB(t *testing.T, path, name string, m render3d.Mesh, xform math3d.Transform) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	n.SetLocal(xform)
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     1,
				Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	data, err := scene.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull(%s): %v", name, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

func TestPivotCLIOriginAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "prop-pivot.glb")

	writeTransformedTestGLB(t, inPath, "prop",
		makeCLIBoxMesh(math3d.Vec3{X: 2, Y: 1, Z: 4}, math3d.Vec3{X: 4, Y: 3, Z: 6}),
		math3d.TransformIdentity(),
	)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"pivot", inPath, "-origin", "bottom-center", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln pivot exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc pivotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "pivot" || !doc.TransformsBaked {
		t.Fatalf("unexpected report: %+v", doc)
	}
	if doc.PivotShift != (scene.Vec{-3, -1, -5}) {
		t.Fatalf("pivotShift = %v, want [-3, -1, -5]", doc.PivotShift)
	}
	if doc.NewBounds == nil || doc.NewBounds.Min != (scene.Vec{-1, 0, -1}) || doc.NewBounds.Max != (scene.Vec{1, 2, 1}) {
		t.Fatalf("newBounds = %+v, want [-1,0,-1]..[1,2,1]", doc.NewBounds)
	}

	// Reload output GLB and verify its world bounds match.
	reloaded, ds, err := loadMeshInput(outPath)
	if err != nil || len(ds) > 0 && reloaded == nil {
		t.Fatalf("reload output GLB: %v", err)
	}
	bb, ok := scene.RestWorldBounds(reloaded.Built)
	if !ok {
		t.Fatal("reloaded GLB has no bounds")
	}
	if math.Abs(float64(bb.Min.Y)) > 1e-4 || math.Abs(float64(bb.Center().X)) > 1e-4 || math.Abs(float64(bb.Center().Z)) > 1e-4 {
		t.Fatalf("reloaded GLB bounds not grounded/centered: %v", bb)
	}
}

func TestPivotCLIApplyTransformsAndSnapGrid(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall.glb")
	outPath := filepath.Join(dir, "wall-snapped.glb")

	writeTransformedTestGLB(t, inPath, "wall",
		makeCLIBoxMesh(math3d.Vec3{X: 0.03, Y: 0.02, Z: 0.01}, math3d.Vec3{X: 1.04, Y: 2.01, Z: 0.52}),
		math3d.Transform{
			Pos:   math3d.Vec3{X: 1.5, Y: 0.5, Z: -0.5},
			Rot:   math3d.QuatIdentity(),
			Scale: math3d.Vec3{X: -1, Y: 1, Z: 1},
		},
	)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"pivot", inPath, "-apply-transforms", "-origin", "bottom-center", "-snap-grid", "0.25", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln pivot exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc pivotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || !doc.TransformsBaked || doc.FlippedParts != 1 {
		t.Fatalf("unexpected report: %+v", doc)
	}
	if doc.SnapGrid != 0.25 || doc.SnappedVertices == 0 {
		t.Fatalf("expected grid snap stats, got %+v", doc)
	}

	reloaded, _, err := loadMeshInput(outPath)
	if err != nil {
		t.Fatalf("reload output GLB: %v", err)
	}
	for _, d := range reloaded.Built.Drawables {
		if d.Node.WorldMatrix() != math3d.Mat4Identity() {
			t.Fatalf("expected identity transform on reloaded node %q, got %v", d.Object, d.Node.WorldMatrix())
		}
		for _, p := range d.Parts {
			for vi, pos := range p.Mesh.Positions {
				for _, c := range []float32{pos.X, pos.Y, pos.Z} {
					rem := math.Abs(float64(c)/0.25 - math.Round(float64(c)/0.25))
					if rem > 1e-4 {
						t.Fatalf("reloaded vertex %d coord %v not on 0.25 grid", vi, c)
					}
				}
			}
		}
	}
}

func TestPivotCLICursorAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "box-cursor.glb")
	writeTransformedTestGLB(t, inPath, "box",
		makeCLIBoxMesh(math3d.Vec3{X: 1, Y: 2, Z: 3}, math3d.Vec3{X: 2, Y: 3, Z: 4}),
		math3d.TransformIdentity(),
	)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"pivot", inPath, "-origin", "cursor", "-cursor", "1,2,3", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln pivot cursor exit=%d stderr=%s", code, stderr.String())
	}
	var doc pivotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.PivotShift != (scene.Vec{-1, -2, -3}) {
		t.Fatalf("cursor shift = %v, want [-1, -2, -3]", doc.PivotShift)
	}

	badCases := [][]string{
		{"pivot"},
		{"pivot", inPath},
		{"pivot", inPath, "-origin", "invalid"},
		{"pivot", inPath, "-origin", "cursor"},
		{"pivot", inPath, "-cursor", "1,2,3"},
		{"pivot", inPath, "-origin", "cursor", "-cursor", "1,2"},
		{"pivot", inPath, "-snap-grid", "-0.1"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if c := Run(args, nil, &stdout, &stderr); c != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, c, ExitUsage, stderr.String())
		}
	}
}
