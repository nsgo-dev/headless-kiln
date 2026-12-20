package kitgridmap

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/wfc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// FromPlacements is a wfc level of kit k as a grid map named name. Its mesh library holds every tile of the kit when tiles is set, each with its parts offset and turned in the tile's frame, and every piece otherwise. A cell is the kit's grid by its wallHeight, and the origin sits half a cell back, so the centre where NSGo Game puts an item is the cell's origin where wfc.LevelScene stands its piece: x*grid, y*wallHeight, z*grid.
func FromPlacements(k *wfc.Kit, pls []wfc.Placement, tiles bool, name string) (*Map, error) {
	km := k.Manifest
	g, h := float32(km.Grid), float32(km.WallHeight)
	m := &Map{Name: name, Origin: [3]float32{-g / 2, -h / 2, -g / 2}, CellSize: [3]float32{g, h, g}}
	file := func(piece string) (string, error) {
		i := slices.IndexFunc(km.Pieces, func(p scenevertex.ModularKitPieceManifest) bool { return p.Piece == piece })
		if i < 0 {
			return "", fmt.Errorf("kitgridmap: the kit has no piece %q", piece)
		}
		return k.PieceFile(i), nil
	}
	if tiles {
		for _, t := range km.Tiles {
			it := Item{Name: t.Tile}
			for _, p := range t.Parts {
				f, err := file(p.Piece)
				if err != nil {
					return nil, err
				}
				it.Parts = append(it.Parts, Part{File: f, Local: Translate(p.Offset).Mul(RotY(p.Rot))})
			}
			m.Items = append(m.Items, it)
		}
	} else {
		for i, p := range km.Pieces {
			m.Items = append(m.Items, Item{Name: p.Piece, Parts: []Part{{File: k.PieceFile(i), Local: math3d.Mat4Identity()}}})
		}
	}
	for _, p := range pls {
		if p.Tile != tiles {
			return nil, fmt.Errorf("kitgridmap: %s at %v is not a %s", p.Piece, p.Cell, map[bool]string{true: "tile", false: "piece"}[tiles])
		}
		o, err := Orientation(p.Rot)
		if err != nil {
			return nil, err
		}
		m.Cells = append(m.Cells, Cell{At: p.Cell, Item: p.Piece, Orientation: o})
	}
	return m, nil
}

// Translate is the translation by v.
func Translate(v [3]float64) math3d.Mat4 {
	t := math3d.Mat4Identity()
	t[12], t[13], t[14] = float32(v[0]), float32(v[1]), float32(v[2])
	return t
}

// Scene is an NSGo Game scene named name whose one object, id, places the grid map at gridMap, a slash-separated path from the scene's directory.
func Scene(name, id, gridMap string) ([]byte, error) {
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    name,
		Layers:  []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{{ID: id, GridMap: gridMap}}}},
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("kitgridmap: scene: %w", err)
	}
	return data, nil
}
