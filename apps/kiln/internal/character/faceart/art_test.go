package faceart

import (
	"image"
	"image/color"
	"math"
	"testing"
)

// artConcept draws testEye's eye as a concept draws it, 160 by 100 pixels, each pixel the mean of 8 by 8 samples, so every edge is blurred over the pixel it crosses: skin, the lash line between the fissure's top and its thickness above, and within the fissure the white, the iris shading from its top colour to its bottom one, and its highlight.
func artConcept() (*image.NRGBA, *Face) {
	// Off the pixel grid, so no edge falls on a pixel's side.
	e := testEye(Pt{80.4, 52.3}, 400)
	f := &Face{Skin: RGB{0.98, 0.86, 0.8}}
	f.Eyes[0], f.Eyes[1] = e, e
	paint := func(x, y float64) RGB {
		s := (x - e.Inner.X) / (e.Outer.X - e.Inner.X)
		if s >= 0 && s <= 1 {
			up, lo, th := sampleAt(e.Upper, s), sampleAt(e.Lower, s), sampleThick(e.Lash, s)
			switch {
			case y >= up-th && y < up:
				return e.LashColor
			case y >= up && y <= lo:
				ir := e.Iris
				dx, dy := (x-ir.C.X)/ir.RX, (y-ir.C.Y)/ir.RY
				if dx*dx+dy*dy > 1 {
					return e.White
				}
				for _, h := range e.Highlights {
					if math.Hypot(x-h.C.X, y-h.C.Y) <= h.RX {
						return RGB{1, 1, 1}
					}
				}
				return mixRGBs(e.IrisTop, e.IrisBottom, (dy+1)/2)
			}
		}
		return f.Skin
	}
	const w, h, ss = 160, 100, 8
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var c RGB
			for j := range ss {
				for i := range ss {
					p := paint(float64(x)+(float64(i)+0.5)/ss, float64(y)+(float64(j)+0.5)/ss)
					for ch := range 3 {
						c[ch] += p[ch] / (ss * ss)
					}
				}
			}
			u := func(v float64) uint8 { return uint8(math.Round(255 * v)) }
			img.SetNRGBA(x, y, color.NRGBA{u(c[0]), u(c[1]), u(c[2]), 255})
		}
	}
	return img, f
}

// edgeWidth is how far, in concept pixels, a channel of colour at runs from a tenth to nine tenths of its way between its two ends along a line from p to q, and where it crosses half way.
func edgeWidth(at func(Pt) RGB, ch int, p, q Pt) (width, half float64) {
	const n = 400
	vs := make([]float64, n+1)
	for i := range vs {
		vs[i] = at(lerpPt(p, q, float64(i)/n))[ch]
	}
	a, b := vs[0], vs[n]
	cross := func(f float64) float64 {
		lvl := a + f*(b-a)
		for i := 1; i <= n; i++ {
			if (vs[i-1]-lvl)*(vs[i]-lvl) <= 0 && vs[i] != vs[i-1] {
				return (float64(i-1) + (lvl-vs[i-1])/(vs[i]-vs[i-1])) / n
			}
		}
		return math.NaN()
	}
	l := math.Hypot(q.X-p.X, q.Y-p.Y)
	return math.Abs(cross(0.9)-cross(0.1)) * l, cross(0.5) * l
}

// TestEyeArtDrawsSharpEdges redraws a concept's eye whose edges blur over a pixel: across the iris's rim, the lash line's top and the highlight's edge the art runs from one side to the other within half a pixel where the concept's bicubic read takes most of one, on the edge as drawn, and away from the edges it is the concept as painted.
func TestEyeArtDrawsSharpEdges(t *testing.T) {
	img, f := artConcept()
	e := &f.Eyes[0]
	art := EyeArts(img, f)[0]
	if art == nil {
		t.Fatal("the eye was not redrawn")
	}
	const foot = 0.05
	drawn := func(p Pt) RGB {
		c, cov := art.Sample(p.X, p.Y, foot)
		if cov < 0.999 {
			t.Fatalf("the art covers %.3f at %v, inside its window", cov, p)
		}
		return c
	}
	painted := func(p Pt) RGB { return art.bicubicRGB(art.px, p.X, p.Y) }
	rimX := e.Iris.C.X + e.Iris.RX
	upTop := sampleAt(e.Upper, 0.5) - sampleThick(e.Lash, 0.5)
	hl := e.Highlights[0]
	for _, c := range []struct {
		name string
		ch   int
		p, q Pt
		edge float64 // the edge's distance from p
	}{
		{"the iris's rim", 0, Pt{rimX - 3, e.Iris.C.Y}, Pt{rimX + 3, e.Iris.C.Y}, 3},
		{"the lash line's top", 1, Pt{lerp(e.Inner.X, e.Outer.X, 0.5), upTop - 3}, Pt{lerp(e.Inner.X, e.Outer.X, 0.5), upTop + 2}, 3},
		{"the highlight's edge", 0, Pt{hl.C.X, hl.C.Y}, Pt{hl.C.X + hl.RX + 2.5, hl.C.Y}, hl.RX},
	} {
		wd, hd := edgeWidth(drawn, c.ch, c.p, c.q)
		wp, _ := edgeWidth(painted, c.ch, c.p, c.q)
		t.Logf("%s: drawn over %.2f px at %.2f, painted over %.2f px", c.name, wd, hd, wp)
		if !(wd < 0.5 && wp > 0.8) {
			t.Errorf("%s runs over %.2f px drawn and %.2f px painted, want under half a pixel drawn where the concept's read takes most of one", c.name, wd, wp)
		}
		if math.Abs(hd-c.edge) > 0.35 {
			t.Errorf("%s is drawn %.2f px along, want %.2f, where the concept draws it", c.name, hd, c.edge)
		}
	}
	for _, p := range []Pt{{e.Iris.C.X - 2, e.Iris.C.Y + 5}, {e.Iris.C.X, e.Iris.C.Y - 3}, {art.Win[0] + 3, art.Win[1] + 3}} {
		d, pt := drawn(p), painted(p)
		for ch := range 3 {
			if math.Abs(d[ch]-pt[ch]) > 0.02 {
				t.Errorf("at %v, away from any edge, the art is %v, want the concept's %v", p, d, pt)
				break
			}
		}
	}
	if _, cov := art.Sample(art.Win[0]-1, art.Win[1]+5, foot); cov != 0 {
		t.Errorf("the art covers %.2f outside its window", cov)
	}
}

// TestEyeArtsSkipsMisreadEyes leaves out an eye whose iris Detect read wider than an eye's can be, or whose white it read as blue as an iris.
func TestEyeArtsSkipsMisreadEyes(t *testing.T) {
	img, f := artConcept()
	f.Eyes[0].Iris.RX = 0.5 * f.Eyes[0].Width()
	f.Eyes[1].White = RGB{0.8, 0.92, 0.95}
	if arts := EyeArts(img, f); arts[0] != nil || arts[1] != nil {
		t.Errorf("redrew misread eyes: %v", arts)
	}
}
