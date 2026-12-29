package clitests15

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// depthRoom is a room of a few boxes 2.5 to 9 m from a camera whose planes are 0.1 and 1000.
const depthRoom = `version: 4
name: room
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.6
        posZ: 6
        camera:
          current: true
          fov: 60
          near: 0.1
          far: 1000
      - {id: near, mesh: box, x: -1, "y": 0.5, posZ: 3}
      - {id: middle, mesh: box, x: 1, "y": 0.5, posZ: 0}
      - {id: wall, mesh: box, "y": 2, posZ: -3, scaleX: 12, scaleY: 4, scaleZ: 0.2}
`

// greyLevels counts the different 8-bit levels of the picture at path.
func greyLevels(t *testing.T, path string) int {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	levels := map[uint32]bool{}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			r, _, _, _ := img.At(x, y).RGBA()
			levels[r>>8] = true
		}
	}
	return len(levels)
}

// depthRangeOf runs kiln with -json and returns the depthRange it reports, itself or in the manifest of its frames.
func depthRangeOf(t *testing.T, args ...string) []float32 {
	t.Helper()
	var res struct {
		DepthRange []float32 `json:"depthRange"`
		Manifest   struct {
			DepthRange []float32 `json:"depthRange"`
		} `json:"manifest"`
	}
	if err := json.Unmarshal([]byte(runOK(t, append(args, "-json", "-device", "cpu")...)), &res); err != nil {
		t.Fatal(err)
	}
	if res.DepthRange == nil {
		return res.Manifest.DepthRange
	}
	return res.DepthRange
}

// TestDepthRangeFitsTheView: without -depth-range a depth picture spreads over what the view shows, whatever the camera's planes, and the report gives the range; a range given is used as it is.
func TestDepthRangeFitsTheView(t *testing.T) {
	t.Chdir(t.TempDir())
	scene := clitest1.WriteTestFile(t, "room.scene.yaml", depthRoom)
	for _, tc := range []struct {
		out  string
		args []string
	}{
		{"shading.png", []string{"render", scene, "-size", "64x48", "-shading", "depth", "-o", "shading.png"}},
		{"fast.png", []string{"render", scene, "-size", "64x48", "-shading", "depth", "-fast", "-o", "fast.png"}},
	} {
		r := depthRangeOf(t, tc.args...)
		if len(r) != 2 || r[0] < 1.5 || r[0] > 3 || r[1] < 8 || r[1] > 14 {
			t.Errorf("kiln %s: range %v, want about 2.5 to 9", strings.Join(tc.args, " "), r)
		}
		if n := greyLevels(t, tc.out); n < 8 {
			t.Errorf("%s has %d grey levels", tc.out, n)
		}
	}
	r := depthRangeOf(t, "render", scene, "-size", "64x48", "-passes", "depth", "-o", "beauty.png")
	pass, err := filepath.Glob("beauty*depth*.png")
	if err != nil || len(pass) != 1 {
		t.Fatalf("depth passes %v %v", pass, err)
	}
	if n := greyLevels(t, pass[0]); len(r) != 2 || n < 8 {
		t.Errorf("%s has %d grey levels over %v", pass[0], n, r)
	}
	if r := depthRangeOf(t, "render", scene, "-size", "64x48", "-shading", "depth", "-depth-range", "2,20", "-o", "given.png"); len(r) != 2 || r[0] != 2 || r[1] != 20 {
		t.Errorf("-depth-range 2,20 gave %v", r)
	}
	if r := depthRangeOf(t, "render", scene, "-size", "64x48", "-o", "plain.png"); r != nil {
		t.Errorf("a picture without depth reports the range %v", r)
	}
	runOK(t, "gen", "mesh", "crate", "-o", "crate.glb")
	if r := depthRangeOf(t, "views", "crate.glb", "-size", "48x48", "-shading", "depth", "-o", "views.png"); len(r) != 2 || greyLevels(t, "views.png") < 8 {
		t.Errorf("views: range %v, %d grey levels", r, greyLevels(t, "views.png"))
	}
}

// TestDepthRangeHoldsThroughAClip: every frame of a clip shares one range, also when a run renders only some of them, so depth does not flicker.
func TestDepthRangeHoldsThroughAClip(t *testing.T) {
	walk := walkingBody(t)
	all := depthRangeOf(t, "frames", walk, "-clip", "walk", "-fps", "4", "-size", "32x32", "-shading", "depth", "-o", "all")
	one := depthRangeOf(t, "frames", walk, "-clip", "walk", "-fps", "4", "-size", "32x32", "-shading", "depth", "-only", "2", "-o", "one")
	if len(all) != 2 || len(one) != 2 || all[0] != one[0] || all[1] != one[1] {
		t.Errorf("the whole clip's range %v, one frame's %v", all, one)
	}
}

// TestCamtrackNamesItsModel: a camera path made on a model names it as its scene, so frames plays it on that model without a warning.
func TestCamtrackNamesItsModel(t *testing.T) {
	t.Chdir(t.TempDir())
	runOK(t, "gen", "mesh", "crate", "-o", "m/crate.glb")
	runOK(t, "camtrack", "m/crate.glb", "-duration", "1", "-fps", "4", "-o", "m/orbit.cutscene.yaml")
	raw, err := os.ReadFile("m/orbit.cutscene.yaml")
	if err != nil || !strings.Contains(string(raw), "scene: crate.glb") {
		t.Errorf("the cutscene (%v) names no scene:\n%.300s", err, raw)
	}
	if ds := withCode(diagnosticsOf(t, "frames", "m/crate.glb", "-anim", "m/orbit.cutscene.yaml", "-size", "24x24", "-fps", "2", "-device", "cpu", "-o", "f"), diag.CodeAnimSceneMismatch); len(ds) != 0 {
		t.Errorf("frames on the same model: %q", ds)
	}
}
