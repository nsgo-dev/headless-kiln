package sceneclothedit1

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestLookupNode resolves node-path ids against a model whose nodes have a duplicate name, an empty name and one node the build left out.
func TestLookupNode(t *testing.T) {
	obj, arm, armB, unnamed := scene3d.NewNode("rig"), scene3d.NewNode("arm"), scene3d.NewNode("arm"), scene3d.NewNode("")
	hand := scene3d.NewNode("hand")
	doc := &gltf.Document{Nodes: []gltf.Node{{Name: "arm"}, {Name: "arm"}, {Name: ""}, {Name: "hand"}, {Name: "skipped"}}}
	s := &Scene{Built: &scenemodel.Built{Models: map[string]*scenemodel.Model{
		"rig": {Doc: doc, Nodes: []*scene3d.Node{arm, armB, unnamed, hand, nil}},
	}}}
	s.Built.Objects = map[string]*scene3d.Node{"rig": obj, "rig/hand": nil}
	for _, tc := range []struct {
		id      string
		want    *scene3d.Node
		model   bool
		problem string // a substring of Problem, or of Fix after "fix:"
	}{
		{id: "rig", want: obj},
		{id: "rig/hand", want: hand, model: true},
		{id: "rig/#1", want: armB, model: true},
		{id: "rig/#2", want: unnamed, model: true},
		{id: "rig/arm", problem: `2 glTF nodes of "rig"'s model are named "arm"`},
		{id: "rig/arm", problem: "fix:name one by its index: rig/#0, rig/#1"},
		{id: "rig/skipped", problem: "was not built"},
		{id: "rig/#9", problem: "has no glTF node #9"},
		{id: "rig/hnad", problem: `fix:the nearest node is "rig/hand"`},
		{id: "nobody/hand"},
	} {
		r := s.LookupNode(tc.id)
		n, model, ok := s.ResolveNode(tc.id)
		if n != tc.want || ok != (tc.want != nil) || model != tc.model {
			t.Errorf("ResolveNode(%q) = %v, %v, %v; want %v, model %v", tc.id, n, model, ok, tc.want, tc.model)
		}
		if fix, isFix := strings.CutPrefix(tc.problem, "fix:"); isFix {
			if !strings.Contains(r.Fix, fix) {
				t.Errorf("LookupNode(%q).Fix = %q, want %q in it", tc.id, r.Fix, fix)
			}
		} else if tc.problem != "" && !strings.Contains(r.Problem, tc.problem) {
			t.Errorf("LookupNode(%q).Problem = %q, want %q in it", tc.id, r.Problem, tc.problem)
		}
	}
	if got := scenecore5.ModelNodeIDs("rig", s.Built.Models["rig"], false); strings.Join(got, ",") != "rig/#0,rig/#1,rig/#2,rig/hand" {
		t.Errorf("ModelNodeIDs = %v", got)
	}
}
