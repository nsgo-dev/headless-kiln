package mediaregions

import (
	"cmp"
	"math"
	"slices"
)

// comparison holds the two pictures while their regions are matched.
type comparison struct {
	w, h         int
	a, b         []lab
	ref, model   Image
	least        int
	slack, reach float64
	differs      []bool
	// told marks the pixels a finding accounts for.
	told  []bool
	found []Finding
}

// region is a connected piece of one palette colour.
type region struct {
	label  int
	pixels []int
	x, y   float64
}

// regions lists the connected pieces of each colour of at least least pixels, and says which one each pixel is in, -1 for none.
func regions(l []int, w, least int) ([]region, []int) {
	h := len(l) / w
	of := make([]int, len(l))
	for i := range of {
		of[i] = -1
	}
	seen := make([]bool, len(l))
	var out []region
	for i := range l {
		if l[i] < 0 || seen[i] {
			continue
		}
		seen[i] = true
		px := []int{i}
		for k := 0; k < len(px); k++ {
			p := px[k]
			x, y := p%w, p/w
			for _, q := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
				if q[0] < 0 || q[1] < 0 || q[0] >= w || q[1] >= h {
					continue
				}
				if j := q[1]*w + q[0]; !seen[j] && l[j] == l[i] {
					seen[j] = true
					px = append(px, j)
				}
			}
		}
		if len(px) < least {
			continue
		}
		r := region{label: l[i], pixels: px}
		for _, p := range px {
			of[p] = len(out)
			r.x += float64(p%w) / float64(len(px))
			r.y += float64(p/w) / float64(len(px))
		}
		out = append(out, r)
	}
	return out, of
}

// match pairs the regions of the two pictures and reports those that differ. la and lb are the pixels' colours of the palette.
func (c *comparison) match(la, lb []int) {
	ra, ofA := regions(la, c.w, c.least)
	rb, ofB := regions(lb, c.w, c.least)
	// Regions of one colour that lie over each other are the same thing, however many pieces a line or a fold cuts them into.
	group := make([]int, len(ra)+len(rb))
	for i := range group {
		group[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if group[i] != i {
			group[i] = find(group[i])
		}
		return group[i]
	}
	over := map[[2]int]int{}
	for i := range ofA {
		if ofA[i] >= 0 && ofB[i] >= 0 && la[i] == lb[i] {
			over[[2]int{ofA[i], ofB[i]}]++
		}
	}
	for i := range ra {
		for j := range rb {
			if n := over[[2]int{i, j}]; n > 0 && float64(n) >= 0.2*float64(min(len(ra[i].pixels), len(rb[j].pixels))) {
				group[find(i)] = find(len(ra) + j)
			}
		}
	}
	// What is left over is paired with the nearest region of its colour and about its size.
	paired := func(k int, side int) bool {
		g := find(k)
		for i := range group {
			if (i < len(ra)) != (side == 0) && find(i) == g {
				return true
			}
		}
		return false
	}
	type pair struct {
		i, j int
		d    float64
	}
	var near []pair
	for i := range ra {
		if paired(i, 0) {
			continue
		}
		for j := range rb {
			ratio := float64(len(ra[i].pixels)) / float64(len(rb[j].pixels))
			if d := math.Hypot(ra[i].x-rb[j].x, ra[i].y-rb[j].y); !paired(len(ra)+j, 1) && ra[i].label == rb[j].label && d < c.reach && ratio > 1/2.5 && ratio < 2.5 {
				near = append(near, pair{i, j, d})
			}
		}
	}
	slices.SortStableFunc(near, func(x, y pair) int { return cmp.Compare(x.d, y.d) })
	for _, p := range near {
		if !paired(p.i, 0) && !paired(len(ra)+p.j, 1) {
			group[find(p.i)] = find(len(ra) + p.j)
		}
	}
	type both struct{ a, b []int }
	sets := map[int]*both{}
	var order []int
	for i := range group {
		g := find(i)
		s := sets[g]
		if s == nil {
			s = &both{}
			sets[g] = s
			order = append(order, g)
		}
		if i < len(ra) {
			s.a = append(s.a, i)
		} else {
			s.b = append(s.b, i-len(ra))
		}
	}
	gather := func(rs []region, ids []int) (px []int) {
		for _, i := range ids {
			px = append(px, rs[i].pixels...)
		}
		return px
	}
	recolored := map[int]bool{}
	for _, g := range order {
		s := sets[g]
		if len(s.a) == 0 || len(s.b) > 0 {
			continue
		}
		px := gather(ra, s.a)
		// The model may have this region in another colour: one of its own regions that fills the same place.
		counts := map[int]int{}
		for _, p := range px {
			if j := ofB[p]; j >= 0 {
				counts[j]++
			}
		}
		best := -1
		for j := range rb {
			if counts[j] > 0 && (best < 0 || counts[j] > counts[best]) {
				best = j
			}
		}
		if best >= 0 && float64(counts[best]) > 0.5*float64(len(px)+len(rb[best].pixels)-counts[best]) {
			recolored[best] = true
			c.report(Color, px, rb[best].pixels, px)
			continue
		}
		if !c.blend(px, c.a, la) {
			c.report(Missing, px, px, px)
		}
	}
	for _, g := range order {
		if s := sets[g]; len(s.a) == 0 && !recolored[s.b[0]] {
			if px := gather(rb, s.b); !c.blend(px, c.b, lb) {
				c.report(Extra, px, px, px)
			}
		}
	}
	// Where one region ends too early another goes on too far, and what lies on the other is the one to name: the one whose colour there is less of.
	common := map[int]int{}
	for _, l := range la {
		common[l]++
	}
	slices.SortStableFunc(order, func(x, y int) int {
		of := func(g int) int {
			if s := sets[g]; len(s.a) > 0 {
				return common[ra[s.a[0]].label]
			}
			return 0
		}
		return cmp.Compare(of(x), of(y))
	})
	for _, g := range order {
		if s := sets[g]; len(s.a) > 0 && len(s.b) > 0 {
			c.compareEdges(gather(ra, s.a), gather(rb, s.b))
		}
	}
	c.merge()
}

// compareEdges reports a region both pictures have when an edge of it lies elsewhere, its form differs or its colour is off.
func (c *comparison) compareEdges(a, b []int) {
	ba, bb := c.bounds(a), c.bounds(b)
	in := make(map[int]bool, len(a))
	for _, p := range a {
		in[p] = true
	}
	common := 0
	var apartPx []int
	for _, p := range b {
		if in[p] {
			common++
			delete(in, p)
		} else {
			apartPx = append(apartPx, p)
		}
	}
	for _, p := range a {
		if in[p] {
			apartPx = append(apartPx, p)
		}
	}
	x0, x1, y0, y1 := bb.X0-ba.X0, bb.X1-ba.X1, bb.Y0-ba.Y0, bb.Y1-ba.Y1
	far := func(v float64) bool { return math.Abs(v) > c.slack }
	together := func(p, q float64) bool {
		return far(p) && far(q) && p*q > 0 && math.Abs(p-q) < 0.5*max(math.Abs(p), math.Abs(q))
	}
	kind := ""
	switch {
	case (together(x0, x1) || together(y0, y1)) && !(far(x0) != far(x1)) && !(far(y0) != far(y1)):
		kind = Moved
	case far(x0) || far(x1) || far(y0) || far(y1):
		kind = Edge
	case float64(common) < 0.6*float64(len(a)+len(b)-common):
		kind = Shape
	}
	if kind != "" {
		c.report(kind, a, b, apartPx)
	}
	// The same region in a colour near enough to be recognised can still be the wrong one.
	if ma, mb := c.mean(c.a, a, c.ref.Mask), c.mean(c.b, b, c.model.Mask); math.Hypot(ma[1]-mb[1], ma[2]-mb[2]) > 0.035 && common >= c.least {
		c.found = append(c.found, c.finding(Color, a, b, b, common))
	}
}

// blend reports whether the region px of a picture with colours col and labels l is only the soft border between two others: a thin strip of a colour between theirs.
func (c *comparison) blend(px []int, col []lab, l []int) bool {
	in := make(map[int]bool, len(px))
	for _, p := range px {
		in[p] = true
	}
	rim := 0
	sums, n := map[int]lab{}, map[int]int{}
	for _, p := range px {
		x, y := p%c.w, p/c.w
		outer := false
		for _, q := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
			if q[0] < 0 || q[1] < 0 || q[0] >= c.w || q[1] >= c.h {
				continue
			}
			j := q[1]*c.w + q[0]
			if in[j] {
				continue
			}
			outer = true
			if l[j] >= 0 {
				s := sums[l[j]]
				for k := range 3 {
					s[k] += col[j][k]
				}
				sums[l[j]] = s
				n[l[j]]++
			}
		}
		if outer {
			rim++
		}
	}
	if len(n) < 2 || float64(len(px)) > float64(rim)/2*3*c.slack {
		return false
	}
	ls := make([]int, 0, len(n))
	for k := range n {
		ls = append(ls, k)
	}
	slices.SortFunc(ls, func(x, y int) int { return cmp.Or(cmp.Compare(n[y], n[x]), cmp.Compare(x, y)) })
	end := func(k int) lab {
		s := sums[ls[k]]
		for i := range 3 {
			s[i] /= float64(n[ls[k]])
		}
		return s
	}
	a, b := end(0), end(1)
	m := c.mean(col, px, nil)
	var t, d float64
	for k := range 3 {
		t += (m[k] - a[k]) * (b[k] - a[k])
		d += (b[k] - a[k]) * (b[k] - a[k])
	}
	if d == 0 {
		return false
	}
	t /= d
	return t > 0 && t < 1 && m.dist(lab{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1]), a[2] + t*(b[2]-a[2])}) < apart
}

// report adds a finding about the reference's pixels a and the model's b if enough of the pixels where they differ do show another colour that no finding before it accounts for.
func (c *comparison) report(kind string, a, b, where []int) {
	var px []int
	for _, p := range where {
		if c.differs[p] && !c.told[p] {
			px = append(px, p)
		}
	}
	if len(px) < c.least {
		return
	}
	// What the two show there must differ on the whole too, not only in the shade of single pixels, where the reference has the region or where the model does: together the two halves of a region that moved would even out.
	mine := map[int]bool{}
	for _, p := range a {
		mine[p] = true
	}
	var here, there []int
	for _, p := range px {
		if mine[p] {
			here = append(here, p)
		} else {
			there = append(there, p)
		}
	}
	differ := func(px []int) bool {
		return len(px) > 0 && c.mean(c.a, px, c.ref.Mask).dist(c.mean(c.b, px, c.model.Mask)) >= apart*0.9
	}
	if !differ(here) && !differ(there) {
		return
	}
	for _, p := range px {
		c.told[p] = true
	}
	if kind == Missing || kind == Extra {
		a, b = px, px
	}
	c.found = append(c.found, c.finding(kind, a, b, px, len(px)))
}

func (c *comparison) finding(kind string, a, b, px []int, pixels int) Finding {
	f := Finding{Kind: kind, Ref: c.color(c.ref, a), Model: c.color(c.model, b), RefBox: c.bounds(a), ModelBox: c.bounds(b), Pixels: pixels, Places: 1}
	f.X, f.Y = c.inside(px)
	f.ModelX, f.ModelY = f.X, f.Y
	if kind != Missing && kind != Extra {
		f.ModelX, f.ModelY = c.inside(b)
	}
	return f
}

// merge joins the findings of one colour mistaken for another, such as a wrong skin on face and hands.
func (c *comparison) merge() {
	var out []Finding
	for _, f := range c.found {
		i := -1
		if f.Kind == Color {
			i = slices.IndexFunc(out, func(o Finding) bool {
				return o.Kind == Color && weigh(oklab(o.Ref)).dist(weigh(oklab(f.Ref))) < apart && weigh(oklab(o.Model)).dist(weigh(oklab(f.Model))) < apart
			})
		}
		if i < 0 {
			out = append(out, f)
			continue
		}
		o := &out[i]
		big := *o
		if f.Pixels > big.Pixels {
			big = f
		}
		big.Pixels, big.Places = o.Pixels+f.Pixels, o.Places+1
		*o = big
	}
	c.found = out
}

func (c *comparison) mean(px []lab, at []int, mask []bool) (m lab) {
	n := 0.0
	for _, p := range at {
		if mask == nil || mask[p] {
			for k := range 3 {
				m[k] += px[p][k]
			}
			n++
		}
	}
	for k := range 3 {
		m[k] /= max(n, 1)
	}
	return m
}

// color is the middle sRGB colour of img at the pixels at.
func (c *comparison) color(img Image, at []int) (out [3]uint8) {
	for k := range 3 {
		var v []uint8
		for _, p := range at {
			if img.Mask[p] {
				v = append(v, img.RGB[p][k])
			}
		}
		if len(v) > 0 {
			slices.Sort(v)
			out[k] = v[len(v)/2]
		}
	}
	return out
}

func (c *comparison) bounds(px []int) Box {
	xs, ys := make([]int, len(px)), make([]int, len(px))
	for i, p := range px {
		xs[i], ys[i] = p%c.w, p/c.w
	}
	slices.Sort(xs)
	slices.Sort(ys)
	k := len(px) / 100
	return Box{float64(xs[k]), float64(ys[k]), float64(xs[len(xs)-1-k] + 1), float64(ys[len(ys)-1-k] + 1)}
}

// inside is the pixel of px farthest from any pixel that is not one of them.
func (c *comparison) inside(px []int) (x, y int) {
	in := make([]bool, c.w*c.h)
	for _, p := range px {
		in[p] = true
	}
	last := px[0]
	for left := len(px); left > 0; {
		var edge []int
		for _, p := range px {
			if !in[p] {
				continue
			}
			x, y := p%c.w, p/c.w
			if x == 0 || y == 0 || x == c.w-1 || y == c.h-1 || !in[p-1] || !in[p+1] || !in[p-c.w] || !in[p+c.w] {
				edge = append(edge, p)
			}
		}
		last = edge[len(edge)/2]
		for _, p := range edge {
			in[p] = false
		}
		left -= len(edge)
	}
	return last % c.w, last / c.w
}
