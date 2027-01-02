package sceneplume

import (
	"errors"
	"math"
	"testing"
)

// capsule is a body along Z from a to b, r thick.
func capsule(a, b, r float64) Solid {
	return func(p Vec) float64 {
		return norm(sub(p, Vec{0, 0, clamp(p[2], a, b)})) - r
	}
}

func wingAt(t *testing.T, s Spec, body Solid) *Plumage {
	t.Helper()
	p, err := Wing(&s, WingPlace{Shoulder: Vec{.05, .03, .1}, Length: .5, Out: Vec{1, 0, 0}, Rear: Vec{0, 0, -1}, Up: Vec{0, 1, 0}, Back: Vec{0, 0, -1}, Face: unit(Vec{1, .3, 0}, Vec{}), Body: body}, 7)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// sealed fails where an edge of a feather with two sides is not shared by two triangles that run it both ways, points in one place counting as one.
func sealed(t *testing.T, p *Plumage) {
	t.Helper()
	pos, nrm, idx := p.Mesh()
	id := map[Vec]int{}
	edges := map[[2]int]int{}
	at := func(i uint32) int {
		if _, ok := id[pos[i]]; !ok {
			id[pos[i]] = len(id)
		}
		return id[pos[i]]
	}
	for i := 0; i < len(idx); i += 3 {
		if f := p.mesh.owner[i/3]; f >= 0 && p.feathers[f].lid {
			continue
		}
		for k := range 3 {
			a, b := at(idx[i+k]), at(idx[i+(k+1)%3])
			if a != b {
				edges[[2]int{a, b}]++
			}
		}
	}
	open := 0
	for e, n := range edges {
		if edges[[2]int{e[1], e[0]}] != n {
			open++
		}
	}
	if open > 0 {
		t.Errorf("%s: %d of %d edges are open", p.Shape, open, len(edges))
	}
	for i, n := range nrm {
		if math.Abs(norm(n)-1) > 1e-6 {
			t.Fatalf("%s: normal %d is %v", p.Shape, i, n)
		}
	}
}

// shown is the share of the feathers some of whose upper side meets a ray that comes along one of looks from outside, over ten places on each triangle.
func shown(p *Plumage, looks ...func(q Vec) Vec) float64 {
	seen := map[int32]bool{}
	m := &p.mesh
	for t := range m.owner {
		if m.owner[t] < 0 || !m.top[t] || seen[m.owner[t]] {
			continue
		}
		a, b, c := p.corners(t)
		for k := range 16 {
			i, j := k%4, k/4
			if i+j > 3 {
				continue
			}
			u, v := (float64(i)+.25)/4, (float64(j)+.25)/4
			q := add(add(mul(a, 1-u-v), mul(b, u)), mul(c, v))
			for _, look := range looks {
				if !p.tree.Any(q, mul(look(q), -1), 1e-5, 10) {
					seen[m.owner[t]] = true
				}
			}
		}
	}
	return float64(len(seen)) / float64(len(p.feathers))
}

// TestWing lays a wing spread, half closed and folded: every feather is closed, moves by its root and can be seen from outside, so the rows read one by one.
func TestWing(t *testing.T) {
	body := capsule(-.2, .15, .07)
	for _, fold := range []float64{0, .5, 1} {
		for _, style := range []string{"soft", "plate"} {
			p := wingAt(t, Spec{Fold: fold, Style: style}, body)
			sealed(t, p)
			// A folded wing shows fewer and larger coverts.
			if got := p.Feathers(); got < 25+20 || fold < .6 && got < 25+60 {
				t.Errorf("fold %v: %d feathers", fold, got)
			}
			face := Vec{0, 1, 0}
			if fold > .6 {
				face = unit(Vec{1, .3, 0}, Vec{})
			}
			looks, want := []func(Vec) Vec{func(Vec) Vec { return mul(face, -1) }}, .62
			if fold < .6 {
				// The under coverts of an open wing show from below.
				looks, want = append(looks, func(Vec) Vec { return face }), .8
			}
			if got := shown(p, looks...); got < want {
				t.Errorf("fold %v, %s: %.0f%% of the feathers show from outside, want %.0f%%", fold, style, 100*got, 100*want)
			}
			lo, hi := p.Bounds()
			if fold == 0 && hi[0]-lo[0] < .42 {
				t.Errorf("a spread wing of 0.5 m reaches %.2f m out", hi[0]-lo[0])
			}
			if fold == 1 && (hi[0] > .16 || lo[2] > -.17) {
				t.Errorf("a folded wing reaches from %v to %v", lo, hi)
			}
			if fold == 1 {
				under := 0
				for _, q := range p.mesh.pos {
					if body(q) < -.004 {
						under++
					}
				}
				if share := float64(under) / float64(len(p.mesh.pos)); share > .03 {
					t.Errorf("%.0f%% of a folded wing is inside the body", 100*share)
				}
			}
		}
	}
}

// TestCoat covers a body: the feathers run to the tail, each tip on the next row's roots, and leave no bare skin.
func TestCoat(t *testing.T) {
	body := capsule(-.2, .2, .08)
	s := Spec{Size: &[2]float64{.03, .06}}
	p, err := Coat(&s, []CoatBody{{Solid: body, Line: []Vec{{0, 0, .27}, {0, 0, -.27}}, Reach: 1}}, 3)
	if err != nil {
		t.Fatal(err)
	}
	sealed(t, p)
	for i, f := range p.feathers {
		if a, b := f.at(0, 0, 0), f.at(1, 0, 0); b[2] > a[2] {
			t.Fatalf("feather %d runs from %v to %v, towards the head", i, a, b)
		}
		if d := body(f.at(1, 0, 0)); d < 0 || d > .012 {
			t.Fatalf("the tip of feather %d is %.4f m off the body", i, d)
		}
	}
	bare, n := 0, 0
	for z := -.17; z < .2; z += .004 {
		for a := 0.; a < 2*math.Pi; a += .07 {
			out := Vec{math.Sin(a), math.Cos(a), 0}
			n++
			if !p.Covers(add(mul(out, .08), Vec{0, 0, z}), out, .05) {
				bare++
			}
		}
	}
	if share := float64(bare) / float64(n); share > .01 {
		t.Errorf("%.1f%% of the body is bare", 100*share)
	}
	if got := shown(p, func(q Vec) Vec { return unit(Vec{-q[0], -q[1], 0}, Vec{}) }); got < .97 {
		t.Errorf("only %.0f%% of the feathers show", 100*got)
	}
}

// TestScales lays a reptile's scales, whose rows run on straight and which stay thick, and the plates of a belly in one column, each across all of the stretch they are given and close to the body.
func TestScales(t *testing.T) {
	body, line := capsule(-.2, .2, .08), []Vec{{0, 0, .27}, {0, 0, -.27}}
	s := Spec{Style: "scale", Size: &[2]float64{.03, .06}}
	p, err := Coat(&s, []CoatBody{{Solid: body, Line: line, Reach: 1}}, 3)
	if err != nil {
		t.Fatal(err)
	}
	sealed(t, p)
	for i, f := range p.feathers {
		if f.broad || f.soft != 0 || len(f.cuts) > 0 {
			t.Fatalf("scale %d is %+v", i, f)
		}
		if d := body(f.at(1, 0, 0)); d < 0 || d > .012 {
			t.Fatalf("the tip of scale %d is %.4f m off the body", i, d)
		}
	}
	one := 1
	s = Spec{Style: "scale", Count: &one, Size: &[2]float64{.06, .06}, Range: &[2]float64{.2, .8}, Around: &[2]float64{2.2, 4.08}}
	if p, err = Coat(&s, []CoatBody{{Solid: body, Line: line, Reach: 1}}, 3); err != nil {
		t.Fatal(err)
	}
	sealed(t, p)
	if n := p.Feathers(); n < 8 || n > 24 {
		t.Errorf("the belly has %d plates", n)
	}
	for i, f := range p.feathers {
		if !f.broad {
			t.Fatalf("plate %d is %.3f m long and %.3f m wide", i, f.length, f.half[0]+f.half[1])
		}
		for _, side := range []float64{-1, 1} {
			// Its edges lie on the body from its root on, and no gap opens under or beside them.
			for _, s := range []float64{.02, .25, .5} {
				if d := body(f.at(s, side*f.edge(s, side), 0)); d > .004 || f.edge(s, side) < .99*f.half[0] {
					t.Errorf("the edge of plate %d is %.4f m off the body and %.3f of %.3f m out at %g of its length", i, d, f.edge(s, side), f.half[0], s)
				}
			}
			q := f.at(.5, side*f.edge(.5, side), 0)
			if a := math.Atan2(math.Abs(q[0]), -q[1]); math.Abs(a-.94) > .12 {
				t.Errorf("plate %d reaches %.2f rad round, want .94", i, a)
			}
			for _, y := range []float64{0, .25, .5, .75, 1} {
				if d := body(f.at(.5, y*side*f.edge(.5, side), 0)); d < 0 || d > .02 {
					t.Fatalf("plate %d is %.4f m off the body, %g of the way to its edge", i, d, y)
				}
			}
		}
	}
}

// TestFit holds a bird's feathers to fewer and fewer triangles: each vane loses some first, then the coat has fewer and larger feathers, which still leave no gap in a wing, and no budget brings all of them back.
func TestFit(t *testing.T) {
	body := capsule(-.2, .2, .08)
	coat, err := Coat(&Spec{Size: &[2]float64{.03, .06}}, []CoatBody{{Solid: body, Line: []Vec{{0, 0, .27}, {0, 0, -.27}}, Reach: 1}}, 3)
	if err != nil {
		t.Fatal(err)
	}
	wing := wingAt(t, Spec{}, body)
	all, count := []*Plumage{coat, wing}, []int{1, 2}
	total := func() int { return coat.Triangles() + 2*wing.Triangles() }
	full, feathers := total(), coat.Feathers()
	for _, share := range []float64{.8, .6, .5, .9} {
		budget := int(share * float64(full))
		if err := Fit(all, count, budget); err != nil {
			t.Fatal(err)
		}
		if got := total(); got > budget || got < budget/2 {
			t.Errorf("%d triangles for a budget of %d", got, budget)
		}
		if fewer := coat.Feathers() < feathers; fewer != (share < .55) {
			t.Errorf("at %.0f%% the coat has %d of %d feathers", 100*share, coat.Feathers(), feathers)
		}
		sealed(t, wing)
	}
	if err := Fit(all, count, 0); err != nil || total() != full || coat.Feathers() != feathers {
		t.Errorf("without a budget there are %d of %d triangles: %v", total(), full, err)
	}
}

// TestPlateNormals asks for the normals across a plate: they change a little from one texel to the next, its edges and its rib included, so that no crease shows the steps of the texels.
func TestPlateNormals(t *testing.T) {
	p := wingAt(t, Spec{Style: "plate"}, nil)
	const texel = .0008
	for i, f := range p.feathers {
		if f.kind != flightFeather {
			continue
		}
		// on is the place of the feather's own upper side nearest q: the mesh runs beside its curve, as near to another feather.
		on := func(q Vec) Vec {
			best, at := math.Inf(1), q
			for t, id := range p.mesh.owner {
				if int(id) != i || !p.mesh.top[t] {
					continue
				}
				a, b, c := p.corners(t)
				o, _ := closest(q, a, b, c)
				if d := norm(sub(q, o)); d < best {
					best, at = d, o
				}
			}
			return at
		}
		var last Vec
		for y := -.95 * f.edge(.5, -1); y < .95*f.edge(.5, 1); y += .5 * texel {
			n := p.Normal(on(f.at(.5, y, f.high(.5, y/f.edge(.5, y), true))), unit(f.slope(.5, y), Vec{}), texel)
			if last != (Vec{}) && dot(n, last) < math.Cos(.35) {
				t.Fatalf("feather %d turns %.2f rad within half a texel at %.4f", i, math.Acos(dot(n, last)), y)
			}
			last = n
		}
	}
}

func TestFanAndPlume(t *testing.T) {
	for _, n := range []int{1, 2, 7, 12} {
		p, err := Fan(&Spec{Count: &n}, FanPlace{Along: Vec{0, 0, -1}, Up: Vec{0, 1, 0}, Length: .2}, 5)
		if err != nil {
			t.Fatal(err)
		}
		sealed(t, p)
		q, err := Plume(&Spec{Count: &n}, []Vec{{0, 0, 0}, {0, .05, -.1}, {0, 0, -.2}}, Vec{0, 1, 0}, 5)
		if err != nil {
			t.Fatal(err)
		}
		sealed(t, q)
		if q.Feathers() != n {
			t.Errorf("a plume of %d has %d feathers", n, q.Feathers())
		}
	}
}

func TestSpecErrors(t *testing.T) {
	two, wide := 2, 9.
	for _, c := range []struct {
		shape, key string
		s          Spec
	}{
		{"wing", "count", Spec{Count: &two}}, {"wing", "primaries", Spec{Primaries: &two}}, {"fan", "fold", Spec{Fold: 1}}, {"fan", "spread", Spec{Spread: &wide}}, {"plume", "style", Spec{Style: "fur"}}, {"plumage", "count", Spec{Count: new(int)}}, {"plumage", "size", Spec{Size: &[2]float64{0, 1}}}, {"plumage", "range", Spec{Range: &[2]float64{.5, .2}}},
	} {
		if e, ok := errors.AsType[*Error](c.s.check(c.shape)); !ok || e.Key != c.key || e.Fix == "" {
			t.Errorf("%s %s: got %v", c.shape, c.key, c.s.check(c.shape))
		}
	}
}

// TestBeside checks that a place counts as a seam only where another feather stands over it close by, and that some of every wing and coat does.
func TestBeside(t *testing.T) {
	body := capsule(-.2, .15, .07)
	p := wingAt(t, Spec{Fold: .5}, body)
	const reach = .002
	// Weighed by area: the mesh is finer along the edges of a feather.
	seams, all := 0.0, 0.0
	for i := 0; i < len(p.mesh.owner); i += 7 {
		own := p.mesh.owner[i]
		if own < 0 || !p.mesh.top[i] {
			continue
		}
		a, b, c := p.corners(i)
		q, area := mul(add(add(a, b), c), 1./3), cross(sub(b, a), sub(c, a))
		out := unit(area, Vec{})
		near := math.Inf(1)
		for j, id := range p.mesh.owner {
			if id == own {
				continue
			}
			a, b, c := p.corners(j)
			o, _ := closest(q, a, b, c)
			near = min(near, norm(sub(q, o)))
		}
		got := p.Beside(q, out, reach)
		if got < 0 || got > 1 || got > 0 && near > reach+1e-4 {
			t.Fatalf("triangle %d is %.2f of a seam with the next feather %.4f m off", i, got, near)
		}
		all += norm(area)
		if got > .5 {
			seams += norm(area)
		}
	}
	if share := seams / all; share < .01 || share > .5 {
		t.Errorf("%.1f%% of the feathers' upper sides lies in seams", 100*share)
	}
}

// TestCastNormal checks that a cast feather has wider barbs than a grown one, shallow ones, and none where a map would show them as bars.
func TestCastNormal(t *testing.T) {
	p := wingAt(t, Spec{}, nil)
	for i, f := range p.feathers {
		if f.kind != flightFeather {
			continue
		}
		pitch := min(1.7*f.pitch(), .2*f.half[1])
		// Normals half a barb apart lean opposite ways where there are barbs, and the same way on a smooth vane.
		turn := func(texel float64) (most float64) {
			half := pitch / 2 / f.length
			for s := .3; s < .7; s += .002 {
				var n [2]Vec
				for k := range n {
					s := s + float64(k)*half
					y := .5 * f.edge(s, 1)
					q, out := f.at(s, y, f.high(s, .5, true)), unit(f.slope(s, y), Vec{})
					if int(p.mesh.owner[p.facing(q, out).tri]) == i {
						n[k] = p.CastNormal(q, out, texel)
					}
				}
				if n[0] != (Vec{}) && n[1] != (Vec{}) {
					most = max(most, math.Acos(min(1, dot(n[0], n[1])))/2)
				}
			}
			return most
		}
		if fine := turn(pitch / 8); fine < .08 || fine > .35 {
			t.Errorf("the barbs of feather %d turn its normals by %.3f rad", i, fine)
		}
		if coarse := turn(pitch / 3); coarse > .03 {
			t.Errorf("feather %d has bars three texels wide that turn its normals by %.3f rad", i, coarse)
		}
		return
	}
}
