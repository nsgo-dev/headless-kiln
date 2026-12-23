package blendtests

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendRestPositionMatchesBlender converts the fixture of the armature's Pose Position or Rest Position switch (testdata/gen/make_bones_fixtures.py restpos): RestRig, saved in Rest Position, poses none of its bones, keyed, posed or constrained, nor the box parented to one, and ToggleRig's data action keys the switch to Rest Position at frame 2 only. Posed at the saved frame and through the clips at every frame, each box lands within 1e-4 of where Blender 5.2 puts it; ToggleRig's bone keyed with CONSTANT curves is a STEP channel, and the one keyed with Bezier curves, which ramps over the frame before each switch, is reported.
func TestConvertBlendRestPositionMatchesBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/bones/restpos_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	golden := readBonesGolden(t, "restpos_b52")
	meshes := []string{"RestBox", "RestChild", "TogBox"}
	check := func(doc *gltf.Document, frame, what string) {
		t.Helper()
		for _, name := range meshes {
			if gap, _ := vertexGap(skinnedPositions(doc, name), golden.Frames[frame][name]); gap > 1e-4 {
				t.Errorf("%s %s: a vertex is %g from Blender's, more than 1e-4", what, name, gap)
			}
		}
	}

	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range sc.Objects {
		if o.Armature == nil {
			continue
		}
		if got, want := o.Armature.RestPosition, o.Name == "RestRig"; got != want {
			t.Errorf("%s: RestPosition is %v, want %v", o.Name, got, want)
		}
		for f := 1; f <= 4; f++ {
			if got, want := o.RestPositionAt(float64(f)), o.Name == "RestRig" || f == 2; got != want {
				t.Errorf("%s frame %d: RestPositionAt is %v, want %v", o.Name, f, got, want)
			}
		}
	}

	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(doc, strconv.Itoa(golden.Saved), "posed")

	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ramped := false
	for _, d := range rep.Dropped {
		if strings.Contains(d.Detail, "pose_position") {
			t.Errorf("the keyed switch is reported: %+v", d)
		}
		if d.Target == "ToggleRig" && strings.Contains(d.Detail, "Rest Position switch changes at frame 2, 3") {
			ramped = true
			if !strings.Contains(d.Detail, "TogLo") || strings.Contains(d.Detail, "TogHi") {
				t.Errorf("the ramped bones are not TogLo alone: %+v", d)
			}
		}
	}
	if !ramped {
		t.Errorf("the switch over TogLo's interpolated keys is not reported: %+v", rep.Dropped)
	}
	doc, err = gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) == 0 {
		t.Fatal("no clips")
	}
	interp := map[string]gltf.Interpolation{}
	for _, a := range doc.Animations {
		for _, ch := range a.Channels {
			if ch.Path == gltf.PathRotation {
				interp[doc.Nodes[ch.TargetNode].Name] = ch.Interpolation
			}
		}
	}
	if interp["TogHi"] != gltf.InterpolationStep || interp["TogLo"] != gltf.InterpolationLinear {
		t.Errorf("rotation interpolation of TogHi %q and TogLo %q, want STEP and LINEAR", interp["TogHi"], interp["TogLo"])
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
