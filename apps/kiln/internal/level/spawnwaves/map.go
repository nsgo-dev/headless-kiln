// Package spawnwaves is kiln spawnwaves' engine: it reads a top-down 2D level from a Tiled map or an LDtk project, finds the entrances enemies come in by and the goal they walk to, lays shortest corridor paths between them with NSGo Game's grid A*, writes a starter schedule of waves and endless curves as an NSGo Game spawn document (pkg/spawn), and steps it with NSGo Game's spawn.Director to report what a run spawns.
package spawnwaves

import (
	"fmt"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/jumpcheck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d"
)

// Tile is a tile position, columns from the left and rows from the top.
type Tile = jumpcheck.Tile

// Object is an object of the map, such as an entrance, a door or the goal.
type Object = jumpcheck.Object

// Map is a top-down level as enemies walk it: Width by Height tiles of TileWidth by TileHeight pixels, row by row from the top, with Y increasing downward as NSGo Game's tilemap draws it, and OriginX, OriginY the world position of its top-left corner.
type Map struct {
	// File is the file the map was read from, empty for one built in code.
	File                  string
	Width, Height         int
	TileWidth, TileHeight float64
	OriginX, OriginY      float64
	// Walk says which tiles enemies may walk on, row by row.
	Walk []bool
	// Objects are the map's objects, in pixels from its top-left corner.
	Objects []Object
}

// NewMap returns a map of w by h tiles of tw by th pixels with every tile walkable.
func NewMap(w, h int, tw, th float64) *Map {
	m := &Map{Width: w, Height: h, TileWidth: tw, TileHeight: th, Walk: make([]bool, w*h)}
	for i := range m.Walk {
		m.Walk[i] = true
	}
	return m
}

// Walkable reports whether tile (x, y) lies inside the map and enemies may walk on it.
func (m *Map) Walkable(x, y int) bool {
	return x >= 0 && y >= 0 && x < m.Width && y < m.Height && m.Walk[y*m.Width+x]
}

// Center is the world position of tile t's middle, as NSGo Game's Tilemap.TileToWorld gives it for an orthogonal map.
func (m *Map) Center(t Tile) [2]float64 {
	return [2]float64{m.OriginX + (float64(t.X)+0.5)*m.TileWidth, m.OriginY + (float64(t.Y)+0.5)*m.TileHeight}
}

// TileOf is the tile holding pixel (x, y), measured from the map's top-left corner, clamped to the map.
func (m *Map) TileOf(x, y float64) Tile {
	tx, ty := int(x/m.TileWidth), int(y/m.TileHeight)
	if x < 0 {
		tx = 0
	}
	if y < 0 {
		ty = 0
	}
	return Tile{X: min(max(tx, 0), m.Width-1), Y: min(max(ty, 0), m.Height-1)}
}

// Selectors name what enemies may walk on and what blocks them, matched as kiln jumpcheck matches its selectors: a tile or IntGrid layer's name, an LDtk IntGrid value as layer=value, a tile's Tiled class or LDtk enum tag, a tile's boolean property that is true, or an object's name, type or layer. Matching ignores case. A nil list takes the default.
type Selectors struct {
	// Walkable names the tiles of a road or lane, such as a tower defence map's path layer. When some tile matches, only those tiles are walkable; when none matches the default, every tile that is not solid is.
	Walkable []string
	// Solid names the tiles that block enemies (default solid, with the solid flags NSGo Game's map loaders read).
	Solid []string
}

// DefaultWalkable names the road layers of tower defence maps.
var DefaultWalkable = []string{"path", "road", "lane", "walkable"}

// Load reads a Tiled map (.tmx, .tmj) or an LDtk project's level (.ldtk, level empty for the first), such as kiln tilemap and kiln world write, and sorts its tiles with sel. Only orthogonal maps load: an isometric or hexagonal map's tiles do not neighbour on a square grid.
func Load(file, level string, sel Selectors) (*Map, error) {
	src, err := tilemap3d.Load(file, level)
	if err != nil {
		return nil, err
	}
	if src.Map.Orientation != gametilemap.OrientationOrthogonal {
		return nil, fmt.Errorf("%s: an orthogonal map is needed; enemies walk a square grid", file)
	}
	walkSel := sel.Walkable
	if walkSel == nil {
		walkSel = DefaultWalkable
	}
	// jumpcheck sorts the tiles: its one-way selector stands in for the walkable one, and no tile is a hazard.
	lv, err := jumpcheck.Load(file, level, jumpcheck.Selectors{Solid: sel.Solid, OneWay: walkSel, Hazard: []string{}})
	if err != nil {
		return nil, err
	}
	road := lv.Count(jumpcheck.OneWay) > 0
	if sel.Walkable != nil && !road {
		return nil, fmt.Errorf("%s: no tile matches -walkable %v", file, sel.Walkable)
	}
	m := &Map{File: file, Width: lv.Width, Height: lv.Height, TileWidth: lv.TileWidth, TileHeight: lv.TileHeight,
		OriginX: float64(src.Map.Origin.X), OriginY: float64(src.Map.Origin.Y), Walk: make([]bool, len(lv.Cells)), Objects: lv.Objects}
	for i, c := range lv.Cells {
		if road {
			m.Walk[i] = c == jumpcheck.OneWay
		} else {
			m.Walk[i] = c != jumpcheck.Solid
		}
	}
	return m, nil
}
