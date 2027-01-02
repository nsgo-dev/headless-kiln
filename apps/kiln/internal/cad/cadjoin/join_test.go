package cadjoin

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadlay"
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

func rod(t *testing.T, r, h float64, turn cadcore.Mat4, x, y, z float64) *cadcore.PolyMesh {
	t.Helper()
	m, err := cadcore.Cylinder(r, h, 32)
	if err != nil {
		t.Fatal(err)
	}
	m.Transform(turn)
	m.Translate(cadcore.Vec3{X: x, Y: y, Z: z})
	return m
}

// sound checks that what a joint lays is closed, turned outwards and free of crossings.
func sound(t *testing.T, name string, m *cadcore.PolyMesh) {
	t.Helper()
	top := m.CheckTopology()
	if !top.Watertight || top.BoundaryEdges+top.NonManifoldEdges+top.OrientationErrors > 0 || top.Volume <= 0 {
		t.Errorf("%s: %+v", name, top)
	}
	if n, at := m.SelfIntersections(); n > 0 {
		t.Errorf("%s: crosses itself %d times at %v", name, n, at)
	}
}

func TestHeads(t *testing.T) {
	most := map[Kind]int{Screw: 70, Nail: 30, Bolt: 90, Peg: 60, Rivet: 70, stud: 30}
	for k, limit := range most {
		for salt := range 20 {
			m := headMesh(k, .01, .004, float64(salt), salt)
			sound(t, string(k), m)
			if n := m.CheckTopology().Triangles; n > limit {
				t.Errorf("a %s has %d triangles, want %d at most", k, n, limit)
			}
			for _, v := range m.Verts {
				if math.Hypot(v.X, v.Y) > .01001 || v.Z > .01 {
					t.Fatalf("a %s reaches %v", k, v)
				}
			}
		}
	}
}

func TestPlates(t *testing.T) {
	base := func(s Stuff) Part { return Part{Mesh: box(t, 1, .2, 1, 0, -.1, 0), Stuff: s} }
	cases := []struct {
		name  string
		parts []Part
		opts  Options
		kind  Kind
		heads int
		like  int
	}{
		{"a bracket on wood", []Part{base(Wood), {Mesh: box(t, .3, .01, .1, 0, .005, 0), Stuff: Steel}}, Options{All: true}, Screw, 4, 1},
		{"one a little sunk", []Part{base(Wood), {Mesh: box(t, .3, .01, .1, 0, .003, 0), Stuff: Steel}}, Options{All: true}, Screw, 4, 1},
		{"a sheet on steel", []Part{base(Steel), {Mesh: box(t, .5, .004, .05, 0, .002, 0), Stuff: Steel}}, Options{All: true}, Rivet, 8, 1},
		{"a board, with iron about", []Part{base(Wood), {Mesh: box(t, .9, .02, .1, 0, .01, 0), Stuff: Wood}}, Options{All: true, Metal: true}, Nail, 6, -1},
		{"a board without", []Part{base(Wood), {Mesh: box(t, .9, .02, .1, 0, .01, 0), Stuff: Wood}}, Options{All: true}, Peg, 3, 1},
		{"a board that floats", []Part{base(Wood), {Mesh: box(t, .9, .02, .1, 0, .02, 0), Stuff: Wood}}, Options{All: true}, "", 0, 0},
		{"a block that only lies there", []Part{base(Wood), {Mesh: box(t, .1, .1, .1, 0, .05, 0), Stuff: Steel}}, Options{All: true}, "", 0, 0},
		{"a key of plastic", []Part{base(Hard), {Mesh: box(t, .3, .01, .1, 0, .005, 0), Stuff: Hard}}, Options{All: true, Metal: true}, "", 0, 0},
		{"a plate with studs of its own", []Part{base(Wood), {Mesh: box(t, .3, .01, .1, 0, .005, 0), Stuff: Steel}, {Mesh: box(t, .02, .02, .02, .1, .015, 0), Stuff: Steel}}, Options{All: true}, "", 0, 0},
		{"glass", []Part{base(Wood), {Mesh: box(t, .3, .01, .1, 0, .005, 0), Stuff: Loose}}, Options{All: true}, "", 0, 0},
		{"parts that move apart", []Part{base(Wood), {Mesh: box(t, .3, .01, .1, 0, .005, 0), Stuff: Steel, Moves: 1}}, Options{All: true}, "", 0, 0},
		{"one thing asked for", []Part{base(Steel), {Mesh: box(t, .3, .01, .1, 0, .005, 0), Stuff: Loose, Want: &Want{Kind: Bolt, Count: 2}}}, Options{}, Bolt, 2, 0},
		{"one that wants none", []Part{base(Wood), {Mesh: box(t, .3, .01, .1, 0, .005, 0), Stuff: Steel, Want: &Want{Off: true}}}, Options{All: true}, "", 0, 0},
		{"a sill with a wall on its back", []Part{base(Wood), {Mesh: box(t, .9, .06, .1, 0, .03, 0), Stuff: Wood}, {Mesh: box(t, .9, .5, .06, 0, .31, -.02), Stuff: Loose}}, Options{All: true}, "", 0, 0},
		{"a sill a wall goes through", []Part{base(Wood), {Mesh: box(t, .9, .06, .1, 0, .03, 0), Stuff: Wood}, {Mesh: box(t, .9, .5, .06, 0, .251, -.03), Stuff: Loose}}, Options{All: true}, "", 0, 0},
		{"a foot with a post on it", []Part{base(Wood), {Mesh: box(t, .3, .02, .3, 0, .01, 0), Stuff: Steel}, {Mesh: box(t, .19, .5, .19, 0, .27, 0), Stuff: Loose}}, Options{All: true}, Screw, 4, 1},
		{"a flange", []Part{base(Steel), {Mesh: rod(t, .2, .02, cadcore.Mat4Identity(), 0, .01, 0), Stuff: Steel}}, Options{All: true}, Rivet, 6, 1},
	}
	for _, c := range cases {
		got := Join(c.parts, c.opts)
		if c.kind == "" {
			if len(got) != 0 {
				t.Errorf("%s: got %s", c.name, got[0].Kind)
			}
			continue
		}
		if len(got) != 1 {
			t.Errorf("%s: %d joints", c.name, len(got))
			continue
		}
		g := got[0]
		if g.Kind != c.kind || g.Heads != c.heads || g.Like != c.like {
			t.Errorf("%s: %d %ss like %d, want %d %ss like %d", c.name, g.Heads, g.Kind, g.Like, c.heads, c.kind, c.like)
		}
		sound(t, c.name, g.Mesh)
		b := g.Mesh.Bounds()
		if top := c.parts[1].Mesh.Bounds().Max.Y; b.Max.Y <= top || b.Min.Y > top {
			t.Errorf("%s: the heads stand from %g to %g on a face at %g", c.name, b.Min.Y, b.Max.Y, top)
		}
	}
}

func TestRods(t *testing.T) {
	ball, err := cadcore.Sphere(.3, 32, 16)
	if err != nil {
		t.Fatal(err)
	}
	up := cadcore.Mat4Identity()
	lean := cadcore.Mat4RotateZ(.3)
	plate := box(t, 1, .1, 1, 0, -.05, 0)
	leg := box(t, .06, .8, .06, 0, .38, 0)
	cases := []struct {
		name  string
		parts []Part
		kind  Kind
		heads int
		like  int
	}{
		{"steel on steel", []Part{{Mesh: plate, Stuff: Steel}, {Mesh: rod(t, .03, .8, up, 0, .4, 0), Stuff: Steel}}, Weld, 1, 1},
		{"one that leans and goes in", []Part{{Mesh: plate, Stuff: Steel}, {Mesh: rod(t, .03, .8, lean, 0, .37, 0), Stuff: Steel}}, Weld, 1, 1},
		{"one right through", []Part{{Mesh: plate, Stuff: Steel}, {Mesh: rod(t, .03, .8, up, 0, 0, 0), Stuff: Steel}}, Weld, 2, 1},
		{"one in a ball", []Part{{Mesh: ball, Stuff: Steel}, {Mesh: rod(t, .03, .8, up, .05, .6, 0), Stuff: Steel}}, Weld, 1, 1},
		{"brass in wood", []Part{{Mesh: plate, Stuff: Wood}, {Mesh: rod(t, .03, .8, up, 0, .38, 0), Stuff: Brass}}, Collar, 1, 1},
		{"a square leg", []Part{{Mesh: plate, Stuff: Steel}, {Mesh: leg, Stuff: Wood}}, Collar, 1, 0},
		{"one at the edge", []Part{{Mesh: plate, Stuff: Steel}, {Mesh: rod(t, .03, .8, up, .49, .4, 0), Stuff: Steel}}, "", 0, 0},
		{"wood in wood from below", []Part{{Mesh: plate, Stuff: Wood}, {Mesh: rod(t, .03, .8, up, 0, -.43, 0), Stuff: Wood}}, Peg, 1, 0},
	}
	for _, c := range cases {
		got := Join(c.parts, Options{All: true})
		if c.kind == "" {
			if len(got) != 0 {
				t.Errorf("%s: got %s", c.name, got[0].Kind)
			}
			continue
		}
		if len(got) != 1 {
			t.Errorf("%s: %d joints", c.name, len(got))
			continue
		}
		if g := got[0]; g.Kind != c.kind || g.Heads != c.heads || g.Like != c.like {
			t.Errorf("%s: %d %ss like %d, want %d %ss like %d", c.name, g.Heads, g.Kind, g.Like, c.heads, c.kind, c.like)
		}
		sound(t, c.name, got[0].Mesh)
	}
}

// TestNailsInLine checks that boards side by side share the lines of their nails, wherever they begin, and have them at the same share of their width.
func TestNailsInLine(t *testing.T) {
	parts := []Part{{Mesh: box(t, 2, 1, .4, 0, 0, 0), Stuff: Wood}}
	for i, b := range [][2]float64{{-1, .3}, {-.6, 1}, {-1, -.1}, {-.8, .95}} {
		parts = append(parts, Part{Mesh: box(t, b[1]-b[0], .1, .02, (b[0]+b[1])/2, -.3+.11*float64(i), .21), Stuff: Wood})
	}
	got := Join(parts, Options{All: true, Metal: true})
	if len(got) != 4 {
		t.Fatalf("%d joints", len(got))
	}
	lines := map[int]int{}
	for i, g := range got {
		if g.Kind != Nail || g.Heads < 4 || g.Heads%2 == 1 {
			t.Errorf("board %d has %d %ss", i, g.Heads, g.Kind)
		}
		for h := range g.Heads {
			box := cadcore.EmptyBBox()
			n := len(g.Mesh.Verts) / g.Heads
			for _, v := range g.Mesh.Verts[h*n : (h+1)*n] {
				box.Expand(v)
			}
			c := box.Min.Lerp(box.Max, .5)
			lines[int(math.Round(c.X/.05))]++
			if off := math.Abs(c.Y - (-.3 + .11*float64(i))); math.Abs(off-.027) > .003 {
				t.Errorf("a nail of board %d is %g off its middle", i, off)
			}
		}
	}
	if len(lines) > 6 {
		t.Errorf("the nails stand in %d lines: %v", len(lines), lines)
	}
}

// TestRow checks the row of heads along an edge: both rows of a wide rim's strip, one on a narrow one, and none under another part.
func TestRow(t *testing.T) {
	slab := box(t, 1, .03, .6, 0, 0, 0)
	lid := box(t, .2, .3, .2, .5, 0, .3)
	row := func(face string, more ...Part) []Joint {
		p := Part{Mesh: slab, Stuff: Soft, Want: &Want{Along: true, Size: .012, Gap: .05}, Edges: cadlay.Outlines(slab, face)}
		return Join(append([]Part{p}, more...), Options{})
	}
	for _, c := range []struct {
		face      string
		more      []Part
		low, high int
	}{
		{"top", nil, 46, 54},
		{"front", nil, 14, 18},
		{"sides", nil, 44, 56},
		{"top", []Part{{Mesh: lid, Stuff: Wood}}, 40, 49},
	} {
		got := row(c.face, c.more...)
		if len(got) != 1 {
			t.Errorf("%s: %d joints", c.face, len(got))
			continue
		}
		g := got[0]
		sound(t, c.face, g.Mesh)
		if g.Kind != Nail || g.A != 0 || g.B != 0 || g.Like != -1 || g.Heads < c.low || g.Heads > c.high {
			t.Errorf("%s: %d %ss like %d, want %d to %d", c.face, g.Heads, g.Kind, g.Like, c.low, c.high)
		}
		if b := g.Mesh.Bounds(); c.face != "top" && math.Abs(b.Min.Y+b.Max.Y) > .002 {
			t.Errorf("%s: the row lies from %g to %g", c.face, b.Min.Y, b.Max.Y)
		}
	}
	if got := row("bottom"); len(got) != 1 {
		t.Errorf("bottom: %d joints", len(got))
	}
}

// middles are the places of the heads of g, each of which has as many vertices as the others.
func middles(g Joint) []cadcore.Vec3 {
	out := make([]cadcore.Vec3, g.Heads)
	n := len(g.Mesh.Verts) / g.Heads
	for h := range out {
		box := cadcore.EmptyBBox()
		for _, v := range g.Mesh.Verts[h*n : (h+1)*n] {
			box.Expand(v)
		}
		out[h] = box.Min.Lerp(box.Max, .5)
	}
	return out
}

// TestPlanks checks that no head stands on the seam between two of the boards a broad piece is drawn as: each is in the middle of one, and none on a sliver, while a number that is asked for only keeps clear of the seams.
func TestPlanks(t *testing.T) {
	const wide = .11
	for _, c := range []struct {
		name string
		at   float64
		want *Want
	}{{"a seam in the middle", 0, nil}, {"a board in the middle", wide / 2, nil}, {"a sliver at an edge", .295, nil}, {"two asked for", .2, &Want{Kind: Nail, Count: 2}}} {
		top := Part{Mesh: box(t, 1, .02, .6, 0, .01, 0), Stuff: Wood, Want: c.want, Planks: &Planks{Across: cadcore.Vec3{Z: 1}, At: c.at, Width: wide}}
		got := Join([]Part{{Mesh: box(t, 1, .2, .6, 0, -.1, 0), Stuff: Wood}, top}, Options{All: true, Metal: true})
		if len(got) != 1 || got[0].Heads < 2 || c.want != nil && got[0].Heads != 2 {
			t.Errorf("%s: %+v", c.name, got)
			continue
		}
		for _, p := range middles(got[0]) {
			seam := c.at + wide*math.Floor((p.Z-c.at)/wide)
			lo, hi := max(seam, -.3), min(seam+wide, .3)
			if off := math.Abs(p.Z - (lo+hi)/2); c.want == nil && off > .002 || p.Z-lo < .008 || hi-p.Z < .008 {
				t.Errorf("%s: a nail at %.3f on the board from %.3f to %.3f", c.name, p.Z, lo, hi)
			}
		}
	}
}

// TestRoundNails checks that nails of brass and tacks have round heads, and that leather held by a row along the edge gets no more of them.
func TestRoundNails(t *testing.T) {
	hide := Part{Mesh: box(t, 1, .1, .5, 0, -.05, 0), Stuff: Soft}
	board := func(w *Want) Part {
		m := box(t, .9, .02, .1, 0, .01, 0)
		return Part{Mesh: m, Stuff: Wood, Want: w, Edges: cadlay.Outlines(m, "sides")}
	}
	wood := Part{Mesh: hide.Mesh, Stuff: Wood}
	dome, cone := len(headMesh(stud, .01, .004, 0, 0).Verts), len(headMesh(Nail, .01, .004, 0, 0).Verts)
	for _, c := range []struct {
		name  string
		parts []Part
		opts  Options
		verts int
	}{
		{"iron", []Part{wood, board(nil)}, Options{All: true, Metal: true}, cone},
		{"brass", []Part{wood, board(nil)}, Options{All: true, Metal: true, Round: true}, dome},
		{"one of brass", []Part{wood, board(&Want{Kind: Nail, Round: true})}, Options{Metal: true}, dome},
		{"leather", []Part{hide, board(nil)}, Options{All: true, Metal: true}, dome},
	} {
		if got := Join(c.parts, c.opts); len(got) != 1 || got[0].Kind != Nail || len(got[0].Mesh.Verts) != c.verts*got[0].Heads {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	got := Join([]Part{hide, board(&Want{Along: true, Size: .01, Gap: .05})}, Options{All: true, Metal: true})
	if len(got) != 1 || got[0].A != got[0].B {
		t.Errorf("a board with a row of its own: %d joints", len(got))
	}
}

// TestJoinInWideFile checks that two parts at the end of a wide file get the heads and the bead they get by themselves, in metres and in centimetres, and that parts 4 cm apart do not count as touching there.
func TestJoinInWideFile(t *testing.T) {
	laid := func(wide, gap, metre float64) []Joint {
		at := func(m *cadcore.PolyMesh) *cadcore.PolyMesh {
			m.Transform(cadcore.Mat4Scale(cadcore.Vec3{X: metre, Y: metre, Z: metre}))
			return m
		}
		parts := []Part{
			{Mesh: at(box(t, .4, .3, .4, 0, 0, 0)), Stuff: Steel},
			{Mesh: at(box(t, .3, .01, .3, 0, .155+gap, 0)), Stuff: Steel},
			{Mesh: at(box(t, .4, .3, .4, 1, 0, 0)), Stuff: Steel},
			{Mesh: at(rod(t, .03, .6, cadcore.Mat4Identity(), 1, .3, 0)), Stuff: Steel},
			{Mesh: at(box(t, .1, .1, .1, wide, 0, 0)), Stuff: Steel},
		}
		return Join(parts, Options{All: true, Metal: true, Metre: metre})
	}
	// The sizes of heads go by steps of the file's unit (snap), so each unit has its own.
	wants := map[float64][]Joint{1: laid(2, 0, 1), 100: laid(2, 0, 100)}
	for metre, want := range wants {
		if len(want) != 2 || want[0].Kind != Rivet || want[1].Kind != Weld {
			t.Fatalf("%g units to the metre: the plate and the rod get %v", metre, want)
		}
	}
	for _, wide := range []float64{10, 50, 250} {
		for _, metre := range []float64{1, 100} {
			got, want := laid(wide, 0, metre), wants[metre]
			if len(got) != len(want) {
				t.Errorf("%g m wide, %g units to the metre: %d joints, want %d", wide, metre, len(got), len(want))
				continue
			}
			for i, g := range got {
				size, full := g.Mesh.Bounds().Size().Len()/metre, want[i].Mesh.Bounds().Size().Len()/metre
				if g.Kind != want[i].Kind || g.Heads != want[i].Heads || math.Abs(size-full) > .01*full {
					t.Errorf("%g m wide, %g units to the metre: %d %s over %.3f m, want %d %s over %.3f", wide, metre, g.Heads, g.Kind, size, want[i].Heads, want[i].Kind, full)
				}
			}
		}
		if got := laid(wide, .04, 1); len(got) != 1 {
			t.Errorf("%g m wide: a plate 4 cm over the block is held by %d joints", wide, len(got)-1)
		}
	}
}
