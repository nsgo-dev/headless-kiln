// Package world generates the connected rooms of a metroidvania or Zelda-like world for kiln world, as lock-and-key and cyclic dungeon generators (Dormans' mission graphs, Unexplored) do: a progression graph from NSGo Game's procgen.GenerateGraph, its rooms laid out on a coarse grid of screen cells with a door on each passage's shared edge, every room's tiles planned by kiln tilemap's generators with openings that line up with its neighbours', a key in the room before each lock, and a solver that walks the world from the start with an inventory to prove it can be finished.
package world

import (
	"fmt"
	"image/color"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/random"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tilemap"
)

// Defaults and limits of Options.
const (
	DefaultRooms    = 12
	MaxRooms        = 64
	DefaultKeys     = 3
	DefaultLoops    = 1
	MaxLoops        = 8
	DefaultAttempts = 16
	MaxAttempts     = 1000
	DefaultCellW    = 20
	DefaultCellH    = 12
	MinCellW        = 8
	MinCellH        = 6
	MaxCell         = 64
	// DoorSpan is how many tiles wide a door opening is.
	DoorSpan = 3
	// DefaultTileSize is the size in pixels a tile stands for in the world's coordinates when no tileset sets it.
	DefaultTileSize = 16
)

// DefaultItems name the keys in the order their locks come, abilities and keys of the genre; MaxKeys is how many there are.
var DefaultItems = []string{"double-jump", "dash", "red-key", "wall-climb", "grapple", "blue-key", "swim", "bombs", "high-jump", "green-key", "lantern", "boss-key"}

// MaxKeys is the most lock and key pairs a world holds.
var MaxKeys = len(DefaultItems)

// Options configure Generate.
type Options struct {
	Seed uint64
	// Rooms is how many rooms the world has; GenerateGraph may need a few more for the keys when the branches do not offer a room in a key's zone.
	Rooms int
	// Keys is how many locked doors the critical path has, each with its key in an earlier zone; Items names them, DefaultItems when nil.
	Keys  int
	Items []string
	// Loops is how many extra passages close cycles within a zone, so a zone is not a tree.
	Loops int
	// Attempts is how many worlds are tried, each from the seed and its attempt number, before giving up.
	Attempts int
	// CellW and CellH are a screen cell's size in tiles; a room is one to two by two cells.
	CellW, CellH int
	// TileSize is a tile's size in pixels in the world's coordinates.
	TileSize int
}

// Validate checks o, naming the flag of kiln world each problem is about.
func (o Options) Validate() error {
	switch {
	case o.Rooms < 2 || o.Rooms > MaxRooms:
		return fmt.Errorf("rooms must be 2..%d, got %d", MaxRooms, o.Rooms)
	case o.Keys < 0 || o.Keys > MaxKeys:
		return fmt.Errorf("keys must be 0..%d, got %d", MaxKeys, o.Keys)
	case o.Keys > o.Rooms-2:
		return fmt.Errorf("keys must leave the start and the goal room free, so at most rooms-2 (%d), got %d", o.Rooms-2, o.Keys)
	case o.Items != nil && len(o.Items) != o.Keys:
		return fmt.Errorf("items names %d keys, and keys asks for %d", len(o.Items), o.Keys)
	case o.Loops < 0 || o.Loops > MaxLoops:
		return fmt.Errorf("loops must be 0..%d, got %d", MaxLoops, o.Loops)
	case o.Attempts < 1 || o.Attempts > MaxAttempts:
		return fmt.Errorf("attempts must be 1..%d, got %d", MaxAttempts, o.Attempts)
	case o.CellW < MinCellW || o.CellH < MinCellH || o.CellW > MaxCell || o.CellH > MaxCell:
		return fmt.Errorf("cell must be %dx%d..%dx%d tiles, got %dx%d", MinCellW, MinCellH, MaxCell, MaxCell, o.CellW, o.CellH)
	case o.TileSize < 1:
		return fmt.Errorf("tile size must be positive, got %d", o.TileSize)
	}
	for i, it := range o.Items {
		if it == "" || slices.Contains(o.Items[:i], it) {
			return fmt.Errorf("items must be distinct and not empty, got %q", o.Items)
		}
	}
	return nil
}

// Theme is the look of a zone: the plan generator that fills its rooms and the colours the preview draws them in.
type Theme struct {
	Name string
	// Gen is "cave" (kiln gen mesh cave cut at walking height, in style Cave) or "bsp" (kiln gen kit dungeon's rooms and corridors).
	Gen, Cave   string
	Floor, Wall color.RGBA
}

// Themes are the zones' themes in zone order, repeating past the last.
var Themes = []Theme{
	{Name: "caverns", Gen: "cave", Cave: "cavern", Floor: color.RGBA{0x8a, 0x74, 0x58, 0xff}, Wall: color.RGBA{0x34, 0x2a, 0x20, 0xff}},
	{Name: "ruins", Gen: "bsp", Floor: color.RGBA{0x95, 0x9a, 0x80, 0xff}, Wall: color.RGBA{0x3c, 0x40, 0x34, 0xff}},
	{Name: "mines", Gen: "cave", Cave: "mineshaft", Floor: color.RGBA{0x9c, 0x84, 0x6c, 0xff}, Wall: color.RGBA{0x3a, 0x2e, 0x26, 0xff}},
	{Name: "lava", Gen: "cave", Cave: "lava-tube", Floor: color.RGBA{0xa0, 0x52, 0x38, 0xff}, Wall: color.RGBA{0x30, 0x16, 0x10, 0xff}},
	{Name: "ice", Gen: "cave", Cave: "ice-grotto", Floor: color.RGBA{0xa8, 0xcc, 0xdc, 0xff}, Wall: color.RGBA{0x2c, 0x46, 0x56, 0xff}},
	{Name: "crypt", Gen: "bsp", Floor: color.RGBA{0x7c, 0x74, 0x8c, 0xff}, Wall: color.RGBA{0x26, 0x22, 0x2e, 0xff}},
}

// ThemeOf is zone's theme.
func ThemeOf(zone int) Theme { return Themes[zone%len(Themes)] }

// Room is one room of the world.
type Room struct {
	ID, Name string
	// Role is the graph node's: start, goal, critical, branch or key.
	Role string
	// Zone is how many keys the room needs, and Depth its fewest doors from the start.
	Zone, Depth int
	Theme       string
	// X, Y, W and H are the room's rectangle in screen cells.
	X, Y, W, H int
	// Plan is the room's tiles, W*CellW by H*CellH, with its markers.
	Plan *tilemap.Plan
}

// Door is an opening in the wall two rooms share: A is the room west of the wall (Vertical) or north of it, B the one past it. X, Y is the door's first tile in the world's tiles: on a vertical wall the column of B's first tiles and the top row of the opening, otherwise the left column of the opening and B's first row. Lock names the key that opens it, and Loop marks a passage that closes a cycle.
type Door struct {
	A, B     int
	Vertical bool
	X, Y     int
	Span     int
	Lock     string
	Loop     bool
}

// Key is a key's pickup, in room Room at tile X, Y of the room, and the lock it opens: door Door, which the player meets from room Approach.
type Key struct {
	Item           string
	Room           int
	X, Y           int
	Door, Approach int
}

// World is a generated world.
type World struct {
	Seed uint64
	// Attempt is the attempt the world came from.
	Attempt      int
	CellW, CellH int
	TileSize     int
	Rooms        []Room
	Doors        []Door
	// Keys lists one key per lock in progression order.
	Keys []Key
	// Start and Goal are rooms, StartAt and GoalAt tiles in them.
	Start, Goal     int
	StartAt, GoalAt [2]int
	CriticalPath    []int
}

// RoomTiles is room r's rectangle in the world's tiles.
func (w *World) RoomTiles(r int) (x, y, wd, ht int) {
	rm := &w.Rooms[r]
	return rm.X * w.CellW, rm.Y * w.CellH, rm.W * w.CellW, rm.H * w.CellH
}

// Size is the world's size in screen cells.
func (w *World) Size() (cols, rows int) {
	for _, r := range w.Rooms {
		cols, rows = max(cols, r.X+r.W), max(rows, r.Y+r.H)
	}
	return cols, rows
}

// DoorCells are door d's tiles on side of room r (A's or B's), in r's tiles: the wall tiles the opening passes through.
func (w *World) DoorCells(d, r int) [][2]int {
	dr := &w.Doors[d]
	rx, ry, rw, rh := w.RoomTiles(r)
	cells := make([][2]int, dr.Span)
	for k := range dr.Span {
		x, y := dr.X, dr.Y
		switch {
		case dr.Vertical && r == dr.A:
			x, y = rw-1, dr.Y-ry+k
		case dr.Vertical:
			x, y = 0, dr.Y-ry+k
		case r == dr.A:
			x, y = dr.X-rx+k, rh-1
		default:
			x, y = dr.X-rx+k, 0
		}
		cells[k] = [2]int{x, y}
	}
	return cells
}

// Other is the room door d leads to from room r.
func (d *Door) Other(r int) int {
	if r == d.A {
		return d.B
	}
	return d.A
}

// Generate makes a world from o, trying attempt after attempt until one lays out and solves. It returns the world and the solver's walk through it; when no attempt succeeds the world is the last one that laid out (nil when none did) and the diagnostics say why.
func Generate(o Options) (*World, *Solution, []diag.Diagnostic, error) {
	if err := o.Validate(); err != nil {
		return nil, nil, nil, err
	}
	items := o.Items
	if items == nil {
		items = DefaultItems[:o.Keys]
	}
	var (
		last   *World
		lastDs []diag.Diagnostic
	)
	for a := range o.Attempts {
		s := random.New(o.Seed).Fork(fmt.Sprintf("attempt-%d", a))
		g, err := graph(s.Fork("graph"), o)
		if err != nil {
			return nil, nil, nil, err
		}
		rects, ok := layout(s.Fork("layout"), g)
		if !ok {
			continue
		}
		w, err := assemble(s.Fork("rooms"), o, items, g, rects)
		if err != nil {
			return nil, nil, nil, err
		}
		w.Attempt = a
		sol, ds := Solve(w)
		if !diag.HasErrors(ds) {
			return w, sol, ds, nil
		}
		last, lastDs = w, ds
	}
	if last == nil {
		return nil, nil, []diag.Diagnostic{{
			Severity: diag.Error, Code: diag.CodeWorldLayoutFailed, Stage: diag.StageBuild,
			Message: fmt.Sprintf("no layout of %d attempts placed every room beside the rooms it connects to without overlapping another", o.Attempts),
			Fix:     "raise -attempts, or lower -loops or -rooms",
		}}, nil
	}
	return last, nil, lastDs, nil
}

// graph is the progression graph: a critical path long enough for the locks and about half the rooms, and branches for the rest. GenerateGraph adds a room for a key when no branch offers one in its zone, so the branches shrink until the rooms fit, trying a few draws at each count for one that fits exactly.
func graph(s *random.Stream, o Options) (*procgen.LayoutGraph, error) {
	cp := min(o.Rooms, max(o.Keys+2, o.Rooms/2+1))
	var best *procgen.LayoutGraph
	for b := o.Rooms - cp; b >= 0; b-- {
		for v := range 8 {
			g, err := procgen.GenerateGraph(s.Fork(fmt.Sprintf("branches-%d-%d", b, v)), procgen.GraphConfig{CriticalPath: cp, Branches: b, BranchMaxDepth: 3, Loops: o.Loops, Locks: o.Keys, MaxDegree: 4})
			if err != nil {
				return nil, err
			}
			if len(g.Nodes) == o.Rooms {
				return g, nil
			}
			if best == nil || len(g.Nodes) <= o.Rooms && (len(best.Nodes) > o.Rooms || len(g.Nodes) > len(best.Nodes)) {
				best = g
			}
		}
		if len(best.Nodes) <= o.Rooms {
			return best, nil
		}
	}
	return best, nil
}

// assemble turns a laid-out graph into a world: doors on the shared walls, a theme and tiles for every room and the keys in their rooms.
func assemble(s *random.Stream, o Options, items []string, g *procgen.LayoutGraph, rects []rect) (*World, error) {
	w := &World{Seed: o.Seed, CellW: o.CellW, CellH: o.CellH, TileSize: o.TileSize, Start: g.Start, Goal: g.Goal, CriticalPath: slices.Clone(g.CriticalPath)}
	for i, n := range g.Nodes {
		r := rects[i]
		w.Rooms = append(w.Rooms, Room{
			ID: fmt.Sprintf("room%d", i), Role: string(n.Role), Zone: n.Tier, Depth: n.Depth, Theme: ThemeOf(n.Tier).Name,
			X: r.X, Y: r.Y, W: r.W, H: r.H,
		})
	}
	// Name each room by its theme, numbered within it in room order.
	count := map[string]int{}
	for i := range w.Rooms {
		r := &w.Rooms[i]
		count[r.Theme]++
		r.Name = fmt.Sprintf("%s %d", r.Theme, count[r.Theme])
	}
	lockItem := map[string]string{}
	for k, lk := range g.Locks {
		lockItem[lk.ID] = items[k]
	}
	ds := s.Fork("doors")
	edgeDoor := make([]int, len(g.Edges))
	for ei, e := range g.Edges {
		a, b := e.From, e.To
		vertical, lo, hi, ok := touching(rects[a], rects[b])
		if !ok {
			return nil, fmt.Errorf("world: rooms %d and %d of passage %d do not touch", a, b, ei)
		}
		if vertical && rects[b].X < rects[a].X || !vertical && rects[b].Y < rects[a].Y {
			a, b = b, a
		}
		c := lo + ds.Intn(hi-lo)
		d := Door{A: a, B: b, Vertical: vertical, Span: DoorSpan, Lock: lockItem[e.LockID], Loop: e.Loop}
		if vertical {
			d.X, d.Y = rects[b].X*o.CellW, c*o.CellH+(o.CellH-DoorSpan)/2
		} else {
			d.X, d.Y = c*o.CellW+(o.CellW-DoorSpan)/2, rects[b].Y*o.CellH
		}
		edgeDoor[ei] = len(w.Doors)
		w.Doors = append(w.Doors, d)
	}
	for k, lk := range g.Locks {
		d := edgeDoor[lk.EdgeIndex]
		e := g.Edges[lk.EdgeIndex]
		approach := e.From
		if g.Nodes[e.To].Tier < g.Nodes[e.From].Tier {
			approach = e.To
		}
		w.Keys = append(w.Keys, Key{Item: items[k], Room: lk.KeyNode, Door: d, Approach: approach})
	}
	// A room's entrance is its door toward the start, by depth, so its key lies far from where the player comes in.
	parentDoor := make([]int, len(w.Rooms))
	for i := range parentDoor {
		parentDoor[i] = -1
	}
	for di, d := range w.Doors {
		for _, r := range []int{d.A, d.B} {
			o := d.Other(r)
			if w.Rooms[o].Depth < w.Rooms[r].Depth && parentDoor[r] < 0 {
				parentDoor[r] = di
			}
		}
	}
	rs := s.Fork("tiles")
	for ri := range w.Rooms {
		if err := fillRoom(rs.Fork(w.Rooms[ri].ID), w, ri, parentDoor[ri]); err != nil {
			return nil, err
		}
	}
	return w, nil
}
