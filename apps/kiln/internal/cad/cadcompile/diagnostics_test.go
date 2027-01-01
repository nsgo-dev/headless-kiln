package cadcompile

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// TestCraftsmanshipFarPairs holds that leaving out pairs by their boxes finds the same contacts as measuring every pair.
func TestCraftsmanshipFarPairs(t *testing.T) {
	doc, ds := cadcore.Parse("row.cad.yaml", []byte(`version: 1
parts:
  - {name: a, primitive: box, size: [1, 1, 1]}
  - {name: touching, primitive: box, size: [1, 1, 1], move: [1, 0, 0]}
  - {name: near, primitive: box, size: [1, 1, 1], move: [0, 1.0015, 0]}
  - {name: apart, primitive: box, size: [1, 1, 1], move: [0, -1.004, 0]}
  - {name: inside, primitive: sphere, radius: 0.1}
  - {name: across, primitive: cylinder, radius: 0.1, height: 3, axis: z}
  - {name: far, primitive: sphere, radius: 0.5, move: [9, 9, 9]}
`))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	asm, ds := Compile(doc)
	if len(ds) > 0 || asm == nil {
		t.Fatal(ds)
	}
	quick, all := AnalyzeCraftsmanship(asm, cadcore.CraftsmanshipOptions{}), AnalyzeCraftsmanship(asm, cadcore.CraftsmanshipOptions{IncludeDisjoint: true})
	all.Contacts = slices.DeleteFunc(all.Contacts, func(c cadcore.PartContact) bool { return c.State == cadcore.ContactDisjoint })
	if !slices.Equal(quick.Contacts, all.Contacts) || quick.DisjointPairs != all.DisjointPairs || quick.NearGapPairs != 2 || quick.ContactPairs != 1 || quick.IntersectingPairs != all.IntersectingPairs || quick.DisjointPairs+len(quick.Contacts) != 21 {
		t.Errorf("by boxes %+v (%d disjoint), by distance %+v (%d)", quick.Contacts, quick.DisjointPairs, all.Contacts, all.DisjointPairs)
	}
}
