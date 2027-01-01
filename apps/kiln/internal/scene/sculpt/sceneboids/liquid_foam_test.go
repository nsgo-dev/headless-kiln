package sceneboids

import (
	"bytes"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// whitest is the most spray, foam and bubbles of any frame.
func whitest(st LiquidSimStats) (most [3]int) {
	for _, f := range st.PerFrame {
		for k, n := range [3]int{f.Spray, f.Foam, f.Bubbles} {
			most[k] = max(most[k], n)
		}
	}
	return most
}

// liquidPoints are the vertices of the meshes of glb whose material's name ends in suffix, frame by frame, where the nodes that draw them put them.
func liquidPoints(t *testing.T, glb []byte, suffix string) [][]math3d.Vec3 {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]math3d.Vec3
	for i := range doc.Nodes {
		n := &doc.Nodes[i]
		if n.Mesh < 0 {
			continue
		}
		at := n.Transform()
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			if p.Material < 0 || !strings.HasSuffix(doc.Materials[p.Material].Name, suffix) {
				continue
			}
			ps := make([]math3d.Vec3, len(p.Positions))
			for v, q := range p.Positions {
				ps[v] = at.TransformPoint(q)
			}
			out = append(out, ps)
		}
	}
	return out
}

// TestLiquidFoams breaks a dam over a rock: it throws spray, traps bubbles and leaves foam, all inside the tank and outside the rock, and the same whatever the cores.
func TestLiquidFoams(t *testing.T) {
	o := liquidOpts(24)
	o.Resolution, o.Foam, o.KeepParticles = 24, 1, false
	res, err := BakeLiquid(liquidDamScene(t, true), o)
	if err != nil {
		t.Fatal(err)
	}
	st := res.Stats
	most := whitest(st)
	t.Logf("most spray, foam and bubbles %v, %.4f then %.4f m³ of liquid", most, st.PerFrame[0].Volume, st.PerFrame[23].Volume)
	for k, name := range []string{"spray", "foam", "bubbles"} {
		if most[k] < 50 {
			t.Errorf("the dam break made %d of %s, want at least 50", most[k], name)
		}
	}
	// The liquid has not reached anything yet.
	if f := st.PerFrame[2]; f.Spray+f.Foam+f.Bubbles > most[0]/20 {
		t.Errorf("frame 2, before the splash, already has %d of spray, %d of foam and %d bubbles", f.Spray, f.Foam, f.Bubbles)
	}
	seen := 0
	for _, ps := range liquidPoints(t, res.GLB, "_foam") {
		for v := 0; v+5 < len(ps); v += 6 {
			at := ps[v].Add(ps[v+1]).Scale(0.5)
			x, y, z := float64(at.X), float64(at.Y), float64(at.Z)
			seen++
			if math.Abs(x) > 0.501 || y < -0.001 || y > 1.001 || math.Abs(z) > 0.501 {
				t.Fatalf("%v is outside the tank", at)
			}
			if x > 0.11 && x < 0.39 && y < 0.29 && math.Abs(z) < 0.14 {
				t.Fatalf("%v is inside the rock", at)
			}
		}
	}
	if seen == 0 {
		t.Error("the GLB has no foam")
	}
	cores := runtime.GOMAXPROCS(1)
	again, err := BakeLiquid(liquidDamScene(t, true), o)
	runtime.GOMAXPROCS(cores)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(res.GLB, again.GLB) {
		t.Error("one core bakes other bytes than many")
	}
}

// TestLiquidFoamsOnlyWhereItBreaks: still water, a thick liquid and -foam 0 make none.
func TestLiquidFoamsOnlyWhereItBreaks(t *testing.T) {
	o := liquidOpts(16)
	o.Resolution, o.Foam, o.KeepParticles = 16, 1, false
	pool := loadRigidScene(t, `      - id: domain
        "y": 0.5
        mesh: box
      - id: liquid
        "y": 0.2
        scaleY: 0.4
        mesh: box
`)
	still, err := BakeLiquid(pool, o)
	if err != nil {
		t.Fatal(err)
	}
	if most := whitest(still.Stats); most != [3]int{} {
		t.Errorf("still water made %v of spray, foam and bubbles", most)
	}
	o.Viscosity = 2e-3
	honey, err := BakeLiquid(liquidDamScene(t, true), o)
	if err != nil {
		t.Fatal(err)
	}
	if most := whitest(honey.Stats); most != [3]int{} {
		t.Errorf("honey made %v of spray, foam and bubbles", most)
	}
	o.Viscosity, o.Foam = 0, 0
	none, err := BakeLiquid(liquidDamScene(t, true), o)
	if err != nil {
		t.Fatal(err)
	}
	if most := whitest(none.Stats); most != [3]int{} || bytes.Contains(none.GLB, []byte("_foam")) {
		t.Errorf("a foam of 0 made %v of spray, foam and bubbles", most)
	}
}

// TestLiquidKeepsTheScene holds Scene to adding the obstacles beside the liquid and Sheet to a second flipbook of the chosen frames, a second each.
func TestLiquidKeepsTheScene(t *testing.T) {
	o := liquidOpts(5)
	o.Scene, o.Sheet = true, []int{0, 4}
	res, err := BakeLiquid(liquidDamScene(t, true), o)
	if err != nil {
		t.Fatal(err)
	}
	for name, glb := range map[string][]byte{"the GLB": res.GLB, "the sheet": res.Sheet} {
		idx, err := glbNodeIndices(glb)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := idx["rock"]; !ok {
			t.Errorf("%s has no rock among %v", name, idx)
		}
	}
	doc, err := gltf.Load(res.Sheet, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 2 {
		t.Fatalf("the sheet has clips %+v, want one that shows two frames", doc.Animations)
	}
	for f, ch := range doc.Animations[0].Channels {
		if len(ch.Times) != 3 || ch.Times[2] != 2 || ch.Values[3*f] != 1 || ch.Values[6] != float32(f) {
			t.Errorf("frame %d shows at %v by %v, want a second each", f, ch.Times, ch.Values)
		}
	}
}

// TestLiquidFrameTimes holds the clip's keys to no later than the moments a player asks for a frame at, in nanoseconds: one rounded up would show the frame before twice.
func TestLiquidFrameTimes(t *testing.T) {
	for _, fps := range []float64{12, 15, 24, 25, 30, 60} {
		for f := range 500 {
			at := time.Duration(math.Round(float64(f) * float64(time.Second) / fps)).Seconds()
			if key := float64(frameTime(f, fps)); key > at || at-key > 1e-5 {
				t.Fatalf("frame %d at %v frames a second starts at %v, asked for at %v", f, fps, key, at)
			}
		}
	}
}
