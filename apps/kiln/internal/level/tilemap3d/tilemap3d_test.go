package tilemap3d

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d/mapspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// fixture copies a test map, its mapping file and the tileset into a fresh directory, with a kiln modular kit of 1 m cells in kit/, and returns the directory.
func fixture(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{name, strings.TrimSuffix(name, filepath.Ext(name)) + ".tilemap3d.yaml", "tiles.png"} {
		data, err := os.ReadFile(filepath.Join("testdata", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	kit, err := scenevertex.BuildModularKit(scenevertex.ModularKitSpec{Grid: 1, WallHeight: 1})
	if err != nil {
		t.Fatal(err)
	}
	kd := filepath.Join(dir, "kit")
	if err := os.MkdirAll(kd, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range kit.Pieces {
		glb, _, err := sceneexportglb.ExportGLB(p.Scene.Built, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(kd, p.Manifest.File), glb, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	js, err := json.Marshal(kit.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kd, "kit.json"), js, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// build loads the fixture's map and builds it with its mapping file, edited by edit when it is not nil.
func build(t *testing.T, dir, name string, edit func(*mapspec.File)) (*level, *Result) {
	t.Helper()
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	data, err := os.ReadFile(filepath.Join(dir, stem+".tilemap3d.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := mapspec.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(f)
	}
	src, err := Load(filepath.Join(dir, name), f.Level)
	if err != nil {
		t.Fatal(err)
	}
	o := Options{MappingDir: dir, SceneDir: dir, Name: stem}
	res, err := Build(src, f, o)
	if err != nil {
		t.Fatal(err)
	}
	lv := &level{src: src, file: f, report: &Report{}}
	if err := lv.resolve(o); err != nil {
		t.Fatal(err)
	}
	return lv, res
}

func intp(v int) *int { return &v }

func TestDungeonCounts(t *testing.T) {
	_, res := build(t, fixture(t, "dungeon.tmj"), "dungeon.tmj", nil)
	r := res.Report
	got := []int{r.Tiles, r.Mapped, r.Blocks, r.FlatTiles, r.Ramps, r.Crosses, r.Billboards, r.KitPieces, r.AutotileMisses}
	// 120 ground cells (12 raised into columns, 2 unmapped), 25 walls, 13 props and 5 rails
	want := []int{163, 161, 37, 106, 2, 9, 2, 5, 0}
	if !slices.Equal(got, want) {
		t.Fatalf("tiles, mapped, blocks, flat, ramps, crosses, billboards, kits, misses = %v, want %v", got, want)
	}
	if want := []Unmapped{{Layer: "ground", Tileset: "tiles", Tile: intp(artUnknown), Count: 2}}; !reflect.DeepEqual(r.Unmapped, want) {
		t.Fatalf("unmapped %+v", r.Unmapped)
	}
	if want := (Nodes{Objects: 4, Spawns: 1, Triggers: 1, Lights: 1, Markers: 1}); r.Nodes != want {
		t.Fatalf("nodes %+v", r.Nodes)
	}
	if len(r.Atlases) != 1 || r.Atlases[0].Pad != mapspec.DefaultPad || r.Atlases[0].Tiles != 9 {
		t.Fatalf("atlases %+v", r.Atlases)
	}
	// 12x10 cells in 8-cell chunks: four chunks, each with blocks and two with sprites
	if len(r.Chunks) != 4 || r.Triangles == 0 {
		t.Fatalf("chunks %+v", r.Chunks)
	}
}

// sample is the atlas pixel a face's tile point st shows.
func sample(a *atlas, fc face, st [2]float64) [4]uint8 {
	uv := a.uv(fc.tile.id, st, fc.tile.flags)
	b := a.img.Bounds()
	c := a.img.NRGBAAt(int(uv[0]*float64(b.Dx())), int(uv[1]*float64(b.Dy())))
	return [4]uint8{c.R, c.G, c.B, c.A}
}

func atlasOf(t *testing.T, lv *level, faces []face) *atlas {
	t.Helper()
	var ids []int
	for _, fc := range faces {
		if !slices.Contains(ids, fc.tile.id) {
			ids = append(ids, fc.tile.id)
		}
	}
	slices.Sort(ids)
	a, err := lv.buildAtlas(lv.src.Map.Tilesets[0], ids)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func cellFaces(faces []face, x, y int) []face {
	var out []face
	for _, fc := range faces {
		if fc.cx == x && fc.cy == y && !fc.decor {
			out = append(out, fc)
		}
	}
	return out
}

// TestTopAndSideUVs checks that a block's top shows its tile turned by the cell's flips and its sides the side tile upright, through the padded atlas.
func TestTopAndSideUVs(t *testing.T) {
	lv, _ := build(t, fixture(t, "meadow.ldtk"), "meadow.ldtk", nil)
	faces := lv.faces()
	a := atlasOf(t, lv, faces)
	// LDtk flips at cells 0..3 of row 1: none, horizontal, both, vertical.
	for x, want := range [][4]int{{0, 1, 2, 3}, {1, 0, 3, 2}, {3, 2, 1, 0}, {2, 3, 0, 1}} {
		fs := cellFaces(faces, x, 1)
		if len(fs) != 1 || fs[0].n != [3]float64{0, 1, 0} || fs[0].tile.id != artCorners {
			t.Fatalf("cell %d,1: faces %+v", x, fs)
		}
		for q, st := range [][2]float64{{0.25, 0.25}, {0.75, 0.25}, {0.25, 0.75}, {0.75, 0.75}} {
			c := cornerColors[want[q]]
			if got := sample(a, fs[0], st); got != [4]uint8{c.R, c.G, c.B, c.A} {
				t.Errorf("cell %d,1 quadrant %d shows %v, want quadrant %d", x, q, got, want[q])
			}
		}
	}

	lv, _ = build(t, fixture(t, "dungeon.tmj"), "dungeon.tmj", nil)
	faces = lv.faces()
	a = atlasOf(t, lv, faces)
	brick, err := lv.src.TileImage(lv.src.Map.Tilesets[0], artBrick)
	if err != nil {
		t.Fatal(err)
	}
	// The corner wall at 0,0 stands 2 m: its cap on top, and its north and west sides two bricks each; its neighbours cover the rest and the floor under it.
	fs := cellFaces(faces, 0, 0)
	var tops, sides int
	for _, fc := range fs {
		switch {
		case fc.n == [3]float64{0, 1, 0}:
			tops++
			if fc.tile.id != artCap || fc.pos[0][1] != 2 {
				t.Errorf("top %+v", fc)
			}
		case fc.n == dirNormal[north] || fc.n == dirNormal[west]:
			sides++
			if fc.tile.id != artBrick {
				t.Errorf("side tile %d", fc.tile.id)
			}
			for _, st := range [][2]float64{{0.1, 0.1}, {0.9, 0.3}, {0.5, 0.9}} {
				p := brick.NRGBAAt(int(st[0]*16), int(st[1]*16))
				s := [2]float64{fc.st[0][0] + st[0]*(fc.st[1][0]-fc.st[0][0]), fc.st[0][1] + st[1]*(fc.st[2][1]-fc.st[0][1])}
				if got := sample(a, fc, s); got != [4]uint8{p.R, p.G, p.B, p.A} {
					t.Errorf("side at %v shows %v, want %v", st, got, p)
				}
			}
		default:
			t.Errorf("unexpected face %+v", fc)
		}
	}
	if tops != 1 || sides != 4 {
		t.Fatalf("tops %d sides %d", tops, sides)
	}
	// The atlas repeats each tile's edge into its padding.
	i, _ := slices.BinarySearch(a.tiles, artBrick)
	cw := a.tw + 2*a.pad
	ox, oy := i%a.cols*cw, i/a.cols*(a.th+2*a.pad)
	if a.img.NRGBAAt(ox, oy) != brick.NRGBAAt(0, 0) || a.img.NRGBAAt(ox+cw-1, oy+a.pad+5) != brick.NRGBAAt(15, 5) {
		t.Fatal("padding does not repeat the tile's edge")
	}
}

// TestRampDirections checks that a ramp climbs to the terrain step beside it, not up the taller wall on its other side.
func TestRampDirections(t *testing.T) {
	lv, _ := build(t, fixture(t, "dungeon.tmj"), "dungeon.tmj", nil)
	want := map[[2]int]int{{8, 2}: east, {10, 4}: north}
	for _, r := range lv.ramps {
		d, ok := want[[2]int{r.x, r.y}]
		if !ok || r.dir != d || math.Abs(r.base) > 1e-9 || math.Abs(r.rise-0.5) > 1e-9 {
			t.Errorf("ramp at %d,%d: dir %d base %g rise %g, want dir %d base 0 rise 0.5", r.x, r.y, r.dir, r.base, r.rise, d)
		}
	}
	if len(lv.ramps) != len(want) {
		t.Errorf("%d ramps, want %d", len(lv.ramps), len(want))
	}
}

func TestFlagTurn(t *testing.T) {
	D, H, V := gametilemap.FlipDiagonal, gametilemap.FlipHorizontal, gametilemap.FlipVertical
	for _, c := range []struct {
		flags  uint32
		rot    int
		mirror bool
	}{{0, 0, false}, {D | H, 270, false}, {H | V, 180, false}, {D | V, 90, false}, {H, 0, true}, {V, 180, true}, {D, 90, true}, {D | H | V, 270, true}} {
		rot, mirror := flagTurn(c.flags)
		if rot != c.rot || mirror != c.mirror {
			t.Errorf("flags %x: rot %d mirror %v, want %d %v", c.flags, rot, mirror, c.rot, c.mirror)
		}
		// Turning and mirroring the piece sends its +X where the flips send the tile's right edge, and +Z where they send its bottom.
		th := float64(rot) * math.Pi / 180
		sx := 1.0
		if mirror {
			sx = -1
		}
		gotX := [2]float64{math.Cos(th) * sx, -math.Sin(th) * sx}
		gotZ := [2]float64{math.Sin(th), math.Cos(th)}
		// FlipST maps a cell point to the tile point it shows, so the tile's right edge and bottom show at the cell points that map to them.
		wantX, wantZ := [2]float64{}, [2]float64{}
		for _, cell := range [][2]float64{{1, 0.5}, {0, 0.5}, {0.5, 1}, {0.5, 0}} {
			p := FlipST(cell, c.flags)
			dir := [2]float64{cell[0]*2 - 1, cell[1]*2 - 1}
			if p == [2]float64{1, 0.5} {
				wantX = dir
			}
			if p == [2]float64{0.5, 1} {
				wantZ = dir
			}
		}
		if math.Abs(gotX[0]-wantX[0]) > 1e-9 || math.Abs(gotX[1]-wantX[1]) > 1e-9 || math.Abs(gotZ[0]-wantZ[0]) > 1e-9 || math.Abs(gotZ[1]-wantZ[1]) > 1e-9 {
			t.Errorf("flags %x: +X to %v, +Z to %v; the tile's right goes to %v and bottom to %v", c.flags, gotX, gotZ, wantX, wantZ)
		}
	}
}

// loadScene writes the result beside its scene and builds it with NSGo Game.
func loadScene(t *testing.T, dir string, res *Result) (*sceneformat.SceneDoc, *scenemodel.Built) {
	t.Helper()
	for _, f := range res.Files {
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	enc, err := sceneformat.Encode(res.Scene)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(enc, sceneformat.ParseOptions{File: "level.scene.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
	if err != nil {
		t.Fatal(err)
	}
	return doc, built
}

func object(doc *sceneformat.SceneDoc, id string) *sceneformat.ObjectDoc {
	for li := range doc.Layers {
		for oi := range doc.Layers[li].Objects {
			if o := &doc.Layers[li].Objects[oi]; o.ID == id {
				return o
			}
		}
	}
	return nil
}

// TestKitRotationsFromFlags checks that NSGo Game lays each rail piece as the cell's flips lay its arrow tile.
func TestKitRotationsFromFlags(t *testing.T) {
	dir := fixture(t, "dungeon.tmj")
	_, res := build(t, dir, "dungeon.tmj", nil)
	doc, built := loadScene(t, dir, res)
	// The arrow points along the tile's +x; flips none, D|H, H|V, D|V and H at x 6..10 of row 7.
	for i, want := range [][3]float32{{1, 0, 0}, {0, 0, 1}, {-1, 0, 0}, {0, 0, -1}, {-1, 0, 0}} {
		id := "kit_wall_" + string(rune('6'+i)) + "_7"
		if i == 4 {
			id = "kit_wall_10_7"
		}
		n := built.Objects[id]
		if n == nil || object(doc, id) == nil {
			t.Fatalf("no kit object %s", id)
		}
		d := n.WorldMatrix().TransformDir(math3d.Vec3{X: 1})
		if math.Abs(float64(d.X-want[0])) > 1e-4 || math.Abs(float64(d.Z-want[2])) > 1e-4 {
			t.Errorf("%s: +X goes to %v, want %v", id, d, want)
		}
		p := n.WorldMatrix().TransformPoint(math3d.Vec3{})
		if math.Abs(float64(p.X)-(float64(6+i)+0.5)) > 1e-4 || math.Abs(float64(p.Z)-7.5) > 1e-4 {
			t.Errorf("%s stands at %v", id, p)
		}
	}
	if o := object(doc, "kit_wall_10_7"); o.ScaleX == nil || *o.ScaleX != -1 {
		t.Errorf("mirrored rail scale %+v", o.ScaleX)
	}
}

func TestAutotile(t *testing.T) {
	lv, res := build(t, fixture(t, "meadow.ldtk"), "meadow.ldtk", nil)
	type pick struct {
		piece string
		rot   int
	}
	got := map[[2]int]pick{}
	for _, p := range lv.kits {
		got[[2]int{p.x, p.y}] = pick{p.piece, p.rot}
	}
	want := map[[2]int]pick{{1, 4}: {"wall", 0}, {2, 4}: {"wall", 0}, {3, 4}: {"corner_outer", 270}, {3, 5}: {"wall", 90}, {3, 6}: {"wall", 90}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("hedges %v, want %v", got, want)
	}
	if res.Report.KitPieces != 5 || res.Report.Colliders.Kits != 5 {
		t.Fatalf("report %+v", res.Report)
	}
	for _, c := range []struct{ mask, rot int }{{1 << east, 0}, {1 << north, 90}, {1 << west, 180}, {1 << south, 270}} {
		if piece, rot, ok := AutotilePick(&mapspec.Autotile{End: "end"}, c.mask); !ok || piece != "end" || rot != c.rot {
			t.Errorf("mask %b: %s %d %v", c.mask, piece, rot, ok)
		}
	}
	if _, _, ok := AutotilePick(&mapspec.Autotile{End: "end"}, 15); ok {
		t.Error("an autotile without a cross piece picked one for four neighbours")
	}
}

// TestMergedColliders checks that the boxes cover every colliding cell's span exactly once with far fewer boxes than cells.
func TestMergedColliders(t *testing.T) {
	_, res := build(t, fixture(t, "dungeon.tmj"), "dungeon.tmj", nil)
	var layer *sceneformat.LayerDoc
	for i := range res.Scene.Layers {
		if res.Scene.Layers[i].Name == "collision" {
			layer = &res.Scene.Layers[i]
		}
	}
	if layer == nil {
		t.Fatal("no collision layer")
	}
	type span struct{ lo, hi float64 }
	cover := map[span]map[[2]int]int{}
	boxes, ramps := 0, 0
	for _, o := range layer.Objects {
		col := o.Components[sceneformat.Collider3DComponentName].(map[string]any)
		w, h, d := col["width"].(float64), col["height"].(float64), col["depth"].(float64)
		if strings.HasPrefix(o.ID, "ramp_") {
			ramps++
			if o.RotX == 0 && o.RotZ == 0 {
				t.Errorf("ramp %s is not tilted", o.ID)
			}
			continue
		}
		boxes++
		s := span{math.Round((float64(o.Y)-h/2)*1000) / 1000, math.Round((float64(o.Y)+h/2)*1000) / 1000}
		if cover[s] == nil {
			cover[s] = map[[2]int]int{}
		}
		for x := int(math.Round(float64(o.X) - w/2)); x < int(math.Round(float64(o.X)+w/2)); x++ {
			for z := int(math.Round(float64(o.PosZ) - d/2)); z < int(math.Round(float64(o.PosZ)+d/2)); z++ {
				cover[s][[2]int{x, z}]++
			}
		}
	}
	want := map[span]int{{-0.1, 0}: 81, {-0.1, 2}: 25, {0, 0.5}: 6, {0, 1}: 6}
	for s, n := range want {
		if len(cover[s]) != n {
			t.Errorf("span %v covers %d cells, want %d", s, len(cover[s]), n)
		}
		for c, k := range cover[s] {
			if k != 1 {
				t.Errorf("span %v covers cell %v %d times", s, c, k)
			}
		}
	}
	if len(cover) != len(want) {
		t.Errorf("spans %v", cover)
	}
	c := res.Report.Colliders
	if c.Boxes != boxes || c.Ramps != 2 || ramps != 2 || c.Cells != 118 || boxes > 30 {
		t.Fatalf("colliders %+v, %d boxes", c, boxes)
	}
}

func TestObjectNodes(t *testing.T) {
	_, res := build(t, fixture(t, "meadow.ldtk"), "meadow.ldtk", nil)
	doc := res.Scene
	start := object(doc, "spawn_playerstart_0")
	if start == nil || !slices.Contains(start.Groups, mapspec.KindSpawn) || start.Properties["facing"] != "east" || toFloat(start.Properties["lives"]) != 3 || start.Properties["type"] != "PlayerStart" {
		t.Fatalf("spawn %+v", start)
	}
	// LDtk places the entity by its bottom-middle pivot at 40, 112, so its box's centre is cell 2.5, 6.5.
	if start.X != 2.5 || start.PosZ != 6.5 || start.Y != 0 {
		t.Fatalf("spawn at %v %v %v", start.X, start.Y, start.PosZ)
	}
	chest := object(doc, "marker_chest_0")
	if chest == nil || toFloat(chest.Properties["gold"]) != 50 || chest.Properties["locked"] != true {
		t.Fatalf("chest %+v", chest)
	}
	lamp := object(doc, "light_lamp_0")
	if lamp == nil || lamp.Light == nil || lamp.Light.Kind != sceneformat.LightPoint || lamp.Y != 1.2 {
		t.Fatalf("lamp %+v", lamp)
	}
	if want := (Nodes{Objects: 3, Spawns: 1, Lights: 1, Markers: 1}); res.Report.Nodes != want {
		t.Fatalf("nodes %+v", res.Report.Nodes)
	}
	// The IntGrid lava has no rule.
	if want := []Unmapped{{Layer: "Walls", IntGrid: intp(3), Count: 1}}; !reflect.DeepEqual(res.Report.Unmapped, want) {
		t.Fatalf("unmapped %+v", res.Report.Unmapped)
	}

	_, res = build(t, fixture(t, "dungeon.tmj"), "dungeon.tmj", nil)
	door := object(res.Scene, "trigger_trigger_0")
	if door == nil || door.Properties["message"] != "Enter the hall" || door.Properties["once"] != true || toFloat(door.Properties["damage"]) != 5 {
		t.Fatalf("trigger %+v", door)
	}
	body := door.Components[sceneformat.Body3DComponentName].(map[string]any)
	col := door.Components[sceneformat.Collider3DComponentName].(map[string]any)
	if body["kind"] != "trigger" || col["isTrigger"] != true || col["height"] != 2.5 || door.X != 4.5 || door.PosZ != 6.5 || door.Y != 1.25 {
		t.Fatalf("trigger %+v", door)
	}
	if sign := object(res.Scene, "marker_sign_0"); sign == nil || sign.Properties["text"] != "Welcome" || sign.Name != "sign" {
		t.Fatalf("sign %+v", sign)
	}
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return math.NaN()
}

func TestChunkBudget(t *testing.T) {
	_, res := build(t, fixture(t, "dungeon.tmj"), "dungeon.tmj", func(f *mapspec.File) { f.ChunkTriangles = 60 })
	if len(res.Report.Chunks) <= 4 {
		t.Fatalf("%d chunks under a 60-triangle budget", len(res.Report.Chunks))
	}
	total := 0
	for _, c := range res.Report.Chunks {
		if (c.Triangles > 60 || c.DecorTriangles > 60) && c.W*c.H > 1 {
			t.Errorf("chunk %+v over the budget", c)
		}
		total += c.Triangles + c.DecorTriangles
	}
	_, whole := build(t, fixture(t, "dungeon.tmj"), "dungeon.tmj", nil)
	if total != res.Report.Triangles || total != whole.Report.Triangles {
		t.Fatalf("triangles %d, report %d, unsplit %d", total, res.Report.Triangles, whole.Report.Triangles)
	}
}

// TestSceneLoads builds both levels' scenes with NSGo Game, models, kit pieces and billboard textures included.
func TestSceneLoads(t *testing.T) {
	for _, name := range []string{"dungeon.tmj", "meadow.ldtk"} {
		dir := fixture(t, name)
		_, res := build(t, dir, name, func(f *mapspec.File) { f.Collision = mapspec.CollisionMesh })
		_, built := loadScene(t, dir, res)
		for _, c := range res.Report.Chunks {
			if c.Model != "" && built.Models[c.Name] == nil {
				t.Errorf("%s: no model for %s", name, c.Name)
			}
		}
		if res.Report.Colliders.Meshes != len(res.Report.Chunks) || res.Report.Colliders.Boxes != 0 {
			t.Errorf("%s: colliders %+v", name, res.Report.Colliders)
		}
		if _, ok := built.ActiveCamera(16.0 / 9); !ok {
			t.Errorf("%s: no camera", name)
		}
	}
}

func TestDeterministic(t *testing.T) {
	dir := fixture(t, "dungeon.tmj")
	_, a := build(t, dir, "dungeon.tmj", nil)
	_, b := build(t, dir, "dungeon.tmj", nil)
	ea, _ := sceneformat.Encode(a.Scene)
	eb, _ := sceneformat.Encode(b.Scene)
	if !bytes.Equal(ea, eb) || len(a.Files) != len(b.Files) {
		t.Fatal("scenes differ between runs")
	}
	for i := range a.Files {
		if a.Files[i].Path != b.Files[i].Path || !bytes.Equal(a.Files[i].Data, b.Files[i].Data) {
			t.Fatalf("%s differs between runs", a.Files[i].Path)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, c := range []struct{ yaml, want string }{
		{"version: 2\nrules: []\n", "version 2"},
		{"version: 1\nrules: []\n", "at least one rule"},
		{"version: 1\nrules: [{tiles: [1]}]\n", "exactly one of"},
		{"version: 1\nrules: [{extrude: {}}]\n", "want a layer, tiles"},
		{"version: 1\nrules: [{tiles: [1], extrude: {}, cross: {}}]\n", "got 2"},
		{"version: 1\nrules: [{tiles: [1], kit: {kit: k}}]\n", "a piece or an autotile"},
		{"version: 1\ncollision: soft\nrules: [{tiles: [1], extrude: {}}]\n", "collision"},
		{"version: 1\nrules: [{tiles: [1], extrude: {}}]\nobjects: [{type: A, kind: door}]\n", "kind"},
		{"version: 1\nbogus: 1\nrules: [{tiles: [1], extrude: {}}]\n", "bogus"},
	} {
		if _, err := mapspec.Parse([]byte(c.yaml)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.yaml, err, c.want)
		}
	}
}

// TestSourceLayers checks that Load stacks the maps' tile and IntGrid layers as their files do, joins an IntGrid layer to its auto tiles and reads tile classes and enum tags.
func TestSourceLayers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		layers []string
		tagged map[uint32]string
	}{
		{"dungeon.tmj", []string{"height:tiles", "ground:tiles", "walls:tiles", "props:tiles", "rails:tiles"}, map[uint32]string{4: "wall", 6: "ramp", 7: "grass", 9: "grass"}},
		{"meadow.ldtk", []string{"Height:intgrid", "Ground:tiles", "Walls:tiles+intgrid", "Hedges:intgrid", "Decor:tiles"}, map[uint32]string{7: "grass", 9: "grass"}},
	} {
		src, err := Load(filepath.Join("testdata", tc.name), "")
		if err != nil {
			t.Fatal(err)
		}
		var layers []string
		for _, l := range src.Layers {
			var kinds []string
			if l.GIDs != nil {
				kinds = append(kinds, "tiles")
			}
			if l.IntGrid != nil {
				kinds = append(kinds, "intgrid")
			}
			layers = append(layers, l.Name+":"+strings.Join(kinds, "+"))
		}
		if !slices.Equal(layers, tc.layers) {
			t.Errorf("%s: layers %v, want %v", tc.name, layers, tc.layers)
		}
		tagged := map[uint32]string{}
		for gid := range uint32(64) {
			if c := src.Classes(gid | gametilemap.FlipHorizontal); len(c) > 0 {
				tagged[gid] = strings.Join(c, ",")
			}
		}
		if !reflect.DeepEqual(tagged, tc.tagged) {
			t.Errorf("%s: classes %v, want %v", tc.name, tagged, tc.tagged)
		}
	}
	data, err := os.ReadFile("testdata/meadow.ldtk")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	for _, l := range doc["levels"].([]any)[0].(map[string]any)["layerInstances"].([]any) {
		if l := l.(map[string]any); l["__identifier"] == "Height" {
			l["__cWid"], l["__cHei"], l["__gridSize"], l["intGridCsv"] = 5, 4, 32, []int{}
		}
	}
	data, err = json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "half.ldtk")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(file, ""); err == nil || !strings.Contains(err.Error(), `IntGrid layer "Height" is 5x4 cells and the level 10x8`) {
		t.Errorf("half-resolution IntGrid layer: %v", err)
	}
}

// TestSizeLimits checks that a map whose size, or whose cell's height, is a number no map has is refused before anything is made of it.
func TestSizeLimits(t *testing.T) {
	dir := t.TempDir()
	wide := filepath.Join(dir, "wide.tmx")
	if err := os.WriteFile(wide, []byte(`<map version="1.10" orientation="orthogonal" renderorder="right-down" width="4294967295" height="2" tilewidth="16" tileheight="16" infinite="0"><layer id="1" name="ground" width="2" height="1"><data encoding="csv">1,1</data></layer></map>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(wide, ""); err == nil || !strings.Contains(err.Error(), "want 1 to 4096 cells") {
		t.Errorf("a map 4294967295 cells wide: %v", err)
	}

	dir = fixture(t, "meadow.ldtk")
	data, err := os.ReadFile(filepath.Join(dir, "meadow.ldtk"))
	if err != nil {
		t.Fatal(err)
	}
	// The last layer is the bottom one, Height.
	const grid = `"intGridCsv": [`
	i := bytes.LastIndex(data, []byte(grid)) + len(grid)
	j := i + bytes.IndexByte(data[i:], ',')
	data = slices.Concat(data[:i], []byte("2147483647"), data[j:])
	if err := os.WriteFile(filepath.Join(dir, "meadow.ldtk"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := os.ReadFile(filepath.Join(dir, "meadow.tilemap3d.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := mapspec.Parse(spec)
	if err != nil {
		t.Fatal(err)
	}
	src, err := Load(filepath.Join(dir, "meadow.ldtk"), f.Level)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Build(src, f, Options{MappingDir: dir, SceneDir: dir, Name: "meadow"}); err == nil || !strings.Contains(err.Error(), "tiles high: want at most 4096") {
		t.Errorf("a cell 2147483647 tiles high: %v", err)
	}
}
