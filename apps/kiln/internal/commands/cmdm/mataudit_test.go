package cmdm

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func maudTestWriteFixture(t *testing.T, dir string) string {
	t.Helper()

	makeTri := func(z float32) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: -0.5, Y: 0, Z: z},
				{X: 0.5, Y: 0, Z: z},
				{X: 0, Y: 1, Z: z},
			},
			Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
			UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0.5, Y: 1}},
			Indices: []uint32{0, 1, 2},
		}
	}

	n0 := scene3d.NewNode("a")
	n1 := scene3d.NewNode("b")
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"a": n0, "b": n1}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "a",
				Node:   n0,
				Parts: []scenemodel.Part{
					{
						Mesh:       makeTri(0),
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:      "mat_a",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
							Metallic:  0.0,
							Roughness: 0.0, // zero-roughness warning
							IOR:       1.5,
							AlphaMode: render3d.AlphaBlend, // opaque-blend warning
						},
					},
				},
			},
			{
				Object: "b",
				Node:   n1,
				Parts: []scenemodel.Part{
					{
						Mesh:       makeTri(0.5),
						MeshID:     2,
						MaterialID: 2,
						Material: scenemodel.Material{
							Name:      "mat_b",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
							Metallic:  0.0,
							Roughness: 0.0,
							IOR:       1.5,
							AlphaMode: render3d.AlphaBlend,
						},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB fixture: %v", err)
	}
	path := filepath.Join(dir, "fixture.glb")
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("write fixture.glb: %v", err)
	}
	return path
}

func TestMatAuditCLIAuditStrictAndFix(t *testing.T) {
	dir := t.TempDir()
	inPath := maudTestWriteFixture(t, dir)

	// 1. Audit-only without -strict returns ExitOK even with warnings.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"mataudit", "-json", inPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("mataudit audit exit = %d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	var auditDoc maudResult
	if err := json.Unmarshal(stdout.Bytes(), &auditDoc); err != nil {
		t.Fatalf("decode audit json: %v\n%s", err, stdout.String())
	}
	if !auditDoc.OK || auditDoc.Pass {
		t.Fatalf("expected OK=true Pass=false, got OK=%t Pass=%t", auditDoc.OK, auditDoc.Pass)
	}
	if len(auditDoc.Issues) == 0 {
		t.Fatalf("expected issues for fixture GLB")
	}

	// 2. Audit with -strict returns ExitFailed.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mataudit", "-strict", "-json", inPath}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("mataudit -strict exit = %d, want %d; stdout=%s", code, ExitFailed, stdout.String())
	}
	var strictDoc maudResult
	if err := json.Unmarshal(stdout.Bytes(), &strictDoc); err != nil {
		t.Fatalf("decode strict json: %v\n%s", err, stdout.String())
	}
	if strictDoc.OK {
		t.Fatalf("expected OK=false in strict failure json")
	}

	// 3. Fix with -o and -strict now passes!
	outPath := filepath.Join(dir, "fixed.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"mataudit",
		"-dedupe",
		"-prune-unused",
		"-clamp-roughness", "0.04",
		"-fix-opaque-blend",
		"-strict",
		"-o", outPath,
		"-json",
		inPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("mataudit fix exit = %d, want %d; stderr=%s\nstdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}
	var fixDoc maudResult
	if err := json.Unmarshal(stdout.Bytes(), &fixDoc); err != nil {
		t.Fatalf("decode fix json: %v\n%s", err, stdout.String())
	}
	if !fixDoc.OK || !fixDoc.Pass {
		t.Fatalf("expected OK=true Pass=true after fix, got OK=%t Pass=%t issues=%+v", fixDoc.OK, fixDoc.Pass, fixDoc.Issues)
	}
	if fixDoc.MaterialCount != 1 {
		t.Fatalf("expected deduplicated MaterialCount=1, got %d", fixDoc.MaterialCount)
	}
	if fixDoc.FixedCount == 0 {
		t.Fatalf("expected FixedCount > 0")
	}

	// 4. Text output mode works cleanly.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mataudit", outPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("mataudit text exit = %d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mataudit (PASS)") {
		t.Fatalf("expected PASS summary in text output, got:\n%s", stdout.String())
	}

	// 5. Usage validation: fix flag without -o returns ExitUsage.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mataudit", "-dedupe", inPath}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("mataudit -dedupe without -o exit = %d, want %d", code, ExitUsage)
	}
}
