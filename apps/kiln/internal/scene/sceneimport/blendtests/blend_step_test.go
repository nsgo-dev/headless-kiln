package blendtests

import (
	"bytes"
	"math"
	"os"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendSteppedCurvesMatchBlender converts the step fixture (testdata/gen/make_step_fixtures.py) and holds every channel Blender's glTF exporter writes for it to kiln's (matchBlenderChannels): STEP where every curve of the path is CONSTANT, LINEAR where any is not, and a bone's unkeyed paths and paths whose keys hold one value cut to two keys.
func TestConvertBlendSteppedCurvesMatchBlender(t *testing.T) {
	matchBlenderChannels(t, "deform/step_b52", 16)
}

// TestConvertBlendOptimizedChannelsMatchBlender converts the optimize fixture (testdata/gen/make_optimize_fixtures.py), whose objects, bones and shape keys hold, nearly hold or move, and holds kiln's channels to those Blender's glTF exporter writes with Optimize Animation Size on (matchBlenderChannels): an object's unkeyed paths that hold left out, channels that hold within 1e-4 cut to their first and last keys, STEP when unkeyed or their two values are the same and LINEAR when they differ, shape keys LINEAR, and a one-frame action one key.
func TestConvertBlendOptimizedChannelsMatchBlender(t *testing.T) {
	matchBlenderChannels(t, "deform/optimize_b52", 21)
}

// TestConvertBlendFractionalRangesMatchBlender converts the fraction fixture (testdata/gen/make_fraction_fixtures.py), whose actions start or end between frames, by their keys or a manual frame range, one before frame 0, one with a single key and one with CONSTANT keys on and off whole frames, and holds kiln's channels to those of Blender's glTF export (matchBlenderChannels), which samples whole frames only. Blender's exporter writes no light animation in this mode, so the lamp's intensity is held to its power's two keys, 100 W at frame 1.5 and 400 W at 4.4, at frames 1 to 4.
func TestConvertBlendFractionalRangesMatchBlender(t *testing.T) {
	const name = "deform/actions/fraction_b52"
	matchBlenderChannels(t, name, 6)
	data, err := os.ReadFile(blendTestdata + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range doc.Animations {
		for _, p := range a.Pointers {
			found = true
			if a.Name != "LampPower" || len(p.Times) != 4 || len(p.Values) != 4 {
				t.Fatalf("clip %s has times %v and values %v, want the lamp's 4", a.Name, p.Times, p.Values)
			}
			for i := range p.Times {
				f := float64(i + 1)
				want := 1 + 3*max(0, f-1.5)/2.9
				if got := float64(p.Values[i] / p.Values[0]); math.Abs(float64(p.Times[i])-f/24) > 1e-6 || math.Abs(got-want) > 1e-4 {
					t.Errorf("key %d at %g s is %g of the first, want %g at %g s", i, p.Times[i], got, want, f/24)
				}
			}
		}
	}
	if !found {
		t.Error("the lamp's power is not animated")
	}
}

// matchBlenderChannels converts the fixture <name>.blend and holds kiln's GLB to Blender's glTF export of it, <name>.glb, which has want channels: a GLB that validates, the same channels by animation, node and path, each with the same interpolation and key times and the same values, within 1e-4, at every frame and half-frame from 1 to 9 and to Blender's last key.
func matchBlenderChannels(t *testing.T, name string, want int) {
	t.Helper()
	data, err := os.ReadFile(blendTestdata + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + name + ".glb")
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep := gltfvalidate.Validate(glb, name, gltfvalidate.Options{}); rep.Issues.NumErrors != 0 || rep.Issues.NumWarnings != 0 {
		var text bytes.Buffer
		gltfvalidate.WriteText(&text, rep)
		t.Errorf("kiln's GLB does not validate:\n%s", text.String())
	}
	got, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantDoc, err := gltf.Load(ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	type key struct {
		anim, node string
		path       gltf.TargetPath
	}
	index := func(doc *gltf.Document) map[key]*gltf.AnimationChannel {
		out := map[key]*gltf.AnimationChannel{}
		for ai := range doc.Animations {
			a := &doc.Animations[ai]
			for ci := range a.Channels {
				c := &a.Channels[ci]
				if c.TargetNode >= 0 {
					out[key{a.Name, doc.Nodes[c.TargetNode].Name, c.Path}] = c
				}
			}
		}
		return out
	}
	gc, wc := index(got), index(wantDoc)
	if len(wc) != want {
		t.Fatalf("Blender's export has %d channels, want %d", len(wc), want)
	}
	for k := range gc {
		if wc[k] == nil {
			t.Errorf("%v: kiln writes a channel Blender leaves out", k)
		}
	}
	for k, w := range wc {
		g := gc[k]
		if g == nil {
			t.Errorf("%v: kiln writes no channel", k)
			continue
		}
		if g.Interpolation != w.Interpolation {
			t.Errorf("%v: interpolation %s, Blender %s", k, g.Interpolation, w.Interpolation)
		}
		if len(g.Times) != len(w.Times) {
			t.Errorf("%v: %d keys, Blender %d", k, len(g.Times), len(w.Times))
		} else {
			for i := range g.Times {
				if math.Abs(float64(g.Times[i]-w.Times[i])) > 1e-6 {
					t.Errorf("%v: key %d at %g s, Blender %g s", k, i, g.Times[i], w.Times[i])
					break
				}
			}
		}
		last := 9.0
		if n := len(w.Times); n > 0 {
			last = max(last, math.Round(float64(w.Times[n-1])*24))
		}
		for f := 1.0; f <= last; f += 0.5 {
			at := float32(f / 24)
			gs, ws := g.Sample(at), w.Sample(at)
			var d float64
			switch k.path {
			case gltf.PathTranslation:
				d = vecDiff(gs.Translation, ws.Translation)
			case gltf.PathScale:
				d = vecDiff(gs.Scale, ws.Scale)
			case gltf.PathRotation:
				d = 1 - math.Abs(float64(gs.Rotation.Dot(ws.Rotation)))
			case gltf.PathWeights:
				if len(gs.Weights) != len(ws.Weights) {
					d = math.Inf(1)
					break
				}
				for i := range gs.Weights {
					d = math.Max(d, math.Abs(float64(gs.Weights[i]-ws.Weights[i])))
				}
			}
			if d > 1e-4 {
				t.Errorf("%v at frame %g: kiln %+v, Blender %+v", k, f, gs, ws)
				break
			}
		}
	}
}

func vecDiff(a, b math3d.Vec3) float64 {
	return math.Max(math.Abs(float64(a.X-b.X)), math.Max(math.Abs(float64(a.Y-b.Y)), math.Abs(float64(a.Z-b.Z))))
}

// TestConvertBlendBoneParentedActionsMatchBlender converts objects that hang from bones and have actions of their own (testdata/gen/make_boneaction_fixtures.py), a mesh under a parent inverse with a child, a light and a mesh hanging by relative parenting, and holds their channels, keyed below the bones' joints, to Blender's glTF export.
func TestConvertBlendBoneParentedActionsMatchBlender(t *testing.T) {
	matchBlenderChannels(t, "deform/actions/boneaction_b52", 10)
	data, err := os.ReadFile(blendTestdata + "deform/actions/boneaction_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		if d.Kind == "animation" {
			t.Errorf("reported %+v", d)
		}
	}
	if len(rep.ActiveClips) != 4 {
		t.Errorf("active clips %+v, want Wave, Recoil, Flicker and Swing", rep.ActiveClips)
	}
}

// TestConvertBlendActiveClipsAreClips converts a file one of whose active actions makes no clip, as its object hangs from one that is not imported: the action is reported and is no active clip, which a cutscene could not play.
func TestConvertBlendActiveClipsAreClips(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/actions/emptyclip_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Clips) != 1 || rep.Clips[0] != "Slide" || len(rep.ActiveClips) != 1 || rep.ActiveClips[0].Name != "Slide" {
		t.Errorf("clips %v, active clips %+v, want Slide alone", rep.Clips, rep.ActiveClips)
	}
	reported := false
	for _, d := range rep.Dropped {
		reported = reported || d.Kind == "animation" && d.Target == "Pin"
	}
	if !reported {
		t.Errorf("Pin's animation is not reported: %+v", rep.Dropped)
	}
}
