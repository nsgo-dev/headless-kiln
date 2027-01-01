package scenelay

import "math"

// Stitch is a dashed line of thread along an edge: dashes of Length with a Gap between them, Width thick, Inset in from the edge and Relief high, in metres.
type Stitch struct {
	Length, Gap, Width, Inset, Relief float64
}

// Across is the stitch of a part size metres wide, in the proportions of a saddler's seam that still reads from a few steps away.
func Across(size float64) Stitch {
	w := .06 * size
	return Stitch{Length: 3.4 * w, Gap: 1.9 * w, Width: w, Inset: .13 * size, Relief: .45 * w}
}

// At is the thread at the seam's place s. The edge holds a whole number of stitches, so a closed one has no odd gap. Around the thread the surface dips, as leather does under a pulled seam.
func (t Stitch) At(s Seam) Fine {
	d := s.Depth - t.Inset
	furrow := 1.5 * t.Width
	if math.Abs(d) >= furrow || s.Total <= 0 {
		return Fine{}
	}
	period := s.Total / max(1, math.Round(s.Total/(t.Length+t.Gap)))
	u := s.Along / period
	u = (u - math.Floor(u) - .5) * period
	half := t.Width / 2
	straight := max(t.Length*period/(t.Length+t.Gap)/2-half, 0)
	r := math.Hypot(max(math.Abs(u)-straight, 0), d) / half
	dip := 1 - (d/furrow)*(d/furrow)
	dip *= dip
	f := Fine{Height: -.35 * t.Relief * dip, Share: smooth((1.12 - r) / .24), Dark: .3 * dip}
	if r < 1 {
		f.Height += t.Relief * math.Sqrt(1-r*r)
	}
	f.Dark *= 1 - f.Share
	return f
}
