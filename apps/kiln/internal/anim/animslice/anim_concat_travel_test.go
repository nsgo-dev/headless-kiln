package animslice

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestAnimConcatCarriesTravel joins a rig's travelling clip to itself twice: the hips move on at the clip's speed through both seams instead of sliding back to the start, also under an armature turned upright and scaled, and -anchor none keeps the authored places.
func TestAnimConcatCarriesTravel(t *testing.T) {
	dir := t.TempDir()
	rig := func(armature bool) []byte {
		return amirrEditJSON(t, amirrBuildRiggedTestGLB(t, true), func(doc map[string]any) {
			nodes := doc["nodes"].([]any)
			nodes[0].(map[string]any)["translation"] = []float32{0, 0.9, 0.1}
			if armature {
				s := float32(math.Sqrt2 / 2)
				doc["nodes"] = append(nodes, map[string]any{"name": "Armature", "children": []int{0}, "rotation": []float32{-s, 0, 0, s}, "scale": []float32{0.01, 0.01, 0.01}})
				doc["scenes"].([]any)[0].(map[string]any)["nodes"] = []int{6, 5}
			}
		})
	}
	concat := func(name string, glb []byte, anchor string, clips ...string) ([]byte, AnimConcatReport) {
		out := filepath.Join(dir, name)
		rep, err := ConcatAnimGLB(acncWriteTempGLB(t, dir, "in.glb", glb), out, AnimConcatOptions{Clips: clips, BlendSec: 0.2, FPS: 30, Anchor: anchor})
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return data, rep
	}
	hipsX := func(glb []byte) []float32 {
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		ch := acncFindChannel(t, doc.Animations[animcore.FindClipIndex(doc, "montage")], 0, gltf.PathTranslation)
		var x []float32
		for i := 0; i < len(ch.Values); i += 3 {
			x = append(x, ch.Values[i])
		}
		return x
	}
	for _, armature := range []bool{false, true} {
		glb := rig(armature)
		out, rep := concat("travel.glb", glb, ConcatAnchorTravel, "dodge_left", "dodge_left", "dodge_left")
		x := hipsX(out)
		for i, v := range x {
			// The source clip moves its hips a unit a second along x.
			if want := float64(i) / 30; math.Abs(float64(v)-want) > 1e-3 {
				t.Fatalf("armature %v: frame %d has the hips at x=%g, want %g, moving on at the clip's speed", armature, i, v, want)
			}
		}
		if len(rep.Segments[0].Offset) != 0 || len(rep.Segments[2].Offset) != 3 {
			t.Errorf("armature %v: segments report offsets %v and %v, want none for the first and one for the last", armature, rep.Segments[0].Offset, rep.Segments[2].Offset)
		}
		plain, _ := concat("none.glb", glb, ConcatAnchorNone, "dodge_left", "dodge_left")
		if x := hipsX(plain); math.Abs(float64(x[len(x)-1])-1) > 1e-6 {
			t.Errorf("armature %v: -anchor none ends at x=%g, want the clip's own 1", armature, x[len(x)-1])
		}
	}

	// A clip in place has nothing to carry, so the result is the same file.
	glb := rig(false)
	a, _ := concat("a.glb", glb, ConcatAnchorTravel, "idle", "idle")
	b, _ := concat("b.glb", glb, ConcatAnchorNone, "idle", "idle")
	if !bytes.Equal(a, b) {
		t.Error("joining clips in place gives another file with -anchor travel than with none")
	}
}
