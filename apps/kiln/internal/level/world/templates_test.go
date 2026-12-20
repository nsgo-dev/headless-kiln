package world

import (
	"bytes"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// TestRoomTemplates writes worlds' rooms as NSGo Game room templates, reads them back with NSGo Game's parser, checks each socket covers its door's opening on the room's open tiles and matches the socket of the room past it, and lays out a new dungeon of them with NSGo Game's GenerateRooms from a fixed seed, every placed door joining two matching sockets.
func TestRoomTemplates(t *testing.T) {
	for seed := uint64(1); seed <= 6; seed++ {
		w, _ := generate(t, opts(seed))
		data, err := procgen.EncodeRoomTemplates(w.RoomTemplates())
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		rt, err := procgen.ParseRoomTemplates(data)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if again, _ := procgen.EncodeRoomTemplates(rt); !bytes.Equal(again, data) {
			t.Fatalf("seed %d: the templates did not survive a parse and encode", seed)
		}
		if len(rt.Rooms) != len(w.Rooms) {
			t.Fatalf("seed %d: %d templates for %d rooms", seed, len(rt.Rooms), len(w.Rooms))
		}
		for ri, r := range w.Rooms {
			tm := rt.ByID(r.ID)
			_, _, wd, ht := w.RoomTiles(ri)
			if tm == nil || !tm.HasTag(r.Role) || !tm.HasTag(r.Theme) {
				t.Fatalf("seed %d: room %s template %+v", seed, r.ID, tm)
			}
			if tw, th := tm.Size(); tw != wd || th != ht {
				t.Fatalf("seed %d: room %s template is %dx%d, the room %dx%d", seed, r.ID, tw, th, wd, ht)
			}
			n := 0
			for di, d := range w.Doors {
				if d.A != ri && d.B != ri {
					continue
				}
				s := tm.Doors[n]
				n++
				var want []procgen.Point
				for _, c := range w.DoorCells(di, ri) {
					want = append(want, procgen.Point{X: c[0], Y: c[1]})
					if tm.Tiles[c[1]][c[0]] != '.' {
						t.Fatalf("seed %d: room %s door %d opens on solid tile %v", seed, r.ID, di, c)
					}
				}
				if got := s.Cells(wd, ht); !slices.Equal(got, want) {
					t.Fatalf("seed %d: room %s door %d socket %+v covers %v, the door %v", seed, r.ID, di, s, got, want)
				}
				if other := w.DoorSocket(di, d.Other(ri)); !s.Matches(other) {
					t.Fatalf("seed %d: room %s door %d socket %+v does not match %+v past it", seed, r.ID, di, s, other)
				}
			}
			if n != len(tm.Doors) {
				t.Fatalf("seed %d: room %s has %d doors, its template %d sockets", seed, r.ID, n, len(tm.Doors))
			}
		}
		lvl, err := procgen.GenerateRooms(random.New(seed), procgen.RoomsConfig{Templates: rt, Graph: procgen.GraphConfig{CriticalPath: 4, Branches: 1}})
		if err != nil {
			t.Fatalf("seed %d: GenerateRooms: %v", seed, err)
		}
		if len(lvl.Rooms) < 4 || len(lvl.Doors) == 0 || !lvl.Grid.Connected(procgen.IsFloor) {
			t.Fatalf("seed %d: %d rooms, %d doors, connected %v", seed, len(lvl.Rooms), len(lvl.Doors), lvl.Grid.Connected(procgen.IsFloor))
		}
		for _, d := range lvl.Doors {
			if d.FromSide.Opposite() != d.ToSide || len(d.Cells) == 0 {
				t.Fatalf("seed %d: door %+v", seed, d)
			}
		}
	}
}
