package clitests14

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

// TestLodgenKeepsHollowBody holds every level down to 5 % of a model's triangles to lying within 5 % of its size from it: of a chest, whose body is hollow and has a chart for each of its sides in UVs no texture uses, and of a press, whose cylinders lie closer where the levels keep the borders of their charts. The bands over the lid of the chest may take a level a fifth over its triangles.
func TestLodgenKeepsHollowBody(t *testing.T) {
	for _, kind := range []string{"chest", "press"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			model := filepath.Join(dir, kind+".glb")
			if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", kind, "-hd", "-o", model); code != clicore.ExitOK {
				t.Fatalf("gen mesh: exit %d\n%s", code, stderr)
			}
			code, stdout, stderr := clitest1.RunCapture(t, "lodgen", model, "-ratios", "1,0.3,0.15,0.05", "-material-lod", "none", "-out-dir", filepath.Join(dir, "lod"), "-json")
			if code != clicore.ExitOK {
				t.Fatalf("lodgen: exit %d\n%s", code, stderr)
			}
			var doc cliuv.LodgenResult
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
				t.Fatalf("lodgen: %v\n%s", err, stdout)
			}
			for _, lv := range doc.Levels[1:] {
				if 5*lv.Triangles > 6*lv.TargetTriangles || lv.MaxError > 0.05*doc.BoundingDiagonal {
					t.Errorf("LOD%d: %d triangles of the %d asked lie %.1f %% of the model's size from it", lv.Level, lv.Triangles, lv.TargetTriangles, 100*lv.MaxError/doc.BoundingDiagonal)
				}
			}
		})
	}
}
