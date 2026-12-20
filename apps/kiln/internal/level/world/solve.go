package world

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Solution is the solver's walk through a world.
type Solution struct {
	// Order lists the keys in the order the walk picks them up.
	Order []string `json:"order"`
	// Reached counts the rooms the walk enters.
	Reached int `json:"reached"`
}

// area is one connected stretch of a room's open tiles.
type area struct{ room, label int }

// Solve walks w from the start with an inventory, as a player would: it enters every area of open tiles it can reach through open doors and doors whose key it holds, picks up the keys there, and goes on until it picks up nothing new. It reports a door whose opening is walled up on either side (world-door-blocked), a room that falls apart into areas its doors, key or markers do not share (world-door-blocked), a key the walk never reaches, as one behind its own lock (world-key-unreachable), and a room it never enters (world-room-unreachable), each naming the room as Object and Field rooms[i] of the rooms file.
func Solve(w *World) (*Solution, []diag.Diagnostic) {
	var ds []diag.Diagnostic
	report := func(code string, room int, msg, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageBuild, Field: fmt.Sprintf("rooms[%d]", room), Object: w.Rooms[room].ID, Message: msg, Fix: fix})
	}
	labels := make([][]int, len(w.Rooms))
	for ri := range w.Rooms {
		labels[ri] = components(w, ri)
	}
	at := func(room int, c [2]int) int {
		p := w.Rooms[room].Plan
		if c[0] < 0 || c[1] < 0 || c[0] >= p.Width || c[1] >= p.Height {
			return -1
		}
		return labels[room][c[1]*p.Width+c[0]]
	}

	// Each door joins the areas its opening's first open tile pair falls in.
	type link struct {
		a, b area
		lock string
	}
	links := make([]*link, len(w.Doors))
	for di, d := range w.Doors {
		ca, cb := w.DoorCells(di, d.A), w.DoorCells(di, d.B)
		for k := range ca {
			la, lb := at(d.A, ca[k]), at(d.B, cb[k])
			if la >= 0 && lb >= 0 {
				links[di] = &link{area{d.A, la}, area{d.B, lb}, d.Lock}
				break
			}
		}
		if links[di] == nil {
			wx, wy := d.X, d.Y
			report(diag.CodeWorldDoorBlocked, d.A, fmt.Sprintf("the door from %s to %s at world tile %d,%d is walled up: no tile of its opening is open on both sides", w.Rooms[d.A].ID, w.Rooms[d.B].ID, wx, wy), "open the opening's wall tiles in both rooms")
		}
	}

	// A room's doors, key and markers must share one area, or part of the room is cut off from the rest.
	for ri := range w.Rooms {
		type anchor struct {
			what  string
			tile  [2]int
			label int
		}
		var as []anchor
		for di, l := range links {
			if l == nil {
				continue
			}
			d := &w.Doors[di]
			if l.a.room == ri {
				as = append(as, anchor{"the door to " + w.Rooms[d.B].ID, w.DoorCells(di, ri)[0], l.a.label})
			}
			if l.b.room == ri {
				as = append(as, anchor{"the door to " + w.Rooms[d.A].ID, w.DoorCells(di, ri)[0], l.b.label})
			}
		}
		for _, k := range w.Keys {
			if k.Room == ri {
				as = append(as, anchor{"the " + k.Item + " key", [2]int{k.X, k.Y}, at(ri, [2]int{k.X, k.Y})})
			}
		}
		if ri == w.Start {
			as = append(as, anchor{"the start", w.StartAt, at(ri, w.StartAt)})
		}
		if ri == w.Goal {
			as = append(as, anchor{"the goal", w.GoalAt, at(ri, w.GoalAt)})
		}
		for _, a := range as[min(1, len(as)):] {
			if a.label != as[0].label {
				report(diag.CodeWorldDoorBlocked, ri, fmt.Sprintf("room %s is split: %s at tile %d,%d cannot walk to %s at tile %d,%d", w.Rooms[ri].ID, a.what, a.tile[0], a.tile[1], as[0].what, as[0].tile[0], as[0].tile[1]), "open a way between them, or move the door, key or marker")
				break
			}
		}
	}

	startArea := area{w.Start, at(w.Start, w.StartAt)}
	if startArea.label < 0 {
		report(diag.CodeWorldRoomUnreachable, w.Start, fmt.Sprintf("the start at tile %d,%d of room %s is inside a wall", w.StartAt[0], w.StartAt[1], w.Rooms[w.Start].ID), "put the start on an open tile")
		return &Solution{Order: []string{}}, ds
	}
	owned := map[string]bool{}
	sol := &Solution{Order: []string{}}
	var visited map[area]bool
	for {
		visited = map[area]bool{startArea: true}
		queue := []area{startArea}
		for len(queue) > 0 {
			u := queue[0]
			queue = queue[1:]
			for _, l := range links {
				if l == nil || l.lock != "" && !owned[l.lock] {
					continue
				}
				for _, pair := range [2][2]area{{l.a, l.b}, {l.b, l.a}} {
					if pair[0] == u && !visited[pair[1]] {
						visited[pair[1]] = true
						queue = append(queue, pair[1])
					}
				}
			}
		}
		gained := false
		for _, k := range w.Keys {
			if !owned[k.Item] && visited[area{k.Room, at(k.Room, [2]int{k.X, k.Y})}] {
				owned[k.Item] = true
				sol.Order = append(sol.Order, k.Item)
				gained = true
			}
		}
		if !gained {
			break
		}
	}

	// The locks the walk stopped at, for the messages.
	var frontier []string
	for _, l := range links {
		if l != nil && l.lock != "" && !owned[l.lock] && visited[l.a] != visited[l.b] && !slices.Contains(frontier, l.lock) {
			frontier = append(frontier, l.lock)
		}
	}
	slices.Sort(frontier)
	stop := "no door leads on from the rooms it reaches"
	if len(frontier) > 0 {
		stop = "it stops at doors locked by " + strings.Join(frontier, ", ")
	}
	for _, k := range w.Keys {
		if owned[k.Item] {
			continue
		}
		msg := fmt.Sprintf("the %s key in room %s is never reached before its lock: %s", k.Item, w.Rooms[k.Room].ID, stop)
		if slices.Contains(frontier, k.Item) {
			msg = fmt.Sprintf("the %s key in room %s is only reachable through its own lock", k.Item, w.Rooms[k.Room].ID)
		}
		report(diag.CodeWorldKeyUnreachable, k.Room, msg, "move the key to a room the walk reaches without that lock")
	}
	reached := make([]bool, len(w.Rooms))
	for a := range visited {
		reached[a.room] = true
	}
	for ri, ok := range reached {
		if ok {
			sol.Reached++
			continue
		}
		report(diag.CodeWorldRoomUnreachable, ri, fmt.Sprintf("room %s is never entered: %s", w.Rooms[ri].ID, stop), "connect the room through a door the walk can open")
	}
	diag.Sort(ds)
	return sol, ds
}

// components labels the open tiles of room ri's plan by the connected area, side to side, they belong to, and solid tiles -1.
func components(w *World, ri int) []int {
	p := w.Rooms[ri].Plan
	lab := make([]int, len(p.Open))
	for i := range lab {
		lab[i] = -1
	}
	next := 0
	for i, o := range p.Open {
		if !o || lab[i] >= 0 {
			continue
		}
		d := distances(p, i%p.Width, i/p.Width)
		for j, v := range d {
			if v >= 0 {
				lab[j] = next
			}
		}
		next++
	}
	return lab
}
