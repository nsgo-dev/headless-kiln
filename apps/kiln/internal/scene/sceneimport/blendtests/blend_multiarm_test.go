package blendtests

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendArmatureModifiersMatchBlender converts the fixture of meshes two Armature modifiers deform in turn, posed at its saved frame and in rest pose with its clips. MultiSplit, whose vertex groups split it between two armatures (one with a B-Bone), is one skin over both armatures' joints and must land every vertex where Blender 5.2 puts it. MultiOverlap, whose middle both armatures weigh, and MultiTwice, whose modifiers name one armature twice, cannot be one skin and must be reported.
func TestConvertBlendArmatureModifiersMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/bones/multiarm_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	golden := readBonesGolden(t, "multiarm_b52")
	check := func(doc *gltf.Document, frame string, what string) {
		t.Helper()
		want := golden.Frames[frame]["MultiSplit"]
		if len(want) == 0 {
			t.Fatalf("frame %s has no MultiSplit", frame)
		}
		if gap, tol := vertexGap(skinnedPositions(doc, "MultiSplit"), want); gap > tol {
			t.Errorf("%s MultiSplit: a vertex is %g from Blender's, more than %g", what, gap, tol)
		}
	}

	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(doc, strconv.Itoa(golden.Saved), "posed")
	for target, says := range map[string]string{"MultiOverlap": "more than one of the armature modifiers", "MultiTwice": "applies twice over"} {
		reported := false
		for _, d := range rep.Dropped {
			if d.Kind == "skin" && d.Target == target && strings.Contains(d.Detail, says) {
				reported = true
			}
		}
		if !reported {
			t.Errorf("%s is not reported as %q: %+v", target, says, rep.Dropped)
		}
	}
	for _, d := range rep.Dropped {
		if d.Target == "MultiSplit" {
			t.Errorf("MultiSplit reported: %+v", d)
		}
	}

	glb, _, err = sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) < 2 {
		t.Fatalf("%d clips, want one per armature", len(doc.Animations))
	}
	for f := range golden.Frames {
		n, _ := strconv.Atoi(f)
		for i := range doc.Animations {
			doc.Animations[i].Apply(doc, float32(n)/24)
		}
		if err := doc.ComputeWorldMatrices(); err != nil {
			t.Fatal(err)
		}
		check(doc, f, "clip frame "+f)
	}
}
