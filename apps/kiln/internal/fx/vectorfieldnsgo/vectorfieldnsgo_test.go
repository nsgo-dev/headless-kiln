package vectorfieldnsgo

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/vectorfield"
)

// testField is a swirl about +Y in a light wind along +X and up, with some curl noise, on an uneven box and grid.
func testField(t *testing.T) (*vectorfield.Field, *vectorfield.Grid) {
	t.Helper()
	f := &vectorfield.Field{
		Wind:     vectorfield.Vec{0.3, 0.15, 0},
		Vortices: []vectorfield.Vortex{{Center: vectorfield.Vec{0.1, 0, 0.1}, Axis: vectorfield.Vec{0, 1, 0}, Strength: 1, Radius: 0.8}},
		Curl:     vectorfield.Curl{Strength: 0.2, Scale: 0.7, Octaves: 2, Seed: 3},
		Scale:    1,
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	return f, vectorfield.Sample(f, [3]int{11, 7, 9}, vectorfield.Vec{-1.5, -0.5, -1}, vectorfield.Vec{1.5, 0.7, 1.2})
}

func parsed(t *testing.T, g *vectorfield.Grid) (particles.Emitter3DConfig, []byte) {
	t.Helper()
	cfg, err := Emitter(g, g.MaxMagnitude(), DefaultTightness)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(cfg)
	if err != nil {
		t.Fatal(err)
	}
	back, err := particles.UnmarshalConfig3DYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Attractors) != 1 || back.Attractors[0].Kind != particles.Attractor3DVectorField || back.Attractors[0].VectorField == nil {
		t.Fatalf("attractors = %+v", back.Attractors)
	}
	return back, data
}

func near(a math3d.Vec3, b vectorfield.Vec, tol float64) bool {
	return math.Abs(float64(a.X)-b[0]) <= tol && math.Abs(float64(a.Y)-b[1]) <= tol && math.Abs(float64(a.Z)-b[2]) <= tol
}

// trilinear interpolates g between its cell centres, as a reference for NSGo Game's sampler.
func trilinear(g *vectorfield.Grid, p vectorfield.Vec) vectorfield.Vec {
	var i0 [3]int
	var w [3]float64
	for a := range 3 {
		u := (p[a]-g.Min[a])/(g.Max[a]-g.Min[a])*float64(g.Dims[a]) - 0.5
		i0[a] = min(max(int(math.Floor(u)), 0), g.Dims[a]-2)
		w[a] = u - float64(i0[a])
	}
	var out vectorfield.Vec
	for c := range 8 {
		wt := 1.0
		var idx [3]int
		for a := range 3 {
			if c>>a&1 == 1 {
				idx[a], wt = i0[a]+1, wt*w[a]
			} else {
				idx[a], wt = i0[a], wt*(1-w[a])
			}
		}
		v := g.Vel[g.Index(idx[0], idx[1], idx[2])]
		for a := range 3 {
			out[a] += wt * float64(v[a])
		}
	}
	return out
}

// TestFieldMatchesKilnSampler parses the file with NSGo Game and samples its VectorField3D: at every node it is Kiln's own field at that cell centre, and anywhere between it is the trilinear blend of Kiln's grid.
func TestFieldMatchesKilnSampler(t *testing.T) {
	f, g := testField(t)
	cfg, _ := parsed(t, g)
	vf := cfg.Attractors[0].VectorField
	if vf.SizeX != 11 || vf.SizeY != 7 || vf.SizeZ != 9 || len(vf.Vectors) != 11*7*9 {
		t.Fatalf("field is %dx%dx%d with %d vectors", vf.SizeX, vf.SizeY, vf.SizeZ, len(vf.Vectors))
	}
	lo, hi := g.Centre(0, 0, 0), g.Centre(10, 6, 8)
	if !near(vf.Min, lo, 1e-6) || !near(vf.Max, hi, 1e-6) {
		t.Fatalf("field box %v-%v, want the cell centres %v-%v", vf.Min, vf.Max, lo, hi)
	}
	tol := 2e-5 * g.MaxMagnitude()
	for k := range g.Dims[2] {
		for j := range g.Dims[1] {
			for i := range g.Dims[0] {
				c := g.Centre(i, j, k)
				if got := vf.Vectors[g.Index(i, j, k)]; got != (math3d.Vec3{X: g.Vel[g.Index(i, j, k)][0], Y: g.Vel[g.Index(i, j, k)][1], Z: g.Vel[g.Index(i, j, k)][2]}) {
					t.Fatalf("node %d,%d,%d stores %v, want %v", i, j, k, got, g.Vel[g.Index(i, j, k)])
				}
				got, ok := vf.Sample(vec3(c))
				if !ok || !near(got, f.At(c), tol) {
					t.Fatalf("node %d,%d,%d at %v samples %v (%v), Kiln's field is %v", i, j, k, c, got, ok, f.At(c))
				}
			}
		}
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		var p vectorfield.Vec
		for a := range 3 {
			p[a] = lo[a] + rng.Float64()*(hi[a]-lo[a])
		}
		got, ok := vf.Sample(vec3(p))
		if want := trilinear(g, p); !ok || !near(got, want, tol) {
			t.Fatalf("at %v NSGo Game samples %v (%v), Kiln's grid interpolates to %v", p, got, ok, want)
		}
	}
	// Outside the cell centres NSGo Game has no field: the outer half cell of Kiln's box is not covered.
	if _, ok := vf.Sample(vec3(vectorfield.Vec{g.Min[0] + 1e-3, 0, 0})); ok {
		t.Error("sampled outside the first cell centre")
	}
}

// TestParticlesFollowField steps NSGo Game's own emitter from the file and checks its particles move along the field, deterministically.
func TestParticlesFollowField(t *testing.T) {
	_, g := testField(t)
	cfg, data := parsed(t, g)
	if a := cfg.Attractors[0]; cfg.Drag != 0 || a.Strength != 1 || math.Abs(float64(a.Tightness)-(1-math.Exp(-DefaultTightness/60.0))) > 1e-7 || cfg.Simulation != "cpu" {
		t.Fatalf("drag %v, strength %v, tightness %v, simulation %q", cfg.Drag, a.Strength, a.Tightness, cfg.Simulation)
	}
	vf := cfg.Attractors[0].VectorField
	run := func() []particles.Particle3D {
		e := particles.NewEmitter3D(cfg)
		for range 150 {
			e.Step(time.Second / 60)
		}
		return e.Particles()
	}
	ps := run()
	if len(ps) < 50 {
		t.Fatalf("%d live particles after 2.5 s", len(ps))
	}
	var checked int
	var sumCos, sumRatio float64
	for _, p := range ps {
		v, ok := vf.Sample(p.Position)
		// Particles 0.75 s old have had three time constants to take up the flow.
		if !ok || p.Age < 750*time.Millisecond || v.Len() < 0.1 {
			continue
		}
		checked++
		cos := float64(p.Velocity.Dot(v) / (p.Velocity.Len() * v.Len()))
		if !(cos > 0) {
			t.Errorf("particle at %v moves %v against the field %v", p.Position, p.Velocity, v)
		}
		sumCos += cos
		sumRatio += float64(p.Velocity.Len() / v.Len())
	}
	if checked < 20 {
		t.Fatalf("only %d of %d particles are 0.75 s old inside the field", checked, len(ps))
	}
	t.Logf("%d of %d particles checked, mean cosine %.4f", checked, len(ps), sumCos/float64(checked))
	if mean := sumCos / float64(checked); mean < 0.9 {
		t.Errorf("mean cosine between particle velocity and field %.3f, want them aligned", mean)
	}
	// A tight attractor sets the velocity: particles move at about the field's speed, which an acceleration alone would overshoot.
	if mean := sumRatio / float64(checked); mean < 0.8 || mean > 1.2 {
		t.Errorf("mean particle speed %.3f of the field's, want about 1", mean)
	}
	again := run()
	if len(again) != len(ps) {
		t.Fatalf("second run has %d particles, first %d", len(again), len(ps))
	}
	for i := range ps {
		if ps[i].Position != again[i].Position || ps[i].Velocity != again[i].Velocity {
			t.Fatalf("particle %d differs between runs", i)
		}
	}
	data2, err := Encode(cfg)
	if err != nil || string(data2) != string(data) {
		t.Errorf("re-encoding the parsed emitter changes its bytes (err %v)", err)
	}
}

func TestEmitterRejects(t *testing.T) {
	_, g := testField(t)
	if _, err := Emitter(g, 1, 0); err == nil {
		t.Error("tightness 0 accepted")
	}
	flat := &vectorfield.Grid{Dims: [3]int{4, 1, 4}, Min: vectorfield.Vec{0, 0, 0}, Max: vectorfield.Vec{1, 1, 1}, Vel: make([][3]float32, 16)}
	if _, err := Emitter(flat, 1, 1); err == nil {
		t.Error("a grid one cell thick accepted")
	}
}
