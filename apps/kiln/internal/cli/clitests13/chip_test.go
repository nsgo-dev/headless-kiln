package clitests13

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// runChip chips model and returns its report.
func runChip(t *testing.T, model, out string, extra ...string) clidraw.ChipResult {
	t.Helper()
	args := append([]string{"chip", model, "-o", out, "-json"}, extra...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clidraw.ChipResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d %+v\n%s", strings.Join(args, " "), code, doc, stderr)
	}
	return doc
}

// TestChipEndToEnd chips a cube through kiln itself: the report says the result is still watertight and within budget, a second run with the same seed writes the same bytes, the output carries the damage mask with chip vertices at 1 and untouched ones at 0, and its render holds the chips along the edges.
func TestChipEndToEnd(t *testing.T) {
	dir := t.TempDir()
	cube := filepath.Join(dir, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "block", clitest1.MakeCLISharpCube(1), nil)
	out := filepath.Join(dir, "cube-chip.glb")
	doc := runChip(t, cube, out, "-preset", "stone", "-amount", "0.8", "-seed", "7", "-max-tris", "4000")
	if doc.Chips == 0 || doc.Damaged != 1 || doc.TrianglesBefore != 12 || doc.TrianglesAfter <= 12 || doc.TrianglesAfter > 4000 {
		t.Fatalf("report counts: %+v", doc.Report)
	}
	if !doc.WatertightBefore || !doc.WatertightAfter || doc.MaskAttribute != "_DAMAGE" {
		t.Fatalf("report: %+v", doc.Report)
	}
	first, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(dir, "again.glb")
	runChip(t, cube, again, "-preset", "stone", "-amount", "0.8", "-seed", "7", "-max-tris", "4000")
	second, err := os.ReadFile(again)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Error("same seed wrote different files")
	}

	sc, _, err := climesh.LoadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	var damaged, clean int
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			mask, ok := p.Mesh.Custom["_DAMAGE"]
			if !ok || len(mask.Data) != len(p.Mesh.Positions) {
				t.Fatalf("part %q has no _DAMAGE per vertex: %+v", p.MaterialExportName(), mask)
			}
			for _, v := range mask.Data {
				switch v {
				case 0:
					clean++
				case 1:
					damaged++
				default:
					t.Fatalf("mask value %g, want 0 or 1", v)
				}
			}
		}
	}
	if damaged == 0 || clean == 0 {
		t.Fatalf("mask: %d damaged and %d clean vertices", damaged, clean)
	}

	png := filepath.Join(dir, "cube-chip.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", out, "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s", code, stderr)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "chip-cube.png"), clitest2.DecodePNGFile(t, png), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestChipNothingWarns chips an open quad, whose edges bound no solid: the copy is written with a warning that says why nothing changed.
func TestChipNothingWarns(t *testing.T) {
	dir := t.TempDir()
	quad := filepath.Join(dir, "quad.glb")
	clitest3.WriteTestGLB(t, quad, "sheet", clitest1.MakeCLIFlatQuad(), nil)
	doc := runChip(t, quad, filepath.Join(dir, "out.glb"))
	if doc.Chips != 0 || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeChipNone || doc.Diagnostics[0].Severity != diag.Warning || !strings.Contains(doc.Diagnostics[0].Message, "was skipped") {
		t.Errorf("%d chips, %+v; want one chip-none warning", doc.Chips, doc.Diagnostics)
	}
}

// TestChipUsage rejects bad flags as usage errors and an over-tight budget as a failure that names it.
func TestChipUsage(t *testing.T) {
	dir := t.TempDir()
	cube := filepath.Join(dir, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "block", clitest1.MakeCLISharpCube(1), nil)
	out := filepath.Join(dir, "out.glb")
	for _, args := range [][]string{
		{"-preset", "glass"},
		{"-size", "0.1"},
		{"-depth", "3"},
		{"-mask", "bone:arm"},
		{"-protect", "sideways"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"chip", cube, "-o", out}, args...)...)
		if code != clicore.ExitUsage {
			t.Errorf("chip %v: exit %d, want usage\n%s", args, code, stderr)
		}
	}
	code, _, stderr := clitest1.RunCapture(t, "chip", cube, "-o", out, "-max-tris", "6")
	if code == clicore.ExitOK || !strings.Contains(stderr, "max-tris") {
		t.Errorf("-max-tris 6: exit %d\n%s", code, stderr)
	}
}
