package animcore

import (
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestVRMRolePrecedence(t *testing.T) {
	doc := &gltf.Document{
		Nodes:      []gltf.Node{{Name: "Hips"}, {Name: "J_Bip_L_UpperLeg"}, {Name: "LeftFoot"}, {Name: "RightFoot"}},
		Extensions: map[string]json.RawMessage{"VRMC_vrm": json.RawMessage(`{"humanoid":{"humanBones":{"leftUpperLeg":{"node":1},"leftFoot":{"node":3},"rightFoot":{"node":2},"spine":{"node":70},"chest":{}}}}`)},
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	m, err := BoneMap(doc, rig, nil, "rig")
	if err != nil {
		t.Fatal(err)
	}
	if m.Bones["Hips"] != "Hips" || m.Bones["LeftUpperLeg"] != "J_Bip_L_UpperLeg" || m.Bones["RightFoot"] != "LeftFoot" || m.Bones["LeftFoot"] != "RightFoot" || m.Bones["Spine"] != "" || m.Bones["Chest"] != "" {
		t.Fatalf("unexpected inferred roles %v", m.Bones)
	}
	custom := &anim3d.BoneMap{Bones: map[string]string{"LeftFoot": "LeftFoot"}}
	if got, err := BoneMap(doc, rig, custom, "rig"); err != nil || got != custom || len(got.Bones) != 1 {
		t.Fatalf("explicit map overridden: %v, %v", got, err)
	}
}

// TestFrameTimesOfLongClips keys clips whose length float32 rounds up past their last frame by more than a microsecond: the end is keyed once.
func TestFrameTimesOfLongClips(t *testing.T) {
	for n := 1; n < 40000; n += 1 + n/40 {
		times := FrameTimes(float64(float32(float64(n)/30)), 30)
		if len(times) != n+1 {
			t.Fatalf("a clip of %d frames has %d keys, the last two %v", n, len(times), times[len(times)-2:])
		}
	}
}
