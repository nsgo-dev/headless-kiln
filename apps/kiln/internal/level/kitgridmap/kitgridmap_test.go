package kitgridmap_test

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/kitgridmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/kitgridmap/kitgridmaptest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/wfc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// TestOrientationIsRotY checks that each quarter turn maps to the orientation whose matrix is the turn NSGo Game's scene model gives an object of that rotY, and that the turns about +Y are orientations 0 to 3.
func TestOrientationIsRotY(t *testing.T) {
	var objs []sceneformat.ObjectDoc
	rots := []int{0, 90, 180, 270, -90, 450}
	for i, rot := range rots {
		objs = append(objs, sceneformat.ObjectDoc{ID: "o" + string(rune('a'+i)), Mesh: "box", RotY: float32(float64(rot) * math.Pi / 180)})
	}
	built, err := scenemodel.Build(&sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: "rots", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objs}}}, scene3d.NewScene().Root(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, rot := range rots {
		o, err := kitgridmap.Orientation(rot)
		if err != nil {
			t.Fatal(err)
		}
		if want := uint8(((rot/90)%4 + 4) % 4); o != want {
			t.Errorf("rot %d: orientation %d, want %d", rot, o, want)
		}
		got, want := world3d.GridOrientationMat4(o), built.Objects[objs[i].ID].WorldMatrix()
		if !got.ApproxEqual(want, 1e-6) || got != kitgridmap.RotY(rot) {
			t.Errorf("rot %d: orientation %d is %v, the scene turns by %v", rot, o, got, want)
		}
	}
	if _, err := kitgridmap.Orientation(45); err == nil {
		t.Error("45 degrees made an orientation")
	}
}

// TestSplitEverySignedPermutation checks that each of the 48 axis-aligned rotations and mirrors splits into a distinct grid map orientation whose matrix is exactly it, mirrored ones from world3d.GridOrientationMirrored up.
func TestSplitEverySignedPermutation(t *testing.T) {
	seen := map[uint8]bool{}
	for _, perm := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		for signs := range 8 {
			m := math3d.Mat4Identity()
			for c := range 3 {
				for r := range 3 {
					m[c*4+r] = 0
				}
				s := float32(1)
				if signs&(1<<c) != 0 {
					s = -1
				}
				m[c*4+perm[c]] = s
			}
			o, err := kitgridmap.Split(m)
			if err != nil {
				t.Fatal(err)
			}
			if back := world3d.GridOrientationMat4(o); back != m {
				t.Errorf("%v split into %d: %v", m, o, back)
			}
			if world3d.GridOrientationIsMirrored(o) != (m.Det() < 0) {
				t.Errorf("%v split into %d, mirrored %v", m, o, world3d.GridOrientationIsMirrored(o))
			}
			if seen[o] {
				t.Errorf("%v: orientation %d twice", m, o)
			}
			seen[o] = true
		}
	}
	if len(seen) != 48 {
		t.Fatalf("%d splits", len(seen))
	}
	if _, err := kitgridmap.Split(math3d.Scale(math3d.Vec3{X: 2, Y: 1, Z: 1})); err == nil {
		t.Error("a scale split")
	}
}

// kit writes a kiln modular kit of the theme, its .glb files included.
func kit(t *testing.T, theme string) *wfc.Kit {
	t.Helper()
	res, err := scenevertex.BuildModularKit(scenevertex.ModularKitSpec{Theme: theme})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, p := range res.Pieces {
		glb, _, err := sceneexportglb.ExportGLB(p.Scene.Built, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p.Manifest.File), glb, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	js, err := json.Marshal(res.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kit.json"), js, 0o644); err != nil {
		t.Fatal(err)
	}
	k, err := wfc.LoadKit(dir)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// output is one level written both ways in the kit's directory.
type output struct {
	m                          *kitgridmap.Map
	doc                        *world3d.GridMapDoc
	gmData, libData, sceneData []byte
	gridData                   []byte
}

func write(t *testing.T, k *wfc.Kit, pls []wfc.Placement, tiles bool) output {
	t.Helper()
	var o output
	var err error
	if o.sceneData, err = wfc.LevelScene(k, pls, filepath.Join(k.Dir, "level.scene.yaml"), "level"); err != nil {
		t.Fatal(err)
	}
	if o.m, err = kitgridmap.FromPlacements(k, pls, tiles, "grid"); err != nil {
		t.Fatal(err)
	}
	if o.libData, err = kitgridmap.LibraryGLB(o.m.Items); err != nil {
		t.Fatal(err)
	}
	if o.gmData, o.doc, err = o.m.Encode("grid.meshlib.glb"); err != nil {
		t.Fatal(err)
	}
	if o.gridData, err = kitgridmap.Scene("grid", "level", "grid.gridmap.yaml"); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"level.scene.yaml": o.sceneData, "grid.scene.yaml": o.gridData, "grid.gridmap.yaml": o.gmData, "grid.meshlib.glb": o.libData} {
		if err := os.WriteFile(filepath.Join(k.Dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return o
}

func build(t *testing.T, dir, scene string) (*sceneformat.SceneDoc, *scenemodel.Built) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, scene))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: scene})
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
	if err != nil {
		t.Fatal(err)
	}
	return doc, built
}

// check builds both scenes with NSGo Game's scene model and holds the grid map to the scene output.
func check(t *testing.T, k *wfc.Kit, o output) {
	t.Helper()
	sdoc, scene := build(t, k.Dir, "level.scene.yaml")
	_, grid := build(t, k.Dir, "grid.scene.yaml")
	var pieces []kitgridmaptest.Placed
	for _, obj := range sdoc.Layers[0].Objects {
		abs, err := filepath.Abs(filepath.Join(k.Dir, filepath.FromSlash(obj.Model)))
		if err != nil {
			t.Fatal(err)
		}
		pieces = append(pieces, kitgridmaptest.Placed{File: abs, World: scene.Objects[obj.ID].WorldMatrix()})
	}
	kitgridmaptest.Check(t, kitgridmaptest.Level{Dir: k.Dir, GridMap: "grid.gridmap.yaml", Map: o.m, Data: o.gmData, Pieces: pieces, SceneBuilt: scene, GridBuilt: grid, GridMapNode: "level"})
}

func solveLevel(t *testing.T, k *wfc.Kit, tiles bool, ro wfc.RuleOptions, o wfc.Options) []wfc.Placement {
	t.Helper()
	var r *wfc.Rules
	var err error
	if tiles {
		r, err = wfc.TileRules(k, ro)
	} else {
		r, err = wfc.KitRules(k, ro)
	}
	if err != nil {
		t.Fatal(err)
	}
	res, err := wfc.Solve(r, o)
	if err != nil || !res.Solved {
		t.Fatalf("solve: %v %+v", err, res)
	}
	return wfc.Placements(r, res)
}

// TestTileLevel writes a two-storey castle of tiles, whose parts are offset and turned in their tiles' frames, both ways and holds the grid map to the scene.
func TestTileLevel(t *testing.T) {
	k := kit(t, scenevertex.ModularThemeCastle)
	pls := solveLevel(t, k, true, wfc.RuleOptions{Rotations: map[string][]int{"floor": {0}}, Weights: map[string]float64{wfc.EmptyPiece: 0.3}}, wfc.Options{Size: [3]int{8, 2, 8}, Seed: 3, Border: wfc.BorderEmpty})
	o := write(t, k, pls, true)
	if len(o.doc.Boxes) == 0 || len(o.doc.Cells) == 0 {
		t.Fatalf("%d boxes and %d cells; want both", len(o.doc.Boxes), len(o.doc.Cells))
	}
	turned := map[uint8]bool{}
	for _, c := range o.m.Cells {
		turned[c.Orientation] = true
	}
	if len(turned) != 4 {
		t.Fatalf("orientations %v; want all four turns", turned)
	}
	check(t, k, o)

	// The same level writes the same bytes.
	b := write(t, k, pls, true)
	if !bytes.Equal(o.gmData, b.gmData) || !bytes.Equal(o.libData, b.libData) || !bytes.Equal(o.gridData, b.gridData) {
		t.Fatal("the grid map, mesh library or scene differs between runs")
	}
}

// TestTurnedTileParts places a tile whose parts are offset and turned in its frame at every turn, as kit.json may list one.
func TestTurnedTileParts(t *testing.T) {
	k := kit(t, scenevertex.ModularThemeCastle)
	k.Manifest.Tiles = append(k.Manifest.Tiles, scenevertex.ModularKitTile{Tile: "spun", Parts: []scenevertex.ModularTilePart{{Piece: "floor"}, {Piece: "wall", Offset: [3]float64{0.5, 0.25, -0.75}, Rot: 90}, {Piece: "corner_outer", Rot: 270}}})
	var pls []wfc.Placement
	for i, rot := range wfc.Rotations {
		pls = append(pls, wfc.Placement{Cell: [3]int{i, i % 2, 0}, Piece: "spun", Rot: rot, Tile: true})
	}
	check(t, k, write(t, k, pls, true))
}

// TestPieceLevel does the same for single pieces placed by their connectors.
func TestPieceLevel(t *testing.T) {
	k := kit(t, "")
	pls := solveLevel(t, k, false, wfc.RuleOptions{Weights: map[string]float64{"wall": 4, "corner_outer": 3, wfc.EmptyPiece: 2}}, wfc.Options{Size: [3]int{6, 1, 6}, Seed: 4})
	o := write(t, k, pls, false)
	if len(o.m.Items) != len(k.Manifest.Pieces) {
		t.Fatalf("%d items for %d pieces", len(o.m.Items), len(k.Manifest.Pieces))
	}
	check(t, k, o)
}

// TestDocRejects checks the cells a grid map cannot hold.
func TestDocRejects(t *testing.T) {
	items := []kitgridmap.Item{{Name: "a"}}
	for _, m := range []*kitgridmap.Map{
		{CellSize: [3]float32{1, 1, 1}, Items: items, Cells: []kitgridmap.Cell{{Item: "b"}}},
		{CellSize: [3]float32{1, 1, 1}, Items: items, Cells: []kitgridmap.Cell{{Item: "a"}, {Item: "a", Orientation: 1}}},
		{CellSize: [3]float32{1, 1, 1}, Items: items, Cells: []kitgridmap.Cell{{Item: "a", Orientation: 48}}},
		{CellSize: [3]float32{1, 1, 1}, Items: append(items, items...)},
	} {
		if _, err := m.Doc("lib.glb"); err == nil {
			t.Errorf("%+v: no error", m)
		}
	}
}
