package wfc

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
)

// NSGoTile is one tile of an NSGo Game rule set made from a variant: its name and whether it is walkable.
type NSGoTile struct {
	Name     string
	Walkable bool
}

// NSGoRules writes r as an NSGo Game wave function collapse rule set (procgen.Rules), which NSGo Game's procgen.WFC solves on a 2D grid of rows and columns: a cell's right neighbour is the one across face right and the one below it the one across face down, so procgen's left/right pairs are r's pairs across right and its up/down pairs those across down. tiles lists the rule set's tiles for variant v, which share its weight equally and neighbour as v does; a variant of weight 0, or with no tiles, is left out, since procgen.Rules wants positive weights. Tiles and neighbours come in variant order, so the same rules write the same rule set.
func (r *Rules) NSGoRules(right, down int, tiles func(v int) []NSGoTile) (*procgen.Rules, error) {
	out := &procgen.Rules{Version: procgen.RulesVersion}
	names := make([][]string, len(r.Variants))
	seen := map[string]int{}
	for v, vr := range r.Variants {
		// procgen.Rules refuses a tile of weight 0 (pkg/procgen/rules.go:135 in NSGo Game v0.7.0) and has no pins to place one anyway, so a variant only a pin could place is left out.
		if !(vr.Weight > 0) {
			continue
		}
		ts := tiles(v)
		for _, t := range ts {
			if prev, dup := seen[t.Name]; dup {
				return nil, fmt.Errorf("wfc: variants %s and %s both name the NSGo tile %q", r.Variants[prev].Name(), vr.Name(), t.Name)
			}
			seen[t.Name] = v
			out.Tiles = append(out.Tiles, procgen.TileRule{Name: t.Name, Weight: vr.Weight / float64(len(ts)), Walkable: t.Walkable})
			names[v] = append(names[v], t.Name)
		}
	}
	if len(out.Tiles) == 0 {
		return nil, fmt.Errorf("wfc: every tile weighs 0, and an NSGo Game rule set needs one of positive weight")
	}
	for a := range r.Variants {
		for b := range r.Variants {
			h, vt := r.Allows(a, right, b), r.Allows(a, down, b)
			if !h && !vt {
				continue
			}
			for _, na := range names[a] {
				for _, nb := range names[b] {
					if h {
						out.Neighbors = append(out.Neighbors, procgen.Neighbor{Left: na, Right: nb})
					}
					if vt {
						out.Neighbors = append(out.Neighbors, procgen.Neighbor{Up: na, Down: nb})
					}
				}
			}
		}
	}
	if err := out.Validate(); err != nil {
		return nil, fmt.Errorf("wfc: %w", err)
	}
	return out, nil
}

// NSGoRulesFile reports an NSGo Game rule set written to File, with how many tiles and allowed neighbour pairs it has.
type NSGoRulesFile struct {
	File      string `json:"file"`
	Tiles     int    `json:"tiles"`
	Neighbors int    `json:"neighbors"`
}

// KitNSGoRules is the NSGo Game rule set of a kit's rules for a level one storey high: the grid's columns run along +X and its rows along +Z, so a row further down is a cell further along +Z, and each tile is named as reports and -fixed write a variant, piece@rot or empty. None is walkable, since a kit says nothing of where one may walk, so procgen.WFC applies no connectivity constraint, as Solve applies none.
func KitNSGoRules(r *Rules) (*procgen.Rules, error) {
	// A procgen tile has a name, weight and walkability only (pkg/procgen/rules.go:46 in NSGo Game v0.7.0), with no turn or symmetry, so each turn of a tile or piece is a tile of its own.
	return r.NSGoRules(PosX, PosZ, func(v int) []NSGoTile {
		return []NSGoTile{{Name: r.Variants[v].Name()}}
	})
}
