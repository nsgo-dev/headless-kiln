package tilemap3d

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/kitgridmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d/mapspec"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// GridMapReport is the grid map -format gridmap places the kit pieces with.
type GridMapReport struct {
	GridMap     string     `json:"gridMap"`
	MeshLibrary string     `json:"meshLibrary"`
	Items       int        `json:"items"`
	Boxes       int        `json:"boxes"`
	Cells       int        `json:"cells"`
	CellSize    [3]float32 `json:"cellSize"`
	Origin      [3]float32 `json:"origin"`
	// Colliders is the scene's gridMapColliders for the grid map, boxes or mesh, empty when its pieces collide with nothing.
	Colliders string `json:"colliders,omitempty"`
	// Passable is the second grid map, sharing the mesh library, that holds the kit pieces whose rules do not collide when others do, since a grid map gives every cell colliders or none.
	Passable *GridMapReport `json:"passable,omitempty"`
}

// gridMapQuantum is the step, in metres, kit pieces' heights are compared at when they are laid on grid map storeys.
const gridMapQuantum = 1e-6

// kitGridMap places the kit pieces as an NSGo Game grid map named name in dir, with the mesh library it names, instead of an object each, or returns no object when the map has none. When the mapping file's collision is boxes or mesh, the scene builds the grid map's static colliders (gridMapColliders) from its items' bounds or triangles; kit pieces that do not collide while others do go in a second grid map without them.
func (lv *level) kitGridMap(dir, name string) ([]sceneformat.ObjectDoc, []OutFile, *GridMapReport, error) {
	m, collide, err := lv.kitMap(name)
	if m == nil || err != nil {
		return nil, nil, nil, err
	}
	libPath := dir + "/kit.meshlib.glb"
	lib, err := kitgridmap.LibraryGLB(m.Items)
	if err != nil {
		return nil, nil, nil, err
	}
	var mode sceneformat.GridMapCollidersMode
	switch lv.file.Collision {
	case mapspec.CollisionBoxes:
		mode = sceneformat.GridMapCollidersBoxes
	case mapspec.CollisionMesh:
		mode = sceneformat.GridMapCollidersMesh
	}
	solid, passable := *m, *m
	solid.Cells, passable.Cells = nil, nil
	for i, c := range m.Cells {
		if collide[i] && mode != "" {
			solid.Cells = append(solid.Cells, c)
		} else {
			passable.Cells = append(passable.Cells, c)
		}
	}
	if len(solid.Cells) == 0 {
		solid, passable.Cells, mode = passable, nil, ""
	}
	files := []OutFile{{Path: libPath, Data: lib}}
	var objs []sceneformat.ObjectDoc
	// write adds the grid map g as file and an object id placing it; a grid map names its mesh library by path from the project root, the scene's directory.
	write := func(g *kitgridmap.Map, file, id string, mode sceneformat.GridMapCollidersMode) (*GridMapReport, error) {
		data, doc, err := g.Encode(libPath)
		if err != nil {
			return nil, err
		}
		files = append(files, OutFile{Path: file, Data: data})
		objs = append(objs, sceneformat.ObjectDoc{ID: id, GridMap: file, GridMapColliders: mode, Groups: []string{"kit"}})
		return &GridMapReport{GridMap: file, MeshLibrary: libPath, Items: len(g.Items), Boxes: len(doc.Boxes), Cells: len(doc.Cells), CellSize: g.CellSize, Origin: g.Origin, Colliders: string(mode)}, nil
	}
	rep, err := write(&solid, dir+"/kit.gridmap.yaml", "kit_gridmap", mode)
	if err != nil {
		return nil, nil, nil, err
	}
	if mode != "" {
		lv.report.Colliders.Kits += len(solid.Cells)
	}
	if len(passable.Cells) > 0 {
		passable.Name = name + "_passable"
		if rep.Passable, err = write(&passable, dir+"/kit_passable.gridmap.yaml", "kit_gridmap_passable", ""); err != nil {
			return nil, nil, nil, err
		}
	}
	return objs, files, rep, nil
}

// kitMap is the grid map of the kit pieces, nil when there are none, and whether each of its cells collides. A cell is tileSize along X and Z, and the storey height the largest step every piece's base is a whole number of from the lowest, so each piece stands where kitObjects stands it. An item is a kit piece scaled to tileSize as kitObjects scales it, and a cell whose flips mirror its piece takes a mirrored orientation; the kits are named by index when there is more than one.
func (lv *level) kitMap(name string) (*kitgridmap.Map, []bool, error) {
	if len(lv.kits) == 0 {
		return nil, nil, nil
	}
	ts := lv.file.TileSize
	var paths []string
	for _, p := range lv.kits {
		if !slices.Contains(paths, p.kitPath) {
			paths = append(paths, p.kitPath)
		}
	}
	slices.Sort(paths)
	itemName := func(kitPath, piece string) string {
		if len(paths) > 1 {
			return fmt.Sprintf("kit%d_%s", slices.Index(paths, kitPath), piece)
		}
		return piece
	}

	steps := make([]int64, len(lv.kits))
	for i, p := range lv.kits {
		steps[i] = int64(math.Round(p.base / gridMapQuantum))
	}
	low := slices.Min(steps)
	var step int64
	for _, s := range steps {
		step = gcd(step, s-low)
	}
	cy := ts
	if step > 0 {
		cy = float64(step) * gridMapQuantum
	}
	base := math.Inf(1)
	for _, p := range lv.kits {
		base = math.Min(base, p.base)
	}
	m := &kitgridmap.Map{
		Name:     name,
		Origin:   [3]float32{0, float32(base - cy/2), 0},
		CellSize: [3]float32{float32(ts), float32(cy), float32(ts)},
	}

	collide := make([]bool, len(lv.kits))
	for i, p := range lv.kits {
		sx := float32(1)
		if p.mirror {
			sx = -1
		}
		orient, err := kitgridmap.Split(kitgridmap.RotY(p.rot).Mul(math3d.Scale(math3d.Vec3{X: sx, Y: 1, Z: 1})))
		if err != nil {
			return nil, nil, fmt.Errorf("kit piece %s at %d,%d: %w", p.piece, p.x, p.y, err)
		}
		y := 0
		if step > 0 {
			y = int((steps[i] - low) / step)
		}
		m.Cells = append(m.Cells, kitgridmap.Cell{At: [3]int{p.x, y, p.y}, Item: itemName(p.kitPath, p.piece), Orientation: orient})
		collide[i] = p.collide
	}
	for _, kp := range paths {
		k := lv.kits[slices.IndexFunc(lv.kits, func(p kitPiece) bool { return p.kitPath == kp })].kit
		// kitObjects scales a piece when its kit's grid is not tileSize.
		s := float32(ts / k.Manifest.Grid)
		if math.Abs(float64(s)-1) <= 1e-6 {
			s = 1
		}
		for pi, pc := range k.Manifest.Pieces {
			m.Items = append(m.Items, kitgridmap.Item{Name: itemName(kp, pc.Piece), Parts: []kitgridmap.Part{{File: k.PieceFile(pi), Local: math3d.Scale(math3d.Vec3{X: s, Y: s, Z: s})}}})
		}
	}

	return m, collide, nil
}

func gcd(a, b int64) int64 {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
