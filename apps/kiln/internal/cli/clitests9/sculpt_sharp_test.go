package clitests9

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

const hardSurfaceSculpt = "../../examples/sculpt/hard-surface.sculpt.yaml"

// hardSurfaceStats is what the stat golden holds of the example's kiln sculpt -json: the integer counts and the bounds, which carry the cross-architecture check that the 64x36 pixel golden, compared tolerantly, cannot.
type hardSurfaceStats struct {
	FeatureVertices  int        `json:"featureVertices"`
	SampledTriangles int        `json:"sampledTriangles"`
	Min              [3]float64 `json:"min"`
	Max              [3]float64 `json:"max"`
}

// TestSculptSharpExample sculpts examples/sculpt/hard-surface.sculpt.yaml at resolution 64: the result is watertight, reports feature vertices and raises no sculpt-sharp-unused, its counts and bounds match testdata/golden/hard-surface.stats.json (counts within 1%, since arm64 fuses multiply-adds and may move a vertex across a cell's sign, bounds within 2e-4 m), and its 64x36 preview matches testdata/golden/hard-surface.png tolerantly. Regenerate with go test ./internal/cli/... -run TestSculptSharpExample -update.
func TestSculptSharpExample(t *testing.T) {
	dir := t.TempDir()
	preview := filepath.Join(dir, "bracket.png")
	code, st, stderr := clitest1.RunCapture(t, "sculpt", hardSurfaceSculpt, "-resolution", "64", "-o", filepath.Join(dir, "bracket.glb"), "-preview", preview, "-size", "64x36", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, st, &sr)
	if topo, ok := sr.Topology["bracket"]; !ok || !topo.Watertight || topo.InvertedWinding {
		t.Fatalf("topology = %+v, want a watertight, outward mesh", sr.Topology)
	}
	if sr.FeatureVertices == 0 {
		t.Fatal("featureVertices is 0, want the creases placed")
	}
	for _, d := range sr.Diagnostics {
		if d.Code == diag.CodeSculptSharpUnused {
			t.Errorf("unexpected %s: %s", d.Code, d.Message)
		}
	}
	if sr.Bounds == nil {
		t.Fatal("no bounds reported")
	}
	got := hardSurfaceStats{FeatureVertices: sr.FeatureVertices, SampledTriangles: sr.SampledTriangles, Min: sr.Bounds.Min, Max: sr.Bounds.Max}

	statsPath := filepath.Join("testdata", "golden", "hard-surface.stats.json")
	pngPath := filepath.Join("testdata", "golden", "hard-surface.png")
	img := clitest1.ReadPNG(t, preview)
	if *clitest1.Update {
		data, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(statsPath, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := gametest.WritePNG(pngPath, img); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(statsPath)
	if err != nil {
		t.Fatalf("%v (go test ./internal/cli/... -run %s -update writes it)", err, t.Name())
	}
	var want hardSurfaceStats
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	within := func(g, w int) bool { return math.Abs(float64(g-w)) <= 0.01*float64(w) }
	if !within(got.FeatureVertices, want.FeatureVertices) || !within(got.SampledTriangles, want.SampledTriangles) {
		t.Errorf("featureVertices %d and sampledTriangles %d, want %d and %d within 1%%", got.FeatureVertices, got.SampledTriangles, want.FeatureVertices, want.SampledTriangles)
	}
	for c := range 3 {
		if math.Abs(got.Min[c]-want.Min[c]) > 2e-4 || math.Abs(got.Max[c]-want.Max[c]) > 2e-4 {
			t.Errorf("bounds %v to %v, want %v to %v", got.Min, got.Max, want.Min, want.Max)
			break
		}
	}
	gametest.AssertGoldenTolerant(t, pngPath, img, clitest1.PixelTolerance)
}

// TestSculptSharpUnusedCLI checks that kiln sculpt reports sculpt-sharp-unused, on the sharp line, for a sharp sphere that blends into another over k 0.05, which rounds the crease it would make, with the fix of k 0, and omits featureVertices from -json.
func TestSculptSharpUnusedCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "ball.sculpt.yaml")
	clitest2.WriteFile(t, in, "version: 1\nresolution: 64\nprimitives:\n  - shape: sphere\n    radius: 0.5\n  - shape: sphere\n    pos: [0.5, 0, 0]\n    radius: 0.3\n    k: 0.05\n    sharp: true\n")
	code, st, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "ball.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, st, &sr)
	found := false
	for _, d := range sr.Diagnostics {
		if d.Code == diag.CodeSculptSharpUnused {
			found = d.Line == 10 && d.Field == "primitives[1].sharp" && d.Severity == diag.Info && strings.Contains(d.Fix, "k: 0")
		}
	}
	if !found || sr.FeatureVertices != 0 {
		t.Fatalf("diagnostics %+v and %d feature vertices, want sculpt-sharp-unused on line 10 and none", sr.Diagnostics, sr.FeatureVertices)
	}
}
