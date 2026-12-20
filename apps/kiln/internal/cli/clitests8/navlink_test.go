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
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d/navbake3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// navlinkArenaYAML is a level with all four link kinds: a vault wall on the floor, a high ledge to climb and drop from, and a second floor across a gap.
var navlinkArenaYAML = strings.Join([]string{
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

func TestNavLinkCLISceneYAMLAndOutputs(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "arena.scene.yaml")
	yaml := navlinkArenaYAML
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

func TestNavLinkCLIEngines(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "arena.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(navlinkArenaYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(dir, "arena.unitypackage")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"navlink", scenePath, "-o", filepath.Join(dir, "arena.navlinks.json"), "-engine", "nsgo,godot,unity,unreal", "-unitypackage", pkg, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clipose.NavlinkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range doc.Written {
		names = append(names, filepath.Base(p))
	}
	want := []string{"arena.navlinks.scene.yaml", "arena.navlinks.tscn", "arena.navlinks.unity.json", "arena.navlinks.unity.cs", "arena.navlinks.unreal.json", "arena.navlinks.unreal.py"}
	if strings.Join(names, ",") != strings.Join(want, ",") || doc.UnityPackage != pkg {
		t.Fatalf("written %v, package %q", names, doc.UnityPackage)
	}
	if info, err := os.Stat(pkg); err != nil || info.Size() == 0 {
		t.Fatalf("unitypackage: %v", err)
	}

	// The NSGo Game scene instances the input scene, and game navmesh's bake carries every link.
	raw, err := os.ReadFile(filepath.Join(dir, "arena.navlinks.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sd, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: "arena.navlinks.scene.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	fsys := os.DirFS(dir)
	resolved, err := sceneformat.Resolve(sd, sceneformat.FSScenes{FS: fsys})
	if err != nil {
		t.Fatal(err)
	}
	var g navbake3d.Geometry
	if _, err := g.AddSceneFile(resolved, fsys); err != nil {
		t.Fatal(err)
	}
	f, err := navbake3d.Bake(&g, navbake3d.Settings{}, []navbake3d.AgentType{{Name: "humanoid"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Meshes[0].Links) != doc.Links || len(f.Meshes[0].Polygons) == 0 {
		t.Fatalf("baked %d links over %d polygons, kiln found %d", len(f.Meshes[0].Links), len(f.Meshes[0].Polygons), doc.Links)
	}
}

func TestNavLinkCLIWriteScene(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "arena.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(navlinkArenaYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	var links int
	for range 2 {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"navlink", scenePath, "-write-scene", "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc clipose.NavlinkResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		links = doc.Links
	}
	raw, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatal(err)
	}
	sd, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: scenePath})
	if err != nil {
		t.Fatal(err)
	}
	got, err := sceneformat.ExtractNavLinks3D(sd)
	if err != nil {
		t.Fatal(err)
	}
	if links == 0 || len(got) != links {
		t.Fatalf("scene holds %d nav_link objects after two runs, want %d", len(got), links)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"navlink", filepath.Join(dir, "level.glb"), "-write-scene"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("-write-scene on a model exit=%d, want %d", code, clicore.ExitUsage)
	}
	if code := cliassetgraph.Run([]string{"navlink", scenePath, "-engine", "cryengine"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("unknown engine exit=%d, want %d", code, clicore.ExitUsage)
	}
}
