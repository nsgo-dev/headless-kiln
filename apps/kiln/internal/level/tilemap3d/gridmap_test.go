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
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// TestGridMapFlips checks that every combination of a cell's flip flags, turned and mirrored by flagTurn as kitObjects turns and mirrors a piece, splits into the grid map orientation and mirrored item whose product is the piece's own transform.
func TestGridMapFlips(t *testing.T) {
	for flags := range uint32(8) {
		f := flags << 29 & gametilemap.FlipMask
		rot, mirror := flagTurn(f)
		sx := float32(1)
		if mirror {
			sx = -1
		}
		obj := math3d.TRS(math3d.Vec3{}, math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(float64(rot)*math.Pi/180)), math3d.Vec3{X: sx, Y: 1, Z: 1})
		o, m, err := kitgridmap.Split(kitgridmap.RotY(rot).Mul(math3d.Scale(math3d.Vec3{X: sx, Y: 1, Z: 1})))
		if err != nil {
			t.Fatal(err)
		}
		got := world3d.GridOrientationMat4(o)
		if m {
			got = got.Mul(kitgridmap.MirrorX)
		}
		if m != mirror || int(o) != ((rot/90)%4+4)%4 || !got.ApproxEqual(obj, 1e-6) {
			t.Errorf("flags %x: rot %d mirror %v split into orientation %d mirror %v, %v, want %v", f, rot, mirror, o, m, got, obj)
		}
	}
}

// TestGridMapMatchesScene builds both maps' kit pieces, the dungeon's flipped and mirrored on terraced ground and the meadow's autotiled hedges, as objects and as a grid map, and holds the grid map to the objects.
func TestGridMapMatchesScene(t *testing.T) {
	for _, name := range []string{"dungeon.tmj", "meadow.ldtk"} {
		t.Run(name, func(t *testing.T) {
			dir := fixture(t, name)
			stem := strings.TrimSuffix(name, filepath.Ext(name))
			lv, sceneRes := build(t, dir, name, nil)
			gridRes := buildGridMap(t, dir, name)
			sdoc, scene := loadScene(t, dir, sceneRes)
			_, grid := loadScene(t, dir, gridRes)
			m, err := lv.kitMap(stem)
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
			if name == "dungeon.tmj" && !slices.ContainsFunc(m.Items, func(it kitgridmap.Item) bool { return strings.HasSuffix(it.Name, "_mirror") }) {
				t.Error("the dungeon's mirrored rail has no mirrored item")
			}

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
