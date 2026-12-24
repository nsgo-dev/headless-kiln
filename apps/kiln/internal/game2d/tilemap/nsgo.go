package tilemap

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// LightMarker is the marker kind of a plan's lights, the scene's light2d objects.
const LightMarker = "light"

// torchColor and torchReach, in tiles, are a light marker's warm point light.
const (
	torchColor = "#ffc878"
	torchReach = 4
)

// nsgoSceneVersion is the scene schema version the map is written in, the first with layered tile grids and the one NSGo Game's 2D scenes use.
const nsgoSceneVersion = 3

// NSGoTileset writes the tileset as a version 2 NSGo Game YAML tileset (*.tileset.yaml) cutting its tiles from the sheet at image, the sheet's path from the project root, with what tileset.NSGoTileset gives it: collision polygons traced from sheet's alpha on a physics layer and as the tiles' default shapes, ledges one-way with oneWay, a terrain ApplyAutotile places the tiles of as Build does, and the surface custom data. A top-down (square) tileset's tiles also get navigation polygons unless the map has a walls layer: NSGo Game's navbake.FromTilemapLayers reads every tile layer (pkg/pathfind/navbake/tilemap.go:57 in NSGo Game v0.7.0), and the walls layer places the same tiles on the solid cells.
func (m *Map) NSGoTileset(image string, sheet image.Image, oneWay bool) ([]byte, error) {
	ts := m.Tileset
	shapes, err := tileset.TraceShapes(sheet, ts.TileWidth, ts.TileHeight, ts.Columns, ts.TileCount)
	if err != nil {
		return nil, fmt.Errorf("tilemap: %w", err)
	}
	walls := slices.ContainsFunc(m.Layers, func(l TileLayer) bool { return l.Name == Walls })
	doc, err := tileset.NSGoTileset(tileset.NSGoSpec{
		Name: ts.Name, Layout: ts.Layout, Image: image,
		TileWidth: ts.TileWidth, TileHeight: ts.TileHeight, Columns: ts.Columns, Masks: ts.Masks,
		Shapes: shapes, TopDown: ts.Shape == Square && !walls, OneWay: oneWay,
	})
	if err != nil {
		return nil, fmt.Errorf("tilemap: %w", err)
	}
	return gametilemap.EncodeTileset(doc)
}

// NSGoRow writes row y of a tile layer as a scene's tile layer row: "." for an empty cell, else the local ID followed by the flips h, v and d.
func (m *Map) NSGoRow(l TileLayer, y int) string {
	cells := make([]string, m.Width)
	for x := range m.Width {
		cells[x] = l.Cells[y*m.Width+x].NSGoToken()
	}
	return strings.Join(cells, " ")
}

// NSGoToken is the cell as a scene's tile layer row writes it: "." when it is empty, else the local ID followed by the flips h, v and d.
func (c Cell) NSGoToken() string {
	if c.Empty() {
		return "."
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
	return s
}

// NSGo writes an orthogonal map as an NSGo Game 2D scene: a "map" layer holding a layered tile grid of the YAML tileset at tilesetFile (its path from the project root, as NSGoTileset writes it) and, with the walls layer, an occluder2d of shape tilemap casting shadows from the walls tiles, a "collision" layer of static box colliders, one per collision rectangle, and, with the decor layer, a "decor" layer of empty objects grouped by marker kind, each light marker a warm light2d point light and, with ev, each chest, stairs and door marker a map_event of the pages ev.Pages gives it. A scene's inline tile grid has no orientation, so other maps reach NSGo Game as Tiled maps, which its tilemap loader lays out in every orientation.
func (m *Map) NSGo(name, tilesetFile string, ev *Events) ([]byte, error) {
	return m.nsgoScene(name, tilesetFile, ev)
}

// NSGoChunked writes the scene NSGo does without its "map" layer, for a map whose tiles NSGo Game streams from the chunk files StreamChunks writes: the collision and decor layers still cover the whole map, since the chunk stream carries tiles only.
func (m *Map) NSGoChunked(name string, ev *Events) ([]byte, error) {
	return m.nsgoScene(name, "", ev)
}

// nsgoScene writes the scene, with the "map" layer of the tileset at tilesetFile unless it is empty and the map events of ev unless it is nil.
func (m *Map) nsgoScene(name, tilesetFile string, ev *Events) ([]byte, error) {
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
		ml := sceneformat.LayerDoc{Name: "map", Space: sceneformat.SpaceWorld, Tilemap: grid}
		if slices.ContainsFunc(m.Layers, func(l TileLayer) bool { return l.Name == Walls }) {
			// The walls cast shadows through the tiles' default collision shapes, which an occluder2d of shape tilemap reads. NSGo Game can now name the occluder physics layer that casts shadows (Occluder2D.PhysicsLayer, pkg/sceneformat/lights2d.go:667); moving to it is pending with the rest of the version 2 tileset migration (https://github.com/nsgo-dev/nsgo-game/issues/4177).
			ml.Objects = []sceneformat.ObjectDoc{{ID: "occluder", Components: map[string]any{
				sceneformat.Occluder2DComponentName: map[string]any{"version": sceneformat.Lights2DComponentVersion, "shape": "tilemap", "layer": "map", "tileLayers": []string{Walls}},
			}}}
		}
		layers = append(layers, ml)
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
			o := sceneformat.ObjectDoc{
				ID: fmt.Sprintf("%s-%d", mk.Kind, seen[mk.Kind]), Groups: []string{mk.Kind},
				X: float32(mk.X), Y: float32(mk.Y),
			}
			if mk.Kind == LightMarker {
				o.Components = map[string]any{sceneformat.Light2DComponentName: map[string]any{
					"version": sceneformat.Lights2DComponentVersion, "kind": "point", "color": torchColor, "radius": float64(torchReach * ts.TileWidth),
				}}
			}
			if ev != nil {
				c, err := ev.component(mk.Kind)
				if err != nil {
					return nil, err
				}
				if c != nil {
					o.Components = map[string]any{sceneformat.MapEventComponentName: c}
				}
			}
			dec.Objects = append(dec.Objects, o)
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
