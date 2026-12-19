package clitests3

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

const stackScene = `version: 4
layers:
  - name: main
    objects:
      - id: wall
        components:
          cloth3d: {width: 1, height: 1, cols: 2, rows: 2, contactGroup: layers}
      - id: sheet # keep this comment
        components:
          cloth3d: {width: 1, height: 1, cols: 2, rows: 2, contactGroup: layers, pins: [top]}
`

func TestClothSeparate(t *testing.T) {
	dir := t.TempDir()
	run := func(in, out string, options ...string) clidraw.ClothSeparation {
		t.Helper()
		code, stdout, stderr := clitest3.RunCLIForTest(t, append([]string{"cloth-separate", in, "-object", "sheet", "-o", out, "-json"}, options...)...)
		if code != clicore.ExitOK {
			t.Fatalf("%d: %s %s", code, stdout, stderr)
		}
		var rep clidraw.ClothSeparation
		clitest1.DecodeOne(t, stdout, &rep)
		return rep
	}
	in := clitest1.WriteTestFile(t, filepath.Join(dir, "original.scene.yaml"), stackScene)
	out := filepath.Join(dir, "clear.scene.yaml")
	r := run(in, out)
	if math.Abs(math.Abs(r.Translation[1])-.08) > 1e-5 || r.Translation[0] != 0 || r.Translation[2] != 0 {
		t.Fatal(r.Translation)
	}
	if string(clitest3.ReadFile(t, in)) != stackScene || !bytes.Contains(clitest3.ReadFile(t, out), []byte("# keep this comment")) {
		t.Fatal("lost scene content")
	}
	again := filepath.Join(dir, "again.scene.yaml")
	if run(out, again).Translation != (scenecore2.Vec{}) || !bytes.Equal(clitest3.ReadFile(t, out), clitest3.ReadFile(t, again)) {
		t.Fatal("second pass changed the scene")
	}
	third := clitest1.WriteTestFile(t, filepath.Join(dir, "stack.scene.yaml"), stackScene+`      - id: third
        "y": 0.14
        components:
          cloth3d: {width: 1, height: 1, cols: 2, rows: 2}
`)
	if d := run(third, filepath.Join(dir, "lift.scene.yaml"), "-along", "y", "-gap", "0.1").Translation[1]; math.Abs(d-.24) > 1e-5 {
		t.Fatalf("moved into third sheet: %g", d)
	}
}

func TestClothSeparateNested(t *testing.T) {
	dir := t.TempDir()
	src := stackScene[:strings.Index(stackScene, "      - id: sheet")] + `      - id: holder
        rotZ: 1.57079632679
        scaleX: 2
        children:
          - id: sheet
            components:
              cloth3d: {width: 0.5, height: 1, cols: 2, rows: 2}
`
	in := clitest1.WriteTestFile(t, filepath.Join(dir, "in.scene.yaml"), src)
	out := filepath.Join(dir, "clear.scene.yaml")
	code, stdout, stderr := clitest3.RunCLIForTest(t, "cloth-separate", in, "-object", "sheet", "-o", out, "-along", "-y", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("%s %s", stdout, stderr)
	}
	sc, _, err := sceneclothedit1.Load(out, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if x := sc.Built.Cloths["sheet"].Node.Local.Pos.X; math.Abs(float64(x)+.29) > 1e-5 {
		t.Fatalf("parent-local translation %g", x)
	}
}

func TestClothSeparateRefusals(t *testing.T) {
	dir := t.TempDir()
	in := clitest1.WriteTestFile(t, filepath.Join(dir, "in.scene.yaml"), stackScene)
	out := filepath.Join(dir, "out.scene.yaml")
	for _, args := range [][]string{{"-o", in}, {"-o", out, "-gap", "NaN"}, {"-o", out, "-along", "xy"}} {
		if code, _, _ := clitest3.RunCLIForTest(t, append([]string{"cloth-separate", in, "-object", "sheet"}, args...)...); code == clicore.ExitOK {
			t.Fatal(args)
		}
	}
	if string(clitest3.ReadFile(t, in)) != stackScene {
		t.Fatal("overwrote input")
	}
	constrained := clitest1.WriteTestFile(t, filepath.Join(dir, "locked.scene.yaml"), strings.Replace(stackScene, "# keep this comment", "\n        limits: {\"y\": {min: 0, max: 0}}", 1))
	if code, _, _ := clitest3.RunCLIForTest(t, "cloth-separate", constrained, "-object", "sheet", "-along", "y", "-o", out); code != clicore.ExitFailed {
		t.Fatal("ignored transform limits")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("wrote an invalid output")
	}
}
