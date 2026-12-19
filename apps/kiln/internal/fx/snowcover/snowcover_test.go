package snowcover

import (
	"context"
	"math"
	"reflect"
	"testing"
)

// box returns the twelve outward-facing triangles of the box from lo to hi.
func box(lo, hi [3]float64, owner int32) []Tri {
	c := func(x, y, z int) [3]float64 {
		p := lo
		if x == 1 {
			p[0] = hi[0]
		}
		if y == 1 {
			p[1] = hi[1]
		}
		if z == 1 {
			p[2] = hi[2]
		}
		return p
	}
	quads := [][4][3]float64{
		{c(0, 1, 0), c(0, 1, 1), c(1, 1, 1), c(1, 1, 0)}, // +y
		{c(0, 0, 0), c(1, 0, 0), c(1, 0, 1), c(0, 0, 1)}, // -y
		{c(1, 0, 0), c(1, 1, 0), c(1, 1, 1), c(1, 0, 1)}, // +x
		{c(0, 0, 0), c(0, 0, 1), c(0, 1, 1), c(0, 1, 0)}, // -x
		{c(0, 0, 1), c(1, 0, 1), c(1, 1, 1), c(0, 1, 1)}, // +z
		{c(0, 0, 0), c(0, 1, 0), c(1, 1, 0), c(1, 0, 0)}, // -z
	}
	var out []Tri
	for _, q := range quads {
		out = append(out, Tri{P: [3][3]float64{q[0], q[1], q[2]}, Owner: owner}, Tri{P: [3][3]float64{q[0], q[2], q[3]}, Owner: owner})
	}
	return out
}

// table is a 1 x 0.8 m top 0.8 m up on four legs (owner 0) over a 3 x 3 m floor (owner 1).
func table() []Tri {
	tris := box([3]float64{-0.5, 0.75, -0.4}, [3]float64{0.5, 0.8, 0.4}, 0)
	for _, x := range []float64{-0.45, 0.4} {
		for _, z := range []float64{-0.35, 0.3} {
			tris = append(tris, box([3]float64{x, 0, z}, [3]float64{x + 0.05, 0.75, z + 0.05}, 0)...)
		}
	}
	return append(tris,
		Tri{P: [3][3]float64{{-1.5, 0, -1.5}, {-1.5, 0, 1.5}, {1.5, 0, 1.5}}, Owner: 1},
		Tri{P: [3][3]float64{{-1.5, 0, -1.5}, {1.5, 0, 1.5}, {1.5, 0, -1.5}}, Owner: 1},
	)
}

func build(t *testing.T, tris []Tri, owners int, o Options) *Result {
	t.Helper()
	r, err := Build(context.Background(), tris, owners, o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func shellOf(r *Result, owner int32) *Shell {
	for i := range r.Shells {
		if r.Shells[i].Owner == owner {
			return &r.Shells[i]
		}
	}
	return nil
}

func TestTableTopOnly(t *testing.T) {
	o := DefaultOptions()
	r := build(t, table(), 2, o)
	top := shellOf(r, 0)
	if top == nil {
		t.Fatal("the table has no shell")
	}
	sink := sinkRatio * o.Thickness
	reach := o.Lip + 2*r.Edge
	for i, p := range top.Positions {
		if p[1] < 0.8-sink-o.Lip/2-1e-9 {
			t.Fatalf("table shell vertex %d at %v is below the top", i, p)
		}
		if math.Abs(p[0]) > 0.5+reach || math.Abs(p[2]) > 0.4+reach {
			t.Fatalf("table shell vertex %d at %v is outside the top", i, p)
		}
	}
	if st := r.Owners[0]; math.Abs(st.ReceivingArea-0.8) > 0.05 || st.OccludedFraction > 0.05 || st.Triangles != len(top.Indices)/3 {
		t.Fatalf("table stats %+v", st)
	}
	floor := shellOf(r, 1)
	if floor == nil {
		t.Fatal("the floor has no shell")
	}
	for i, p := range floor.Positions[:floor.Top] {
		if math.Abs(p[0]) < 0.5-0.1 && math.Abs(p[2]) < 0.4-0.1 {
			t.Fatalf("floor shell vertex %d at %v is under the table", i, p)
		}
	}
	if st := r.Owners[1]; st.OccludedFraction < 0.05 || st.ReceivingArea > 9-0.8 {
		t.Fatalf("floor stats %+v", st)
	}
	// A shell triangle is the top's sampling, not its two source triangles.
	if top.TopTriangles < 100 {
		t.Fatalf("the top's upper surface has %d triangles, want it remeshed at %.3g m", top.TopTriangles, r.Edge)
	}
}

func TestBoxUnderRoofGetsNone(t *testing.T) {
	tris := append(box([3]float64{-0.25, 0, -0.25}, [3]float64{0.25, 0.5, 0.25}, 0), box([3]float64{-1, 1, -1}, [3]float64{1, 1.05, 1}, 1)...)
	r := build(t, tris, 2, DefaultOptions())
	if sh := shellOf(r, 0); sh != nil {
		t.Fatalf("the box under the roof has a %d-triangle shell", len(sh.Indices)/3)
	}
	if st := r.Owners[0]; st.ReceivingArea != 0 || st.OccludedFraction < 0.99 || st.FacingArea < 0.24 {
		t.Fatalf("box stats %+v", st)
	}
	if shellOf(r, 1) == nil {
		t.Fatal("the roof has no shell")
	}
}

func TestShellTapersAndCloses(t *testing.T) {
	o := DefaultOptions()
	r := build(t, table(), 2, o)
	if len(r.Shells) != 2 {
		t.Fatalf("%d shells, want 2", len(r.Shells))
	}
	sink := sinkRatio * o.Thickness
	for _, sh := range r.Shells {
		edges := map[[2]uint32]int{}
		for i := 0; i < len(sh.Indices); i += 3 {
			for k := range 3 {
				a, b := sh.Indices[i+k], sh.Indices[i+(k+1)%3]
				if a == b {
					t.Fatalf("owner %d: degenerate triangle %d", sh.Owner, i/3)
				}
				edges[[2]uint32{a, b}]++
			}
		}
		for e, n := range edges {
			if n != 1 || edges[[2]uint32{e[1], e[0]}] != 1 {
				t.Fatalf("owner %d: edge %v is used %d times one way and %d the other", sh.Owner, e, n, edges[[2]uint32{e[1], e[0]}])
			}
		}
		// The upper surface's open edges are where the cover meets the bottom: no depth there, the full depth well inside.
		top := map[[2]uint32]int{}
		for i := 0; i < 3*sh.TopTriangles; i += 3 {
			for k := range 3 {
				a, b := sh.Indices[i+k], sh.Indices[i+(k+1)%3]
				top[[2]uint32{min(a, b), max(a, b)}]++
			}
		}
		rim, deepest := 0, 0.0
		for e, n := range top {
			if n != 1 {
				continue
			}
			for _, v := range e {
				depth := sh.Positions[v][1] - sh.Positions[int(v)+sh.Top][1] - sink
				if math.Abs(depth) > 1e-9 {
					t.Fatalf("owner %d: rim vertex %d is %.4g m deep", sh.Owner, v, depth)
				}
				rim++
			}
		}
		for v := range sh.Top {
			deepest = math.Max(deepest, sh.Positions[v][1]-sh.Positions[v+sh.Top][1]-sink)
		}
		if rim == 0 || deepest < 0.5*o.Thickness || deepest > (1+o.Noise)*o.Thickness+1e-9 {
			t.Fatalf("owner %d: %d rim vertices, deepest %.4g m", sh.Owner, rim, deepest)
		}
		if math.Abs(deepest-r.Owners[sh.Owner].MaxThickness) > 1e-9 {
			t.Fatalf("owner %d: deepest %.4g m, reported %.4g m", sh.Owner, deepest, r.Owners[sh.Owner].MaxThickness)
		}
		for v := range sh.Top {
			if sh.Normals[v][1] <= 0 || sh.Normals[v+sh.Top][1] >= 0 {
				t.Fatalf("owner %d: vertex %d normals %v and %v", sh.Owner, v, sh.Normals[v], sh.Normals[v+sh.Top])
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	o := DefaultOptions()
	o.Coverage = 0.6
	a := build(t, table(), 2, o)
	b := build(t, table(), 2, o)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two builds differ")
	}
	o.Seed = 2
	if c := build(t, table(), 2, o); reflect.DeepEqual(a.Shells, c.Shells) {
		t.Fatal("another seed builds the same shells")
	}
}

func TestCoverageAndDirection(t *testing.T) {
	o := DefaultOptions()
	full := build(t, table(), 2, o).Owners[1].ReceivingArea
	o.Coverage = 0.5
	half := build(t, table(), 2, o).Owners[1].ReceivingArea
	if half < 0.35*full || half > 0.65*full {
		t.Fatalf("half coverage receives %.3g m² of %.3g", half, full)
	}
	// Moss on the +x side of a box only.
	o = DefaultOptions()
	o.Dir = [3]float64{2, 0, 0}
	r := build(t, box([3]float64{-0.5, -0.5, -0.5}, [3]float64{0.5, 0.5, 0.5}, 0), 1, o)
	if len(r.Shells) != 1 {
		t.Fatalf("%d shells", len(r.Shells))
	}
	for i, p := range r.Shells[0].Positions {
		if p[0] < 0.5-sinkRatio*o.Thickness-o.Lip/2-1e-9 {
			t.Fatalf("vertex %d at %v is off the +x face", i, p)
		}
	}
	if a := r.Total.ReceivingArea; math.Abs(a-1) > 0.05 {
		t.Fatalf("the +x face receives %.3g m²", a)
	}
}

func TestValidate(t *testing.T) {
	for _, f := range []func(*Options){
		func(o *Options) { o.Dir = [3]float64{} },
		func(o *Options) { o.Angle = 90 },
		func(o *Options) { o.Thickness = 0 },
		func(o *Options) { o.Coverage = 1.5 },
		func(o *Options) { o.Rays = 0 },
		func(o *Options) { o.Lip = math.NaN() },
	} {
		o := DefaultOptions()
		f(&o)
		if _, err := Build(context.Background(), table(), 2, o); err == nil {
			t.Errorf("options %+v pass", o)
		}
	}
	if _, err := Build(context.Background(), table(), 1, DefaultOptions()); err == nil {
		t.Error("an owner out of range passes")
	}
}
