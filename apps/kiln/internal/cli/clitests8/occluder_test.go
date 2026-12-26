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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// occluderScene is a 10 x 6 x 8 m building, a 4 m fence 5 cm thick and a 1 m crate.
const occluderScene = `version: 4
name: yard
layers:
  - name: main
    objects:
      - id: house
        mesh: box
        x: 2
        "y": 3
        rotY: 0.5
        scaleX: 10
        scaleY: 6
        scaleZ: 8
      - id: fence
        mesh: box
        x: 12
        "y": 1
        scaleX: 4
        scaleY: 2
        scaleZ: 0.05
      - id: crate
        mesh: box
        x: -8
        "y": 0.5
`

func runOccluder(t *testing.T, args ...string) clicore.OccluderResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"occluder"}, append(args, "-json")...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln occluder %v: exit %d, stderr %s, stdout %s", args, code, stderr.String(), stdout.String())
	}
	var res clicore.OccluderResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode %s: %v", stdout.String(), err)
	}
	if !res.OK {
		t.Fatalf("kiln occluder %v: not ok: %s", args, stdout.String())
	}
	return res
}

func occluderObjectByID(t *testing.T, res clicore.OccluderResult, id string) clicore.OccluderObject {
	t.Helper()
	for _, o := range res.Objects {
		if o.Object == id {
			return o
		}
	}
	t.Fatalf("no object %q in %+v", id, res.Objects)
	return clicore.OccluderObject{}
}

func TestOccluderCLIBoxWritesValidScene(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "yard.scene.yaml")
	if err := os.WriteFile(path, []byte(occluderScene), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runOccluder(t, path, "-mode", "box", "-write-scene")
	house := occluderObjectByID(t, res, "house")
	if house.Skipped != "" || !house.Written || house.VolumeRatio < 0.9 || house.VolumeRatio >= 1 || house.AreaRatio <= 0 {
		t.Fatalf("house: %+v", house)
	}
	for _, id := range []string{"fence", "crate"} {
		if o := occluderObjectByID(t, res, id); o.Skipped == "" || o.Written {
			t.Errorf("%s got an occluder: %+v", id, o)
		}
	}

	// The written scene parses and builds with NSGo Game, with the house's occluder inside its unit box.
	sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load written scene: %v %v", err, ds)
	}
	if len(sc.Built.Occluders) != 1 {
		t.Fatalf("built %d occluders, want 1", len(sc.Built.Occluders))
	}
	occ := sc.Built.Occluders[0]
	if occ.Object != "house" || occ.Mode != sceneformat.OccluderBox {
		t.Fatalf("occluder %s %s", occ.Object, occ.Mode)
	}
	b := occ.LocalBounds
	for _, v := range []float32{b.Min.X, b.Min.Y, b.Min.Z, b.Max.X, b.Max.Y, b.Max.Z} {
		if v < -0.5 || v > 0.5 {
			t.Fatalf("occluder bounds %+v leave the unit box", b)
		}
	}
	// 5 cm clearance on the 6 m axis is 0.05/6 in local units.
	if b.Max.Y > 0.5-0.05/6+1e-5 || b.Max.Y < 0.45 {
		t.Errorf("occluder top %v, want 5 cm under the roof", b.Max.Y)
	}

	// A second run keeps the occluder it wrote.
	before, _ := os.ReadFile(path)
	again := runOccluder(t, path, "-mode", "box", "-write-scene")
	if o := occluderObjectByID(t, again, "house"); o.Skipped == "" || o.Written {
		t.Errorf("second run replaced the occluder: %+v", o)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Errorf("second run changed the scene:\n%s", after)
	}
}

func TestOccluderCLIVoxelWritesModelOccluders(t *testing.T) {
	for _, mode := range []string{"voxel", "inner-hull"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "yard.scene.yaml")
			if err := os.WriteFile(path, []byte(occluderScene), 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, "occluders")
			res := runOccluder(t, path, "-mode", mode, "-write-scene", "-o", out)
			house := occluderObjectByID(t, res, "house")
			if house.Model != filepath.Join(out, "house.occluder.glb") || !house.Written {
				t.Fatalf("house: %+v", house)
			}
			raw, _ := os.ReadFile(path)
			if !strings.Contains(string(raw), "house_occluder") || !strings.Contains(string(raw), "occluders/house.occluder.glb") {
				t.Fatalf("scene lacks the occluder child:\n%s", raw)
			}
			sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
			if err != nil {
				t.Fatalf("load written scene: %v %v", err, ds)
			}
			if len(sc.Built.Occluders) == 0 {
				t.Fatal("no occluders built")
			}
			for _, occ := range sc.Built.Occluders {
				if occ.Object != "house_occluder" || occ.Mode != sceneformat.OccluderModel {
					t.Fatalf("occluder %s %s", occ.Object, occ.Mode)
				}
				// The child inherits the house's transform, so its mesh sits in the house's unit box.
				b := occ.LocalBounds
				for _, v := range []float32{b.Min.X, b.Min.Y, b.Min.Z, b.Max.X, b.Max.Y, b.Max.Z} {
					if v < -0.5 || v > 0.5 {
						t.Fatalf("occluder bounds %+v leave the unit box", b)
					}
				}
			}
		})
	}
}

func TestOccluderCLIModelEmbedsNode(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "yard.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(occluderScene), 0o644); err != nil {
		t.Fatal(err)
	}
	glb := filepath.Join(dir, "yard.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"export", scenePath, "-o", glb}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("export: %d %s", code, stderr.String())
	}
	out := filepath.Join(dir, "yard_occ.glb")
	res := runOccluder(t, glb, "-mode", "inner-hull", "-o", out)
	if res.Output != out || res.Node != "occluder" {
		t.Fatalf("result %+v", res)
	}

	// A scene draws the model and marks its occluder node as a model occluder.
	use := `version: 4
name: use
layers:
  - name: main
    objects:
      - id: yard
        model: yard_occ.glb
        children:
          - id: yard_occ
            model: yard_occ.glb
            modelNode: occluder
            occluder:
              mode: model
`
	usePath := filepath.Join(dir, "use.scene.yaml")
	if err := os.WriteFile(usePath, []byte(use), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, ds, err := sceneclothedit1.Load(usePath, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	if len(sc.Built.Occluders) != 1 || sc.Built.Occluders[0].Object != "yard_occ" {
		t.Fatalf("occluders %+v", sc.Built.Occluders)
	}

	// The occluder node is in the model's space: running again on the written model refuses to stack a second one.
	again := runOccluder(t, out, "-mode", "inner-hull")
	if o := occluderObjectByID(t, again, "yard_occ"); o.Skipped == "" {
		t.Errorf("second run fitted another occluder: %+v", o)
	}
}

func TestOccluderCLIDeterministic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "yard.scene.yaml")
	if err := os.WriteFile(path, []byte(occluderScene), 0o644); err != nil {
		t.Fatal(err)
	}
	var first []byte
	for i := range 2 {
		out := filepath.Join(dir, "occ", string(rune('a'+i)))
		runOccluder(t, path, "-mode", "voxel", "-o", out)
		data, err := os.ReadFile(filepath.Join(out, "house.occluder.glb"))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = data
		} else if !bytes.Equal(first, data) {
			t.Error("two runs wrote different occluder models")
		}
	}
}

// TestOccluderOutputOrError asks for a file of occluders where none fits: the command fails, says why and names the flag that lets one fit, instead of succeeding without the file.
func TestOccluderOutputOrError(t *testing.T) {
	dir := t.TempDir()
	cube := filepath.Join(dir, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "block", clitest1.MakeCLISharpCube(1), nil)
	scene := filepath.Join(dir, "small.scene.yaml")
	if err := os.WriteFile(scene, []byte("version: 4\nname: small\nlayers:\n  - name: main\n    objects:\n      - id: crate\n        mesh: box\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{cube, "-o", filepath.Join(dir, "occ.glb")},
		{scene, "-mode", "voxel", "-o", filepath.Join(dir, "occ")},
	} {
		code, stdout, _ := clitest1.RunCapture(t, append([]string{"occluder", "-json"}, args...)...)
		var res clicore.OccluderResult
		clitest1.DecodeOne(t, stdout, &res)
		if code != clicore.ExitFailed || res.OK || len(res.Diagnostics) != 1 || !strings.Contains(res.Diagnostics[0].Message, "smaller than 2 m") || !strings.Contains(res.Diagnostics[0].Fix, "-min-size") {
			t.Errorf("occluder %v: exit %d, %+v; want an error that names -min-size", args, code, res)
		}
		if clitest1.Exists(args[len(args)-1]) {
			t.Errorf("occluder %v wrote %s", args, args[len(args)-1])
		}
	}
	out := filepath.Join(dir, "occ.glb")
	if res := runOccluder(t, cube, "-min-size", "0.5", "-o", out); res.Output != out || !clitest1.Exists(out) {
		t.Errorf("-min-size 0.5: %+v; want %s written", res, out)
	}
	if res := runOccluder(t, cube); len(res.Objects) != 1 {
		t.Errorf("without -o the report alone is no failure: %+v", res)
	}
}

func TestOccluderCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"occluder"},
		{"occluder", "a.glb", "-mode", "sphere"},
		{"occluder", "a.glb", "-shrink", "-1"},
		{"occluder", "a.glb", "-write-scene"},
		{"occluder", "a.glb", "-o", "a.obj"},
		{"occluder", "a.scene.yaml", "-o", "dir"},
		{"occluder", "a.scene.yaml", "-mode", "voxel", "-write-scene"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage; stderr=%s", args, code, stderr.String())
		}
	}
}
