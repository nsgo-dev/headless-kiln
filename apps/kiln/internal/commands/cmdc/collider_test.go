package cmdc

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func cldrTestWriteBoxGLB(t *testing.T, path string, sx, sy, sz float32) {
	t.Helper()
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pos := []math3d.Vec3{
		{X: -hx, Y: -hy, Z: -hz},
		{X: hx, Y: -hy, Z: -hz},
		{X: hx, Y: hy, Z: -hz},
		{X: -hx, Y: hy, Z: -hz},
		{X: -hx, Y: -hy, Z: hz},
		{X: hx, Y: -hy, Z: hz},
		{X: hx, Y: hy, Z: hz},
		{X: -hx, Y: hy, Z: hz},
	}
	idx := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Meshes:    1,
		Materials: 1,
		Objects:   map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh: render3d.Mesh{
					Positions: pos,
					Indices:   idx,
				},
				Material: scenemodel.Material{
					Name:      "mat",
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
					Roughness: 0.5,
				},
			}},
		}},
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestColliderCLIAABBAndOutputs(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outGLB := filepath.Join(dir, "box_collider.glb")
	outJSON := filepath.Join(dir, "collider.json")
	cldrTestWriteBoxGLB(t, inPath, 2, 4, 1)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"collider", inPath,
		"-shape", "aabb",
		"-margin", "0.05",
		"-o", outGLB,
		"-json-out", outJSON,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK, got %d (stderr=%q stdout=%q)", code, stderr.String(), stdout.String())
	}

	var doc cldrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout: %v (raw=%q)", err, stdout.String())
	}
	if !doc.OK || doc.Command != "collider" {
		t.Fatalf("unexpected envelope: %+v", doc.Result)
	}
	if doc.Shape != authormeshcolorbake.ColliderShapeAABB || doc.PrimitiveCount != 1 {
		t.Fatalf("unexpected report: %+v", doc.ColliderReport)
	}
	if math.Abs(doc.Primitives[0].HalfExtents[1]-2.05) > 1e-4 {
		t.Fatalf("halfExtents.y = %.6f, want 2.05", doc.Primitives[0].HalfExtents[1])
	}

	rawGLB, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatalf("read preview glb: %v", err)
	}
	if _, err := gltf.Load(rawGLB, nil); err != nil {
		t.Fatalf("gltf.Load preview glb: %v", err)
	}

	rawJSON, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read collider.json: %v", err)
	}
	var desc authormeshcolorbake.ColliderReport
	if err := json.Unmarshal(rawJSON, &desc); err != nil {
		t.Fatalf("unmarshal collider.json: %v", err)
	}
	if desc.PrimitiveCount != 1 {
		t.Fatalf("descriptor PrimitiveCount = %d, want 1", desc.PrimitiveCount)
	}
}

func TestColliderCLITextOutputAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	cldrTestWriteBoxGLB(t, inPath, 1, 2, 1)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"collider", inPath, "-shape", "capsule", "-segments", "12"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK, got %d (stderr=%q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "shape=capsule") {
		t.Fatalf("expected capsule summary in stdout, got %q", stdout.String())
	}

	// Missing input argument.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"collider"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("missing arg: got %d, want ExitUsage", code)
	}

	// Bad shape.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"collider", inPath, "-shape", "invalid"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("bad shape: got %d, want ExitUsage", code)
	}

	// Negative margin.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"collider", inPath, "-margin", "-0.1"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("negative margin: got %d, want ExitUsage", code)
	}

	// Invalid -o extension.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"collider", inPath, "-o", filepath.Join(dir, "out.obj")}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("bad -o ext: got %d, want ExitUsage", code)
	}

	// Invalid -json-out extension.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"collider", inPath, "-json-out", filepath.Join(dir, "out.txt")}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("bad -json-out ext: got %d, want ExitUsage", code)
	}
}
