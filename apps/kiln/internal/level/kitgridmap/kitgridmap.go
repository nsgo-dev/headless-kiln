// Package kitgridmap writes a level assembled from a modular kit as an NSGo Game grid map, as Godot's GridMap places the items of a MeshLibrary: a *.gridmap.yaml (world3d.GridMapDoc) of cells, and boxes over runs of identical cells, each naming a mesh library item at one of the 48 orientations, the 24 rotations and their mirror images; the mesh library, one .glb holding a top node per item whose child nodes place the item's pieces; and a scene placing the grid map through ObjectDoc.GridMap.
package kitgridmap

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// Part is one model of a mesh library item: a model file on disk and its transform in the item's frame, which may mirror it but not shear it, since NSGo Game places it as a scene node.
type Part struct {
	File  string
	Local math3d.Mat4
}

// Item is one mesh library item, under the name grid map cells give it.
type Item struct {
	Name  string
	Parts []Part
}

// Cell is one occupied grid map cell.
type Cell struct {
	At          [3]int
	Item        string
	Orientation uint8
}

// Map is a grid map and the mesh library items it places. NSGo Game puts an item's origin at the centre of its cell, Origin + (At + 0.5) * CellSize, turned, and for an orientation from world3d.GridOrientationMirrored up mirrored, by world3d.GridOrientationMat4(Orientation).
type Map struct {
	Name     string
	Origin   [3]float32
	CellSize [3]float32
	Items    []Item
	Cells    []Cell
}

// Doc is m as a grid map document naming its mesh library by meshLibrary, a slash-separated path from the project root: NSGo Game's world3d.GridMap.ToDoc writes a box over each run of identical cells and the rest as cells, in canonical order.
func (m *Map) Doc(meshLibrary string) (*world3d.GridMapDoc, error) {
	lib := world3d.NewMeshLibrary()
	for _, it := range m.Items {
		if it.Name == "" {
			return nil, fmt.Errorf("kitgridmap: an item has no name")
		}
		if _, dup := lib.ByName(it.Name); dup {
			return nil, fmt.Errorf("kitgridmap: item %q is listed twice", it.Name)
		}
		lib.Add(world3d.MeshTileDef{Name: it.Name})
	}
	g := world3d.NewGridMap(math3d.Vec3{X: m.CellSize[0], Y: m.CellSize[1], Z: m.CellSize[2]}, lib)
	g.Origin = math3d.Vec3{X: m.Origin[0], Y: m.Origin[1], Z: m.Origin[2]}
	for _, c := range m.Cells {
		def, ok := lib.ByName(c.Item)
		if !ok {
			return nil, fmt.Errorf("kitgridmap: cell %v places %q, which is no item of the mesh library", c.At, c.Item)
		}
		if c.Orientation >= world3d.GridOrientationCountWithMirrors {
			return nil, fmt.Errorf("kitgridmap: cell %v: orientation %d is not below %d", c.At, c.Orientation, world3d.GridOrientationCountWithMirrors)
		}
		at := world3d.GridCoord{X: c.At[0], Y: c.At[1], Z: c.At[2]}
		if prev, taken := g.Cell(at); taken {
			was, _ := lib.Get(prev.TileID)
			return nil, fmt.Errorf("kitgridmap: %q and %q both fill cell %v, and a grid map cell holds one item", was.Name, c.Item, c.At)
		}
		g.SetCell(at, def.ID, c.Orientation)
	}
	return g.ToDoc(m.Name, meshLibrary)
}

// Encode is m's grid map document as NSGo Game writes it, with world3d.EncodeGridMap.
func (m *Map) Encode(meshLibrary string) ([]byte, *world3d.GridMapDoc, error) {
	doc, err := m.Doc(meshLibrary)
	if err != nil {
		return nil, nil, err
	}
	data, err := world3d.EncodeGridMap(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("kitgridmap: %w", err)
	}
	return data, doc, nil
}

// RotY is the exact rotation by deg degrees about +Y, a multiple of 90, as an object's rotY turns it: 90 takes +X to -Z.
func RotY(deg int) math3d.Mat4 {
	q := ((deg/90)%4 + 4) % 4
	c := [4]float32{1, 0, -1, 0}[q]
	s := [4]float32{0, 1, 0, -1}[q]
	return math3d.Mat4{
		c, 0, -s, 0,
		0, 1, 0, 0,
		s, 0, c, 0,
		0, 0, 0, 1,
	}
}

// MirrorX mirrors along X, as a scale of -1 along an object's own X does.
var MirrorX = math3d.Mat4{
	-1, 0, 0, 0,
	0, 1, 0, 0,
	0, 0, 1, 0,
	0, 0, 0, 1,
}

// Orientation is the grid map orientation turning an item by rot degrees about +Y as an object's rotY turns it, rot being a multiple of 90; NSGo Game's own table decides the index.
func Orientation(rot int) (uint8, error) {
	if rot%90 != 0 {
		return 0, fmt.Errorf("kitgridmap: a grid map turns items by quarter turns, not by %d degrees", rot)
	}
	return Split(RotY(rot))
}

// Split is the grid map orientation whose matrix is the upper 3x3 of m, any of the 48 signed axis permutations: one of the 24 rotations, or from world3d.GridOrientationMirrored up the mirror image of one, which NSGo Game draws by negating the item's own X before turning it.
func Split(m math3d.Mat4) (uint8, error) {
	r := m
	r[12], r[13], r[14] = 0, 0, 0
	for _, v := range []float32{r[0], r[1], r[2], r[4], r[5], r[6], r[8], r[9], r[10]} {
		if a := math.Abs(float64(v)); a > 1e-4 && math.Abs(a-1) > 1e-4 {
			return 0, fmt.Errorf("kitgridmap: %v is no quarter-turn rotation", m)
		}
	}
	o, ok := world3d.FindGridOrientation(r)
	if !ok {
		return 0, fmt.Errorf("kitgridmap: %v is no grid map orientation", m)
	}
	return o, nil
}
