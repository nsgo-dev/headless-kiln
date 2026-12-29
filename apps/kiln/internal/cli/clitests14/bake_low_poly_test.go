package clitests14

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// bakeResult runs kiln bakemaps and returns its report and the fix of its bake-rays-missed warning, "" without one.
func bakeResult(t *testing.T, args ...string) (clibakemaps.BakemapsResult, string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"bakemaps", "-json", "-size", "128", "-maps", "normal"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("bakemaps %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var doc clibakemaps.BakemapsResult
	clitest1.DecodeOne(t, stdout, &doc)
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeBakeRaysMissed {
			return doc, d.Fix
		}
	}
	return doc, ""
}

// TestBakemapsLowPolyHoldsADenseShape bakes a smooth rock of 20,480 triangles, dense enough for NSGo Game to simplify in clusters, onto the 400 triangles kiln makes of it: they stay so close to the rock that nearly every ray finds it (nsgo-dev/nsgo-game#5246).
func TestBakemapsLowPolyHoldsADenseShape(t *testing.T) {
	dir := t.TempDir()
	rock, dense := filepath.Join(dir, "rock.glb"), filepath.Join(dir, "dense.glb")
	for _, args := range [][]string{{"gen", "mesh", "rock", "-o", rock}, {"subdiv", rock, "-levels", "2", "-o", dense}} {
		if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
	}
	doc, fix := bakeResult(t, dense, "-target-tris", "400", "-o", filepath.Join(dir, "low.glb"))
	if doc.HighTriangles < 16384 || doc.LowTriangles > 400 {
		t.Fatalf("baked %d triangles onto %d, want 16384 or more onto at most 400", doc.HighTriangles, doc.LowTriangles)
	}
	if doc.RayHitRate < 0.98 || fix != "" {
		t.Errorf("hit rate %v (fix %q), want 0.98 or more and no warning", doc.RayHitRate, fix)
	}
}

// TestBakemapsWarnsOfMissedRays bakes a box onto a -low plane that lies beside it for the most part.
func TestBakemapsWarnsOfMissedRays(t *testing.T) {
	dir := t.TempDir()
	high, low := filepath.Join(dir, "box.cad.yaml"), filepath.Join(dir, "low.obj")
	for p, s := range map[string]string{
		high: clitest1.InternalTestBakeCADYAML,
		low:  "v 0 0.12 0\nv 8 0.12 0\nv 8 0.12 8\nv 0 0.12 8\nvt 0 0\nvt 1 0\nvt 1 1\nvt 0 1\nf 4/4 3/3 2/2 1/1\n",
	} {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc, fix := bakeResult(t, high, "-low", low, "-o", filepath.Join(dir, "out.glb"))
	if doc.Misses == 0 || doc.RayHitRate >= clibakemaps.MinBakeHitRate {
		t.Fatalf("hit rate %v with %d misses, want most rays to miss", doc.RayHitRate, doc.Misses)
	}
	if !strings.Contains(fix, "-cage-offset") || !strings.Contains(fix, "-low") {
		t.Errorf("bake-rays-missed fix %q, want one for a -low mesh", fix)
	}
}
