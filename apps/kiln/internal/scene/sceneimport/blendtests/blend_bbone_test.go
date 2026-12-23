package blendtests

import (
	"os"
	"strconv"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendBBonesMatchBlender converts the B-Bone fixture, posed at its saved frame and in rest pose with its clips, and skins each mesh by its joints as the pose or each clip frame places them, comparing every vertex with where Blender 5.2 puts it: a chain of B-Bones with Automatic handles, a rest curve and keyed B-Bone values; a B-Bone between custom Tangent and Absolute handles that use their scale, ease and end roll; one between Relative handles. BBCurvedMesh's bone maps vertices along its curve, which kiln does not, and must be reported instead.
func TestConvertBlendBBonesMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/bones/bbones_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	golden := readBonesGolden(t, "bbones_b52")
	const curved = "BBCurvedMesh"
	check := func(doc *gltf.Document, frame string, what string) {
		t.Helper()
		if len(golden.Frames[frame]) < 4 {
			t.Fatalf("frame %s has %d meshes", frame, len(golden.Frames[frame]))
		}
		for name, want := range golden.Frames[frame] {
			if name == curved {
				continue
			}
			if gap, tol := vertexGap(skinnedPositions(doc, name), want); gap > tol {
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
	check(doc, strconv.Itoa(golden.Saved), "posed")
	reported := false
	for _, d := range rep.Dropped {
		if d.Kind == "skin" && d.Target == "BBCurved:F" {
			reported = true
		}
	}
	if !reported {
		t.Errorf("BBCurved:F's curved vertex mapping is not reported: %+v", rep.Dropped)
	}

	glb, _, err = sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) < 4 {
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
