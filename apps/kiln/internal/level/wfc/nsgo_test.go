package wfc

import (
	"bytes"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/random"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// nsgoRoundTrip writes r's NSGo Game rule set with NSGo Game's encoder and reads it back with its parser, requiring the same bytes on a second encode.
func nsgoRoundTrip(t *testing.T, r *Rules) *procgen.Rules {
	t.Helper()
	nr, err := KitNSGoRules(r)
	if err != nil {
		t.Fatal(err)
	}
	data, err := procgen.EncodeRules(nr)
	if err != nil {
		t.Fatal(err)
	}
	back, err := procgen.ParseRules(data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := procgen.EncodeRules(back)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, data) {
		t.Fatal("the rule set did not survive a parse and encode")
	}
	return back
}

// checkNSGoLevel requires every horizontal pair of g, a grid procgen.WFC filled from nr, to be one r allows across +X and every vertical pair one it allows across +Z, and returns how many cells hold something.
func checkNSGoLevel(t *testing.T, r *Rules, nr *procgen.Rules, g *procgen.Grid) (filled int) {
	t.Helper()
	variant := map[string]int{}
	for v, vr := range r.Variants {
		variant[vr.Name()] = v
	}
	at := func(x, y int) int {
		v, ok := variant[nr.Tiles[g.At(x, y)].Name]
		if !ok {
			t.Fatalf("cell %d,%d holds %q, no variant of the kit", x, y, nr.Tiles[g.At(x, y)].Name)
		}
		return v
	}
	for y := range g.Height {
		for x := range g.Width {
			a := at(x, y)
			if a != r.Empty() {
				filled++
			}
			if x+1 < g.Width && !r.Allows(a, PosX, at(x+1, y)) {
				t.Fatalf("%s left of %s at %d,%d, which the kit's rules forbid", r.Variants[a].Name(), r.Variants[at(x+1, y)].Name(), x, y)
			}
			if y+1 < g.Height && !r.Allows(a, PosZ, at(x, y+1)) {
				t.Fatalf("%s above %s at %d,%d, which the kit's rules forbid", r.Variants[a].Name(), r.Variants[at(x, y+1)].Name(), x, y)
			}
		}
	}
	return filled
}

// TestKitNSGoRulesSolve writes every theme's tile rules and the default kit's connector rules as NSGo Game rule sets, solves a level of each with NSGo Game's WFC from fixed seeds, and checks every neighbouring pair it placed against Kiln's own rules, and the same level for the same seed.
func TestKitNSGoRulesSolve(t *testing.T) {
	type tc struct {
		name string
		r    *Rules
	}
	var cases []tc
	for _, theme := range scenevertex.ModularThemes() {
		r, err := TileRules(themeKit(t, theme), RuleOptions{})
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, tc{theme + " tiles", r})
	}
	r, err := KitRules(modularKit(t), RuleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cases = append(cases, tc{"connectors", r})
	for _, c := range cases {
		nr := nsgoRoundTrip(t, c.r)
		if len(nr.Tiles) != len(c.r.Variants) || nr.Tiles[0].Name != EmptyPiece {
			t.Fatalf("%s: %d tiles for %d variants, first %q", c.name, len(nr.Tiles), len(c.r.Variants), nr.Tiles[0].Name)
		}
		filled := 0
		for seed := range uint64(4) {
			cfg := procgen.WFCConfig{Width: 12, Height: 10, Rules: nr}
			g, err := procgen.WFC(random.New(seed), cfg)
			if err != nil {
				t.Fatalf("%s seed %d: %v", c.name, seed, err)
			}
			filled += checkNSGoLevel(t, c.r, nr, g)
			again, err := procgen.WFC(random.New(seed), cfg)
			if err != nil || again.String() != g.String() {
				t.Fatalf("%s seed %d: a second solve gave another level (%v)", c.name, seed, err)
			}
		}
		if filled == 0 {
			t.Fatalf("%s: four levels hold nothing but empty cells", c.name)
		}
	}
}

// TestKitNSGoRulesWeights leaves out a weight-0 piece and splits nothing else: each variant keeps its weight, and no pair names the left-out piece.
func TestKitNSGoRulesWeights(t *testing.T) {
	k := themeKit(t, scenevertex.ModularThemeCastle)
	drop := k.Manifest.Tiles[0].Tile
	r, err := TileRules(k, RuleOptions{Weights: map[string]float64{drop: 0, EmptyPiece: 3}, Rotations: map[string][]int{drop: {0}}})
	if err != nil {
		t.Fatal(err)
	}
	nr := nsgoRoundTrip(t, r)
	if len(nr.Tiles) != len(r.Variants)-1 || nr.Index(drop+"@0") >= 0 {
		t.Fatalf("%d tiles of %d variants; %s@0 at %d", len(nr.Tiles), len(r.Variants), drop, nr.Index(drop+"@0"))
	}
	for _, tl := range nr.Tiles {
		v := r.Variants[slicesIndex(r, tl.Name)]
		if tl.Weight != v.Weight || tl.Walkable {
			t.Fatalf("%s: weight %v, want %v; walkable %v", tl.Name, tl.Weight, v.Weight, tl.Walkable)
		}
	}
	for _, n := range nr.Neighbors {
		for _, name := range []string{n.Left, n.Right, n.Up, n.Down} {
			if name == drop+"@0" {
				t.Fatalf("pair %+v names the left-out tile", n)
			}
		}
	}
}

func slicesIndex(r *Rules, name string) int {
	for i, v := range r.Variants {
		if v.Name() == name {
			return i
		}
	}
	return -1
}
