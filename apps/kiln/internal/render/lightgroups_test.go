package render

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func buildLightGroupsTestScene() (*scenemodel.Built, *scene3d.Camera) {
	boxMesh := makeTestBoxMesh(1.4, 1.4, 1.4)
	boxNode := scene3d.NewNode("cube")

	// Red directional key light shining from +X/+Z toward origin.
	keyNode := scene3d.NewNode("Key Light")
	keyNode.SetRotation(math3d.LookRotation(math3d.Vec3{X: -0.6, Y: -0.4, Z: -1.0}.Norm(), math3d.Vec3{Y: 1}))
	keyInt := float32(3.0)

	// Blue point fill light positioned in front-left of the cube.
	fillNode := scene3d.NewNode("fill_point")
	fillNode.SetPosition(math3d.Vec3{X: -1.8, Y: 0.4, Z: 2.2})
	fillInt := float32(6.0)

	// Green spot rim light aimed at the cube.
	spotNode := scene3d.NewNode("rim-spot")
	spotNode.SetPosition(math3d.Vec3{X: 0.2, Y: 1.5, Z: 2.5})
	spotNode.SetRotation(math3d.LookRotation(math3d.Vec3{X: -0.2, Y: -1.5, Z: -2.5}.Norm(), math3d.Vec3{Y: 1}))
	spotInt := float32(8.0)
	outerCone := float32(45)

	mat := scenemodel.Material{
		Name:      "neutral_pbr",
		BaseColor: math3d.Vec4{X: 0.75, Y: 0.75, Z: 0.75, W: 1},
		Roughness: 0.35,
		Metallic:  0.1,
	}

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Object: "cube", Node: boxNode, Parts: []scenemodel.Part{{Mesh: boxMesh, Material: mat, MaterialID: 0}}},
		},
		Lights: []*scenemodel.Light{
			{
				Object: "Key Light",
				Node:   keyNode,
				Doc: sceneformat.LightDoc{
					Kind:      sceneformat.LightDirectional,
					Color:     "#ff0000",
					Intensity: &keyInt,
				},
			},
			{
				Object: "fill_point",
				Node:   fillNode,
				Doc: sceneformat.LightDoc{
					Kind:      sceneformat.LightPoint,
					Color:     "#0000ff",
					Intensity: &fillInt,
					Range:     12,
				},
			},
			{
				Object: "rim-spot",
				Node:   spotNode,
				Doc: sceneformat.LightDoc{
					Kind:      sceneformat.LightSpot,
					Color:     "#00ff00",
					Intensity: &spotInt,
					Range:     12,
					OuterCone: &outerCone,
				},
			},
		},
	}

	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0, Y: 0.2, Z: 4.0}, math3d.DegToRad(40), 64.0/48.0, 0.1, 50)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	return b, cam
}

func TestLightGroupsSplitAndDeterminism(t *testing.T) {
	b, cam := buildLightGroupsTestScene()
	opts := PassOptions{W: 64, H: 48}

	groups1, err := RenderLightGroups(b, cam, opts)
	if err != nil {
		t.Fatalf("RenderLightGroups: %v", err)
	}
	if len(groups1) != 3 {
		t.Fatalf("expected 3 light groups, got %d", len(groups1))
	}

	// Determinism check.
	groups2, err := RenderLightGroups(b, cam, opts)
	if err != nil {
		t.Fatalf("RenderLightGroups second run: %v", err)
	}
	for i := range groups1 {
		if groups1[i].Name != groups2[i].Name || groups1[i].Type != groups2[i].Type {
			t.Fatalf("group %d metadata mismatch: %+v vs %+v", i, groups1[i], groups2[i])
		}
		if !bytes.Equal(groups1[i].Image.Pix, groups2[i].Image.Pix) {
			t.Errorf("group %q image is not deterministic", groups1[i].Name)
		}
	}

	// Verify sanitized names, types, channels, and per-light chromatic isolation.
	byName := make(map[string]LightGroupPass, len(groups1))
	for _, g := range groups1 {
		byName[g.Name] = g
		if len(g.Channels) != 3 {
			t.Errorf("group %q: expected 3 channels, got %d", g.Name, len(g.Channels))
		}
	}

	key, ok := byName["key_light"]
	if !ok || key.Type != "directional" {
		t.Fatalf("expected directional light group key_light, got %+v", byName)
	}
	fill, ok := byName["fill_point"]
	if !ok || fill.Type != "point" {
		t.Fatalf("expected point light group fill_point, got %+v", byName)
	}
	spot, ok := byName["rim-spot"]
	if !ok || spot.Type != "spot" {
		t.Fatalf("expected spot light group rim-spot, got %+v", byName)
	}

	// Center pixel (32, 24) hits the cube front face:
	// - key_light is pure red -> R > 0, G == 0, B == 0
	// - fill_point is pure blue -> B > 0, R == 0, G == 0
	// - rim-spot is pure green -> G > 0, R == 0, B == 0
	centerIdx := (24*64 + 32) * 4
	if key.Linear.Pix[centerIdx+0] <= 0.01 || key.Linear.Pix[centerIdx+1] != 0 || key.Linear.Pix[centerIdx+2] != 0 {
		t.Errorf("key_light center pixel expected pure red, got (%v, %v, %v)",
			key.Linear.Pix[centerIdx+0], key.Linear.Pix[centerIdx+1], key.Linear.Pix[centerIdx+2])
	}
	if fill.Linear.Pix[centerIdx+2] <= 0.01 || fill.Linear.Pix[centerIdx+0] != 0 || fill.Linear.Pix[centerIdx+1] != 0 {
		t.Errorf("fill_point center pixel expected pure blue, got (%v, %v, %v)",
			fill.Linear.Pix[centerIdx+0], fill.Linear.Pix[centerIdx+1], fill.Linear.Pix[centerIdx+2])
	}
	if spot.Linear.Pix[centerIdx+1] <= 0.01 || spot.Linear.Pix[centerIdx+0] != 0 || spot.Linear.Pix[centerIdx+2] != 0 {
		t.Errorf("rim-spot center pixel expected pure green, got (%v, %v, %v)",
			spot.Linear.Pix[centerIdx+0], spot.Linear.Pix[centerIdx+1], spot.Linear.Pix[centerIdx+2])
	}

	// Linear additivity: channel data must match Linear.Pix for every group.
	for _, g := range groups1 {
		r := g.Channels[0].Data[24*64+32]
		gr := g.Channels[1].Data[24*64+32]
		bl := g.Channels[2].Data[24*64+32]
		if math.Abs(float64(r-g.Linear.Pix[centerIdx+0])) > 1e-6 ||
			math.Abs(float64(gr-g.Linear.Pix[centerIdx+1])) > 1e-6 ||
			math.Abs(float64(bl-g.Linear.Pix[centerIdx+2])) > 1e-6 {
			t.Errorf("group %q channel/Linear mismatch", g.Name)
		}
	}
}

func TestLightGroupsEmptyAndFallbackNames(t *testing.T) {
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{Z: 4}, math3d.DegToRad(40), 1, 0.1, 50)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})

	// No lights -> nil slice, no error.
	empty := &scenemodel.Built{}
	groups, err := RenderLightGroups(empty, cam, PassOptions{W: 32, H: 32})
	if err != nil {
		t.Fatalf("empty scene error: %v", err)
	}
	if len(groups) != 0 {
		t.Fatalf("expected 0 light groups for empty scene, got %d", len(groups))
	}

	// Unnamed lights and duplicate names get deterministic fallback & deduplicated names.
	n1 := scene3d.NewNode("")
	n2 := scene3d.NewNode("")
	n3 := scene3d.NewNode("lamp")
	n4 := scene3d.NewNode("lamp")
	val := float32(1.0)
	b := &scenemodel.Built{
		Lights: []*scenemodel.Light{
			{Node: n1, Doc: sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Intensity: &val}},
			{Node: n2, Doc: sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Intensity: &val}},
			{Object: "lamp", Node: n3, Doc: sceneformat.LightDoc{Kind: sceneformat.LightPoint, Intensity: &val, Range: 10}},
			{Object: "lamp", Node: n4, Doc: sceneformat.LightDoc{Kind: sceneformat.LightPoint, Intensity: &val, Range: 10}},
		},
	}
	groups, err = RenderLightGroups(b, cam, PassOptions{W: 16, H: 16})
	if err != nil {
		t.Fatalf("fallback names error: %v", err)
	}
	wantNames := []string{"directional_1", "directional_2", "lamp", "lamp_2"}
	if len(groups) != len(wantNames) {
		t.Fatalf("got %d groups, want %d", len(groups), len(wantNames))
	}
	for i, w := range wantNames {
		if groups[i].Name != w {
			t.Errorf("group[%d].Name = %q, want %q", i, groups[i].Name, w)
		}
	}
}
