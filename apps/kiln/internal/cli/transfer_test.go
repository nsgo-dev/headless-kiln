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

func writeTestGLB(t *testing.T, path, name string, m render3d.Mesh, vc []math3d.Vec4) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:         m,
				MeshID:       1,
				Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
				MaterialID:   1,
				VertexColors: vc,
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

func TestTransferCLISurfaceAndBounds(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "source.glb")
	dstPath := filepath.Join(dir, "target.glb")
	outPath := filepath.Join(dir, "transferred.glb")

	srcMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: 0},
			{X: 1, Y: -1, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: -1, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			math3d.Vec3{X: -1, Y: -1, Z: 1}.Norm(),
			math3d.Vec3{X: 1, Y: -1, Z: 1}.Norm(),
			math3d.Vec3{X: 1, Y: 1, Z: 1}.Norm(),
			math3d.Vec3{X: -1, Y: 1, Z: 1}.Norm(),
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	srcColors := []math3d.Vec4{
		{X: 1, Y: 0, Z: 0, W: 1},
		{X: 0, Y: 1, Z: 0, W: 1},
		{X: 0, Y: 0, Z: 1, W: 1},
		{X: 1, Y: 1, Z: 0, W: 1},
	}
	writeTestGLB(t, srcPath, "source", srcMesh, srcColors)

	dstMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: 0.05},
			{X: 1, Y: -1, Z: 0.05},
			{X: 0, Y: 0, Z: 0.05},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 0}, {X: 0, Y: 0}},
		Indices: []uint32{0, 1, 2},
	}
	writeTestGLB(t, dstPath, "target", dstMesh, nil)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"transfer", dstPath, "-from", srcPath, "-attrs", "normals,uv,colors", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("transfer exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res transferResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Mode != "surface" || res.MatchedVertices != 3 || res.UnmatchedVertices != 0 {
		t.Fatalf("unexpected transfer result: %+v", res)
	}

	reloaded, ds, err := loadMeshInput(outPath)
	if err != nil || len(ds) > 0 && reloaded == nil {
		t.Fatalf("reload output: %v", err)
	}
	part := reloaded.Built.Drawables[0].Parts[0]
	if math.Abs(float64(part.Mesh.UVs[2].X-0.5)) > 1e-3 || math.Abs(float64(part.Mesh.UVs[2].Y-0.5)) > 1e-3 {
		t.Errorf("reloaded center UV = %v, want (0.5, 0.5)", part.Mesh.UVs[2])
	}
	if len(part.VertexColors) != 3 || part.VertexColors[0].Sub(math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}).Len() > 1e-2 {
		t.Errorf("reloaded v0 color = %v, want red", part.VertexColors)
	}

	// Test -from-sphere shorthand.
	outSphere := filepath.Join(dir, "sphere-normals.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"transfer", dstPath, "-from-sphere", "-mix", "0.75", "-o", outSphere, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("transfer -from-sphere exit=%d stderr=%s", code, stderr.String())
	}
	var resSphere transferResult
	if err := json.Unmarshal(stdout.Bytes(), &resSphere); err != nil {
		t.Fatalf("unmarshal sphere json: %v", err)
	}
	if !resSphere.OK || resSphere.Mode != "bounds" || resSphere.MatchedVertices != 3 {
		t.Fatalf("unexpected sphere result: %+v", resSphere)
	}
}

func TestTransferCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"transfer"},
		{"transfer", "a.glb"},
		{"transfer", "a.glb", "-from", "b.glb", "-from-sphere"},
		{"transfer", "a.glb", "-from-bounds", "-attrs", "uv"},
		{"transfer", "a.glb", "-from", "b.glb", "-mix", "2.0"},
		{"transfer", "a.glb", "-from", "b.glb", "-max-dist", "-1"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
