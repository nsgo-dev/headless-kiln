package clitests9

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

const roadnetTestFile = `defaults: {crosswalks: true, stopLines: true}
nodes:
  - {id: c, pos: [0, 0]}
  - {id: r, pos: [70, 0], junction: roundabout}
  - {id: w, pos: [-40, 0]}
  - {id: n, pos: [0, -40]}
  - {id: s, pos: [0, 40]}
  - {id: re, pos: [120, 0]}
  - {id: rs, pos: [70, 45]}
edges:
  - {from: c, to: r}
  - {from: w, to: c}
  - {from: n, to: c}
  - {from: c, to: s}
  - {from: r, to: re}
  - {from: rs, to: r, lanes: 2}
`

func TestRoadnetCLIFileWithLaneGraph(t *testing.T) {
	dir := t.TempDir()
	net := filepath.Join(dir, "town.roadnet.yaml")
	if err := os.WriteFile(net, []byte(roadnetTestFile), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "town.glb")
	graph := filepath.Join(dir, "town.lanes.json")
	code, stdout, stderr := clitest1.RunApp(t, nil, "roadnet", net, "-lane-graph", graph, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clitintmask.RoadnetResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.OK || doc.Command != "roadnet" || doc.Bytes == 0 || doc.LaneGraphBytes == 0 {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.Stats.Junctions["x"] != 1 || doc.Stats.Junctions["roundabout"] != 1 || doc.Stats.Markings == 0 {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}
	if doc.Materials != 3 {
		t.Fatalf("materials = %d, want road, island and markings", doc.Materials)
	}
	raw, err := os.ReadFile(graph)
	if err != nil {
		t.Fatal(err)
	}
	var g scenevertex.RoadLaneGraph
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if g.Version != 1 || g.DriveSide != "right" || len(g.Lanes) != doc.Stats.Lanes || len(g.Connections) != doc.Stats.Connections {
		t.Fatalf("lane graph: version %d, %s, %d lanes, %d connections", g.Version, g.DriveSide, len(g.Lanes), len(g.Connections))
	}

	// The same network as JSON gives the same model.
	spec, err := scenevertex.ParseRoadNet([]byte(roadnetTestFile), false)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := json.Marshal(spec)
	netJSON := filepath.Join(dir, "town.json")
	if err := os.WriteFile(netJSON, js, 0o644); err != nil {
		t.Fatal(err)
	}
	out2 := filepath.Join(dir, "json", "town.glb") // same name: materials are named after it
	if code, stdout, stderr := clitest1.RunApp(t, nil, "roadnet", netJSON, "-o", out2); code != clicore.ExitOK {
		t.Fatalf("JSON network: exit %d: %s %s", code, stdout, stderr)
	}
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(out2)
	if string(a) != string(b) {
		t.Fatal("the JSON network built a different model")
	}
}

func TestRoadnetCLIPointsOnTerrain(t *testing.T) {
	dir := t.TempDir()
	terrain := filepath.Join(dir, "hills.glb")
	if code, stdout, stderr := clitest1.RunApp(t, nil, "terrain", "-style", "hills", "-resolution", "64", "-size", "100", "-height", "4", "-seed", "2", "-o", terrain); code != clicore.ExitOK {
		t.Fatalf("terrain: exit %d: %s %s", code, stdout, stderr)
	}
	out := filepath.Join(dir, "cross.glb")
	carve := filepath.Join(dir, "carved.glb")
	code, stdout, stderr := clitest1.RunApp(t, nil, "roadnet",
		"-points", "-40,0; 0,0; 40,0",
		"-points", "0,-40; 0,40",
		"-points", "0.4,40; 30,40",
		"-roundabouts", "-terrain", terrain, "-carve-out", carve, "-include-terrain", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clitintmask.RoadnetResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.Stats.Junctions["roundabout"] != 1 || doc.Stats.Junctions["bend"] != 1 || doc.Stats.Edges != 5 {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}
	if !doc.Stats.ConformedToTerrain || !doc.Stats.CarvedTerrain || doc.Stats.CarvedVertices == 0 || !doc.Stats.IncludedTerrainInScene || doc.CarveBytes == 0 {
		t.Fatalf("unexpected terrain stats: %+v", doc)
	}
}

func TestRoadnetCLIErrors(t *testing.T) {
	dir := t.TempDir()
	net := filepath.Join(dir, "n.roadnet.yaml")
	if err := os.WriteFile(net, []byte(roadnetTestFile), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.roadnet.yaml")
	if err := os.WriteFile(bad, []byte("nodes: [{id: a, pos: [0, 0]}]\nedges: [{from: a, to: b}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "o.glb")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"roadnet", "-o", out}, "roadnet needs a network file, or roads given with -points"},
		{[]string{"roadnet", net, "-points", "0,0;10,0", "-o", out}, "not both"},
		{[]string{"roadnet", net}, "-o"},
		{[]string{"roadnet", net, "-o", filepath.Join(dir, "o.gltf")}, ".glb"},
		{[]string{"roadnet", net, "-lane-graph", filepath.Join(dir, "g.yaml"), "-o", out}, ".json"},
		{[]string{"roadnet", net, "-carve-out", filepath.Join(dir, "c.glb"), "-o", out}, "-terrain"},
		{[]string{"roadnet", net, "-snap", "2", "-o", out}, "-snap"},
		{[]string{"roadnet", bad, "-o", out}, "node ids"},
		{[]string{"roadnet", "-points", "0,0", "-o", out}, "-points 1"},
	} {
		code, stdout, stderr := clitest1.RunApp(t, nil, tc.args...)
		if code != clicore.ExitUsage || !strings.Contains(stderr+stdout, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error with %q", tc.args, code, stderr, tc.want)
		}
	}
}
