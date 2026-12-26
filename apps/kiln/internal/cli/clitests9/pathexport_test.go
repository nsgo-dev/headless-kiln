package clitests9

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func runPathexport(t *testing.T, args ...string) clipose.PathexportResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunApp(t, nil, append([]string{"pathexport"}, append(args, "-json")...)...)
	if code != clicore.ExitOK {
		t.Fatalf("pathexport %v: exit %d: %s %s", args, code, stdout, stderr)
	}
	var doc clipose.PathexportResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.OK || doc.Command != "pathexport" {
		t.Fatalf("envelope %+v", doc)
	}
	return doc
}

func readJSONFile(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func TestPathexportCurveAllEngines(t *testing.T) {
	dir := t.TempDir()
	curve := filepath.Join(dir, "rail.curve.yaml")
	if err := os.WriteFile(curve, []byte("spline: catmull-rom\nprofile: rect\nwidth: 0.4\npoints:\n  - [0, 1, 0]\n  - {pos: [4, 1.5, 1], tilt: 30}\n  - [8, 1, 0]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	doc := runPathexport(t, curve, "-out-dir", out)
	if doc.From != "curve" || doc.Name != "rail" || len(doc.Paths) != 1 || doc.Paths[0].Points != 3 || doc.Paths[0].Length < 8 {
		t.Fatalf("result %+v", doc)
	}
	var names []string
	for _, f := range doc.Files {
		names = append(names, filepath.Base(f))
	}
	if got := strings.Join(names, " "); got != "rail.paths.tscn rail.paths.unity.json rail.paths.unity.cs rail.paths.unreal.json rail.paths.unreal.py rail.paths.scene.yaml" {
		t.Fatalf("files %s", got)
	}
	tscn, err := os.ReadFile(filepath.Join(out, "rail.paths.tscn"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tscn), `[node name="rail" type="Path3D" parent="."]`) || !strings.Contains(string(tscn), "metadata/point_width = PackedFloat32Array(0.4, 0.4, 0.4)") {
		t.Fatalf("godot scene:\n%s", tscn)
	}
	raw, err := os.ReadFile(filepath.Join(out, "rail.paths.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sd, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: "rail.paths.scene.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	// The curve's tilt rolls kiln curve's Bishop frame; NSGo Game measures tilt from world up, which on this bent curve is within a degree or two of it.
	if p := sd.Layers[0].Objects[0].Path3D; p == nil || len(p.Points) != 3 || math.Abs(float64(p.Points[1].Tilt)-30) > 2 {
		t.Fatalf("nsgo path3d %+v", p)
	}
}

func TestPathexportTrackWaypoints(t *testing.T) {
	dir := t.TempDir()
	wp := filepath.Join(dir, "gp.json")
	if code, stdout, stderr := clitest1.RunApp(t, nil, "gen", "mesh", "racetrack", "-layout", "oval", "-samples", "64", "-bank", "12", "-waypoints", wp, "-o", filepath.Join(dir, "gp.glb")); code != clicore.ExitOK {
		t.Fatalf("track: exit %d: %s %s", code, stdout, stderr)
	}
	out := filepath.Join(dir, "out")
	doc := runPathexport(t, wp, "-engine", "unity,unreal", "-out-dir", out)
	if doc.From != "track" || len(doc.Paths) != 1 || !doc.Paths[0].Closed || doc.Paths[0].Points != 64 || len(doc.Files) != 4 {
		t.Fatalf("result %+v", doc)
	}
	var u struct {
		Splines []struct {
			Closed bool `json:"closed"`
			Data   []struct {
				Key    string    `json:"key"`
				Values []float64 `json:"values"`
			} `json:"data"`
		} `json:"splines"`
	}
	readJSONFile(t, filepath.Join(out, "gp.paths.unity.json"), &u)
	keys := ""
	for _, d := range u.Splines[0].Data {
		keys += d.Key + " "
		if len(d.Values) != 64 {
			t.Fatalf("%s has %d values", d.Key, len(d.Values))
		}
	}
	if keys != "width scale bank checkpoint speedFraction " {
		t.Fatalf("unity data keys %q", keys)
	}
}

func TestPathexportLaneGraph(t *testing.T) {
	dir := t.TempDir()
	net := filepath.Join(dir, "town.roadnet.yaml")
	if err := os.WriteFile(net, []byte(roadnetTestFile), 0o644); err != nil {
		t.Fatal(err)
	}
	graph := filepath.Join(dir, "town.lanes.json")
	if code, stdout, stderr := clitest1.RunApp(t, nil, "roadnet", net, "-lane-graph", graph, "-o", filepath.Join(dir, "town.glb")); code != clicore.ExitOK {
		t.Fatalf("roadnet: exit %d: %s %s", code, stdout, stderr)
	}
	doc := runPathexport(t, graph, "-engine", "godot,nsgo", "-out-dir", dir)
	if doc.From != "roadnet" || doc.Name != "town.lanes" || len(doc.Paths) < 10 {
		t.Fatalf("result %+v", doc)
	}
	tscn, err := os.ReadFile(filepath.Join(dir, "town.lanes.paths.tscn"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tscn), `metadata/kind = "connection"`) || !strings.Contains(string(tscn), `metadata/turn = "left"`) {
		t.Fatalf("lane attributes missing from the godot scene")
	}
}

func TestPathexportCamtrack(t *testing.T) {
	dir := t.TempDir()
	cs := filepath.Join(dir, "orbit.cutscene.yaml")
	if code, stdout, stderr := clitest1.RunApp(t, nil, "camtrack", "-preset", "orbit", "-angle-deg", "360", "-loop", "-duration", "4", "-fps", "4", "-target", "0,0,0", "-radius", "5", "-o", cs); code != clicore.ExitOK {
		t.Fatalf("camtrack: exit %d: %s %s", code, stdout, stderr)
	}
	doc := runPathexport(t, cs, "-engine", "unreal", "-out-dir", dir)
	if doc.From != "camtrack" || len(doc.Paths) != 1 || !doc.Paths[0].Closed {
		t.Fatalf("result %+v", doc)
	}
	var r struct {
		Splines []struct {
			Points []struct {
				Target *[3]float64 `json:"target"`
			} `json:"points"`
			Data map[string][]float64 `json:"data"`
		} `json:"splines"`
	}
	readJSONFile(t, filepath.Join(dir, "orbit.paths.unreal.json"), &r)
	sp := r.Splines[0]
	if sp.Points[0].Target == nil || *sp.Points[0].Target != [3]float64{} || len(sp.Data["time"]) != len(sp.Points) || sp.Data["fov"] == nil {
		t.Fatalf("camera rail %+v", sp)
	}
}

func TestPathexportSceneMarkersAndRoad(t *testing.T) {
	dir := t.TempDir()
	sc := filepath.Join(dir, "level.scene.yaml")
	if err := os.WriteFile(sc, []byte(`version: 4
name: markers
layers:
  - name: main
    objects:
      - id: ground
        scaleX: 20
        scaleZ: 20
        mesh: plane
      - id: wp10
        x: 6
        posZ: 6
      - id: wp2
        x: 6
        properties:
          wait: 1.5
          checkpoint: true
      - id: wp1
        rotZ: 0.5
      - id: other
        x: 3
`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runPathexport(t, sc, "-markers", "wp*", "-name", "guard", "-closed", "-spline", "polyline", "-engine", "unity", "-out-dir", dir)
	if doc.From != "scene" || len(doc.Paths) != 1 || doc.Paths[0].Points != 3 || !doc.Paths[0].Closed {
		t.Fatalf("result %+v", doc)
	}
	var u struct {
		Splines []struct {
			Knots []struct {
				Position [3]float64 `json:"position"`
				Mode     string     `json:"mode"`
			} `json:"knots"`
			Data []struct {
				Key    string    `json:"key"`
				Values []float64 `json:"values"`
			} `json:"data"`
		} `json:"splines"`
	}
	readJSONFile(t, filepath.Join(dir, "guard.paths.unity.json"), &u)
	k := u.Splines[0].Knots
	// wp1, wp2, wp10 in natural order; Unity mirrors X.
	if k[0].Position != [3]float64{} || k[1].Position != [3]float64{-6, 0, 0} || k[2].Position != [3]float64{-6, 0, 6} || k[0].Mode != "Linear" {
		t.Fatalf("knots %+v", k)
	}
	data := map[string][]float64{}
	for _, d := range u.Splines[0].Data {
		data[d.Key] = d.Values
	}
	if data["wait"][1] != 1.5 || data["checkpoint"][1] != 1 || data["wait"][0] != 0 {
		t.Fatalf("data %v", data)
	}

	doc = runPathexport(t, "-from", "road", "-points", "0,0;10,0;20,5", "-width", "6", "-engine", "nsgo", "-out-dir", dir)
	if doc.Name != "path" || doc.Paths[0].Points != 3 {
		t.Fatalf("road result %+v", doc)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "path.paths.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sd, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: "path.paths.scene.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	pd, _ := sd.Layers[0].Objects[0].Properties["pointData"].(map[string]any)
	if w, _ := pd["width"].([]any); len(w) != 3 || w[0] != 6.0 {
		t.Fatalf("road width %v", pd["width"])
	}
}

func TestPathexportUsageErrors(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"-points", "0,0,0;1,0,0"},
		{"-points", "0,0,0;1,0,0", "-out-dir", dir, "-engine", "blender"},
		{"-points", "0,0,0;1,0,0", "-out-dir", dir, "-markers", "a"},
		{"-from", "racetrack", "-points", "0,0,0;1,0,0", "-out-dir", dir},
		{"-out-dir", dir},
		{filepath.Join(dir, "x.txt"), "-out-dir", dir},
	} {
		if code, stdout, stderr := clitest1.RunApp(t, nil, append([]string{"pathexport"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d: %s %s", args, code, clicore.ExitUsage, stdout, stderr)
		}
	}
}

func TestPathexport2DTiledAndPoints(t *testing.T) {
	dir := t.TempDir()
	tmx := filepath.Join(dir, "level.tmx")
	if err := os.WriteFile(tmx, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<map version="1.10" orientation="orthogonal" renderorder="right-down" width="4" height="4" tilewidth="16" tileheight="16" infinite="0" nextlayerid="2" nextobjectid="3">
 <objectgroup id="1" name="rails" offsetx="4" offsety="2">
  <object id="1" name="lift" x="10" y="20"><polyline points="0,0 0,-64"/></object>
  <object id="2" name="solid" x="0" y="0" width="16" height="16"/>
 </objectgroup>
</map>
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	doc := runPathexport(t, tmx, "-2d", "-out-dir", out, "-follow-speed", "32", "-follow-mode", "pingpong")
	if doc.From != "tiled" || !doc.TwoD || len(doc.Paths) != 1 || doc.Paths[0].Name != "lift" || doc.Paths[0].Length != 64 || len(doc.Files) != 2 {
		t.Fatalf("result %+v", doc)
	}
	raw, err := os.ReadFile(filepath.Join(out, "level.paths2d.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sd, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{Components: sceneformat.Path2DComponentRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	bp, ok, err := sceneformat.ExtractPath2D(&sd.Layers[0].Objects[0])
	if err != nil || !ok {
		t.Fatalf("path2d %v %v", ok, err)
	}
	if end := bp.PointAtDistance(bp.Length()); end.X != 14 || end.Y != -42 {
		t.Fatalf("path ends at %v, want (14, -42)", end)
	}
	tscn, err := os.ReadFile(filepath.Join(out, "level.paths2d.tscn"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tscn), `[node name="lift" type="Path2D" parent="."]`) || !strings.Contains(string(tscn), "ping_pong = true") {
		t.Fatalf("godot scene:\n%s", tscn)
	}
	doc = runPathexport(t, "-2d", "-points", "0,0;100,0;100,50", "-name", "patrol", "-engine", "nsgo", "-closed", "-out-dir", out)
	if len(doc.Paths) != 1 || !doc.Paths[0].Closed || len(doc.Files) != 1 || filepath.Base(doc.Files[0]) != "patrol.paths2d.scene.yaml" {
		t.Fatalf("result %+v", doc)
	}
}

func TestPathexport2DUsageErrors(t *testing.T) {
	dir := t.TempDir()
	tmx := filepath.Join(dir, "level.tmx")
	if err := os.WriteFile(tmx, []byte(`<map version="1.10" orientation="orthogonal" width="1" height="1" tilewidth="16" tileheight="16"/>`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{tmx, "-out-dir", dir},
		{"-2d", "-points", "0,0;1,0", "-out-dir", dir, "-engine", "unity"},
		{"-2d", "-points", "0,0;1,0", "-out-dir", dir, "-engine", "unreal"},
		{"-2d", "-points", "0,0,0;1,0,0", "-out-dir", dir},
		{"-2d", "-from", "road", "-points", "0,0;1,0", "-out-dir", dir},
		{"-points", "0,0,0;1,0,0", "-out-dir", dir, "-follow-speed", "10"},
		{"-2d", "-points", "0,0;1,0", "-out-dir", dir, "-follow-mode", "once"},
		{"-2d", "-points", "0,0;1,0", "-out-dir", dir, "-follow-speed", "-1"},
		{"-2d", "-points", "0,0;1,0", "-out-dir", dir, "-follow-speed", "1", "-follow-mode", "bounce"},
		{"-2d", "-points", "0,0;1,0", "-out-dir", dir, "-objects", "a"},
		{"-2d", tmx, "-out-dir", dir, "-closed"},
		{"-2d", tmx, "-out-dir", dir},
	} {
		if code, stdout, stderr := clitest1.RunApp(t, nil, append([]string{"pathexport"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d: %s %s", args, code, clicore.ExitUsage, stdout, stderr)
		}
	}
}

// TestPathexportRacelineWaypoints: kiln raceline -waypoints writes the racing line in kiln gen mesh racetrack's format, so pathexport makes an engine spline of it with each point's speed and the gates' checkpoints.
func TestPathexportRacelineWaypoints(t *testing.T) {
	dir := t.TempDir()
	wp := filepath.Join(dir, "line.json")
	if code, stdout, stderr := clitest1.RunApp(t, nil, "raceline", "-layout", "kart", "-checkpoints", "4", "-waypoints", wp, "-o", filepath.Join(dir, "kart.raceline.json")); code != clicore.ExitOK {
		t.Fatalf("raceline: exit %d: %s %s", code, stdout, stderr)
	}
	doc := runPathexport(t, wp, "-engine", "unreal", "-out-dir", filepath.Join(dir, "out"))
	if doc.From != "track" || len(doc.Paths) != 1 || !doc.Paths[0].Closed || doc.Paths[0].Points < 100 {
		t.Fatalf("result %+v", doc)
	}
}
