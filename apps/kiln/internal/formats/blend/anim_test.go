package blend

import (
	"math"
	"os"
	"testing"
)

// TestLayersSkipMutedTracks reads the pose fixtures, saved at frame 7, and checks what each object plays there: the rig the Lean strip, which starts at frame 3, under its active action Bend, without the muted Spin track above them; Spinner the Turn strip alone, without the muted Shift track.
func TestLayersSkipMutedTracks(t *testing.T) {
	for _, name := range []string{"pose_b42", "pose_b52"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("testdata/" + name + ".blend")
			if err != nil {
				t.Fatal(err)
			}
			sc, err := Read(data)
			if err != nil {
				t.Fatal(err)
			}
			if sc.Frame != 7 {
				t.Errorf("frame %v, want 7", sc.Frame)
			}
			type want struct {
				action string
				frame  float64
			}
			for obj, layers := range map[string][]want{
				"Rig":     {{"Lean", 5}, {"Bend", 7}},
				"Spinner": {{"Turn", 7}},
				"Stalk":   nil,
			} {
				var o *Object
				for _, x := range sc.Objects {
					if x.Name == obj {
						o = x
					}
				}
				if o == nil {
					t.Fatalf("object %s missing", obj)
				}
				got := o.Anim.Layers(sc.Frame)
				if len(got) != len(layers) {
					t.Errorf("%s: %d layers, want %d", obj, len(got), len(layers))
					continue
				}
				for i, l := range got {
					if l.Action.Name != layers[i].action || math.Abs(l.Frame-layers[i].frame) > 1e-9 || l.Blend != 0 || l.Influence != 1 {
						t.Errorf("%s layer %d: %s at frame %v (blend %d, influence %v), want %s at frame %v", obj, i, l.Action.Name, l.Frame, l.Blend, l.Influence, layers[i].action, layers[i].frame)
					}
				}
			}
		})
	}
}
