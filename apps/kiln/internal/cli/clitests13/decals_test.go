package clitests13

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/decalset"
)

// decalsRoom is a 6 x 6 m room open to the camera with a pipe along the back wall, a ledge over the back right corner and a crate that is a keep-out.
const decalsRoom = `version: 4
name: room
environment:
  ambientIntensity: 0.45
  tonemapping: none
layers:
  - name: main
    objects:
      - {id: cam, "y": 2.2, posZ: 5.2, rotX: -0.3, camera: {fov: 62, current: true}}
      - {id: sun, "y": 4, rotX: -0.8, rotY: 0.5, light: {kind: directional, color: '#ffffff', intensity: 0.9}}
      - {id: floor, mesh: box, tint: '#9a948c', "y": -0.05, scaleX: 6, scaleY: 0.1, scaleZ: 6}
      - {id: back, mesh: box, tint: '#c8c0b0', "y": 1.5, posZ: -3.05, scaleX: 6.2, scaleY: 3, scaleZ: 0.1}
      - {id: left, mesh: box, tint: '#c8c0b0', x: -3.05, "y": 1.5, scaleX: 0.1, scaleY: 3, scaleZ: 6}
      - {id: right, mesh: box, tint: '#c8c0b0', x: 3.05, "y": 1.5, scaleX: 0.1, scaleY: 3, scaleZ: 6}
      - {id: pipe, mesh: box, tint: '#6d7780', x: -0.5, "y": 1.9, posZ: -2.85, scaleX: 3, scaleY: 0.2, scaleZ: 0.2}
      - {id: ledge, mesh: box, tint: '#8a8073', x: 2, "y": 2.25, posZ: -2.25, scaleX: 2, scaleY: 0.1, scaleZ: 1.5}
      - {id: crate, groups: [decal_keepout], mesh: box, tint: '#a07a4a', x: -1.8, "y": 0.4, posZ: 0.6, scaleX: 0.8, scaleY: 0.8, scaleZ: 0.8}
`

func runDecals(t *testing.T, args ...string) clipose.DecalsResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"decals"}, append(args, "-json")...)...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln decals %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var res clipose.DecalsResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	return res
}

// TestDecalsRoom dresses a room through kiln itself for every engine: each rule places decals, the crate keeps them out, NSGo Game builds every decal of the written scene, a rerun writes the same bytes and replaces its decals, and the render holds a golden.
func TestDecalsRoom(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "room.scene.yaml")
	if err := os.WriteFile(in, []byte(decalsRoom), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runDecals(t, in, "-engine", "all", "-impact", "0.6,1.3,-2.9,1.2,0.05,0.8", "-impact-type", "scorch")
	out := filepath.Join(dir, "room.decals.scene.yaml")
	if res.Output != out || res.Built != len(res.Decals.Decals) || len(res.Files) != 5 {
		t.Fatalf("output %s, built %d of %d, files %v", res.Output, res.Built, len(res.Decals.Decals), res.Files)
	}
	kept := 0
	for _, c := range res.Decals.Counts {
		if c.Placed == 0 {
			t.Errorf("rule %s placed nothing: %+v", c.Rule, c)
		}
		kept += c.KeptOut
	}
	if kept == 0 {
		t.Error("the crate kept no decal out")
	}
	for _, d := range res.Decals.Decals {
		if d.Rule != decalset.RuleImpacts && d.Position[0] < -1.2 && d.Position[0] > -2.4 && d.Position[2] > 0 && d.Position[2] < 1.2 && d.Position[1] < 1 {
			t.Errorf("%s at %v lies on the crate's keep-out", d.ID, d.Position)
		}
	}
	for _, p := range append(res.Files, res.Textures...) {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
	first, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(first, sceneformat.ParseOptions{File: out})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, o := range doc.Layers[0].Objects {
		if o.ID == decalset.RootID {
			for _, c := range o.Children {
				if c.Decal == nil || !strings.HasPrefix(c.Decal.Texture, "room_decals/") || c.Decal.AngleFade == nil || *c.Decal.AngleFade != [2]float32{60, 85} {
					t.Errorf("%s: decal %+v", c.ID, c.Decal)
				}
				n++
			}
		}
	}
	if n != len(res.Decals.Decals) {
		t.Errorf("the scene holds %d decals, want %d", n, len(res.Decals.Decals))
	}

	// The same input and flags write the same scene; dressing the dressed scene replaces its decals.
	runDecals(t, in, "-engine", "all", "-impact", "0.6,1.3,-2.9,1.2,0.05,0.8", "-impact-type", "scorch")
	if again, _ := os.ReadFile(out); !bytes.Equal(again, first) {
		t.Error("a rerun wrote another scene")
	}
	redo := filepath.Join(dir, "redo.scene.yaml")
	rerun := runDecals(t, out, "-o", redo, "-impact", "0.6,1.3,-2.9,1.2,0.05,0.8", "-impact-type", "scorch")
	if rerun.Built != len(res.Decals.Decals) || len(rerun.Decals.Decals) != len(res.Decals.Decals) {
		t.Errorf("redressing built %d decals of %d, first run %d", rerun.Built, len(rerun.Decals.Decals), len(res.Decals.Decals))
	}

	png := filepath.Join(dir, "room-decals.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", out, "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s", code, stderr)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "decals-room.png"), clitest2.DecodePNGFile(t, png), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

func TestDecalsUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "room.scene.yaml")
	if err := os.WriteFile(in, []byte(decalsRoom), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{in, "-rules", "moss"},
		{in, "-engine", "unity,cryengine"},
		{in, "-impact", "1,2"},
		{in, "-density", "grime=x"},
		{in, "-size", "grime=2:1"},
		{in, "-keep-out", "0,0,0,1,1"},
		{in, "-o", filepath.Join(dir, "out.tscn")},
		{in, "-o", filepath.Join(dir, "sub", "room.scene.yaml"), "-asset-root", filepath.Join(dir, "sub", "deeper")},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"decals"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("decals %v: exit %d, want usage", args, code)
		}
	}
}
