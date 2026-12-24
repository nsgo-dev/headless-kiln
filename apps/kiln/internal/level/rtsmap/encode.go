package rtsmap

import (
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/fog"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"
	"github.com/nsgo-dev/nsgo-game/pkg/rts"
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

// ResourceKind is the rts.ResourceSite kind of every resource marker, which a game maps to its own resource types by the site's name.
const ResourceKind = "resource"

// Transitions counts how the walkable cells of a map meet across cliff levels.
type Transitions struct {
	// Ramps counts the cells marked rts.CellRamp: walkable cells next to a walkable cell one level away.
	Ramps int
	// Steep counts the pairs of neighbouring walkable cells more than one level apart, which rts.Map.Grid cannot cross.
	Steep int
}

// RTS returns m as an NSGo Game rts.Map named name, with world (x, z) as the map's (x, y):
//
//   - each cell's flags are rts.CellWalkable, CellBuildable, CellVisionBlocker and CellCliff from its Walkable, Buildable, VisionBlocker and Cliff, and its cliff level is its Level;
//   - a walkable cell next to a walkable cell one level away, which kiln found no cliff between, is rts.CellRamp, since rts.Map.Grid crosses levels only through ramps;
//   - start markers are start locations and resource markers resource sites of kind ResourceKind, each at its world position, or its cell's centre when it lies on the grid's far edge, and named after its marker, with a suffix _2, _3 and so on for a name used before.
//
// The ground height of level 0 and the height of a level, which rts.Map has no field for, are m.BaseHeight and m.LevelHeight.
func RTS(m *Map, name string) (*rts.Map, Transitions, error) {
	var tr Transitions
	if m == nil || m.Cols < 1 || m.Rows < 1 || len(m.Cells) != m.Cols*m.Rows {
		return nil, tr, fmt.Errorf("rtsmap: malformed map")
	}
	rm := rts.NewMap(m.Cols, m.Rows, float32(m.Cell))
	rm.Name = name
	rm.Origin = math2d.Vec2{X: float32(m.OriginX), Y: float32(m.OriginZ)}
	walk := func(c, r int) (int, bool) {
		if c < 0 || r < 0 || c >= m.Cols || r >= m.Rows || !m.At(c, r).Walkable {
			return 0, false
		}
		return m.At(c, r).Level, true
	}
	for r := range m.Rows {
		for c := range m.Cols {
			cell := m.At(c, r)
			var f rts.CellFlags
			if cell.Walkable {
				f |= rts.CellWalkable
			}
			if cell.Buildable {
				f |= rts.CellBuildable
			}
			if cell.VisionBlocker {
				f |= rts.CellVisionBlocker
			}
			if cell.Cliff {
				f |= rts.CellCliff
			}
			if l, ok := walk(c, r); ok {
				ramp := false
				for _, d := range [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
					n, ok := walk(c+d[0], r+d[1])
					if !ok {
						continue
					}
					diff := max(n-l, l-n)
					ramp = ramp || diff == 1
					// Each pair once: the neighbours after this cell in row order.
					if diff > 1 && (d[1] > 0 || (d[1] == 0 && d[0] > 0)) {
						tr.Steep++
					}
				}
				if ramp {
					f |= rts.CellRamp
					tr.Ramps++
				}
			}
			rm.SetCell(c, r, f, cell.Level)
		}
	}
	names := map[string]bool{}
	unique := func(kind, n string) string {
		out := n
		for i := 2; names[kind+"\x00"+out]; i++ {
			out = fmt.Sprintf("%s_%d", n, i)
		}
		names[kind+"\x00"+out] = true
		return out
	}
	for _, p := range m.Markers {
		pos := math2d.Vec2{X: float32(p.Pos[0]), Y: float32(p.Pos[2])}
		if _, in := rm.CellAt(pos); !in {
			pos = rm.CellCenter(pathfind.Cell{Col: p.Col, Row: p.Row})
		}
		switch p.Kind {
		case KindStart:
			rm.StartLocations = append(rm.StartLocations, rts.StartLocation{Name: unique(p.Kind, p.Name), X: pos.X, Y: pos.Y})
		case KindResource:
			rm.Resources = append(rm.Resources, rts.ResourceSite{Name: unique(p.Kind, p.Name), Kind: ResourceKind, X: pos.X, Y: pos.Y})
		}
	}
	if err := rm.Validate(); err != nil {
		return nil, tr, fmt.Errorf("rtsmap: %w", err)
	}
	return rm, tr, nil
}

// Files is m encoded: the rts.Map document (YAML), its fog snapshot (JSON) and, when asked for, the Tiled map (.tmj).
type Files struct {
	Map   []byte
	Fog   []byte
	Tiled []byte
	// Transitions are the RTS map's ramps and the steps it cannot cross.
	Transitions Transitions
}

// Encode encodes m named name through NSGo Game's rts.Map.Encode, its Map.Fog and fog.Fog.MarshalJSON, and with tiled its tilemap.EncodeTiled.
func Encode(m *Map, name string, tiled bool) (Files, error) {
	rm, tr, err := RTS(m, name)
	if err != nil {
		return Files{}, err
	}
	data, err := rm.Encode()
	if err != nil {
		return Files{}, err
	}
	f, err := json.Marshal(rm.Fog())
	if err != nil {
		return Files{}, err
	}
	files := Files{Map: data, Fog: append(f, '\n'), Transitions: tr}
	if tiled {
		tm, err := Tilemap(m)
		if err != nil {
			return Files{}, err
		}
		if files.Tiled, err = tilemap.EncodeTiled(tm); err != nil {
			return Files{}, err
		}
	}
	return files, nil
}

// Load reads the Tiled map Encode writes when asked, with its Origin restored from its properties, as a game loads it.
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
