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

func TestAssetgraphWritesAndChecksAssetGroups(t *testing.T) {
	dir := assetgraphProject(t)
	out := filepath.Join(t.TempDir(), "groups.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "assetgraph", "-json", "-groups", out, "-group-label", "levels=*.scene.yaml", dir)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr %s, stdout %s", code, stderr, stdout)
	}
	var doc cliassetgraph.AssetgraphResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.GroupsFile != out || doc.AssetGroups == nil || len(doc.AssetGroups.Groups) != 1 {
		t.Fatalf("result = %s", stdout)
	}
	g := doc.AssetGroups.Groups[0]
	if g.Name != "level.scene.yaml" || !slices.Equal(g.Files, []string{"level.scene.yaml", "materials/floor.material.yaml"}) || !slices.Equal(g.Labels, []string{"level.scene.yaml", "levels"}) {
		t.Errorf("group = %+v", g)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "# yaml-language-server: $schema=https://nsgo.games/schemas/assets-groups.v1.json\nversion: 1\ngroups:\n  - name: level.scene.yaml\n    include: [level.scene.yaml, materials/floor.material.yaml]\n    labels: [level.scene.yaml, levels]\n"
	if string(data) != want {
		t.Errorf("manifest:\n%s\nwant\n%s", data, want)
	}
	var ungrouped bool
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeAssetUngrouped && d.File == filepath.Join(dir, "textures", "old.png") && d.Severity == diag.Warning {
			ungrouped = true
		}
	}
	if !ungrouped {
		t.Errorf("no asset-ungrouped warning for the unused texture in %+v", doc.Diagnostics)
	}

	// Written into the directory, the manifest is not itself an ungrouped file on the next run.
	inside := filepath.Join(dir, "groups.yaml")
	for i := 0; i < 2; i++ {
		if code, stdout, _ := clitest1.RunCapture(t, "assetgraph", "-groups", inside, dir); code != clicore.ExitOK || strings.Contains(stdout, "groups.yaml: warning") || !strings.Contains(stdout, "asset groups ("+inside+"): 1 groups, 1 ungrouped") {
			t.Errorf("run %d with the manifest inside: exit %d\n%s", i, code, stdout)
		}
	}
	if err := os.Remove(inside); err != nil {
		t.Fatal(err)
	}

	// A hand-edited manifest that lists the scene twice and leaves the material out fails the check.
	edited := filepath.Join(t.TempDir(), "edited.yaml")
	if err := os.WriteFile(edited, []byte("version: 1\ngroups:\n  - name: a\n    include: [\"*.scene.yaml\"]\n  - name: b\n    include: [level.scene.yaml]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ = clitest1.RunCapture(t, "assetgraph", "-groups-check", edited, "-group-max", "10", dir)
	if code != clicore.ExitFailed {
		t.Fatalf("-groups-check exit %d, stdout %s", code, stdout)
	}
	for _, s := range []string{"asset-in-two-groups", "asset-ungrouped", "group-too-large", "asset groups (" + edited + "): 2 groups, 2 ungrouped, 1 in two groups"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("-groups-check output lacks %q:\n%s", s, stdout)
		}
	}

	// -platform lays resources/ out; a 5 MiB resource in the main package is past WeChat's 4 MiB.
	if err := os.MkdirAll(filepath.Join(dir, "resources", "boot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "resources", "boot", "big.bin"), make([]byte, 5<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ = clitest1.RunCapture(t, "assetgraph", "-json", "-groups", out, "-platform", "wechat", dir)
	if code != clicore.ExitFailed {
		t.Fatalf("-platform wechat exit %d, stdout %s", code, stdout)
	}
	doc = cliassetgraph.AssetgraphResult{}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Subpackages == nil || doc.Subpackages.Target != "minigame_wechat" || len(doc.Subpackages.Packages) != 1 || doc.Subpackages.Packages[0].Bytes != 5<<20 {
		t.Errorf("subpackages = %+v", doc.Subpackages)
	}
	var tooLarge bool
	for _, d := range doc.Diagnostics {
		tooLarge = tooLarge || d.Code == diag.CodeSubpackageTooLarge && strings.Contains(d.Message, "the main package is 5.0 MiB, past the 4.0 MiB a WeChat mini game holds")
	}
	if !tooLarge {
		t.Errorf("no subpackage-too-large in %+v", doc.Diagnostics)
	}

	for _, args := range [][]string{
		{"-group-max", "1MiB", dir},
		{"-groups", out, "-groups-check", edited, dir},
		{"-groups", filepath.Join(t.TempDir(), "groups.json"), dir},
		{"-groups", out, "-platform", "steam", dir},
		{"-groups", out, "-group-label", "nolabel", dir},
		{"-groups", out, "-group-max", "lots", dir},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"assetgraph"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("assetgraph %v exits %d, want a usage error", args, code)
		}
	}
}
