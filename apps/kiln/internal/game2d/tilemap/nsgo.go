package tilemap

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// nsgoSceneVersion is the scene schema version the map is written in, the first with layered tile grids and the one NSGo Game's 2D scenes use.
const nsgoSceneVersion = 3

// NSGoTileset writes the tileset as an NSGo Game YAML tileset (*.tileset.yaml) cutting its tiles from the sheet at image, the sheet's path from the project root.
func (m *Map) NSGoTileset(image string) ([]byte, error) {
	ts := m.Tileset
	return gametilemap.EncodeTileset(&gametilemap.TilesetDoc{
		Version: gametilemap.TilesetFormatVersion, Name: ts.Name,
		TileWidth: ts.TileWidth, TileHeight: ts.TileHeight,
		Image: image, Columns: ts.Columns, TileCount: ts.TileCount,
	})
}

// NSGoRow writes row y of a tile layer as a scene's tile layer row: "." for an empty cell, else the local ID followed by the flips h, v and d.
func (m *Map) NSGoRow(l TileLayer, y int) string {
	cells := make([]string, m.Width)
	for x := range m.Width {
		c := l.Cells[y*m.Width+x]
		if c.Empty() {
			cells[x] = "."
			continue
		}
		s := strconv.Itoa(c.Tile)
		if c.FlipH {
			s += "h"
		}
		if c.FlipV {
			s += "v"
		}
		if c.FlipD {
			s += "d"
		}
		cells[x] = s
	}
	return strings.Join(cells, " ")
}

// NSGo writes an orthogonal map as an NSGo Game 2D scene: a "map" layer holding a layered tile grid of the YAML tileset at tilesetFile (its path from the project root, as NSGoTileset writes it), a "collision" layer of static box colliders, one per collision rectangle, and, with the decor layer, a "decor" layer of empty objects grouped by marker kind. A scene's inline tile grid has no orientation, so other maps reach NSGo Game as Tiled maps, which its tilemap loader lays out in every orientation.
func (m *Map) NSGo(name, tilesetFile string) ([]byte, error) {
	return m.nsgoScene(name, tilesetFile)
}

// NSGoChunked writes the scene NSGo does without its "map" layer, for a map whose tiles NSGo Game streams from the chunk files StreamChunks writes: the collision and decor layers still cover the whole map, since the chunk stream carries tiles only.
func (m *Map) NSGoChunked(name string) ([]byte, error) {
	return m.nsgoScene(name, "")
}

// nsgoScene writes the scene, with the "map" layer of the tileset at tilesetFile unless it is empty.
func (m *Map) nsgoScene(name, tilesetFile string) ([]byte, error) {
	if m.Grid.Orientation != Orthogonal {
		return nil, fmt.Errorf("tilemap: an NSGo Game scene's inline tile grid is orthogonal, so a %s map cannot be one; write it as a Tiled map, which NSGo Game's tilemap loader reads", m.Grid.Orientation)
	}
	ts := m.Tileset
	var layers []sceneformat.LayerDoc
	if tilesetFile != "" {
		grid := &sceneformat.TilemapDoc{
			TileWidth: ts.TileWidth, TileHeight: ts.TileHeight, Width: m.Width, Height: m.Height,
			TilesetFile: tilesetFile,
		}
		for _, l := range m.Layers {
			tl := sceneformat.TileLayerDoc{Name: l.Name, Rows: make([]string, m.Height)}
			for y := range m.Height {
				tl.Rows[y] = m.NSGoRow(l, y)
			}
			grid.TileLayers = append(grid.TileLayers, tl)
		}
		layers = append(layers, sceneformat.LayerDoc{Name: "map", Space: sceneformat.SpaceWorld, Tilemap: grid})
	}
	col := sceneformat.LayerDoc{Name: "collision", Space: sceneformat.SpaceWorld, Order: 1}
	for i, r := range m.Collision {
		x, y, w, h := m.rectPixels(r)
		col.Objects = append(col.Objects, sceneformat.ObjectDoc{
			ID: fmt.Sprintf("solid-%d", i), X: float32(x + w/2), Y: float32(y + h/2),
			Components: map[string]any{
				sceneformat.Body2DComponentName:     map[string]any{"version": 1, "kind": "static"},
				sceneformat.Collider2DComponentName: map[string]any{"version": 1, "shape": "box", "width": w, "height": h},
			},
		})
	}
	layers = append(layers, col)
	if m.Decor {
		dec := sceneformat.LayerDoc{Name: Decor, Space: sceneformat.SpaceWorld, Order: 2}
		seen := map[string]int{}
		for _, mk := range m.Markers {
			dec.Objects = append(dec.Objects, sceneformat.ObjectDoc{
				ID: fmt.Sprintf("%s-%d", mk.Kind, seen[mk.Kind]), Groups: []string{mk.Kind},
				X: float32(mk.X), Y: float32(mk.Y),
			})
			seen[mk.Kind]++
		}
		layers = append(layers, dec)
	}
	doc := &sceneformat.SceneDoc{
		Version: nsgoSceneVersion, Name: name,
		VirtualWidth: float32(m.Width * ts.TileWidth), VirtualHeight: float32(m.Height * ts.TileHeight),
		Layers: layers,
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("tilemap: scene: %w", err)
	}
	return data, nil
}
