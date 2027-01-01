package clitest4

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// engineLODLevels builds model, a .glb in dir, with NSGo Game's scenemodel.Build and returns how many levels each drawn node's parts have, checking each level's threshold against lods and that each is coarser than the one before.
func EngineLODLevels(t *testing.T, dir, model string, lods []importsettings.ModelLOD) map[string]int {
	t.Helper()
	clitest2.WriteFile(t, filepath.Join(dir, "level.scene.yaml"), `version: 4
name: Level
layers:
  - name: main
    objects:
      - id: props
        model: `+model+`
`)
	sdata, err := os.ReadFile(filepath.Join(dir, "level.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.Parse(sdata)
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(sdoc, scene3d.NewNode("level"), scenemodel.NewAssets(os.DirFS(dir)).MaxDecodedBytes(modelfile.MaxDecodedBytes))
	if err != nil {
		t.Fatalf("scenemodel.Build: %v", err)
	}
	out := map[string]int{}
	for _, d := range built.Drawables {
		if d == nil || len(d.Parts) == 0 {
			continue
		}
		levels := max(len(d.Parts[0].LODs), 1)
		out[d.Node.Name] = levels
		for pi, p := range d.Parts {
			if max(len(p.LODs), 1) != levels {
				t.Errorf("node %q part %d has %d levels, part 0 %d", d.Node.Name, pi, len(p.LODs), levels)
			}
			for i, lv := range p.LODs {
				if i < len(lods) && lv.MinScreenRatio != lods[i].MinScreenRatio {
					t.Errorf("node %q level %d draws from %v, the sidecar says %v", d.Node.Name, i, lv.MinScreenRatio, lods[i].MinScreenRatio)
				}
				if i > 0 && lv.Triangles >= p.LODs[i-1].Triangles {
					t.Errorf("node %q level %d has %d triangles, level %d %d", d.Node.Name, i, lv.Triangles, i-1, p.LODs[i-1].Triangles)
				}
			}
		}
	}
	return out
}
