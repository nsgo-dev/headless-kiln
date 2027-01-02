package autorig

import (
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
)

const (
	// bendReach is how far evenBends first carries a vertex's weights over the skin, and bendAgain how far in each of bendRounds rounds after it, as shares of the height.
	bendReach  = 0.024
	bendAgain  = 0.016
	bendRounds = 3
	// bendApart is how near another surface a vertex keeps its weights, as a share of the height.
	bendApart = 0.02
	// bendSteps is the most passes one evening takes, for a mesh so fine that they would be many.
	bendSteps = 240
)

// quadLegs begin the names of the bones of a quadruped's legs.
var quadLegs = [4]string{"FrontLeft", "FrontRight", "HindLeft", "HindRight"}

// skin is a mesh's surface with the vertices at one place, as on the two sides of a seam, taken as one: id is the place of each vertex, first a vertex of each place, next the places an edge away, twice where two triangles share the edge, and edge the mean length of an edge.
type skin struct {
	id, first []int32
	next      [][]int32
	edge      float64
}

func skinOf(m Mesh) skin {
	at := make(map[[3]float64]int32, len(m.Positions))
	s := skin{id: make([]int32, len(m.Positions))}
	for v, p := range m.Positions {
		i, ok := at[p]
		if !ok {
			i = int32(len(s.first))
			at[p], s.first = i, append(s.first, int32(v))
		}
		s.id[v] = i
	}
	s.next = make([][]int32, len(s.first))
	sum, edges := 0.0, 0
	for _, t := range m.Triangles {
		for k := range 3 {
			a, b := s.id[t[k]], s.id[t[(k+1)%3]]
			if a == b {
				continue
			}
			s.next[a], s.next[b] = append(s.next[a], b), append(s.next[b], a)
			sum += length(sub(m.Positions[t[k]], m.Positions[t[(k+1)%3]]))
			edges++
		}
	}
	if edges > 0 {
		s.edge = sum / float64(edges)
	}
	return s
}

// keepTrunk leaves the skin along the middle of a quadruped's trunk to its spine. The breast and the groin lie nearer the bones of both legs beside them than those of the back, so that each leg would take a half of them, and in a step, one leg forward and the other back, they would crumple between the two. What a leg's bones hold of the skin grows from none where the left half meets the right to all of it as far from there, over the skin, as the leg stands from the middle; the rest goes to the bones of the spine by how near they are. The inside of a leg below where the two part is far from the middle that way, and so stays the leg's.
func keepTrunk(m Mesh, s skin, bones []Bone, infl []Influence, height float64) {
	var spine []int
	legs := make([]int, len(bones))
	var apart [5]float64
	mid, hips := 0.0, 0.0
	for b, bn := range bones {
		switch bn.Name {
		case "Hips", "Spine", "Chest", "Neck":
			spine = append(spine, b)
		}
		for l, leg := range quadLegs {
			rest, ok := strings.CutPrefix(bn.Name, leg)
			if !ok {
				continue
			}
			legs[b] = l + 1
			if rest == "UpperLeg" {
				apart[l+1] = bn.Head[0]
				mid += bn.Head[0]
				hips++
			}
		}
	}
	if len(spine) == 0 || hips < 4 {
		return
	}
	mid /= hips
	far := 0.0
	for l := range apart[1:] {
		apart[l+1] = math.Abs(apart[l+1] - mid)
		far = math.Max(far, apart[l+1])
	}
	// off is how far each place is from the middle over the skin, infinite past the farthest leg.
	off := make([]float64, len(s.first))
	var h minHeap
	for i := range off {
		off[i] = math.Inf(1)
		x := m.Positions[s.first[i]][0] - mid
		for _, j := range s.next[i] {
			if float64(x*(m.Positions[s.first[j]][0]-mid)) <= 0 {
				off[i] = math.Abs(x)
				h.push(hitem{off[i], int32(i)})
				break
			}
		}
	}
	for len(h) > 0 {
		at := h.pop()
		if at.d > off[at.v] {
			continue
		}
		for _, j := range s.next[at.v] {
			if d := at.d + length(sub(m.Positions[s.first[at.v]], m.Positions[s.first[j]])); d < off[j] && d < far {
				off[j] = d
				h.push(hitem{d, j})
			}
		}
	}
	for v := range infl {
		d := off[s.id[v]]
		if d >= far {
			continue
		}
		w, moved := weights{}, 0.0
		for k, j := range infl[v].Joints {
			x := float64(infl[v].Weights[k])
			if x == 0 {
				continue
			}
			if l := legs[j]; l > 0 {
				keep := float64(x * smoothstep(0, math.Max(apart[l], 1e-9), d))
				moved += x - keep
				x = keep
			}
			w[j] += x
		}
		if moved == 0 {
			continue
		}
		near, sum := math.Inf(1), 0.0
		ds := make([]float64, len(spine))
		for k, b := range spine {
			ds[k] = segmentDist(m.Positions[v], bones[b].Head, bones[b].Tail)
			near = math.Min(near, ds[k])
		}
		for k := range ds {
			r := 1 / (1 + (ds[k]-near)/(quadFalloffShare*height))
			ds[k] = float64(r*r) * float64(r*r)
			sum += ds[k]
		}
		for k, b := range spine {
			w[uint16(b)] += float64(moved * (ds[k] / sum))
		}
		infl[v] = w.influence()
	}
}

// evenBends evens the weights of a quadruped's skin s with those around them, over the same distance whatever the mesh's fineness, so that a stifle, an elbow or a flank bends over a stretch of skin: where a step of the voxel grid remains between two bones, a thick joint shows it as a knob on its outside, and where the breast meets a foreleg stepping forward the skin folds over itself. Vertices at one place keep the same weights, and those close to another surface, as where a foot of its own surface joins its leg, keep theirs, since either side evened by itself would part from the other. A mesh whose edges are as long as that distance stays as it is.
//
// Between the forelegs the evening mixes the bones of both with those of the back, more than the four a vertex may keep. Dropping the rest at once would leave the skin ragged along every line where another bone becomes the fifth, so the least of them fade out (fewBones) between rounds of evening, and where the trunk holds a part of a vertex, what the lower leg holds is the upper leg's (joinTrunk), which also turns with the trunk's end of the leg and not about an elbow beside the breast.
func evenBends(m Mesh, s skin, bones []Bone, infl []Influence, height float64) {
	if s.edge == 0 {
		return
	}
	nb := len(bones)
	w := &evening{skin: s, bones: nb, held: nearOthers(m, s.first, s.next, bendApart*height), now: make([]float64, len(s.first)*nb), then: make([]float64, len(s.first)*nb)}
	// A pass moves half of each vertex's weights to its neighbours, an edge away, and so spreads them by the square root of a half of an edge.
	passes := func(reach float64) int {
		r := reach * height / s.edge
		return min(int(float64(2*r)*r), bendSteps)
	}
	if passes(bendReach) == 0 {
		return
	}
	for i, v := range s.first {
		for k, j := range infl[v].Joints {
			w.now[i*nb+int(j)] += float64(infl[v].Weights[k])
		}
	}
	w.joinTrunk(bones)
	w.spread(passes(bendReach))
	w.joinTrunk(bones)
	for range bendRounds {
		w.spread(passes(bendAgain))
		w.fewBones()
	}
	done := make([]Influence, len(s.first))
	for i := range s.first {
		in := weights{}
		for b, x := range w.of(i) {
			if x > minWeight {
				in[uint16(b)] = x
			}
		}
		done[i] = in.influence()
	}
	for v := range infl {
		infl[v] = done[s.id[v]]
	}
}

// evening is the weights of a skin's places while evenBends works on them, now those of every place one after the other, one for each of bones, and then room for the next; the places of held keep theirs.
type evening struct {
	skin
	bones     int
	held      []bool
	now, then []float64
}

func (w *evening) of(i int) []float64 { return w.now[i*w.bones : (i+1)*w.bones] }

// each calls f for every place, several at a time.
func (w *evening) each(f func(i int)) {
	workers := runtime.GOMAXPROCS(0)
	var wg sync.WaitGroup
	for n := range workers {
		wg.Go(func() {
			for i := n * len(w.first) / workers; i < (n+1)*len(w.first)/workers; i++ {
				f(i)
			}
		})
	}
	wg.Wait()
}

// spread gives each place half its own weights and half the mean of those around it, steps times.
func (w *evening) spread(steps int) {
	for range steps {
		w.each(func(i int) {
			to, from := w.then[i*w.bones:(i+1)*w.bones], w.of(i)
			if w.held[i] || len(w.next[i]) == 0 {
				copy(to, from)
				return
			}
			share := 0.5 / float64(len(w.next[i]))
			for b, x := range from {
				to[b] = float64(0.5 * x)
			}
			for _, u := range w.next[i] {
				for b, x := range w.of(int(u)) {
					to[b] += float64(share * x)
				}
			}
		})
		w.now, w.then = w.then, w.now
	}
}

// joinTrunk moves what a leg's bones from the elbow or the knee down hold of a place onto its upper bone, as far as the trunk holds a part of it: all of it from where the trunk holds as much.
func (w *evening) joinTrunk(bones []Bone) {
	var trunk []int
	var lower [4][]int
	upper := [4]int{-1, -1, -1, -1}
	for b, bn := range bones {
		if slices.Contains([]string{"Hips", "Spine", "Chest", "Neck", "FrontLeftShoulder", "FrontRightShoulder"}, bn.Name) {
			trunk = append(trunk, b)
			continue
		}
		for l, leg := range quadLegs {
			switch rest, _ := strings.CutPrefix(bn.Name, leg); rest {
			case "UpperLeg":
				upper[l] = b
			case "LowerLeg", "Foot", "Toe":
				lower[l] = append(lower[l], b)
			}
		}
	}
	w.each(func(i int) {
		at, body := w.of(i), 0.0
		for _, b := range trunk {
			body += at[b]
		}
		if body == 0 || w.held[i] {
			return
		}
		for l, up := range upper {
			low := 0.0
			for _, b := range lower[l] {
				low += at[b]
			}
			if low == 0 || up < 0 {
				continue
			}
			keep := 1 - smoothstep(0, 0.5, body/(body+low))
			for _, b := range lower[l] {
				x := float64(at[b] * keep)
				at[up] += at[b] - x
				at[b] = x
			}
		}
	})
}

// fewBones leaves each place at most four bones, taking the weight of the fifth heaviest from all and sharing the rest in proportion, so that one that leaves the four has faded out before.
func (w *evening) fewBones() {
	w.each(func(i int) {
		at := w.of(i)
		var top [5]float64
		for _, x := range at {
			for k := range top {
				if x > top[k] {
					x, top[k] = top[k], x
				}
			}
		}
		if w.held[i] || top[4] == 0 {
			return
		}
		sum := 0.0
		for _, x := range at {
			sum += max(x-top[4], 0)
		}
		if sum == 0 {
			return
		}
		for b, x := range at {
			at[b] = max(x-top[4], 0) / sum
		}
	})
}

// nearOthers marks the vertices first lists, joined as next says, that lie within reach of one they are not joined to, over any number of edges.
func nearOthers(m Mesh, first []int32, next [][]int32, reach float64) []bool {
	part := make([]int32, len(first))
	n := int32(0)
	var stack []int32
	for i := range first {
		if part[i] > 0 {
			continue
		}
		n++
		part[i], stack = n, append(stack[:0], int32(i))
		for len(stack) > 0 {
			u := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, v := range next[u] {
				if part[v] == 0 {
					part[v] = n
					stack = append(stack, v)
				}
			}
		}
	}
	near := make([]bool, len(first))
	if n == 1 {
		return near
	}
	cell := func(p [3]float64) [3]int {
		return [3]int{int(math.Floor(p[0] / reach)), int(math.Floor(p[1] / reach)), int(math.Floor(p[2] / reach))}
	}
	cells := map[[3]int][]int32{}
	for i, v := range first {
		c := cell(m.Positions[v])
		cells[c] = append(cells[c], int32(i))
	}
	for i, v := range first {
		p := m.Positions[v]
		c := cell(p)
	search:
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for dz := -1; dz <= 1; dz++ {
					for _, u := range cells[[3]int{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if part[u] != part[i] && length(sub(m.Positions[first[u]], p)) < reach {
							near[i] = true
							break search
						}
					}
				}
			}
		}
	}
	return near
}
