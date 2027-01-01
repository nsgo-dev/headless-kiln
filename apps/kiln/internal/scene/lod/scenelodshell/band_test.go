package scenelodshell

import (
	"math"
	"reflect"
	"testing"
)

// strap adds the closed bar that follows line, a line in the plane z = 0, thick through it and wide along z.
func (s *shape) strap(line []Vec, thick, wide float64) {
	across := Vec{0, 0, 1}
	rings := make([][4]Vec, len(line))
	for k := range line {
		before, after := line[max(k-1, 0)], line[min(k+1, len(line)-1)]
		through := cross(across, unit(sub(after, before)))
		if k > 0 && k < len(line)-1 {
			// A mitre keeps the bar as thick at a corner as along its lengths.
			through = scale(through, 1/math.Sqrt((1+dot(unit(sub(line[k], before)), unit(sub(after, line[k]))))/2))
		}
		for i, c := range [4][2]float64{{-1, -1}, {-1, 1}, {1, 1}, {1, -1}} {
			rings[k][i] = add(line[k], add(scale(through, c[0]*thick/2), scale(across, c[1]*wide/2)))
		}
	}
	quad := func(a, b, c, d, from Vec) {
		n := unit(cross(sub(b, a), sub(c, a)))
		if dot(n, sub(mean([]Vec{a, b, c, d}), from)) < 0 {
			b, d, n = d, b, scale(n, -1)
		}
		s.tri(0, [3]Vec{a, b, c}, [3]Vec{n, n, n}, [3][2]float64{})
		s.tri(0, [3]Vec{a, c, d}, [3]Vec{n, n, n}, [3][2]float64{})
	}
	for k := range len(line) - 1 {
		p, q := rings[k], rings[k+1]
		middle := mean(append(p[:], q[:]...))
		for i := range 4 {
			j := (i + 1) % 4
			quad(p[i], p[j], q[j], q[i], middle)
		}
	}
	for _, end := range [2][2]int{{0, 1}, {len(line) - 1, len(line) - 2}} {
		r := rings[end[0]]
		quad(r[0], r[1], r[2], r[3], line[end[1]])
	}
}

// arc returns n+1 spots along deg degrees of a circle of radius r, the middle of it at the top.
func arc(r, deg float64, n int) []Vec {
	out := make([]Vec, n+1)
	for i := range out {
		a := (90 + deg*(0.5-float64(i)/float64(n))) * math.Pi / 180
		out[i] = Vec{r * math.Cos(a), r * math.Sin(a), 0}
	}
	return out
}

// bracket returns n spots along each of the two sides of a right angle.
func bracket(n int) []Vec {
	var out []Vec
	for i := range n {
		out = append(out, Vec{0, 1 - float64(i)/float64(n), 0})
	}
	for i := range n + 1 {
		out = append(out, Vec{float64(i) / float64(n), 0, 0})
	}
	return out
}

// bar makes the source of one strap.
func bar(line []Vec, thick, wide float64) (*Source, []int32) {
	s := &shape{}
	s.strap(line, thick, wide)
	s.UVs = nil
	return &s.Source, s.Shells()[0]
}

// TestBandRedraw holds bent bars to being redrawn over few straight lengths: closed, facing out, within the bound, and with fewer lengths the looser it is.
func TestBandRedraw(t *testing.T) {
	for name, c := range map[string]struct {
		line []Vec
		// loose is a bound that fewest lengths meet.
		loose  float64
		fewest int
	}{
		"arch":    {arc(1, 180, 40), 0.3, 3},
		"hook":    {arc(1, 270, 40), 0.3, 4},
		"bracket": {bracket(12), 0.06, 2},
	} {
		t.Run(name, func(t *testing.T) {
			s, tris := bar(c.line, 0.05, 0.3)
			b := FindBand(s, tris)
			if b == nil {
				t.Fatal("no band")
			}
			last := 0
			for _, bound := range []float64{c.loose, 0.12, 0.06} {
				f, ok := b.At(bound)
				if !ok {
					t.Fatalf("no band within %g", bound)
				}
				if f.Error > bound || f.Lengths() < last || f.Triangles != 8*f.Lengths()+4 {
					t.Errorf("within %g: %d lengths of %d triangles and an error of %.3f, after %d lengths", bound, f.Lengths(), f.Triangles, f.Error, last)
				}
				if last == 0 && f.Lengths() > c.fewest {
					t.Errorf("%d lengths within %g, want at most %d", f.Lengths(), bound, c.fewest)
				}
				last = f.Lengths()
				faces := f.Faces(0)
				if len(faces) != f.Triangles {
					t.Errorf("%d faces of %d triangles", len(faces), f.Triangles)
				}
				checkSolid(t, s, tris, faces, bound+0.02)
				if again, _ := FindBand(s, tris).At(bound); !reflect.DeepEqual(again.Faces(0), faces) {
					t.Error("the band comes out differently the second time")
				}
			}
			if _, ok := b.At(1e-6); ok && name != "bracket" {
				t.Error("a band of few lengths lies within nothing of a round bend")
			}
		})
	}
}

// TestBandSides holds the sides of a band to being told apart and left out one by one.
func TestBandSides(t *testing.T) {
	s, tris := bar(arc(1, 180, 40), 0.05, 0.3)
	b := FindBand(s, tris)
	if b == nil {
		t.Fatal("no band")
	}
	inner, outer := b.Side(Vec{0, 0.975, 0}, Vec{0, -1, 0}), b.Side(Vec{0, 1.025, 0}, Vec{0, 1, 0})
	back, front := b.Side(Vec{0, 1, -0.15}, Vec{0, 0, -1}), b.Side(Vec{0, 1, 0.15}, Vec{0, 0, 1})
	if got := (Sides(1)<<inner | 1<<outer | 1<<back | 1<<front); got != 15 {
		t.Fatalf("the sides are %d, %d, %d and %d, want four of their own", inner, outer, back, front)
	}
	if n := b.Side(Vec{0, 1, 0.15}, unit(Vec{0, 1, 1})); n != -1 {
		t.Errorf("a bevel is side %d", n)
	}
	f, _ := b.At(0.1)
	bare := Sides(1) << inner
	faces := f.Faces(bare)
	if want := f.Triangles - 2*f.Lengths(); len(faces) != want || bare.Len() != 1 {
		t.Errorf("%d faces without the inner side, want %d", len(faces), want)
	}
	for _, x := range faces {
		p := mean([]Vec{x.V[0].Pos, x.V[1].Pos, x.V[2].Pos})
		n := unit(cross(sub(x.V[1].Pos, x.V[0].Pos), sub(x.V[2].Pos, x.V[0].Pos)))
		if dot(n, unit(Vec{p[0], p[1], 0})) < -0.5 {
			t.Errorf("a face at %v looks inward along %v", p, n)
		}
	}
}

// TestBandNone holds what is no bent bar to not counting as one.
func TestBandNone(t *testing.T) {
	straight := make([]Vec, 21)
	for i := range straight {
		straight[i] = Vec{float64(i) / 10, 0, 0}
	}
	thick := &shape{}
	thick.strap(arc(1, 180, 40), 0.8, 0.3)
	beveled := &shape{}
	beveled.box(Vec{}, Vec{1, 2, 3}, 0.05)
	ball := &shape{}
	ball.lathe(Vec{}, profiles["dome"], 32)
	strap := &shape{}
	strap.strap(straight, 0.05, 0.3)
	open := &shape{}
	open.strap(arc(1, 180, 40), 0.05, 0.3)
	open.Tris, open.Parts = open.Tris[1:], open.Parts[1:]
	textured := &shape{}
	textured.strap(arc(1, 180, 40), 0.05, 0.3)
	for name, s := range map[string]*shape{"straight": strap, "thick": thick, "box": beveled, "dome": ball, "open": open, "textured": textured} {
		if name != "textured" {
			s.UVs = nil
		}
		if FindBand(&s.Source, s.Shells()[0]) != nil {
			t.Errorf("the %s shell counts as a band", name)
		}
	}
}

// TestBoxFull holds a box to telling how much of it its shell fills, and to leaving out the sides asked.
func TestBoxFull(t *testing.T) {
	solid := &shape{}
	solid.box(Vec{}, Vec{1, 2, 3}, 0.05)
	solid.UVs = nil
	b := FindBox(&solid.Source, solid.Shells()[0])
	if b == nil || b.Full < 0.97 || b.Full > 1 {
		t.Fatalf("the bevelled box fills %+v", b)
	}
	up := b.Side(Vec{}, Vec{0, 1, 0})
	if faces := b.Faces(1 << up); len(faces) != BoxTriangles-2 {
		t.Errorf("%d faces without the top", len(faces))
	} else {
		for _, f := range faces {
			if f.V[0].Normal[1] > 0.9 {
				t.Errorf("a face at %v looks up", f.V[0].Pos)
			}
		}
	}
	s, tris := bar(arc(1, 180, 40), 0.05, 0.3)
	if arch := FindBox(s, tris); arch != nil && arch.Full > 0.2 {
		t.Errorf("an arch fills %.2f of its box", arch.Full)
	}
}
