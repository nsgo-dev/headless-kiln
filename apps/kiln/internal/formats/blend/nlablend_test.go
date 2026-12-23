package blend

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"testing"
)

// TestNLABlendMatchesBlender evaluates the NLA blending fixture (testdata/gen/make_nlablend_fixtures.py) at each frame Blender recorded and compares every value it animates: strips and active actions at partial influence in each blend mode, over locations, scales, each kind of rotation, delta transforms, custom properties, pose bones and shape keys, strips that blend in and out, animate their influence or time, and gaps where nothing plays.
func TestNLABlendMatchesBlender(t *testing.T) {
	type values struct {
		Loc, Scale, Dloc, Dscale, Rot []float64
		P                             float64
		Bones                         map[string]struct{ Loc, Quat, Scale []float64 }
		Keys                          map[string]float64
	}
	var g struct {
		Frames map[string]map[string]values
	}
	raw, err := os.ReadFile("testdata/deform/nlablend_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/deform/nlablend_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range sc.Warnings {
		if w.Kind == "animation" {
			t.Errorf("reported: %+v", w)
		}
	}
	worst, worstAt := 0.0, ""
	near := func(what string, got, want []float64) {
		for i := range want {
			if i >= len(got) {
				t.Errorf("%s: %v, want %v", what, got, want)
				return
			}
			d := math.Abs(got[i] - want[i])
			if d > worst {
				worst, worstAt = d, what
			}
			if d > 1e-5 {
				t.Errorf("%s: %v, want %v", what, got, want)
				return
			}
		}
	}
	for _, fs := range sortedKeys(g.Frames) {
		frame, _ := strconv.ParseFloat(fs, 64)
		st := sc.Evaluate(frame)
		for _, o := range sc.Objects {
			want, ok := g.Frames[fs][o.Name]
			if !ok {
				continue
			}
			os := st.Objects[o]
			at := func(what string) string { return fmt.Sprintf("%s at %s: %s", o.Name, fs, what) }
			tr := os.Transform
			near(at("location"), tr.Loc[:], want.Loc)
			near(at("scale"), tr.Scale[:], want.Scale)
			near(at("delta location"), tr.DLoc[:], want.Dloc)
			near(at("delta scale"), tr.DScale[:], want.Dscale)
			rot := tr.Euler[:]
			switch {
			case tr.RotMode == 0:
				rot = tr.Quat[:]
			case tr.RotMode == -1:
				rot = tr.AxisAngle[:]
			}
			near(at("rotation"), rot, want.Rot)
			if o.Mesh == nil && o.Armature == nil {
				near(at("p"), []float64{os.Props["p"]}, []float64{want.P})
			}
			for name, b := range want.Bones {
				p := os.Pose[name]
				near(at(name+" location"), p.Loc[:], b.Loc)
				near(at(name+" rotation"), p.Quat[:], b.Quat)
				near(at(name+" scale"), p.Scale[:], b.Scale)
			}
			for name, v := range want.Keys {
				near(at(name), []float64{os.Keys[name]}, []float64{v})
			}
		}
	}
	t.Logf("largest error %.2g (%s)", worst, worstAt)
}
