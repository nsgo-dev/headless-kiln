package glassdepth

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/raytree"
)

const (
	// Share is how much of a glass's surface must lie on something opaque for it to hide that, as a window on a solid wall does, rather than show what is behind it.
	Share = 0.6
	// touching, near and around are in times the second largest side of the glass: how far behind it something lies on it, how far what is much larger than the glass still does, and how much larger that is.
	touching = 0.01
	near     = 0.15
	around   = 1.5
	// within is how far past the glass a thing may reach that the glass is there to show, such as the dial of a clock.
	within  = 0.03
	samples = 256
)

// Box is an axis-aligned box, its low corner and its high one.
type Box [2][3]float64

// size returns the second largest side of b and the axis of the smallest.
func (b Box) size() (second float64, thin int) {
	s := sub(b[1], b[0])
	for c := range 3 {
		if s[c] < s[thin] {
			thin = c
		}
	}
	second = math.Inf(1)
	for c := range 3 {
		if c != thin {
			second = min(second, s[c])
		}
	}
	return second, thin
}

// Reach is how far behind the glass in b something can be that the glass lies on.
func (b Box) Reach() float64 {
	second, _ := b.size()
	return near * second
}

// Shows reports whether glass in b is there to show a thing in the box of, gap behind it: one no larger than the glass, or one a little larger that the glass does not touch. What is behind a pane on a wall is the wall, which goes on past it.
func (b Box) Shows(of Box, gap float64) bool {
	second, thin := b.size()
	inside, beside := true, gap > touching*second
	for c := range 3 {
		if c == thin {
			continue
		}
		inside = inside && of[0][c] >= b[0][c]-within*second && of[1][c] <= b[1][c]+within*second
		beside = beside && of[1][c]-of[0][c] <= around*(b[1][c]-b[0][c])
	}
	return gap > b.Reach() || inside || beside
}

// Solid is a part of a model: the corners of its triangles, three for each, and the number of the glass it is made of, -1 for another material.
type Solid struct {
	Corners [][3]float64
	Glass   int
}

// Sealed reports for each of n glasses whether it lies on something opaque nearly everywhere, so that there is nothing to see through it. Glass that does is opaque to the others.
func Sealed(solids []Solid, n int) []bool {
	sealed := make([]bool, n)
	if !slices.ContainsFunc(solids, func(s Solid) bool { return s.Glass < 0 }) {
		return sealed
	}
	boxes := make([]Box, len(solids))
	var of [][2]int
	for s := range solids {
		boxes[s] = Box{{math.Inf(1), math.Inf(1), math.Inf(1)}, {math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
		for i, p := range solids[s].Corners {
			for c := range 3 {
				boxes[s][0][c], boxes[s][1][c] = min(boxes[s][0][c], p[c]), max(boxes[s][1][c], p[c])
			}
			if i%3 == 2 {
				of = append(of, [2]int{s, i - 2})
			}
		}
	}
	corners := func(id int) (a, b, c [3]float64) {
		t := solids[of[id][0]].Corners[of[id][1]:]
		return t[0], t[1], t[2]
	}
	ids, facing := make([]int, len(of)), make([][3]float64, len(of))
	for id := range ids {
		a, b, c := corners(id)
		ids[id], facing[id] = id, cross(sub(b, a), sub(c, a))
	}
	tree := raytree.Build(ids, corners)
	lo, hi := tree.Bounds()
	far := 2 * math.Sqrt(dot(sub(hi, lo), sub(hi, lo)))
	opaque := func(s int) bool { g := solids[s].Glass; return g < 0 || sealed[g] }
	// meets is how far from o along d the nearest opaque surface is, whose it is and whether it is met from inside that, and how far past the glass s the ray is there.
	meets := func(o, d [3]float64, s int) (at, gap float64, whose int, inside bool) {
		at, whose = math.Inf(1), -1
		tree.Each(o, d, 0, far, func(id int, t float64) {
			if opaque(of[id][0]) && t < at {
				at, whose, inside = t, of[id][0], dot(facing[id], d) > 0
			}
		})
		left, out := -1.0, false
		tree.Each(o, d, 0, at, func(id int, t float64) {
			if of[id][0] == s && t > left && t < at {
				left, out = t, dot(facing[id], d) > 0
			}
		})
		if out && !inside {
			gap = at - left
		}
		return at, gap, whose, inside
	}
	for range n {
		on, all := make([]float64, n), make([]float64, n)
		for s := range solids {
			g := solids[s].Glass
			if g < 0 || sealed[g] {
				continue
			}
			whole, sums := 0.0, make([]float64, 0, len(solids[s].Corners)/3)
			tri := solids[s].Corners
			for i := 0; i+2 < len(tri); i += 3 {
				n := cross(sub(tri[i+1], tri[i]), sub(tri[i+2], tri[i]))
				whole += math.Sqrt(dot(n, n)) / 2
				sums = append(sums, whole)
			}
			if !(whole > 0) {
				continue
			}
			second, _ := boxes[s].size()
			t := 0
			for k := range samples {
				for t < len(sums)-1 && sums[t] < whole*(float64(k)+0.5)/samples {
					t++
				}
				a, b, c := tri[3*t], tri[3*t+1], tri[3*t+2]
				n := cross(sub(b, a), sub(c, a))
				l := math.Sqrt(dot(n, n))
				if !(l > 0) {
					continue
				}
				n = scale(n, 1/l)
				u, v := math.Mod(0.5+float64(k)*0.7548776662466927, 1), math.Mod(0.5+float64(k)*0.5698402909980532, 1)
				if u+v > 1 {
					u, v = 1-u, 1-v
				}
				p := [3]float64{}
				for c2 := range 3 {
					p[c2] = a[c2] + u*(b[c2]-a[c2]) + v*(c[c2]-a[c2])
				}
				off := scale(n, 1e-4*second)
				// What lies on the glass hides it there.
				if at, _, whose, inside := meets([3]float64{p[0] + off[0], p[1] + off[1], p[2] + off[2]}, n, -1); inside || whose >= 0 && !boxes[s].Shows(boxes[whose], at) {
					continue
				}
				all[g] += whole / samples
				if _, gap, whose, _ := meets(sub(p, off), scale(n, -1), s); whose >= 0 && !boxes[s].Shows(boxes[whose], gap) {
					on[g] += whole / samples
				}
			}
		}
		more := false
		for g := range n {
			if !sealed[g] && all[g] > 0 && on[g] >= Share*all[g] {
				sealed[g], more = true, true
			}
		}
		if !more {
			break
		}
	}
	return sealed
}
