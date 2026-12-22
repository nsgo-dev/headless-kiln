package blendconstraint

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// golden is what testdata/gen/make_fixtures.py records: by frame, each object's world matrix and each pose bone's pose matrix, column by column.
type golden struct {
	Blender string `json:"blender"`
	Frames  map[string]map[string]struct {
		World []float64            `json:"world"`
		Pose  map[string][]float64 `json:"pose"`
	} `json:"frames"`
}

func loadFixture(t *testing.T, name string) (*blend.Scene, golden) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	// Files the fixture names, such as its Alembic cache, lie beside it.
	open := func(p string) ([]byte, error) {
		rel, ok := strings.CutPrefix(p, "//")
		if !ok {
			return nil, fmt.Errorf("%s is not relative to the .blend", p)
		}
		return os.ReadFile(filepath.Join("testdata", rel))
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: open})
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(js, &g); err != nil {
		t.Fatal(err)
	}
	return sc, g
}

func maxDiff(a blend.Mat4, b []float64) float64 {
	d := 0.0
	for i := range 16 {
		d = max(d, math.Abs(a[i]-b[i]))
	}
	return d
}

// approximated names the fixtures' owners whose constraints kiln approximates: the armatures whose IK TestIKReachesTarget checks instead, and a projection above the surface.
var approximated = map[string]bool{"bone_ik": true, "bone_ik_free": true, "shrinkwrap_project_3": true}

// TestSolveMatchesBlender evaluates each fixture's constraints at every frame and compares every object's world matrix and every pose bone's matrix with Blender's within 1e-4.
func TestSolveMatchesBlender(t *testing.T) {
	for _, name := range []string{"constraints_b52", "paths_b52", "tracking_b52"} {
		t.Run(name, func(t *testing.T) { matchBlender(t, name) })
	}
}

func matchBlender(t *testing.T, fixture string) {
	sc, g := loadFixture(t, fixture)
	st := Read(sc)
	for _, w := range st.Warnings {
		t.Logf("%s: %s", w.Target, w.Detail)
	}
	worst := map[string]float64{}
	for f := range len(g.Frames) {
		frame := f + 1
		want := g.Frames[itoa(frame)]
		pose := st.Solve(sc.Evaluate(float64(frame)))
		for _, o := range sc.Objects {
			w, ok := want[o.Name]
			if !ok || approximated[o.Name] {
				continue
			}
			worst[o.Name] = max(worst[o.Name], maxDiff(pose.World[o], w.World))
			for name, pm := range w.Pose {
				worst[o.Name+":"+name] = max(worst[o.Name+":"+name], maxDiff(pose.Bones[o][name], pm))
			}
		}
	}
	var names []string
	for n := range worst {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if worst[n] > 1e-4 {
			t.Errorf("%s: differs from Blender by up to %.6f", n, worst[n])
		}
	}
}

// TestIKReachesTarget checks that the IK chains of the fixture reach their targets at every frame they can: the tip's tail where Use Tail is on, its head where it is off, and that the pole turns the chain's root bone to face it.
func TestIKReachesTarget(t *testing.T) {
	sc, g := loadFixture(t, "constraints_b52")
	st := Read(sc)
	named := map[string]*blend.Object{}
	for _, o := range sc.Objects {
		named[o.Name] = o
	}
	reached := 0
	for f := 1; f <= len(g.Frames); f++ {
		pose := st.Solve(sc.Evaluate(float64(f)))
		for _, c := range []struct {
			rig, target string
			chain       []string
			tail        bool
		}{{"bone_ik", "bone_ik_t", []string{"mid", "tip"}, true}, {"bone_ik_free", "bone_ik_free_t", []string{"root", "mid", "tip"}, false}} {
			o := named[c.rig]
			inv := invert(pose.World[o])
			goal := translation(inv.Mul(pose.World[named[c.target]]))
			tip := pose.Bones[o]["tip"]
			end := translation(tip)
			if c.tail {
				end = transformPoint(tip, vec3{0, boneNamed(o, "tip").Length, 0})
			}
			// The chain reaches as far as its segments from head to head, and to the end, laid end to end.
			reach := 0.0
			for i, name := range c.chain {
				next := end
				if i+1 < len(c.chain) {
					next = translation(pose.Bones[o][c.chain[i+1]])
				}
				reach += next.sub(translation(pose.Bones[o][name])).length()
			}
			if goal.sub(translation(pose.Bones[o][c.chain[0]])).length() > reach-1e-3 {
				continue
			}
			reached++
			if d := end.sub(goal).length(); d > 1e-5 {
				t.Errorf("frame %d: %s's chain ends %g from its target", f, c.rig, d)
			}
		}
		// The root bone's X axis, turned by the pole angle about the chain's axis, faces the pole.
		o := named["bone_ik"]
		inv := invert(pose.World[o])
		root := pose.Bones[o]["mid"]
		axis := translation(inv.Mul(pose.World[named["bone_ik_t"]])).sub(translation(root)).normalized()
		flat := func(v vec3) vec3 { return v.sub(axis.scale(v.dot(axis))).normalized() }
		pole := flat(translation(inv.Mul(pose.World[named["bone_ik_pole"]])).sub(translation(root)))
		x := flat(normalized3(root).col(0))
		if a := math.Atan2(x.cross(pole).dot(axis), x.dot(pole)); math.Abs(a-0.4) > 1e-6 {
			t.Errorf("frame %d: the pole is %g radians from the root bone's X axis, want 0.4", f, a)
		}
	}
	if reached < 4 {
		t.Errorf("only %d chains could reach their targets", reached)
	}
}

func itoa(i int) string {
	return string(rune('0' + i))
}
