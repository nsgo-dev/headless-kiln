package spawnwaves

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Default object names and types.
var (
	DefaultEntranceTypes = []string{"spawn", "spawner", "enemy_spawn", "entrance", "door", "gate"}
	DefaultGoalTypes     = []string{"goal", "base", "core"}
)

// Entrance sources.
const (
	SourceObject = "object"
	SourceBorder = "border"
)

// Goal sources.
const (
	GoalObject = "object"
	GoalFlag   = "flag"
	GoalCenter = "center"
)

// snapRadius is how many tiles an entrance or goal object standing on a blocked tile may move to the nearest walkable one.
const snapRadius = 3

// clearance is the share of a tile a path keeps between its body's middle and a blocked tile: it stays on a one-tile corridor's middle and turns its corners there.
const clearance = 0.45

// Entrance is where enemies come in: an object named or typed as an entrance, or the middle of a run of walkable tiles along the map's border.
type Entrance struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Tile   Tile   `json:"tile"`
	// Position is the tile's middle in world pixels, Y down.
	Position [2]float64 `json:"position"`
	// Path is the corner waypoints from the entrance to the goal, when the preset walks paths and the goal is reachable.
	Path       [][2]float64 `json:"path,omitempty"`
	PathLength float64      `json:"pathLength,omitempty"`
	Reachable  bool         `json:"reachable"`
}

// Goal is where enemies walk to.
type Goal struct {
	Name     string     `json:"name,omitempty"`
	Source   string     `json:"source"`
	Tile     Tile       `json:"tile"`
	Position [2]float64 `json:"position"`
}

// LayoutOptions choose the entrances and goal.
type LayoutOptions struct {
	// EntranceTypes and GoalTypes are the object names or types that are entrances and goals (nil for the defaults).
	EntranceTypes, GoalTypes []string
	// Goal is the goal tile, overriding a goal object.
	Goal *Tile
	// Paths lays a path from every entrance to the goal, falling back to the walkable tile nearest the map's middle when there is no goal.
	Paths bool
}

// Layout is a map's entrances and goal.
type Layout struct {
	Entrances []Entrance `json:"entrances"`
	Goal      *Goal      `json:"goal,omitempty"`
	// cells are the tiles of each entrance's path, for the preview.
	cells [][]pathfind.Cell
}

// Plan finds m's entrances and goal and, with opt.Paths, each entrance's path to the goal.
func Plan(m *Map, opt LayoutOptions) (*Layout, []diag.Diagnostic) {
	var ds []diag.Diagnostic
	entTypes, goalTypes := opt.EntranceTypes, opt.GoalTypes
	if entTypes == nil {
		entTypes = DefaultEntranceTypes
	}
	if goalTypes == nil {
		goalTypes = DefaultGoalTypes
	}
	lay := &Layout{}
	for _, o := range m.Objects {
		if lay.Goal == nil && matches(goalTypes, o.Name, o.Type) {
			t, ok := m.snap(m.TileOf(o.X, o.Y))
			if !ok {
				ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSpawnNoGoal, Stage: diag.StageInspect, Field: tileField(m.TileOf(o.X, o.Y)),
					Message: fmt.Sprintf("goal %q stands where no walkable tile lies within %d tiles", label(o), snapRadius), Fix: "move the goal onto the road, or pass -goal x,y"})
				continue
			}
			lay.Goal = &Goal{Name: o.Name, Source: GoalObject, Tile: t, Position: m.Center(t)}
		}
	}
	if opt.Goal != nil {
		t := *opt.Goal
		if !m.Walkable(t.X, t.Y) {
			ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSpawnNoGoal, Stage: diag.StageInspect, Field: tileField(t),
				Message: fmt.Sprintf("-goal %s is not a walkable tile of the %dx%d map", t, m.Width, m.Height), Fix: "pick a road tile"})
			lay.Goal = nil
		} else {
			lay.Goal = &Goal{Source: GoalFlag, Tile: t, Position: m.Center(t)}
		}
	}
	if lay.Goal == nil && opt.Paths && len(ds) == 0 {
		if t, ok := m.nearestWalkable(); ok {
			lay.Goal = &Goal{Source: GoalCenter, Tile: t, Position: m.Center(t)}
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeSpawnNoGoal, Stage: diag.StageInspect, Field: tileField(t),
				Message: fmt.Sprintf("no object is named or typed %s, so paths lead to %s, the walkable tile nearest the middle", strings.Join(goalTypes, ", "), t),
				Fix:     "add a goal object where enemies leave or attack, or pass -goal x,y"})
		}
	}

	names := map[string]int{}
	add := func(name, source string, t Tile) {
		if names[name]++; names[name] > 1 {
			name += "-" + strconv.Itoa(names[name])
		}
		lay.Entrances = append(lay.Entrances, Entrance{Name: name, Source: source, Tile: t, Position: m.Center(t)})
	}
	kinds := map[string]int{}
	for _, o := range m.Objects {
		if !matches(entTypes, o.Name, o.Type) || matches(goalTypes, o.Name, o.Type) {
			continue
		}
		t, ok := m.snap(m.TileOf(o.X, o.Y))
		if !ok {
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeSpawnEntranceBlocked, Stage: diag.StageInspect, Field: tileField(m.TileOf(o.X, o.Y)),
				Message: fmt.Sprintf("entrance %q stands where no walkable tile lies within %d tiles, so nothing spawns there", label(o), snapRadius), Fix: "move it onto a walkable tile"})
			continue
		}
		name := o.Name
		if name == "" {
			kind := strings.ToLower(o.Type)
			kinds[kind]++
			name = kind + "-" + strconv.Itoa(kinds[kind])
		}
		add(name, SourceObject, t)
	}
	if len(lay.Entrances) == 0 {
		for _, r := range m.borderRuns() {
			if lay.Goal != nil && slices.Contains(r.tiles, lay.Goal.Tile) {
				continue
			}
			add(r.name, SourceBorder, r.tiles[(len(r.tiles)-1)/2])
		}
	}
	if len(lay.Entrances) == 0 {
		return lay, ds
	}
	lay.cells = make([][]pathfind.Cell, len(lay.Entrances))
	if !opt.Paths || lay.Goal == nil {
		for i := range lay.Entrances {
			lay.Entrances[i].Reachable = true
		}
		return lay, ds
	}
	grid := pathfind.NewBoolGrid(m.Width, m.Height)
	for y := range m.Height {
		for x := range m.Width {
			grid.SetWalkable(x, y, m.Walk[y*m.Width+x])
		}
	}
	astar := pathfind.NewAStar()
	smooth := pathfind.GridPathOptions{CellWidth: float32(m.TileWidth), CellHeight: float32(m.TileHeight), Radius: float32(clearance * min(m.TileWidth, m.TileHeight))}
	goal := pathfind.Cell{Col: lay.Goal.Tile.X, Row: lay.Goal.Tile.Y}
	for i := range lay.Entrances {
		e := &lay.Entrances[i]
		cells, _, ok := astar.Find(grid, pathfind.Cell{Col: e.Tile.X, Row: e.Tile.Y}, goal)
		if !ok {
			ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSpawnUnreachableGoal, Stage: diag.StageInspect, Field: "points." + e.Name,
				Message: fmt.Sprintf("no walkable path leads from entrance %q at %s to the goal at %s", e.Name, e.Tile, lay.Goal.Tile),
				Fix:     "open the road between them, or move the entrance or goal"})
			continue
		}
		e.Reachable = true
		lay.cells[i] = cells
		for _, p := range pathfind.SmoothGridPath(grid, cells, smooth) {
			e.Path = append(e.Path, [2]float64{m.OriginX + float64(p.X), m.OriginY + float64(p.Y)})
		}
		for k := 1; k < len(e.Path); k++ {
			e.PathLength += math.Hypot(e.Path[k][0]-e.Path[k-1][0], e.Path[k][1]-e.Path[k-1][1])
		}
	}
	return lay, ds
}

// borderRun is a run of walkable tiles along one side of the map.
type borderRun struct {
	name  string
	tiles []Tile
}

// borderRuns are the runs of walkable tiles along the map's sides, named edge-n-1, edge-e-1, edge-s-1 and edge-w-1 onward from the top left: the top and bottom rows hold the corners, and the left and right columns the rows between.
func (m *Map) borderRuns() []borderRun {
	var runs []borderRun
	side := func(name string, tiles []Tile) {
		n := 0
		var cur []Tile
		flush := func() {
			if len(cur) > 0 {
				n++
				runs = append(runs, borderRun{name: "edge-" + name + "-" + strconv.Itoa(n), tiles: cur})
				cur = nil
			}
		}
		for _, t := range tiles {
			if m.Walkable(t.X, t.Y) {
				cur = append(cur, t)
			} else {
				flush()
			}
		}
		flush()
	}
	row := func(y int) []Tile {
		var ts []Tile
		for x := range m.Width {
			ts = append(ts, Tile{X: x, Y: y})
		}
		return ts
	}
	col := func(x int) []Tile {
		var ts []Tile
		for y := 1; y < m.Height-1; y++ {
			ts = append(ts, Tile{X: x, Y: y})
		}
		return ts
	}
	side("n", row(0))
	if m.Width > 1 {
		side("e", col(m.Width-1))
	}
	if m.Height > 1 {
		side("s", row(m.Height-1))
	}
	side("w", col(0))
	return runs
}

// snap is t when it is walkable, else the first walkable tile within snapRadius rings around it, row by row.
func (m *Map) snap(t Tile) (Tile, bool) {
	for d := 0; d <= snapRadius; d++ {
		for y := t.Y - d; y <= t.Y+d; y++ {
			for x := t.X - d; x <= t.X+d; x++ {
				if max(abs(x-t.X), abs(y-t.Y)) == d && m.Walkable(x, y) {
					return Tile{X: x, Y: y}, true
				}
			}
		}
	}
	return Tile{}, false
}

// nearestWalkable is the walkable tile whose middle lies nearest the map's middle, the first row by row on a tie.
func (m *Map) nearestWalkable() (Tile, bool) {
	best, bestD := Tile{}, math.Inf(1)
	cx, cy := float64(m.Width)/2, float64(m.Height)/2
	for y := range m.Height {
		for x := range m.Width {
			if !m.Walk[y*m.Width+x] {
				continue
			}
			if d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy); d < bestD-1e-9 {
				best, bestD = Tile{X: x, Y: y}, d
			}
		}
	}
	return best, !math.IsInf(bestD, 1)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// matches reports whether name or typ is one of sel, ignoring case.
func matches(sel []string, name, typ string) bool {
	for _, n := range []string{name, typ} {
		if n != "" && slices.ContainsFunc(sel, func(s string) bool { return strings.EqualFold(s, n) }) {
			return true
		}
	}
	return false
}

func label(o Object) string {
	if o.Name != "" {
		return o.Name
	}
	return o.Type
}

func tileField(t Tile) string { return "tiles[" + t.String() + "]" }
