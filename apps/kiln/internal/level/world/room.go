package world

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/random"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tilemap"
)

// Marker kinds a room's plan holds, which the tile maps write as decor objects.
const (
	MarkerStart = "start"
	MarkerGoal  = "goal"
	// MarkerDoor is a door's opening, named by the room it leads to.
	MarkerDoor = "door"
	// MarkerLock is a locked door's gate on the side the player meets it from, named by the key that opens it.
	MarkerLock = "lock"
	// MarkerKey is a key's pickup, named by the key.
	MarkerKey = "key"
)

// doorDepth is how many tiles into the room a door's opening is cut, its wall tile included.
const doorDepth = 3

// fillRoom plans room ri's tiles: its theme's generator fills the room, a solid wall rings it, each door cuts its opening through the wall and a corridor two tiles wide to the room's middle, and open tiles that corridors do not reach are filled, so every open tile can be walked to. The room's key goes on the open tile farthest from its entrance, the door toward the start, and the start and goal markers on its middle.
func fillRoom(s *random.Stream, w *World, ri, entrance int) error {
	r := &w.Rooms[ri]
	_, _, wd, ht := w.RoomTiles(ri)
	th := ThemeOf(r.Zone)
	seed := int64(s.Uint64() >> 1)
	var (
		p   *tilemap.Plan
		err error
	)
	if th.Gen == "bsp" && wd >= 9 && ht >= 9 {
		p, err = tilemap.DungeonPlan(wd, ht, max(2, min(64, wd*ht/60)), seed)
	} else {
		style := th.Cave
		if style == "" {
			style = "cavern"
		}
		p, err = tilemap.CavePlan(wd, ht, style, seed)
	}
	if err != nil {
		return fmt.Errorf("world: room %s: %w", r.ID, err)
	}
	if p.Width != wd || p.Height != ht {
		return fmt.Errorf("world: room %s: the %s plan is %dx%d, not %dx%d", r.ID, th.Gen, p.Width, p.Height, wd, ht)
	}
	p.Markers = nil
	set := func(x, y int, open bool) {
		if x >= 0 && y >= 0 && x < wd && y < ht {
			p.Open[y*wd+x] = open
		}
	}
	inner := func(x, y int) {
		if x >= 1 && y >= 1 && x < wd-1 && y < ht-1 {
			p.Open[y*wd+x] = true
		}
	}
	for x := range wd {
		set(x, 0, false)
		set(x, ht-1, false)
	}
	for y := range ht {
		set(0, y, false)
		set(wd-1, y, false)
	}

	cx, cy := wd/2, ht/2
	for _, d := range [][2]int{{0, 0}, {-1, 0}, {0, -1}, {-1, -1}} {
		inner(cx+d[0], cy+d[1])
	}
	// carve opens a corridor two tiles wide from (x0, y0) to the middle, along one axis and then the other.
	carve := func(x0, y0 int, xFirst bool) {
		x, y := x0, y0
		step := func(tx, ty int) {
			for x != tx || y != ty {
				inner(x, y)
				inner(x+1, y)
				inner(x, y+1)
				inner(x+1, y+1)
				x += sign(tx - x)
				y += sign(ty - y)
			}
		}
		if xFirst {
			step(cx-1, y)
			step(cx-1, cy-1)
		} else {
			step(x, cy-1)
			step(cx-1, cy-1)
		}
	}
	type opening struct {
		door int
		x, y int // the middle tile of the opening's innermost row or column
	}
	var openings []opening
	for di := range w.Doors {
		d := &w.Doors[di]
		if d.A != ri && d.B != ri {
			continue
		}
		cells := w.DoorCells(di, ri)
		in := inward(cells[0], wd, ht)
		for _, c := range cells {
			for k := range doorDepth {
				set(c[0]+k*in[0], c[1]+k*in[1], true)
			}
		}
		mid := cells[len(cells)/2]
		o := opening{door: di, x: mid[0] + (doorDepth-1)*in[0], y: mid[1] + (doorDepth-1)*in[1]}
		openings = append(openings, o)
		carve(o.x, o.y, s.Intn(2) == 0)
	}

	// Fill the open tiles the middle does not reach.
	dist := distances(p, cx, cy)
	for i := range p.Open {
		if dist[i] < 0 {
			p.Open[i] = false
		}
	}

	from := [2]int{cx, cy}
	for _, o := range openings {
		if o.door == entrance {
			from = [2]int{o.x, o.y}
		}
	}
	for ki := range w.Keys {
		k := &w.Keys[ki]
		if k.Room != ri {
			continue
		}
		dk := distances(p, from[0], from[1])
		best := -1
		for i, dv := range dk {
			x, y := i%wd, i/wd
			if dv < 0 || x == 0 || y == 0 || x == wd-1 || y == ht-1 || isMarked(p, x, y) {
				continue
			}
			if best < 0 || dv > dk[best] {
				best = i
			}
		}
		if best < 0 {
			best = cy*wd + cx
		}
		k.X, k.Y = best%wd, best/wd
		p.Markers = append(p.Markers, tilemap.PlanMarker{Kind: MarkerKey, Name: k.Item, X: k.X, Y: k.Y})
	}
	if ri == w.Start {
		w.StartAt = [2]int{cx, cy}
		p.Markers = append(p.Markers, tilemap.PlanMarker{Kind: MarkerStart, X: cx, Y: cy})
	}
	if ri == w.Goal {
		w.GoalAt = [2]int{cx, cy}
		p.Markers = append(p.Markers, tilemap.PlanMarker{Kind: MarkerGoal, X: cx, Y: cy})
	}
	for _, o := range openings {
		d := &w.Doors[o.door]
		mid := w.DoorCells(o.door, ri)[d.Span/2]
		p.Markers = append(p.Markers, tilemap.PlanMarker{Kind: MarkerDoor, Name: w.Rooms[d.Other(ri)].ID, X: mid[0], Y: mid[1]})
		for _, k := range w.Keys {
			if k.Door == o.door && k.Approach == ri {
				p.Markers = append(p.Markers, tilemap.PlanMarker{Kind: MarkerLock, Name: k.Item, X: mid[0], Y: mid[1]})
			}
		}
	}
	r.Plan = p
	return nil
}

func isMarked(p *tilemap.Plan, x, y int) bool {
	for _, m := range p.Markers {
		if m.X == x && m.Y == y {
			return true
		}
	}
	return false
}

// inward is the step into a room of width wd and height ht from wall tile c.
func inward(c [2]int, wd, ht int) [2]int {
	switch {
	case c[0] == 0:
		return [2]int{1, 0}
	case c[0] == wd-1:
		return [2]int{-1, 0}
	case c[1] == 0:
		return [2]int{0, 1}
	}
	return [2]int{0, -1}
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// distances are the steps from tile (x, y) to every open tile of p through open tiles side to side, -1 for tiles it does not reach, or for all when (x, y) is solid.
func distances(p *tilemap.Plan, x, y int) []int {
	d := make([]int, len(p.Open))
	for i := range d {
		d[i] = -1
	}
	start := y*p.Width + x
	if !p.Open[start] {
		return d
	}
	d[start] = 0
	q := []int{start}
	for len(q) > 0 {
		i := q[0]
		q = q[1:]
		cx, cy := i%p.Width, i/p.Width
		for _, n := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := cx+n[0], cy+n[1]
			if nx < 0 || ny < 0 || nx >= p.Width || ny >= p.Height {
				continue
			}
			j := ny*p.Width + nx
			if p.Open[j] && d[j] < 0 {
				d[j] = d[i] + 1
				q = append(q, j)
			}
		}
	}
	return d
}
