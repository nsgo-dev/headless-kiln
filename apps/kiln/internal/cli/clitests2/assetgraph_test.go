package clitests2

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// assetgraphProject writes a scene naming a material, a model a pipeline builds from a sculpt but has not built yet, and an unused texture.
func assetgraphProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string]string{
		"level.scene.yaml":              "version: 4\nlayers:\n  - name: main\n    objects:\n      - id: floor\n        mesh: plane\n        material: materials/floor.material.yaml\n      - id: rock\n        model: models/rock.glb\n",
		"materials/floor.material.yaml": "type: material\nversion: 1\nname: Floor\nbaseColor: '#808080'\n",
		"models/rock.sculpt.yaml":       "version: 1\n",
		"assets.pipeline.yaml":          "steps:\n  rock:\n    command: sculpt\n    args: [models/rock.sculpt.yaml, -o, models/rock.glb]\n    inputs: [models/rock.sculpt.yaml]\n    outputs: [models/rock.glb]\n",
		"textures/old.png":              "not decoded",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAssetgraphReportsMissingAndUnusedAndFailsWithStrict(t *testing.T) {
	dir := assetgraphProject(t)
	dot := filepath.Join(t.TempDir(), "graph.dot")
	code, out, stderr := clitest1.RunCapture(t, "assetgraph", "-json", "-dot", dot, dir)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr %s, stdout %s", code, stderr, out)
	}
	var doc cliassetgraph.AssetgraphResult
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.Report == nil {
		t.Fatalf("result = %s", out)
	}
	if !slices.Equal(doc.Unused, []string{"textures/old.png"}) {
		t.Errorf("unused = %v, want textures/old.png (the pipeline reaches the sculpt)", doc.Unused)
	}
	if len(doc.Missing) != 1 || doc.Missing[0].Target != "models/rock.glb" || doc.Missing[0].ProducedBy != "assets.pipeline.yaml step rock" {
		t.Errorf("missing = %+v", doc.Missing)
	}
	var found bool
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeMissingAsset {
			found = true
			if d.Severity != diag.Warning || d.File != filepath.Join(dir, "level.scene.yaml") || d.Line != 9 || !strings.Contains(d.Fix, "assets.pipeline.yaml") {
				t.Errorf("missing-asset diagnostic = %+v", d)
			}
		}
	}
	if !found {
		t.Errorf("no missing-asset diagnostic in %+v", doc.Diagnostics)
	}
	data, err := os.ReadFile(dot)
	if err != nil || !strings.Contains(string(data), `"level.scene.yaml" -> "materials/floor.material.yaml"`) {
		t.Errorf("DOT file: %v\n%s", err, data)
	}

	code, out, _ = clitest1.RunCapture(t, "assetgraph", "-strict", dir)
	if code != clicore.ExitFailed || !strings.Contains(out, "missing-asset") {
		t.Errorf("-strict exit %d, stdout %s", code, out)
	}
	if !strings.Contains(out, "unused:\n  textures/old.png") {
		t.Errorf("text report lacks the unused texture:\n%s", out)
	}
	if code, _, _ := clitest1.RunCapture(t, "assetgraph", "-root", "nothing.scene.yaml", dir); code != clicore.ExitFailed {
		t.Errorf("a root that names nothing exits %d", code)
	}
}
