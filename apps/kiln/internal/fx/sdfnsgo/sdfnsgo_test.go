package sdfnsgo

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
)

// boxCentre and boxHalf place the test box, whose exact signed distance fills testVolume.
var (
	boxCentre = [3]float64{0.1, 0, -0.1}
	boxHalf   = [3]float64{0.4, 0.25, 0.3}
)

func boxDistance(p [3]float64) float64 {
	var q [3]float64
	var outside, inside float64
	for a := range 3 {
		q[a] = math.Abs(p[a]-boxCentre[a]) - boxHalf[a]
		outside += max(q[a], 0) * max(q[a], 0)
	}
	inside = min(max(q[0], q[1], q[2]), 0)
	return math.Sqrt(outside) + inside
}

// testVolume samples the box at the centres of cubic voxels of 1/16 m, with a margin of three voxels, as kiln sdfbake lays a volume out.
func testVolume() *Volume {
	const voxel = 1.0 / 16
	v := &Volume{}
	for a := range 3 {
		v.MeshMin[a], v.MeshMax[a] = boxCentre[a]-boxHalf[a], boxCentre[a]+boxHalf[a]
		v.Dims[a] = int(math.Ceil(2*boxHalf[a]/voxel)) + 6
		mid := boxCentre[a]
		v.Min[a], v.Max[a] = mid-float64(v.Dims[a])*voxel/2, mid+float64(v.Dims[a])*voxel/2
	}
	v.Distances = make([]float32, v.Dims[0]*v.Dims[1]*v.Dims[2])
	for k := range v.Dims[2] {
		for j := range v.Dims[1] {
			for i := range v.Dims[0] {
				v.Distances[i+v.Dims[0]*(j+v.Dims[1]*k)] = float32(boxDistance([3]float64{v.centre(0, i), v.centre(1, j), v.centre(2, k)}))
			}
		}
	}
	return v
}

func parsed(t *testing.T, v *Volume) (particles.Emitter3DConfig, []byte) {
	t.Helper()
	cfg, err := Emitter(v)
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
	if len(back.Colliders) != 1 || back.Colliders[0].Kind != particles.Collider3DSDF || back.Colliders[0].SDF == nil {
		t.Fatalf("colliders = %+v", back.Colliders)
	}
	return back, data
}

func vec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

// trilinear interpolates v between its voxel centres, as a reference for NSGo Game's sampler.
func trilinear(v *Volume, p [3]float64) float64 {
	var i0 [3]int
	var w [3]float64
	for a := range 3 {
		u := (p[a]-v.Min[a])/(v.Max[a]-v.Min[a])*float64(v.Dims[a]) - 0.5
		i0[a] = min(max(int(math.Floor(u)), 0), v.Dims[a]-2)
		w[a] = u - float64(i0[a])
	}
	var out float64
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
		out += wt * float64(v.Distances[idx[0]+v.Dims[0]*(idx[1]+v.Dims[1]*idx[2])])
	}
	return out
}

// TestGridMatchesKilnVolume parses the file with NSGo Game and samples its SDFGrid3D: at every node it is the voxel's distance, and anywhere between it is the trilinear blend of Kiln's volume.
func TestGridMatchesKilnVolume(t *testing.T) {
	v := testVolume()
	cfg, _ := parsed(t, v)
	g := cfg.Colliders[0].SDF
	if g.SizeX != v.Dims[0] || g.SizeY != v.Dims[1] || g.SizeZ != v.Dims[2] {
		t.Fatalf("grid is %dx%dx%d, want %v", g.SizeX, g.SizeY, g.SizeZ, v.Dims)
	}
	n := v.Dims
	for k := range n[2] {
		for j := range n[1] {
			for i := range n[0] {
				idx := i + n[0]*(j+n[1]*k)
				if g.Distances[idx] != v.Distances[idx] {
					t.Fatalf("node %d,%d,%d stores %v, want %v", i, j, k, g.Distances[idx], v.Distances[idx])
				}
				c := [3]float64{v.centre(0, i), v.centre(1, j), v.centre(2, k)}
				if d, ok := g.Sample(vec3(c)); !ok || math.Abs(float64(d)-boxDistance(c)) > 1e-5 {
					t.Fatalf("node %d,%d,%d at %v samples %v (%v), the box is %v away", i, j, k, c, d, ok, boxDistance(c))
				}
			}
		}
	}
	rng := rand.New(rand.NewPCG(5, 6))
	for range 2000 {
		var p [3]float64
		for a := range 3 {
			p[a] = v.centre(a, 0) + rng.Float64()*(v.centre(a, n[a]-1)-v.centre(a, 0))
		}
		if d, ok := g.Sample(vec3(p)); !ok || math.Abs(float64(d)-trilinear(v, p)) > 1e-5 {
			t.Fatalf("at %v NSGo Game samples %v (%v), Kiln's volume interpolates to %v", p, d, ok, trilinear(v, p))
		}
	}
	if _, ok := g.Sample(vec3([3]float64{v.Min[0] + 1e-3, 0, 0})); ok {
		t.Error("sampled outside the first voxel centre")
	}
}

// TestParticlesLandOnMesh steps NSGo Game's own emitter from the file: particles dropped over the box land on its top and stay there, none sinks into it, and two runs agree.
func TestParticlesLandOnMesh(t *testing.T) {
	v := testVolume()
	cfg, data := parsed(t, v)
	g := cfg.Colliders[0].SDF
	run := func() []particles.Particle3D {
		e := particles.NewEmitter3D(cfg)
		for range 150 {
			e.Step(time.Second / 60)
		}
		return e.Particles()
	}
	ps := run()
	if len(ps) < 100 {
		t.Fatalf("%d live particles after 2.5 s", len(ps))
	}
	top := float32(boxCentre[1] + boxHalf[1])
	// Particles fall the 0.2 m onto the box in 0.2 s, so every one a second old has landed.
	var landed, resting int
	for _, p := range ps {
		if d, ok := g.Sample(p.Position); ok && d < -1.0/64 {
			t.Errorf("particle at %v is %v m inside the box", p.Position, -d)
		}
		if p.Age > time.Second {
			landed++
			if math.Abs(float64(p.Position.Y-top)) < 1.0/16 && p.Velocity.Len() < 0.2 {
				resting++
			}
		}
	}
	t.Logf("%d of %d landed particles rest on the box", resting, landed)
	if landed < 50 || resting < landed*3/4 {
		t.Errorf("only %d of %d landed particles rest on the box's top", resting, landed)
	}
	again := run()
	for i := range ps {
		if i >= len(again) || ps[i].Position != again[i].Position || ps[i].Velocity != again[i].Velocity {
			t.Fatalf("particle %d differs between runs", i)
		}
	}
	data2, err := Encode(cfg)
	if err != nil || string(data2) != string(data) {
		t.Errorf("re-encoding the parsed emitter changes its bytes (err %v)", err)
	}
}

func TestEmitterRejects(t *testing.T) {
	if _, err := Emitter(&Volume{Dims: [3]int{4, 1, 4}, Max: [3]float64{1, 1, 1}, Distances: make([]float32, 16)}); err == nil {
		t.Error("a volume one voxel thick accepted")
	}
	if _, err := Emitter(&Volume{Dims: [3]int{2, 2, 2}, Max: [3]float64{1, 1, 1}, Distances: make([]float32, 7)}); err == nil {
		t.Error("a short distance list accepted")
	}
}

// TestMovedColliderMovesMesh moves the emitter and its collider 2 m along X, clear of where the grid was baked, and expects the particles to land on the moved box, read back from the file.
func TestMovedColliderMovesMesh(t *testing.T) {
	v := testVolume()
	cfg, err := Emitter(v)
	if err != nil {
		t.Fatal(err)
	}
	shift := math3d.Vec3{X: 2}
	cfg.Position = cfg.Position.Add(shift)
	cfg.Colliders[0].Position = shift
	data, err := Encode(cfg)
	if err != nil {
		t.Fatal(err)
	}
	back, err := particles.UnmarshalConfig3DYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	e := particles.NewEmitter3D(back)
	for range 150 {
		e.Step(time.Second / 60)
	}
	top := float32(boxCentre[1] + boxHalf[1])
	var landed, resting int
	for _, p := range e.Particles() {
		if p.Age > time.Second {
			landed++
			if math.Abs(float64(p.Position.Y-top)) < 1.0/16 && p.Velocity.Len() < 0.2 {
				resting++
			}
		}
	}
	if landed < 50 || resting < landed*3/4 {
		t.Errorf("only %d of %d landed particles rest on the moved box's top", resting, landed)
	}
}
