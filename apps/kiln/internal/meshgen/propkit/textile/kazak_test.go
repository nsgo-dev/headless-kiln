package textile

import (
	"math"
	"testing"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// TestKazakPattern draws the rug's image and checks its parts: a border of the border colour all round, an open field of the field colour, medallions in between and the same left and right.
func TestKazakPattern(t *testing.T) {
	field, border := RGB("#d3c3a3"), RGB("#9a3f29")
	c := NewCanvas(1024, 672, Vec{}, 0.95)
	kazak(c, &Options{Style: "kazak", Seed: 1, Rand: NewRand(1)}, 2.4)
	near := func(x, y int, col Vec) bool {
		// The knots shade a colour but keep its hue.
		p := c.Color[y*c.W+x]
		return Len(Sub(Unit(p), Unit(col))) < 0.12
	}
	share := func(x0, x1, y0, y1 int, col Vec) float64 {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if near(x, y, col) {
					n++
				}
			}
		}
		return float64(n) / float64((x1-x0)*(y1-y0))
	}
	for _, side := range [][4]int{{100, 924, 36, 92}, {100, 924, 580, 636}, {36, 92, 100, 572}, {932, 988, 100, 572}} {
		if s := share(side[0], side[1], side[2], side[3], border); s < 0.25 {
			t.Errorf("the border at %v is %.2f of its colour", side, s)
		}
	}
	if s := share(150, 874, 150, 522, field); s < 0.25 || s > 0.75 {
		t.Errorf("%.2f of the field is open", s)
	}
	odd := 0
	cols, rows := int(math.Round(2.4/kazakStep)), int(math.Round(2.4*float64(c.H)/float64(c.W)/kazakStep))
	for row := range rows {
		for col := range cols / 2 {
			at := func(col int) Vec {
				x, y := (float64(col)+0.5)*float64(c.W)/float64(cols), (float64(row)+0.5)*float64(c.H)/float64(rows)
				return Unit(c.Color[int(y)*c.W+int(x)])
			}
			if Len(Sub(at(col), at(cols-1-col))) > 0.2 {
				odd++
			}
		}
	}
	if s := float64(odd) / float64(rows*(cols/2)); s > 0.08 { // the twisted band runs on round the corners
		t.Errorf("%.2f of the left half differs from the right", s)
	}
}
