package cadhand

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

func box(t *testing.T, w, h, d, x, y, z float64) *cadcore.PolyMesh {
	t.Helper()
	m, err := cadcore.Box(w, h, d)
	if err != nil {
		t.Fatal(err)
	}
	m.Translate(cadcore.Vec3{X: x, Y: y, Z: z})
	return m
}

func sound(t *testing.T, name string, m *cadcore.PolyMesh) {
	t.Helper()
	if m == nil {
		t.Fatalf("%s: nothing", name)
	}
	top := m.CheckTopology()
	if !top.Watertight || top.BoundaryEdges+top.NonManifoldEdges+top.OrientationErrors > 0 || top.Volume <= 0 {
		t.Errorf("%s: %+v", name, top)
	}
	if n, at := m.SelfIntersections(); n > 0 {
		t.Errorf("%s: crosses itself %d times at %v", name, n, at)
	}
}

// TestShape checks that copies come out unlike each other and the same seed alike, that what touches still does, that the ground stays level and that a board is cut no more than its bend needs.
func TestShape(t *testing.T) {
	model := cadcore.BBox{Min: cadcore.Vec3{X: -1}, Max: cadcore.Vec3{X: 1, Y: 1, Z: 1}}
	lean := NewLean(model, 1, 0)
	board := func(z float64) *cadcore.PolyMesh { return box(t, 1.6, .03, .15, 0, .5, z) }
	a, b := lean.Shape(board(.3), "a", false, nil), lean.Shape(board(.3), "b", false, nil)
	sound(t, "board", a)
	if slices.Equal(a.Verts, b.Verts) {
		t.Error("two boards are alike")
	}
	if !slices.Equal(a.Verts, NewLean(model, 1, 0).Shape(board(.3), "a", false, nil).Verts) {
		t.Error("the same seed gives another board")
	}
	if slices.Equal(a.Verts, NewLean(model, 1, 7).Shape(board(.3), "a", false, nil).Verts) {
		t.Error("another seed gives the same board")
	}
	if n := a.CheckTopology().Triangles; n < 24 || n > 80 {
		t.Errorf("the board has %d triangles", n)
	}
	for i, p := range a.Verts {
		if d := math.Abs(p.Y - .5); d > .1 {
			t.Fatalf("vertex %d is %g off", i, d)
		}
	}
	// A plate that lies on the board keeps to its face to within the bend between two cuts.
	flat := box(t, .1, .01, .1, .2, .52, .3)
	plate := lean.Shape(flat, "plate", false, nil)
	tree := cadcore.BuildMeshBVH(a)
	for i, p := range plate.Verts {
		if flat.Verts[i].Y > .52 {
			continue
		}
		if h := tree.Raycast(p.Add(cadcore.Vec3{Y: .1}), cadcore.Vec3{Y: -1}, 0, 1); !h.Hit || math.Abs(h.Point.Y-p.Y) > .006 {
			t.Errorf("the plate stands off the board at %v, hit %v", p, h)
		}
	}
	for _, p := range lean.Shape(box(t, .1, .4, .1, .9, .2, .9), "post", false, nil).Verts {
		if p.Y < .1 && math.Abs(p.Y) > 1e-9 {
			t.Errorf("the post stands at %g", p.Y)
		}
	}
	// The strips of a bent face are shaded as one curve, which takes one normal a place.
	smooth := board(.3)
	smooth.Finished = true
	mesh := lean.Shape(smooth, "a", false, nil).Triangulate("")[0].Mesh
	for i, p := range mesh.Positions {
		for k, q := range mesh.Positions[:i] {
			if n, o := mesh.Normals[i], mesh.Normals[k]; p == q && n.X*o.X+n.Y*o.Y+n.Z*o.Z > .9 {
				t.Fatalf("two normals at %v: %v and %v", p, n, o)
			}
		}
	}
	if m := board(0); NewLean(model, 0, 0).Shape(m, "a", false, nil) != m {
		t.Error("an amount of 0 makes another mesh")
	}
	// What turns keeps its shape and goes as a whole.
	to := cadcore.Vec3{X: .01, Y: .02}
	wheel, err := cadcore.Cylinder(.2, .03, 32)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range lean.Shape(wheel, "wheel", false, &to).Verts {
		if p.Sub(wheel.Verts[i]).Sub(to).Len() > 1e-12 {
			t.Fatalf("vertex %d of the wheel went from %v to %v", i, wheel.Verts[i], p)
		}
	}
}

func notched(t *testing.T, first int) *cadcore.PolyMesh {
	t.Helper()
	m := cadcore.NewPolyMesh()
	outline := []cadcore.Vec2{{X: -.25, Y: 1.1}, {X: -.25}, {Y: .2}, {X: .25}, {X: .25, Y: 1.1}}
	n := len(outline)
	outline = append(outline[first:], outline[:first]...)
	front, back := make([]int, n), make([]int, n)
	for i, p := range outline {
		front[i] = m.AddVert(cadcore.Vec3{X: p.X, Y: p.Y, Z: .003})
	}
	for i, p := range outline {
		back[n-1-i] = m.AddVert(cadcore.Vec3{X: p.X, Y: p.Y, Z: -.003})
	}
	m.AddFace(front, "", false)
	m.AddFace(back, "", false)
	for i := range n {
		k := (i + 1) % n
		m.AddFace([]int{front[i], back[n-1-i], back[n-1-k], front[k]}, "", false)
	}
	return m
}

func TestFoldAndHem(t *testing.T) {
	cases := []struct {
		name string
		m    *cadcore.PolyMesh
		o    Folds
	}{
		{"a towel", box(t, .3, .5, .004, 0, .5, 0), Folds{Name: "a"}},
		{"a curtain", box(t, 1.4, 2, .006, 0, 1, 0), Folds{Count: 9, Name: "b"}},
		{"a runner that lies flat", box(t, 1.2, .004, .5, 0, 1, 0), Folds{Name: "c"}},
		// Where the outline starts decides which triangles its front is made of.
		{"a banner with a notch", notched(t, 0), Folds{Count: 3, Name: "banner"}},
		{"a banner from its foot", notched(t, 1), Folds{Count: 3, Name: "banner"}},
		{"a banner from its notch", notched(t, 2), Folds{Count: 3, Name: "banner"}},
		{"a banner from its other foot", notched(t, 3), Folds{Count: 3, Name: "banner"}},
		{"a banner from its top", notched(t, 4), Folds{Count: 3, Name: "banner"}},
		{"a deep fold in thin cloth", box(t, .5, 1.1, .001, 0, .5, 0), Folds{Count: 3, Depth: .05, Name: "e"}},
	}
	for _, c := range cases {
		s := NewSheet(c.m)
		if s == nil {
			t.Fatalf("%s is no sheet", c.name)
		}
		Fold([]*Sheet{s}, c.o)
		got := s.Body()
		sound(t, c.name, got)
		if a := got.CheckTopology(); a.Volume < .8*c.m.CheckTopology().Volume {
			t.Errorf("%s has lost its thickness", c.name)
		}
		if n := got.CheckTopology().Triangles; n > 2400 {
			t.Errorf("%s has %d triangles", c.name, n)
		}
		if a, b := got.Bounds().Size(), c.m.Bounds().Size(); math.Abs(a.X-b.X) > .02*b.X || a.Y+a.Z < b.Y+b.Z+.01 {
			t.Errorf("%s went from %v to %v", c.name, b, a)
		}
		h := s.Hem(0)
		sound(t, c.name+"'s hem", h)
		if n := h.CheckTopology().Triangles; n > 4000 {
			t.Errorf("%s's hem has %d triangles", c.name, n)
		}
		for _, w := range []float64{.01, .016} {
			if h := s.Hem(w); h == nil || len(h.Faces) == 0 {
				t.Errorf("%s has no hem %g wide", c.name, w)
			}
		}
	}
	if NewSheet(box(t, .3, .1, .2, 0, 0, 0)) != nil {
		t.Error("a block is a sheet")
	}
	// The pieces of one cloth still meet.
	two := []*Sheet{NewSheet(box(t, .3, .5, .004, -.15, 0, 0)), NewSheet(box(t, .3, .5, .004, .15, 0, 0))}
	Fold(two, Folds{Name: "d"})
	for _, p := range two[0].front.Verts {
		if math.Abs(p.X) > 1e-9 {
			continue
		}
		d := math.Inf(1)
		for _, q := range two[1].front.Verts {
			d = min(d, q.Sub(p).Len())
		}
		if d > 1e-9 {
			t.Errorf("the pieces part by %g at %v", d, p)
		}
	}
}

// TestHemInTightFolds hems narrow cloths whose folds are tighter than the hem stands out, at places and widths where it crossed itself and was left out.
func TestHemInTightFolds(t *testing.T) {
	tabard := []cadcore.Vec2{{X: -.075}, {X: .075}, {X: .08, Y: -.33}, {Y: -.4}, {X: -.08, Y: -.33}}
	shield := []cadcore.Vec2{{X: -.2, Y: -.3}, {Y: -.45}, {X: .2, Y: -.3}, {X: .2}, {X: -.2}}
	for _, c := range []struct {
		name    string
		outline []cadcore.Vec2
		place   int
		width   float64
	}{
		{"tabard", tabard, 1, .008}, {"tabard", tabard, 1, .012}, {"tabard", tabard, 4, .008},
		{"shield", shield, 36, .02}, {"shield", shield, 43, .008}, {"shield", shield, 51, .008},
	} {
		m, err := cadcore.Extrude2D(c.outline, nil, .005)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range m.Verts {
			m.Verts[i] = cadcore.Vec3{X: p.X, Y: .37*float64(c.place)/7 - p.Z, Z: .01*float64(c.place%5) + p.Y}
		}
		s := NewSheet(m)
		if s == nil {
			t.Fatalf("the %s is no sheet", c.name)
		}
		Fold([]*Sheet{s}, Folds{Count: float64(3 + c.place%3), Name: fmt.Sprint("f", c.place/3)})
		name := fmt.Sprintf("the hem, %g wide, of %s %d", c.width, c.name, c.place)
		h := s.Hem(c.width)
		sound(t, name, h)
		if a, b := h.Bounds().Size(), s.Body().Bounds().Size(); a.X < .98*b.X || a.Y < .98*b.Y {
			t.Errorf("%s goes round %v of %v", name, a, b)
		}
	}
}

// TestHemEven hems a banner whose lower border runs slantwise across its folds: the hem is as wide as asked all along and the cloth comes through it nowhere.
func TestHemEven(t *testing.T) {
	const wide = .016
	m, err := cadcore.Extrude2D([]cadcore.Vec2{{X: -.12}, {X: .12}, {X: .12, Y: -.4}, {Y: -.28}, {X: -.12, Y: -.4}}, nil, .005)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range m.Verts {
		m.Verts[i] = cadcore.Vec3{X: p.X, Y: -p.Z, Z: p.Y}
	}
	s := NewSheet(m)
	Fold([]*Sheet{s}, Folds{Count: 4, Name: "banner"})
	h := s.Hem(wide)
	sound(t, "the hem", h)
	tree := cadcore.BuildMeshBVH(h)
	var line []cadcore.Vec3
	for _, l := range s.loops() {
		for i, v := range l {
			for k := range 8 {
				line = append(line, s.flat[v].Lerp(s.flat[l[(i+1)%len(l)]], float64(k)/8))
			}
		}
	}
	under, bare, over := 0, 0, 0
	for _, f := range s.front.Faces {
		var at, flat cadcore.Vec3
		for _, v := range f.Verts {
			at, flat = at.Add(s.front.Verts[v].Scale(1./3)), flat.Add(s.flat[v].Scale(1./3))
		}
		in := math.Inf(1)
		for _, p := range line {
			in = min(in, p.Sub(flat).Len())
		}
		hit := tree.Raycast(at, s.front.FaceNormalArea(f.Verts).Norm(), 0, .01).Hit
		switch {
		case in < .85*wide && hit:
			under++
		case in < .85*wide:
			bare++
		case in > 1.15*wide && hit:
			over++
		}
	}
	if under < 30 || bare > 0 || over > 0 {
		t.Errorf("of the cloth by the border %d cells are under the hem and %d come through it, and it lies on %d further in", under, bare, over)
	}
}
