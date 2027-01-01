package scenesurface

import (
	"image"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func lit(name string, r, g, b float32) *scenemodel.Material {
	m := &scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 0.02, Y: 0.03, Z: 0.2, W: 1}, Emissive: math3d.Vec3{X: r, Y: g, Z: b}}
	return m
}

func TestClassifyGlow(t *testing.T) {
	for _, c := range []struct {
		m    *scenemodel.Material
		want Surface
	}{
		{lit("flame", 1, 0.5, 0.1), Plain},
		{lit("dusk_sky", 0, 0, 0), Paint},
		{lit("dusk_sky", 1, 0.4, 0.2), Sky},
		{lit("sky_blue_glow", 0.2, 0.5, 1), Plain},
	} {
		if got := Classify(c.m); got != c.want {
			t.Errorf("%s: %s, want %s", c.m.Name, got, c.want)
		}
	}
}

// TestDressSky holds that a pane fades from its light at the foot to its colour at the top.
func TestDressSky(t *testing.T) {
	b := model([]string{"dusk_sky"}, box(1, 1, 0.01))
	p := &b.Drawables[0].Parts[0]
	p.Material = *lit("dusk_sky", 2, 0.8, 0.2)
	dress(t, b, Options{Strength: 1})
	if p.Material.EmissiveTexture == nil || p.Material.Emissive != (math3d.Vec3{X: 2, Y: 2, Z: 2}) {
		t.Fatalf("the pane has no map or the light %v, want 2", p.Material.Emissive)
	}
	img := p.Material.EmissiveTexture.Image.(*image.NRGBA)
	top, foot := img.NRGBAAt(1, 0), img.NRGBAAt(1, skyTexels-1)
	if foot.R < 250 || foot.B > 120 || top.B < 110 || top.R > 60 {
		t.Errorf("the sky is %v above and %v below, want night blue over orange", top, foot)
	}
	for i, q := range p.Mesh.Positions {
		if want := 0.5 - q.Y; p.Mesh.UVs[i].Y < want-1e-4 || p.Mesh.UVs[i].Y > want+1e-4 {
			t.Fatalf("height %g shows row %g of the map, want %g", q.Y, p.Mesh.UVs[i].Y, want)
		}
	}
}
