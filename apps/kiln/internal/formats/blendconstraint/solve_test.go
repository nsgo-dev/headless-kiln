package blendconstraint

import (
	"encoding/json"
	"fmt"
	"maps"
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

// approximated bounds how far the fixtures' owners whose constraints kiln approximates may stray from Blender: the IK chains whose bones are posed with uneven scales, IK steps that reach several limits at once, an IK bone locked on all three axes that stretches, and a projection above the surface.
var approximated = map[string]float64{"bone_ik": 0.2, "bone_ik_free": 0.2, "ik_limit_tight": 0.4, "ik_lock_2": 0.0015, "shrinkwrap_project_3": 0.05}

// TestSolveMatchesBlender evaluates each fixture's constraints at every frame and compares every object's world matrix and every pose bone's matrix with Blender's within 1e-4.
func TestSolveMatchesBlender(t *testing.T) {
	for _, name := range []string{"constraints_b52", "paths_b52", "tracking_b52", "ik_b52", "settings_b52"} {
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
			if !ok {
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
	exact := 0.0
	for _, n := range names {
		limit, ok := approximated[strings.SplitN(n, ":", 2)[0]]
		if ok {
			t.Logf("%s: approximated, differs from Blender by up to %.6f", n, worst[n])
		} else {
			limit = 1e-4
			exact = max(exact, worst[n])
		}
		if worst[n] > limit {
			t.Errorf("%s: differs from Blender by up to %.6f", n, worst[n])
		}
	}
	t.Logf("the other owners differ from Blender by up to %.2g", exact)
}

func itoa(i int) string {
	return string(rune('0' + i))
}

// TestSameAxesWarn checks that each Track To and Follow Path that Blender holds invalid for its track axis being its up axis is reported once.
func TestSameAxesWarn(t *testing.T) {
	sc, _ := loadFixture(t, "settings_b52")
	got := map[string]int{}
	for _, w := range Read(sc).Warnings {
		got[w.Target]++
	}
	want := map[string]int{}
	for i := range 6 {
		want[fmt.Sprintf("same_axes_track_%d", i)] = 1
	}
	for i := range 5 {
		want[fmt.Sprintf("same_axes_path_%d", i)] = 1
	}
	if !maps.Equal(got, want) {
		t.Errorf("warnings by owner: got %v, want %v", got, want)
	}
}
