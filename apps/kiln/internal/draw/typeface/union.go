package typeface

import (
	"math"
	"math/bits"
	"slices"
)

// grid is how many steps of the grid, on which outlines are put together exactly, make an em.
const grid = 1 << 18

type node struct{ x, y int64 }

// side is a piece of an outline from the lower to the upper node, and how many times more the outlines go up it than down.
type side struct {
	a, b node
	up   int
}

func (n node) less(o node) bool { return n.y < o.y || n.y == o.y && n.x < o.x }

// turn is twice the area of the triangle abc, positive when it goes counter-clockwise.
func turn(a, b, c node) int64 { return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x) }

// Union returns the outlines of what loops cover, by the rule of font files: a place is ink when the loops around it do not cancel out. In the result no outline crosses or touches another, outer ones go round counter-clockwise and holes clockwise. Loops that already are like that keep their points.
func Union(loops [][]Pt) [][]Pt {
	rings := make([][]node, 0, len(loops))
	for _, l := range loops {
		var r []node
		for _, p := range l {
			n := node{int64(math.Round(p.X * grid)), int64(math.Round(p.Y * grid))}
			if len(r) == 0 || r[len(r)-1] != n {
				r = append(r, n)
			}
		}
		for len(r) > 1 && r[0] == r[len(r)-1] {
			r = r[:len(r)-1]
		}
		if len(r) >= 3 {
			rings = append(rings, r)
		}
	}
	return trace(edge(cross(rings)))
}

// cross cuts the sides of the rings wherever they meet, until they only share ends.
func cross(rings [][]node) []side {
	var all []side
	for _, r := range rings {
		for i, a := range r {
			b := r[(i+1)%len(r)]
			if b.less(a) {
				all = append(all, side{b, a, -1})
			} else {
				all = append(all, side{a, b, 1})
			}
		}
	}
	// A crossing is rounded to the grid, which bends the sides it cuts by less than a step; that may make them meet others.
	for range 8 {
		all = merge(all)
		cuts := make([][]node, len(all))
		n := 0
		add := func(i int, p node) {
			if p != all[i].a && p != all[i].b {
				cuts[i], n = append(cuts[i], p), n+1
			}
		}
		for i := range all {
			s := &all[i]
			lo, hi := min(s.a.x, s.b.x), max(s.a.x, s.b.x)
			// The sides are in the order of their lower ends.
			for j := i + 1; j < len(all) && all[j].a.y <= s.b.y; j++ {
				o := &all[j]
				if max(o.a.x, o.b.x) < lo || min(o.a.x, o.b.x) > hi {
					continue
				}
				c, d := turn(s.a, s.b, o.a), turn(s.a, s.b, o.b)
				e, f := turn(o.a, o.b, s.a), turn(o.a, o.b, s.b)
				on := func(k int, q *side, p node) {
					if p.x >= min(q.a.x, q.b.x) && p.x <= max(q.a.x, q.b.x) && p.y >= q.a.y && p.y <= q.b.y {
						add(k, p)
					}
				}
				if c == 0 {
					on(i, s, o.a)
				}
				if d == 0 {
					on(i, s, o.b)
				}
				if e == 0 {
					on(j, o, s.a)
				}
				if f == 0 {
					on(j, o, s.b)
				}
				if (c < 0) != (d < 0) && (e < 0) != (f < 0) && c != 0 && d != 0 && e != 0 && f != 0 {
					p := node{o.a.x + along(o.b.x-o.a.x, c, d), o.a.y + along(o.b.y-o.a.y, c, d)}
					add(i, p)
					add(j, p)
				}
			}
		}
		if n == 0 {
			break
		}
		var next []side
		for i, s := range all {
			ps := cuts[i]
			at := func(p node) int64 { return (p.x-s.a.x)*(s.b.x-s.a.x) + (p.y-s.a.y)*(s.b.y-s.a.y) }
			slices.SortFunc(ps, func(p, q node) int {
				switch a, b := at(p), at(q); {
				case a < b:
					return -1
				case a > b:
					return 1
				}
				return 0
			})
			last := s.a
			for _, p := range append(ps, s.b) {
				switch {
				case last.less(p):
					next = append(next, side{last, p, s.up})
				case p.less(last):
					next = append(next, side{p, last, -s.up})
				}
				last = p
			}
		}
		all = next
	}
	return all
}

// along is d * c / (c - e), rounded, for c and e on two sides of zero.
func along(d, c, e int64) int64 {
	neg := d < 0
	if neg {
		d = -d
	}
	if c < 0 {
		c, e = -c, -e
	}
	all := uint64(c) + uint64(-e)
	hi, lo := bits.Mul64(uint64(d), uint64(c))
	lo, carry := bits.Add64(lo, all/2, 0)
	q, _ := bits.Div64(hi+carry, lo, all)
	if neg {
		return -int64(q)
	}
	return int64(q)
}

// merge puts the sides in order and makes one of those between the same ends.
func merge(all []side) []side {
	slices.SortFunc(all, func(s, o side) int {
		switch {
		case s.a.less(o.a):
			return -1
		case o.a.less(s.a):
			return 1
		case s.b.less(o.b):
			return -1
		case o.b.less(s.b):
			return 1
		}
		return 0
	})
	out := all[:0]
	for _, s := range all {
		if n := len(out); n > 0 && out[n-1].a == s.a && out[n-1].b == s.b {
			out[n-1].up += s.up
			continue
		}
		out = append(out, s)
	}
	return slices.DeleteFunc(out, func(s side) bool { return s.up == 0 })
}

// edge keeps the sides with ink on one side only, each from its first to its second node with the ink on its left.
func edge(all []side) [][2]node {
	var out [][2]node
	for i := range all {
		s := &all[i]
		// How many times the loops go round a place just beside the middle of s, seen from there to the right, or upwards beside a level side.
		n := 0
		mx, my := s.a.x+s.b.x, s.a.y+s.b.y
		m := node{mx, my}
		level := s.a.y == s.b.y
		for j := range all {
			o := &all[j]
			if i == j {
				continue
			}
			a, b := node{2 * o.a.x, 2 * o.a.y}, node{2 * o.b.x, 2 * o.b.y}
			if !level {
				if a.y > my {
					break
				}
				if b.y > my && turn(a, b, m) > 0 {
					n += o.up
				}
				continue
			}
			up := o.up
			if b.x < a.x {
				a, b, up = b, a, -up
			}
			if a.x <= mx && b.x > mx && turn(a, b, m) < 0 {
				n -= up
			}
		}
		// Right of a side that goes up the loops go round n times, left of it up times more; above a level one that goes right up times more than n would be below.
		left, right := n+s.up, n
		if level {
			left, right = n, n-s.up
		}
		switch {
		case left != 0 && right == 0:
			out = append(out, [2]node{s.a, s.b})
		case left == 0 && right != 0:
			out = append(out, [2]node{s.b, s.a})
		}
	}
	return out
}

// trace strings the sides to loops. Where ink meets ink at a point only, each loop keeps to its own ink and a little away from the point.
func trace(all [][2]node) [][]Pt {
	from := map[node][]int{}
	for i, s := range all {
		from[s[0]] = append(from[s[0]], i)
	}
	used := make([]bool, len(all))
	var out [][]Pt
	for i := range all {
		if used[i] {
			continue
		}
		var l []node
		for k := i; !used[k]; {
			used[k] = true
			a, v := all[k][0], all[k][1]
			l = append(l, a)
			next := from[v]
			best := -1
			for _, c := range next {
				if best < 0 || sooner(v, a, all[c][1], all[best][1]) {
					best = c
				}
			}
			if best < 0 {
				break
			}
			k = best
		}
		if loop := tidy(l, from); loop != nil {
			out = append(out, loop)
		}
	}
	return out
}

// sooner reports whether, turning clockwise about v from a, p comes before q.
func sooner(v, a, p, q node) bool {
	angle := func(n node) float64 {
		t := math.Atan2(float64(a.y-v.y), float64(a.x-v.x)) - math.Atan2(float64(n.y-v.y), float64(n.x-v.x))
		if t <= 0 {
			t += 2 * math.Pi
		}
		return t
	}
	return angle(p) < angle(q)
}

// tidy leaves out the nodes of a loop that lie on a straight line, and crumbs altogether, and draws the corners in where the loop shares a node.
func tidy(l []node, from map[node][]int) []Pt {
	for again := true; again && len(l) >= 3; {
		again = false
		for i := 0; i < len(l) && len(l) >= 3; i++ {
			a, b := l[(i+len(l)-1)%len(l)], l[(i+1)%len(l)]
			d := math.Hypot(float64(b.x-a.x), float64(b.y-a.y))
			if t := math.Abs(float64(turn(a, l[i], b))); len(from[l[i]]) < 2 && t <= 1.5*d {
				l, again = slices.Delete(l, i, i+1), true
				i--
			}
		}
	}
	if len(l) < 3 {
		return nil
	}
	area := 0.0
	for i, a := range l {
		b := l[(i+1)%len(l)]
		area += (float64(a.x)*float64(b.y) - float64(b.x)*float64(a.y)) / 2 / (grid * grid)
	}
	if math.Abs(area) < 2e-6 {
		return nil
	}
	out := make([]Pt, len(l))
	for i, n := range l {
		p := Pt{float64(n.x) / grid, float64(n.y) / grid}
		if len(from[n]) > 1 {
			a, b := l[(i+len(l)-1)%len(l)], l[(i+1)%len(l)]
			ux, uy := float64(n.x-a.x), float64(n.y-a.y)
			vx, vy := float64(b.x-n.x), float64(b.y-n.y)
			u, v := math.Hypot(ux, uy), math.Hypot(vx, vy)
			// The ink is on the left of both sides.
			x, y := -uy/u-vy/v, ux/u+vx/v
			if k := math.Hypot(x, y); k > 1e-9 {
				p.X += .0008 * x / k
				p.Y += .0008 * y / k
			}
		}
		out[i] = p
	}
	return out
}
