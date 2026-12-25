package tilemap3d

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/kitgridmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/kitgridmap/kitgridmaptest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d/mapspec"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// TestGridMapFlips checks that every combination of a cell's flip flags, turned and mirrored by flagTurn as kitObjects turns and mirrors a piece, splits into the grid map orientation, mirrored when the flips mirror, whose matrix is the piece's own transform.
func TestGridMapFlips(t *testing.T) {
	for flags := range uint32(8) {
		f := flags << 29 & gametilemap.FlipMask
		rot, mirror := flagTurn(f)
		sx := float32(1)
		if mirror {
			sx = -1
		}
		obj := math3d.TRS(math3d.Vec3{}, math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(float64(rot)*math.Pi/180)), math3d.Vec3{X: sx, Y: 1, Z: 1})
		o, err := kitgridmap.Split(kitgridmap.RotY(rot).Mul(math3d.Scale(math3d.Vec3{X: sx, Y: 1, Z: 1})))
		if err != nil {
			t.Fatal(err)
		}
		want := ((rot/90)%4 + 4) % 4
		if mirror {
			want += world3d.GridOrientationMirrored
		}
		if got := world3d.GridOrientationMat4(o); int(o) != want || world3d.GridOrientationIsMirrored(o) != mirror || !got.ApproxEqual(obj, 1e-6) {
			t.Errorf("flags %x: rot %d mirror %v split into orientation %d, %v, want %d, %v", f, rot, mirror, o, got, want, obj)
		}
	}
}

// TestGridMapMatchesScene builds both maps' kit pieces, the dungeon's flipped and mirrored on terraced ground and the meadow's autotiled hedges, as objects and as a grid map, holds the grid map to the objects, and checks that the scene's physics gives every kit piece the scene output gives a static body a grid map collider.
func TestGridMapMatchesScene(t *testing.T) {
	for _, name := range []string{"dungeon.tmj", "meadow.ldtk"} {
		t.Run(name, func(t *testing.T) {
			dir := fixture(t, name)
			stem := strings.TrimSuffix(name, filepath.Ext(name))
			lv, sceneRes := build(t, dir, name, nil)
			gridRes := buildGridMap(t, dir, name)
			sdoc, scene := loadScene(t, dir, sceneRes)
			_, grid := loadScene(t, dir, gridRes)
			m, _, err := lv.kitMap(stem)
			if err != nil || m == nil {
				t.Fatalf("kit map %v %v", m, err)
			}
			var pieces []kitgridmaptest.Placed
			for _, l := range sdoc.Layers {
				for _, o := range l.Objects {
					if slices.Contains(o.Groups, "kit") {
						abs, _ := filepath.Abs(filepath.Join(dir, filepath.FromSlash(o.Model)))
						pieces = append(pieces, kitgridmaptest.Placed{File: abs, World: scene.Objects[o.ID].WorldMatrix()})
					}
				}
			}
			if len(pieces) == 0 || len(pieces) != sceneRes.Report.KitPieces {
				t.Fatalf("%d kit objects of %d pieces", len(pieces), sceneRes.Report.KitPieces)
			}
			gr := gridRes.Report.GridMap
			if gr == nil || gr.Cells+gr.Boxes == 0 {
				t.Fatalf("report %+v", gr)
			}
			var data []byte
			for _, f := range gridRes.Files {
				if f.Path == gr.GridMap {
					data = f.Data
				}
			}
			kitgridmaptest.Check(t, kitgridmaptest.Level{Dir: dir, GridMap: gr.GridMap, Map: m, Data: data, Pieces: pieces, SceneBuilt: scene, GridBuilt: grid, GridMapNode: "kit_gridmap"})
			if name == "dungeon.tmj" && !slices.ContainsFunc(m.Cells, func(c kitgridmap.Cell) bool { return world3d.GridOrientationIsMirrored(c.Orientation) }) {
				t.Error("the dungeon's mirrored rail has no mirrored orientation")
			}
			if len(m.Items) != len(lv.kits[0].kit.Manifest.Pieces) {
				t.Errorf("%d items for the kit's %d pieces", len(m.Items), len(lv.kits[0].kit.Manifest.Pieces))
			}
			bodies := 0
			for _, l := range sdoc.Layers {
				for _, o := range l.Objects {
					if slices.Contains(o.Groups, "kit") && o.Components[sceneformat.Body3DComponentName] != nil {
						bodies++
					}
				}
			}
			if gr.Colliders != string(sceneformat.GridMapCollidersBoxes) || gr.Passable != nil || bodies != len(m.Cells) || gridRes.Report.Colliders.Kits != bodies {
				t.Fatalf("colliders %q, passable %v, %d kit bodies in the scene output and %d counted for %d cells", gr.Colliders, gr.Passable, bodies, gridRes.Report.Colliders.Kits, len(m.Cells))
			}
			checkGridColliders(t, grid, "kit_gridmap", len(m.Cells))

			again := buildGridMap(t, dir, name)
			ea, _ := sceneformat.Encode(gridRes.Scene)
			eb, _ := sceneformat.Encode(again.Scene)
			if !bytes.Equal(ea, eb) || len(gridRes.Files) != len(again.Files) {
				t.Fatal("scenes differ between runs")
			}
			for i := range gridRes.Files {
				if !bytes.Equal(gridRes.Files[i].Data, again.Files[i].Data) {
					t.Fatalf("%s differs between runs", gridRes.Files[i].Path)
				}
			}
		})
	}
}

// checkGridColliders builds the physics of the built scene and checks that grid map object id has static box bodies, exactly the ones world3d.GridMap.BuildStaticBodies makes, and that the centre of each of its cells' item bounds, all cells of them, lies in one.
func checkGridColliders(t *testing.T, built *scenemodel.Built, id string, cells int) {
	t.Helper()
	phys, err := scenemodel.BuildPhysics(built, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	gm, node := built.GridMaps[id], built.Objects[id]
	bodies := phys.GridMapBodies[id]
	if want := gm.BuildStaticBodies(world3d.GridColliderOptions{}); len(bodies) == 0 || len(bodies) != len(want) {
		t.Fatalf("%d grid map bodies, BuildStaticBodies makes %d", len(bodies), len(want))
	}
	n := 0
	gm.EachCell(func(c world3d.GridCoord, gc world3d.GridCell) bool {
		n++
		def, _ := gm.Library.Get(gc.TileID)
		lb := def.LocalBounds.Transform(node.WorldMatrix().Mul(gm.CellTransform(c, gc.Orientation)))
		p := lb.Min.Add(lb.Max).Scale(0.5)
		if !slices.ContainsFunc(bodies, func(b *physics3d.Body) bool {
			h := b.Shape.Box.HalfExtents
			const e = 1e-4
			return math.Abs(float64(p.X-b.Pos.X)) <= float64(h.X)+e && math.Abs(float64(p.Y-b.Pos.Y)) <= float64(h.Y)+e && math.Abs(float64(p.Z-b.Pos.Z)) <= float64(h.Z)+e
		}) {
			t.Errorf("cell %v of %s: no collider holds its item's centre %v", c, def.Name, p)
		}
		return true
	})
	if n != cells {
		t.Fatalf("the grid map holds %d cells, want %d", n, cells)
	}
}

// TestGridMapPassableAndMesh gives half the dungeon's rails no collider, which puts them in a second grid map without colliders, and then writes the colliding grid map's colliders as a triangle mesh for collision: mesh.
func TestGridMapPassableAndMesh(t *testing.T) {
	dir := fixture(t, "dungeon.tmj")
	lv, _ := build(t, dir, "dungeon.tmj", nil)
	solid := 0
	for i := range lv.kits {
		lv.kits[i].collide = i%2 == 0
		if lv.kits[i].collide {
			solid++
		}
	}
	for _, mode := range []string{mapspec.CollisionBoxes, mapspec.CollisionMesh} {
		lv.file.Collision = mode
		lv.report.Colliders.Kits = 0
		objs, files, rep, err := lv.kitGridMap("dungeon_chunks", "dungeon")
		if err != nil {
			t.Fatal(err)
		}
		if len(objs) != 2 || rep.Colliders != mode || rep.Passable == nil || rep.Passable.Colliders != "" || objs[1].GridMapColliders != "" || lv.report.Colliders.Kits != solid {
			t.Fatalf("%s: objects %+v, report %+v, %d kit colliders", mode, objs, rep, lv.report.Colliders.Kits)
		}
		res := &Result{Files: files, Scene: &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: "dungeon", Layers: []sceneformat.LayerDoc{{Name: "level", Objects: objs}}}}
		_, built := loadScene(t, dir, res)
		if mode == mapspec.CollisionBoxes {
			checkGridColliders(t, built, "kit_gridmap", solid)
			continue
		}
		phys, err := scenemodel.BuildPhysics(built, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if phys.TriMeshes["kit_gridmap"] == nil || phys.TriMeshes["kit_gridmap_passable"] != nil || len(phys.GridMapBodies) != 0 {
			t.Fatalf("mesh: trimeshes %v, grid map bodies %v", phys.TriMeshes, phys.GridMapBodies)
		}
	}
}

func buildGridMap(t *testing.T, dir, name string) *Result {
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
	src, err := Load(filepath.Join(dir, name), f.Level)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Build(src, f, Options{MappingDir: dir, SceneDir: dir, Name: stem, GridMap: true})
	if err != nil {
		t.Fatal(err)
	}
	return res
}
