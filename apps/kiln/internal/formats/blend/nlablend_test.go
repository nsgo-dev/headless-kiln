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

// TestMutedCurvesMatchBlender evaluates the muted curve fixture (sceneimport/testdata/gen/make_muted_fixtures.py) at each frame Blender recorded and compares every object's location, rotation and scale and every bone's location: a muted curve of an active action, a strip or a strip's own influence or time leaves the value set by hand, one of a quaternion its component, and a muted driver leaves its property to the animation.
func TestMutedCurvesMatchBlender(t *testing.T) {
	const name = "testdata/deform/actions/mutedeval_b52"
	var g map[string]map[string]struct {
		Loc, Rot, Scale []float64
		Bones           map[string][]float64
	}
	raw, err := os.ReadFile(name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, fs := range sortedKeys(g) {
		frame, _ := strconv.ParseFloat(fs, 64)
		st := sc.Evaluate(frame)
		for _, o := range sc.Objects {
			want, ok := g[fs][o.Name]
			if !ok {
				t.Fatalf("Blender recorded no %s", o.Name)
			}
			tr := st.Objects[o].Transform
			rot := tr.Euler[:]
			if tr.RotMode == 0 {
				rot = tr.Quat[:]
			}
			near := func(what string, got, want []float64) {
				checked++
				for i := range want {
					if math.Abs(got[i]-want[i]) > 1e-5 {
						t.Errorf("%s at %s: %s %v, Blender %v", o.Name, fs, what, got, want)
						return
					}
				}
			}
			near("location", tr.Loc[:], want.Loc)
			near("rotation", rot, want.Rot)
			near("scale", tr.Scale[:], want.Scale)
			for b, loc := range want.Bones {
				p := st.Objects[o].Pose[b]
				near(b+" location", p.Loc[:], loc)
			}
		}
	}
	if checked < 200 {
		t.Errorf("only %d values checked", checked)
	}
}
