package scenelook

import (
	"math"
	"testing"
)

// bronzed is the mean of a bronze's surface with the coat c on a steep face that is so open and so wet.
func bronzed(c Coat, open float64, w Water) (s Sample, spread float64) {
	return bronzedAt(c, Point{Open: open}, w)
}

// bronzedAt is bronzed where in says how open the face is and where it lies on a feather.
func bronzedAt(c Coat, in Point, w Water) (s Sample, spread float64) {
	l := NewLook(Named(Plain), 1, 0, []Coat{c}, 7)
	l.Fit(1, 0.4)
	const n = 64
	var sum, square float64
	for i := range n * n {
		p := [3]float64{float64(i%n) * 0.006, float64(i/n) * 0.006, 0.31}
		w.At = p
		w.From = c.From
		v := l.eval(&Point{P: p, Open: in.Open, Nest: in.Nest, Rim: in.Rim, Groove: in.Groove, Side: [3]float64{0, 0, 1}, Along: -1, Low: -1, Base: bronze, Rough: 0.35, Metal: 1, Texel: 0.002, Waters: []Water{w}}, false)
		for k := range s.Color {
			s.Color[k] += v.Color[k] / (n * n)
		}
		s.Rough, s.Metal = s.Rough+v.Rough/(n*n), s.Metal+v.Metal/(n*n)
		sum, square = sum+v.Color.luma()/(n*n), square+v.Color.luma()*v.Color.luma()/(n*n)
	}
	return s, math.Sqrt(max(0, square-sum*sum)) / sum
}

var bronze = RGB{0.27, 0.15, 0.06}

// TestPatinaGrows checks that patina is green, rough and no metal in a hollow and below it, passes through a dark film and leaves what is rubbed bare and bright, and that a larger amount never shows more metal.
func TestPatinaGrows(t *testing.T) {
	for _, c := range []Coat{{On: "patina", Amount: 0.5}, {Name: "patina", Amount: 0.5}} {
		hollow, _ := bronzed(c, 0.2, Water{Source: 0.9, Run: 0.9})
		if k := hollow.Color; k[1] < 1.2*k[0] || hollow.Metal > 0.3 || hollow.Rough < 0.75 {
			t.Errorf("a hollow is %.3f, %.2f rough and %.2f metal", k, hollow.Rough, hollow.Metal)
		}
		rubbed, _ := bronzed(c, 1, Water{Rub: 1, Worn: 1})
		if k := rubbed.Color; k.luma() < bronze.luma() || k[0] < 1.5*k[1] || rubbed.Metal < 0.95 {
			t.Errorf("a rubbed place is %.3f and %.2f metal", k, rubbed.Metal)
		}
		if film, _ := bronzed(Coat{On: c.On, Name: c.Name, Amount: 0.18}, 0.85, Water{Source: 0.2, Run: 0.2}); film.Color.luma() > 0.92*bronze.luma() || film.Color[1] > film.Color[0] {
			t.Errorf("where little water stands the metal is %.3f, want it darker than %.3f and not green", film.Color, bronze)
		}
	}
	last := 1.0
	for _, amount := range []float64{0.05, 0.25, 0.5, 0.75, 1} {
		s, _ := bronzed(Coat{On: "patina", Amount: amount}, 0.9, Water{Run: 0.15, Rub: 0.2})
		if s.Metal > last+1e-9 {
			t.Errorf("amount %v leaves more metal, %.3f, than a smaller one, %.3f", amount, s.Metal, last)
		}
		last = s.Metal
	}
	if last > 0.05 {
		t.Errorf("amount 1 leaves %.3f of the metal", last)
	}
}

// TestPatinaFollowsForm checks that the shape says where patina grows and noise only varies it: an open face keeps its metal all over, under no more than a thin bloom, what is a little sheltered is brown before a hollow is green, and a feather is green where it lies in among the others and bright along its edge.
func TestPatinaFollowsForm(t *testing.T) {
	c := Coat{Name: "patina", Amount: 0.5}
	open, spread := bronzed(c, 1, Water{Run: 0.16})
	if open.Metal < 0.55 || open.Color[1] > 0.85*open.Color[0] || spread > 0.3 {
		t.Errorf("an open face is %.3f and %.2f metal with a spread of %.2f", open.Color, open.Metal, spread)
	}
	last := open.Color[1] / open.Color[0]
	for _, o := range []float64{0.75, 0.55, 0.3} {
		s, _ := bronzed(c, o, Water{Run: 0.16})
		green := s.Color[1] / s.Color[0]
		if green < last {
			t.Errorf("%v open, the metal is %.3f, less green than where it is more open", o, s.Color)
		}
		last = green
	}
	if last < 1.2 {
		t.Errorf("a hollow has %.2f times as much green as red", last)
	}
	seam, _ := bronzedAt(c, Point{Open: 0.85, Groove: 1}, Water{Run: 0.16})
	edge, _ := bronzedAt(c, Point{Open: 0.85, Groove: 0.3}, Water{Run: 0.16})
	rim, _ := bronzedAt(c, Point{Open: 0.85, Rim: 1}, Water{Run: 0.16})
	if seam.Color[1] < 1.5*seam.Color[0] || seam.Metal > 0.3 {
		t.Errorf("the bottom of a seam is %.3f and %.2f metal, want it green", seam.Color, seam.Metal)
	}
	if edge.Color.luma() > 0.6*rim.Color.luma() || edge.Color[1] > edge.Color[0] {
		t.Errorf("beside a seam the metal is %.3f, want it dark and brown", edge.Color)
	}
	if rim.Color.luma() < bronze.luma() || rim.Metal < 0.95 {
		t.Errorf("along its edge a feather is %.3f and %.2f metal", rim.Color, rim.Metal)
	}
}

// TestWeatherStainsStone checks that stone out of doors is darker in its carving, greener at its foot and paler on its edges than on an open face, and stays itself there.
func TestWeatherStainsStone(t *testing.T) {
	l := NewLook(Named("stone"), 1, 0, []Coat{{On: "weather", Amount: 0.5}}, 7)
	l.Fit(1, 0.4)
	clean := NewLook(Named("stone"), 1, 0, nil, 7)
	clean.Fit(1, 0.4)
	mean := func(l *Look, in Point, w Water) (c RGB) {
		const n = 48
		for i := range n * n {
			in.P = [3]float64{float64(i%n) * 0.008, in.P[1], float64(i/n) * 0.008}
			w.At = in.P
			in.Side, in.Along, in.Low, in.Base, in.Rough, in.Texel, in.Waters = [3]float64{0, 0, 1}, -1, -1, RGB{0.4, 0.39, 0.36}, 0.8, 0.002, []Water{w}
			v := l.eval(&in, false)
			for k := range c {
				c[k] += v.Color[k] / (n * n)
			}
		}
		return c
	}
	high := [3]float64{0, 0.9, 0}
	face := mean(l, Point{P: high, Open: 1, Top: 1}, Water{})
	if bare := mean(clean, Point{P: high, Open: 1, Top: 1}, Water{}); face.luma() < 0.6*bare.luma() || face.luma() > bare.luma() {
		t.Errorf("an open face is %.3f of %.3f", face, bare)
	}
	if carved := mean(l, Point{P: high, Open: 0.5, Groove: 1, Top: 1}, Water{}); carved.luma() > 0.7*face.luma() {
		t.Errorf("carving is %.3f, an open face %.3f", carved, face)
	}
	if foot := mean(l, Point{Open: 1, Top: 1}, Water{}); foot[1]/foot[0] < 1.05*face[1]/face[0] {
		t.Errorf("the foot is %.3f, higher up it is %.3f", foot, face)
	}
	if edge := mean(l, Point{P: high, Open: 1, Top: 1}, Water{Rub: 1}); edge.luma() < face.luma() {
		t.Errorf("a rubbed edge is %.3f, an open face %.3f", edge, face)
	}
}

// TestProcessColours checks that color and film set a process's crust and its first film.
func TestProcessColours(t *testing.T) {
	wet := Water{Source: 1, Run: 1}
	if s, _ := bronzed(Coat{On: "patina", Amount: 1, Color: RGB{0.02, 0.05, 0.3}, HasColor: true}, 0.1, wet); s.Color[2] < 2*s.Color[1] {
		t.Errorf("a blue patina is %.3f", s.Color)
	}
	if s, _ := bronzed(Coat{On: "rust", Amount: 0.3, Film: RGB{0.3, 0, 0.3}, HasFilm: true}, 0.75, Water{Source: 0.2}); s.Color[2] < 1.2*s.Color[1] {
		t.Errorf("a purple film is %.3f", s.Color)
	}
}

// TestProcessStains checks that run-off from another material tints where it comes down and leaves the rest alone.
func TestProcessStains(t *testing.T) {
	c := Coat{On: "rust", From: "steel", Amount: 0.5}
	dry, _ := bronzed(c, 0.2, Water{Source: 1})
	for k := range bronze {
		if math.Abs(dry.Color[k]-bronze[k]) > 1e-9 {
			t.Fatalf("run-off stains a dry place: %.3f", dry.Color)
		}
	}
	if wet, _ := bronzed(c, 1, Water{Run: 0.8}); wet.Color[2]/wet.Color[0] > 0.9*bronze[2]/bronze[0] || wet.Color == bronze {
		t.Errorf("run-off leaves %.3f of %.3f", wet.Color, bronze)
	}
}

// TestCavityFillsUp checks that a coat in the cavities fills them as its amount grows and does not break out in spots on what lies open.
func TestCavityFillsUp(t *testing.T) {
	for _, amount := range []float64{0.5, 0.62, 0.8, 0.9} {
		c := Coat{On: "cavity", Amount: amount, Color: RGB{0.1, 0.3, 0.2}, HasColor: true}
		if open, spread := bronzed(c, 1, Water{}); spread > 1e-6 || math.Abs(open.Color[0]-bronze[0]) > 1e-9 {
			t.Errorf("amount %v: an open face is %.3f with a spread of %.3f", amount, open.Color, spread)
		}
		if deep, _ := bronzed(c, 0.2, Water{}); deep.Metal > 0.2 {
			t.Errorf("amount %v: a hollow keeps %.3f of its metal", amount, deep.Metal)
		}
	}
	if s, _ := bronzed(Coat{On: "cavity", Amount: 1, Color: RGB{0.1, 0.3, 0.2}, HasColor: true}, 1, Water{}); s.Metal > 0.1 {
		t.Errorf("amount 1 leaves %.3f of the metal of an open face", s.Metal)
	}
}
