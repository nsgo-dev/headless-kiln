package rig2d

import (
	"container/heap"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// autoSkelSide is the longest side AutoSkeleton thins at; larger silhouettes are sampled down to it first.
const autoSkelSide = 512

// AutoSkeleton guesses a skeleton for a one-part sprite from its silhouette's medial axis: the largest island above the threshold alpha, its holes filled, thinned to one-pixel lines (Zhang and Suen); the lines are walked as a shortest-path tree from the point nearest the silhouette's centroid, branches shorter than the silhouette is thick dropped as bumps rather than limbs, and each remaining run cut into bones where it bends and where it is longer than a fifth of the silhouette. The root bone starts at that point and runs along the run with the most line beyond it.
func AutoSkeleton(img *image.NRGBA, threshold float64) (*Skeleton, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	f := max(1, int(math.Ceil(float64(max(w, h))/autoSkelSide)))
	sw, sh := (w+f-1)/f, (h+f-1)/f
	// The mask is sampled down (a cell is solid when any of its pixels is) and padded by one empty pixel, so the distance to the outside counts the canvas edge.
	pw, ph := sw+2, sh+2
	mask := make([]bool, pw*ph)
	cut := uint8(math.Min(254, math.Floor(threshold*255)))
	for y := range h {
		for x := range w {
			if img.Pix[img.PixOffset(b.Min.X+x, b.Min.Y+y)+3] > cut {
				mask[(y/f+1)*pw+x/f+1] = true
			}
		}
	}
	mask = largestIsland(mask, pw, ph)
	if mask == nil {
		return nil, fmt.Errorf("no pixels above alpha %v to guess a skeleton from", threshold)
	}
	fillHoles(mask, pw, ph)
	outside := make([]bool, len(mask))
	cx, cy, n := 0.0, 0.0, 0.0
	for i, s := range mask {
		outside[i] = !s
		if s {
			cx += float64(i % pw)
			cy += float64(i / pw)
			n++
		}
	}
	cx, cy = cx/n, cy/n
	radius := mediacore.MaskEDT(outside, pw, ph)
	line := thin(mask, pw, ph)
	root, best := -1, math.Inf(1)
	for i, s := range line {
		if s {
			if d := math.Hypot(float64(i%pw)-cx, float64(i/pw)-cy); d < best {
				root, best = i, d
			}
		}
	}
	if root < 0 {
		return nil, errors.New("the silhouette thins to nothing")
	}
	parent := lineTree(line, pw, ph, root)
	children := make([][]int, len(line))
	for i, p := range parent {
		if p >= 0 {
			children[p] = append(children[p], i)
		}
	}
	// Grow each pixel's subtree length bottom up, then prune short leaf branches until none is left.
	pruneSpurs(children, radius, pw, root)
	runs := splitRuns(children, root)
	if len(runs) == 0 {
		return nil, errors.New("the silhouette is too small to guess a skeleton from")
	}
	x0, y0, x1, y1 := pw, ph, 0, 0
	for i, s := range mask {
		if s {
			x0, y0, x1, y1 = min(x0, i%pw), min(y0, i/pw), max(x1, i%pw), max(y1, i/pw)
		}
	}
	maxLen := 0.2 * float64(max(x1-x0, y1-y0)+1)
	toCanvas := func(i int) [2]float64 {
		return [2]float64{float64(b.Min.X) + (float64(i%pw-1)+0.5)*float64(f), float64(b.Min.Y) + (float64(i/pw-1)+0.5)*float64(f)}
	}
	sk := &Skeleton{}
	endBone := map[int]string{} // the bone ending at each run's last pixel
	for ri, run := range runs {
		pts := make([][2]float64, len(run.pixels))
		var rs []float64
		for i, p := range run.pixels {
			pts[i] = toCanvas(p)
			rs = append(rs, radius[p])
		}
		slices.Sort(rs)
		tol := max(1.5, 0.3*rs[len(rs)/2]) * float64(f)
		keep := polylineDP(pts, tol)
		parentName := endBone[run.pixels[0]]
		if parentName == "" && len(sk.Bones) > 0 {
			parentName = "root"
		}
		for k := 0; k+1 < len(keep); k++ {
			a, c := pts[keep[k]], pts[keep[k+1]]
			l := math.Hypot(c[0]-a[0], c[1]-a[1])
			pieces := max(1, int(math.Ceil(l/(maxLen*float64(f))-1e-9)))
			for q := range pieces {
				t0, t1 := float64(q)/float64(pieces), float64(q+1)/float64(pieces)
				head := [2]float64{a[0] + t0*(c[0]-a[0]), a[1] + t0*(c[1]-a[1])}
				tail := [2]float64{a[0] + t1*(c[0]-a[0]), a[1] + t1*(c[1]-a[1])}
				if math.Hypot(tail[0]-head[0], tail[1]-head[1]) < 2*float64(f) {
					continue
				}
				name := fmt.Sprintf("bone%d", len(sk.Bones))
				if len(sk.Bones) == 0 {
					name, parentName = "root", ""
				}
				sk.Bones = append(sk.Bones, SkeletonBone{Name: name, Parent: parentName, Head: round2(head), Tail: round2(tail)})
				parentName = name
			}
		}
		if ri == 0 && len(sk.Bones) > 0 {
			// Every other run leaving the root point hangs off the root bone.
			endBone[run.pixels[0]] = "root"
		}
		endBone[run.pixels[len(run.pixels)-1]] = parentName
	}
	if len(sk.Bones) == 0 {
		return nil, errors.New("the silhouette is too small to guess a skeleton from")
	}
	return sk, nil
}

func round2(v [2]float64) [2]float64 {
	return [2]float64{math.Round(v[0]*100) / 100, math.Round(v[1]*100) / 100}
}

var ring8 = [8][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

// largestIsland keeps the largest 8-connected island of the mask, nil when it has none.
func largestIsland(mask []bool, w, h int) []bool {
	label := make([]int, len(mask))
	bestLabel, bestSize := 0, 0
	next := 0
	for s := range mask {
		if !mask[s] || label[s] != 0 {
			continue
		}
		next++
		size := 0
		stack := []int{s}
		label[s] = next
		for len(stack) > 0 {
			p := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			size++
			x, y := p%w, p/w
			for _, d := range ring8 {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || ny < 0 || nx >= w || ny >= h {
					continue
				}
				if q := ny*w + nx; mask[q] && label[q] == 0 {
					label[q] = next
					stack = append(stack, q)
				}
			}
		}
		if size > bestSize {
			bestLabel, bestSize = next, size
		}
	}
	if bestSize == 0 {
		return nil
	}
	out := make([]bool, len(mask))
	for i, l := range label {
		out[i] = l == bestLabel
	}
	return out
}

// fillHoles sets every empty pixel the border cannot reach through 4-connected empty pixels.
func fillHoles(mask []bool, w, h int) {
	seen := make([]bool, len(mask))
	var stack []int
	for x := range w {
		stack = append(stack, x, (h-1)*w+x)
	}
	for y := range h {
		stack = append(stack, y*w, y*w+w-1)
	}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[p] || mask[p] {
			continue
		}
		seen[p] = true
		x, y := p%w, p/w
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			if nx, ny := x+d[0], y+d[1]; nx >= 0 && ny >= 0 && nx < w && ny < h {
				stack = append(stack, ny*w+nx)
			}
		}
	}
	for i := range mask {
		if !seen[i] {
			mask[i] = true
		}
	}
}

// thin thins the mask to one-pixel lines by Zhang and Suen's parallel algorithm ("A fast parallel algorithm for thinning digital patterns", 1984). The mask must have an empty border.
func thin(mask []bool, w, h int) []bool {
	img := slices.Clone(mask)
	at := func(x, y int) int {
		if img[y*w+x] {
			return 1
		}
		return 0
	}
	for changed := true; changed; {
		changed = false
		for step := range 2 {
			var del []int
			for y := 1; y < h-1; y++ {
				for x := 1; x < w-1; x++ {
					if !img[y*w+x] {
						continue
					}
					var p [8]int
					for k, d := range ring8 {
						p[k] = at(x+d[0], y+d[1])
					}
					// p[0] is P2 (north), then clockwise to p[7], P9 (north-west).
					n, a := 0, 0
					for k := range 8 {
						n += p[k]
						if p[k] == 0 && p[(k+1)%8] == 1 {
							a++
						}
					}
					if n < 2 || n > 6 || a != 1 {
						continue
					}
					if step == 0 && (p[0]*p[2]*p[4] != 0 || p[2]*p[4]*p[6] != 0) {
						continue
					}
					if step == 1 && (p[0]*p[2]*p[6] != 0 || p[0]*p[4]*p[6] != 0) {
						continue
					}
					del = append(del, y*w+x)
				}
			}
			for _, i := range del {
				img[i] = false
			}
			changed = changed || len(del) > 0
		}
	}
	return img
}

type distItem struct {
	d float64
	i int
}

type distHeap []distItem

func (q distHeap) Len() int { return len(q) }
func (q distHeap) Less(a, b int) bool {
	if q[a].d != q[b].d {
		return q[a].d < q[b].d
	}
	return q[a].i < q[b].i
}
func (q distHeap) Swap(a, b int) { q[a], q[b] = q[b], q[a] }
func (q *distHeap) Push(x any)   { *q = append(*q, x.(distItem)) }
func (q *distHeap) Pop() any {
	old := *q
	x := old[len(old)-1]
	*q = old[:len(old)-1]
	return x
}

// lineTree returns each line pixel's parent in the shortest-path tree from root over 8-connected line pixels, -1 for the root and for pixels off the line or unreachable.
func lineTree(line []bool, w, h, root int) []int {
	parent := make([]int, len(line))
	dist := make([]float64, len(line))
	for i := range parent {
		parent[i] = -1
		dist[i] = math.Inf(1)
	}
	dist[root] = 0
	q := &distHeap{{0, root}}
	done := make([]bool, len(line))
	for q.Len() > 0 {
		it := heap.Pop(q).(distItem)
		if done[it.i] {
			continue
		}
		done[it.i] = true
		x, y := it.i%w, it.i/w
		for _, d := range ring8 {
			nx, ny := x+d[0], y+d[1]
			if nx < 0 || ny < 0 || nx >= w || ny >= h {
				continue
			}
			j := ny*w + nx
			if !line[j] || done[j] {
				continue
			}
			if nd := it.d + math.Hypot(float64(d[0]), float64(d[1])); nd < dist[j] {
				dist[j], parent[j] = nd, it.i
				heap.Push(q, distItem{nd, j})
			}
		}
	}
	return parent
}

// pruneSpurs drops leaf branches shorter than the silhouette's thickness (its distance to the outside) where they leave the tree, plus a pixel, or than its greatest thickness anywhere, shortest first, until every leaf branch is long enough: those are bumps of the outline, not limbs.
func pruneSpurs(children [][]int, radius []float64, w, root int) {
	step := func(a, b int) float64 { return math.Hypot(float64(a%w-b%w), float64(a/w-b/w)) }
	// thick is the silhouette's greatest thickness along the lines: a limb must reach at least that far.
	thick := 0.0
	var widest func(p int)
	widest = func(p int) {
		thick = max(thick, radius[p])
		for _, c := range children[p] {
			widest(c)
		}
	}
	widest(root)
	for {
		type spur struct {
			from, first int
			length      float64
		}
		var spurs []spur
		var walk func(p int)
		walk = func(p int) {
			for _, c := range children[p] {
				walk(c)
			}
			if len(children[p]) < 2 && p != root {
				return
			}
			for _, c := range children[p] {
				// Follow the chain from c while it does not branch; a chain ending in a leaf is a spur candidate.
				l, q := step(p, c), c
				for len(children[q]) == 1 {
					l += step(q, children[q][0])
					q = children[q][0]
				}
				if len(children[q]) == 0 && l < max(radius[p]+1, thick) {
					spurs = append(spurs, spur{p, c, l})
				}
			}
		}
		walk(root)
		if len(spurs) == 0 {
			return
		}
		slices.SortStableFunc(spurs, func(a, b spur) int {
			switch {
			case a.length < b.length:
				return -1
			case a.length > b.length:
				return 1
			}
			return 0
		})
		s := spurs[0]
		children[s.from] = slices.DeleteFunc(children[s.from], func(c int) bool { return c == s.first })
	}
}

// run is a stretch of the tree between branch points: its pixels from the end nearer the root.
type run struct{ pixels []int }

// splitRuns cuts the tree into runs between the root, branch points and leaves, the root's longest run (by pixels beyond it) first and the others breadth first, so a run's parent run always comes before it.
func splitRuns(children [][]int, root int) []run {
	size := map[int]int{}
	var count func(p int) int
	count = func(p int) int {
		n := 1
		for _, c := range children[p] {
			n += count(c)
		}
		size[p] = n
		return n
	}
	count(root)
	starts := slices.Clone(children[root])
	slices.SortStableFunc(starts, func(a, b int) int { return size[b] - size[a] })
	type job struct{ from, first int }
	var queue []job
	for _, c := range starts {
		queue = append(queue, job{root, c})
	}
	var out []run
	for len(queue) > 0 {
		j := queue[0]
		queue = queue[1:]
		r := run{pixels: []int{j.from, j.first}}
		q := j.first
		for len(children[q]) == 1 {
			q = children[q][0]
			r.pixels = append(r.pixels, q)
		}
		out = append(out, r)
		for _, c := range children[q] {
			queue = append(queue, job{q, c})
		}
	}
	return out
}

// polylineDP keeps the indices of a polyline's points that Douglas–Peucker keeps at tolerance tol, its ends included.
func polylineDP(pts [][2]float64, tol float64) []int {
	keep := []int{0, len(pts) - 1}
	var rec func(i, j int)
	rec = func(i, j int) {
		best, bk := -1.0, -1
		for k := i + 1; k < j; k++ {
			if d, _ := segDist(Vec(pts[k]), Vec(pts[i]), Vec(pts[j])); d > best {
				best, bk = d, k
			}
		}
		if bk >= 0 && best > tol {
			keep = append(keep, bk)
			rec(i, bk)
			rec(bk, j)
		}
	}
	rec(0, len(pts)-1)
	slices.Sort(keep)
	return keep
}
