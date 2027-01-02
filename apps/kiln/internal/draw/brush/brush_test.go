package brush

import (
	"math"
	"strings"
	"testing"
)

func TestEveryLetterIsWritten(t *testing.T) {
	all := Letters()
	if len(all) < 300 {
		t.Errorf("%d letters", len(all))
	}
	for _, r := range all {
		for _, vertical := range []bool{false, true} {
			k, err := Text{Text: string(r), Vertical: vertical}.Ink()
			if err != nil {
				t.Errorf("%c: %v", r, err)
				continue
			}
			lo, hi := k.Bounds()
			if w, h := hi.X-lo.X, hi.Y-lo.Y; !(w > .03 && w < 1.15 && h > .03 && h < 1.25) {
				t.Errorf("%c (vertical %t) is %.2f by %.2f", r, vertical, w, h)
			}
			area := 0.0
			for _, l := range k.Outlines(.02, .002) {
				for i, p := range l {
					q := l[(i+1)%len(l)]
					area += (q.X*p.Y - p.X*q.Y) / 2
				}
			}
			if !(area > .004 && area < .5) {
				t.Errorf("%c (vertical %t) has %.4f of ink", r, vertical, area)
			}
		}
	}
}

func TestMissingLettersAreNamed(t *testing.T) {
	_, err := Text{Text: "鬱 Tea ψ 鬱"}.Ink()
	if err == nil || !strings.Contains(err.Error(), "no strokes for 鬱 ψ:") {
		t.Errorf("got %v", err)
	}
	if _, err := (Text{Text: " \n "}).Ink(); err == nil {
		t.Error("blank text was written")
	}
}

func TestLines(t *testing.T) {
	size := func(x Text) (w, h float64) {
		t.Helper()
		k, err := x.Ink()
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := k.Bounds()
		return hi.X - lo.X, hi.Y - lo.Y
	}
	if w, h := size(Text{Text: "やきとり"}); w < 3*h {
		t.Errorf("a line is %.2f by %.2f", w, h)
	}
	if w, h := size(Text{Text: "やきとり", Vertical: true}); h < 3*w {
		t.Errorf("a column is %.2f by %.2f", w, h)
	}
	_, one := size(Text{Text: "Tea"})
	if _, two := size(Text{Text: "Tea\nTea"}); math.Abs(two-one-lineStep) > .05 {
		t.Errorf("a second line adds %.2f", two-one)
	}
	for align, want := range map[string]func(lo, hi float64) bool{
		"left":   func(lo, _ float64) bool { return lo > -.1 },
		"right":  func(_, hi float64) bool { return hi < .1 },
		"center": func(lo, hi float64) bool { return math.Abs(lo+hi) < .1 },
	} {
		k, err := Text{Text: "Tea house", Align: align}.Ink()
		if err != nil {
			t.Fatal(err)
		}
		if lo, hi := k.Bounds(); !want(lo.X, hi.X) {
			t.Errorf("%s: %.2f to %.2f", align, lo.X, hi.X)
		}
	}
}

func TestPaint(t *testing.T) {
	k, err := Text{Text: "一"}.Ink()
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := k.Bounds()
	var even, dry float64
	for x := lo.X; x < hi.X; x += .004 {
		for y := lo.Y; y < hi.Y; y += .004 {
			a, b := k.Paint(Pt{x, y}, .004, 0), k.Paint(Pt{x, y}, .004, 1)
			if !(a >= 0 && a <= 1 && b >= 0 && b <= 1) {
				t.Fatalf("paint %v and %v at %v, %v", a, b, x, y)
			}
			even, dry = even+a, dry+b
		}
	}
	if dry > .97*even || dry < .5*even {
		t.Errorf("a dry brush leaves %.2f of the ink", dry/even)
	}
}
