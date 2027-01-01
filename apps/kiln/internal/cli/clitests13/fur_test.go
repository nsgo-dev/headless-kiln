package clitests13

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdf"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// furView frames a 1 m ball from the front with a sun over its shoulder.
const furView = `version: 4
name: FurView
environment:
  sky:
    kind: gradient
  ambientIntensity: 0.35
layers:
  - name: main
    objects:
      - id: cam
        "y": 0.15
        posZ: 2.1
        rotX: -0.07
        camera:
          fov: 40
          current: true
      - id: sun
        "y": 5
        rotX: -0.8
        rotY: 0.5
        light:
          kind: directional
          intensity: 2.5
      - id: ball
        model: ball-fur.glb
`

// TestFurShellsGolden grooms shell fur over a ball through kiln itself and holds its render: the alpha-tested shells draw strands that lean toward the camera and fuzz the silhouette.
func TestFurShellsGolden(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ball.scene.yaml"), []byte("version: 4\nname: Ball\nlayers:\n  - name: main\n    objects:\n      - id: ball\n        mesh: sphere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ball := filepath.Join(dir, "ball.glb")
	if code, _, stderr := clitest1.RunCapture(t, "export", filepath.Join(dir, "ball.scene.yaml"), "-o", ball); code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s", code, stderr)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "fur", ball, "-o", filepath.Join(dir, "ball-fur.glb"), "-format", "layers", "-shells", "16", "-length", "0.08", "-density", "0.6", "-gravity", "0.35", "-comb", "0,0,0.4", "-root-color", "#2a1a10", "-tip-color", "#e0b27a", "-json")
	var doc cmdf.FurResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK || doc.Triangles != 17*doc.SourceTriangles {
		t.Fatalf("fur: exit %d %+v\n%s", code, doc, stderr)
	}
	scene := filepath.Join(dir, "view.scene.yaml")
	if err := os.WriteFile(scene, []byte(furView), 0o644); err != nil {
		t.Fatal(err)
	}
	png := filepath.Join(dir, "fur.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", scene, "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s", code, stderr)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "fur-shells.png"), clitest2.DecodePNGFile(t, png), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}
