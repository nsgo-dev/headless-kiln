package world

import (
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// rect is a room's rectangle in screen cells.
type rect struct{ X, Y, W, H int }

func (a rect) overlaps(b rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// touching reports whether a and b share a stretch of wall, the cells lo..hi-1 along it, and whether that wall is vertical (the rooms side by side).
func touching(a, b rect) (vertical bool, lo, hi int, ok bool) {
	if a.X+a.W == b.X || b.X+b.W == a.X {
		lo, hi = max(a.Y, b.Y), min(a.Y+a.H, b.Y+b.H)
		if hi > lo {
			return true, lo, hi, true
		}
	}
	if a.Y+a.H == b.Y || b.Y+b.H == a.Y {
		lo, hi = max(a.X, b.X), min(a.X+a.W, b.X+b.W)
		if hi > lo {
			return false, lo, hi, true
		}
	}
	return false, 0, 0, false
}

// Room sizes in screen cells and how often a room takes each.
var (
	sizes       = [][2]int{{1, 1}, {2, 1}, {1, 2}, {2, 2}}
	sizeWeights = []float64{6, 2, 2, 1}
)

// layoutBudget bounds the placements one attempt's search tries before it gives up.
const layoutBudget = 20000

// layout places every node of g as a rectangle of screen cells, none overlapping, each touching every node it has a passage to, by a depth-first search over the spanning tree from the start: a room goes beside its parent on any side and offset, and a room closing a loop must also touch the placed rooms of its loops. It returns the rectangles moved so the world starts at cell 0, 0, and false when the search runs out of placements.
func layout(s *random.Stream, g *procgen.LayoutGraph) ([]rect, bool) {
	n := len(g.Nodes)
	tree := make([][]int, n)
	loops := make([][]int, n)
	for _, e := range g.Edges {
		if e.Loop {
			loops[e.From] = append(loops[e.From], e.To)
			loops[e.To] = append(loops[e.To], e.From)
			continue
		}
		tree[e.From] = append(tree[e.From], e.To)
		tree[e.To] = append(tree[e.To], e.From)
	}
	parent := make([]int, n)
	for i := range parent {
		parent[i] = -1
	}
	order := []int{g.Start}
	seen := make([]bool, n)
	seen[g.Start] = true
	for i := 0; i < len(order); i++ {
		for _, v := range tree[order[i]] {
			if !seen[v] {
				seen[v] = true
				parent[v] = order[i]
				order = append(order, v)
			}
		}
	}
	if len(order) != n {
		return nil, false
	}

	rects := make([]rect, n)
	placed := make([]bool, n)
	steps := 0
	var place func(i int) bool
	place = func(i int) bool {
		if i == len(order) {
			return true
		}
		v := order[i]
		for _, sz := range sizeOrder(s, v == g.Start, v == g.Goal) {
			for _, c := range besides(s, rects[max(parent[v], 0)], sz, parent[v] < 0) {
				steps++
				if steps > layoutBudget {
					return false
				}
				if slices.ContainsFunc(order[:i], func(u int) bool { return rects[u].overlaps(c) }) {
					continue
				}
				if slices.ContainsFunc(loops[v], func(u int) bool {
					_, _, _, ok := touching(rects[u], c)
					return placed[u] && !ok
				}) {
					continue
				}
				rects[v], placed[v] = c, true
				if place(i + 1) {
					return true
				}
				placed[v] = false
				if steps > layoutBudget {
					return false
				}
			}
		}
		return false
	}
	if !place(0) {
		return nil, false
	}
	minX, minY := rects[0].X, rects[0].Y
	for _, r := range rects {
		minX, minY = min(minX, r.X), min(minY, r.Y)
	}
	for i := range rects {
		rects[i].X -= minX
		rects[i].Y -= minY
	}
	return rects, true
}

// sizeOrder is the order a room tries the sizes in: weighted at random, the start's single cell only, the goal's largest first, as a boss room is.
func sizeOrder(s *random.Stream, start, goal bool) [][2]int {
	switch {
	case start:
		return sizes[:1]
	case goal:
		return [][2]int{{2, 2}, {2, 1}, {1, 2}, {1, 1}}
	}
	out := make([][2]int, 0, len(sizes))
	for _, k := range s.SampleWeighted(sizeWeights, len(sizes)) {
		out = append(out, sizes[k])
	}
	return out
}

// besides lists the rectangles of size sz that share a wall with p, in random order; the first room sits at the origin.
func besides(s *random.Stream, p rect, sz [2]int, first bool) []rect {
	w, h := sz[0], sz[1]
	if first {
		return []rect{{0, 0, w, h}}
	}
	var out []rect
	for y := p.Y - h + 1; y < p.Y+p.H; y++ {
		out = append(out, rect{p.X + p.W, y, w, h}, rect{p.X - w, y, w, h})
	}
	for x := p.X - w + 1; x < p.X+p.W; x++ {
		out = append(out, rect{x, p.Y + p.H, w, h}, rect{x, p.Y - h, w, h})
	}
	random.Shuffle(s, out)
	return out
}
