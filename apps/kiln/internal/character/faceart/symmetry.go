package faceart

import "math"

// Symmetrize draws both eyes and both brows from one shape, the mean of the two read from the concept mirrored onto each other, each kept at its own place. A front view's two eyes are one design drawn twice, and reading them separately gives each its own noise, a corner a pixel higher or a lash line a pixel thicker, which reads as a lopsided face once redrawn crisply. The iris's highlights are not mirrored, since they show one light falling on both eyes.
func (f *Face) Symmetrize() {
	a, b := &f.Eyes[0], &f.Eyes[1]
	if len(a.Upper) != len(b.Upper) || len(a.Lower) != len(b.Lower) || len(a.Lash) != len(b.Lash) || len(a.LowerLash) != len(b.LowerLash) {
		return
	}
	type frame struct {
		c   Pt
		dir float64
	}
	fa, fb := frame{a.Center(), outward(a)}, frame{b.Center(), outward(b)}
	// local is p in an eye's own frame, x running outward from its centre; world is the reverse.
	local := func(fr frame, p Pt) Pt { return Pt{(p.X - fr.c.X) * fr.dir, p.Y - fr.c.Y} }
	world := func(fr frame, q Pt) Pt { return Pt{fr.c.X + q.X*fr.dir, fr.c.Y + q.Y} }
	meanPt := func(p, q Pt) Pt { return lerpPt(local(fa, p), local(fb, q), 0.5) }
	meanPts := func(ps, qs []Pt) []Pt {
		out := make([]Pt, len(ps))
		for i := range ps {
			out[i] = meanPt(ps[i], qs[i])
		}
		return out
	}
	meanF := func(xs, ys []float64) []float64 {
		out := make([]float64, len(xs))
		for i := range xs {
			out[i] = (xs[i] + ys[i]) / 2
		}
		return out
	}
	meanEll := func(e, g Ellipse) Ellipse {
		return Ellipse{meanPt(e.C, g.C), (e.RX + g.RX) / 2, (e.RY + g.RY) / 2}
	}
	upper, lower := meanPts(a.Upper, b.Upper), meanPts(a.Lower, b.Lower)
	// The margins as read wiggle by a pixel where the paint's edge is soft; a lid's line is a smooth curve, and an iris cut by a wiggling one reads as torn.
	smoothMargin(upper, marginSmooth)
	smoothMargin(lower, marginSmooth)
	wing := meanPt(a.Wing, b.Wing)
	iris, pupil := meanEll(a.Iris, b.Iris), meanEll(a.Pupil, b.Pupil)
	lash, lowLash := meanF(a.Lash, b.Lash), meanF(a.LowerLash, b.LowerLash)
	// The highlights of the eye that shows more of them, in its iris's radii, unmirrored.
	src := a
	if len(b.Highlights) > len(a.Highlights) || (len(b.Highlights) == len(a.Highlights) && highlightArea(b) > highlightArea(a)) {
		src = b
	}
	var hls []Ellipse
	for _, h := range src.Highlights {
		hls = append(hls, Ellipse{Pt{(h.C.X - src.Iris.C.X) / src.Iris.RX, (h.C.Y - src.Iris.C.Y) / src.Iris.RY}, h.RX / src.Iris.RX, h.RY / src.Iris.RY})
	}
	mix := func(x, y RGB) RGB { return mixRGBs(x, y, 0.5) }
	irisTop, irisBottom, irisRim, pupilC := mix(a.IrisTop, b.IrisTop), mix(a.IrisBottom, b.IrisBottom), mix(a.IrisRim, b.IrisRim), mix(a.PupilColor, b.PupilColor)
	lashC, lowC, white := mix(a.LashColor, b.LashColor), mix(a.LowerLashColor, b.LowerLashColor), mix(a.White, b.White)
	for k, fr := range []frame{fa, fb} {
		e := &f.Eyes[k]
		place := func(qs []Pt) []Pt {
			out := make([]Pt, len(qs))
			for i, q := range qs {
				out[i] = world(fr, q)
			}
			return out
		}
		e.Upper, e.Lower = place(upper), place(lower)
		e.Inner, e.Outer = e.Upper[0], e.Upper[len(e.Upper)-1]
		e.Wing = world(fr, wing)
		e.Lash, e.LowerLash = append([]float64(nil), lash...), append([]float64(nil), lowLash...)
		e.Iris = Ellipse{world(fr, iris.C), iris.RX, iris.RY}
		e.Pupil = Ellipse{world(fr, pupil.C), pupil.RX, pupil.RY}
		e.Highlights = nil
		for _, h := range hls {
			e.Highlights = append(e.Highlights, Ellipse{Pt{e.Iris.C.X + h.C.X*e.Iris.RX, e.Iris.C.Y + h.C.Y*e.Iris.RY}, h.RX * e.Iris.RX, h.RY * e.Iris.RY})
		}
		e.IrisTop, e.IrisBottom, e.IrisRim, e.PupilColor = irisTop, irisBottom, irisRim, pupilC
		e.LashColor, e.LowerLashColor, e.White = lashC, lowC, white
	}
	f.symmetrizeBrows()
}

// marginSmooth is how many passes of smoothing the mean margins get.
const marginSmooth = 3

// smoothMargin smooths ps's inner points n times with a 1-2-1 kernel, keeping its ends, the corners.
func smoothMargin(ps []Pt, n int) {
	for range n {
		prev := append([]Pt(nil), ps...)
		for i := 1; i < len(ps)-1; i++ {
			ps[i] = Pt{(prev[i-1].X + 2*prev[i].X + prev[i+1].X) / 4, (prev[i-1].Y + 2*prev[i].Y + prev[i+1].Y) / 4}
		}
	}
}

// outward is +1 when e's outer corner lies right of its inner one in the image, -1 otherwise.
func outward(e *Eye) float64 { return math.Copysign(1, e.Outer.X-e.Inner.X) }

func highlightArea(e *Eye) float64 {
	s := 0.0
	for _, h := range e.Highlights {
		s += h.RX * h.RY
	}
	return s
}

func (f *Face) symmetrizeBrows() {
	a, b := &f.Brows[0], &f.Brows[1]
	if len(a.Line) != len(b.Line) || len(a.Thick) != len(b.Thick) || len(a.Line) < 2 {
		return
	}
	mean := func(ps []Pt) Pt {
		var c Pt
		for _, p := range ps {
			c = c.add(p)
		}
		return c.scale(1 / float64(len(ps)))
	}
	// Each brow runs from its inner end, near its eye's inner corner, outward.
	dirOf := func(k int) float64 { return outward(&f.Eyes[k]) }
	ca, cb := mean(a.Line), mean(b.Line)
	da, db := dirOf(0), dirOf(1)
	line := make([]Pt, len(a.Line))
	thick := make([]float64, len(a.Thick))
	for i := range a.Line {
		p, q := a.Line[i].sub(ca), b.Line[i].sub(cb)
		line[i] = Pt{(p.X*da + q.X*db) / 2, (p.Y + q.Y) / 2}
	}
	for i := range thick {
		thick[i] = (a.Thick[i] + b.Thick[i]) / 2
	}
	col := mixRGBs(a.Color, b.Color, 0.5)
	for k, c := range []Pt{ca, cb} {
		d := []float64{da, db}[k]
		br := &f.Brows[k]
		for i, q := range line {
			br.Line[i] = Pt{c.X + q.X*d, c.Y + q.Y}
		}
		copy(br.Thick, thick)
		br.Color = col
	}
}

// innerPoint is how far toward the nose each eye's inner corner moves, as a share of the eye's height there: a concept often leaves the inner side of the eye open, an upright edge the iris is cut by straight when it looks along it, where margins closing to a point read as the eye's shape and cut the iris along a curve.
const innerPoint = 0.2

// RoundInnerCorners closes each eye's inner side to a point: the corner moves a little toward the nose, and the margins' first quarter curves into it from where they run on.
func (f *Face) RoundInnerCorners() {
	for k := range f.Eyes {
		e := &f.Eyes[k]
		n := len(e.Upper)
		if n < 6 || len(e.Lower) != n {
			continue
		}
		j := n / 4
		c := Pt{e.Inner.X - outward(e)*innerPoint*(e.Lower[j].Y-e.Upper[j].Y), e.Inner.Y}
		bend := func(ps []Pt) {
			end := ps[j]
			tan := ps[j+1].sub(ps[j])
			if l := math.Hypot(tan.X, tan.Y); l > 0 {
				tan = tan.scale(1 / l)
			}
			ctl := end.sub(tan.scale(0.5 * math.Hypot(end.X-c.X, end.Y-c.Y)))
			for i := 0; i < j; i++ {
				t := float64(i) / float64(j)
				ps[i] = lerpPt(lerpPt(c, ctl, t), lerpPt(ctl, end, t), t)
			}
		}
		bend(e.Upper)
		bend(e.Lower)
		e.Inner = c
	}
}

// browDrop is how much of a brow's height above its eye's lash line it comes down: a thin stroke on the 3D brow ridge reads higher from the front than the concept's brow.
const browDrop = 0.25

// LowerBrows brings each brow browDrop of its height above its eye's lash line down toward it.
func (f *Face) LowerBrows() {
	for k := range f.Brows {
		e, b := &f.Eyes[k], &f.Brows[k]
		if len(b.Line) == 0 {
			continue
		}
		top := math.Inf(1)
		for i, p := range e.Upper {
			top = min(top, p.Y-e.Lash[i])
		}
		by := 0.0
		for _, p := range b.Line {
			by += p.Y
		}
		dy := browDrop * (top - by/float64(len(b.Line)))
		for i := range b.Line {
			b.Line[i].Y += dy
		}
	}
}
