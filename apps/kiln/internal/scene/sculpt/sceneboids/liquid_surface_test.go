package sceneboids

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestLiquidSurfaceIsCalm meshes still water filling the floor of its domain to 0.4 m: seeded particles are jittered, and the surface must not show it.
func TestLiquidSurfaceIsCalm(t *testing.T) {
	sc := loadRigidScene(t, `      - id: domain
        "y": 0.5
        mesh: box
      - id: liquid
        "y": 0.2
        scaleY: 0.4
        mesh: box
`)
	o := liquidOpts(1)
	o.Resolution, o.MeshScale = 20, 2
	res, err := BakeLiquid(sc, o)
	if err != nil {
		t.Fatal(err)
	}
	if v := res.Stats.PerFrame[0].Volume; math.Abs(v-0.4) > 0.02 {
		t.Errorf("surface holds %.4f m³, want 0.4 within 5%%", v)
	}
	doc, err := gltf.Load(res.GLB, nil)
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range doc.Meshes[0].Primitives[0].Positions {
		// Away from the floor and the walls, where the surface turns.
		if p.Y > 0.3 && math.Abs(float64(p.X)) < 0.45 && math.Abs(float64(p.Z)) < 0.45 {
			lo, hi = min(lo, float64(p.Y)), max(hi, float64(p.Y))
		}
	}
	cell := res.Stats.CellSize
	t.Logf("surface from %.4f to %.4f m, %.3f cells", lo, hi, (hi-lo)/cell)
	if hi-lo > 0.25*cell || math.Abs((lo+hi)/2-0.4) > 0.25*cell {
		t.Errorf("still water lies between %.4f and %.4f m, want it level at 0.4 m within a quarter of a %.3f m cell", lo, hi, cell)
	}
}

// TestLiquidMovingObstaclePushes has water 0.3 m deep in a closed 2 m tank with a board across most of it that Pose drives along x from 0.5 to -0.5 at 1 m/s.
func TestLiquidMovingObstaclePushes(t *testing.T) {
	sc := loadRigidScene(t, `      - id: domain
        "y": 0.5
        scaleX: 2
        mesh: box
      - id: liquid
        "y": 0.15
        scaleX: 2
        scaleY: 0.3
        mesh: box
      - id: board
        x: 0.5
        "y": 0.3
        scaleX: 0.2
        scaleY: 0.6
        scaleZ: 0.9
        mesh: box
`)
	board := sc.Built.Objects["board"]
	rest := board.Local
	at := func(t float64) float64 { return 0.5 - min(t, 1) }
	o := liquidOpts(20)
	o.Resolution = 24
	o.Pose = func(t float64) {
		m := rest
		m.Pos.X = float32(at(t))
		board.SetLocal(m)
	}
	res, err := BakeLiquid(sc, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Stats.Moving) != 1 || res.Stats.Moving[0] != "board" {
		t.Fatalf("moving obstacles %v, want board", res.Stats.Moving)
	}
	last := len(res.Particles) - 1
	tol := 0.01 * res.Stats.CellSize
	for f, ps := range res.Particles {
		x := at(float64(f) / float64(o.FPS))
		for _, p := range ps {
			if v := math.Hypot(math.Hypot(float64(p.Vel[0]), float64(p.Vel[1])), float64(p.Vel[2])); v > 6 {
				t.Fatalf("frame %d: particle at %v flies at %.1f m/s from a board that moves at 1 m/s", f, p.Pos, v)
			}
			if math.Abs(float64(p.Pos[0])-x) < 0.1-tol && p.Pos[1] < float32(0.6-tol) && math.Abs(float64(p.Pos[2])) < 0.45-tol {
				t.Fatalf("frame %d: particle %v inside the board at x %.3f", f, p.Pos, x)
			}
		}
		if len(ps) != len(res.Particles[0]) {
			t.Fatalf("frame %d has %d particles, want %d", f, len(ps), len(res.Particles[0]))
		}
	}
	// The board sweeps the water ahead of it into a wave and leaves a trough behind.
	x := at(float64(last) / float64(o.FPS))
	ahead, behind := 0.0, 0.0
	for _, p := range res.Particles[last] {
		switch d := float64(p.Pos[0]) - x; {
		case d < -0.1 && d > -0.3:
			ahead = max(ahead, float64(p.Pos[1]))
		case d > 0.1 && d < 0.3:
			behind = max(behind, float64(p.Pos[1]))
		}
	}
	t.Logf("water stands %.3f m ahead of the board and %.3f m behind it", ahead, behind)
	if ahead < 0.38 || behind > ahead-0.1 {
		t.Errorf("water stands %.3f m ahead of the board and %.3f m behind, want a wave ahead", ahead, behind)
	}
	again, err := BakeLiquid(sc, o)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(res.GLB, again.GLB) {
		t.Error("the same clip baked different GLBs")
	}
}
