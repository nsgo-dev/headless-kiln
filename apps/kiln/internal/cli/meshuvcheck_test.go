package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func muvcWriteTestGLB(t *testing.T, path string, m render3d.Mesh) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("panel")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"panel": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "panel",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := scene.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func muvcCleanQuadMesh() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func TestMeshUVCheckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	cleanPath := filepath.Join(dir, "clean.glb")
	muvcWriteTestGLB(t, cleanPath, muvcCleanQuadMesh())

	// 1. Passing JSON check with all gates enabled.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshuvcheck", cleanPath,
		"-tex-size", "1024",
		"-require-unit-box",
		"-no-overlaps",
		"-no-flipped",
		"-no-degenerate",
		"-min-coverage", "0.9",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvcheck json exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc muvcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshuvcheck" || !doc.Pass || !doc.HasUVs {
		t.Fatalf("unexpected doc status: %+v", doc)
	}
	if doc.Vertices != 4 || doc.Triangles != 2 || doc.OverlappingPairs != 0 || doc.FlippedTriangles != 0 {
		t.Fatalf("unexpected counts: %+v", doc)
	}
	if math.Abs(doc.TexelDensityAvg-1024.0) > 1e-2 {
		t.Fatalf("TexelDensityAvg = %.4f, want ~1024", doc.TexelDensityAvg)
	}

	// 2. Human-readable plain text output.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshuvcheck", cleanPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvcheck plain exit=%d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "PASS") || !strings.Contains(out, "Texel density") {
		t.Fatalf("unexpected plain output:\n%s", out)
	}

	// 3. Failing gate with -json prints full report and exits ExitFailed.
	badMesh := muvcCleanQuadMesh()
	badMesh.UVs[1] = math3d.Vec2{X: 1.5, Y: 0.5}
	badPath := filepath.Join(dir, "bad.glb")
	muvcWriteTestGLB(t, badPath, badMesh)

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshuvcheck", "-require-unit-box", "-json", badPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("meshuvcheck failing gate exit=%d, want %d (stderr=%s)", code, ExitFailed, stderr.String())
	}
	var failDoc muvcResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal fail json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Pass || failDoc.OutOfUnitBoxVerts < 1 || len(failDoc.Violations) == 0 {
		t.Fatalf("unexpected failing doc: %+v", failDoc)
	}

	// 4. Usage error cases.
	for _, args := range [][]string{
		{"meshuvcheck"},
		{"meshuvcheck", "-uv-channel", "2", cleanPath},
		{"meshuvcheck", "-tex-size", "8", cleanPath},
		{"meshuvcheck", "-min-coverage", "1.5", cleanPath},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
