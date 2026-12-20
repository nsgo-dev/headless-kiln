package tilemap

import (
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/random"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// TestNSGoRulesSolve writes the adjacency of full and sparse tilesets as NSGo Game rule sets, reads each back with NSGo Game's parser, solves a ground layer with NSGo Game's WFC from fixed seeds, and checks every cell's tile is one Build places for some neighbourhood and every neighbouring pair one WFCPlan's own rules allow.
func TestNSGoRulesSolve(t *testing.T) {
	sparse := func(ts *Tileset, keep func(mask int) bool) *Tileset {
		for i, m := range ts.Masks {
			if !keep(m) {
				ts.Masks[i] = -1
			}
		}
		return ts
	}
	variants := fullTileset(tileset.Blob)
	// Two tiles drawing the full neighbourhood, which Build picks between.
	variants.Masks = append(variants.Masks, 255)
	variants.TileCount++
	cases := []struct {
		name string
		ts   *Tileset
		flip bool
	}{
		{"blob", fullTileset(tileset.Blob), false},
		{"blob variants", variants, false},
		{"wang-edge", fullTileset(tileset.WangEdge), false},
		{"wang-corner", fullTileset(tileset.WangCorner), false},
		{"sparse wang-corner flipped", sparse(fullTileset(tileset.WangCorner), func(m int) bool { return m == 0 || m == 1 || m == 3 || m == 7 || m == 15 || m == 5 }), true},
	}
	for _, tc := range cases {
		nr, err := tc.ts.NSGoRules(Grid{}, tc.flip)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		data, err := procgen.EncodeRules(nr)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if nr, err = procgen.ParseRules(data); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		rules, _, err := wfcRules(tc.ts, tc.flip)
		if err != nil {
			t.Fatal(err)
		}
		// variant maps each rules tile to the WFCPlan variant of the neighbourhood its tile fits.
		cands := tc.ts.candidates(tc.flip)
		variant := map[string]int{NSGoEmptyTile: 0}
		for v := 1; v < len(rules.Variants); v++ {
			mask, _ := strconv.Atoi(rules.Variants[v].Piece)
			for _, c := range cands[mask] {
				variant[c.NSGoToken()] = v
			}
		}
		if len(nr.Tiles) != len(variant) || nr.Tiles[0].Name != NSGoEmptyTile || nr.Tiles[0].Walkable {
			t.Fatalf("%s: %d rules tiles for %d tiles, first %+v", tc.name, len(nr.Tiles), len(variant), nr.Tiles[0])
		}
		var full []float64
		for i, m := range tc.ts.Masks {
			if m == 255 && tc.ts.Layout == tileset.Blob {
				full = append(full, nr.Tiles[nr.Index(strconv.Itoa(i))].Weight)
			}
		}
		if tc.name == "blob variants" && (len(full) != 2 || full[0] != full[1]) {
			t.Fatalf("%s: the full neighbourhood's tiles weigh %v, want two alike", tc.name, full)
		}
		for seed := range uint64(3) {
			g, err := procgen.WFC(random.New(seed), procgen.WFCConfig{Width: 14, Height: 10, Rules: nr})
			if err != nil {
				t.Fatalf("%s seed %d: %v", tc.name, seed, err)
			}
			at := func(x, y int) int {
				v, ok := variant[nr.Tiles[g.At(x, y)].Name]
				if !ok {
					t.Fatalf("%s: cell %d,%d holds %q, which Build never places", tc.name, x, y, nr.Tiles[g.At(x, y)].Name)
				}
				return v
			}
			ground := 0
			for y := range g.Height {
				for x := range g.Width {
					a := at(x, y)
					if a != 0 {
						ground++
					}
					if x+1 < g.Width && !rules.Allows(a, 0, at(x+1, y)) {
						t.Fatalf("%s seed %d: %s left of %s at %d,%d, which WFCPlan forbids", tc.name, seed, rules.Variants[a].Piece, rules.Variants[at(x+1, y)].Piece, x, y)
					}
					if y+1 < g.Height && !rules.Allows(a, 2, at(x, y+1)) {
						t.Fatalf("%s seed %d: %s above %s at %d,%d, which WFCPlan forbids", tc.name, seed, rules.Variants[a].Piece, rules.Variants[at(x, y+1)].Piece, x, y)
					}
				}
			}
			if ground == 0 || !g.Connected(nr.Walkable) {
				t.Fatalf("%s seed %d: %d ground cells, connected %v\n%s", tc.name, seed, ground, g.Connected(nr.Walkable), g)
			}
		}
	}
}

// TestNSGoRulesOrthogonalOnly refuses grids whose cells have neighbours other than left, right, up and down.
func TestNSGoRulesOrthogonalOnly(t *testing.T) {
	for _, g := range []Grid{{Orientation: Isometric}, {Hexagonal, AxisX, Even}} {
		ts := isoTileset(tileset.WangEdge)
		if g.Orientation == Hexagonal {
			ts = hexTileset(HexFlat)
		}
		if _, err := ts.NSGoRules(g, false); err == nil {
			t.Fatalf("%s: no error", g.Orientation)
		}
	}
}
