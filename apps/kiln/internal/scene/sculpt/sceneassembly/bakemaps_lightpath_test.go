package sceneassembly

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestBakeMapsDoNotDependOnTiles bakes every map in bands of a few rows and in one piece, and wants the same bytes, with both margins that reach across the borders of the bands.
func TestBakeMapsDoNotDependOnTiles(t *testing.T) {
	high, _ := bakeTestScenes()
	addBakeTestLight(high)
	high.Drawables[0].Parts[0].Material.Emissive = math3d.Vec3{X: 3, Y: 0.5}
	for _, c := range []struct {
		name string
		opts BakeMapsOptions
	}{
		{"extend", BakeMapsOptions{Margin: 7, MarginSet: true, MarginType: BakeMarginExtend, BitDepth: 16}},
		{"adjacent", BakeMapsOptions{Margin: 5, MarginSet: true, MarginType: BakeMarginAdjacent, AA: 2}},
		{"no margin", BakeMapsOptions{MarginSet: true}},
		{"sets", BakeMapsOptions{Sets: BakeSetsMaterial}},
	} {
		t.Run(c.name, func(t *testing.T) {
			opts := c.opts
			opts.Size, opts.Maps, opts.AOSamples, opts.LightSamples, opts.BakeToVColor = 128, AllBakeMaps, 4, 2, "ao"
			bake := func(texels int) (BakeMapsResult, *scenemodel.Built) {
				defer func(n int) { bakeBandTexels = n }(bakeBandTexels)
				bakeBandTexels = texels
				_, low := bakeTestScenes()
				res, err := BakeMaps(high, low, opts)
				if err != nil {
					t.Fatal(err)
				}
				return res, low
			}
			whole, wholeLow := bake(1 << 30)
			for _, texels := range []int{1, 3 * 128, 50 * 128} {
				tiled, tiledLow := bake(texels)
				sets := []BakeSetResult{{Images: tiled.Images, Images16: tiled.Images16}}
				want := []BakeSetResult{{Images: whole.Images, Images16: whole.Images16}}
				if opts.Sets != "" {
					sets, want = tiled.Sets, whole.Sets
				}
				for i := range want {
					for _, name := range AllBakeMaps.Names() {
						a, b := want[i].Images[name], sets[i].Images[name]
						if a == nil || b == nil {
							t.Fatalf("no %s map", name)
						}
						if !bytes.Equal(a.Pix, b.Pix) {
							t.Errorf("bands of %d texels change the %s map", texels, name)
						}
						if opts.BitDepth == 16 && !bytes.Equal(want[i].Images16[name].Pix, sets[i].Images16[name].Pix) {
							t.Errorf("bands of %d texels change the 16-bit %s map", texels, name)
						}
					}
				}
				if tiled.MeanAO != whole.MeanAO || tiled.Misses != whole.Misses || tiled.UVCoverage != whole.UVCoverage {
					t.Errorf("bands of %d texels change the statistics: %+v, want %+v", texels, tiled, whole)
				}
				a, b := wholeLow.Drawables[0].Parts[0].VertexColors, tiledLow.Drawables[0].Parts[0].VertexColors
				for v := range a {
					if a[v] != b[v] {
						t.Fatalf("bands of %d texels change vertex colour %d: %v, want %v", texels, v, b[v], a[v])
					}
				}
			}
		})
	}
}

func TestBakeMapsSizes(t *testing.T) {
	high, low := bakeTestScenes()
	for _, size := range []int{32, 100, 32768} {
		if _, err := BakeMaps(high, low, BakeMapsOptions{Size: size}); err == nil {
			t.Errorf("a map of %d texels is accepted", size)
		}
	}
	if sizes, err := ParseBakeSetSizes("body=8192"); err != nil || sizes["body"] != 8192 {
		t.Errorf("set size 8192: %v, %v", sizes, err)
	}
}

// panelScene is a square of side 2 facing up at the origin, with its lower neighbours.
func panelScene(mat scenemodel.Material, others ...*scenemodel.Drawable) *scenemodel.Built {
	b := bakeTestBuilt([]string{"panel"}, panelMesh(0, 1, true))
	b.Drawables[0].Parts[0].Material = mat
	b.Drawables = append(b.Drawables, others...)
	b.Environment.Present = true
	return b
}

func panelMesh(y, half float32, up bool) render3d.Mesh {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -half, Y: y, Z: half}, {X: half, Y: y, Z: half}, {X: half, Y: y, Z: -half}, {X: -half, Y: y, Z: -half}},
		UVs:       []math3d.Vec2{{Y: 1}, {X: 1, Y: 1}, {X: 1}, {}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	n := math3d.Vec3{Y: 1}
	if !up {
		n.Y = -1
		m.Indices = []uint32{0, 2, 1, 0, 3, 2}
	}
	m.Normals = []math3d.Vec3{n, n, n, n}
	return m
}

func panelDrawable(mesh render3d.Mesh, mat scenemodel.Material) *scenemodel.Drawable {
	return &scenemodel.Drawable{Node: scene3d.NewNode("other"), Object: "other", Parts: []scenemodel.Part{{Mesh: mesh, Material: mat}}}
}

// bakeCentre bakes a pass of scene's first drawable and returns the texel in its middle.
func bakeCentre(t *testing.T, scene *scenemodel.Built, pass string, samples int) math3d.Vec3 {
	t.Helper()
	low := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene.Drawables[0].Node, Object: "panel", Parts: []scenemodel.Part{{Mesh: scene.Drawables[0].Parts[0].Mesh}}}}}
	passes, _, _, err := BakePasses(scene, low, BakePassOptions{Size: 8, Glossy: pass == "glossy", Transmission: pass == "transmission", Samples: samples, Bounces: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(passes) != 1 || passes[0].Name != pass || len(passes[0].Texels) != 64 {
		t.Fatalf("passes %+v, want %s alone", passes, pass)
	}
	return passes[0].Texels[4*8+4]
}

func wantLight(t *testing.T, what string, got math3d.Vec3, want [3]float64, within float64) {
	t.Helper()
	for k, v := range [3]float32{got.X, got.Y, got.Z} {
		if math.Abs(float64(v)-want[k]) > within {
			t.Errorf("%s: %v, want %v within %v", what, got, want, within)
			return
		}
	}
}

func TestBakeGlossyPass(t *testing.T) {
	glow := scenemodel.Material{BaseColor: math3d.Vec4{W: 1}, Roughness: 1, Emissive: math3d.Vec3{X: 2, Y: 1, Z: 0.5}}
	mirror := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.9, Y: 0.5, Z: 0.25, W: 1}, Metallic: 1}
	wantLight(t, "a mirror under a glowing ceiling", bakeCentre(t, panelScene(mirror, panelDrawable(panelMesh(2, 2, false), glow)), "glossy", 32), [3]float64{1.8, 0.5, 0.125}, 6e-3)

	// Plastic reflects ((1.5-1)/(1.5+1))² of what stands straight above it.
	plastic := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	wantLight(t, "smooth plastic under it", bakeCentre(t, panelScene(plastic, panelDrawable(panelMesh(2, 2, false), glow)), "glossy", 32), [3]float64{0.08, 0.04, 0.02}, 1e-3)

	open := panelScene(mirror)
	open.Environment.Ambient = render3d.AmbientLight{Color: math3d.Vec3{X: 1, Y: 1, Z: 1}, Intensity: 0.5}
	wantLight(t, "a mirror under the sky", bakeCentre(t, open, "glossy", 32), [3]float64{0.45, 0.25, 0.125}, 2e-3)

	// A lamp above a ceiling lights nothing below it, and a lamp under it shows a matte ceiling in the mirror.
	intensity := float32(4)
	lamp := func(y float32, bake string) *scenemodel.Light {
		n := scene3d.NewNode("lamp")
		n.SetPosition(math3d.Vec3{X: 0.9, Y: y})
		return &scenemodel.Light{Node: n, Object: "lamp", Doc: sceneformat.LightDoc{Kind: sceneformat.LightPoint, Intensity: &intensity, Bake: bake}}
	}
	matte := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1}
	room := panelScene(mirror, panelDrawable(panelMesh(2, 2, false), matte))
	room.Lights = []*scenemodel.Light{lamp(3, "static")}
	wantLight(t, "a lamp behind the ceiling", bakeCentre(t, room, "glossy", 16), [3]float64{}, 0)
	room.Lights = []*scenemodel.Light{lamp(1, "static")}
	// The ceiling straight above lies 1 m up and 0.9 m beside the lamp, and 3 m above the lamp's image in the mirror, which gives it the red light it reflects. What the two pass to and fro adds a little.
	on := func(h float64) float64 { return 4 * h / math.Pow(h*h+0.81, 1.5) / math.Pi }
	lit := 0.9 * (on(1) + 0.9*on(3))
	if got := bakeCentre(t, room, "glossy", 2000); float64(got.X) < 0.97*lit || float64(got.X) > 1.15*lit {
		t.Errorf("the lit ceiling in the mirror is %v, want about %.3f", got, lit)
	}
	room.Lights = []*scenemodel.Light{lamp(1, "")}
	wantLight(t, "a lamp that is not baked", bakeCentre(t, room, "glossy", 16), [3]float64{}, 0)

	wantLight(t, "the light through a mirror", bakeCentre(t, panelScene(mirror, panelDrawable(panelMesh(-1, 9, true), glow)), "transmission", 8), [3]float64{}, 0)
}

func TestBakeTransmissionPass(t *testing.T) {
	floor := panelDrawable(panelMesh(-2, 4, true), scenemodel.Material{BaseColor: math3d.Vec4{W: 1}, Roughness: 1, Emissive: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	const through = 1 - 0.04
	pane := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 0.5, Z: 0.25, W: 1}, Transmission: 1}
	wantLight(t, "a pane over a glowing floor", bakeCentre(t, panelScene(pane, floor), "transmission", 64), [3]float64{through, 0.5 * through, 0.25 * through}, 2e-3)

	// Two panes deep the light passes through the second as well.
	second := panelDrawable(panelMesh(-1, 4, true), pane)
	wantLight(t, "two panes", bakeCentre(t, panelScene(pane, second, floor), "transmission", 4000), [3]float64{through * through, 0.25 * through * through, 0.0625 * through * through}, 0.02)

	// A slab half a metre thick takes half the red light each half metre.
	glass := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Transmission: 1, Volume: scenemodel.MaterialVolume{ThicknessFactor: 1, AttenuationDistance: 0.5, AttenuationColor: math3d.Vec3{X: 0.5, Y: 1, Z: 1}}}
	slab := panelDrawable(panelMesh(-0.5, 1, false), glass)
	got := bakeCentre(t, panelScene(glass, slab, floor), "transmission", 6000)
	wantLight(t, "a slab of red-eating glass", got, [3]float64{0.5 * through * through, through * through, through * through}, 0.02)
}
