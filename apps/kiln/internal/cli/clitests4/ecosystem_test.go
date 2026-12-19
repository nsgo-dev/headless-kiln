package clitests4

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestEcosystemCommand(t *testing.T) {
	dir := t.TempDir()

	// Generate a real sloped procedural terrain .glb to feed into `kiln ecosystem`.
	terrain, err := sceneterraingen.BuildTerrain(sceneterraingen.TerrainOptions{
		Name:   "test_terrain",
		Preset: sceneterraingen.TerrainPresetMountains,
		ResX:   40,
		ResZ:   40,
		SizeX:  48,
		SizeZ:  48,
		Height: 14,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("BuildTerrain: %v", err)
	}
	terrainGLB, _, err := sceneexportglb.ExportGLB(terrain.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB terrain: %v", err)
	}
	terrainPath := filepath.Join(dir, "mountains.glb")
	if err := os.WriteFile(terrainPath, terrainGLB, 0o644); err != nil {
		t.Fatalf("write terrain.glb: %v", err)
	}

	outDir := filepath.Join(dir, "eco_out")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"ecosystem",
		"-preset", "boreal-taiga",
		"-density", "1.2",
		"-water-level", "2.5",
		"-max-instances", "150",
		"-seed", "99",
		"-out-dir", outDir,
		"-json",
		terrainPath,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln ecosystem exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res climatops.EcosystemResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\nraw=%s", err, stdout.String())
	}
	if !res.OK || res.Command != "ecosystem" {
		t.Fatalf("unexpected result envelope: ok=%v cmd=%q err=%q", res.OK, res.Command, res.Error)
	}
	if res.Manifest.Preset != "boreal-taiga" {
		t.Fatalf("expected preset boreal-taiga, got %q", res.Manifest.Preset)
	}
	if res.Manifest.Stats.TotalInstances == 0 || res.Manifest.Stats.TotalInstances > 150 {
		t.Fatalf("unexpected totalInstances=%d", res.Manifest.Stats.TotalInstances)
	}

	// Verify all expected bundle files exist and are non-empty.
	expectedFiles := []string{
		"terrain.glb",
		"canopy.glb",
		"shrub.glb",
		"rock.glb",
		"grass.glb",
		"ecosystem.scene.yaml",
		"ecosystem.json",
	}
	for _, name := range expectedFiles {
		info, err := os.Stat(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("missing output file %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("output file %s is empty", name)
		}
	}

	// Validate ecosystem.scene.yaml as a real NSGo Game v4 scene.
	yamlBytes, err := os.ReadFile(filepath.Join(outDir, "ecosystem.scene.yaml"))
	if err != nil {
		t.Fatalf("read ecosystem.scene.yaml: %v", err)
	}
	doc, err := sceneformat.ParseWith(yamlBytes, sceneformat.ParseOptions{File: "ecosystem.scene.yaml"})
	if err != nil {
		t.Fatalf("parse ecosystem.scene.yaml: %v", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("validate ecosystem.scene.yaml: %v", err)
	}

	// Validate ecosystem.json manifest.
	manifestBytes, err := os.ReadFile(filepath.Join(outDir, "ecosystem.json"))
	if err != nil {
		t.Fatalf("read ecosystem.json: %v", err)
	}
	var manifest scenespline.EcosystemManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("unmarshal ecosystem.json: %v", err)
	}
	if len(manifest.Layers) != 4 {
		t.Fatalf("expected 4 layers in ecosystem.json, got %d", len(manifest.Layers))
	}
	for _, layer := range manifest.Layers {
		for _, inst := range layer.Instances {
			if inst.Position[1] <= 2.5 {
				t.Errorf("instance %s placed below waterline 2.5: y=%.3f", inst.ID, inst.Position[1])
			}
		}
	}
}

func TestEcosystemCommandErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer

	// Missing terrain positional argument.
	if code := cliassetgraph.Run([]string{"ecosystem"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for missing terrain arg, got %d", code)
	}

	// Invalid preset with -json returns failure JSON envelope.
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"ecosystem", "-preset", "mars-crater", "-json", "terrain.glb"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for invalid preset, got %d", code)
	}
	var env clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected JSON error envelope, got %v: %s", err, stdout.String())
	}
	if env.OK || env.Error == "" {
		t.Fatalf("expected ok=false with error message, got %+v", env)
	}
}
