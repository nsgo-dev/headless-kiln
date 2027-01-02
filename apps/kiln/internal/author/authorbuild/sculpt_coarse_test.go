package authorbuild

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestCoarseNormals checks that a normal map too coarse for several parts is one warning, on the one it draws worst, that names the others and the map that carries them all.
func TestCoarseNormals(t *testing.T) {
	tag := func(path string) string { return path + " (part)" }
	nm := &scenesculpt.SculptNormalMap{Size: 2048, Layers: []scenesculpt.SculptNormalLayer{
		{Path: "primitives[1].detail[0]", Finest: .007, Texels: 2.5, Need: 3.5},
		{Path: "primitives[2].detail[0]", Finest: .007, Texels: 1.9, Need: 3.5},
		{Path: "primitives[3].detail[0]", Finest: .02, Texels: 4, Need: 2},
		{Path: "primitives[4].detail[0]", Finest: .007, Texels: 1.5, Need: 2},
		{Path: "primitives[4].detail[1]", Finest: .007, Texels: 1.6, Need: 2},
	}}
	ds := coarseNormals(nm, "a.sculpt.yaml", "a", nil, tag)
	if len(ds) != 1 {
		t.Fatalf("%d warnings, want one: %v", len(ds), ds)
	}
	d := ds[0]
	if d.Code != diag.CodeSculptNormalMapCoarse || d.Field != "primitives[2].detail[0]" || !strings.HasPrefix(d.Message, "primitives[2] (part) is too fine") || !strings.Contains(d.Message, "leaves the stripes out") || !strings.HasSuffix(d.Message, "too coarse for primitives[1] (part), primitives[4] (part) too") || !strings.Contains(d.Fix, "-normal-map 4096") {
		t.Errorf("the warning is %+v", d)
	}
	nm.Layers[1].Texels = .1
	if ds := coarseNormals(nm, "a.sculpt.yaml", "a", nil, tag); len(ds) != 1 || !strings.Contains(ds[0].Fix, "raise the layer's scale, since even") {
		t.Errorf("past the largest map: %+v", ds)
	}
	nm.Layers = nm.Layers[2:3]
	if ds := coarseNormals(nm, "a.sculpt.yaml", "a", nil, tag); len(ds) != 0 {
		t.Errorf("a map that carries its layer: %+v", ds)
	}
}
