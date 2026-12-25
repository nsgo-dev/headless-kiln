package tilemap

import (
	"fmt"
	"image"
	"math"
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

// nsgoSceneVersion is the scene schema version an orthogonal map is written in, the first with layered tile grids and grid offsets and the one NSGo Game's 2D scenes use, and nsgoOrientedSceneVersion the one of an isometric, staggered or hexagonal map, the first whose inline grids take an orientation.
const (
	nsgoSceneVersion         = 3
	nsgoOrientedSceneVersion = 4
)

// NSGoTileset writes the tileset as a version 2 NSGo Game YAML tileset (*.tileset.yaml) cutting its tiles from the sheet at image, the sheet's path from the project root, with what tileset.NSGoTileset gives it: collision polygons traced from sheet's alpha on a physics layer, ledges one-way with oneWay, a terrain ApplyAutotile places the tiles of as Build does, edge cells included (blob and wang-edge tilesets on any map but a staggered one), and the surface custom data. A top-down (square) tileset's tiles also get every island as navigation polygons; on a map with a walls layer, which places the same tiles on the solid cells, a game bakes them from the ground layer alone with navbake.TilemapLayersOptions{MapLayers: []string{"ground"}}.
func (m *Map) NSGoTileset(image string, sheet image.Image, oneWay bool) ([]byte, error) {
	ts := m.Tileset
	shapes, err := tileset.TraceShapes(sheet, ts.TileWidth, ts.TileHeight, ts.Columns, ts.TileCount)
	if err != nil {
		return nil, fmt.Errorf("tilemap: %w", err)
	}
	doc, err := tileset.NSGoTileset(tileset.NSGoSpec{
		Name: ts.Name, Layout: ts.Layout, Image: image,
		TileWidth: ts.TileWidth, TileHeight: ts.TileHeight, Columns: ts.Columns, Masks: ts.Masks,
		Shapes: shapes, TopDown: ts.Shape == Square, OneWay: oneWay,
	})
	if err != nil {
		return nil, fmt.Errorf("tilemap: %w", err)
	}
	// NSGo Game's autotiler matches the cells beside a cell in the grid's own rows and columns (ComputeMask4 and ComputeMask8, pkg/tilemap/autotile.go:59 and :82), which on a staggered map are not the diamonds across the tile's sides that kiln matches (https://github.com/nsgo-dev/nsgo-game/issues/5126). Its corner mode puts a corner inside the terrain when the four cells around it all hold terrain tiles (ComputeMaskCorner, pkg/tilemap/autotile.go:122), while a wang-corner map holds its terrain on the corners themselves and gives a tile every cell with any corner inside, so a solid run one plan cell thick, whose four cells around each corner all hold tiles, would be repainted as open terrain (https://github.com/nsgo-dev/nsgo-game/issues/5142). Either map's tileset carries no terrain rather than one that repaints the map wrong.
	if m.Grid.Orientation == Staggered || ts.Layout == tileset.WangCorner {
		doc.Terrains = nil
		tiles := doc.Tiles[:0]
		for _, t := range doc.Tiles {
			t.Terrain, t.Neighbors = "", nil
			if len(t.Physics) > 0 || t.Name != "" || t.Weight != nil || len(t.Animation) > 0 {
				tiles = append(tiles, t)
			}
		}
		doc.Tiles = tiles
	}
	return gametilemap.EncodeTileset(doc)
}

// sceneBounds is the span of the map's cells in pixels of its frame (Centre): the least and greatest x and the greatest y, the least y being 0 on every grid.
func (m *Map) sceneBounds() (minX, maxX, maxY float64) {
	w, h := m.cellSize()
	if m.Grid.Orientation == Orthogonal {
		return 0, float64(m.Width) * w, float64(m.Height) * h
	}
	minX, maxX = math.Inf(1), math.Inf(-1)
	for y := range m.Height {
		for x := range m.Width {
			c := m.Centre(x, y)
			minX, maxX, maxY = min(minX, c[0]-w/2), max(maxX, c[0]+w/2), max(maxY, c[1]+h/2)
		}
	}
	return minX, maxX, maxY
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

// NSGo writes the map as an NSGo Game 2D scene: a "map" layer holding a layered tile grid of the YAML tileset at tilesetFile (its path from the project root, as NSGoTileset writes it) in the map's orientation and, with the walls layer, an occluder2d of shape tilemap casting shadows from the walls tiles, a "collision" layer of static colliders, one per collision shape (a box on an orthogonal map, else the polygon CollisionPolygon gives), and, with the decor layer, a "decor" layer of empty objects grouped by marker kind, each light marker a warm light2d point light and, with ev, each chest, stairs and door marker a map_event of the pages ev.Pages gives it. With chunks, the grid streams its tile layers from the chunk files StreamChunks writes into chunks.Dir instead of holding their rows. Everything is laid out in the pixel frame of NSGo Game's tilemap.Tilemap for the orientation, which is the map's own frame (Centre), moved right on an isometric map by the grid's offsetX so the leftmost cell starts at x 0, as Tiled draws it.
func (m *Map) NSGo(name, tilesetFile string, chunks *sceneformat.TilemapChunksDoc, ev *Events) ([]byte, error) {
	ts := m.Tileset
	minX, maxX, maxY := m.sceneBounds()
	dx := max(0, -minX)
	grid := &sceneformat.TilemapDoc{
		TileWidth: ts.TileWidth, TileHeight: ts.FloorHeight, Width: m.Width, Height: m.Height,
		TilesetFile: tilesetFile, OffsetX: float32(dx), Chunks: chunks,
	}
	version := nsgoSceneVersion
	if g := m.Grid; g.Orientation != Orthogonal {
		version = nsgoOrientedSceneVersion
		grid.Orientation = string(g.Orientation)
		if g.Staggers() {
			grid.StaggerAxis, grid.StaggerIndex = g.StaggerAxis, g.StaggerIndex
		}
		grid.HexSideLength = float32(m.TiledHexSide())
	}
	if chunks != nil {
		// A streamed grid is unbounded: its layers name their chunk folders and hold no rows.
		grid.Width, grid.Height = 0, 0
	}
	for _, l := range m.Layers {
		tl := sceneformat.TileLayerDoc{Name: l.Name}
		if chunks == nil {
			tl.Rows = make([]string, m.Height)
			for y := range m.Height {
				tl.Rows[y] = m.NSGoRow(l, y)
			}
		}
		grid.TileLayers = append(grid.TileLayers, tl)
	}
	ml := sceneformat.LayerDoc{Name: "map", Space: sceneformat.SpaceWorld, Tilemap: grid}
	if slices.ContainsFunc(m.Layers, func(l TileLayer) bool { return l.Name == Walls }) {
		// The walls cast shadows from the tiles' shapes on the tileset's collision layer.
		ml.Objects = []sceneformat.ObjectDoc{{ID: "occluder", Components: map[string]any{
			sceneformat.Occluder2DComponentName: map[string]any{"version": sceneformat.Lights2DComponentVersion, "shape": "tilemap", "layer": "map", "tileLayers": []string{Walls}, "physicsLayer": tileset.NSGoPhysicsLayer},
		}}}
	}
	layers := []sceneformat.LayerDoc{ml}
	col := sceneformat.LayerDoc{Name: "collision", Space: sceneformat.SpaceWorld, Order: 1}
	for i, r := range m.Collision {
		o := sceneformat.ObjectDoc{ID: fmt.Sprintf("solid-%d", i)}
		collider := map[string]any{"version": 1}
		if m.Grid.Orientation == Orthogonal {
			x, y, w, h := m.rectPixels(r)
			o.X, o.Y = float32(x+dx+w/2), float32(y+h/2)
			collider["shape"], collider["width"], collider["height"] = "box", w, h
		} else {
			// The polygon sits about the middle of its bounding box, its points relative to it.
			pts := m.CollisionPolygon(r)
			lo, hi := pts[0], pts[0]
			for _, p := range pts {
				lo = [2]float64{min(lo[0], p[0]), min(lo[1], p[1])}
				hi = [2]float64{max(hi[0], p[0]), max(hi[1], p[1])}
			}
			cx, cy := (lo[0]+hi[0])/2, (lo[1]+hi[1])/2
			rel := make([][]float64, len(pts))
			for k, p := range pts {
				rel[k] = []float64{p[0] - cx, p[1] - cy}
			}
			o.X, o.Y = float32(cx+dx), float32(cy)
			collider["shape"], collider["points"] = "polygon", rel
		}
		o.Components = map[string]any{
			sceneformat.Body2DComponentName:     map[string]any{"version": 1, "kind": "static"},
			sceneformat.Collider2DComponentName: collider,
		}
		col.Objects = append(col.Objects, o)
	}
	layers = append(layers, col)
	if m.Decor {
		dec := sceneformat.LayerDoc{Name: Decor, Space: sceneformat.SpaceWorld, Order: 2}
		seen := map[string]int{}
		for _, mk := range m.Markers {
			o := sceneformat.ObjectDoc{
				ID: fmt.Sprintf("%s-%d", mk.Kind, seen[mk.Kind]), Groups: []string{mk.Kind},
				X: float32(mk.X + dx), Y: float32(mk.Y),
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
		Version: version, Name: name,
		VirtualWidth: float32(maxX - minX), VirtualHeight: float32(maxY),
		Layers: layers,
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("tilemap: scene: %w", err)
	}
	return data, nil
}
