package cli

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenespline"
	"os"
	"path/filepath"
	"testing"
)

func TestFloorplanCLIWritesModelAndRoomGraph(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "house.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"floorplan", "-footprint", "0,0 14,0 14,8.5 8,8.5 8,14 0,14", "-floors", "2", "-seed", "3", "-furnish", "-o", out, "-json"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("floorplan exited %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc floorplanResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	wantGraph := filepath.Join(dir, "house.rooms.json")
	if !doc.OK || doc.Command != "floorplan" || doc.Floors != 2 || doc.GraphFile != wantGraph || doc.Triangles == 0 || len(doc.Graph.Stairs) != 1 {
		t.Fatalf("unexpected result: %+v", doc.result)
	}
	if glb, err := os.ReadFile(out); err != nil || len(glb) != doc.Bytes {
		t.Fatalf("model %s: %d bytes, %v; want %d", out, len(glb), err, doc.Bytes)
	}
	raw, err := os.ReadFile(wantGraph)
	if err != nil {
		t.Fatal(err)
	}
	var g scenespline.FloorplanGraph
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Rooms) != len(doc.Graph.Rooms) || len(g.Doors) != len(doc.Graph.Doors) || !hasEntrance(g) {
		t.Fatalf("room graph file does not match the result: %d rooms, %d doors", len(g.Rooms), len(g.Doors))
	}
	furnished := false
	for _, r := range g.Rooms {
		furnished = furnished || len(r.Furniture) > 0
	}
	if !furnished {
		t.Fatal("-furnish placed no furniture")
	}
}

func hasEntrance(g scenespline.FloorplanGraph) bool {
	for _, d := range g.Doors {
		if d.To == "outside" {
			return true
		}
	}
	return false
}

func TestFloorplanCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"floorplan"},
		{"floorplan", "-o", filepath.Join(dir, "a.obj")},
		{"floorplan", "extra", "-o", filepath.Join(dir, "a.glb")},
		{"floorplan", "-footprint", "oval", "-o", filepath.Join(dir, "a.glb")},
		{"floorplan", "-footprint", "0,0 10,0 10,8 1,9", "-o", filepath.Join(dir, "a.glb")},
		{"floorplan", "-door-height", "1.2", "-o", filepath.Join(dir, "a.glb")},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, bytes.NewReader(nil), &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v exited %d, want %d: %s", args, code, ExitUsage, stderr.String())
		}
	}
}
