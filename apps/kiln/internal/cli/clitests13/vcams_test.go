package clitests13

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/vcams"
)

// vcamsHall is a 44 x 12 m floor block with its top at y 0, split into a west and an east camera zone.
const vcamsHall = `version: 4
name: hall
layers:
  - name: main
    objects:
      - id: floor
        mesh: box
        x: 22
        "y": -0.5
        posZ: 6
        scaleX: 44
        scaleY: 1
        scaleZ: 12
      - id: west
        groups: [camera_zone]
        x: 11
        "y": 1.5
        posZ: 6
        scaleX: 22
        scaleY: 5
        scaleZ: 12
      - id: east
        groups: [camera_zone]
        x: 33
        "y": 1.5
        posZ: 6
        scaleX: 22
        scaleY: 5
        scaleZ: 12
`

func runVcams(t *testing.T, args ...string) clipose.VcamsResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"vcams"}, append(args, "-json")...)...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln vcams %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var res clipose.VcamsResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if !res.OK || res.Vcams == nil || res.Walk == nil {
		t.Fatalf("kiln vcams %v: %s", args, stdout)
	}
	return res
}

// TestVcamsScene writes the hall's cameras beside it, which NSGo Game parses with its physics and vcam components, walks from the west zone into the east one inside each confiner, writes the same bytes twice and leaves the input alone.
func TestVcamsScene(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hall.scene.yaml")
	if err := os.WriteFile(in, []byte(vcamsHall), 0o644); err != nil {
		t.Fatal(err)
	}
	out, preview := filepath.Join(dir, "hall.vcams.scene.yaml"), filepath.Join(dir, "png", "hall.png")
	res := runVcams(t, in, "-preview", preview)
	if res.Output != out || res.Preview != preview || !res.Placeholder || len(res.Diagnostics) != 0 {
		t.Fatalf("output %q, preview %q, placeholder %v, diagnostics %v", res.Output, res.Preview, res.Placeholder, res.Diagnostics)
	}
	if res.Vcams.Split != vcams.SplitZones || len(res.Vcams.Zones) != 2 || res.Vcams.Zones[0].Name != "west" {
		t.Fatalf("zones %+v", res.Vcams.Zones)
	}
	if w := res.Walk; len(w.Switches) != 1 || w.Switches[0].From != "vcam_west" || w.Switches[0].To != "vcam_east" || w.Outside != 0 {
		t.Fatalf("walk %+v", w)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{Components: vcams.Registry()})
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if _, err := sceneformat.BuildVCamDirector(sceneformat.VCamBuildOptions{Doc: doc}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"floor", "west", "player", "vcam_west", "vcam_west_trigger", "vcam_east_confiner"} {
		if !strings.Contains(string(data), "id: "+id+"\n") {
			t.Errorf("the written scene has no %s:\n%s", id, data)
		}
	}
	if got, _ := os.ReadFile(in); string(got) != vcamsHall {
		t.Error("the input scene changed")
	}
	runVcams(t, in, "-o", filepath.Join(dir, "again.scene.yaml"))
	again, err := os.ReadFile(filepath.Join(dir, "again.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, again) {
		t.Fatal("two runs wrote different scenes")
	}
	f, err := os.Open(preview)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if img, err := png.Decode(f); err != nil || img.Bounds().Dx() != vcams.MaxPreview {
		t.Fatalf("preview %v, %v", img, err)
	}
}

// TestVcamsWriteScene adds the cameras to the scene itself, and a rerun replaces them with the same bytes.
func TestVcamsWriteScene(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hall.scene.yaml")
	if err := os.WriteFile(in, []byte(vcamsHall), 0o644); err != nil {
		t.Fatal(err)
	}
	runVcams(t, in, "-write-scene")
	first, _ := os.ReadFile(in)
	runVcams(t, in, "-write-scene")
	second, _ := os.ReadFile(in)
	if !bytes.Equal(first, second) || !strings.Contains(string(first), "vcam_trigger:") {
		t.Fatalf("rerun changed the scene:\n%s\n---\n%s", first, second)
	}
}

// TestVcamsMap writes a 2D scene of spawnwaves' tower defence map with a camera zone per region of its road.
func TestVcamsMap(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "td.vcams.scene.yaml")
	raw, err := os.ReadFile(spawnwavesTD)
	if err != nil {
		t.Fatal(err)
	}
	res := runVcams(t, clitest1.WriteTestFile(t, filepath.Join(dir, "td.tmx"), string(raw)), "-o", out)
	if res.Vcams.Dimension != vcams.Dim2D || len(res.Vcams.Zones) == 0 {
		t.Fatalf("result %+v", res.Vcams)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{Components: vcams.Registry()})
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if doc.Has3D() || doc.Layers[0].Tilemap == nil || doc.Layers[0].Tilemap.Source != "td.tmx" {
		t.Fatalf("2D scene:\n%s", data)
	}
}

func TestVcamsUsage(t *testing.T) {
	for _, args := range [][]string{
		{spawnwavesTD, "-write-scene"},
		{spawnwavesTD, "-pitch", "70"},
		{"level.scene.yaml", "-view", "320x180"},
		{"level.scene.yaml", "-pitch", "10"},
		{"level.scene.yaml", "-split", "rooms"},
	} {
		if code, stdout, _ := clitest1.RunCapture(t, append([]string{"vcams"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("kiln vcams %v: exit %d, want usage\n%s", args, code, stdout)
		}
	}
}
