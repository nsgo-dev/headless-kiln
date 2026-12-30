package clitests5

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/assetcheck"
)

func TestFloorplanCLIWritesModelAndRoomGraph(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "house.glb")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"gen", "kit", "floorplan", "-footprint", "0,0 14,0 14,8.5 8,8.5 8,14 0,14", "-floors", "2", "-seed", "3", "-furnish", "-o", out, "-json"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("floorplan exited %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc climatops.FloorplanResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	wantGraph := filepath.Join(dir, "house.rooms.json")
	if !doc.OK || doc.Command != "gen" || doc.Generator != "kit/floorplan" || doc.Floors != 2 || doc.GraphFile != wantGraph || doc.Triangles == 0 || len(doc.Graph.Stairs) != 1 {
		t.Fatalf("unexpected result: %+v", doc.JSONResult)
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
		{"gen", "kit", "floorplan"},
		{"gen", "kit", "floorplan", "-o", filepath.Join(dir, "a.obj")},
		{"gen", "kit", "floorplan", "extra", "-o", filepath.Join(dir, "a.glb")},
		{"gen", "kit", "floorplan", "-footprint", "oval", "-o", filepath.Join(dir, "a.glb")},
		{"gen", "kit", "floorplan", "-footprint", "0,0 10,0 10,8 1,9", "-o", filepath.Join(dir, "a.glb")},
		{"gen", "kit", "floorplan", "-door-height", "1.2", "-o", filepath.Join(dir, "a.glb")},
		{"gen", "kit", "floorplan", "-engine", "godot", "-o", filepath.Join(dir, "a.glb")},
		{"gen", "kit", "floorplan", "-engine", "nsgo,godot", "-o", filepath.Join(dir, "a.glb")},
		{"gen", "kit", "floorplan", "-engine", "nsgo", "-o", filepath.Join(dir, "a.obj")},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, bytes.NewReader(nil), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v exited %d, want %d: %s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

// TestFloorplanCLIWritesNSGoCSGScene builds a one-storey floorplan with -engine nsgo and holds the CSG scene to the .glb: the same bounds, open doorways and windows cut through solid walls, and the same render.
func TestFloorplanCLIWritesNSGoCSGScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "house.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "gen", "kit", "floorplan", "-footprint", "rect", "-width", "8", "-depth", "6", "-floors", "1", "-seed", "2", "-engine", "nsgo", "-o", out, "-json")
	var doc climatops.FloorplanResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK || doc.NSGo == nil {
		t.Fatalf("floorplan exited %d: %+v\n%s", code, doc.JSONResult, stderr)
	}
	if doc.NSGo.Scene != filepath.Join(dir, "house.scene.yaml") || doc.NSGo.Openings < 3 || doc.NSGo.Primitives <= doc.NSGo.Openings {
		t.Fatalf("unexpected NSGo result: %+v", doc.NSGo)
	}
	var inner, entrance *scenespline.FloorplanDoor
	for i, d := range doc.Graph.Doors {
		if d.To == "outside" {
			entrance = &doc.Graph.Doors[i]
		} else if inner == nil {
			inner = &doc.Graph.Doors[i]
		}
	}
	if inner == nil || entrance == nil || len(doc.Graph.Windows) == 0 {
		t.Fatalf("the floorplan needs a doorway, an entrance and a window: %+v", doc.Graph)
	}
	for _, f := range doc.NSGo.Files {
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
	}
	// The lit windows glow through their material file's emissiveStrength, so no emission map is written.
	if _, err := os.Stat(filepath.Join(dir, "house.emissive.png")); !os.IsNotExist(err) {
		t.Errorf("the floorplan wrote an emission map: %v", err)
	}

	raw, err := os.ReadFile(doc.NSGo.Scene)
	if err != nil {
		t.Fatal(err)
	}
	sd, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	b, err := scenemodel.BuildWith(sd, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)), scenemodel.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	rep, err := assetcheck.Check(os.DirFS(dir))
	if err != nil || !rep.OK() || len(rep.Warnings) > 0 {
		t.Fatalf("game check: %v %+v %+v", err, rep.Problems, rep.Warnings)
	}
	if _, ds, err := sceneclothedit1.Load(doc.NSGo.Scene, scenecore2.LoadOptions{}); err != nil || slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Severity != diag.Info }) {
		t.Fatalf("kiln load: %v %+v", err, ds)
	}

	// The storeys and the roof are CSG roots at the origin, so their parts are in world space.
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, d := range b.Drawables {
		if d.Object != "floor0" && d.Object != "roof" {
			continue
		}
		for _, pt := range d.Parts {
			for _, v := range pt.Mesh.Positions {
				for a, c := range [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} {
					lo[a], hi[a] = min(lo[a], c), max(hi[a], c)
				}
			}
		}
	}
	for a := range 3 {
		if math.Abs(lo[a]-doc.Bounds.Min[a]) > 1e-4 || math.Abs(hi[a]-doc.Bounds.Max[a]) > 1e-4 {
			t.Fatalf("CSG bounds %v..%v, the .glb's %v..%v", lo, hi, doc.Bounds.Min, doc.Bounds.Max)
		}
	}
	if len(b.CSGColliders) != 2 {
		t.Fatalf("want a collider for floor0 and roof, got %d", len(b.CSGColliders))
	}

	w := physics3d.NewWorld()
	b.AddCSGCollidersToWorld(w)
	hit := func(c [3]float64, d [3]float64) bool {
		_, ok := w.RaycastFirst(physics3d.Vec3{X: float32(c[0] - d[0]), Y: float32(c[1] - d[1]), Z: float32(c[2] - d[2])}, physics3d.Vec3{X: float32(c[0] + d[0]), Y: float32(c[1] + d[1]), Z: float32(c[2] + d[2])})
		return ok
	}
	across := [][3]float64{{0.3, 0, 0}, {0, 0, 0.3}}
	for _, door := range []*scenespline.FloorplanDoor{inner, entrance} {
		c := door.Position
		c[1] += 1
		for _, d := range across {
			if hit(c, d) {
				t.Errorf("%s: a ray through the doorway at %v along %v hits the walls", door.ID, c, d)
			}
		}
		c[1] = door.Position[1] + door.Height + 0.3
		if !hit(c, across[0]) && !hit(c, across[1]) {
			t.Errorf("%s: no ray hits the wall over the doorway at %v", door.ID, c)
		}
	}
	win := doc.Graph.Windows[0]
	n := [3]float64{win.Normal[0] * 0.6, 0, win.Normal[2] * 0.6}
	if !hit(win.Center, n) {
		t.Errorf("a ray through the window at %v misses its pane", win.Center)
	}
	below := win.Center
	below[1] -= win.Height/2 + 0.3
	if !hit(below, n) {
		t.Errorf("a ray through the wall under the window at %v hits nothing", below)
	}

	// Both render through the same framing and studio lights on a transparent background, since kiln render lights a bare .glb with its studio rig and a scene with its own lights and sky, and with one sample, since it takes 4 for a .glb.
	renders := map[string]string{}
	for _, in := range []string{out, doc.NSGo.Scene} {
		png := in + ".png"
		if code, _, stderr := clitest1.RunCapture(t, "render", in, "-size", "64x36", "-device", "cpu", "-view", "iso", "-studio", "-transparent", "-msaa", "1", "-o", png); code != clicore.ExitOK {
			t.Fatalf("render %s: exit %d\n%s", in, code, stderr)
		}
		renders[in] = png
	}
	glbImg, nsgoImg := clitest2.DecodePNGFile(t, renders[out]), clitest2.DecodePNGFile(t, renders[doc.NSGo.Scene])
	off := 0
	for i := 0; i < len(glbImg.Pix); i += 4 {
		for c := range 4 {
			if d := int(glbImg.Pix[i+c]) - int(nsgoImg.Pix[i+c]); d > 24 || d < -24 {
				off++
				break
			}
		}
	}
	if total := len(glbImg.Pix) / 4; off > total/50 {
		t.Errorf("%d of %d pixels of the CSG scene's render differ from the .glb's", off, total)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden-scene", "floorplan-nsgo-csg.png"), nsgoImg, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
