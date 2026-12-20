package world

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/rooms"
	"github.com/nsgo-dev/nsgo-game/pkg/worldmap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tilemap"
)

// px is room r's rectangle in world pixels.
func (w *World) px(r int) (x, y, wd, ht float32) {
	tx, ty, tw, th := w.RoomTiles(r)
	s := float32(w.TileSize)
	return float32(tx) * s, float32(ty) * s, float32(tw) * s, float32(th) * s
}

// tilePoint is the middle of tile (x, y) of room r in world pixels.
func (w *World) tilePoint(r, x, y int) (float32, float32) {
	rx, ry, _, _ := w.px(r)
	s := float32(w.TileSize)
	return rx + (float32(x)+0.5)*s, ry + (float32(y)+0.5)*s
}

// RoomsMap is the world as an NSGo Game room map: one room per room, whose rectangle bounds the camera there, and a slide between rooms, as a metroidvania's screens pan.
func (w *World) RoomsMap() *rooms.Map {
	m := &rooms.Map{Version: rooms.FormatVersion, Transition: &rooms.Transition{Kind: rooms.KindSlide}}
	for ri, r := range w.Rooms {
		x, y, wd, ht := w.px(ri)
		m.Rooms = append(m.Rooms, rooms.Room{ID: r.ID, Name: r.Name, X: x, Y: y, Width: wd, Height: ht})
	}
	return m
}

// WorldMap is the world as an NSGo Game map definition for its minimap: every room with its doors as links, listed on the room before the other in room order, and markers for the start, the goal, each key and each lock.
func (w *World) WorldMap() *worldmap.Doc {
	doc := &worldmap.Doc{Version: worldmap.Version}
	for ri, r := range w.Rooms {
		x, y, wd, ht := w.px(ri)
		rd := worldmap.RoomDoc{ID: r.ID, Name: r.Name, X: x, Y: y, Width: wd, Height: ht}
		for _, d := range w.Doors {
			a, b := min(d.A, d.B), max(d.A, d.B)
			if a == ri && !slices.Contains(rd.Links, w.Rooms[b].ID) {
				rd.Links = append(rd.Links, w.Rooms[b].ID)
			}
		}
		doc.Rooms = append(doc.Rooms, rd)
	}
	add := func(id, kind string, room, x, y int, label string) {
		px, py := w.tilePoint(room, x, y)
		doc.Markers = append(doc.Markers, worldmap.Marker{ID: id, Kind: kind, Room: w.Rooms[room].ID, X: px, Y: py, Label: label})
	}
	add(MarkerStart, MarkerStart, w.Start, w.StartAt[0], w.StartAt[1], "")
	add(MarkerGoal, MarkerGoal, w.Goal, w.GoalAt[0], w.GoalAt[1], "")
	for _, k := range w.Keys {
		add("key-"+k.Item, MarkerKey, k.Room, k.X, k.Y, k.Item)
		d := &w.Doors[k.Door]
		mid := w.DoorCells(k.Door, k.Approach)[d.Span/2]
		add("lock-"+k.Item, MarkerLock, k.Approach, mid[0], mid[1], k.Item)
	}
	return doc
}

// TileMaps builds every room's tiles with ts as kiln tilemap does: ground on the open tiles, walls on the solid ones and the room's markers as decor. A room's tiles start at its corner, so a door's opening sits on the same world tiles in both rooms' maps.
func (w *World) TileMaps(ts *tilemap.Tileset) ([]*tilemap.Map, error) {
	maps := make([]*tilemap.Map, len(w.Rooms))
	for ri, r := range w.Rooms {
		m, err := tilemap.Build(ts, r.Plan, tilemap.Options{Layers: []string{tilemap.Ground, tilemap.Walls, tilemap.Decor}, Seed: int64(w.Seed>>1) + int64(ri)})
		if err != nil {
			return nil, fmt.Errorf("world: room %s: %w", r.ID, err)
		}
		maps[ri] = m
	}
	return maps, nil
}

// tiledWorld is a Tiled world file (https://doc.mapeditor.org/en/stable/manual/worlds/).
type tiledWorld struct {
	Maps                 []tiledWorldMap `json:"maps"`
	OnlyShowAdjacentMaps bool            `json:"onlyShowAdjacentMaps"`
	Type                 string          `json:"type"`
}

type tiledWorldMap struct {
	FileName string `json:"fileName"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// TiledWorld writes a Tiled .world file placing room r's map, files[r] by path from the world file, at the room's world position, as Tiled's world view and NSGo Game's tilemap.LoadTiledWorld read it.
func (w *World) TiledWorld(files []string) ([]byte, error) {
	if len(files) != len(w.Rooms) {
		return nil, fmt.Errorf("world: %d map files for %d rooms", len(files), len(w.Rooms))
	}
	doc := tiledWorld{Type: "world", Maps: []tiledWorldMap{}}
	for ri := range w.Rooms {
		x, y, wd, ht := w.px(ri)
		doc.Maps = append(doc.Maps, tiledWorldMap{FileName: files[ri], X: int(x), Y: int(y), Width: int(wd), Height: int(ht)})
	}
	out, err := json.MarshalIndent(doc, "", "    ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// LDtk writes the rooms' maps as the levels of one LDtk project in a Free world layout, each named by its room's ID at the room's world position, its sheet named by imageRef, the path from the project.
func (w *World) LDtk(maps []*tilemap.Map, imageRef string) ([]byte, error) {
	levels := make([]tilemap.LDtkLevel, len(maps))
	for ri, m := range maps {
		x, y, _, _ := w.px(ri)
		levels[ri] = tilemap.LDtkLevel{Name: w.Rooms[ri].ID, X: int(x), Y: int(y), Map: m}
	}
	return tilemap.LDtkWorld(imageRef, levels)
}

// Data is the world as kiln world -json reports it, in world pixels with y down.
type Data struct {
	Seed     uint64 `json:"seed"`
	Attempt  int    `json:"attempt"`
	Cell     [2]int `json:"cell"`
	TileSize int    `json:"tileSize"`
	// Width and Height are the world's size in pixels.
	Width        int        `json:"width"`
	Height       int        `json:"height"`
	Rooms        []RoomData `json:"rooms"`
	Doors        []DoorData `json:"doors"`
	Locks        []LockData `json:"locks"`
	Keys         []KeyData  `json:"keys"`
	CriticalPath []string   `json:"criticalPath"`
	// Order lists the keys in the order the solver's walk picks them up.
	Order []string `json:"order"`
}

// RoomData is a room of Data; Cells is its rectangle in screen cells (x, y, width, height).
type RoomData struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Role   string  `json:"role"`
	Theme  string  `json:"theme"`
	Zone   int     `json:"zone"`
	Depth  int     `json:"depth"`
	Cells  [4]int  `json:"cells"`
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	Width  float32 `json:"width"`
	Height float32 `json:"height"`
}

// DoorData is a door of Data at the middle of its opening on the shared wall.
type DoorData struct {
	Rooms [2]string `json:"rooms"`
	X     float32   `json:"x"`
	Y     float32   `json:"y"`
	Lock  string    `json:"lock,omitempty"`
	Loop  bool      `json:"loop,omitempty"`
}

// LockData is a locked door of Data: the door's index, the room the player meets it from and the room past it.
type LockData struct {
	Item string `json:"item"`
	Door int    `json:"door"`
	From string `json:"from"`
	To   string `json:"to"`
}

// KeyData is a key's pickup.
type KeyData struct {
	Item string  `json:"item"`
	Room string  `json:"room"`
	X    float32 `json:"x"`
	Y    float32 `json:"y"`
}

// Data reports w with the solver's walk sol.
func (w *World) Data(sol *Solution) Data {
	cols, rows := w.Size()
	d := Data{
		Seed: w.Seed, Attempt: w.Attempt, Cell: [2]int{w.CellW, w.CellH}, TileSize: w.TileSize,
		Width: cols * w.CellW * w.TileSize, Height: rows * w.CellH * w.TileSize,
		Rooms: []RoomData{}, Doors: []DoorData{}, Locks: []LockData{}, Keys: []KeyData{}, CriticalPath: []string{}, Order: []string{},
	}
	for ri, r := range w.Rooms {
		x, y, wd, ht := w.px(ri)
		d.Rooms = append(d.Rooms, RoomData{ID: r.ID, Name: r.Name, Role: r.Role, Theme: r.Theme, Zone: r.Zone, Depth: r.Depth, Cells: [4]int{r.X, r.Y, r.W, r.H}, X: x, Y: y, Width: wd, Height: ht})
	}
	for _, dr := range w.Doors {
		x, y := w.DoorMid(dr)
		d.Doors = append(d.Doors, DoorData{Rooms: [2]string{w.Rooms[dr.A].ID, w.Rooms[dr.B].ID}, X: x, Y: y, Lock: dr.Lock, Loop: dr.Loop})
	}
	for _, k := range w.Keys {
		dr := &w.Doors[k.Door]
		d.Locks = append(d.Locks, LockData{Item: k.Item, Door: k.Door, From: w.Rooms[k.Approach].ID, To: w.Rooms[dr.Other(k.Approach)].ID})
		x, y := w.tilePoint(k.Room, k.X, k.Y)
		d.Keys = append(d.Keys, KeyData{Item: k.Item, Room: w.Rooms[k.Room].ID, X: x, Y: y})
	}
	for _, n := range w.CriticalPath {
		d.CriticalPath = append(d.CriticalPath, w.Rooms[n].ID)
	}
	if sol != nil {
		d.Order = sol.Order
	}
	return d
}

// DoorMid is the middle of door d's opening on the wall, in world pixels.
func (w *World) DoorMid(d Door) (float32, float32) {
	s := float32(w.TileSize)
	half := float32(d.Span) / 2
	if d.Vertical {
		return float32(d.X) * s, (float32(d.Y) + half) * s
	}
	return (float32(d.X) + half) * s, float32(d.Y) * s
}
