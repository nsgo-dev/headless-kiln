package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

func TestNavLinkCLISceneYAMLAndOutputs(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "arena.scene.yaml")
	yaml := strings.Join([]string{
		"version: 4",
		"name: arena",
		"layers:",
		"  - name: main",
		"    objects:",
		"      - id: floor_a",
		"        mesh: box",
		"        x: 3",
		"        \"y\": -0.25",
		"        z: 2",
		"        scaleX: 6",
		"        scaleY: 0.5",
		"        scaleZ: 4",
		"      - id: vault_wall",
		"        mesh: box",
		"        x: 3",
		"        \"y\": 0.45",
		"        z: 2",
		"        scaleX: 0.3",
		"        scaleY: 0.9",
		"        scaleZ: 4",
		"      - id: high_ledge",
		"        mesh: box",
		"        x: 0.75",
		"        \"y\": 0.75",
		"        z: 2",
		"        scaleX: 1.5",
		"        scaleY: 1.5",
		"        scaleZ: 4",
		"      - id: floor_b",
		"        mesh: box",
		"        x: 9.5",
		"        \"y\": -0.25",
		"        z: 2",
		"        scaleX: 3",
		"        scaleY: 0.5",
		"        scaleZ: 4",
		"",
	}, "\n")
	if err := os.WriteFile(scenePath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	outJSON := filepath.Join(dir, "offmesh_links.json")
	debugGLB := filepath.Join(dir, "navlinks_debug.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"navlink", scenePath,
		"-o", outJSON,
		"-debug-mesh", debugGLB,
		"-cell-size", "0.5",
		"-max-drop", "4.0",
		"-max-jump-dist", "3.5",
		"-max-jump-height", "1.2",
		"-max-climb", "2.5",
		"-min-spacing", "1.5",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("Run exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.NavlinkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "navlink" {
		t.Fatalf("unexpected envelope: %+v", doc.JSONResult)
	}
	if doc.Links == 0 || doc.Stats.JumpGap == 0 || doc.Stats.DropDown == 0 || doc.Stats.Vault == 0 || doc.Stats.ClimbUp == 0 {
		t.Fatalf("expected all 4 link types, got stats=%+v", doc.Stats)
	}

	// Verify exported JSON file parses cleanly back into scene.NavLinkSet.
	raw, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read offmesh_links.json: %v", err)
	}
	var set scenelighting.NavLinkSet
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatalf("unmarshal offmesh_links.json: %v", err)
	}
	if len(set.Links) != doc.Links {
		t.Fatalf("file links=%d != stdout links=%d", len(set.Links), doc.Links)
	}

	// Verify exported debug GLB exists and loads cleanly.
	info, err := os.Stat(debugGLB)
	if err != nil || info.Size() == 0 {
		t.Fatalf("navlinks_debug.glb missing or empty: err=%v", err)
	}
	sc, ds, _, err := clispatial.LoadModelFile(debugGLB, clicore.ModelVars{})
	if err != nil || len(sceneclothedit3.WorldMeshes(sc)) == 0 {
		t.Fatalf("loadModelFile navlinks_debug.glb failed: err=%v diags=%v", err, ds)
	}
}

func TestNavLinkCLIUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"navlink"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("no args exit=%d, want %d", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"navlink", "level.glb", "-cell-size", "0"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("zero cell-size exit=%d, want %d", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"navlink", "level.glb", "-debug-mesh", "out.obj"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("non-glb debug-mesh exit=%d, want %d", code, clicore.ExitUsage)
	}
}
