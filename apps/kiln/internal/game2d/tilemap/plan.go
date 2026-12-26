package tilemap

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// Generators lists the plans -gen names: a BSP dungeon, a cave cut at walking height, an ASCII map and a wave function collapse over the tileset's neighbourhoods (WFCPlan).
var Generators = []string{"bsp", "cave", "ascii", "wfc"}

// Plan is a terrain grid, Width by Height cells row by row from the top, each open (walkable) or solid, with markers on some cells.
type Plan struct {
	Width, Height int
	Open          []bool
	Markers       []PlanMarker
}

// PlanMarker is a point of interest at plan cell (X, Y), with an optional Name (see Marker).
type PlanMarker struct {
	Kind, Name string
	X, Y       int
}

// planMarkers names the marker of each ASCII map character that has one, as kiln gen kit dungeon reads them.
var planMarkers = map[byte]string{'D': "door", 'P': "pillar", 'S': "stairs", 'C': "chest", 'L': "light", '@': "player"}

// PlanFromRows reads a plan from rows of kiln gen kit dungeon's ASCII map characters: '.', 'D', 'S', 'C', 'L' and '@' are open, '#', ' ' and the pillar 'P' solid, and every character but '.', '#' and ' ' leaves a marker. Short rows are padded with void.
func PlanFromRows(rows []string) (*Plan, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("tilemap: empty plan")
	}
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	p := &Plan{Width: w, Height: len(rows), Open: make([]bool, w*len(rows))}
	for y, r := range rows {
		for x := range len(r) {
			ch := r[x]
			switch ch {
			case '#', ' ', 'P':
			case '.', 'D', 'S', 'C', 'L', '@':
				p.Open[y*w+x] = true
			default:
				return nil, fmt.Errorf("tilemap: plan row %d column %d: unknown character %q", y+1, x+1, ch)
			}
			if kind, ok := planMarkers[ch]; ok {
				p.Markers = append(p.Markers, PlanMarker{Kind: kind, X: x, Y: y})
			}
		}
	}
	return p, nil
}

// DungeonPlan lays out a BSP dungeon of rooms and corridors, width by height cells, as kiln gen kit dungeon does.
func DungeonPlan(width, height, rooms int, seed int64) (*Plan, error) {
	rows, err := scenespline.DungeonPlan(scenespline.DungeonSpec{Width: width, Depth: height, Rooms: rooms, Seed: seed})
	if err != nil {
		return nil, err
	}
	return PlanFromRows(rows)
}

// ASCIIPlan reads a plan from an ASCII map in kiln gen kit dungeon's characters, validated as kiln gen kit dungeon -map validates it.
func ASCIIPlan(text string) (*Plan, error) {
	rows, err := scenespline.DungeonPlan(scenespline.DungeonSpec{MapText: text})
	if err != nil {
		return nil, err
	}
	return PlanFromRows(rows)
}

// CavePlan cuts the cave kiln gen mesh cave builds in style at walking height into a width by height plan.
func CavePlan(width, height int, style string, seed int64) (*Plan, error) {
	open, err := scenevertex.CavePlan(scenevertex.CaveSpec{Style: style, Seed: seed}, width, height)
	if err != nil {
		return nil, err
	}
	return &Plan{Width: width, Height: height, Open: open}, nil
}
