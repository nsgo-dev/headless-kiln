package sceneproject

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestDropPartsKeepsTheOthersInPlace(t *testing.T) {
	part := func(name string) scenemodel.Part {
		var p scenemodel.Part
		p.Material.Name = name
		return p
	}
	a := &scenemodel.Drawable{Parts: []scenemodel.Part{part("cloth"), part("skin"), part("face"), part("hair")}}
	c := &scenemodel.Drawable{Parts: []scenemodel.Part{part("body")}}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{a, c}, Meshes: 5, Materials: 5}
	parts := []scenecore3.DrawablePart{{D: a, Pi: 0}, {D: a, Pi: 1}, {D: a, Pi: 2}, {D: a, Pi: 3}, {D: c, Pi: 0}}
	// The hair and a part the hair emptied, given out of order.
	dropParts(b, parts, []int{1, 3})
	var got []string
	for _, p := range a.Parts {
		got = append(got, p.Material.Name)
	}
	if len(got) != 2 || got[0] != "cloth" || got[1] != "face" || len(c.Parts) != 1 {
		t.Errorf("parts left = %v and %d, want cloth and face, and the other drawable's body", got, len(c.Parts))
	}
	if b.Meshes != 3 || b.Materials != 3 {
		t.Errorf("meshes %d, materials %d, want 3 and 3", b.Meshes, b.Materials)
	}
}
