package animbvh

import (
	"slices"
	"testing"
)

// TestChainNeighbours wants a skirt's chains neighbours all round, and a hair chain's the chains numbered one either side of it, so the locks either side of the face, or a lock numbered apart, are no one's neighbours across the gap.
func TestChainNeighbours(t *testing.T) {
	var chains []springChain
	for _, n := range []string{"Skirt0", "Skirt1", "Skirt2", "Hair1", "Hair2", "Hair4", "Hair7", "Hair9"} {
		chains = append(chains, springChain{kind: n[:len(n)-1], name: n})
	}
	names := func(ci int) []string {
		var out []string
		for _, i := range chainNeighbours(chains, ci) {
			out = append(out, chains[i].name)
		}
		slices.Sort(out)
		return out
	}
	for ci, want := range map[int][]string{0: {"Skirt1", "Skirt2"}, 3: {"Hair2"}, 4: {"Hair1"}, 5: nil, 6: nil, 7: nil} {
		if got := names(ci); !slices.Equal(got, want) {
			t.Errorf("%s: neighbours %v, want %v", chains[ci].name, got, want)
		}
	}
}
