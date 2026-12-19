package sceneclothproxy

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// hookGrid is a flat n x n grid in the XZ plane spanning [-1, 1], with normals, UVs and red vertex colors on x > 0.
func hookGrid(n int) render3d.Mesh {
	var m render3d.Mesh
	for i := 0; i <= n; i++ {
		for j := 0; j <= n; j++ {
			x := -1 + 2*float32(j)/float32(n)
			z := -1 + 2*float32(i)/float32(n)
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Z: z})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(j) / float32(n), Y: float32(i) / float32(n)})
		}
	}
	for i := range n {
		for j := range n {
			a := uint32(i*(n+1) + j)
			b := a + uint32(n+1)
			m.Indices = append(m.Indices, a, b, a+1, a+1, b, b+1)
		}
	}
	return m
}

// hookScene builds a grid drawable "body" (offset by bodyPos) and an empty "Empty" at emptyPos.
func hookScene(t *testing.T, bodyPos, emptyPos math3d.Vec3) *scenemodel.Built {
	t.Helper()
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	body := scene3d.NewNode("body")
	body.SetPosition(bodyPos)
	_ = root.AddChild(body)
	empty := scene3d.NewNode("Empty")
	empty.SetPosition(emptyPos)
	_ = root.AddChild(empty)
	b.Objects["body"] = body
	b.Objects["Empty"] = empty
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: body, Object: "body", Parts: []scenemodel.Part{{
		Mesh: hookGrid(8), MeshID: 1, MaterialID: 1,
		Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}},
	}}})
	return b
}

func hookF(v float64) *float64 { return &v }

func hookV(x, y, z float64) *[3]float64 {
	v := [3]float64{x, y, z}
	return &v
}

func hookPositions(b *scenemodel.Built) []math3d.Vec3 {
	return b.Drawables[0].Parts[0].Mesh.Positions
}

func TestHookAtRestKeepsMesh(t *testing.T) {
	b := hookScene(t, math3d.Vec3{X: 0.3, Y: 0.2}, math3d.Vec3{X: 1, Y: 2, Z: 3})
	before := append([]math3d.Vec3(nil), hookPositions(b)...)
	normals := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Normals...)
	rep, err := Hook(b, HookOptions{Hooks: []HookSpec{{Node: "Empty"}, {Node: "Empty", Falloff: HookFalloffSmooth, Radius: hookF(1)}}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Moved != 0 || rep.MaxDisplacement != 0 {
		t.Fatalf("report %+v, want nothing moved", rep)
	}
	for v, p := range hookPositions(b) {
		if p.Sub(before[v]).Len() > 1e-6 || b.Drawables[0].Parts[0].Mesh.Normals[v] != normals[v] {
			t.Fatalf("vertex %d changed: %v -> %v", v, before[v], p)
		}
	}
}

func TestHookFullWeightFollowsTransform(t *testing.T) {
	b := hookScene(t, math3d.Vec3{X: 0.5}, math3d.Vec3{X: 1, Z: -1})
	before := append([]math3d.Vec3(nil), hookPositions(b)...)
	rep, err := Hook(b, HookOptions{Hooks: []HookSpec{{Node: "Empty", Move: hookV(0, 1, 0.5), Rotate: hookV(0, 90, 0)}}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Moved != len(before) {
		t.Fatalf("moved %d of %d", rep.Moved, len(before))
	}
	// Expected: rotate 90 degrees about Y around the empty's origin, then move.
	q := math3d.QuatFromEulerXYZ(0, math.Pi/2, 0)
	o := math3d.Vec3{X: 1, Z: -1}
	body := math3d.Vec3{X: 0.5}
	for v, p := range hookPositions(b) {
		w := before[v].Add(body)
		want := q.RotateVec3(w.Sub(o)).Add(o).Add(math3d.Vec3{Y: 1, Z: 0.5}).Sub(body)
		if p.Sub(want).Len() > 1e-5 {
			t.Fatalf("vertex %d at %v, want %v", v, p, want)
		}
	}
	// The grid turns rigidly, so its recomputed normals stay up.
	for v, n := range b.Drawables[0].Parts[0].Mesh.Normals {
		if n.Sub(math3d.Vec3{Y: 1}).Len() > 1e-5 {
			t.Fatalf("normal %d = %v, want +Y", v, n)
		}
	}
}

func TestHookFalloffShapes(t *testing.T) {
	for _, f := range HookFalloffs[1:] {
		prev := math.Inf(1)
		for i := 0; i <= 20; i++ {
			d := float64(i) / 10
			w := HookFalloffWeight(f, d, 1)
			if w < 0 || w > 1 || w > prev+1e-12 {
				t.Fatalf("%s at %v = %v (previous %v), want non-increasing in [0, 1]", f, d, w, prev)
			}
			if d > 1 && w != 0 {
				t.Fatalf("%s at %v = %v beyond the radius, want 0", f, d, w)
			}
			prev = w
		}
		if HookFalloffWeight(f, 0, 1) != 1 {
			t.Fatalf("%s at the center = %v, want 1", f, HookFalloffWeight(f, 0, 1))
		}
	}
	if HookFalloffWeight(HookFalloffNone, 5, 1) != 1 {
		t.Fatal("none must ignore the radius")
	}
}

func TestHookRadiusLimitsAndStrengthZero(t *testing.T) {
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{X: -1, Z: -1})
	before := append([]math3d.Vec3(nil), hookPositions(b)...)
	if _, err := Hook(b, HookOptions{Hooks: []HookSpec{{Node: "Empty", Falloff: HookFalloffLinear, Radius: hookF(1), Move: hookV(0, 1, 0)}}}); err != nil {
		t.Fatal(err)
	}
	for v, p := range hookPositions(b) {
		d := float64(before[v].Sub(math3d.Vec3{X: -1, Z: -1}).Len())
		want := math.Max(0, 1-d)
		if math.Abs(float64(p.Y)-want) > 1e-6 {
			t.Fatalf("vertex %d at distance %v lifted %v, want %v", v, d, p.Y, want)
		}
	}

	b = hookScene(t, math3d.Vec3{}, math3d.Vec3{})
	before = append([]math3d.Vec3(nil), hookPositions(b)...)
	if _, err := Hook(b, HookOptions{Hooks: []HookSpec{{Node: "Empty", Strength: hookF(0), Move: hookV(3, 1, 0)}}}); err != nil {
		t.Fatal(err)
	}
	for v, p := range hookPositions(b) {
		if p != before[v] {
			t.Fatalf("strength 0 moved vertex %d", v)
		}
	}
}

func TestHookMultipleHooksAdd(t *testing.T) {
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{})
	other := scene3d.NewNode("Other")
	_ = b.Layers["main"].AddChild(other)
	before := append([]math3d.Vec3(nil), hookPositions(b)...)
	if _, err := Hook(b, HookOptions{Hooks: []HookSpec{
		{Node: "Empty", Move: hookV(0, 1, 0), Strength: hookF(0.5)},
		{Node: "Other", Move: hookV(2, 0, 0), Strength: hookF(0.25)},
	}}); err != nil {
		t.Fatal(err)
	}
	for v, p := range hookPositions(b) {
		want := before[v].Add(math3d.Vec3{X: 0.5, Y: 0.5})
		if p.Sub(want).Len() > 1e-6 {
			t.Fatalf("vertex %d at %v, want %v", v, p, want)
		}
	}
}

func TestHookGroupWeights(t *testing.T) {
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{})
	p := &b.Drawables[0].Parts[0]
	cols := make([]math3d.Vec4, len(p.Mesh.Positions))
	for v, pos := range p.Mesh.Positions {
		if pos.X > 0 {
			cols[v] = math3d.Vec4{X: 1, W: 1}
		} else {
			cols[v] = math3d.Vec4{W: 1}
		}
	}
	p.VertexColors = cols
	before := append([]math3d.Vec3(nil), hookPositions(b)...)
	rep, err := Hook(b, HookOptions{Hooks: []HookSpec{{Node: "Empty", Group: "color:r", Move: hookV(0, 1, 0)}}})
	if err != nil {
		t.Fatal(err)
	}
	for v, q := range hookPositions(b) {
		want := float32(0)
		if before[v].X > 0 {
			want = 1
		}
		if math.Abs(float64(q.Y-want)) > 1e-6 {
			t.Fatalf("vertex %d (x %v) lifted %v, want %v", v, before[v].X, q.Y, want)
		}
	}
	if rep.Hooks[0].Weighted == 0 || rep.Hooks[0].Weighted == len(before) {
		t.Fatalf("weighted %d of %d, want a strict subset", rep.Hooks[0].Weighted, len(before))
	}
}

func TestHookDeterministic(t *testing.T) {
	run := func() []math3d.Vec3 {
		b := hookScene(t, math3d.Vec3{X: 0.1}, math3d.Vec3{X: 0.3, Y: 0.4})
		if _, err := Hook(b, HookOptions{Hooks: []HookSpec{{Node: "Empty", Falloff: HookFalloffSphere, Radius: hookF(1.2), Rotate: hookV(10, 20, 30), Scale: hookV(1.5, 1, 1), Uniform: new(bool)}}}); err != nil {
			t.Fatal(err)
		}
		return hookPositions(b)
	}
	a, c := run(), run()
	for v := range a {
		if a[v] != c[v] {
			t.Fatalf("vertex %d differs between runs: %v vs %v", v, a[v], c[v])
		}
	}
}

func TestValidateHookSpec(t *testing.T) {
	for _, h := range []HookSpec{
		{},
		{Node: "E", Falloff: "wobbly"},
		{Node: "E", Falloff: HookFalloffLinear},
		{Node: "E", Strength: hookF(1.5)},
		{Node: "E", Radius: hookF(-1)},
		{Node: "E", Group: "bone:x"},
		{Node: "E", Scale: hookV(1, 0, 1)},
	} {
		if err := ValidateHookSpec(h); err == nil {
			t.Fatalf("%+v validated, want an error", h)
		}
	}
	hooks, err := ParseHooksYAML([]byte("- node: E\n  falloff: smooth\n  radius: 2\n"))
	if err != nil || len(hooks) != 1 || *hooks[0].Radius != 2 {
		t.Fatalf("parse: %v %+v", err, hooks)
	}
	if _, err := ParseHooksYAML([]byte("- node: E\n  wobble: 1\n")); err == nil {
		t.Fatal("unknown key accepted")
	}
}
