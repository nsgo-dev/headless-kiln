package mediaregions

import (
	"math"
	"testing"
)

type block struct {
	x0, y0, x1, y1 int
	c              [3]uint8
}

var (
	skin  = [3]uint8{224, 172, 138}
	coat  = [3]uint8{60, 90, 160}
	beard = [3]uint8{240, 240, 238}
	boot  = [3]uint8{74, 44, 26}
	gold  = [3]uint8{230, 180, 60}
)

// paint draws blocks over each other on a 200x300 picture; shade darkens it towards the right, as concept art does, and ink outlines the blocks.
func paint(shade float64, ink bool, blocks ...block) Image {
	m := Image{W: 200, H: 300, RGB: make([][3]uint8, 200*300), Mask: make([]bool, 200*300)}
	for _, b := range blocks {
		for y := b.y0; y < b.y1; y++ {
			for x := b.x0; x < b.x1; x++ {
				c := b.c
				k := 1 - shade*float64(x)/200
				for i := range c {
					c[i] = uint8(float64(c[i]) * k)
				}
				if ink && (x == b.x0 || x == b.x1-1 || y == b.y0 || y == b.y1-1) {
					c = [3]uint8{20, 18, 18}
				}
				m.RGB[y*m.W+x], m.Mask[y*m.W+x] = c, true
			}
		}
	}
	return m
}

// figure is a head with a beard over a coat with a pocket and boots.
func figure(face [3]uint8, beardEnd int, pocket bool) []block {
	out := []block{{70, 20, 130, 100, face}, {50, 100, 150, 240, coat}, {60, 240, 95, 290, boot}, {105, 240, 140, 290, boot}, {75, 70, 125, beardEnd, beard}}
	if pocket {
		out = append(out, block{60, 170, 90, 200, gold})
	}
	return out
}

func TestCompareAgrees(t *testing.T) {
	model := paint(0, false, figure(skin, 130, true)...)
	for name, ref := range map[string]Image{
		"itself":           model,
		"shaded and inked": paint(0.35, true, figure(skin, 130, true)...),
	} {
		r := Compare(ref, model)
		if !r.Colored || r.Agree < 0.93 || len(r.Findings) != 0 {
			t.Errorf("%s: colored %v agree %.3f findings %+v", name, r.Colored, r.Agree, r.Findings)
		}
	}
}

func TestCompareFindsWhatDiffers(t *testing.T) {
	ref := paint(0.25, true, figure(skin, 130, true)...)
	r := Compare(ref, paint(0, false, figure([3]uint8{120, 190, 120}, 112, false)...))
	got := map[string]Finding{}
	for _, f := range r.Findings {
		if _, dup := got[f.Kind]; dup {
			t.Errorf("two findings of kind %s: %+v", f.Kind, r.Findings)
		}
		got[f.Kind] = f
	}
	if len(got) != 3 {
		t.Fatalf("findings %+v", r.Findings)
	}
	e, ok := got[Edge]
	if !ok || math.Abs(e.RefBox.Y1-130) > 3 || math.Abs(e.ModelBox.Y1-112) > 3 || e.Y < 112 || e.Y >= 130 {
		t.Errorf("beard: %+v", e)
	}
	p, ok := got[Missing]
	if !ok || math.Abs(p.RefBox.X0-60) > 3 || math.Abs(p.RefBox.Y0-170) > 3 || p.Ref[0] < 150 || p.Model[2] != coat[2] {
		t.Errorf("pocket: %+v", p)
	}
	if c, ok := got[Color]; !ok || c.Y > 100 || c.Model[1] != 190 {
		t.Errorf("face: %+v", c)
	}
}

func TestCompareExtraAndMoved(t *testing.T) {
	ref := paint(0, false, figure(skin, 130, false)...)
	if r := Compare(ref, paint(0, false, figure(skin, 130, true)...)); len(r.Findings) != 1 || r.Findings[0].Kind != Extra {
		t.Errorf("extra pocket: %+v", r.Findings)
	}
	at := func(y int) Image {
		return paint(0, false, append(figure(skin, 130, false), block{85, y, 115, y + 25, gold})...)
	}
	r := Compare(at(160), at(195))
	if len(r.Findings) != 1 || r.Findings[0].Kind != Moved || r.Findings[0].ModelBox.Y0-r.Findings[0].RefBox.Y0 != 35 {
		t.Errorf("moved buckle: %+v", r.Findings)
	}
}

func TestColourlessReferenceSaysNothing(t *testing.T) {
	black := [3]uint8{10, 10, 10}
	ref := paint(0, false, block{50, 20, 150, 290, black})
	if r := Compare(ref, paint(0, false, figure(skin, 130, true)...)); r.Colored || len(r.Findings) != 0 {
		t.Errorf("a silhouette: %+v", r)
	}
}
