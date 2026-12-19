package renderpasses

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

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
