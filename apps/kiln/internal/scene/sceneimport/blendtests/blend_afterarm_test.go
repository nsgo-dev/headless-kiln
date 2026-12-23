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

// TestConvertBlendDeformAfterArmatureMatchesBlender converts the fixture of boxes an armature bends with a deform modifier after the Armature modifier (AfterCorrective, AfterDisplace), which Blender runs on the posed mesh, and one with a Smooth modifier before it (BeforeSmooth). In rest pose the first two keep their skin and are reported, and BeforeSmooth follows Blender 5.2 at every clip frame; posed at the saved frame, all three land every vertex where Blender puts it, the first two baked unskinned and reported.
func TestConvertBlendDeformAfterArmatureMatchesBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/bones/afterarm_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	golden := readBonesGolden(t, "afterarm_b52")
	after := []string{"AfterCorrective", "AfterDisplace"}
	reported := func(rep sceneimport.Report, target, says string) bool {
		for _, d := range rep.Dropped {
			if d.Kind == "modifier" && d.Target == target && strings.Contains(d.Detail, says) {
				return true
			}
		}
		return false
	}
	check := func(doc *gltf.Document, frame, what string, names ...string) {
		t.Helper()
		for _, name := range names {
			if gap, tol := vertexGap(skinnedPositions(doc, name), golden.Frames[frame][name]); gap > tol {
				t.Errorf("%s %s: a vertex is %g from Blender's, more than %g", what, name, gap, tol)
			}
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
	check(doc, strconv.Itoa(golden.Saved), "posed", append(after, "BeforeSmooth")...)
	for _, name := range after {
		if !reported(rep, name, "is baked") {
			t.Errorf("posed %s: the bake is not reported: %+v", name, rep.Dropped)
		}
	}

	glb, rep, err = sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range after {
		if !reported(rep, name, "comes after the Armature modifier") {
			t.Errorf("%s: the modifier after the Armature modifier is not reported: %+v", name, rep.Dropped)
		}
	}
	for _, d := range rep.Dropped {
		if d.Target == "BeforeSmooth" {
			t.Errorf("BeforeSmooth reported: %+v", d)
		}
	}
	doc, err = gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) == 0 {
		t.Fatal("no clips")
	}
	for f := range golden.Frames {
		n, _ := strconv.Atoi(f)
		for i := range doc.Animations {
			doc.Animations[i].Apply(doc, float32(n)/24)
		}
		if err := doc.ComputeWorldMatrices(); err != nil {
			t.Fatal(err)
		}
		check(doc, f, "clip frame "+f, "BeforeSmooth")
	}
}
