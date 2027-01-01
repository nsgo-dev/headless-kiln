package scenelay

import (
	"math"
	"math/rand/v2"
	"testing"
)

// drawn is a style's drawing, ready to use, for a lens or for a painted eye.
func drawn(t *testing.T, style string, lens bool) (*EyeArt, EyeStyle) {
	t.Helper()
	s, ok := EyeStyles[style]
	if !ok {
		t.Fatalf("no style %q", style)
	}
	a := s.Art
	if lens {
		a = s.Lidded()
	}
	a.White, a.Color, a.Line, a.Dark = RGB{1, 1, 1}, RGB{.2, .4, .1}, RGB{.01, .01, .01}, RGB{}
	a.Ready()
	return &a, s
}

// faces are what the eyes of the tests sit on: a wall, a round head, and a muzzle whose side turns away.
func faces() map[string]struct {
	s   Solid
	pos Vec
} {
	return map[string]struct {
		s   Solid
		pos Vec
	}{
		"flat":   {func(p Vec) float64 { return p[2] }, Vec{.05, .1, .01}},
		"ball":   {ball(.12), Vec{.05, .03, .1}},
		"muzzle": {egg(Vec{.06, .05, .16}), Vec{.045, .03, .06}},
	}
}

func TestEyesStandOnTheFace(t *testing.T) {
	for name, f := range faces() {
		for _, style := range EyeStyleNames {
			art, s := drawn(t, style, true)
			half := .016
			e, err := NewEye(f.s, art, EyePlace{Pos: f.pos, Up: Vec{0, 1, 0}, Half: half, Bulge: s.Bulge, Axis: 0, Blinks: true})
			if err != nil {
				t.Errorf("%s on %s: %v", style, name, err)
				continue
			}
			if d := math.Abs(f.s(e.mid)); d > 1e-6 {
				t.Errorf("%s on %s: its middle is %g off the face", style, name, d)
			}
			m := e.Mesh(false)
			edges := map[[2]uint32]int{}
			volume, far := 0.0, 0.0
			for k := 0; k < len(m.Indices); k += 3 {
				a, b, c := m.Indices[k], m.Indices[k+1], m.Indices[k+2]
				for _, q := range [3][2]uint32{{a, b}, {b, c}, {c, a}} {
					edges[q]++
				}
				p, q, r := sub(m.Positions[a], e.mid), sub(m.Positions[b], e.mid), sub(m.Positions[c], e.mid)
				volume += dot(p, cross(q, r)) / 6
			}
			for q, n := range edges {
				if n != 1 || edges[[2]uint32{q[1], q[0]}] != 1 {
					t.Errorf("%s on %s: edge %v is not shared by two triangles", style, name, q)
					break
				}
			}
			if volume <= 0 {
				t.Errorf("%s on %s: the lens is inside out", style, name)
			}
			for k, p := range m.Positions {
				if d := math.Abs(e.Dist(p)); d > .03*half {
					t.Errorf("%s on %s: vertex %d is %g of the eye off its own surface", style, name, k, d/half)
					break
				}
				far = max(far, f.s(p))
				if lo, hi := e.Bounds(); boxDist(p, lo, hi) > 0 {
					t.Errorf("%s on %s: vertex %v is outside the bounds", style, name, p)
				}
				q, _, lid := e.Shut(p)
				if h := f.s(q); lid && h < .01*half || !lid && h > -.01*half {
					t.Errorf("%s on %s: shut, a vertex (lid %v) is %g of the eye over the face", style, name, lid, h/half)
					break
				}
			}
			if want := s.Bulge * half; far < .7*want || far > 1.5*want {
				t.Errorf("%s on %s: the lens stands %g out, want about %g", style, name, far, want)
			}
			if n := len(m.Indices) / 3; n > 900 {
				t.Errorf("%s: %d triangles for one eye", style, n)
			}
		}
	}
}

func TestEyeIntervalHoldsTheDistance(t *testing.T) {
	for _, lens := range []bool{true, false} {
		art, s := drawn(t, "anime", lens)
		bulge := 0.0
		if lens {
			bulge = s.Bulge
		}
		e, err := NewEye(ball(.12), art, EyePlace{Pos: Vec{.05, .03, .1}, Up: Vec{0, 1, 0}, Half: .02, Bulge: bulge, Axis: 0})
		if err != nil {
			t.Fatal(err)
		}
		holds(t, "eye", e)
	}
}

// TestEyeLightsStandOnOneSide finds the highlight of an eye and of its reflection: both are on the viewer's left, and a look to the right moves both irises right.
func TestEyeLightsStandOnOneSide(t *testing.T) {
	art, s := drawn(t, "cartoon", true)
	art.LookX = .2
	half := .02
	e, err := NewEye(func(p Vec) float64 { return p[2] }, art, EyePlace{Pos: Vec{.05, 0, 0}, Up: Vec{0, 1, 0}, Half: half, Bulge: s.Bulge, Axis: 0})
	if err != nil {
		t.Fatal(err)
	}
	for _, mirrored := range []bool{false, true} {
		var light, pupil, nl, np float64
		for i := -40; i <= 40; i++ {
			for j := -40; j <= 40; j++ {
				x, y := float64(i)/40*half, float64(j)/40*half
				c := e.Color(Vec{.05 + x, y, 0}, mirrored)
				if mirrored {
					// The viewer sees the reflection turned about.
					x = -x
				}
				if r := math.Hypot(x/half/.84, y/half); r > .75 {
					continue
				}
				if c[2] > .9 && y > .2*half && math.Abs(x) < .6*half {
					light, nl = light+x, nl+1
				}
				if c[0]+c[1]+c[2] < .05 {
					pupil, np = pupil+x, np+1
				}
			}
		}
		if nl == 0 || np == 0 {
			t.Fatalf("mirrored %v: no highlight or no pupil", mirrored)
		}
		if light/nl > -.05*half {
			t.Errorf("mirrored %v: the highlight is %g of the eye to the right", mirrored, light/nl/half)
		}
		if pupil/np < .08*half {
			t.Errorf("mirrored %v: the pupil is %g of the eye to the right of the middle, want it to look right", mirrored, pupil/np/half)
		}
	}
}

func TestEyeNeedsAFace(t *testing.T) {
	art, s := drawn(t, "cartoon", true)
	for key, at := range map[string]EyePlace{
		"pos":    {Pos: Vec{0, 0, 2}, Half: .02},
		"radius": {Pos: Vec{0, 0, .02}, Half: .03},
	} {
		at.Up, at.Bulge, at.Axis = Vec{0, 1, 0}, s.Bulge, 0
		_, err := NewEye(ball(.02), art, at)
		le, ok := err.(*Error)
		if !ok || le.Key != key {
			t.Errorf("%s: got %v, want an error on it", key, err)
		}
	}
}

// holds checks at random places and distances that l's interval has its distances in it.
func holds(t *testing.T, name string, l Layer) {
	t.Helper()
	rnd := rand.New(rand.NewPCG(1, 2))
	dir := func() Vec { return unit(Vec{rnd.NormFloat64(), rnd.NormFloat64(), rnd.NormFloat64()}) }
	lo, hi := l.Bounds()
	size := norm(sub(hi, lo))
	// A jump of a ten-thousandth of the part is less than any grid sees.
	slack := 1e-4 * size
	bad := 0
	for range 60000 {
		p := Vec{}
		for a := range 3 {
			p[a] = lo[a] + (hi[a]-lo[a])*(1.6*rnd.Float64()-.3)
		}
		// Small balls too, which find a jump.
		r := size * .1 * max(math.Pow(rnd.Float64(), 4), 1e-4)
		a, b := l.Interval(p, r)
		here := l.Dist(p)
		// Deep inside, where no surface runs, a jump does no harm.
		if d := l.Dist(add(p, mul(dir(), r*rnd.Float64()))); max(d, here) > -.004 && (d < a-slack || d > b+slack) {
			if bad++; bad == 1 {
				t.Logf("%s: %v within %g of %v, where it is %v, is outside %v to %v", name, d, r, p, here, a, b)
			}
		}
		if here <= 0 && boxDist(p, lo, hi) > 0 {
			t.Fatalf("%s: %v is inside the part but outside its box", name, p)
		}
		lose := here + .1*size*(rnd.Float64()-.5)
		if v := l.Under(p, lose); v != here && (here < lose || v < lose) {
			t.Fatalf("%s: %v at %v under %v, want %v", name, v, p, lose, here)
		}
	}
	if bad > 0 {
		t.Errorf("%s: %d of 60000 distances lie outside their interval", name, bad)
	}
}
