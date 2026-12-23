package blendtests

import (
	"math"
	"os"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendSteppedCurvesMatchBlender converts the step fixture (testdata/gen/make_step_fixtures.py) and holds every channel Blender's glTF exporter writes for it to kiln's: the same interpolation, STEP where every curve of the path is CONSTANT (a bone's unkeyed paths among them) or holds one value and LINEAR where any is not, and the same values at every frame and half-frame.
func TestConvertBlendSteppedCurvesMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/step_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + "deform/step_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := gltf.Load(ref, nil)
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
	gc, wc := index(got), index(want)
	if len(wc) != 16 {
		t.Fatalf("Blender's export has %d channels, want 16", len(wc))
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
		for f := 1.0; f <= 9; f += 0.5 {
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
