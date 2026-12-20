package world

import (
	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
)

// RoomTemplates is the world's rooms as NSGo Game room templates, from which its procgen.GenerateRooms and procgen.PlaceRooms lay out new dungeons in a game: one template per room, in room order, with the room's ID, its tiles inline ('#' solid, '.' open), its role and its zone's theme as tags, and a door socket of DoorSpan tiles where each of its doors opens. procgen.GenerateRooms picks the start, goal and key rooms by those role tags. A room keeps its turn, since its tiles are laid out for a side-view world, and its sockets match any of the opposite side and the same span.
func (w *World) RoomTemplates() *procgen.RoomTemplates {
	rt := &procgen.RoomTemplates{Version: procgen.RoomTemplatesVersion}
	for ri := range w.Rooms {
		r := &w.Rooms[ri]
		t := procgen.RoomTemplate{ID: r.ID, Tags: []string{r.Role, r.Theme}}
		p := r.Plan
		for y := range p.Height {
			row := make([]byte, p.Width)
			for x := range p.Width {
				row[x] = '#'
				if p.Open[y*p.Width+x] {
					row[x] = '.'
				}
			}
			t.Tiles = append(t.Tiles, string(row))
		}
		for di := range w.Doors {
			if d := &w.Doors[di]; d.A == ri || d.B == ri {
				t.Doors = append(t.Doors, w.DoorSocket(di, ri))
			}
		}
		rt.Rooms = append(rt.Rooms, t)
	}
	return rt
}

// DoorSocket is door d as a socket on room r's side of it: east or south on room A, west or north on room B, at the opening's first tile along that side.
func (w *World) DoorSocket(d, r int) procgen.DoorSocket {
	dr := &w.Doors[d]
	c := w.DoorCells(d, r)[0]
	s := procgen.DoorSocket{Width: dr.Span}
	switch {
	case dr.Vertical && r == dr.A:
		s.Side, s.Offset = procgen.SideEast, c[1]
	case dr.Vertical:
		s.Side, s.Offset = procgen.SideWest, c[1]
	case r == dr.A:
		s.Side, s.Offset = procgen.SideSouth, c[0]
	default:
		s.Side, s.Offset = procgen.SideNorth, c[0]
	}
	return s
}
