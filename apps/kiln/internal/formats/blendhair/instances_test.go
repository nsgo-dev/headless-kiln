package blendhair

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// TestInstancesMatchBlender holds the copies the emitters of testdata/instances_b52.blend make at frames 0, 5, 7 and 12 to those testdata/gen/make_instances.py records Blender making: the same objects on the same particles, at world transforms within 1e-5. The emitters copy one object with and without its rotation, scale and location, one whose parent turns and scales it, and a collection one object at a time, whole, by counts and by counts that are all zero, which copy nothing. Picked, which picks its collection's objects at random, and Varied, whose particles have random sizes the cache does not keep, are left out. Turned, whose Show Emitter is off, hides itself in renders.
func TestInstancesMatchBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/instances_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	// Per emitter and frame, each copy's object, particle and world transform, by rows.
	var want map[string]map[string][][]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	want["Uncounted"] = map[string][][]any{"12": nil}
	// Picked picks its objects at random and Varied gives its particles random sizes, neither of which the file keeps.
	delete(want, "Picked")
	delete(want, "Varied")
	for _, frames := range want {
		if _, ok := frames["0"]; !ok {
			frames["0"] = nil
		}
	}
	data, err := os.ReadFile("testdata/instances_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc := readBlend(t, data)
	for name, frames := range want {
		o := object(t, sc, name)
		s := ReadSystem(o.Modifiers[0])
		if s == nil || s.Instancing == nil {
			t.Fatalf("%s: no instancing emitter read", name)
		}
		c, err := blendsim.Open(s.Cache, o.Name, blendsim.KindParticles, "", nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for fs, copies := range frames {
			f, _ := strconv.Atoi(fs)
			sh, err := s.Show(c, f)
			if err != nil {
				t.Errorf("%s frame %d: %v", name, f, err)
				continue
			}
			got := s.Instances(sh)
			if len(got) != len(copies) {
				t.Errorf("%s frame %d: %d copies, want %d", name, f, len(got), len(copies))
				continue
			}
			for k, w := range copies {
				var rows [16]float64
				for i := range rows {
					rows[i] = w[2+i].(float64)
				}
				m, g := polymesh.FromRows(rows), got[k]
				var worst float64
				for i := range m {
					worst = max(worst, math.Abs(g.World[i]-m[i]))
				}
				if g.Object.Name != w[0].(string) || g.Particle != int(w[1].(float64)) || worst > 1e-5 {
					t.Errorf("%s frame %d copy %d: %s on particle %d, %g off; want %s on particle %v", name, f, k, g.Object.Name, g.Particle, worst, w[0], w[1])
				}
			}
		}
	}
	if o := object(t, sc, "Turned"); !o.HideInstancer || object(t, sc, "Plain").HideInstancer {
		t.Errorf("Turned, whose Show Emitter is off (duplicator_visibility_flag %d), does not read as hidden in renders, or Plain, whose is on, does", o.Value.Int("duplicator_visibility_flag"))
	}
	if p := ReadSystem(object(t, sc, "Picked").Modifiers[0]); p.Instancing == nil || !p.Instancing.Random || len(p.Instancing.Objects) != 3 {
		t.Errorf("Picked does not read as picking its collection's three objects at random")
	}
}

// TestHairInstancesMatchBlender holds the copies the edited hair systems of testdata/hairinstances_b52.blend make to those testdata/gen/make_hair_instances.py records Blender making: the same objects on the same hairs, at world transforms within 1e-4. The hairs grow from a sphere shaded flat, one shaded smooth and a plane, every third root moved along its face, and copy one object with and without its rotation, scale and location, and a collection one object at a time and whole.
func TestHairInstancesMatchBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/hairinstances_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	// Per emitter, each copy's object, hair and world transform, by rows.
	var want map[string][][]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/hairinstances_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc := readBlend(t, data)
	for name, copies := range want {
		o := object(t, sc, name)
		s := ReadSystem(o.Modifiers[0])
		if s == nil || s.Instancing == nil || !s.Hair || !s.Edited {
			t.Fatalf("%s: no edited hair system rendered as objects read", name)
		}
		got, skipped := s.HairInstances(o.Mesh, o.World)
		if skipped > 0 || len(got) != len(copies) {
			t.Errorf("%s: %d copies with %d hairs left out, want %d", name, len(got), skipped, len(copies))
			continue
		}
		for k, w := range copies {
			var rows [16]float64
			for i := range rows {
				rows[i] = w[2+i].(float64)
			}
			m, g := polymesh.FromRows(rows), got[k]
			var worst float64
			for i := range m {
				worst = max(worst, math.Abs(g.World[i]-m[i]))
			}
			if g.Object.Name != w[0].(string) || g.Particle != int(w[1].(float64)) || worst > 1e-4 {
				t.Errorf("%s copy %d: %s on hair %d, %g off; want %s on hair %v", name, k, g.Object.Name, g.Particle, worst, w[0], w[1])
			}
		}
	}
}
