package mediabuses

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

// SendBus is the auxiliary send bus NSGo Game's sound zones drive when their sendBus is empty (sound.DefaultReverbSendBus), the one reverb bus of a level whose rooms share a room class.
const SendBus = sound.DefaultReverbSendBus

// RoomClass is a range of mid-band RT60 that one reverb bus serves, up to MaxRT60 seconds, 0 for no limit.
type RoomClass struct {
	Name    string  `json:"name"`
	MaxRT60 float64 `json:"maxRT60"`
}

// RoomClasses are the room classes in order, at the bounds kiln acoustics -engine wwise suggests its Small and Medium reverb aux busses at: booths and small rooms, ordinary rooms, and halls.
var RoomClasses = []RoomClass{
	{Name: "small", MaxRT60: 0.5},
	{Name: "medium", MaxRT60: 1.2},
	{Name: "large", MaxRT60: 0},
}

// ClassOf is the room class of a room whose mid-band RT60 is rt seconds.
func ClassOf(rt float64) string {
	for _, c := range RoomClasses {
		if c.MaxRT60 == 0 || rt <= c.MaxRT60 {
			return c.Name
		}
	}
	return RoomClasses[len(RoomClasses)-1].Name
}

// ReverbBus is one auxiliary reverb bus: its name, the room class it serves ("" for the bus -acoustics-room fits), the rooms whose sound zones send to it, and the fully wet reverb fitted to the largest of them.
type ReverbBus struct {
	Name  string     `json:"name"`
	Class string     `json:"class,omitempty"`
	Rooms []string   `json:"rooms"`
	Fit   *ReverbFit `json:"fit"`
}

// reverberant reports whether a room has the positive mid and high band RT60 a reverb is fitted to.
func reverberant(r *Room) bool { return r.RT60[1] > 0 && r.RT60[2] > 0 }

// PlanReverbs lays out the reverb buses of a level's rooms, as kiln audiopack -buses -acoustics writes them and kiln acoustics -engine nsgo sends its zones to: one bus named SendBus when every room with a reverberation time is in one room class, else one per class, reverb_small, reverb_medium and reverb_large, each fitted to its largest room by volume, at rate Hz. Rooms without a reverberation time get no bus.
func PlanReverbs(rooms []Room, rate int) ([]ReverbBus, error) {
	byClass := map[string][]*Room{}
	for i := range rooms {
		if r := &rooms[i]; reverberant(r) {
			c := ClassOf(r.RT60[1])
			byClass[c] = append(byClass[c], r)
		}
	}
	var out []ReverbBus
	for _, c := range RoomClasses {
		members := byClass[c.Name]
		if len(members) == 0 {
			continue
		}
		best := slices.MaxFunc(members, func(a, b *Room) int {
			if d := cmp.Compare(a.Volume, b.Volume); d != 0 {
				return d
			}
			return cmp.Compare(b.Name, a.Name)
		})
		fit, err := FitReverb(best.Name, best.RT60, rate)
		if err != nil {
			return nil, fmt.Errorf("room %q: %w", best.Name, err)
		}
		b := ReverbBus{Name: "reverb_" + c.Name, Class: c.Name, Fit: fit}
		for _, r := range members {
			b.Rooms = append(b.Rooms, r.Name)
		}
		out = append(out, b)
	}
	if len(out) == 1 {
		out[0].Name = SendBus
	}
	return out, nil
}

// ReverbBusOf is the bus of buses that room sends to, "" when none does.
func ReverbBusOf(buses []ReverbBus, room string) string {
	for _, b := range buses {
		if slices.Contains(b.Rooms, room) {
			return b.Name
		}
	}
	return ""
}
