package clitests7

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// TestRenderModelFiles checks that render, views and turntable take a *.cad.yaml, a *.sculpt.yaml and an imported .glb directly, staged under studio lights through a 3/4 camera, and that the CAD render matches testdata/golden/model-cad.png.
func TestRenderModelFiles(t *testing.T) {
	dir := t.TempDir()
	cadPath := clitest1.WriteTestFile(t, filepath.Join(dir, "tube.cad.yaml"), clitest3.TubeCAD)
	sculptPath := filepath.Join("..", "..", "examples", "sculpt", "hard-surface.sculpt.yaml")
	glbPath := filepath.Join("testdata", "assets-tiny.glb")
	for _, path := range []string{cadPath, sculptPath, glbPath} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "r.png")
			code, stdout, stderr := clitest1.RunCapture(t, "render", path, "-size", "64x36", "-device", "cpu", "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("render: exit %d, stderr %s", code, stderr)
			}
			var doc climesh.RenderResult
			clitest1.DecodeOne(t, stdout, &doc)
			if clitest2.HasDiagCode(doc.Diagnostics, diag.CodeNoLights) || clitest2.HasDiagCode(doc.Diagnostics, diag.CodeEmptyRender) || clitest2.HasDiagCode(doc.Diagnostics, diag.CodeNoCamera) {
				t.Errorf("render findings: %+v", doc.Diagnostics)
			}
			if path == cadPath {
				golden := filepath.Join("testdata", "golden", "model-cad.png")
				got := clitest1.ReadPNG(t, out)
				if *clitest1.Update {
					if err := gametest.WritePNG(golden, got); err != nil {
						t.Fatal(err)
					}
				}
				gametest.AssertGoldenTolerant(t, golden, got, clitest1.PixelTolerance)
			}
			sheet := filepath.Join(t.TempDir(), "v.png")
			if code, _, stderr := clitest1.RunCapture(t, "views", path, "-size", "32x24", "-device", "cpu", "-o", sheet); code != clicore.ExitOK {
				t.Fatalf("views: exit %d, stderr %s", code, stderr)
			}
			if _, err := os.Stat(sheet); err != nil {
				t.Fatal(err)
			}
			frames := filepath.Join(t.TempDir(), "tt")
			if code, _, stderr := clitest1.RunCapture(t, "turntable", path, "-size", "32x24", "-frames", "2", "-device", "cpu", "-o", frames); code != clicore.ExitOK {
				t.Fatalf("turntable: exit %d, stderr %s", code, stderr)
			}
		})
	}
}

// TestRenderModelBuildErrors checks that a model file that does not build is reported with its own file and line, not as the temporary .glb kiln builds it to.
func TestRenderModelBuildErrors(t *testing.T) {
	path := clitest1.WriteTestFile(t, filepath.Join(t.TempDir(), "bad.cad.yaml"), "version: 1\nname: bad\nparts:\n  - name: a\n    primitive: nope\n")
	code, stdout, _ := clitest1.RunCapture(t, "render", path, "-size", "32x18", "-o", filepath.Join(t.TempDir(), "a.png"), "-json")
	var doc climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitFailed || len(doc.Diagnostics) == 0 || doc.Diagnostics[0].File != path || doc.Diagnostics[0].Line == 0 {
		t.Errorf("exit %d, diagnostics %+v; want an error at a line of %s", code, doc.Diagnostics, path)
	}
}

// TestCheckModelBudget checks that check's asset budgets run on model files: an imported .glb as loaded, and a sculpt as the .glb kiln sculpt writes, whose triangles key decimates it below a limit its sampled surface exceeds.
func TestCheckModelBudget(t *testing.T) {
	dir := t.TempDir()
	cadPath := clitest1.WriteTestFile(t, filepath.Join(dir, "tube.cad.yaml"), clitest3.TubeCAD)
	code, stdout, stderr := clitest1.RunCapture(t, "check", cadPath, "-max-tris", "10")
	if code != clicore.ExitFailed || !strings.Contains(stdout, cadPath+": error budget-exceeded: triangle count") {
		t.Errorf("check -max-tris 10 (exit %d):\n%s%s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "check", filepath.Join("testdata", "assets-tiny.glb"), "-budget", "mobile", "-require-watertight"); code != clicore.ExitOK {
		t.Errorf("check assets-tiny.glb -budget mobile (exit %d):\n%s%s", code, stdout, stderr)
	}
	sculptPath := clitest1.WriteTestFile(t, filepath.Join(dir, "arm.sculpt.yaml"), clitest3.BudgetSculpt)
	code, stdout, stderr = clitest1.RunCapture(t, "check", sculptPath, "-max-tris", "4500", "-max-bones", "2", "-max-materials", "2")
	if code != clicore.ExitOK || strings.Contains(stdout, "budget-exceeded") {
		t.Errorf("check arm.sculpt.yaml within budget (exit %d):\n%s%s", code, stdout, stderr)
	}
	code, stdout, _ = clitest1.RunCapture(t, "check", sculptPath, "-max-bones", "1")
	if code != clicore.ExitFailed || !strings.Contains(stdout, "budget-exceeded") {
		t.Errorf("check arm.sculpt.yaml -max-bones 1 (exit %d):\n%s", code, stdout)
	}
}

// TestInspectModelAsset checks that inspect reports what check -budget measures on a model: an imported .glb as loaded, and a sculpt as the .glb kiln sculpt writes, decimated to its triangles key; check's -max-verts and -max-draw-calls hold the same numbers.
func TestInspectModelAsset(t *testing.T) {
	inspect := func(path string) *scenecore4.AssetStats {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, "inspect", path, "-json")
		var doc cliassemble3.InspectResult
		clitest1.DecodeOne(t, stdout, &doc)
		if code != clicore.ExitOK || doc.Scene.Asset == nil {
			t.Fatalf("inspect %s (exit %d): asset %v\n%s", path, code, doc.Scene.Asset, stderr)
		}
		return doc.Scene.Asset
	}
	glb := filepath.Join("testdata", "assets-tiny.glb")
	if a := inspect(glb); a.Triangles != 12 || a.Vertices != 24 || a.Materials != 1 || a.DrawCalls != 1 || len(a.Textures) != 0 {
		t.Errorf("assets-tiny.glb asset = %+v", a)
	}
	sculptPath := clitest1.WriteTestFile(t, filepath.Join(t.TempDir(), "arm.sculpt.yaml"), clitest3.BudgetSculpt)
	a := inspect(sculptPath)
	if a.Triangles > 4500 || a.Bones != 2 || a.DrawCalls == 0 {
		t.Errorf("arm.sculpt.yaml asset = %+v; want the decimated, skinned .glb", a)
	}
	code, stdout, _ := clitest1.RunCapture(t, "check", sculptPath, "-max-verts", strconv.Itoa(a.Vertices-1), "-max-draw-calls", strconv.Itoa(a.DrawCalls))
	if code != clicore.ExitFailed || strings.Count(stdout, "budget-exceeded") != 1 || !strings.Contains(stdout, "vertex count") {
		t.Errorf("check -max-verts %d -max-draw-calls %d (exit %d):\n%s", a.Vertices-1, a.DrawCalls, code, stdout)
	}
}

func TestMCPRenderModel(t *testing.T) {
	cs := clitest4.McpSession(t)
	path := clitest1.WriteTestFile(t, filepath.Join(t.TempDir(), "tube.cad.yaml"), clitest3.TubeCAD)
	out := filepath.Join(t.TempDir(), "tube.png")
	res, text := clitest2.CallTool(t, cs, "render", map[string]any{"path": path, "out": out, "image": true, "args": []string{"-size", "32x18"}})
	if res.IsError {
		t.Fatalf("isError: %s", text)
	}
	clitest2.AssertImageContent(t, res, out)
}
