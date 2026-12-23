package meshha

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestMeshHarborCraneGantryPresets runs the seaport and yard-rtg presets, which build the cranes kiln gen mesh gantrycrane -style seaport and rtg made, through the command line.
func TestMeshHarborCraneGantryPresets(t *testing.T) {
	dir := t.TempDir()
	for _, preset := range []string{"seaport", "yard-rtg"} {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "harborcrane",
				"-preset", preset,
				"-trolley", "0.60",
				"-hoist", "0.40",
				"-lit=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh harborcrane %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK        bool       `json:"ok"`
				Output    string     `json:"output"`
				Style     string     `json:"style"`
				Trolley   float64    `json:"trolley"`
				Hoist     float64    `json:"hoist"`
				Lit       bool       `json:"lit"`
				Seed      int64      `json:"seed"`
				Vertices  int        `json:"vertices"`
				Submeshes int        `json:"submeshes"`
				Materials []string   `json:"materials"`
				BoundsMin [3]float64 `json:"boundsMin"`
				BoundsMax [3]float64 `json:"boundsMax"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Output != outPath || doc.Style != preset || !doc.Lit || doc.Seed != 42 || doc.Trolley != 0.60 || doc.Hoist != 0.40 {
				t.Fatalf("unexpected doc for %s: %+v", preset, doc)
			}
			if doc.Vertices == 0 || doc.Submeshes < 6 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 || doc.BoundsMax[1] < 20.0 {
				t.Fatalf("%s bounds: min=%v max=%v", preset, doc.BoundsMin, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", preset, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", preset, len(g.Materials), doc.Submeshes)
			}
		})
	}
}
