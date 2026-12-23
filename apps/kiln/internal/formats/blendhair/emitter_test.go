package blendhair

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
)

// TestShowMatchesBlender reads the baked emitters of testdata/particles_b52.blend at the frames testdata/gen/make_particles.py records and holds them to the particles Blender shows there: the particles alive, at the same places within 1e-5 and of the same size. Late starts and ends between frames; Ghosts shows its unborn and dead particles too, which the cache does not keep and kiln leaves out, and its cache ends each frame in entries of particle 0 at the origin, which Blender takes as that particle's place; and every cache ends in frames with no particle left.
func TestShowMatchesBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/particles_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	// Per emitter and frame, each particle's index, state, size and location.
	var want map[string]map[string][][]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/particles_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc := readBlend(t, data)
	for name, frames := range want {
		o := object(t, sc, name)
		s := ReadSystem(o.Modifiers[0])
		if s == nil || s.Hair {
			t.Fatalf("%s: no emitter read", name)
		}
		c, err := blendsim.Open(s.Cache, o.Name, blendsim.KindParticles, "", nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for fs, ps := range frames {
			f, _ := strconv.Atoi(fs)
			got, err := s.Show(c, f)
			if err != nil {
				t.Errorf("%s frame %d: %v", name, f, err)
				continue
			}
			var shown [][]any
			for _, p := range ps {
				if p[1].(string) == "ALIVE" {
					shown = append(shown, p)
				}
			}
			if len(got.Index) != len(shown) {
				t.Errorf("%s frame %d: %d particles shown, want %d", name, f, len(got.Index), len(shown))
				continue
			}
			for k, p := range shown {
				i, size := int(p[0].(float64)), p[2].(float64)
				loc := []float64{p[3].(float64), p[4].(float64), p[5].(float64)}
				g := got.Positions[k]
				if got.Index[k] != i || math.Abs(float64(got.Size[k])-size) > 1e-5 || math.Abs(float64(g[0])-loc[0]) > 1e-5 || math.Abs(float64(g[1])-loc[1]) > 1e-5 || math.Abs(float64(g[2])-loc[2]) > 1e-5 {
					t.Errorf("%s frame %d: particle %d of size %v at %v, want %d of size %v at %v", name, f, got.Index[k], got.Size[k], g, i, size, loc)
				}
			}
		}
	}
}

// TestReadEmitterSettings reads what the emitters of testdata/particles_b52.blend kiln does not show as Blender does are set to: unborn and dead particles shown, random lifetimes and sizes, particles rendered as objects, and a cache that is not baked.
func TestReadEmitterSettings(t *testing.T) {
	data, err := os.ReadFile("testdata/particles_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc := readBlend(t, data)
	if g := ReadSystem(object(t, sc, "Ghosts").Modifiers[0]); !g.ShowUnborn || !g.ShowDead {
		t.Errorf("Ghosts does not show unborn and dead particles")
	}
	drift := ReadSystem(object(t, sc, "Drift").Modifiers[0])
	if drift.RandomLifetime != 0.5 || drift.RandomSize != 0.5 {
		t.Errorf("Drift: random lifetime %v and size %v, want 0.5", drift.RandomLifetime, drift.RandomSize)
	}
	if rocks := ReadSystem(object(t, sc, "Rocks").Modifiers[0]); rocks.Render == RenderHalo {
		t.Errorf("Rocks renders as halos")
	}
	sparks := ReadSystem(object(t, sc, "Sparks").Modifiers[0])
	if sparks.Render != RenderHalo || sparks.Count != 20 || sparks.Start != 1 || sparks.End != 10 || sparks.Lifetime != 6 || math.Abs(sparks.Size-0.07) > 1e-6 {
		t.Errorf("Sparks: read %+v", sparks)
	}
	if c, err := blendsim.Open(ReadSystem(object(t, sc, "Live").Modifiers[0]).Cache, "Live", blendsim.KindParticles, "", nil); err == nil && c.Baked {
		t.Errorf("Live's cache reads as baked")
	}
}
