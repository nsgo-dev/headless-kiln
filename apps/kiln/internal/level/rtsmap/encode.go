package rtsmap

import (
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/fog"
	"github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"
)

// Tile flags of the pathing layer, which tilemap.Tilemap.FlagsAt returns for a cell. Blocked cells are tilemap.TileSolid, so tile collision treats them as walls too.
const (
	FlagBlocked       tilemap.TileFlags = tilemap.TileSolid
	FlagBuildable     tilemap.TileFlags = 1 << 2
	FlagVisionBlocker tilemap.TileFlags = 1 << 3
	FlagCliff         tilemap.TileFlags = 1 << 4
	FlagObstacle      tilemap.TileFlags = 1 << 5
)

// Layer, tileset and property names of the map.
const (
	PathingLayer   = "pathing"
	LevelsLayer    = "levels"
	MarkersLayer   = "markers"
	PathingTileset = "rtsmap_pathing"
	LevelsTileset  = "rtsmap_levels"
)

// pathingTiles is the pathing tileset's size: one tile for every combination of the five flags, its local ID the combination's bits in the order of FlagBlocked, FlagBuildable, FlagVisionBlocker, FlagCliff and FlagObstacle.
const pathingTiles = 32

var pathingFlags = [5]tilemap.TileFlags{FlagBlocked, FlagBuildable, FlagVisionBlocker, FlagCliff, FlagObstacle}

var pathingNames = [5]string{"blocked", "buildable", "vision_blocker", "cliff", "obstacle"}

// Flags returns the pathing flags of c.
func (c Cell) Flags() tilemap.TileFlags {
	var f tilemap.TileFlags
	if !c.Walkable {
		f |= FlagBlocked
	}
	if c.Buildable {
		f |= FlagBuildable
	}
	if c.VisionBlocker {
		f |= FlagVisionBlocker
	}
	if c.Cliff {
		f |= FlagCliff
	}
	if c.Obstacle {
		f |= FlagObstacle
	}
	return f
}

func pathingID(f tilemap.TileFlags) uint32 {
	var id uint32
	for bit, flag := range pathingFlags {
		if f&flag != 0 {
			id |= 1 << bit
		}
	}
	return id
}

// Tilemap returns m as an orthogonal NSGo Game tile map one tile per cell, in world units with Origin at cell (0, 0)'s corner, so world (x, z) is the map's (x, y):
//
//   - the pathing layer's tile flags hold each cell's FlagBlocked, FlagBuildable, FlagVisionBlocker, FlagCliff and FlagObstacle, also as bool tile properties of those names;
//   - the levels layer's tile in a cell with ground has an int level property, its cliff level;
//   - the markers object layer has a point object per marker, its type the marker's kind, with col, row and height properties;
//   - the map's properties cell, origin_x, origin_z, base_height and level_height give back what Tiled leaves out.
func Tilemap(m *Map) (*tilemap.Tilemap, error) {
	if m == nil || m.Cols < 1 || m.Rows < 1 || len(m.Cells) != m.Cols*m.Rows {
		return nil, fmt.Errorf("rtsmap: malformed map")
	}
	size := float32(m.Cell)
	pathing := &tilemap.Tileset{Name: PathingTileset, FirstGID: 1, TileWidth: size, TileHeight: size, TileCount: pathingTiles, TileProperties: map[uint32]tilemap.Properties{}}
	for id := range uint32(pathingTiles) {
		props := tilemap.Properties{}
		for bit, name := range pathingNames {
			props[name] = tilemap.Property{Name: name, Type: "bool", Value: id&(1<<bit) != 0}
		}
		pathing.TileProperties[id] = props
	}
	maxLevel := m.MaxLevel()
	levels := &tilemap.Tileset{Name: LevelsTileset, FirstGID: 1 + pathingTiles, TileWidth: size, TileHeight: size, TileCount: maxLevel + 1, TileProperties: map[uint32]tilemap.Properties{}}
	for l := range maxLevel + 1 {
		levels.TileProperties[uint32(l)] = tilemap.Properties{"level": {Name: "level", Type: "int", Value: l}}
	}
	tm := tilemap.New(m.Cols, m.Rows, size, size, pathing, levels)
	tm.Origin = core.Point{X: core.Points(m.OriginX), Y: core.Points(m.OriginZ)}
	tm.Properties = tilemap.Properties{
		"cell":         {Name: "cell", Type: "float", Value: m.Cell},
		"origin_x":     {Name: "origin_x", Type: "float", Value: m.OriginX},
		"origin_z":     {Name: "origin_z", Type: "float", Value: m.OriginZ},
		"base_height":  {Name: "base_height", Type: "float", Value: m.BaseHeight},
		"level_height": {Name: "level_height", Type: "float", Value: m.LevelHeight},
	}
	for id := range uint32(pathingTiles) {
		var f tilemap.TileFlags
		for bit, flag := range pathingFlags {
			if id&(1<<bit) != 0 {
				f |= flag
			}
		}
		tm.SetFlags(pathing.FirstGID+id, f)
	}
	pathData := make([]uint32, len(m.Cells))
	levelData := make([]uint32, len(m.Cells))
	for i, c := range m.Cells {
		pathData[i] = pathing.FirstGID + pathingID(c.Flags())
		if c.Ground {
			levelData[i] = levels.FirstGID + uint32(c.Level)
		}
	}
	tm.Layers = []tilemap.TileLayer{
		tilemap.NewTileLayer(PathingLayer, m.Cols, m.Rows, pathData),
		tilemap.NewTileLayer(LevelsLayer, m.Cols, m.Rows, levelData),
	}
	objs := make([]tilemap.Object, len(m.Markers))
	for i, p := range m.Markers {
		objs[i] = tilemap.Object{
			ID:      i + 1,
			Name:    p.Name,
			Type:    p.Kind,
			Shape:   tilemap.ObjectPoint,
			X:       float32(p.Pos[0] - m.OriginX),
			Y:       float32(p.Pos[2] - m.OriginZ),
			Visible: true,
			Properties: tilemap.Properties{
				"col":    {Name: "col", Type: "int", Value: p.Col},
				"row":    {Name: "row", Type: "int", Value: p.Row},
				"height": {Name: "height", Type: "float", Value: p.Pos[1]},
			},
		}
	}
	tm.Objects = []tilemap.ObjectLayer{tilemap.NewObjectLayer(MarkersLayer, objs...)}
	return tm, nil
}

// Fog returns the fog of war of tm, whose opaque cells are its vision blockers.
func Fog(tm *tilemap.Tilemap) *fog.Fog { return fog.NewFromTilemap(tm, FlagVisionBlocker) }

// Files is m encoded: the Tiled map (.tmj) and its fog snapshot (JSON).
type Files struct {
	Map []byte
	Fog []byte
}

// Encode encodes m through NSGo Game's tilemap.EncodeTiled and fog.Fog.MarshalJSON.
func Encode(m *Map) (Files, error) {
	tm, err := Tilemap(m)
	if err != nil {
		return Files{}, err
	}
	data, err := tilemap.EncodeTiled(tm)
	if err != nil {
		return Files{}, err
	}
	f, err := json.Marshal(Fog(tm))
	if err != nil {
		return Files{}, err
	}
	return Files{Map: data, Fog: append(f, '\n')}, nil
}

// Load reads a map Encode wrote, with its Origin restored from its properties, as a game loads it.
func Load(data []byte) (*tilemap.Tilemap, error) {
	tm, err := tilemap.LoadTiled(data, tilemap.TilesetLoader{})
	if err != nil {
		return nil, err
	}
	x, okX := tm.Properties.Float("origin_x")
	z, okZ := tm.Properties.Float("origin_z")
	if !okX || !okZ {
		return nil, fmt.Errorf("rtsmap: the map has no origin_x and origin_z properties")
	}
	tm.Origin = core.Point{X: core.Points(x), Y: core.Points(z)}
	return tm, nil
}

// Grid is the walkable grid of a map Load read, a pathfind.Grid for NSGo Game's pkg/rts flow fields and crowds.
type Grid struct{ Map *tilemap.Tilemap }

// GridSize returns the map's columns and rows.
func (g Grid) GridSize() (cols, rows int) { return g.Map.Width, g.Map.Height }

// Walkable reports whether (col, row) is on the map and not FlagBlocked.
func (g Grid) Walkable(col, row int) bool {
	if col < 0 || row < 0 || col >= g.Map.Width || row >= g.Map.Height {
		return false
	}
	return g.Map.FlagsAt(col, row)&FlagBlocked == 0
}
