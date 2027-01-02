package scenecore7

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/mesh3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// balls is a model of a ball for each of materials, all as large and apart from each other, under the rig of preset.
func balls(t *testing.T, preset string, materials ...scenemodel.Material) *scenemodel.Built {
	t.Helper()
	ball, err := mesh3d.SphereMesh(1, 32, 16, mesh3d.SphereOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b := &scenemodel.Built{}
	for i, m := range materials {
		d := &scenemodel.Drawable{Object: "ball", Node: scene3d.NewNode("ball"), Parts: []scenemodel.Part{{Mesh: ball, Material: m}}}
		d.Node.SetPosition(math3d.Vec3{X: 3 * float32(i)})
		b.Drawables = append(b.Drawables, d)
	}
	ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: preset, Softbox: true})
	return b
}

func matte(grey float32) scenemodel.Material {
	return scenemodel.Material{BaseColor: math3d.Vec4{X: grey, Y: grey, Z: grey, W: 1}, Roughness: 0.6}
}

func metal(roughness float32) scenemodel.Material {
	return scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Metallic: 1, Roughness: roughness}
}

// TestStudioExposure checks that the exposure of a white model keeps its steps of brightness apart below pure white, that the default studio lifts a dark model and leaves it dark, and that the others keep the picture they had.
func TestStudioExposure(t *testing.T) {
	linear := render3d.ToneMapOptions{Exposure: 1, LinearOutput: true}
	for _, preset := range scenecore5.StudioPresets {
		b := balls(t, preset, matte(0.88))
		_, most := lightOnSurfaces(b, StudioRoom(b))
		brightest := 0.88 * most / math.Pi
		e := StudioLookOf(b, false).Exposure
		if !e.Active() && brightest > 1.05*whiteLevel {
			t.Errorf("%s: white reaches %.2f and the exposure is %+v", preset, brightest, e)
		}
		var last float32
		for i := range 20 {
			v := e.ToneMap(math3d.Vec3{X: brightest * float32(i+1) / 20}, linear).X
			if v < last+0.005 || v >= 1 {
				t.Errorf("%s: %.2f of the brightest white shows as %.3f, after %.3f", preset, float32(i+1)/20, v, last)
			}
			last = v
		}
		if was, is := (math3d.Vec3{X: 0.03, Y: 0.04, Z: 0.05}), e.ToneMap(e.Behind(math3d.Vec3{X: 0.03, Y: 0.04, Z: 0.05}), linear); is.Sub(was).Len() > 1e-5 {
			t.Errorf("%s: the backdrop %v shows as %v", preset, was, is)
		}
	}
	for name, m := range map[string]scenemodel.Material{"clay": matte(0.4), "black": matte(0.02), "chrome": metal(0.05)} {
		if e := StudioLookOf(balls(t, scenecore3.StudioPresetProduct, m), false).Exposure; e.Active() {
			t.Errorf("%s gets the exposure %+v in the product studio", name, e)
		}
		if e := StudioLookOf(balls(t, scenecore3.StudioPreset3Point, m), false).Exposure; e.scale < 1.2 || e.scale > mostLift+metalLift {
			t.Errorf("%s gets the exposure %+v", name, e)
		}
	}

	white := balls(t, scenecore3.StudioPreset3Point, matte(0.88), matte(0.3))
	look := StudioLookOf(white, false)
	white.Drawables[0].Node.SetRotation(math3d.QuatFromEuler(0.4, 2, 0))
	if turned := StudioLookOf(white, false).Exposure; math.Abs(float64(turned.scale/look.Exposure.scale)-1) > 0.02 {
		t.Errorf("the exposure of a ball changes from %+v to %+v as it turns", look.Exposure, turned)
	}
	grey := math3d.Vec3{X: 0.5}
	// A wall, which the key above it grazes, is exposed for less than a slab tilted toward the key.
	slab := func(pitch float32) float32 {
		b := balls(t, scenecore3.StudioPreset3Point, matte(0.88))
		b.Drawables[0].Node.SetScale(math3d.Vec3{X: 1, Y: 1, Z: 0.001})
		b.Drawables[0].Node.SetRotation(math3d.QuatFromEuler(pitch, 0, 0))
		e := StudioLookOf(b, false).Exposure
		return e.ToneMap(grey, linear).X
	}
	if wall, tilted := slab(0), slab(-0.7); wall <= tilted {
		t.Errorf("a grey of 0.5 shows as %.3f beside a wall and as %.3f beside a slab that faces the key", wall, tilted)
	}

	fur := balls(t, scenecore3.StudioPreset3Point, matte(0.88))
	skin := fur.Drawables[0].Parts[0]
	for range 11 {
		fur.Drawables[0].Parts = append(fur.Drawables[0].Parts, skin)
	}
	crowded := StudioLookOf(fur, false).Exposure
	if v := crowded.ToneMap(grey, linear).X; v < look.Exposure.ToneMap(grey, linear).X+0.03 {
		t.Errorf("in fur of 12 layers a grey of 0.5 shows as %.3f", v)
	}
	for i := range fur.Drawables[0].Parts[1:] {
		m := &fur.Drawables[0].Parts[i+1].Material
		m.AlphaMode, m.AlphaCutoff, m.BaseColor.W = render3d.AlphaMask, 0.5, 0.2
	}
	if e, bare := StudioLookOf(fur, false).Exposure, StudioLookOf(balls(t, scenecore3.StudioPreset3Point, matte(0.88)), false).Exposure; e != bare {
		t.Errorf("layers that alpha cuts out change the exposure from %+v to %+v", bare, e)
	}
	look = StudioLookOf(white, false)
	white.Environment.SkyKind = sceneformat.SkyGradient
	if behind, bare := StudioLookOf(white, false), StudioLookOf(white, true); behind != (StudioLook{}) || bare != look {
		t.Errorf("before a sky the look is %+v, and %+v without the background, want none and %+v", behind, bare, look)
	}
	for _, dark := range []int{3, 11, 60} {
		// The less white there is, the less the rest of the picture darkens for it.
		materials := []scenemodel.Material{matte(0.88)}
		for range dark {
			materials = append(materials, matte(0.1))
		}
		e := StudioLookOf(balls(t, scenecore3.StudioPreset3Point, materials...), false).Exposure
		if v := e.ToneMap(math3d.Vec3{X: 0.2}, linear).X; v < look.Exposure.ToneMap(math3d.Vec3{X: 0.2}, linear).X || v > 0.2*mostLift+1e-4 {
			t.Errorf("with %d dark balls beside a white one, a grey of 0.2 shows as %.3f", dark, v)
		}
	}
}

// TestDrawnRoom checks that polished metal alone gets a room with drawing in it and metal alone the card, and that the room lights matte surfaces as the soft one does.
func TestDrawnRoom(t *testing.T) {
	for _, c := range []struct {
		name        string
		m           scenemodel.Material
		drawn, card float32
	}{
		{"chrome", metal(0.05), 1, 1},
		{"brushed steel", metal(0.35), 0, 1},
		{"car paint", scenemodel.Material{BaseColor: math3d.Vec4{X: 0.01, Y: 0.01, Z: 0.01, W: 1}, Metallic: 0.35, Roughness: 0.18}, 0, 0},
		{"gloss", scenemodel.Material{BaseColor: math3d.Vec4{X: 0.01, Y: 0.01, Z: 0.01, W: 1}, Roughness: 0.05}, 0, 0},
		{"glass", scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Transmission: 1}, 0, 0},
	} {
		if l := StudioLookOf(balls(t, scenecore3.StudioPreset3Point, c.m), false); l.Drawn != c.drawn || l.Card != c.card {
			t.Errorf("%s: %.2f of the room is drawn and %.2f of the card hangs in it", c.name, l.Drawn, l.Card)
		}
	}
	for _, preset := range scenecore5.StudioPresets {
		b := balls(t, preset, metal(0.05))
		StandOnPaper(b, math3d.Vec3{X: 0.6, Y: 0.6, Z: 0.6})
		before := StudioRoom(b)
		studio, room, _ := TracedStudio(b, false, StudioLook{Drawn: 1, Card: 1}, math3d.Vec3{})
		for _, n := range []math3d.Vec3{{Y: 1}, {Z: 1}, {X: 1}, {X: -1}, {Z: -1}, {X: 0.5, Y: 0.6, Z: 0.62}, {X: -0.5, Y: 0.6, Z: 0.62}} {
			was, is := laid(b, before, n.Norm()), laid(studio, room, n.Norm())
			if ratio := is.Y / was.Y; ratio < 0.83 || ratio > 1.17 {
				t.Errorf("%s: a surface that faces %v gets %.2f times the light it did", preset, n, ratio)
			}
		}
		var dark, light, all float32
		eachTexel(room, func(c *[3]float32, toward math3d.Vec3, solid float32) {
			if toward.Y <= 0 {
				return
			}
			all += solid
			if v := c[1] * b.Environment.IBLIntensity; v < 0.1 {
				dark += solid
			} else if v > 0.3 {
				light += solid
			}
		})
		if dark < 0.3*all || light < 0.15*all || all-dark-light > 0.2*all {
			t.Errorf("%s: %.2f of the room above the horizon is dark and %.2f light", preset, dark/all, light/all)
		}
	}
}

// TestSurfacesReadTheirMaps checks that a model is measured with the colours it is drawn in where a map is read through a transform or at the second UV set.
func TestSurfacesReadTheirMaps(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range 64 {
		c := color.NRGBA{A: 255}
		if i%8 >= 4 {
			c = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
		m.SetNRGBA(i%8, i/8, c)
	}
	white := func(second bool, at render3d.UVTransform) float64 {
		b := balls(t, scenecore3.StudioPreset3Point, matte(1))
		p := &b.Drawables[0].Parts[0]
		p.Material.BaseColorTexture, p.Material.UVTransform = &scenemodel.Texture{Image: m}, at
		if second {
			p.Mesh.UV2s = make([]math3d.Vec2, len(p.Mesh.Positions))
			for i := range p.Mesh.UV2s {
				p.Mesh.UV2s[i] = math3d.Vec2{X: 0.75, Y: 0.5}
			}
			p.Material.SlotUVs.BaseColor.UVSet = 1
		}
		var all, white float64
		eachSurface(b, func(s surface) {
			all += s.area
			white += s.area * float64(s.albedo)
		})
		return white / all
	}
	if got := white(false, render3d.UVTransform{}); math.Abs(got-0.5) > 0.05 {
		t.Errorf("%.2f of a ball with a black and a white half is white", got)
	}
	if got := white(false, render3d.UVTransform{Scale: [2]float32{0.25, 1}, Offset: [2]float32{0.625, 0}}); got < 0.99 {
		t.Errorf("%.2f of a ball is white whose map shows its white half alone", got)
	}
	if got := white(true, render3d.UVTransform{}); got < 0.99 {
		t.Errorf("%.2f of a ball is white whose second UV set lies in the white half", got)
	}
}
