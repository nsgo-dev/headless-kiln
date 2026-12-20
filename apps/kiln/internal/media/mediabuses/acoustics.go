package mediabuses

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Acoustics is what -buses reads of a kiln acoustics <level>.acoustics.json: whether the level is enclosed, and each room's name, volume and RT60.
type Acoustics struct {
	File     string
	Enclosed bool
	Rooms    []Room
}

// Room is one room of an acoustics report. RT60 holds the low, mid and high band times in seconds.
type Room struct {
	Name   string     `json:"name"`
	Volume float64    `json:"volume"`
	RT60   [3]float64 `json:"rt60"`
}

// ReadAcoustics decodes the acoustics report data read from file.
func ReadAcoustics(file string, data []byte) (*Acoustics, error) {
	var doc struct {
		Enclosed *bool  `json:"enclosed"`
		Rooms    []Room `json:"rooms"`
	}
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if doc.Enclosed == nil {
		return nil, fmt.Errorf("%s: not a kiln acoustics report: it has no enclosed field; pass the <level>.acoustics.json kiln acoustics writes", file)
	}
	return &Acoustics{File: file, Enclosed: *doc.Enclosed, Rooms: doc.Rooms}, nil
}

// Pick returns the room named name, or the largest room by volume when name is empty, nil when the level has no rooms.
func (a *Acoustics) Pick(name string) (*Room, error) {
	if name != "" {
		var names []string
		for i := range a.Rooms {
			if a.Rooms[i].Name == name {
				return &a.Rooms[i], nil
			}
			names = append(names, a.Rooms[i].Name)
		}
		if len(names) == 0 {
			return nil, fmt.Errorf("%s has no rooms, so it has no room %q", a.File, name)
		}
		return nil, fmt.Errorf("%s has no room %q; its rooms are %s", a.File, name, strings.Join(names, ", "))
	}
	var best *Room
	for i := range a.Rooms {
		if r := &a.Rooms[i]; best == nil || r.Volume > best.Volume {
			best = r
		}
	}
	return best, nil
}
