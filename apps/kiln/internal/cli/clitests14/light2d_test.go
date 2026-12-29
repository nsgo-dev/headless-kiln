package clitests14

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// lampScene is a 2D point light of radius 50 in the middle of a 160x120 picture.
const lampScene = `version: 4
name: lamp
virtualWidth: 160
virtualHeight: 120
layers:
  - name: main
    objects:
      - id: lamp
        x: 80
        "y": 60
        components:
          light2d: {version: 2, kind: point, color: '#ffc878', radius: 50, falloff: 2}
`

// TestRenderLight2DFallsOff renders a 2D point light, which NSGo Game draws as a radial gradient: it is brightest in the middle and dies out toward its radius instead of ending in a hard edge (nsgo-dev/nsgo-game#5245).
func TestRenderLight2DFallsOff(t *testing.T) {
	dir := t.TempDir()
	scene, out := filepath.Join(dir, "lamp.scene.yaml"), filepath.Join(dir, "lamp.png")
	if err := os.WriteFile(scene, []byte(lampScene), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "render", scene, "-size", "160x120", "-device", "cpu", "-o", out); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s\n%s", code, stdout, stderr)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	red := func(x int) int { r, _, _, _ := img.At(x, 60).RGBA(); return int(r >> 8) }
	back := red(2)
	last := red(80) - back
	if last < 150 {
		t.Fatalf("the light's middle is %d brighter than the background, want 150 or more", last)
	}
	for _, x := range []int{90, 100, 110, 120} {
		d := red(x) - back
		if d >= last {
			t.Errorf("%d px from the light the picture is %d brighter than the background, want less than the %d nearer to it", x-80, d, last)
		}
		last = d
	}
	if d := red(127) - back; d > 12 {
		t.Errorf("at 95%% of the light's radius the picture is still %d brighter than the background, want nearly none", d)
	}
}
