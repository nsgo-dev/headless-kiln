package clitests15

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// sceneProject is a directory a/ holding level.scene.yaml, a lit scene of a/models/crate.glb, beside an empty other/, with the test running in it.
func sceneProject(t *testing.T) (scene, model string) {
	t.Helper()
	t.Chdir(t.TempDir())
	model = filepath.Join("a", "models", "crate.glb")
	scene = filepath.Join("a", "level.scene.yaml")
	runOK(t, "gen", "mesh", "crate", "-o", model)
	runOK(t, "lighting", model, "-style", "rembrandt", "-o", scene)
	return scene, model
}

func runOK(t *testing.T, args ...string) string {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout, stderr)
	}
	return stdout
}

// TestSceneOutputsLoad runs every command that writes a changed copy of a scene, or a new scene of a model, to its default output and to a directory above the input: kiln check loads each, its model found.
func TestSceneOutputsLoad(t *testing.T) {
	scene, model := sceneProject(t)
	path := []string{"-points", "0,0,0;2,0,0", "-spacing", "2"}
	for _, tc := range []struct {
		out  string
		args []string
	}{
		{"a/level-snow.scene.yaml", []string{"mood", scene, "-preset", "snow"}},
		{"mood.scene.yaml", []string{"mood", scene, "-preset", "snow", "-post", "preset", "-o", "mood.scene.yaml"}},
		{"again.scene.yaml", []string{"mood", "mood.scene.yaml", "-preset", "horror", "-o", "again.scene.yaml"}},
		{"a/level-product.scene.yaml", []string{"lighting", scene, "-style", "product"}},
		{"a/models/crate-product.scene.yaml", []string{"lighting", model, "-style", "product"}},
		{"lighting.scene.yaml", []string{"lighting", scene, "-o", "lighting.scene.yaml"}},
		{"model-lighting.scene.yaml", []string{"lighting", model, "-o", "model-lighting.scene.yaml"}},
		{"a/level-isometric.scene.yaml", []string{"camera", scene, "-preset", "isometric"}},
		{"camera.scene.yaml", []string{"camera", scene, "-preset", "isometric", "-o", "camera.scene.yaml"}},
		{"a/level.vcams.scene.yaml", []string{"vcams", scene}},
		{"vcams.scene.yaml", []string{"vcams", scene, "-o", "vcams.scene.yaml"}},
		{"a/level.decals.scene.yaml", []string{"decals", scene}},
		{"decals.scene.yaml", []string{"decals", scene, "-o", "decals.scene.yaml"}},
		{"daylight.scene.yaml", []string{"daylight", "-scene-in", scene, "-scene-out", "daylight.scene.yaml", "-hour", "9"}},
		{"tod_12h.scene.yaml", []string{"daylight", "-scene-in", scene, "-scenes-dir", "."}},
		{"pathplace.scene.yaml", append([]string{"pathplace", model, "-scene-in", scene, "-o", "pathplace.scene.yaml"}, path...)},
		{"a/level-snow.scene.yaml", []string{"snow", scene}},
		{"a/level.navlinks.scene.yaml", []string{"navlink", scene, "-engine", "nsgo"}},
	} {
		runOK(t, tc.args...)
		raw, err := os.ReadFile(tc.out)
		if err != nil {
			t.Errorf("kiln %s wrote no %s", strings.Join(tc.args, " "), tc.out)
			continue
		}
		if !strings.Contains(string(raw), "crate.glb") && !strings.Contains(string(raw), "level.scene.yaml") {
			t.Errorf("%s does not name the crate", tc.out)
		}
		if code, stdout, stderr := clitest1.RunCapture(t, "check", tc.out); code != clicore.ExitOK {
			t.Errorf("kiln %s: kiln check %s exits %d\n%s%s", strings.Join(tc.args, " "), tc.out, code, stdout, stderr)
		}
	}
}

// TestSceneOutputOutOfReach: a scene cannot name a file above its own directory, so an output elsewhere is refused before anything is written, and a scene whose own files name others from its directory stays beside them.
func TestSceneOutputOutOfReach(t *testing.T) {
	scene, model := sceneProject(t)
	path := []string{"-points", "0,0,0;5,0,0", "-spacing", "2"}
	inst := clitest1.WriteTestFile(t, filepath.Join("a", "outer.scene.yaml"), "version: 4\nname: outer\nlayers:\n  - name: main\n    objects:\n      - id: inner\n        scene: level.scene.yaml\n")
	for _, tc := range []struct {
		out  string
		args []string
	}{
		{"other/x.scene.yaml", []string{"mood", scene, "-preset", "snow"}},
		{"a/sub/x.scene.yaml", []string{"mood", scene, "-preset", "snow"}},
		{"other/x.scene.yaml", []string{"lighting", scene}},
		{"other/x.scene.yaml", []string{"lighting", model}},
		{"other/x.scene.yaml", []string{"camera", scene, "-preset", "isometric"}},
		{"other/x.scene.yaml", []string{"camera", model, "-preset", "isometric"}},
		{"other/x.scene.yaml", []string{"vcams", scene}},
		{"other/x.scene.yaml", []string{"vcams", model}},
		{"other/x.scene.yaml", []string{"decals", scene}},
		{"other/x.scene.yaml", append([]string{"pathplace", model}, path...)},
		{"x.scene.yaml", []string{"mood", inst, "-preset", "snow"}},
	} {
		code, _, stderr := clitest1.RunCapture(t, append(tc.args, "-o", tc.out)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, "must be ") {
			t.Errorf("kiln %s -o %s: exit %d %s; want it refused", strings.Join(tc.args, " "), tc.out, code, stderr)
		}
		if _, err := os.Stat(tc.out); err == nil {
			t.Errorf("kiln %s wrote %s", strings.Join(tc.args, " "), tc.out)
		}
	}
	for _, args := range [][]string{
		{"daylight", "-scene-in", scene, "-scene-out", "other/x.scene.yaml", "-hour", "9"},
		{"daylight", "-scene-in", scene, "-scenes-dir", "other"},
		{"navlink", scene, "-engine", "nsgo", "-out-dir", "."},
		{"gen", "kit", "dungeon", "-o", "m/d.glb", "-scene", "other/d.scene.yaml"},
		{"terraintile", "-tiles", "1x1", "-out-dir", "tiles", "-scene", "other/t.scene.yaml"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage || !strings.Contains(stderr, "must be ") {
			t.Errorf("kiln %s: exit %d %s; want it refused", strings.Join(args, " "), code, stderr)
		}
	}
	// A scene of shapes alone names no file and goes anywhere.
	shapes := clitest1.WriteTestFile(t, "shapes.scene.yaml", "version: 4\nname: shapes\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: 4\n        camera:\n          current: true\n      - id: box\n        mesh: box\n")
	runOK(t, "mood", shapes, "-preset", "snow", "-o", "other/shapes.scene.yaml")
}

// TestSpawnsSceneOfOBJ: NSGo Game does not load an .obj level, so the scene of its markers lies beside the .glb it draws instead.
func TestSpawnsSceneOfOBJ(t *testing.T) {
	t.Chdir(t.TempDir())
	level := clitest1.WriteTestFile(t, "floor.obj", "o floor\nv -8 0 -8\nv 8 0 -8\nv 8 0 8\nv -8 0 8\nf 1 4 3 2\n")
	runOK(t, "spawns", level, "-engine", "nsgo")
	raw, err := os.ReadFile(filepath.Join("out", "floor.spawns.scene.yaml"))
	if err != nil || !strings.Contains(string(raw), "model: floor-spawns.glb") {
		t.Errorf("scene %v:\n%s", err, raw)
	}
}
