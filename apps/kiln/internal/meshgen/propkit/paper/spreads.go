package paper

import (
	"fmt"
	"math"
	"strings"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

var ink = RGB("#1d1a18")

// novel prints a running text on the left and the opening of a chapter on the right.
func novel(left, right *page, o *Options) {
	k := o.Rand.N(len(story))
	number := 40 + 2*o.Rand.N(90)
	for side, p := range []*page{left, right} {
		body, small := p.face(regular, 3.5), p.face(italic, 3)
		mm := p.mm
		x0, x1, y1 := 15*mm, float64(p.W)-15*mm, float64(p.H)-20*mm
		p.centred(small, fmt.Sprint(number+side), float64(p.H)-10*mm, ink, 0.85)
		if side == 0 {
			p.centred(small, "The Road under the Sea", 12*mm, ink, 0.8)
			p.set(body, append(turnedStory(k), turnedStory(k+3)...), x0, x1, 22*mm, y1, 5*mm, true, ink, 0.92, nil)
			continue
		}
		p.centred(p.face(smallCaps, 4), "Chapter "+[]string{"Four", "Seven", "Nine", "Twelve"}[k%4], 30*mm, ink, 0.9)
		p.centred(p.face(italic, 6.2), []string{"The Evening Boat", "A Box with Holes", "Low Tide", "The Keeper's Fire"}[k%4], 41*mm, ink, 0.9)
		p.Stroke(float64(p.W)/2-9*mm, 47*mm, float64(p.W)/2+9*mm, 47*mm, 0.7, 0.7, ink, 0.8)
		text := turnedStory(0)
		initial := p.face(regular, 15)
		p.write(initial, "T", x0, 71*mm, RGB("#7c1f1a"), 0.95)
		indent := width(initial, "T") + 1.6*mm
		text[0] = strings.TrimPrefix(text[0], "T")
		p.set(body, append(text, turnedStory(4)...), x0, x1, 61.5*mm, y1, 5*mm, true, ink, 0.92, func(y float64) float64 {
			if y < 73*mm {
				return indent
			}
			return 0
		})
	}
}

// picture paints a landscape across the left page and sets a few large lines on the right.
func picture(left, right *page, o *Options) {
	r := o.Rand
	seed := uint64(o.Seed)
	w, h := float64(left.W), float64(left.H)
	mm := left.mm
	border := 9 * mm
	horizon := h * r.In(0.5, 0.58)
	skies := [][2]string{{"#3f7fb0", "#f6d9a8"}, {"#5a6fa8", "#f7b98a"}, {"#58a6b5", "#f3edc6"}}
	sky := skies[r.N(len(skies))]
	top, low := RGB(sky[0]), RGB(sky[1])
	sunX, sunY := w*r.In(0.25, 0.75), horizon-h*r.In(0.08, 0.2)
	ridge := func(k int, x float64) float64 {
		f := float64(k)
		return horizon + h*(0.06*f+0.02) - h*(0.17-0.035*f)*Fractal(x/(w*(0.42-0.05*f))+f*17, 0, 0, 0, 3, seed+uint64(k))
	}
	hills := []Vec{RGB("#7d9cb0"), RGB("#6a9a8a"), RGB("#5d9152"), RGB("#3f7540")}
	left.Within(border, border, w-border, h-border, func(i int, x, y float64) {
		inside := min(x-border, w-border-x, y-border, h-border-y) + 6*(Noise(x/7, y/7, 0, 0, seed+31)-0.6)
		if inside < 0 {
			return
		}
		// Watercolour: washes that pool and show the paper.
		wash := 0.8 + 0.3*Fractal(x/80, y/80, 0, 0, 4, seed+5) - 0.06*Noise(x/2, y/2, 0, 0, seed+6)
		c := Lerp(top, low, Smooth(border, horizon, y))
		d := math.Hypot(x-sunX, y-sunY) / w
		c = Lerp(c, RGB("#fff1c4"), 0.75*math.Exp(-d*d*60))
		c = Lerp(c, RGB("#fffbe8"), Clamp((0.055-d)*w/3, 0, 1))
		cloud := Smooth(0.54, 0.72, Fractal(x/(w*0.3), y/(w*0.09), 0, 0, 4, seed+7)) * Smooth(horizon, horizon*0.55, y)
		c = Lerp(c, RGB("#fffaf0"), 0.85*cloud)
		for k, g := range hills {
			if e := ridge(k, x); y > e-1 {
				c = Lerp(c, Lerp(g, Scale(g, 0.72), Smooth(0, h*0.16, y-e)), Clamp(y-e+1, 0, 1))
			}
		}
		left.Over(i, Scale(c, wash), 0.94)
	})
	// Trees and a house on the nearest hill.
	for range 9 + r.N(5) {
		x := border + (w-2*border)*r.In(0.06, 0.94)
		y := ridge(3, x) + h*r.In(0.02, 0.2)
		s := h * r.In(0.05, 0.1) * (0.7 + (y-horizon)/h)
		left.Stroke(x, y, x, y-s*0.5, s*0.05, s*0.03, RGB("#4a3222"), 0.95)
		green := []Vec{RGB("#2f6135"), RGB("#4d7d38"), RGB("#b06a2c")}[r.N(3)]
		for range 9 {
			left.Dot(x+r.Off(s*0.26), y-s*r.In(0.45, 1.05), s*r.In(0.12, 0.2), Scale(green, r.In(0.8, 1.35)), 0.75)
		}
	}
	hx := border + (w-2*border)*r.In(0.25, 0.7)
	hy, s := ridge(3, hx)+h*0.05, h*0.05
	left.Within(hx-s*1.3, hy-s*2, hx+s*1.3, hy, func(i int, x, y float64) {
		u, v := (x-hx)/s, (hy-y)/s
		switch {
		case v > 1 && v < 1.75-0.7*math.Abs(u):
			left.Over(i, RGB("#a8402c"), 0.95)
		case v >= 0 && v <= 1 && math.Abs(u) < 0.92:
			c := RGB("#f2e6cc")
			if (math.Abs(math.Abs(u)-0.5) < 0.16 && v > 0.4 && v < 0.76) || (math.Abs(u) < 0.14 && v < 0.6) {
				c = RGB("#4a3a34")
			}
			left.Over(i, c, 0.95)
		}
	})

	big := right.face(regular, 6.4)
	y := right.set(big, []string{"On the last hill before the sea stood a small white house.", "Every evening its windows looked for the sun, and every evening the sun found them.", "“Good night,” said the house."}, 20*mm, w-20*mm, h*0.3, h*0.8, 11*mm, false, ink, 0.92, nil)
	for k := range 5 {
		a := float64(k) * 2 * math.Pi / 5
		right.Lobe(w/2, y+12*mm, a-math.Pi/2, 4*mm, 2.6*mm, RGB("#d08a2a"), 0.9)
	}
	right.centred(right.face(regular, 4), fmt.Sprint(8+2*r.N(12)+1), h-11*mm, ink, 0.8)
}

// journal writes a day's notes by hand on ruled paper and draws a plant beside them.
func journal(left, right *page, o *Options) {
	r := o.Rand
	blue := RGB(o.Color("ink-color", "#1f2f5c"))
	mm := left.mm
	for side, p := range []*page{left, right} {
		w, h := float64(p.W), float64(p.H)
		for y := 24 * mm; y < h-10*mm; y += 7 * mm {
			p.Stroke(0, y, w, y, 0.45, 0.45, RGB("#7f98ad"), 0.55)
		}
		hand := p.face(italic, 4.6)
		lines := []string{"Up before the light. Fog in the valley until nine, then a clear wind from the west.", "Followed the stream to the second bridge and found it in flower on the north bank, three plants close together.", "Leaves in pairs, soft underneath. Smells of pepper when it is crushed. Not in the book."}
		bottom := h - 16*mm
		if side == 1 {
			lines = []string{"Drew it twice, the light was going.", "Ask M. whether it grows on her side of the hill too."}
			bottom = h * 0.3
		} else {
			p.write(hand, fmt.Sprintf("%d May", 3+r.N(26)), w-34*mm, 15*mm, blue, 0.9)
			lines = append(lines, "Shared the bread with a dog that belongs to nobody. Eleven miles, and the left boot leaks again.")
		}
		// A hand wanders off the line: each word sits a little off its baseline.
		y := 23 * mm
		for _, l := range lines {
			x := 11 * mm
			for _, word := range strings.Fields(l) {
				n := width(hand, word)
				if x+n > w-9*mm {
					x, y = 11*mm+r.Off(1.5*mm), y+7*mm
				}
				if y > bottom {
					break
				}
				p.write(hand, word, x, y-r.In(0.1, 0.7)*mm, blue, r.In(0.78, 0.95))
				x += n + r.In(1.5, 2.6)*mm
			}
			y += 7 * mm
		}
	}
	p := right
	w, h := float64(p.W), float64(p.H)
	pen := RGB("#2a2622")
	x, y := w*0.42, h*0.92
	bend := r.In(-0.5, 0.5)
	for k := range 60 {
		t := float64(k) / 60
		nx, ny := x+mm*(0.55*bend+0.5*math.Sin(t*5+bend)), y-h*0.5/60
		p.Stroke(x, y, nx, ny, Mix(1.7, 0.8, t), Mix(1.7, 0.8, t), pen, 0.9)
		x, y = nx, ny
		if k > 8 && k < 52 && k%9 == 0 {
			for _, dir := range []float64{-1, 1} {
				a := -math.Pi/2 + dir*r.In(0.8, 1.15)
				l := h * r.In(0.1, 0.14) * (1.15 - t)
				p.Petal(x, y, a, l, l*0.36, pen, 0.9)
				p.Petal(x+math.Cos(a)*2, y+math.Sin(a)*2, a, l-5, l*0.36-4.5, RGB("#8aa36c"), 0.8)
				p.Stroke(x, y, x+math.Cos(a)*l*0.9, y+math.Sin(a)*l*0.9, 0.7, 0.4, pen, 0.8)
				for v := 0.2; v < 0.8; v += 0.15 {
					vx, vy := x+math.Cos(a)*l*v, y+math.Sin(a)*l*v
					for _, s := range []float64{-0.7, 0.7} {
						p.Stroke(vx, vy, vx+math.Cos(a+s)*l*0.13, vy+math.Sin(a+s)*l*0.13, 0.5, 0.3, pen, 0.65)
					}
				}
			}
		}
	}
	for k := range 7 {
		a := float64(k)*2*math.Pi/7 + bend
		p.Lobe(x, y, a, 8.6*mm, 5*mm, pen, 0.85)
		p.Lobe(x, y, a, 8.2*mm, 4.5*mm, RGB("#c77f9a"), 0.85)
	}
	p.Dot(x, y, 2*mm, pen, 0.9)
	p.Dot(x, y, 1.7*mm, RGB("#d9a93c"), 0.95)
}
