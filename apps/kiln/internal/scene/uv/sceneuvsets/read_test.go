package sceneuvsets

import (
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestTransformAppliesAsTheRenderer(t *testing.T) {
	for _, tr := range []render3d.UVTransform{
		{},
		{Scale: [2]float32{2, -3}, Offset: [2]float32{0.25, 0.5}},
		{Scale: [2]float32{2, 0.5}, Rotation: 0.7, Offset: [2]float32{0.1, -0.2}},
		{Scale: [2]float32{1, 1}, Rotation: -1.2, Center: math3d.Vec2{X: 0.5, Y: 0.5}},
	} {
		f := TransformOf(tr)
		for _, uv := range []math3d.Vec2{{}, {X: 0.3, Y: 0.8}, {X: -1.5, Y: 2}} {
			want := tr.Apply(uv)
			u, v := f.Apply(float64(uv.X), float64(uv.Y))
			if math.Abs(u-float64(want.X)) > 1e-5 || math.Abs(v-float64(want.Y)) > 1e-5 {
				t.Errorf("%+v at %v = (%g, %g), want %v", tr, uv, u, v, want)
			}
		}
	}
}

func TestSwapToFirst(t *testing.T) {
	mesh := quad(t)
	red := tex("red", color.NRGBA{255, 0, 0, 255})
	m := scenemodel.Material{Name: "skin", BaseColorTexture: red, EmissiveTexture: red, NormalTexture: red}
	m.SlotUVs.BaseColor = at(1, [2]float32{}, [2]float32{2, 2}, 0)
	m.SlotUVs.Emissive = at(1, [2]float32{0.5, 0}, [2]float32{1, 1}, 0)
	level := scenemodel.PartLOD{Mesh: mesh}
	b := built(scenemodel.Part{Mesh: mesh, Material: m, LODs: []scenemodel.PartLOD{level, level}}, scenemodel.Part{Mesh: mesh, Material: scenemodel.Material{BaseColorTexture: red, UVTransform: render3d.UVTransform{Scale: [2]float32{3, 3}}}})
	plain := b.Drawables[1].Parts[0].Material
	left := SwapToFirst(b)
	if want := []Left{{"object0", "skin", Normal}}; !slices.Equal(left, want) {
		t.Errorf("left out %v, want %v", left, want)
	}
	p := &b.Drawables[0].Parts[0]
	for i, got := range [][]math3d.Vec2{p.Mesh.UVs, p.LODs[0].Mesh.UVs, p.LODs[1].Mesh.UVs} {
		if !slices.Equal(got, mesh.UV2s) {
			t.Errorf("mesh %d has UVs %v, want the second set's", i, got)
		}
	}
	if p.Material.NormalTexture != nil {
		t.Error("the normal map, read at the other set, is kept")
	}
	for s, want := range map[Map]render3d.TextureUV{BaseColor: at(0, [2]float32{}, [2]float32{2, 2}, 0), Emissive: at(0, [2]float32{0.5, 0}, [2]float32{1, 1}, 0)} {
		if got := Resolve(&p.Material, s); got != want {
			t.Errorf("%s is read at %+v, want %+v", s, got, want)
		}
	}
	q := &b.Drawables[1].Parts[0]
	if q.Material != plain || &q.Mesh.UVs[0] != &mesh.UVs[0] {
		t.Error("a part on the first set changed")
	}
}

func TestUseFirstKeepsTheOtherMaps(t *testing.T) {
	red := tex("red", color.NRGBA{255, 0, 0, 255})
	m := scenemodel.Material{BaseColorTexture: red, NormalTexture: red, UVTexCoord: 1, UVTransform: render3d.UVTransform{Scale: [2]float32{2, 2}}}
	want := Resolve(&m, BaseColor)
	UseFirst(&m, Normal)
	if !Plain(&m, Normal) {
		t.Errorf("the new map is read at %+v", Resolve(&m, Normal))
	}
	if got := Resolve(&m, BaseColor); got != want {
		t.Errorf("the base colour moved to %+v from %+v", got, want)
	}
	OnFirst(&m)
	if got := Resolve(&m, BaseColor); got.UVSet != 0 || got.Transform != want.Transform {
		t.Errorf("the base colour is read at %+v, want the first set through %+v", got, want.Transform)
	}
}
