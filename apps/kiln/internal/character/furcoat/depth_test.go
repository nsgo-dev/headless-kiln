package furcoat

import (
	"image"
	"testing"
)

// TestDepthMap checks that the sky dims towards the roots of a coat, less in white fur, and that the shells read their own heights off the map, also once a level of detail has dropped some of them.
func TestDepthMap(t *testing.T) {
	at := func(albedo float64, y int) int {
		return int(depthMap().Image.(*image.Gray).GrayAt(int(albedo*depthPales), y).Y)
	}
	for y := 1; y < depthSteps; y++ {
		if at(0.1, y) < at(0.1, y-1) || at(0.9, y) < at(0.9, y-1) {
			t.Fatalf("the map darkens from step %d to %d", y-1, y)
		}
	}
	if root, tip := at(0.05, 0), at(0.05, depthSteps-1); root > 130 || tip < 235 {
		t.Errorf("dark fur lets %d of 255 to its roots and %d to its tips", root, tip)
	}
	if dark, white := at(0.05, depthSteps/3), at(0.95, depthSteps/3); white < 215 || dark > 165 {
		t.Errorf("a third up, white fur gets %d of 255 and dark fur %d", white, dark)
	}

	b := pet(t)
	grow(t, b, Options{Length: 0.05, Shells: 16})
	d := b.Drawables[0]
	heights := func(shells int) {
		t.Helper()
		p := &d.Parts[2]
		if p.Material.OcclusionTexture == nil || p.Material.OcclusionStrength != 1 || p.Material.SlotUVs.Occlusion.UVSet != 1 || len(p.Mesh.UV2s) != len(p.Mesh.Positions) {
			t.Fatalf("%d shells do not read the map: %d second UVs for %d vertices", shells, len(p.Mesh.UV2s), len(p.Mesh.Positions))
		}
		n, last := len(p.Mesh.Positions)/shells, float32(0)
		for k := range shells {
			if v := p.Mesh.UV2s[k*n].Y; v <= last || v >= 1 || p.Mesh.UV2s[k*n+n-1].Y != v {
				t.Fatalf("shell %d of %d reads the map at %v, the one under it at %v", k+1, shells, v, last)
			} else {
				last = v
			}
		}
		if last < 0.9 {
			t.Errorf("the outermost of %d shells reads the map at %v", shells, last)
		}
	}
	heights(16)
	if err := Thin(d, 2, 0.5, 9); err != nil {
		t.Fatal(err)
	}
	heights(8)
}
