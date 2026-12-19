package pixellint

import (
	"fmt"
	"image/color"
	"slices"
)

// view is the art pixel grid seen turned or flipped, so one scan for top edges finds every edge: at reads the grid at view coordinates of a w x h view, and orig maps them back.
type view struct {
	w, h int
	orig func(x, y int) (int, int)
}

// views are the grid as it is, flipped upside down, transposed and transposed then flipped: their top edges are the grid's top, bottom, left and right edges.
func (g *grid) views() []view {
	return []view{
		{g.w, g.h, func(x, y int) (int, int) { return x, y }},
		{g.w, g.h, func(x, y int) (int, int) { return x, g.h - 1 - y }},
		{g.h, g.w, func(x, y int) (int, int) { return y, x }},
		{g.h, g.w, func(x, y int) (int, int) { return g.w - 1 - y, x }},
	}
}

// edgeRun is a horizontal run of top-edge pixels of a view: x0 <= x < x1 on row y.
type edgeRun struct{ x0, x1, y int }

// staircases calls fn for every staircase of a view's top edge in a mask: top-edge runs that each start where the one before ends, one row lower (descending) or higher (ascending), a shallow line or curve drawn as steps. Steep lines are the shallow staircases of the transposed views.
func staircases(v view, filled func(x, y int) bool, fn func([]edgeRun)) {
	rows := make([][]edgeRun, v.h)
	for y := 0; y < v.h; y++ {
		for x := 0; x < v.w; {
			if !filled(x, y) || filled(x, y-1) {
				x++
				continue
			}
			x0 := x
			for x < v.w && filled(x, y) && !filled(x, y-1) {
				x++
			}
			rows[y] = append(rows[y], edgeRun{x0, x, y})
		}
	}
	find := func(y, x0 int) (edgeRun, bool) {
		if y < 0 || y >= v.h {
			return edgeRun{}, false
		}
		for _, r := range rows[y] {
			if r.x0 == x0 {
				return r, true
			}
		}
		return edgeRun{}, false
	}
	endsAt := func(y, x1 int) bool {
		if y < 0 || y >= v.h {
			return false
		}
		for _, r := range rows[y] {
			if r.x1 == x1 {
				return true
			}
		}
		return false
	}
	for _, dy := range []int{1, -1} {
		for y := 0; y < v.h; y++ {
			for _, r := range rows[y] {
				if endsAt(y-dy, r.x0) {
					continue // not the first step
				}
				chain := []edgeRun{r}
				for {
					next, ok := find(chain[len(chain)-1].y+dy, chain[len(chain)-1].x1)
					if !ok {
						break
					}
					chain = append(chain, next)
				}
				if len(chain) >= 3 {
					fn(chain)
				}
			}
		}
	}
}

// irregular returns the indices of the runs that break a staircase's rhythm. A run longer or shorter than both its neighbours is a jaggy unless it alternates with them by one pixel (2-1-2), which a straight line does; where a line alternates two lengths with one of them always alone, the streaks of the other between them must differ by at most one too, or the shortest streak is a jaggy.
func irregular(l []int) []int {
	flag := map[int]bool{}
	for i := 1; i+1 < len(l); i++ {
		a, b, c := l[i-1], l[i], l[i+1]
		if !(b < a && b < c || b > a && b > c) {
			continue
		}
		if a != c || abs(a-b) > 1 {
			flag[i] = true
		}
	}
	// Second level: in each stretch of two lengths one apart, the lone length's separators.
	for s := 0; s < len(l); {
		lo, hi, e := l[s], l[s], s+1
		for e < len(l) && max(hi, l[e])-min(lo, l[e]) <= 1 {
			lo, hi = min(lo, l[e]), max(hi, l[e])
			e++
		}
		if hi > lo {
			for _, lone := range []int{lo, hi} {
				isolated := true
				for i := s + 1; i < e; i++ {
					if l[i] == lone && l[i-1] == lone {
						isolated = false
					}
				}
				if !isolated {
					continue
				}
				// streaks of other between two lone runs
				type streak struct{ from, n int }
				var streaks []streak
				last := -1
				for i := s; i < e; i++ {
					if l[i] != lone {
						continue
					}
					if last >= 0 && i-last-1 > 0 {
						streaks = append(streaks, streak{last + 1, i - last - 1})
					}
					last = i
				}
				if len(streaks) < 2 {
					continue
				}
				short, long := streaks[0], streaks[0]
				for _, st := range streaks[1:] {
					if st.n < short.n {
						short = st
					}
					if st.n > long.n {
						long = st
					}
				}
				if long.n-short.n > 1 {
					for i := short.from; i < short.from+short.n; i++ {
						flag[i] = true
					}
				}
			}
		}
		if e == s+1 {
			s++
		} else {
			s = e - 1
		}
		if s >= len(l)-1 {
			break
		}
	}
	out := make([]int, 0, len(flag))
	for i := range flag {
		out = append(out, i)
	}
	slices.Sort(out)
	return out
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// jaggies flags the runs of the silhouette's outline, the art pixels at least half opaque, that break the rhythm of their staircase, as groups of touching pixels.
func (g *grid) jaggies() []Issue {
	set := make([]bool, g.w*g.h)
	steps := map[int][]int{}
	for _, v := range g.views() {
		filled := func(x, y int) bool {
			if x < 0 || y < 0 || x >= v.w || y >= v.h {
				return false
			}
			ox, oy := v.orig(x, y)
			return g.alpha(ox, oy) >= 128 // faint anti-aliasing is the aa-edges rule's, not part of the outline
		}
		staircases(v, filled, func(chain []edgeRun) {
			lens := make([]int, len(chain))
			for i, r := range chain {
				lens[i] = r.x1 - r.x0
			}
			for _, i := range irregular(lens) {
				r := chain[i]
				for x := r.x0; x < r.x1; x++ {
					ox, oy := v.orig(x, r.y)
					set[oy*g.w+ox] = true
					if _, ok := steps[oy*g.w+ox]; !ok {
						steps[oy*g.w+ox] = lens
					}
				}
			}
		})
	}
	var out []Issue
	for _, comp := range components(g.w, g.h, set) {
		msg := fmt.Sprintf("%s break the outline's step rhythm %s", plural(len(comp), "pixel"), stepText(steps[comp[0]]))
		if len(comp) == 1 {
			msg = fmt.Sprintf("1 pixel breaks the outline's step rhythm %s", stepText(steps[comp[0]]))
		}
		out = append(out, newIssue(RuleJaggies, msg, g.marks(comp)))
	}
	return out
}

// stepText writes run lengths as 1-2-1-3, at most 12 of them.
func stepText(l []int) string {
	s := ""
	for i, n := range l {
		if i == 12 {
			return s + "-..."
		}
		if i > 0 {
			s += "-"
		}
		s += fmt.Sprint(n)
	}
	return s
}

// luma is the integer luma 2R+5G+B that mediacore sorts palettes by.
func luma(c color.NRGBA) int { return 2*int(c.R) + 5*int(c.G) + int(c.B) }

// band is a run of one shade, on a row of a view, between a darker and a lighter shade.
type band struct {
	x0, n      int
	a, b, c    uint32
	ac, bc, cc color.NRGBA
}

// banding flags shade bands that keep one width while they step sideways for at least three rows: a run of 1 to 4 pixels of shade B between shades A and C, all opaque, with B's luma between theirs, that the next row repeats with the same colours and width, shifted along the same direction by at most its width.
func (g *grid) banding() []Issue {
	set := make([]bool, g.w*g.h)
	info := map[int]band{}
	vs := g.views()
	for _, v := range []view{vs[0], vs[2]} { // rows and columns: a band reads the same from either side
		at := func(x, y int) (uint32, color.NRGBA) {
			ox, oy := v.orig(x, y)
			if !g.in(ox, oy) {
				return 0, color.NRGBA{}
			}
			return g.k[oy*g.w+ox], g.c[oy*g.w+ox]
		}
		rows := make([][]band, v.h)
		for y := 0; y < v.h; y++ {
			for x := 0; x < v.w; {
				kb, cb := at(x, y)
				x0 := x
				for x < v.w {
					if k, _ := at(x, y); k != kb {
						break
					}
					x++
				}
				if x0 == 0 || x >= v.w || cb.A != 255 || x-x0 > 4 {
					continue
				}
				ka, ca := at(x0-1, y)
				kc, cc := at(x, y)
				if ca.A != 255 || cc.A != 255 || ka == kc {
					continue
				}
				la, lb, lc := luma(ca), luma(cb), luma(cc)
				if !(la < lb && lb < lc || la > lb && lb > lc) {
					continue
				}
				rows[y] = append(rows[y], band{x0, x - x0, ka, kb, kc, ca, cb, cc})
			}
		}
		used := map[[2]int]bool{}
		for y := 0; y < v.h; y++ {
			for _, b := range rows[y] {
				if used[[2]int{y, b.x0}] {
					continue
				}
				chain := []band{b}
				dir := 0
				for yy := y + 1; yy < v.h; yy++ {
					prev := chain[len(chain)-1]
					found := false
					for _, nb := range rows[yy] {
						shift := nb.x0 - prev.x0
						if nb.a != b.a || nb.b != b.b || nb.c != b.c || nb.n != b.n || abs(shift) > b.n {
							continue
						}
						if shift != 0 && dir != 0 && (shift > 0) != (dir > 0) {
							continue
						}
						if shift != 0 {
							dir = shift
						}
						chain = append(chain, nb)
						used[[2]int{yy, nb.x0}] = true
						found = true
						break
					}
					if !found {
						break
					}
				}
				moves := 0
				for i := 1; i < len(chain); i++ {
					if chain[i].x0 != chain[i-1].x0 {
						moves++
					}
				}
				if len(chain) < 3 || moves < 2 {
					continue
				}
				for i, cb := range chain {
					for x := cb.x0; x < cb.x0+cb.n; x++ {
						ox, oy := v.orig(x, y+i)
						set[oy*g.w+ox] = true
						if _, ok := info[oy*g.w+ox]; !ok {
							info[oy*g.w+ox] = b
						}
					}
				}
			}
		}
	}
	var out []Issue
	for _, comp := range components(g.w, g.h, set) {
		b := info[comp[0]]
		msg := fmt.Sprintf("%s of %s between %s and %s keep one width along a stair-step, so the shading reads as parallel stripes", plural(len(comp), "pixel"), hexColor(b.bc), hexColor(b.ac), hexColor(b.cc))
		out = append(out, newIssue(RuleBanding, msg, g.marks(comp)))
	}
	return out
}
