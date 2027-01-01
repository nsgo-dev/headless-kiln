package sceneboids

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// liquidDamScene is a closed 1 m box with a liquid column against its -x wall and, optionally, a box obstacle on the floor.
func liquidDamScene(t *testing.T, obstacle bool) *sceneclothedit1.Scene {
	t.Helper()
	objects := `      - id: domain
        "y": 0.5
        mesh: box
      - id: liquid
        x: -0.3
        "y": 0.35
        scaleX: 0.4
        scaleY: 0.7
        scaleZ: 1
        mesh: box
`
	if obstacle {
		objects += `      - id: rock
        x: 0.25
        "y": 0.15
        scaleX: 0.3
        scaleY: 0.3
        scaleZ: 0.3
        mesh: box
`
	}
	return loadRigidScene(t, objects)
}

func liquidOpts(frames int) LiquidSimOptions {
	return LiquidSimOptions{
		Domain:         "domain*",
		Liquid:         "liquid*",
		Inflow:         "inflow*",
		Obstacle:       "*",
		Resolution:     12,
		Frames:         frames,
		FPS:            DefaultLiquidFPS,
		Gravity:        [3]float64{0, -9.81, 0},
		ParticleRadius: DefaultLiquidParticleRadius,
		MeshScale:      1,
		MeshSmoothing:  DefaultLiquidMeshSmoothing,
		KeepParticles:  true,
	}
}

// surfaceHeightVariance is the variance over the domain's columns of the highest particle in each, the unevenness of the liquid's top.
func surfaceHeightVariance(ps []LiquidParticle, cols int) float64 {
	top := make([]float64, cols*cols)
	for i := range top {
		top[i] = math.NaN()
	}
	for _, p := range ps {
		i := min(max(int((float64(p.Pos[0])+0.5)*float64(cols)), 0), cols-1)
		k := min(max(int((float64(p.Pos[2])+0.5)*float64(cols)), 0), cols-1)
		c := i + cols*k
		if math.IsNaN(top[c]) || float64(p.Pos[1]) > top[c] {
			top[c] = float64(p.Pos[1])
		}
	}
	var sum, n float64
	for _, v := range top {
		if math.IsNaN(v) {
			v = 0
		}
		sum += v
		n++
	}
	mean := sum / n
	var vr float64
	for _, v := range top {
		if math.IsNaN(v) {
			v = 0
		}
		vr += (v - mean) * (v - mean)
	}
	return vr / n
}

func TestLiquidConservesMassAndSettles(t *testing.T) {
	res, err := BakeLiquid(liquidDamScene(t, false), liquidOpts(40))
	if err != nil {
		t.Fatal(err)
	}
	st := res.Stats
	if len(st.PerFrame) != 40 || len(res.Particles) != 40 {
		t.Fatalf("baked %d frames and %d particle frames, want 40", len(st.PerFrame), len(res.Particles))
	}
	n0 := st.PerFrame[0].Particles
	if n0 == 0 {
		t.Fatal("no particles seeded")
	}
	for _, f := range st.PerFrame {
		if f.Particles != n0 {
			t.Fatalf("frame %d has %d particles, want %d in a closed box", f.Frame, f.Particles, n0)
		}
		if f.Triangles == 0 {
			t.Fatalf("frame %d has no surface", f.Frame)
		}
	}
	v0, v1 := st.PerFrame[0].Volume, st.PerFrame[len(st.PerFrame)-1].Volume
	want := 0.4 * 0.7 * 1.0
	if math.Abs(v0-want) > 0.2*want {
		t.Fatalf("frame 0 surface volume %.4f, want %.4f within 20%%", v0, want)
	}
	if math.Abs(v1-v0) > 0.1*v0 {
		t.Fatalf("surface volume drifted from %.4f to %.4f", v0, v1)
	}
	var0 := surfaceHeightVariance(res.Particles[0], 12)
	var1 := surfaceHeightVariance(res.Particles[len(res.Particles)-1], 12)
	if var1 > 0.25*var0 {
		t.Fatalf("surface height variance %.5f -> %.5f, want the liquid to level out", var0, var1)
	}
}

func TestLiquidDoesNotPenetrateObstacles(t *testing.T) {
	res, err := BakeLiquid(liquidDamScene(t, true), liquidOpts(24))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(res.Stats.Obstacles, ","); got != "rock" {
		t.Fatalf("obstacles %q, want rock", got)
	}
	h := res.Stats.CellSize
	// The rock spans x 0.1..0.4, y 0..0.3, z -0.15..0.15; particles keep a twentieth of a cell off it.
	tol := 0.01 * h
	hit := 0
	for f, ps := range res.Particles {
		for _, p := range ps {
			x, y, z := float64(p.Pos[0]), float64(p.Pos[1]), float64(p.Pos[2])
			if x > 0.1+tol && x < 0.4-tol && y < 0.3-tol && z > -0.15+tol && z < 0.15-tol {
				t.Fatalf("frame %d: particle %v inside the rock", f, p.Pos)
			}
			if x > 0.05 && y < 0.3 {
				hit++
			}
		}
	}
	if hit == 0 {
		t.Fatal("the liquid never reached the rock")
	}
}

func TestLiquidIsDeterministic(t *testing.T) {
	opts := liquidOpts(6)
	opts.Seed = 7
	a, err := BakeLiquid(liquidDamScene(t, true), opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := BakeLiquid(liquidDamScene(t, true), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.GLB, b.GLB) {
		t.Fatal("same seed baked different GLBs")
	}
	opts.Seed = 8
	c, err := BakeLiquid(liquidDamScene(t, true), opts)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a.GLB, c.GLB) {
		t.Fatal("a different seed baked the same GLB")
	}
}

func TestLiquidInflowFillsAndStops(t *testing.T) {
	sc := loadRigidScene(t, `      - id: domain
        "y": 0.5
        mesh: box
      - id: inflow
        "y": 0.8
        scaleX: 0.2
        scaleY: 0.2
        scaleZ: 0.2
        mesh: sphere
`)
	opts := liquidOpts(16)
	opts.Velocity = [3]float64{0, -1, 0}
	opts.InflowFrames = 8
	res, err := BakeLiquid(sc, opts)
	if err != nil {
		t.Fatal(err)
	}
	pf := res.Stats.PerFrame
	if pf[0].Particles == 0 || pf[8].Particles <= pf[0].Particles {
		t.Fatalf("inflow emitted %d then %d particles, want growth", pf[0].Particles, pf[8].Particles)
	}
	if pf[15].Particles != pf[9].Particles {
		t.Fatalf("particles grew from %d to %d after the inflow stopped", pf[9].Particles, pf[15].Particles)
	}
}

func TestLiquidFlipbookClip(t *testing.T) {
	res, err := BakeLiquid(liquidDamScene(t, false), liquidOpts(5))
	if err != nil {
		t.Fatal(err)
	}
	idx, err := glbNodeIndices(res.GLB)
	if err != nil {
		t.Fatal(err)
	}
	for f := range 5 {
		if _, ok := idx[liquidFrameName("liquid", f)]; !ok {
			t.Fatalf("no node for frame %d in %v", f, idx)
		}
	}
}

func TestLiquidOptionErrors(t *testing.T) {
	sc := liquidDamScene(t, false)
	for name, mut := range map[string]func(*LiquidSimOptions){
		"no domain":   func(o *LiquidSimOptions) { o.Domain = "tank" },
		"no flow":     func(o *LiquidSimOptions) { o.Liquid = "water" },
		"bad glob":    func(o *LiquidSimOptions) { o.Obstacle = "[" },
		"resolution":  func(o *LiquidSimOptions) { o.Resolution = 4 },
		"mesh scale":  func(o *LiquidSimOptions) { o.MeshScale = 9 },
		"radius":      func(o *LiquidSimOptions) { o.ParticleRadius = 0 },
		"viscosity":   func(o *LiquidSimOptions) { o.Viscosity = -1 },
		"frames":      func(o *LiquidSimOptions) { o.Frames = 0 },
		"foam":        func(o *LiquidSimOptions) { o.Foam = -1 },
		"sheet":       func(o *LiquidSimOptions) { o.Sheet = []int{2} },
		"nan gravity": func(o *LiquidSimOptions) { o.Gravity[1] = math.NaN() },
	} {
		opts := liquidOpts(2)
		mut(&opts)
		if _, err := BakeLiquid(sc, opts); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
