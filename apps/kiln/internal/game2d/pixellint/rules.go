package pixellint

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
)

// neighbours8 are the offsets of a pixel's 8 neighbours.
var neighbours8 = [8][2]int{{-1, -1}, {0, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {0, 1}, {1, 1}}

// neighbours4 are the offsets of a pixel's 4 edge neighbours.
var neighbours4 = [4][2]int{{0, -1}, {-1, 0}, {1, 0}, {0, 1}}

// palette flags visible art pixels whose colour is not in opt.Palette, one issue per colour in the order the colours first appear; without a palette, it flags the rarest colours past opt.MaxColors as one issue.
func (g *grid) palette(opt Options) []Issue {
	rgb := func(c color.NRGBA) [3]uint8 { return [3]uint8{c.R, c.G, c.B} }
	byColor := map[[3]uint8][]int{}
	var order [][3]uint8
	for i, c := range g.c {
		if c.A == 0 {
			continue
		}
		k := rgb(c)
		if _, ok := byColor[k]; !ok {
			order = append(order, k)
		}
		byColor[k] = append(byColor[k], i)
	}
	if opt.Palette != nil {
		allowed := map[[3]uint8]bool{}
		for _, p := range opt.Palette {
			allowed[[3]uint8{p.R, p.G, p.B}] = true
		}
		var out []Issue
		for _, k := range order {
			if allowed[k] {
				continue
			}
			c := color.NRGBA{k[0], k[1], k[2], 255}
			near := nearest(opt.Palette, k)
			msg := fmt.Sprintf("%s is not in the palette (%s); the nearest palette colour is %s", hexColor(c), plural(len(byColor[k]), "pixel"), hexColor(color.NRGBA{near.R, near.G, near.B, 255}))
			out = append(out, newIssue(RulePalette, msg, g.marks(byColor[k])))
		}
		return out
	}
	if opt.MaxColors <= 0 || len(order) <= opt.MaxColors {
		return nil
	}
	ranked := slices.Clone(order)
	slices.SortStableFunc(ranked, func(a, b [3]uint8) int {
		return cmp.Or(cmp.Compare(len(byColor[b]), len(byColor[a])), slices.Compare(a[:], b[:]))
	})
	var idx []int
	for _, k := range ranked[opt.MaxColors:] {
		idx = append(idx, byColor[k]...)
	}
	extra := len(ranked) - opt.MaxColors
	msg := fmt.Sprintf("%d colours, more than the %d allowed; the pixels of the %s marked", len(ranked), opt.MaxColors, plural(extra, "rarest colour"))
	if extra == 1 {
		msg = fmt.Sprintf("%d colours, more than the %d allowed; the pixels of the rarest colour marked", len(ranked), opt.MaxColors)
	}
	return []Issue{newIssue(RulePalette, msg, g.marks(idx))}
}

// nearest is the colour of pal closest to k by squared RGB distance, the earlier on a tie.
func nearest(pal []color.RGBA, k [3]uint8) color.RGBA {
	best, bestD := pal[0], -1
	for _, p := range pal {
		dr, dg, db := int(p.R)-int(k[0]), int(p.G)-int(k[1]), int(p.B)-int(k[2])
		if d := dr*dr + dg*dg + db*db; bestD < 0 || d < bestD {
			best, bestD = p, d
		}
	}
	return best
}

// orphans flags visible art pixels whose colour matches none of their 8 neighbours.
func (g *grid) orphans() []Issue {
	var out []Issue
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			k := g.key(x, y)
			if k == 0 {
				continue
			}
			alone := true
			for _, d := range neighbours8 {
				if g.key(x+d[0], y+d[1]) == k {
					alone = false
					break
				}
			}
			if alone {
				i := y*g.w + x
				msg := fmt.Sprintf("lone %s pixel matches none of its 8 neighbours", hexColor(g.c[i]))
				out = append(out, newIssue(RuleOrphans, msg, g.marks([]int{i})))
			}
		}
	}
	return out
}

// doubles flags the corner pixel of an L in a 1-pixel line: a pixel whose only same-colour neighbours are one beside it and one above or below it, which touch each other diagonally without it, while the corner between them is another colour. A square corner, where both neighbours carry on straight, is left alone, and so is an L of three pixels with nothing beyond it.
func (g *grid) doubles() []Issue {
	var out []Issue
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			k := g.key(x, y)
			if k == 0 {
				continue
			}
			var same [][2]int
			for _, d := range neighbours8 {
				if g.key(x+d[0], y+d[1]) == k {
					same = append(same, d)
				}
			}
			if len(same) != 2 {
				continue
			}
			a, b := same[0], same[1]
			if a[0] != 0 && a[1] != 0 || b[0] != 0 && b[1] != 0 || a[0] == b[0] || a[1] == b[1] {
				continue // both must be edge neighbours at a right angle
			}
			hx, vy := a[0]+b[0], a[1]+b[1] // the offset of the diagonal between them
			if g.key(x+hx, y+vy) == k {
				continue
			}
			if g.key(x+2*hx, y) == k && g.key(x, y+2*vy) == k {
				continue // a square corner
			}
			if !g.continues(x+a[0], y+a[1], x, y, x+b[0], y+b[1], k) || !g.continues(x+b[0], y+b[1], x, y, x+a[0], y+a[1], k) {
				continue
			}
			i := y*g.w + x
			msg := fmt.Sprintf("%s pixel doubles the corner of a 1-pixel line; its neighbours already touch diagonally", hexColor(g.c[i]))
			out = append(out, newIssue(RuleDoubles, msg, g.marks([]int{i})))
		}
	}
	return out
}

// continues reports whether art pixel (x, y) has a neighbour of colour k other than the two given.
func (g *grid) continues(x, y, ax, ay, bx, by int, k uint32) bool {
	for _, d := range neighbours8 {
		nx, ny := x+d[0], y+d[1]
		if nx == ax && ny == ay || nx == bx && ny == by {
			continue
		}
		if g.key(nx, ny) == k {
			return true
		}
	}
	return false
}

// aaEdges flags semi-transparent art pixels beside a clear one, and outline pixels that blend the outline colour into the fill, each as groups of touching pixels.
func (g *grid) aaEdges() []Issue {
	var out []Issue
	semi := make([]bool, g.w*g.h)
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			if a := g.alpha(x, y); a == 0 || a == 255 {
				continue
			}
			for _, d := range neighbours8 {
				if g.alpha(x+d[0], y+d[1]) == 0 {
					semi[y*g.w+x] = true
					break
				}
			}
		}
	}
	for _, comp := range components(g.w, g.h, semi) {
		msg := fmt.Sprintf("%s on the edge; a hard-edged sprite has only opaque and clear pixels", plural(len(comp), "semi-transparent pixel"))
		out = append(out, newIssue(RuleAAEdges, msg, g.marks(comp)))
	}

	// The outline: opaque pixels with a clear edge neighbour. When one colour holds most of it, other outline colours that lie between it and the colour inside are anti-aliasing.
	var edge []int
	count := map[uint32]int{}
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			if g.alpha(x, y) != 255 {
				continue
			}
			for _, d := range neighbours4 {
				if g.alpha(x+d[0], y+d[1]) == 0 {
					edge = append(edge, y*g.w+x)
					count[g.k[y*g.w+x]]++
					break
				}
			}
		}
	}
	if len(edge) < 8 {
		return out
	}
	var line uint32
	for k, n := range count {
		if n > count[line] || n == count[line] && k < line {
			line = k
		}
	}
	if count[line]*2 < len(edge) {
		return out
	}
	lc := g.c[slices.IndexFunc(g.k, func(k uint32) bool { return k == line })]
	blend := make([]bool, g.w*g.h)
	for _, i := range edge {
		if g.k[i] == line {
			continue
		}
		x, y := i%g.w, i/g.w
		for _, d := range neighbours4 {
			nx, ny := x+d[0], y+d[1]
			if g.alpha(nx, ny) != 255 {
				continue
			}
			fill := g.c[ny*g.w+nx]
			if k := g.k[ny*g.w+nx]; k != line && k != g.k[i] && between(lc, fill, g.c[i]) {
				blend[i] = true
				break
			}
		}
	}
	for _, comp := range components(g.w, g.h, blend) {
		msg := fmt.Sprintf("%s blend the outline colour %s into the fill; a hard-edged outline keeps one colour", plural(len(comp), "outline pixel"), hexColor(lc))
		out = append(out, newIssue(RuleAAEdges, msg, g.marks(comp)))
	}
	return out
}

// between reports whether c is a blend of a and b: on the segment from a to b, at least 15% from either end, and within 12 of it in RGB units.
func between(a, b, c color.NRGBA) bool {
	ab := [3]float64{float64(b.R) - float64(a.R), float64(b.G) - float64(a.G), float64(b.B) - float64(a.B)}
	ac := [3]float64{float64(c.R) - float64(a.R), float64(c.G) - float64(a.G), float64(c.B) - float64(a.B)}
	ll := ab[0]*ab[0] + ab[1]*ab[1] + ab[2]*ab[2]
	if ll < 24*24 {
		return false // a and b are too close for a blend to tell apart
	}
	t := (ab[0]*ac[0] + ab[1]*ac[1] + ab[2]*ac[2]) / ll
	if t < 0.15 || t > 0.85 {
		return false
	}
	var d float64
	for i := range ab {
		e := ac[i] - t*ab[i]
		d += e * e
	}
	return d <= 12*12
}
