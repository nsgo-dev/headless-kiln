package typeface

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/typeface/typefacetest"
)

func area(loops [][]Pt) (sum float64, outer, holes int) {
	for _, l := range loops {
		a := 0.0
		for i, p := range l {
			q := l[(i+1)%len(l)]
			a += (p.X*q.Y - q.X*p.Y) / 2
		}
		if sum += a; a > 0 {
			outer++
		} else {
			holes++
		}
	}
	return sum, outer, holes
}

func TestGlyph(t *testing.T) {
	f, err := Parse("small", typefacetest.Collect(typefacetest.Letters)[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		r            rune
		area         float64
		outer, holes int
	}{
		{'口', .8*.76 - .6*.56, 1, 1},
		// The strokes overlap each other and the frame, and count once.
		{'田', .8*.76 - .6*.56 + .08*.56 + .6*.08 - .08*.08, 1, 4},
		{'々', 2 * .4 * .4, 2, 0},
		{'I', .2 * .7, 1, 0},
	} {
		g, err := f.Glyph(c.r, 4)
		if err != nil {
			t.Fatal(err)
		}
		if a, o, h := area(g.Loops); math.Abs(a-c.area) > .002 || o != c.outer || h != c.holes || g.Advance != 1 {
			t.Errorf("%c: %d outlines and %d holes of %.4f, want %d, %d, %.4f; advance %g", c.r, o, h, a, c.outer, c.holes, c.area, g.Advance)
		}
	}
	if got := string(f.Missing("田 I 麺麺")); got != "麺" {
		t.Errorf("missing %q", got)
	}
}

func TestUnion(t *testing.T) {
	sq := func(x, y, w float64) []Pt { return []Pt{{x, y}, {x + w, y}, {x + w, y + w}, {x, y + w}} }
	star := make([]Pt, 5)
	for i := range star {
		star[i] = Pt{math.Cos(float64(i) * 4 * math.Pi / 5), math.Sin(float64(i) * 4 * math.Pi / 5)}
	}
	for _, c := range []struct {
		name         string
		loops        [][]Pt
		area         float64
		outer, holes int
	}{
		{"two that cross", [][]Pt{sq(0, 0, 1), sq(.5, .5, 1)}, 1.75, 1, 0},
		{"the same twice", [][]Pt{sq(0, 0, 1), sq(0, 0, 1)}, 1, 1, 0},
		{"side by side", [][]Pt{sq(0, 0, 1), sq(1, 0, 1)}, 2, 1, 0},
		{"half a side", [][]Pt{sq(0, 0, 1), sq(1, .5, 1)}, 2, 1, 0},
		{"one within", [][]Pt{sq(0, 0, 1), sq(.25, .25, .5)}, 1, 1, 0},
		// The middle of the star is gone round twice.
		{"a star", [][]Pt{star}, 1.1226, 1, 0},
	} {
		if a, o, h := area(Union(c.loops)); math.Abs(a-c.area) > .001 || o != c.outer || h != c.holes {
			t.Errorf("%s: %d outlines and %d holes of %.4f, want %d, %d, %.4f", c.name, o, h, a, c.outer, c.holes, c.area)
		}
	}
}

func TestLay(t *testing.T) {
	f, err := Parse("small", typefacetest.Collect(typefacetest.Letters)[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		t    Text
		w, h float64
	}{
		{Text{Text: "口田"}, 1.8, .76},
		{Text{Text: "口\n田"}, .8, .76 + lineStep},
		{Text{Text: "口田", Vertical: true}, .8, 1.76},
		{Text{Text: "口\n田", Vertical: true}, .8 + lineStep, .76},
	} {
		l, err := f.Lay(c.t, 4)
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := Bounds(l)
		if math.Abs(hi.X-lo.X-c.w) > 1e-3 || math.Abs(hi.Y-lo.Y-c.h) > 1e-3 || math.Abs(lo.X+hi.X) > 1e-3 || math.Abs(lo.Y+hi.Y) > 1e-3 {
			t.Errorf("%+v lies from %v to %v", c.t, lo, hi)
		}
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	was := Dirs
	Dirs = func() []string { return []string{dir} }
	defer func() { Dirs = was }()
	made := typefacetest.Collect(typefacetest.Glyphs{'I': typefacetest.Letters['I']}, typefacetest.Letters)
	for i, name := range []string{"one.ttf", "two.ttf", "both.ttc"} {
		if err := os.WriteFile(filepath.Join(dir, name), made[i], 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, f := range Find("口 I", false) {
		got = append(got, filepath.Base(f.Ref))
	}
	if s := strings.Join(got, " "); s != "both.ttc#1 two.ttf" {
		t.Errorf("found %s", s)
	}
	for ref, want := range map[string]string{"both.ttc": "font both.ttc has no 口; ", "both.ttc#2": "numbers 0 to 1", "one.ttf#1": "one font", "none.ttf": "none.ttf", "both.ttc#1": ""} {
		f, err := Load(ref, dir)
		if err == nil {
			_, err = f.Lay(Text{Text: "口"}, 4)
		}
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", ref, err, want)
		}
	}
	for ref, want := range map[string]bool{"a.TTF": true, "a.ttc#3": true, "bold": false, "a.woff": false} {
		if IsFile(ref) != want {
			t.Errorf("IsFile(%q) is %v", ref, !want)
		}
	}
}
