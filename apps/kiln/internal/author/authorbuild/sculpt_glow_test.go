package authorbuild

import (
	"context"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const glowingLantern = `version: 1
name: lantern
resolution: 64
triangles: 3000
mirror: x
materials:
- {name: paper, roughness: .7, gradient: {stops: [{t: 0, color: '#8a0f0c', strength: 0}, {t: .5, color: '#ffa238', strength: 2}, {t: 1, color: '#8a0f0c', strength: 0}]}}
- {name: ink, color: '#000000', roughness: .2}
primitives:
- {shape: ellipsoid, pos: [0, .5, 0], radii: [.3, .25, .3], material: paper}
- {op: paint, shape: sphere, pos: [.1, .5, .28], radius: .05, material: ink, colorBlend: 0}
`

func buildGlow(t *testing.T, src string, o SculptOptions) (*SculptBuild, *SculptReport) {
	t.Helper()
	var rep SculptReport
	b, err := BuildSculpt(context.Background(), "lantern.sculpt.yaml", []byte(src), o, &rep)
	if err != nil || b == nil {
		t.Fatalf("build: %v %v", err, rep.Diagnostics)
	}
	return b, &rep
}

// TestSculptGlowBakesItsLight checks that a glowing sculpt carries its light in a map rather than in its parts: one part is left to draw, and at every vertex the map holds what the gradient gives there, so neither a stop nor the edge of a painted eye follows the triangles.
func TestSculptGlowBakesItsLight(t *testing.T) {
	b, rep := buildGlow(t, glowingLantern, DefaultSculptOptions())
	parts := b.Scene.Built.Drawables[0].Parts
	if len(parts) != 1 {
		t.Fatalf("%d parts, want the paint and the paper in one", len(parts))
	}
	m := &parts[0].Material
	if rep.LightMap == nil || m.EmissiveTexture == nil || math.Abs(rep.LightMap.Peak-2) > .01 || math.Abs(float64(m.Emissive.X)-rep.LightMap.Peak) > 1e-3 {
		t.Fatalf("light map %+v, emissive %v", rep.LightMap, m.Emissive)
	}
	if m.MetallicRoughnessTexture == nil || m.BaseColorTexture == nil {
		t.Error("the eye's gloss or its colour is not in a map")
	}
	inv, ok := b.Process.Transform.Inverse()
	if !ok {
		t.Fatal("transform")
	}
	f, img, n := b.Field, m.EmissiveTexture.Image, float64(rep.LightMap.Size)
	w, room := make([]float64, len(f.Prims)), make([]float64, len(f.Prims))
	far := 0
	for v, p := range parts[0].Mesh.Positions {
		q := inv.TransformPoint(p)
		at := [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
		if d := math.Abs(scenesculpt.Dist3([3]float64{math.Abs(at[0]), at[1], at[2]}, [3]float64{.1, .5, .28}) - .05); d < .02 {
			// Near the eye's edge a texel away is another colour.
			continue
		}
		want := f.LightAt(f, nil, at, w, room)
		uv := parts[0].Mesh.UVs[v]
		r, g, _, _ := img.At(int(math.Min(float64(uv.X)*n, n-1)), int(math.Min(float64(uv.Y)*n, n-1))).RGBA()
		got := [2]float64{float64(scenesculpt.SrgbByteToLinear(uint8(r>>8))) * rep.LightMap.Peak, float64(scenesculpt.SrgbByteToLinear(uint8(g>>8))) * rep.LightMap.Peak}
		if math.Abs(got[0]-want[0]) > .12 || math.Abs(got[1]-want[1]) > .12 {
			far++
		}
	}
	if verts := len(parts[0].Mesh.Positions); far > verts/50 {
		t.Errorf("the map strays from the light at %d of %d vertices", far, verts)
	}

	// Without maps the parts give off the mean.
	o := DefaultSculptOptions()
	o.ColorTexture = "off"
	b, rep = buildGlow(t, glowingLantern, o)
	parts = b.Scene.Built.Drawables[0].Parts
	if rep.LightMap != nil || len(parts) != 2 {
		t.Fatalf("with -color-texture off: %d parts, light map %+v", len(parts), rep.LightMap)
	}
	if e := parts[0].Material.Emissive; e.X < .3 || e.X > 1.9 {
		t.Errorf("the paper gives off %v, want its mean", e)
	}
	if e := parts[1].Material.Emissive; e.X > .1 {
		t.Errorf("the ink gives off %v", e)
	}
}
