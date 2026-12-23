package clitests13

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterrainfoliage"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

func runTerrainFoliage(t *testing.T, wantCode int, args ...string) clitexpack.TerrainResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"terrain", "-seed", "7", "-resolution", "65", "-json"}, args...), nil, &stdout, &stderr); code != wantCode {
		t.Fatalf("kiln terrain %v exited %d, want %d; stderr=%s stdout=%s", args, code, wantCode, stderr.String(), stdout.String())
	}
	var doc clitexpack.TerrainResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	return doc
}

func TestTerrainFoliagePresetBuildsInNSGoGame(t *testing.T) {
	for _, preset := range sceneterrainfoliage.Presets() {
		t.Run(preset, func(t *testing.T) {
			dir := t.TempDir()
			doc := runTerrainFoliage(t, clicore.ExitOK, "-engine", "nsgo", "-out-dir", dir, "-foliage", preset)
			fr := doc.Foliage
			if fr == nil || fr.Rules != preset || len(fr.Layers) != 5 || fr.Instances == 0 {
				t.Fatalf("foliage report: %+v", fr)
			}
			_, td, err := world3d.LoadTerrainFS(os.DirFS(dir), "terrain.terrain.yaml")
			if err != nil {
				t.Fatalf("LoadTerrainFS: %v", err)
			}
			sd, err := sceneformat.Parse(readFile(t, filepath.Join(dir, "terrain.scene.yaml")))
			if err != nil {
				t.Fatal(err)
			}
			built, err := scenemodel.Build(sd, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
			if err != nil {
				t.Fatalf("scenemodel.Build: %v", err)
			}
			total := 0
			for i, fl := range built.TerrainList[0].Foliage {
				if len(fl.Parts) == 0 || fl.Doc.Mesh != td.Foliage[i].Mesh {
					t.Fatalf("foliage %s: %d parts of %s", fl.Name, len(fl.Parts), fl.Doc.Mesh)
				}
				if fl.Field.TotalCount() != fr.Layers[i].Instances {
					t.Fatalf("foliage %s: the scene scatters %d, the report says %d", fl.Name, fl.Field.TotalCount(), fr.Layers[i].Instances)
				}
				total += fl.Field.TotalCount()
			}
			if total == 0 {
				t.Fatalf("no foliage in the scene")
			}
			if preset != "temperate" {
				return
			}
			// The exported scene holds only the terrain, which kiln render draws with its foliage.
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run([]string{"render", filepath.Join(dir, "terrain.scene.yaml"), "-device", "cpu", "-cam-pos", "30,20,30", "-look-at", "0,4,0", "-size", "64x36", "-o", filepath.Join(dir, "view.png")}, nil, &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("kiln render of the exported scene exited %d: %s %s", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestTerrainFoliageRulesFileWithErosionMaps(t *testing.T) {
	dir := t.TempDir()
	rules := filepath.Join(t.TempDir(), "valley.foliagerules.yaml")
	if err := os.WriteFile(rules, []byte("layers:\n  - {name: reeds, mesh: grass:wheat, density: 1, splat: [grass], maps: [flow>0.5]}\n  - {name: crates, mesh: props/crate.glb, density: 0.01, budget: 1}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runTerrainFoliage(t, clicore.ExitFailed, "-erode", "400", "-engine", "nsgo", "-out-dir", dir, "-foliage", rules)
	got := map[string]bool{}
	for _, d := range doc.Diagnostics {
		got[d.Code] = true
		if d.File != rules {
			t.Fatalf("diagnostic %+v points elsewhere", d)
		}
	}
	if !got[sceneterrainfoliage.CodeMeshUnresolved] || !got[sceneterrainfoliage.CodeOverBudget] {
		t.Fatalf("diagnostics %+v", doc.Diagnostics)
	}
	reeds := doc.Foliage.Layers[0]
	if reeds.Coverage <= 0 || reeds.Coverage >= 0.5 || reeds.DensityMap != "terrain.reeds.density.png" {
		t.Fatalf("reeds follow the flow map: %+v", reeds)
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"terrain", "-resolution", "33", "-engine", "nsgo", "-out-dir", t.TempDir(), "-foliage", rules}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("a flow condition without -erode exited %d, want a usage error", code)
	}
	if code := cliassetgraph.Run([]string{"terrain", "-resolution", "33", "-engine", "unity", "-out-dir", t.TempDir(), "-foliage", "temperate"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("-foliage with -export unity exited %d, want a usage error", code)
	}
}
