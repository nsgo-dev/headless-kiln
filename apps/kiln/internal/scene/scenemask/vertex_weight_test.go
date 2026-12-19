package scenemask

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// vwLineScene is a skinned strip of vertices at x = 0..n-1, each bound to J0..J3 equally, with joints J0..J4 at the origin.
func vwLineScene(n int) *scenemodel.Built {
	pos := make([]math3d.Vec3, n)
	joints := make([][4]uint16, n)
	weights := make([]math3d.Vec4, n)
	var idx []uint32
	for i := range n {
		pos[i] = math3d.Vec3{X: float32(i), Y: float32(i % 2)}
		joints[i] = [4]uint16{0, 1, 2, 3}
		weights[i] = math3d.Vec4{X: 0.25, Y: 0.25, Z: 0.25, W: 0.25}
		if i >= 2 {
			idx = append(idx, uint32(i-2), uint32(i-1), uint32(i))
		}
	}
	return makeTestSkinnedScene([]string{"J0", "J1", "J2", "J3", "J4"}, pos, idx, joints, weights)
}

func assertVWSkinValid(t *testing.T, b *scenemodel.Built) {
	t.Helper()
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			if p.Skin == nil {
				continue
			}
			for v, w := range p.Skin.Weights {
				ws := [4]float32{w.X, w.Y, w.Z, w.W}
				sum, n := 0.0, 0
				for _, x := range ws {
					if x < 0 {
						t.Fatalf("vertex %d has a negative weight %v", v, ws)
					}
					if x > 0 {
						n++
					}
					sum += float64(x)
				}
				if math.Abs(sum-1) > 1e-6 || n == 0 || n > 4 {
					t.Fatalf("vertex %d weights %v sum %v with %d influences", v, ws, sum, n)
				}
			}
		}
	}
}

func TestApplyVertexWeightsEditAddsJointAndPrunes(t *testing.T) {
	b := vwLineScene(4)
	add := 0.1
	rep, err := sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightEdit, Group: "joint:J4", DefaultWeight: 0.4, AddThreshold: &add}, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertVWSkinValid(t, b)
	if rep.Added != 4 || rep.Pruned != 4 || rep.Members != 4 || rep.MaxInfluences != 4 {
		t.Fatalf("report %+v", rep)
	}
	// J4 joins with 0.4 and the four 0.15 shares become three, renormalized: 0.4 / 0.85.
	p := b.Drawables[0].Parts[0]
	if got := scenevertex.VwSkinWeight(p.Skin, 0, 4); math.Abs(got-0.4/0.85) > 1e-6 {
		t.Fatalf("J4 weight %v, want %v", got, 0.4/0.85)
	}
}

func TestApplyVertexWeightsEditFalloffKeepsWeightAndRemoves(t *testing.T) {
	b := vwLineScene(3)
	if _, err := sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightEdit, Group: "joint:J1", Falloff: scenevertex.VWeightRoot}, nil); err != nil {
		t.Fatal(err)
	}
	assertVWSkinValid(t, b)
	p := b.Drawables[0].Parts[0]
	if got := scenevertex.VwSkinWeight(p.Skin, 0, 1); math.Abs(got-0.5) > 1e-6 {
		t.Fatalf("root falloff: J1 weight %v, want 0.5", got)
	}
	if got := scenevertex.VwSkinWeight(p.Skin, 0, 0); math.Abs(got-0.5/3) > 1e-6 {
		t.Fatalf("other joints should fill the rest: J0 %v", got)
	}

	rem := 0.9
	rep, err := sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightEdit, Group: "joint:J1", RemoveThreshold: &rem}, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertVWSkinValid(t, b)
	if rep.Removed != 3 || rep.Members != 0 {
		t.Fatalf("report %+v", rep)
	}
}

func TestApplyVertexWeightsProximityFallsWithDistance(t *testing.T) {
	b := vwLineScene(5)
	maxD := 0.0
	rep, err := sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightProximity, Group: "color:r", Target: "J0", MinDist: 4, MaxDist: &maxD}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cols := b.Drawables[0].Parts[0].VertexColors
	if len(cols) != 5 || rep.Affected != 5 {
		t.Fatalf("colors %v report %+v", cols, rep)
	}
	for i := 1; i < len(cols); i++ {
		if !(cols[i].X < cols[i-1].X) {
			t.Fatalf("weights do not fall with distance: %v", cols)
		}
	}
	if cols[0].X != 1 || cols[0].Y != 1 {
		t.Fatalf("vertex at the target: %v", cols[0])
	}

	// Rising by default, between the distances only.
	b = vwLineScene(5)
	maxD = 3
	if _, err := sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightProximity, Group: "color:g", Target: "J0", MinDist: 1, MaxDist: &maxD}, nil); err != nil {
		t.Fatal(err)
	}
	cols = b.Drawables[0].Parts[0].VertexColors
	d2 := math.Hypot(2, 0)
	if cols[0].Y != 0 || math.Abs(float64(cols[2].Y)-(d2-1)/2) > 1e-6 || cols[4].Y != 1 {
		t.Fatalf("rising weights %v", cols)
	}
}

func TestApplyVertexWeightsProximityGeometry(t *testing.T) {
	b := vwLineScene(3)
	// A triangle target spanning x in [10, 12] at y = 0 as a separate drawable.
	tn := scene3d.NewNode("wall")
	_ = b.Layers["main"].AddChild(tn)
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{Object: "wall", Node: tn, Parts: []scenemodel.Part{{MeshID: 2, Mesh: render3d.Mesh{
		Positions: []math3d.Vec3{{X: 10}, {X: 12}, {X: 10, Z: 5}},
		Indices:   []uint32{0, 1, 2},
	}}}})
	maxD := 0.0
	for _, near := range []string{"vertex", "edge", "face", "vertex,face"} {
		c := vwLineScene(3)
		c.Drawables = append(c.Drawables, b.Drawables[1])
		if _, err := sceneclothproxy.ApplyVertexWeights(c, scenevertex.VWeightSpec{Op: scenevertex.VWeightProximity, Group: "color:r", Target: "wall", Mode: scenevertex.VWeightGeometry, Nearest: near, MinDist: 10, MaxDist: &maxD}, nil); err != nil {
			t.Fatal(near, err)
		}
		cols := c.Drawables[0].Parts[0].VertexColors
		// Vertex 0 at the origin is 10 from the wall's nearest vertex, edge and face.
		if math.Abs(float64(cols[0].X)) > 1e-6 || !(cols[2].X > cols[1].X && cols[1].X > cols[0].X) {
			t.Fatalf("%s: %v", near, cols)
		}
		if c.Drawables[1].Parts[0].VertexColors != nil {
			t.Fatalf("%s: the target itself was modified", near)
		}
	}
}

func TestApplyVertexWeightsMixColorAndGroup(t *testing.T) {
	b := vwLineScene(3)
	p := &b.Drawables[0].Parts[0]
	p.VertexColors = []math3d.Vec4{{X: 0.2, Y: 0.5, W: 1}, {X: 0.4, Y: 0.5, W: 1}, {X: 0.6, Y: 0.5, W: 1}}
	rep, err := sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightMix, Group: "color:r", GroupB: "color:g", MixMode: scenevertex.VWeightMixAdd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cols := b.Drawables[0].Parts[0].VertexColors
	if math.Abs(float64(cols[0].X)-0.7) > 1e-6 || cols[2].X != 1 || rep.Affected != 3 {
		t.Fatalf("add mix: %v %+v", cols, rep)
	}

	// Multiplying by a procedural group: box covering x <= 0.5 only.
	groups := map[string]scenecore5.MaskSpec{"left": {Type: sceneclothproxy.MaskBox, Min: [3]float64{-1, -1, -1}, Max: [3]float64{0.5, 2, 1}}}
	if _, err := sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightMix, Group: "color:g", GroupB: "group:left", MixMode: scenevertex.VWeightMixMultiply, MixSet: scenevertex.VWeightSetAll}, groups); err != nil {
		t.Fatal(err)
	}
	cols = b.Drawables[0].Parts[0].VertexColors
	if cols[0].Y != 0.5 || cols[1].Y != 0 || cols[2].Y != 0 {
		t.Fatalf("multiply by group: %v", cols)
	}

	// Mix into a joint with set and mask: only the masked vertex changes.
	b = vwLineScene(3)
	b.Drawables[0].Parts[0].VertexColors = []math3d.Vec4{{X: 1, W: 1}, {X: 0, W: 1}, {X: 0, W: 1}}
	rep, err = sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightMix, Group: "joint:J0", DefaultWeightB: 0.8, MixSet: scenevertex.VWeightSetA, Mask: "color:r"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertVWSkinValid(t, b)
	sk := b.Drawables[0].Parts[0].Skin
	if math.Abs(scenevertex.VwSkinWeight(sk, 0, 0)-0.8) > 1e-6 || scenevertex.VwSkinWeight(sk, 1, 0) != 0.25 || rep.Changed != 1 {
		t.Fatalf("masked set: %v %v %+v", scenevertex.VwSkinWeight(sk, 0, 0), scenevertex.VwSkinWeight(sk, 1, 0), rep)
	}
}

func TestApplyVertexWeightsNormalize(t *testing.T) {
	b := vwLineScene(3)
	b.Drawables[0].Parts[0].VertexColors = []math3d.Vec4{{X: 0.2, W: 1}, {X: 0.3, W: 1}, {X: 0.4, W: 1}}
	if _, err := sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightEdit, Group: "color:r", Normalize: true}, nil); err != nil {
		t.Fatal(err)
	}
	cols := b.Drawables[0].Parts[0].VertexColors
	if cols[0].X != 0 || math.Abs(float64(cols[1].X)-0.5) > 1e-6 || cols[2].X != 1 {
		t.Fatalf("normalize: %v", cols)
	}
}

func TestApplyVertexWeightsRandomDeterministic(t *testing.T) {
	run := func(seed int64) []math3d.Vec4 {
		b := vwLineScene(16)
		if _, err := sceneclothproxy.ApplyVertexWeights(b, scenevertex.VWeightSpec{Op: scenevertex.VWeightEdit, Group: "color:b", Falloff: scenevertex.VWeightRandom, Seed: seed}, nil); err != nil {
			t.Fatal(err)
		}
		return b.Drawables[0].Parts[0].VertexColors
	}
	a, again, other := run(7), run(7), run(8)
	same := true
	for i := range a {
		if a[i] != again[i] {
			t.Fatalf("seed 7 differs at %d: %v vs %v", i, a[i], again[i])
		}
		same = same && a[i] == other[i]
	}
	if same {
		t.Fatal("seeds 7 and 8 gave the same weights")
	}
}

func TestApplyVertexWeightsErrors(t *testing.T) {
	b := vwLineScene(3)
	for name, spec := range map[string]scenevertex.VWeightSpec{
		"missing joint":        {Op: scenevertex.VWeightEdit, Group: "joint:Nope"},
		"unknown group":        {Op: scenevertex.VWeightMix, Group: "color:r", GroupB: "group:nope"},
		"missing target":       {Op: scenevertex.VWeightProximity, Group: "color:r", Target: "nope"},
		"bad op":               {Op: "blur", Group: "color:r"},
		"group target":         {Op: scenevertex.VWeightEdit, Group: "group:x"},
		"falloff on mix":       {Op: scenevertex.VWeightMix, Group: "color:r", Falloff: scenevertex.VWeightSharp},
		"curve without points": {Op: scenevertex.VWeightEdit, Group: "color:r", Falloff: scenevertex.VWeightCurve},
		"and without b":        {Op: scenevertex.VWeightMix, Group: "color:r"},
		"bad channel":          {Op: scenevertex.VWeightEdit, Group: "color:q"},
	} {
		if _, err := sceneclothproxy.ApplyVertexWeights(b, spec, nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestModifierStackVWeightStep(t *testing.T) {
	spec, err := sceneclothproxy.ParseModifierStackYAML([]byte(`
vertexGroups:
  top: {type: height, minY: 0.4, maxY: 0.6}
modifiers:
  - type: vweight
    vweight: {op: mix, group: "color:r", groupB: "group:top", mixSet: all}
`))
	if err != nil {
		t.Fatal(err)
	}
	b := vwLineScene(4)
	if _, err := sceneclothproxy.ApplyModifierStack(b, spec); err != nil {
		t.Fatal(err)
	}
	cols := b.Drawables[0].Parts[0].VertexColors
	if cols[0].X != 0 || cols[1].X != 1 {
		t.Fatalf("stack vweight: %v", cols)
	}
	if _, err := sceneclothproxy.ParseModifierStackYAML([]byte("modifiers:\n  - type: vweight\n    vweight: {op: edit, group: \"color:r\", mask: \"group:none\"}\n")); err == nil {
		t.Fatal("unknown group accepted")
	}
}
