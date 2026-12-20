package clitests12

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/wfc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func runWFC(t *testing.T, args ...string) clitexpack.WfcResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"wfc", "-json"}, args...)...)
	var r clitexpack.WfcResult
	clitest1.DecodeOne(t, stdout, &r)
	if code != clicore.ExitOK || !r.OK || !r.Solved {
		t.Fatalf("wfc %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}

// TestWFCCLIExportLevel lays out a level from kiln modular's kit by its connectors, checks in the loaded scene's own transforms that every pair of neighbouring pieces meets connector to connector, and exports it with export -level.
func TestWFCCLIExportLevel(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if code, _, stderr := clitest1.RunCapture(t, "modular", "-out-dir", kitDir); code != clicore.ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	level := filepath.Join(dir, "yard.scene.yaml")
	args := []string{"-kit", kitDir, "-connectors", "-size", "6x1x6", "-seed", "4", "-fixed", "0,0,2=wall_door@90", "-fixed", "5,0,5=corner_outer", "-weights", "wall=4,corner_outer=3,empty=2", "-o", level}
	r := runWFC(t, args...)
	if r.Rules != "connectors" || r.Placed == 0 || r.File != level || len(r.Variants) != 1+8*4 {
		t.Fatalf("result %+v", r)
	}
	first, err := os.ReadFile(level)
	if err != nil {
		t.Fatal(err)
	}
	runWFC(t, args...)
	if again, _ := os.ReadFile(level); string(again) != string(first) {
		t.Fatal("the same seed wrote a different level")
	}

	sc, ds, err := sceneclothedit1.Load(level, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	raw, err := os.ReadFile(filepath.Join(kitDir, "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	var kit scenevertex.ModularKitManifest
	if err := json.Unmarshal(raw, &kit); err != nil {
		t.Fatal(err)
	}
	pieces := map[string]scenevertex.ModularKitPieceManifest{}
	for _, p := range kit.Pieces {
		pieces[p.File] = p
	}
	// faces maps each cell face, as the cell and the axis-aligned outward normal, to the connectors on it in world space.
	type face struct {
		cell [3]int
		d    [3]int
	}
	faces := map[face][]string{}
	cells := map[[3]int]string{}
	pinned := 0
	for _, o := range sc.Doc.Layers[0].Objects {
		p, ok := pieces[path.Base(o.Model)]
		if !ok {
			t.Fatalf("%s places %s", o.ID, o.Model)
		}
		w := clitest3.SceneWorld(sc.Built.Objects[o.ID])
		cell := [3]int{int(math.Round(w[12] / kit.Grid)), int(math.Round(w[13] / kit.WallHeight)), int(math.Round(w[14] / kit.Grid))}
		cells[cell] = p.Piece
		if (cell == [3]int{0, 0, 2} && p.Piece == "wall_door") || (cell == [3]int{5, 0, 5} && p.Piece == "corner_outer") {
			pinned++
		}
		for _, c := range p.Connectors {
			x, y, z := c.Position[0], c.Position[1], c.Position[2]
			wp := [3]float64{w[0]*x + w[4]*y + w[8]*z + w[12], w[1]*x + w[5]*y + w[9]*z + w[13], w[2]*x + w[6]*y + w[10]*z + w[14]}
			n := c.Normal
			wn := [3]int{int(math.Round(w[0]*n[0] + w[4]*n[1] + w[8]*n[2])), int(math.Round(w[1]*n[0] + w[5]*n[1] + w[9]*n[2])), int(math.Round(w[2]*n[0] + w[6]*n[1] + w[10]*n[2]))}
			// On the face it points out of?
			var axis int
			for i := range 3 {
				if wn[i] != 0 {
					axis = i
				}
			}
			centre := [3]float64{float64(cell[0]) * kit.Grid, float64(cell[1])*kit.WallHeight + kit.WallHeight/2, float64(cell[2]) * kit.Grid}
			half := []float64{kit.Grid / 2, kit.WallHeight / 2, kit.Grid / 2}[axis]
			if math.Abs(wp[axis]-centre[axis]-float64(wn[axis])*half) > 0.011 {
				continue
			}
			key := face{cell, wn}
			faces[key] = append(faces[key], fmt.Sprintf("%s %.2f %.2f %.2f", c.ConnectorType, wp[0], wp[1], wp[2]))
		}
	}
	if pinned != 2 || len(cells) != r.Placed {
		t.Fatalf("%d of 2 pins in place, %d cells for %d placements", pinned, len(cells), r.Placed)
	}
	joined := 0
	for cell := range cells {
		for _, d := range [][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
			nb := [3]int{cell[0] + d[0], cell[1], cell[2] + d[2]}
			if nb[0] < 0 || nb[0] >= 6 || nb[2] < 0 || nb[2] >= 6 {
				continue
			}
			mine := slices.Sorted(slices.Values(faces[face{cell, d}]))
			theirs := slices.Sorted(slices.Values(faces[face{nb, [3]int{-d[0], -d[1], -d[2]}}]))
			if !slices.Equal(mine, theirs) {
				t.Fatalf("%s at %v meets %s at %v with %v against %v", cells[cell], cell, cells[nb], nb, mine, theirs)
			}
			if len(mine) > 0 {
				joined++
			}
		}
	}
	if joined == 0 {
		t.Fatalf("no two pieces meet at a connector: %+v", r.Pieces)
	}

	outDir := filepath.Join(dir, "export")
	code, stdout, stderr := clitest1.RunCapture(t, "export", level, "-level", "godot,nsgo", "-out-dir", outDir, "-json")
	var er clibakemaps.ExportLevelResult
	clitest1.DecodeOne(t, stdout, &er)
	if code != clicore.ExitOK || !er.OK {
		t.Fatalf("export -level: exit %d %s\n%s", code, er.Error, stderr)
	}
	if er.Instances != r.Placed || len(er.Prototypes) != len(r.Pieces) {
		t.Fatalf("export: %d instances of %d prototypes for %d pieces of %d kinds", er.Instances, len(er.Prototypes), r.Placed, len(r.Pieces))
	}
	for _, f := range []string{"yard.tscn", "yard.scene.yaml"} {
		if _, err := os.Stat(filepath.Join(outDir, f)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWFCCLIExample(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if code, _, stderr := clitest1.RunCapture(t, "modular", "-out-dir", kitDir); code != clicore.ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	// A seed level from the kit's connectors becomes the example for a larger one.
	seedLevel := filepath.Join(dir, "seed.scene.yaml")
	runWFC(t, "-kit", filepath.Join(kitDir, "kit.json"), "-connectors", "-size", "5x1x5", "-seed", "2", "-weights", "wall=4,corner_outer=3,empty=2", "-o", seedLevel)
	r := runWFC(t, "-kit", kitDir, "-example", seedLevel, "-size", "8x1x8", "-seed", "9", "-budget", "5000", "-o", filepath.Join(dir, "big.scene.yaml"))
	if r.Rules != "example" || r.Example == nil || r.Example.Placed == 0 {
		t.Fatalf("result %+v", r)
	}
}

func TestWFCCLIContradiction(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if code, _, stderr := clitest1.RunCapture(t, "modular", "-out-dir", kitDir); code != clicore.ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	out := filepath.Join(dir, "never.scene.yaml")
	code, stdout, _ := clitest1.RunCapture(t, "wfc", "-json", "-kit", kitDir, "-size", "4x1x4", "-fixed", "1,0,1=wall@0", "-fixed", "2,0,1=wall@90", "-o", out)
	var r clitexpack.WfcResult
	clitest1.DecodeOne(t, stdout, &r)
	if code != clicore.ExitFailed || r.OK || r.Solved || r.Reason != "impossible" || len(r.Contradictions) == 0 || !strings.Contains(r.Error, "no layout") {
		t.Fatalf("exit %d: %+v", code, r)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a failed layout wrote %s", out)
	}
	for _, bad := range [][]string{
		{"-size", "4x4"},
		{"-kit", kitDir, "-size", "0x1x1"},
		{"-kit", kitDir, "-fixed", "1,1=wall"},
		{"-kit", kitDir, "-fixed", "1,0,1=wall@45"},
		{"-kit", kitDir, "-weights", "wall"},
		{"-kit", kitDir, "-example", "x.scene.yaml", "-rotations", "wall=0"},
		{"-kit", kitDir, "-example", "x.scene.yaml", "-connectors"},
		{"-kit", kitDir, "-border", "wrap"},
		{"-kit", kitDir, "-o", "level.glb"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"wfc"}, bad...)...); code != clicore.ExitUsage {
			t.Errorf("wfc %v: exit %d, want usage", bad, code)
		}
	}
}

// TestWFCCLITiles lays out the stock castle kit by its tiles, checks that every tile placed all its pieces where the kit says, exports the level, and checks that the same kit.json without tiles lays out the level its connectors always did.
func TestWFCCLITiles(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if code, _, stderr := clitest1.RunCapture(t, "modular", "-theme", "castle", "-out-dir", kitDir); code != clicore.ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	raw, err := os.ReadFile(filepath.Join(kitDir, "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	var kit scenevertex.ModularKitManifest
	if err := json.Unmarshal(raw, &kit); err != nil {
		t.Fatal(err)
	}
	if len(kit.Tiles) == 0 {
		t.Fatal("kit.json lists no tiles")
	}
	parts := map[string]int{}
	for _, tl := range kit.Tiles {
		parts[tl.Tile] = len(tl.Parts)
	}
	level := filepath.Join(dir, "keep.scene.yaml")
	r := runWFC(t, "-kit", kitDir, "-size", "10x1x10", "-seed", "7", "-border", "empty", "-fixed", "0,0,4=wall_door@90", "-o", level)
	if r.Rules != "tiles" || r.Placed == 0 || len(r.Variants) != 1+len(kit.Tiles)*4 {
		t.Fatalf("result %+v", r)
	}
	objects, floors := 0, 0
	for _, p := range r.Pieces {
		objects += parts[p.Piece] * p.Count
		if p.Piece == "floor" {
			floors = p.Count
		}
	}
	if floors == 0 {
		t.Fatalf("no floor: %+v", r.Pieces)
	}
	sc, ds, err := sceneclothedit1.Load(level, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	if n := len(sc.Doc.Layers[0].Objects); n != objects {
		t.Fatalf("%d objects for %d tile parts", n, objects)
	}
	// The pinned door stands on the cell's -X edge, its floor at the cell's origin.
	door, ok := sc.Built.Objects["wall_door_0_0_4_wall_door"]
	floor, ok2 := sc.Built.Objects["wall_door_0_0_4_floor"]
	if !ok || !ok2 {
		t.Fatal("the pinned door tile is missing a part")
	}
	dw, fw := clitest3.SceneWorld(door), clitest3.SceneWorld(floor)
	edge := -kit.Grid/2 + kit.WallThickness/2
	if math.Abs(dw[12]-edge) > 1e-3 || math.Abs(dw[14]-4*kit.Grid) > 1e-3 || math.Abs(fw[12]) > 1e-3 || math.Abs(fw[14]-4*kit.Grid) > 1e-3 {
		t.Fatalf("door at %v, its floor at %v", dw[12:15], fw[12:15])
	}
	outDir := filepath.Join(dir, "export")
	code, stdout, stderr := clitest1.RunCapture(t, "export", level, "-level", "godot", "-out-dir", outDir, "-json")
	var er clibakemaps.ExportLevelResult
	clitest1.DecodeOne(t, stdout, &er)
	if code != clicore.ExitOK || !er.OK || er.Instances != objects {
		t.Fatalf("export -level: exit %d %s, %d instances for %d objects\n%s", code, er.Error, er.Instances, objects, stderr)
	}

	// kit.json as kiln modular wrote it before tiles: the connectors lay out the level, as -connectors does with tiles listed.
	var old map[string]any
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	delete(old, "tiles")
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	oldKit := filepath.Join(kitDir, "old.json")
	if err := os.WriteFile(oldKit, data, 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"-size", "6x1x6", "-seed", "4", "-weights", "wall=4,corner_outer=3,empty=2"}
	a := runWFC(t, append([]string{"-kit", oldKit, "-o", filepath.Join(dir, "a.scene.yaml")}, args...)...)
	b := runWFC(t, append([]string{"-kit", filepath.Join(kitDir, "kit.json"), "-connectors", "-o", filepath.Join(dir, "b.scene.yaml")}, args...)...)
	if a.Rules != "connectors" || !slices.Equal(a.Pieces, b.Pieces) {
		t.Fatalf("without tiles %s %+v, with -connectors %+v", a.Rules, a.Pieces, b.Pieces)
	}
	la, _, err := sceneclothedit1.Load(filepath.Join(dir, "a.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	lb, _, err := sceneclothedit1.Load(filepath.Join(dir, "b.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(la.Doc.Layers, lb.Doc.Layers) {
		t.Fatal("the level without tiles differs from the one by -connectors")
	}
}

// TestWFCCLIGridMap writes the same castle level as a scene and as a grid map, loads the grid map scene with Kiln's loader, and renders both from the same camera, which must draw the same pixels.
func TestWFCCLIGridMap(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if code, _, stderr := clitest1.RunCapture(t, "modular", "-theme", "castle", "-out-dir", kitDir); code != clicore.ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	args := []string{"-kit", kitDir, "-size", "6x1x6", "-seed", "7", "-border", "empty", "-rotations", "floor=0"}
	scene := filepath.Join(dir, "keep.scene.yaml")
	grid := filepath.Join(dir, "grid", "keep.scene.yaml")
	a := runWFC(t, append(args, "-o", scene)...)
	b := runWFC(t, append(args, "-format", "gridmap", "-o", grid)...)
	if a.Format != "scene" || a.GridMap != nil || b.Format != "gridmap" || b.GridMap == nil || !slices.Equal(a.Pieces, b.Pieces) {
		t.Fatalf("scene %+v, grid map %+v", a, b)
	}
	g := b.GridMap
	if g.GridMap != filepath.Join(dir, "grid", "keep.gridmap.yaml") || g.MeshLibrary != filepath.Join(dir, "grid", "keep.meshlib.glb") || g.Boxes == 0 || g.Items == 0 {
		t.Fatalf("grid map %+v", g)
	}
	first, err := os.ReadFile(g.GridMap)
	if err != nil {
		t.Fatal(err)
	}
	runWFC(t, append(args, "-format", "gridmap", "-o", grid)...)
	if again, _ := os.ReadFile(g.GridMap); string(again) != string(first) {
		t.Fatal("the same seed wrote a different grid map")
	}
	sc, ds, err := sceneclothedit1.Load(grid, scenecore2.LoadOptions{})
	if err != nil || len(sc.Built.GridMaps) != 1 {
		t.Fatalf("load: %v %v", err, ds)
	}
	for _, d := range ds {
		if d.Severity == diag.Error {
			t.Fatalf("load: %+v", d)
		}
	}
	// A wfc level has no camera or light, so both scenes get the same ones looking down on the grid.
	raw, err := os.ReadFile(filepath.Join(kitDir, "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	var kit scenevertex.ModularKitManifest
	if err := json.Unmarshal(raw, &kit); err != nil {
		t.Fatal(err)
	}
	c := 2.5 * kit.Grid
	view := []sceneformat.ObjectDoc{
		{ID: "camera", X: float32(c + 9*kit.Grid*0.55), Y: float32(9 * kit.Grid * 0.8), PosZ: float32(c + 9*kit.Grid*0.75), RotX: -0.86, RotY: float32(math.Atan2(0.55, 0.75)), Camera: &sceneformat.Camera3DDoc{FOV: sceneformat.Float32(40), Current: true}},
		{ID: "sun", Y: 20, RotX: -0.9, RotY: 0.6, Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Intensity: sceneformat.Float32(2.4), Shadows: true}},
	}
	for _, f := range []string{scene, grid} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: f})
		if err != nil {
			t.Fatal(err)
		}
		doc.Layers[0].Objects = append(doc.Layers[0].Objects, view...)
		if data, err = sceneformat.Encode(doc); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	render := func(scene, png string) {
		if code, stdout, stderr := clitest1.RunCapture(t, "render", scene, "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
			t.Fatalf("render %s: exit %d\n%s%s", scene, code, stdout, stderr)
		}
	}
	render(scene, filepath.Join(dir, "scene.png"))
	render(grid, filepath.Join(dir, "grid.png"))
	gametest.AssertGoldenTolerant(t, filepath.Join(dir, "scene.png"), clitest2.DecodePNGFile(t, filepath.Join(dir, "grid.png")), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestWFCCLIRules writes the castle kit's tile adjacency with -rules beside its level: NSGo Game parses the rule set, every pair of neighbouring tiles in Kiln's own level is one of its pairs, a level NSGo Game's WFC lays out from it with a fixed seed meets only as Kiln's tile rules allow, and a level more than one storey high is refused.
func TestWFCCLIRules(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if code, _, stderr := clitest1.RunCapture(t, "modular", "-theme", "castle", "-out-dir", kitDir); code != clicore.ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	rulesOut := filepath.Join(dir, "rules", "castle.rules.yaml")
	r := runWFC(t, "-kit", kitDir, "-size", "8x1x6", "-seed", "3", "-weights", "empty=2", "-rules", rulesOut, "-o", filepath.Join(dir, "keep.scene.yaml"))
	data, err := os.ReadFile(rulesOut)
	if err != nil {
		t.Fatal(err)
	}
	nr, err := procgen.ParseRules(data)
	if err != nil {
		t.Fatal(err)
	}
	if r.NSGoRules == nil || r.NSGoRules.File != rulesOut || r.NSGoRules.Tiles != len(r.Variants) || r.NSGoRules.Tiles != len(nr.Tiles) || r.NSGoRules.Neighbors != len(nr.Neighbors) {
		t.Fatalf("result %+v", r.NSGoRules)
	}
	for i, v := range r.Variants {
		name := v.Piece + "@" + fmt.Sprint(v.Rot)
		if v.Piece == wfc.EmptyPiece {
			name = wfc.EmptyPiece
		}
		if nr.Tiles[i].Name != name || nr.Tiles[i].Weight != v.Weight {
			t.Fatalf("tile %d %+v for variant %+v", i, nr.Tiles[i], v)
		}
	}
	pairs := map[procgen.Neighbor]bool{}
	for _, n := range nr.Neighbors {
		pairs[n] = true
	}
	kit, err := wfc.LoadKit(kitDir)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := wfc.TileRules(kit, wfc.RuleOptions{Weights: map[string]float64{wfc.EmptyPiece: 2}})
	if err != nil {
		t.Fatal(err)
	}
	// Kiln's own level, solved again from the same seed, meets as the rule set allows.
	res, err := wfc.Solve(rules, wfc.Options{Size: [3]int{8, 1, 6}, Seed: 3, Border: wfc.BorderAny, Budget: wfc.DefaultBudget})
	if err != nil || !res.Solved {
		t.Fatalf("solve: %v %+v", err, res)
	}
	name := func(v int) string { return rules.Variants[v].Name() }
	for z := range 6 {
		for x := range 8 {
			c := res.Cells[z*8+x]
			if x+1 < 8 && !pairs[procgen.Neighbor{Left: name(c), Right: name(res.Cells[z*8+x+1])}] {
				t.Fatalf("Kiln placed %s left of %s, no pair of the rules", name(c), name(res.Cells[z*8+x+1]))
			}
			if z+1 < 6 && !pairs[procgen.Neighbor{Up: name(c), Down: name(res.Cells[(z+1)*8+x])}] {
				t.Fatalf("Kiln placed %s above %s, no pair of the rules", name(c), name(res.Cells[(z+1)*8+x]))
			}
		}
	}
	// A level NSGo Game lays out meets only as Kiln's rules allow, across +X and +Z.
	variant := map[string]int{}
	for v := range rules.Variants {
		variant[name(v)] = v
	}
	g, err := procgen.WFC(random.New(9), procgen.WFCConfig{Width: 10, Height: 8, Rules: nr})
	if err != nil {
		t.Fatal(err)
	}
	filled := 0
	for y := range g.Height {
		for x := range g.Width {
			a := variant[nr.Tiles[g.At(x, y)].Name]
			if a != rules.Empty() {
				filled++
			}
			if x+1 < g.Width && !rules.Allows(a, wfc.PosX, variant[nr.Tiles[g.At(x+1, y)].Name]) {
				t.Fatalf("NSGo Game placed %s left of %s, which Kiln's rules forbid", name(a), nr.Tiles[g.At(x+1, y)].Name)
			}
			if y+1 < g.Height && !rules.Allows(a, wfc.PosZ, variant[nr.Tiles[g.At(x, y+1)].Name]) {
				t.Fatalf("NSGo Game placed %s above %s, which Kiln's rules forbid", name(a), nr.Tiles[g.At(x, y+1)].Name)
			}
		}
	}
	if filled == 0 {
		t.Fatalf("NSGo Game's level is empty:\n%s", g)
	}

	for _, args := range [][]string{
		{"wfc", "-kit", kitDir, "-size", "4x2x4", "-rules", filepath.Join(dir, "tall.yaml")},
		{"wfc", "-kit", kitDir, "-rules", filepath.Join(dir, "rules.json")},
	} {
		code, _, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d: %s", args, code, clicore.ExitUsage, stderr)
		}
		if args[4] == "4x2x4" && !strings.Contains(stderr, "2D") {
			t.Errorf("the multi-storey refusal does not name the 2D limit: %s", stderr)
		}
	}
}
