package authorbuild

import (
	"context"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
)

// TestLayerFur checks that the fur of a layer with a surface of its own stands as high over the stone as it is asked to, as blades of moss do, and that none grows on the side it lies with.
func TestLayerFur(t *testing.T) {
	const text = `version: 1
name: mossy
resolution: 64
triangles: 4000
color: '#888888'
materials:
- {name: moss, color: '#4a7a20'}
groups:
- {name: moss, surface: separate, fur: {length: .05, comb: [0,0,0], triangles: 12000}}
primitives:
- {name: stone, shape: sphere, pos: [0,.5,0], radius: .5}
- {name: moss, group: moss, shape: layer, material: moss, pos: [0,1,0], radii: [.4,.25,.4], thickness: .02}
`
	var rep SculptReport
	b, err := BuildSculpt(context.Background(), "mossy.sculpt.yaml", []byte(text), DefaultSculptOptions(), &rep)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fur) != 1 || rep.Fur[0].MeanLength < .025 {
		t.Fatalf("the moss grew %+v", rep.Fur)
	}
	d := b.Scene.Built.Drawables[0]
	p := &d.Parts[len(d.Parts)-1]
	if furcoat.Shells(p) == 0 {
		t.Fatal("the last part is no coat")
	}
	// The coat's coarse mesh runs over the rim of the layer, so a little of it lies in the stone.
	deep, top := 0, 0.0
	for _, q := range p.Mesh.Positions {
		r := float64(q.Sub(vec(0, .5, 0)).Len())
		if top = max(top, r); r < .45 {
			deep++
		}
	}
	if n := len(p.Mesh.Positions); top < .56 || 8*deep > n {
		t.Fatalf("the coat reaches to %.3f m out of a stone of .5, and %d of its %d vertices lie deep in that", top, deep, n)
	}
}
