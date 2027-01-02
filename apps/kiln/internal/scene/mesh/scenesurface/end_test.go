package scenesurface

import (
	"image"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// sawed lays mesh, turned by turn, as a part of s would be and returns its corners with it.
func sawed(mesh render3d.Mesh, turn math3d.Quat, s Surface, g Grain, repeat float64) ([]vec, laid) {
	pos, tri, n := corners(mesh, math3d.TRS(math3d.Vec3{X: 3, Y: 0.4}, turn, math3d.Vec3{X: 1, Y: 1, Z: 1}))
	shells := layOut(pos, tri, n, 1)
	l := lay(pos, tri, shells, s, g, repeat, nil)
	l.ends(pos, tri, shells, s, g, repeat)
	return pos, l
}

func TestCutEnds(t *testing.T) {
	still, lying := turned(math3d.Vec3{Y: 1}, 0), turned(math3d.Vec3{Z: 1}, math.Pi/2)
	for _, c := range []struct {
		name string
		mesh render3d.Mesh
		turn math3d.Quat
		s    Surface
		g    Grain
		want Surface
		axis vec
	}{
		{"a stump", drum(0.3, 0.5, 24), still, Bark, "", logEnd, vec{0, 1, 0}},
		{"a log", drum(0.2, 1.5, 24), lying, Bark, "", logEnd, vec{1, 0, 0}},
		{"a beam", box(2, 0.2, 0.15), still, Wood, "", sawnEnd, vec{1, 0, 0}},
		{"a pole", drum(0.05, 2, 16), still, Wood, "", sawnEnd, vec{0, 1, 0}},
		{"a leg", box(0.05, 0.7, 0.05), still, Wood, "", soundEnd, vec{0, 1, 0}},
		{"a wide board", box(1.2, 0.07, 0.4), still, Wood, "", soundEnd, vec{1, 0, 0}},
		{"a table top", box(1.6, 0.04, 0.8), still, planks, "", boardsEnd, vec{1, 0, 0}},
		{"a door turned upright", box(1.2, 0.9, 0.05), still, planks, Upright, boardsEnd, vec{0, 1, 0}},
		{"a slice", drum(0.3, 0.02, 24), still, Wood, through, sawnEnd, vec{0, 1, 0}},
		{"a round table top", drum(0.5, 0.03, 32), still, planks, "", "", vec{}},
		{"stone", box(2, 0.2, 0.15), still, Stone, "", "", vec{}},
		{"boards across", box(1.6, 0.04, 0.8), still, planks, Across, "", vec{}},
	} {
		pos, l := sawed(c.mesh, c.turn, c.s, c.g, 0.5)
		ends := 0
		for i := 0; i < len(pos); i += 3 {
			n := unit(cross(sub(pos[i+1], pos[i]), sub(pos[i+2], pos[i])))
			var got Surface
			if l.cuts != nil {
				got = l.cuts[i/3].surface
			}
			want := Surface("")
			if math.Abs(dot(n, c.axis)) > 0.9 {
				want = c.want
			}
			if got != want {
				t.Fatalf("%s: a face towards %.2f is %q, want %q", c.name, n, got, want)
			}
			if got == "" {
				continue
			}
			ends++
			uv := l.uv[i : i+3]
			if (uv[1][0]-uv[0][0])*(uv[2][1]-uv[0][1])-(uv[2][0]-uv[0][0])*(uv[1][1]-uv[0][1]) >= 0 {
				t.Fatalf("%s: an end is mirrored", c.name)
			}
			for _, p := range uv {
				if got != boardsEnd && math.Hypot(p[0]-0.5, p[1]-0.5) > 0.5 {
					t.Fatalf("%s: an end reaches %.3f, past the edge of its tile", c.name, p)
				}
			}
		}
		if c.want != "" && ends == 0 {
			t.Errorf("%s: no end", c.name)
		}
	}
}

// TestLogEndMeetsBark checks that the edge of a log's end lies on the bark of its tile and its middle on the pith.
func TestLogEndMeetsBark(t *testing.T) {
	pos, l := sawed(drum(0.3, 0.5, 24), turned(math3d.Vec3{Y: 1}, 0), Bark, "", 0.5)
	for i, p := range pos {
		if l.cuts[i/3].surface == "" {
			continue
		}
		want := rim * math.Hypot(p[0]-3, p[2]) / 0.3
		if got := math.Hypot(l.uv[i][0]-0.5, l.uv[i][1]-0.5); math.Abs(got-want) > 1e-3 {
			t.Errorf("%.2f from the axis the tile is read %.3f from its middle, want %.3f", math.Hypot(p[0]-3, p[2]), got, want)
		}
	}
}

// TestEndsPart checks that the ends of a beam become a part that is darker than its sides, and that a worn model shows them too.
func TestEndsPart(t *testing.T) {
	b := model([]string{"oak"}, box(0.2, 0.2, 2))
	dress(t, b, Options{Strength: 1})
	parts := b.Drawables[0].Parts
	if len(parts) != 2 || parts[1].Material.Name != "oak_ends" || parts[0].MaterialID == parts[1].MaterialID || parts[0].MeshID == parts[1].MeshID {
		t.Fatalf("%d parts, want the beam and its ends", len(parts))
	}
	if a, e := len(parts[0].Mesh.Indices), len(parts[1].Mesh.Indices); a != 24 || e != 12 {
		t.Errorf("the sides have %d corners and the ends %d, want 24 and 12", a, e)
	}
	light := func(i int) float64 {
		m := &parts[i].Material
		c := meanColour(m.BaseColorTexture.Image.(*image.NRGBA).Pix)
		return float64(m.BaseColor.Y) * c[1]
	}
	if s, e := light(0), light(1); e > 0.85*s || e < 0.5*s {
		t.Errorf("the ends are %.3f light beside sides of %.3f", e, s)
	}
	b = model([]string{"bark"}, drum(0.3, 0.5, 24))
	dress(t, b, Options{Strength: 1, Wear: 0.3})
	if n := len(b.Drawables[0].Parts); n != 1 {
		t.Errorf("a worn stump has %d parts", n)
	}
}

func TestBonds(t *testing.T) {
	const repeat = 0.9
	usual := repeat / courses[Brick][1]
	wall := func(w, h, d, x, z float32) *laying {
		m := box(w, h, d)
		for i := range m.Positions {
			m.Positions[i].X += x
			m.Positions[i].Y += h / 2
			m.Positions[i].Z += z
		}
		pos, tri, n := corners(m, math3d.Mat4Identity())
		return &laying{pos: pos, tri: tri, shells: layOut(pos, tri, n, 1), s: Brick, repeat: repeat}
	}
	whole := func(v float64) bool { return math.Abs(v-math.Round(v)) < 1e-4 }
	for _, h := range []float32{0.3, 0.43, 0.99, 1.33, 2.02, 3.47} {
		b := bonds([]*laying{wall(3, h, 0.3, 0, 0)})[0][0]
		if top := b.rise*float64(h) + b.foot; !whole(b.foot) || !whole(top) || top < 1 {
			t.Errorf("a wall %g m high has courses from %.3f to %.3f", h, b.foot, top)
		}
		if k := 1 / b.rise / usual; k < 0.8 || k > 1.25 {
			t.Errorf("a wall %g m high has courses %.2f times as high as usual", h, k)
		}
	}
	// Two that meet at a corner keep one height of their courses, one that stands apart has its own.
	got := bonds([]*laying{wall(3, 2, 0.3, 0, 0), wall(0.3, 1.1, 2, 1.65, 1), wall(3, 1.37, 0.3, 20, 0), nil})
	a, b := got[0][0], got[1][0]
	for _, y := range []float64{0, 0.5, 1.1} {
		if x, z := a.rise*y+a.foot, b.rise*y+b.foot; math.Abs(x-z) > snug {
			t.Errorf("at %g m the courses of two walls that meet are %.3f and %.3f", y, x, z)
		}
	}
	if c := got[2][0]; !whole(c.rise*1.37 + c.foot) {
		t.Error("a wall on its own ends within a course")
	}
}

func TestBuiltWalls(t *testing.T) {
	ring := func(r, in, h float64, n int) render3d.Mesh {
		a, b := drum(r, h, n), drum(in, h, n)
		out := render3d.Mesh{}
		keep := func(m render3d.Mesh, flip bool) {
			for c := 0; c < len(m.Positions); c += 3 {
				p := slices.Clone(m.Positions[c : c+3])
				if p[0].Y == p[1].Y && p[1].Y == p[2].Y {
					continue
				}
				if flip {
					p[1], p[2] = p[2], p[1]
				}
				out.Positions = append(out.Positions, p...)
			}
		}
		keep(a, false)
		keep(b, true)
		for i := range n {
			at := func(r float64, i int, y float64) math3d.Vec3 {
				a := 2 * math.Pi * float64(i%n) / float64(n)
				return math3d.Vec3{X: float32(r * math.Cos(a)), Y: float32(y), Z: float32(-r * math.Sin(a))}
			}
			p, q, s, u := at(r, i, h), at(r, i+1, h), at(in, i+1, h), at(in, i, h)
			out.Positions = append(out.Positions, p, q, s, p, s, u)
			p, q, s, u = at(r, i, 0), at(r, i+1, 0), at(in, i+1, 0), at(in, i, 0)
			out.Positions = append(out.Positions, q, p, s, s, p, u)
		}
		return out
	}
	for _, c := range []struct {
		name string
		mesh render3d.Mesh
		want bool
	}{
		{"a garden wall", box(3, 1, 0.3), true},
		{"a low wall", box(2, 0.4, 0.22), true},
		{"a house", box(5, 2.6, 4), true},
		{"a well", ring(0.5, 0.38, 0.8, 24), true},
		{"a tower", ring(1.5, 1.2, 5, 32), true},
		{"a worktop", box(2, 0.05, 0.6), false},
		{"a step", box(2, 0.18, 0.35), false},
		{"a pedestal", box(0.6, 1, 0.6), false},
		{"a gravestone", box(0.7, 1.1, 0.12), false},
		{"a column", drum(0.3, 3, 24), false},
		{"a millstone", drum(0.6, 0.2, 32), false},
	} {
		pos, tri, n := corners(c.mesh, math3d.TRS(math3d.Vec3{X: 3}, turned(math3d.Vec3{Y: 1}, 0.5), math3d.Vec3{X: 1, Y: 1, Z: 1}))
		if got := builtWalls(pos, tri, layOut(pos, tri, n, 1))[0]; got != c.want {
			t.Errorf("%s: a wall %v, want %v", c.name, got, c.want)
		}
	}
	for name, want := range map[string]Surface{"stone": Masonry, "marble": Marble} {
		b := model([]string{name}, box(3, 1, 0.3))
		if res := dress(t, b, Options{Strength: 1}); res.Slots[0].Surface != want {
			t.Errorf("a wall of %s is %s, want %s", name, res.Slots[0].Surface, want)
		}
	}
	b := model([]string{"stone"}, box(3, 1, 0.3))
	if res := dress(t, b, Options{Strength: 1, As: []As{{"stone", Stone}}}); res.Slots[0].Surface != Stone {
		t.Errorf("-as stone=stone gives %s", res.Slots[0].Surface)
	}
}

// TestPlankSeams checks that the seams of a broad board lie where Seams says, alike on both sides of its middle and with no sliver of a board at an edge, however wide and wherever it is and whichever boards of the tile it has.
func TestPlankSeams(t *testing.T) {
	for _, wide := range []float64{0.43, 0.5, 0.6, 0.68, 0.9, 1.3} {
		for seed := range uint64(4) {
			pos, tri, n := corners(box(1.6, 0.04, float32(wide)), math3d.TRS(math3d.Vec3{X: 3, Y: 0.4, Z: 0.37}, turned(math3d.Vec3{Y: 1}, 0.3), math3d.Vec3{X: 1, Y: 1, Z: 1}))
			across, at, width, ok := Seams(pos, 2)
			if !ok {
				t.Fatalf("%g m is one board", wide)
			}
			l := lay(pos, tri, layOut(pos, tri, n, seed), planks, "", natural[planks], nil)
			lo, hi := math.Inf(1), math.Inf(-1)
			for i, p := range pos {
				lo, hi = min(lo, dot(p, across)), max(hi, dot(p, across))
				if math.Abs(dot(l.u[i/3], across)) < 0.9 || math.Abs(l.v[i/3][1]) > 0.1 {
					continue
				}
				// How far the corner is from a seam, on the tile and by Seams.
				u, s := l.uv[i][0]*tileBoards-tileSeam, (dot(p, across)-at)/width
				if a, b := math.Abs(u-math.Round(u)), math.Abs(s-math.Round(s)); math.Abs(a-b) > 1e-4 {
					t.Fatalf("%g m: a corner is %g boards from a seam, Seams says %g", wide, a, b)
				}
			}
			left, right := (at-lo)/width, (hi-at)/width
			left, right = left-math.Floor(left+1e-4), right-math.Floor(right+1e-4)
			if math.Abs(left-right) > 1e-3 || left > 1e-3 && left < 0.49 {
				t.Errorf("%g m: the boards at the edges are %g and %g of one", wide, left, right)
			}
		}
	}
	pos, _, _ := corners(box(1.6, 0.04, 0.3), math3d.Mat4Identity())
	if _, _, _, ok := Seams(pos, 2); ok {
		t.Error("a board of 0.3 m has seams")
	}
}
