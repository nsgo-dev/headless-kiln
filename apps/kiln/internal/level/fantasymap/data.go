package fantasymap

import (
	"fmt"
	"math"
)

// Data is the map as a game reads it from kiln fantasymap -json. Positions are image pixels, x right and y down from the top-left corner.
type Data struct {
	Width           int           `json:"width"`
	Height          int           `json:"height"`
	Seed            uint64        `json:"seed"`
	SeaLevel        float64       `json:"seaLevel"`
	LandShare       float64       `json:"landShare"`
	LeaguesPerPixel float64       `json:"leaguesPerPixel"`
	Kingdoms        []KingdomData `json:"kingdoms"`
	Settlements     []SettleData  `json:"settlements"`
	Rivers          []RiverData   `json:"rivers"`
	Seas            []SeaData     `json:"seas"`
	Biomes          []BiomeData   `json:"biomes"`
}

// Box is a label's box in pixels.
type Box struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// KingdomData is a kingdom in Data.
type KingdomData struct {
	ID        int     `json:"id"`
	Name      string  `json:"name"`
	Short     string  `json:"short"`
	Color     string  `json:"color"`
	Capital   int     `json:"capital"`
	LandShare float64 `json:"landShare"`
	Label     *Box    `json:"label,omitempty"`
}

// SettleData is a settlement in Data; its kingdom is an index into Data.Kingdoms.
type SettleData struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Kingdom     int     `json:"kingdom"`
	KingdomName string  `json:"kingdomName"`
	Coastal     bool    `json:"coastal"`
	River       bool    `json:"river"`
	Label       *Box    `json:"label,omitempty"`
}

// RiverData is a river in Data, its points from the source to the cell it flows into.
type RiverData struct {
	ID     int          `json:"id"`
	Mouth  string       `json:"mouth"`
	Joins  *int         `json:"joins,omitempty"`
	Flow   float64      `json:"flow"`
	Length float64      `json:"length"`
	Points [][2]float64 `json:"points"`
}

// SeaData is a named sea in Data, at its label's centre.
type SeaData struct {
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// BiomeData is a biome in Data: its colour in the biome layer and the share of the map it covers.
type BiomeData struct {
	ID    int     `json:"id"`
	Name  string  `json:"name"`
	Color string  `json:"color"`
	Share float64 `json:"share"`
}

func round(v, k float64) float64 { return math.Round(v*k) / k }

func hex(c [3]uint8) string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

// Data collects m's kingdoms, settlements, rivers, seas and biomes with the labels r placed.
func (m *Map) Data(r *Rendering) Data {
	n := float64(len(m.Heights))
	land := 0
	counts := make([]int, biomeCount)
	for i, w := range m.Water {
		if !w {
			land++
		}
		counts[m.Biome[i]]++
	}
	d := Data{Width: m.Width, Height: m.Height, Seed: m.Seed, SeaLevel: round(m.SeaLevel, 1e6), LandShare: round(float64(land)/n, 1e4), LeaguesPerPixel: round(m.LeaguesPerPixel(), 1e6),
		Kingdoms: []KingdomData{}, Settlements: []SettleData{}, Rivers: []RiverData{}, Seas: []SeaData{}, Biomes: []BiomeData{}}
	labelOf := func(kind string, ref int) *Box {
		for _, l := range r.Placed {
			if l.Ref == ref && (l.Kind == kind || (kind == "settlement" && l.Kind != "kingdom" && l.Kind != "sea")) {
				return &Box{round(l.X, 10), round(l.Y, 10), round(l.W, 10), round(l.H, 10)}
			}
		}
		return nil
	}
	for _, k := range m.Kingdoms {
		d.Kingdoms = append(d.Kingdoms, KingdomData{ID: k.ID, Name: k.Name, Short: k.Short, Color: hex(k.Color), Capital: k.Capital, LandShare: round(float64(k.Cells)/math.Max(1, float64(land)), 1e4), Label: labelOf("kingdom", k.ID)})
	}
	for _, s := range m.Settlements {
		x, y := m.Pos(s.Cell)
		d.Settlements = append(d.Settlements, SettleData{ID: s.ID, Name: s.Name, Kind: s.Kind, X: round(x, 10), Y: round(y, 10), Kingdom: s.Kingdom, KingdomName: m.Kingdoms[s.Kingdom].Name, Coastal: s.Coastal, River: s.River, Label: labelOf("settlement", s.ID)})
	}
	for _, rv := range m.Rivers {
		rd := RiverData{ID: rv.ID, Mouth: rv.Mouth, Points: make([][2]float64, len(rv.Cells))}
		if rv.Joins >= 0 {
			j := rv.Joins
			rd.Joins = &j
		}
		flow := m.riverFlow(rv)
		rd.Flow = round(flow[len(flow)-1], 100)
		for i, c := range rv.Cells {
			x, y := m.Pos(c)
			rd.Points[i] = [2]float64{round(x, 10), round(y, 10)}
			if i > 0 {
				rd.Length += math.Hypot(x-rd.Points[i-1][0], y-rd.Points[i-1][1])
			}
		}
		rd.Length = round(rd.Length, 10)
		d.Rivers = append(d.Rivers, rd)
	}
	for _, s := range r.Seas {
		d.Seas = append(d.Seas, SeaData{s.Name, s.X, s.Y})
	}
	for b := range biomeCount {
		d.Biomes = append(d.Biomes, BiomeData{ID: int(b), Name: Biomes[b].Name, Color: hex(Biomes[b].Color), Share: round(float64(counts[b])/n, 1e4)})
	}
	return d
}
