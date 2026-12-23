package sceneimport

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// blendTestdata holds package blend's fixtures, which the .blend tests of package blendtests share too.
const blendTestdata = "../../formats/blend/testdata/"

// TestConvertBlendDriversMatchBlender imports the driver fixture in rest pose, at frame 0, and checks the driven location of Follower and the driven Frown shape key against the values Blender evaluated at frame 1, which frame 0 holds since the fixture keys nothing before it, that the expression outside the simple subset is reported, and that the clips report leaving the drivers out.
func TestConvertBlendDriversMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "driver_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(blendTestdata + "golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]struct {
		Frames []float64
		Values map[string][]float64
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	g := golden["driver_b52"]
	i := slices.Index(g.Frames, 1)
	if i < 0 {
		t.Fatal("the golden does not evaluate frame 1")
	}
	_, _, rep, bi, err := readBlend(data, fstest.MapFS{}, ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for o, n := range bi.nodes {
		switch o.Name {
		case "Follower":
			checked++
			if want := g.Values["Follower.location[0]"][i]; math.Abs(n.m[12]-want) > 1e-4 {
				t.Errorf("Follower at x %v, want %v", n.m[12], want)
			}
		case "Blob":
			checked++
			if w, want := bi.morphs[o].weights, g.Values["Frown.value"][i]; len(w) != 2 || math.Abs(w[1]-want) > 1e-4 {
				t.Errorf("Blob weights %v, want Frown %v", w, want)
			}
		}
	}
	if checked != 2 {
		t.Errorf("Follower or Blob missing")
	}
	var drops []string
	for _, d := range rep.Dropped {
		drops = append(drops, d.Kind+" "+d.Target+": "+d.Detail)
	}
	for _, want := range []string{`driver Driven: the driver of ["expr_python"]`, "animation Follower: its clips leave out the transforms its drivers set", "animation Blob: its clips leave out the shape key values its drivers set"} {
		if !slices.ContainsFunc(drops, func(d string) bool { return strings.HasPrefix(d, want) }) {
			t.Errorf("no report %q in\n%s", want, strings.Join(drops, "\n"))
		}
	}
}
