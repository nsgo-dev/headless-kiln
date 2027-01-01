package scenelay

import "math"

// Course is the run of a band's outer face a pattern follows: Total metres along it and Height up it, both over the surface rather than straight through the body. Lobes is how many panels of the body (scenemotif.Lobes) it crosses, 0 when the body has none or they do not go round the band.
type Course struct {
	Total, Height float64
	Lobes         int
	b             *Band
	// from is the angle the course starts at, span how far it turns, and along the length to each of its equal steps.
	from, span float64
	along      []float64
	// up is the height over the surface from the band's middle at equal steps from its lower edge to its upper.
	up []float64
}

const (
	courseSteps = 256
	courseRows  = 16
)

// Round reports whether the band comes back to where it starts.
func (b *Band) Round() bool { return b.around == nil }

// face is the point of the band's outer face on the ray at angle a, off metres along the band's axis from its middle.
func (b *Band) face(a, off, far float64) (Vec, bool) {
	d, o := b.ray(a), add(b.Pos, mul(b.axis(1), off))
	t := far
	for range 400 {
		h := b.solid(add(o, mul(d, t))) - b.thickness
		if h <= 1e-7 || t <= 0 {
			break
		}
		t -= max(.9*h, 1e-5)
	}
	return add(o, mul(d, t)), t > 0
}

// Course measures the band's face. lobe, nil for a plain body, is where a point of the body lies among its count panels, in panels: whole at the middle of one.
func (b *Band) Course(lobe func(p Vec) float64, count int) *Course {
	c := &Course{b: b, span: 2 * math.Pi}
	if b.around != nil {
		c.from, c.span = b.around[0], b.around[1]-b.around[0]
	}
	far := 0.0
	for k := range 3 {
		far += b.hi[k] - b.lo[k] + max(b.lo[k]-b.Pos[k], b.Pos[k]-b.hi[k], 0)
	}
	steps := max(courseSteps, 48*count)
	c.along = make([]float64, steps+1)
	pts, hit := make([]Vec, steps+1), make([]bool, steps+1)
	for k := range pts {
		pts[k], hit[k] = b.face(c.from+c.span*float64(k)/float64(steps), 0, far)
		if k > 0 {
			c.along[k] = c.along[k-1]
			if hit[k] && hit[k-1] {
				c.along[k] += norm(sub(pts[k], pts[k-1]))
			}
		}
	}
	c.Total = c.along[steps]
	c.climb(far)
	if lobe != nil && count > 1 && b.Round() {
		c.panels(pts, lobe, count)
	}
	return c
}

// climb measures how far it is up the face from the band's lower edge, the mean of several places round it, since a band round a shoulder is higher than the slab it is cut from.
func (c *Course) climb(far float64) {
	c.up = make([]float64, courseRows+1)
	rows := 0.0
	const places = 12
	for n := range places {
		a := c.from + c.span*(float64(n)+.5)/places
		var at [courseRows + 1]float64
		ok := true
		var last Vec
		for k := range at {
			p, met := c.b.face(a, c.b.Width*(float64(k)/courseRows-.5), far)
			if ok = ok && met; !ok {
				break
			}
			if k > 0 {
				at[k] = at[k-1] + norm(sub(p, last))
			}
			last = p
		}
		if !ok {
			continue
		}
		rows++
		for k := range at {
			c.up[k] += at[k] - at[courseRows/2]
		}
	}
	for k := range c.up {
		if rows == 0 {
			c.up[k] = c.b.Width * (float64(k)/courseRows - .5)
		} else {
			c.up[k] /= rows
		}
	}
	// The pattern lies evenly about the middle of the face, not of the slab.
	mid := (c.up[0] + c.up[courseRows]) / 2
	for k := range c.up {
		c.up[k] -= mid
	}
	c.Height = c.up[courseRows] - c.up[0]
}

// panels starts the course in a groove of the body and stretches it so that every panel takes an equal share of its length, whatever its own.
func (c *Course) panels(pts []Vec, lobe func(p Vec) float64, count int) {
	steps := len(pts) - 1
	type cut struct{ step, along float64 }
	var cuts []cut
	prev := lobe(pts[0])
	for k := 1; k <= steps; k++ {
		t := lobe(pts[k])
		// Panels are counted from -count/2 to count/2, which meet at the back.
		t += float64(count) * math.Round((prev-t)/float64(count))
		// The groove between two panels is where the nearest whole number changes.
		if a := math.Round(prev); a != math.Round(t) {
			edge := clamp01((.5 - math.Abs(prev-a)) / max(math.Abs(t-prev), 1e-9))
			cuts = append(cuts, cut{float64(k-1) + edge, c.along[k-1] + (c.along[k]-c.along[k-1])*edge})
		}
		prev = t
	}
	if len(cuts) != count {
		return
	}
	// Lay the steps out again from the first groove on.
	first := cuts[0].step
	cuts = append(cuts, cut{first + float64(steps), cuts[0].along + c.Total})
	share := c.Total / float64(count)
	even := make([]float64, steps+1)
	j := 0
	for k := range even {
		s := first + float64(k)
		for j < count-1 && s >= cuts[j+1].step {
			j++
		}
		a, z := cuts[j], cuts[j+1]
		even[k] = (float64(j) + clamp01((c.read(s)-a.along)/max(z.along-a.along, 1e-12))) * share
	}
	even[steps] = c.Total
	c.from += first * c.span / float64(steps)
	c.along, c.Lobes = even, count
}

// read is the length at step s, which may run on into a second turn.
func (c *Course) read(s float64) float64 {
	n := float64(len(c.along) - 1)
	turned := 0.0
	if s >= n {
		s, turned = s-n, c.Total
	}
	k := min(int(s), len(c.along)-2)
	return turned + c.along[k] + (c.along[k+1]-c.along[k])*(s-float64(k))
}

// Place is how far p lies along the course and how far up from its middle.
func (c *Course) Place(p Vec) (u, v float64) {
	q := sub(p, c.b.Pos)
	a := math.Atan2(dot(q, c.b.axis(0)), dot(q, c.b.axis(2))) - c.from
	a -= 2 * math.Pi * math.Floor(a/(2*math.Pi))
	switch {
	case a <= c.span:
		u = c.read(a / c.span * float64(len(c.along)-1))
	case a-c.span < 2*math.Pi-a:
		// Beyond an open band's ends: the nearer one.
		u = c.Total + (a-c.span)*c.Total/c.span
	default:
		u = (a - 2*math.Pi) * c.Total / c.span
	}
	h := dot(q, c.b.axis(1))/c.b.Width + .5
	switch {
	case h <= 0:
		v = c.up[0] + h*c.b.Width
	case h >= 1:
		v = c.up[courseRows] + (h-1)*c.b.Width
	default:
		k := min(int(h*courseRows), courseRows-1)
		v = c.up[k] + (c.up[k+1]-c.up[k])*(h*courseRows-float64(k))
	}
	return u, v
}
