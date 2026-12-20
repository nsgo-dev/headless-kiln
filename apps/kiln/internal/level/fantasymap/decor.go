package fantasymap

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// decorations picks the corners for the compass rose and the scale bar, the ones with the most sea and fewest settlements, keeps labels out of them, and returns the step that draws them over the labels.
func (d *drawer) decorations() func() {
	if min(d.w, d.h) < 160 {
		return func() {}
	}
	m := d.m
	R := math.Max(18, 62*d.s)
	f := d.frame + 4
	box := 2.6 * R
	corners := [4][2]float64{{f, f}, {float64(d.w) - f - box, f}, {f, float64(d.h) - f - box}, {float64(d.w) - f - box, float64(d.h) - f - box}}
	score := func(x0, y0, w, h float64) float64 {
		sea, n := 0.0, 0.0
		for y := y0; y < y0+h; y += 4 {
			for x := x0; x < x0+w; x += 4 {
				xi, yi := min(max(int(x), 0), d.w-1), min(max(int(y), 0), d.h-1)
				sea += 1 - d.landness(xi, yi)
				n++
			}
		}
		s := sea / math.Max(n, 1)
		for _, st := range m.Settlements {
			x, y := m.Pos(st.Cell)
			if x >= x0 && x < x0+w && y >= y0 && y < y0+h {
				s -= 0.4
			}
		}
		return s
	}
	best := 0
	for k := range corners {
		if score(corners[k][0], corners[k][1], box, box) > score(corners[best][0], corners[best][1], box, box)+1e-9 {
			best = k
		}
	}
	cx, cy := corners[best][0]+box/2, corners[best][1]+box/2
	d.labels.obstacles = append(d.labels.obstacles, rect{cx - 1.25*R, cy - 1.45*R, cx + 1.25*R, cy + 1.25*R})

	// The scale bar takes the better bottom corner the compass left free.
	barLen, leagues := d.scaleLength()
	bh := math.Max(3, 7*d.s)
	bw, bhBox := barLen+4*bh, bh*5
	left := [2]float64{f + bh, float64(d.h) - f - bhBox - bh}
	right := [2]float64{float64(d.w) - f - bw - bh, left[1]}
	sp := left
	switch {
	case best == 2:
		sp = right
	case best == 3:
	default:
		if score(right[0], right[1], bw, bhBox) > score(left[0], left[1], bw, bhBox) {
			sp = right
		}
	}
	d.labels.obstacles = append(d.labels.obstacles, rect{sp[0], sp[1], sp[0] + bw, sp[1] + bhBox})
	return func() {
		d.compass(cx, cy, R)
		d.scaleBar(sp[0]+2*bh, sp[1]+bh*2.6, barLen, bh, leagues)
	}
}

// scaleLength returns a round number of leagues near a sixth of the map's width and its length in pixels.
func (d *drawer) scaleLength() (float64, float64) {
	want := float64(d.w) / 6 * d.m.LeaguesPerPixel()
	nice := []float64{1, 2, 5, 10, 20, 25, 50, 100, 150, 200, 250, 500, 1000}
	best := nice[0]
	for _, n := range nice {
		if math.Abs(math.Log(n/want)) < math.Abs(math.Log(best/want)) {
			best = n
		}
	}
	return best / d.m.LeaguesPerPixel(), best
}

// compass draws an eight-pointed rose: long cardinal points and short diagonal ones, each split into a light and a dark half, inside two rings with sixteen ticks and an N above.
func (d *drawer) compass(cx, cy, R float64) {
	ink, paper := d.pal.ink, d.pal.paper
	lw := math.Max(0.6, 1.2*d.s)
	d.c.fill([]poly{circle(cx, cy, R*0.98)}, paper, 0.55, nil)
	for _, rr := range []float64{R * 0.82, R * 0.74} {
		ring := circle(cx, cy, rr)
		ring = append(ring, ring[0])
		d.c.fill(strokeW(ring, lw), ink, 0.9, nil)
	}
	for k := range 32 {
		t := 2 * math.Pi * float64(k) / 32
		in := R * 0.74
		if k%2 == 0 {
			in = R * 0.7
		}
		d.c.fill(strokeW([][2]float64{{cx + in*math.Cos(t), cy + in*math.Sin(t)}, {cx + R*0.82*math.Cos(t), cy + R*0.82*math.Sin(t)}}, lw*0.6), ink, 0.8, nil)
	}
	point := func(t, length, half float64) {
		tip := [2]float64{cx + length*math.Cos(t), cy + length*math.Sin(t)}
		l := [2]float64{cx + half*math.Cos(t-math.Pi/2), cy + half*math.Sin(t-math.Pi/2)}
		r := [2]float64{cx + half*math.Cos(t+math.Pi/2), cy + half*math.Sin(t+math.Pi/2)}
		c := [2]float64{cx, cy}
		d.c.fill([]poly{{c, l, tip}}, paper, 1, nil)
		d.c.fill([]poly{{c, tip, r}}, ink, 0.9, nil)
		d.c.fill(strokeW([][2]float64{c, l, tip, r, c}, lw*0.8), ink, 1, nil)
	}
	for k := range 4 {
		point(math.Pi/4+math.Pi/2*float64(k), R*0.62, R*0.09)
	}
	for k := range 4 {
		point(-math.Pi/2+math.Pi/2*float64(k), R*1.02, R*0.13)
	}
	d.c.fill([]poly{circle(cx, cy, R*0.05)}, paper, 1, nil)
	p := d.labels.prepare(fontBold, math.Max(8, R*0.34), 0, "N")
	d.labels.composite(d.c, nil, p.halo, int(math.Round(cx-p.w/2))-p.pad, int(math.Round(cy-R*1.04-p.h))-p.pad, paper, 0.8)
	d.labels.composite(d.c, nil, p.mask, int(math.Round(cx-p.w/2))-p.pad, int(math.Round(cy-R*1.04-p.h))-p.pad, ink, 1)
}

// scaleBar draws a bar of four alternating segments with its length in leagues, its left end at (x, y).
func (d *drawer) scaleBar(x, y, length, h, leagues float64) {
	ink, paper := d.pal.ink, d.pal.paper
	lw := math.Max(0.6, 1*d.s)
	d.c.fill([]poly{{{x - 2*h, y - 2.6*h}, {x + length + 2*h, y - 2.6*h}, {x + length + 2*h, y + 2.4*h}, {x - 2*h, y + 2.4*h}}}, paper, 0.6, nil)
	for k := range 4 {
		x0 := x + length*float64(k)/4
		x1 := x + length*float64(k+1)/4
		col := paper
		if k%2 == 0 {
			col = ink
		}
		d.c.fill([]poly{{{x0, y}, {x1, y}, {x1, y + h}, {x0, y + h}}}, col, 1, nil)
	}
	d.c.fill(strokeW([][2]float64{{x, y}, {x + length, y}, {x + length, y + h}, {x, y + h}, {x, y}}, lw), ink, 1, nil)
	fs := math.Max(7, 2.2*h)
	for _, t := range []struct {
		s  string
		at float64
	}{{"0", x}, {fmt.Sprintf("%g leagues", leagues), x + length}} {
		p := d.labels.prepare(fontRegular, fs, 0, t.s)
		px := t.at - p.w/2
		if t.s != "0" {
			px = t.at - p.w + p.w*0.2
		}
		d.labels.composite(d.c, nil, p.mask, int(math.Round(px))-p.pad, int(math.Round(y-p.h-h*0.3))-p.pad, ink, 1)
	}
}

// frameAndPaper fills the margin, inks a double frame and ages the paper with grain, blotches and a darker rim.
func (d *drawer) frameAndPaper() {
	f := d.frame
	ink := d.pal.ink
	W, H := float64(d.w), float64(d.h)
	for y := range d.h {
		for x := range d.w {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			inside := math.Min(math.Min(fx-f, W-f-fx), math.Min(fy-f, H-f-fy))
			if a := clamp01(0.5 - inside); a > 0 {
				d.c.blend(x, y, d.pal.margin, a)
			}
		}
	}
	outer := f * 0.45
	lwOuter := math.Max(1, 2.6*d.s)
	lwInner := math.Max(0.6, 1*d.s)
	rectLine := func(inset, lw float64) {
		d.c.fill(strokeW([][2]float64{{inset, inset}, {W - inset, inset}, {W - inset, H - inset}, {inset, H - inset}, {inset, inset}}, lw), ink, 1, nil)
	}
	rectLine(outer, lwOuter)
	rectLine(f, lwInner)

	n := random.NewNoise(d.m.Seed ^ 0x3c6ef372fe94f82b)
	grain := d.pal.paperGrain
	big := 1 / math.Max(40, 260*d.s)
	fine := 1 / math.Max(1.5, 3*d.s)
	for y := range d.h {
		for x := range d.w {
			fx, fy := float64(x), float64(y)
			blot := n.FBM2D(fx*big, fy*big, random.FractalConfig{Octaves: 4})
			fib := n.Value2D(fx*fine*0.35, fy*fine)
			u, v := fx/W*2-1, fy/H*2-1
			rim := smoothstep(0.55, 1.4, math.Sqrt(u*u+v*v)) + smoothstep(0.9, 1, math.Max(math.Abs(u), math.Abs(v)))*0.5
			k := 1 - grain*(0.55*(0.5-0.5*blot)+0.25*fib+0.9*rim)
			i := 3 * (y*d.w + x)
			d.c.pix[i] *= k
			d.c.pix[i+1] *= k
			d.c.pix[i+2] *= k * (1 - grain*0.15*rim)
		}
	}
}
