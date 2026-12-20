package tilemap3d

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/kitgridmap"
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
}

// gridMapQuantum is the step, in metres, kit pieces' heights are compared at when they are laid on grid map storeys.
const gridMapQuantum = 1e-6

// kitGridMap places the kit pieces as one NSGo Game grid map named name in dir, with the mesh library it names, instead of an object each, or returns no object when the map has none.
func (lv *level) kitGridMap(dir, name string) (*sceneformat.ObjectDoc, []OutFile, *GridMapReport, error) {
	m, err := lv.kitMap(name)
	if m == nil || err != nil {
		return nil, nil, nil, err
	}
	gmPath, libPath := dir+"/kit.gridmap.yaml", dir+"/kit.meshlib.glb"
	lib, err := kitgridmap.LibraryGLB(m.Items)
	if err != nil {
		return nil, nil, nil, err
	}
	// A grid map names its mesh library by path from the project root, the scene's directory.
	data, doc, err := m.Encode(libPath)
	if err != nil {
		return nil, nil, nil, err
	}
	obj := &sceneformat.ObjectDoc{ID: "kit_gridmap", GridMap: gmPath, Groups: []string{"kit"}}
	rep := &GridMapReport{GridMap: gmPath, MeshLibrary: libPath, Items: len(m.Items), Boxes: len(doc.Boxes), Cells: len(doc.Cells), CellSize: m.CellSize, Origin: m.Origin}
	return obj, []OutFile{{Path: libPath, Data: lib}, {Path: gmPath, Data: data}}, rep, nil
}

// kitMap is the grid map of the kit pieces, nil when there are none. A cell is tileSize along X and Z, and the storey height the largest step every piece's base is a whole number of from the lowest, so each piece stands where kitObjects stands it. An item is a kit piece scaled to tileSize as kitObjects scales it, and mirrored along its own X for a cell whose flips mirror it, since a grid map's 24 orientations are proper rotations; the kits are named by index when there is more than one.
func (lv *level) kitMap(name string) (*kitgridmap.Map, error) {
	if len(lv.kits) == 0 {
		return nil, nil
	}
	ts := lv.file.TileSize
	var paths []string
	for _, p := range lv.kits {
		if !slices.Contains(paths, p.kitPath) {
			paths = append(paths, p.kitPath)
		}
	}
	slices.Sort(paths)
	itemName := func(kitPath, piece string, mirror bool) string {
		n := piece
		if len(paths) > 1 {
			n = fmt.Sprintf("kit%d_%s", slices.Index(paths, kitPath), piece)
		}
		if mirror {
			n += "_mirror"
		}
		return n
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

	mirrored := map[string]bool{}
	for i, p := range lv.kits {
		sx := float32(1)
		if p.mirror {
			sx = -1
		}
		orient, mirror, err := kitgridmap.Split(kitgridmap.RotY(p.rot).Mul(math3d.Scale(math3d.Vec3{X: sx, Y: 1, Z: 1})))
		if err != nil {
			return nil, fmt.Errorf("kit piece %s at %d,%d: %w", p.piece, p.x, p.y, err)
		}
		if mirror {
			mirrored[itemName(p.kitPath, p.piece, false)] = true
		}
		y := 0
		if step > 0 {
			y = int((steps[i] - low) / step)
		}
		m.Cells = append(m.Cells, kitgridmap.Cell{At: [3]int{p.x, y, p.y}, Item: itemName(p.kitPath, p.piece, mirror), Orientation: orient})
	}
	for _, kp := range paths {
		k := lv.kits[slices.IndexFunc(lv.kits, func(p kitPiece) bool { return p.kitPath == kp })].kit
		// kitObjects scales a piece only when it is mirrored or its kit's grid is not tileSize.
		s := float32(ts / k.Manifest.Grid)
		for pi, pc := range k.Manifest.Pieces {
			for _, mirror := range []bool{false, true} {
				if mirror && !mirrored[itemName(kp, pc.Piece, false)] {
					continue
				}
				scale := float32(1)
				if mirror || math.Abs(float64(s)-1) > 1e-6 {
					scale = s
				}
				local := math3d.Scale(math3d.Vec3{X: scale, Y: scale, Z: scale})
				if mirror {
					local = local.Mul(kitgridmap.MirrorX)
				}
				m.Items = append(m.Items, kitgridmap.Item{Name: itemName(kp, pc.Piece, mirror), Parts: []kitgridmap.Part{{File: k.PieceFile(pi), Local: local}}})
			}
		}
	}

	return m, nil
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
