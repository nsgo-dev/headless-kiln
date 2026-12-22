package blend

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"
)

// instGolden is what testdata/gen/make_instance_fixtures.py records: each object's world matrix with the armature in rest pose and each instancing object's copies, column by column.
type instGolden struct {
	Objects map[string]struct {
		World         [16]float64 `json:"rest_world"`
		ShowInstancer bool        `json:"show_instancer"`
	} `json:"objects"`
	Instances map[string][]struct {
		Object string      `json:"object"`
		World  [16]float64 `json:"world"`
	} `json:"instances"`
}

// TestInstancingMatchesBlender reads the instancing fixture and holds every object's world transform, those parented to a vertex, to three vertices and relatively to a bone among them, in rest pose, and every copy of the objects instanced on vertices (aligned to their normals or not, with two tracking axes) and on faces (scaled by their size or not), to Blender's within 1e-5, and which instancing object is hidden in renders.
func TestInstancingMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/inst/inst_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g instGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	sc := readFixture(t, "inst/inst_b52")
	for _, w := range sc.Warnings {
		t.Errorf("warning: %+v", w)
	}
	same := func(a Mat4, b [16]float64) bool {
		for i := range a {
			if math.Abs(a[i]-b[i]) > 1e-5 {
				return false
			}
		}
		return true
	}
	byName := map[string]*Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	for name, want := range g.Objects {
		o := byName[name]
		if o == nil {
			t.Errorf("no object %s", name)
			continue
		}
		if !same(o.World, want.World) {
			t.Errorf("%s: world %v, want %v", name, o.World, want.World)
		}
	}
	for name, want := range g.Instances {
		o := byName[name]
		if o == nil {
			t.Errorf("no object %s", name)
			continue
		}
		if len(o.Duplis) != len(want) {
			t.Errorf("%s: %d copies, want %d", name, len(o.Duplis), len(want))
			continue
		}
		used := make([]bool, len(o.Duplis))
		for _, w := range want {
			k := slices.IndexFunc(o.Duplis, func(d Dupli) bool { return d.Object.Name == w.Object && same(d.World, w.World) })
			if k < 0 || used[k] {
				t.Errorf("%s: no copy of %s at %v", name, w.Object, w.World)
				continue
			}
			used[k] = true
			if d := o.Duplis[k].Object; d.InstancedBy != o {
				t.Errorf("%s: instanced by %v", d.Name, d.InstancedBy)
			}
		}
	}
	for _, o := range sc.Objects {
		if want := !g.Objects[o.Name].ShowInstancer && len(g.Instances[o.Name]) > 0; o.HideInstancer != want {
			t.Errorf("%s: instancing object hidden %v, want %v", o.Name, o.HideInstancer, want)
		}
	}
}

// TestTrackRotationMatchesBlender holds trackRotation, for a slanted direction and four pairs of track and up axes, to the rotations Blender 5.2's Vector.to_track_quat gives, column by column.
func TestTrackRotationMatchesBlender(t *testing.T) {
	for _, c := range []struct {
		track, up int
		want      [9]float64
	}{
		{1, 2, [9]float64{-0.857493, -0.514496, 0, 0.303046, -0.505076, 0.808122, -0.415775, 0.692959, 0.589015}},
		{3, 1, [9]float64{-0.303046, 0.505076, -0.808122, -0.415775, 0.692959, 0.589015, 0.857493, 0.514496, 0}},
		{2, 0, [9]float64{-0.415775, 0.692959, 0.589015, -0.857493, -0.514496, 0, 0.303046, -0.505076, 0.808122}},
		{5, 1, [9]float64{-0.857493, -0.514496, 0, -0.415775, 0.692959, 0.589015, -0.303046, 0.505076, -0.808122}},
	} {
		got := trackRotation([3]float64{0.3, -0.5, 0.8}, c.track, c.up)
		for col := range 3 {
			for row := range 3 {
				if math.Abs(got[col*4+row]-c.want[col*3+row]) > 1e-5 {
					t.Fatalf("track %d up %d: %v, want %v", c.track, c.up, got, c.want)
				}
			}
		}
	}
}
