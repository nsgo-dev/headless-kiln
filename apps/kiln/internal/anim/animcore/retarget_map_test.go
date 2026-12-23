package animcore

import (
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// chainDoc is a skinned document of one joint chain named names, with extensions ext.
func chainDoc(names []string, ext map[string]json.RawMessage) *gltf.Document {
	doc := &gltf.Document{Extensions: ext}
	joints := make([]int, len(names))
	for i, n := range names {
		nd := gltf.Node{Name: n, Parent: i - 1, Translation: math3d.Vec3{X: 0.1, Y: 0.1}, Rotation: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
		if i+1 < len(names) {
			nd.Children = []int{i + 1}
		}
		doc.Nodes = append(doc.Nodes, nd)
		joints[i] = i
	}
	doc.Skins = []gltf.Skin{{Joints: joints}}
	return doc
}

// TestDetectVRM1Thumbs maps VRM 1.0's thumb bones, ThumbMetacarpal, ThumbProximal and ThumbDistal, to the canonical proximal, intermediate and distal slots, whether the joints are named after them in either case or the VRMC_vrm extension binds them, while VRM 0.x's names keep their own meaning.
func TestDetectVRM1Thumbs(t *testing.T) {
	arm := []string{"hips", "spine", "chest", "leftShoulder", "leftUpperArm", "leftLowerArm", "leftHand"}
	vrm1 := append(append([]string{}, arm...), "leftThumbMetacarpal", "leftThumbProximal", "leftThumbDistal")
	upper := make([]string, len(vrm1))
	for i, n := range vrm1 {
		upper[i] = string(n[0]-'a'+'A') + n[1:]
	}
	bones := map[string]any{}
	opaque := make([]string, len(vrm1))
	for i, n := range vrm1 {
		bones[n] = map[string]int{"node": i}
		opaque[i] = string(rune('a' + i))
	}
	ext, err := json.Marshal(map[string]any{"humanoid": map[string]any{"humanBones": bones}})
	if err != nil {
		t.Fatal(err)
	}
	vrm0 := append(append([]string{}, arm...), "leftThumbProximal", "leftThumbIntermediate", "leftThumbDistal")
	for _, tc := range []struct {
		name  string
		doc   *gltf.Document
		thumb [3]string
	}{
		{"camelCase", chainDoc(vrm1, nil), [3]string{"leftThumbMetacarpal", "leftThumbProximal", "leftThumbDistal"}},
		{"UpperCamel", chainDoc(upper, nil), [3]string{"LeftThumbMetacarpal", "LeftThumbProximal", "LeftThumbDistal"}},
		{"VRMC_vrm", chainDoc(opaque, map[string]json.RawMessage{"VRMC_vrm": ext}), [3]string{"h", "i", "j"}},
		{"VRM 0.x", chainDoc(vrm0, nil), [3]string{"leftThumbProximal", "leftThumbIntermediate", "leftThumbDistal"}},
	} {
		bm, err := DetectRigBoneMap(tc.doc)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := [3]string{bm.Bones["thumb_proximal_l"], bm.Bones["thumb_intermediate_l"], bm.Bones["thumb_distal_l"]}
		if got != tc.thumb || len(bm.UnmappedBones) != 0 {
			t.Errorf("%s: thumb %v, unmapped %v, want %v", tc.name, got, bm.UnmappedBones, tc.thumb)
		}
	}
}
