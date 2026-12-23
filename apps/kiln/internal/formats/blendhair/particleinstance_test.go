package blendhair

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestParticleInstanceMatchesBlender evaluates the Particle Instance modifiers of testdata/particleinstance_b52.blend at frames 0, 5, 7 and 12 and holds the meshes to those testdata/gen/make_particle_instance.py records Blender evaluating, vertex by vertex within 1e-5: copies in world and local space, scaled by the particles' sizes, along each axis, onto a second particle system, and onto living particles only, and a modifier that copies onto no particles of the system's own, which leaves the mesh as it is. The modifiers that copy onto unborn particles return an error at the frames where some are unborn, as do those that pick particles at random, copy along paths or write an index layer, at every frame.
func TestParticleInstanceMatchesBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/particleinstance_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	// Per object and frame, the evaluated mesh's vertex positions, three numbers each.
	var want map[string]map[string][]float64
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/particleinstance_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc := readBlend(t, data)
	refused := map[string]string{"Amount": "at random", "Path": "along particle paths", "Indexed": "index or random value layers"}
	for name, frames := range want {
		o := object(t, sc, name)
		md := o.Modifiers[0]
		for fs, pos := range frames {
			f, _ := strconv.Atoi(fs)
			at := *sc
			at.Frame = float64(f)
			md.Scene = &at
			got, err := particleInstance(o, o.Mesh, md)
			wantErr := refused[name]
			// Before frame 12 some of the six particles are still unborn, which every modifier but AliveOnly's and NoParents' copies onto.
			if wantErr == "" && f < 12 && name != "AliveOnly" && name != "NoParents" {
				wantErr = "unborn or dead"
			}
			if wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), wantErr) {
					t.Errorf("%s frame %d: error %v, want one about %s", name, f, err, wantErr)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s frame %d: %v", name, f, err)
				continue
			}
			if len(got.Positions)*3 != len(pos) {
				t.Errorf("%s frame %d: %d vertices, want %d", name, f, len(got.Positions), len(pos)/3)
				continue
			}
			var worst float64
			for v, p := range got.Positions {
				for c := range 3 {
					worst = max(worst, math.Abs(float64(p[c])-pos[3*v+c]))
				}
			}
			if worst > 1e-5 {
				t.Errorf("%s frame %d: vertices %g off Blender's", name, f, worst)
			}
		}
	}
}
