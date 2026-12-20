package tilemap

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/wfc"
)

// NSGoEmptyTile names the rules tile of a cell holding no tile, as a scene's tile layer row writes an empty cell.
const NSGoEmptyTile = "."

// NSGoRules is the adjacency WFCPlan collapses a plan by, for ts on g's grid, as an NSGo Game rule set its procgen.WFC solves in a game: a tile per tile of ts that fits a neighbourhood (flipped and turned ones too with flip), each named as the scene kiln tilemap -o writes places it in a tile layer row (its local ID in the -o tileset, followed by its flips h, v and d), and NSGoEmptyTile for a cell holding none. Two tiles may neighbour as their neighbourhoods may in WFCPlan, tiles of one neighbourhood share its weight, as Build picks among them alike, and every tile but the empty one is walkable. Each cell of a grid procgen.WFC fills is then one cell of the ground layer. Only an orthogonal grid fits, since procgen.Rules pairs cells left and right or up and down only (pkg/procgen/rules.go:35 in NSGo Game v0.7.0).
func (ts *Tileset) NSGoRules(g Grid, flip bool) (*procgen.Rules, error) {
	if g.Orientation == "" {
		g = DefaultGrid(ts.Shape)
	}
	if g.Orientation != Orthogonal {
		return nil, fmt.Errorf("tilemap: NSGo Game's WFC rules pair cells left and right or up and down only, which a %s grid's neighbours are not", g.Orientation)
	}
	if err := g.Check(ts); err != nil {
		return nil, err
	}
	rules, _, err := wfcRules(ts, flip)
	if err != nil {
		return nil, err
	}
	cands := ts.candidates(flip)
	// An orthogonal lattice's steps are right, left, down and up, as latticeSteps lists them.
	return rules.NSGoRules(0, 2, func(v int) []wfc.NSGoTile {
		if v == 0 {
			return []wfc.NSGoTile{{Name: NSGoEmptyTile}}
		}
		mask, _ := strconv.Atoi(rules.Variants[v].Piece)
		out := make([]wfc.NSGoTile, len(cands[mask]))
		for i, c := range cands[mask] {
			out[i] = wfc.NSGoTile{Name: c.NSGoToken(), Walkable: true}
		}
		return out
	})
}
