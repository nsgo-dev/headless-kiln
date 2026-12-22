package clitests12

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestBlendFileCommands runs a Blender 5.2 file with a skinned, shape-keyed body through convert, import, inspect and check, the commands that take a model file reading it as they read an .fbx, a file saved mid-animation through -pose current and the cutscene import writes for its active actions, and a file with what kiln leaves out through convert's report.
func TestBlendFileCommands(t *testing.T) {
	dir := t.TempDir()
	copyFixture := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "formats", "blend", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	rigged := copyFixture("rigged_b52.blend")

	code, st, stderr := clitest1.RunCapture(t, "convert", rigged, "-o", filepath.Join(dir, "rigged.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
	}
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if r := res.Blend; r == nil || r.Format != "blend" || r.Version != "5.2" || r.Up != "+z" || r.Triangles != 60 || r.Skins != 1 || r.Joints != 3 || r.MorphTargets != 2 || len(r.Dropped) != 0 {
		t.Fatalf("convert: report %+v", res.Blend)
	}
	code, st, stderr = clitest1.RunCapture(t, "convert", rigged, "-o", filepath.Join(dir, "rigged.glb"))
	if code != clicore.ExitOK || !strings.Contains(st, "Blender 5.2") {
		t.Errorf("convert text: exit %d\n%s\n%s", code, st, stderr)
	}

	code, st, stderr = clitest1.RunCapture(t, "import", rigged, "-floor=false", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if imp.Blend == nil || imp.Converted != rigged+".glb" || imp.Bounds == nil {
		t.Errorf("import result %+v, report %+v", imp, imp.Blend)
	}
	for _, args := range [][]string{{"import", rigged, "-unit", "cm"}, {"import", rigged, "-up", "z"}} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}

	code, st, stderr = clitest1.RunCapture(t, "inspect", rigged, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect: exit %d\n%s\n%s", code, st, stderr)
	}
	var ins cliassemble3.InspectResult
	clitest1.DecodeOne(t, st, &ins)
	if ins.Scene.WorldBounds == nil {
		t.Errorf("inspect: no world bounds in %+v", ins.Scene)
	}
	if code, st, stderr := clitest1.RunCapture(t, "check", rigged); code != clicore.ExitOK {
		t.Errorf("check: exit %d\n%s\n%s", code, st, stderr)
	}

	posed := copyFixture("pose_b52.blend")
	code, st, stderr = clitest1.RunCapture(t, "convert", posed, "-pose", "current", "-o", filepath.Join(dir, "pose.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert -pose current: exit %d\n%s\n%s", code, st, stderr)
	}
	res = cliassemble3.ConvertResult{}
	clitest1.DecodeOne(t, st, &res)
	if r := res.Blend; r == nil || r.Pose != "current" || r.Frame == nil || *r.Frame != 7 || len(r.ActiveClips) != 3 {
		t.Errorf("convert -pose current: report %+v", res.Blend)
	}
	for _, args := range [][]string{{"convert", posed, "-pose", "bind"}, {"convert", filepath.Join(dir, "pose.glb"), "-pose", "current"}, {"import", filepath.Join(dir, "pose.glb"), "-pose", "rest"}} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}

	// An import of a file with active actions plays them in a cutscene beside the scene.
	code, st, stderr = clitest1.RunCapture(t, "import", posed, "-pose", "current", "-floor=false", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import -pose current: exit %d\n%s\n%s", code, st, stderr)
	}
	imp = clibakemaps.ImportResult{}
	clitest1.DecodeOne(t, st, &imp)
	cut, err := os.ReadFile(imp.Cutscene)
	if err != nil {
		t.Fatalf("import -pose current: cutscene %q: %v", imp.Cutscene, err)
	}
	for _, want := range []string{"gltfClip: \"Bend\"", "gltfClip: \"Puff\"", "target: pose_b52"} {
		if !strings.Contains(string(cut), want) {
			t.Errorf("cutscene has no %s:\n%s", want, cut)
		}
	}
	if code, st, stderr := clitest1.RunCapture(t, "frames", imp.Scene, "-anim", imp.Cutscene, "-fps", "2", "-size", "16x9", "-device", "cpu", "-o", filepath.Join(dir, "frames"), "-sheet=false"); code != clicore.ExitOK {
		t.Errorf("frames -anim of the import's cutscene: exit %d\n%s\n%s", code, st, stderr)
	}

	modifier := copyFixture("modifier_b52.blend")
	code, st, stderr = clitest1.RunCapture(t, "convert", modifier, "-o", filepath.Join(dir, "modifier.glb"))
	if code != clicore.ExitOK {
		t.Fatalf("convert modifier: exit %d\n%s\n%s", code, st, stderr)
	}
	for _, want := range []string{"left out geometry_nodes on GN", "left out modifier on Smooth", "left out object_type on Label"} {
		if !strings.Contains(st, want) {
			t.Errorf("convert modifier: no %q in\n%s", want, st)
		}
	}
}
