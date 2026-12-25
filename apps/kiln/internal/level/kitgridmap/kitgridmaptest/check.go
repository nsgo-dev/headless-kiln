// Package kitgridmaptest holds a level written as a kitgridmap grid map to the scene output of the same level, for the tests of the commands that write both.
package kitgridmaptest

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/kitgridmap"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// Placed is one piece model, by its absolute path, at its world transform.
type Placed struct {
	File  string
	World math3d.Mat4
}

// Level is one level written both ways under Dir, the project root both are read from.
type Level struct {
	Dir         string
	GridMap     string
	Map         *kitgridmap.Map
	Data        []byte
	Pieces      []Placed
	SceneBuilt  *scenemodel.Built
	GridBuilt   *scenemodel.Built
	GridMapNode string
}

// Check holds the grid map to the scene output: it round-trips through NSGo Game's ParseGridMap and EncodeGridMap; LoadGridMapFS resolves its mesh library and every item, each with geometry; the mesh library's binary chunk is no longer than the piece files' together, so each piece is written once however many items use it; its boxes and cells expand to exactly the cells of the Map; every piece the scene places stands at the same world transform within 1e-5 as one part of one item the scene model's grid map places; the scene model instances each part of an item where the item's nodes place it in each cell; and both levels draw the same geometry, measured by moments of their world-space vertices, vertex normals and winding.
func Check(t testing.TB, l Level) {
	t.Helper()
	parsed, err := world3d.ParseGridMapWith(l.Data, l.GridMap)
	if err != nil {
		t.Fatal(err)
	}
	again, err := world3d.EncodeGridMap(parsed)
	if err != nil || !bytes.Equal(again, l.Data) {
		t.Fatalf("the grid map changed through ParseGridMap and EncodeGridMap (%v):\n%s\n%s", err, l.Data, again)
	}
	gm, gdoc, err := world3d.LoadGridMapFS(os.DirFS(l.Dir), l.GridMap)
	if err != nil {
		t.Fatal(err)
	}
	if gm.Library.Len() != len(l.Map.Items) {
		t.Fatalf("mesh library %s holds %d items, want %d", gdoc.MeshLibrary, gm.Library.Len(), len(l.Map.Items))
	}
	items := map[string]kitgridmap.Item{}
	for _, it := range l.Map.Items {
		if def, ok := gm.Library.ByName(it.Name); !ok || def.LocalBounds.Empty() {
			t.Fatalf("mesh library %s has no item %s with geometry", gdoc.MeshLibrary, it.Name)
		}
		items[it.Name] = it
	}
	lib, err := os.ReadFile(filepath.Join(l.Dir, filepath.FromSlash(gdoc.MeshLibrary)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]bool{}
	pieceBytes := 0
	for _, it := range l.Map.Items {
		for _, p := range it.Parts {
			if !files[p.File] {
				files[p.File] = true
				data, err := os.ReadFile(p.File)
				if err != nil {
					t.Fatal(err)
				}
				pieceBytes += binChunk(t, data)
			}
		}
	}
	if n := binChunk(t, lib); n > pieceBytes {
		t.Fatalf("mesh library %s holds %d bytes of buffers, more than the %d of its %d piece files", gdoc.MeshLibrary, n, pieceBytes, len(files))
	}

	type cell struct {
		item   string
		orient uint8
	}
	want := map[[3]int]cell{}
	for _, c := range l.Map.Cells {
		want[c.At] = cell{c.Item, c.Orientation}
	}
	got := map[[3]int]cell{}
	n := 0
	for _, b := range parsed.Boxes {
		for y := b.Min[1]; y <= b.Max[1]; y++ {
			for z := b.Min[2]; z <= b.Max[2]; z++ {
				for x := b.Min[0]; x <= b.Max[0]; x++ {
					got[[3]int{x, y, z}] = cell{b.Tile, b.Orientation}
					n++
				}
			}
		}
	}
	for _, c := range parsed.Cells {
		got[*c.At] = cell{c.Tile, c.Orientation}
		n++
	}
	if n != len(want) || !reflect.DeepEqual(got, want) {
		t.Fatalf("boxes and cells expand to %d cells %v, want %d %v", n, got, len(want), want)
	}

	built, node := l.GridBuilt.GridMaps[l.GridMapNode], l.GridBuilt.Objects[l.GridMapNode]
	if built == nil || node == nil {
		t.Fatalf("the scene model built no grid map %s", l.GridMapNode)
	}
	if built.Library.Len() != len(l.Map.Items) {
		t.Fatalf("the scene model resolved %d items, want %d", built.Library.Len(), len(l.Map.Items))
	}
	var fromGrid []Placed
	var cells, instances []math3d.Mat4
	built.EachCell(func(c world3d.GridCoord, gc world3d.GridCell) bool {
		def, _ := built.Library.Get(gc.TileID)
		x := node.WorldMatrix().Mul(built.CellTransform(c, gc.Orientation))
		cells = append(cells, x)
		if len(def.Parts) == 0 {
			instances = append(instances, x)
		}
		for _, p := range def.Parts {
			instances = append(instances, x.Mul(p.Transform))
		}
		for _, p := range items[def.Name].Parts {
			abs, _ := filepath.Abs(p.File)
			fromGrid = append(fromGrid, Placed{abs, x.Mul(p.Local)})
		}
		return true
	})
	if len(fromGrid) != len(l.Pieces) || len(cells) != len(l.Map.Cells) {
		t.Fatalf("the grid map places %d pieces in %d cells, the scene %d pieces in %d", len(fromGrid), len(cells), len(l.Pieces), len(l.Map.Cells))
	}
	used := make([]bool, len(fromGrid))
	for _, s := range l.Pieces {
		found := false
		for i, g := range fromGrid {
			if !used[i] && g.File == s.File && g.World.ApproxEqual(s.World, 1e-5) {
				used[i], found = true, true
				break
			}
		}
		if !found {
			t.Fatalf("no grid map part places %s at %v", filepath.Base(s.File), s.World)
		}
	}
	inst := node.Children()
	if len(inst) != len(instances) {
		t.Fatalf("%d instances of %d item parts in %d cells", len(inst), len(instances), len(cells))
	}
	taken := make([]bool, len(instances))
	for _, c := range inst {
		w := c.WorldMatrix()
		found := false
		for i, x := range instances {
			if !taken[i] && x.ApproxEqual(w, 1e-5) {
				taken[i], found = true, true
				break
			}
		}
		if !found {
			t.Fatalf("instance %s at %v stands where no item part of any cell does", c.Name, w)
		}
	}
	a, b := moments(l.SceneBuilt), moments(l.GridBuilt)
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-3*math.Max(1, math.Abs(a[i])) {
			t.Fatalf("the scene and the grid map draw different geometry: moment %d is %v and %v", i, a[i], b[i])
		}
	}
}

// moments sums, over every triangle corner every drawable draws, its world position p, p times p, its world vertex normal n and p times n, and over every triangle its centroid times the normal of the face NSGo Game draws, which turns with its winding: geometry moved, turned, mirrored or wound the other way changes them.
func moments(b *scenemodel.Built) []float64 {
	out := make([]float64, 1+3+9+3+9+9)
	for _, d := range b.Drawables {
		w := d.Node.WorldMatrix()
		mirrors := w.Det() < 0
		for _, p := range d.Parts {
			m := p.Mesh
			idx := m.Indices
			if len(idx) == 0 {
				idx = make([]uint32, len(m.Positions))
				for i := range idx {
					idx[i] = uint32(i)
				}
			}
			for i := 0; i+2 < len(idx); i += 3 {
				var c [3][3]float64
				for k := range 3 {
					v := idx[i+k]
					wp := w.TransformPoint(m.Positions[v])
					pos := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					c[k] = pos
					var nrm [3]float64
					if len(m.Normals) > 0 {
						// The nodes here turn, mirror and scale uniformly, so their inverse transpose turns normals as they do, up to scale.
						wn := w.TransformDir(m.Normals[v])
						l := math.Sqrt(float64(wn.X*wn.X + wn.Y*wn.Y + wn.Z*wn.Z))
						if l > 0 {
							nrm = [3]float64{float64(wn.X) / l, float64(wn.Y) / l, float64(wn.Z) / l}
						}
					}
					out[0]++
					for a := range 3 {
						out[1+a] += pos[a]
						out[13+a] += nrm[a]
						for b := range 3 {
							out[4+3*a+b] += pos[a] * pos[b]
							out[16+3*a+b] += pos[a] * nrm[b]
						}
					}
				}
				e1 := [3]float64{c[1][0] - c[0][0], c[1][1] - c[0][1], c[1][2] - c[0][2]}
				e2 := [3]float64{c[2][0] - c[0][0], c[2][1] - c[0][1], c[2][2] - c[0][2]}
				n := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
				if mirrors {
					// NSGo Game's renderer draws a mirroring node's triangles with clockwise front faces, so the face it shows is the other side.
					n = [3]float64{-n[0], -n[1], -n[2]}
				}
				for a := range 3 {
					cen := (c[0][a] + c[1][a] + c[2][a]) / 3
					for b := range 3 {
						out[25+3*a+b] += cen * n[b]
					}
				}
			}
		}
	}
	return out
}

// binChunk is the length of the binary chunk of the .glb data, 0 when it has none.
func binChunk(t testing.TB, data []byte) int {
	t.Helper()
	if len(data) < 20 || binary.LittleEndian.Uint32(data) != 0x46546C67 {
		t.Fatal("not a .glb")
	}
	at := 20 + int(binary.LittleEndian.Uint32(data[12:]))
	if at+8 > len(data) {
		return 0
	}
	return int(binary.LittleEndian.Uint32(data[at:]))
}
