package autorig

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	// settleStretch is how many times the longest edge of a triangle its edges may get in settlePoses before settle moves the weights of their ends: under the twice at which a stretched triangle shows, so clips that reach a little farther than these poses stay under it.
	settleStretch = 1.5
	// settleSteps is the most steps settle takes.
	settleSteps = 160
	// settleBones is how many bones a vertex may weigh on within a step, more than the four it ends on.
	settleBones = 8
	// settleEven is how far each step evens the weights of the vertices it moves out with those around them.
	settleEven = 0.05
	// settleMix is how many edges from where two limbs meet settle blends them, as the insides of the thighs below the crotch, and settleGrow after how many steps one more where that is too few, as for long hair fused to a shoulder.
	settleMix, settleGrow = 2, 20
	// settleWide is how far that is at most, as a share of the height: the knees hold nothing of the other leg.
	settleWide = 0.06
	// settleApart is boneDist's distance between bones of two limbs, more than any along the skeleton.
	settleApart = 1000
)

// settle gives the vertices of m at one place, as on the two sides of a seam or where two parts meet, the same weights, so that nothing cracks open there, and then bends the body as far as clips do (settlePoses) and moves the weights about every edge that stretches more than settleStretch times, until none does. The voxel binding decides each vertex by itself, and where a sleeve lies against a coat, or a skirt against a hand, two vertices an edge apart can hang on bones that move half a metre apart. Vertices pinned to a bone keep their weights. Those below marks, nil for none, take nothing of an arm (see freeFlanks). The solids of a dressed figure d, nil for any other, slide over each other: each settles by itself among the bones it follows, and what lies on another is left for later.
func settle(m Mesh, bones []Bone, pinned []int, infl []Influence, below []bool, d *dressed) {
	reach := 0.0
	low, high := math.Inf(1), math.Inf(-1)
	for _, p := range m.Positions {
		low, high = math.Min(low, p[1]), math.Max(high, p[1])
		for _, x := range p {
			reach = math.Max(reach, math.Abs(x))
		}
	}
	weld, n := weldVertices(m, math.Max(reach, 1e-9)*1e-6)
	// of is each place's piece of a dressed figure.
	var of []int32
	if d != nil {
		weld, n, of = d.apart(weld)
	}
	pos := make([][3]float64, n)
	members := make([]int32, n)
	sum := make([]weights, n)
	fixed := make([]bool, n)
	for v, w := range weld {
		pos[w] = m.Positions[v]
		members[w]++
		if sum[w] == nil {
			sum[w] = weights{}
		}
		if pinned != nil && pinned[v] >= 0 {
			fixed[w] = true
			sum[w][uint16(pinned[v])]++
			continue
		}
		sum[w].addInfluence(infl[v], 1)
	}
	dist := boneDist(bones)
	cur := make([]spread, n)
	var js []uint16
	row := make([]float64, len(bones))
	for w := range cur {
		js = js[:0]
		for j, x := range sum[w] {
			js, row[j] = append(js, j), x
		}
		slices.Sort(js)
		cur[w].from(js, row)
		cur[w].merge(dist, 4, 0)
	}
	tris := make([][3]int32, 0, len(m.Triangles))
	for _, t := range m.Triangles {
		q := [3]int32{weld[t[0]], weld[t[1]], weld[t[2]]}
		if q[0] != q[1] && q[1] != q[2] && q[2] != q[0] && (d == nil || d.allow[of[q[0]]] != nil) {
			tris = append(tris, q)
		}
	}
	strayArms(pos, tris, cur, fixed, bones)
	var may func(w int32, j uint16) bool
	if d != nil {
		may = func(w int32, j uint16) bool {
			return of[w] >= 0 && d.allow[of[w]] != nil && d.may(bones, int(of[w]), int(j))
		}
	}
	if below != nil {
		arm, flank, worn := make([]bool, len(bones)), make([]bool, n), may
		for j, b := range bones {
			arm[j] = strings.HasSuffix(b.Name, "Shoulder") || strings.HasSuffix(b.Name, "UpperArm") || strings.HasSuffix(b.Name, "LowerArm") || strings.HasSuffix(b.Name, "Hand")
		}
		for v, w := range weld {
			flank[w] = flank[w] || below[v]
		}
		may = func(w int32, j uint16) bool {
			return !(flank[w] && arm[j]) && (worn == nil || worn(w, j))
		}
	}
	// The skull and the feet are rigid: what they hold all but alone, they keep.
	for w := range cur {
		if name := bones[cur[w].joint[0]].Name; cur[w].weight[0] > 0.9 && (name == "Head" || name == "LeftFoot" || name == "RightFoot") {
			fixed[w] = true
		}
	}
	// heaviest is the vertex that weighs most on each bone, or -1.
	heaviest, most := make([]int, len(bones)), make([]float64, len(bones))
	for j := range heaviest {
		heaviest[j] = -1
	}
	for w := range cur {
		for k, j := range cur[w].joint[:cur[w].n] {
			if x := cur[w].weight[k]; x > most[j] && !fixed[w] {
				heaviest[j], most[j] = w, x
			}
		}
	}
	if poses := settlePoses(bones); len(poses) > 0 {
		relax(pos, tris, cur, fixed, poses, bones, dist, high-low, may)
	}
	// holds is how many vertices hang on each bone.
	holds := make([]int, len(bones))
	for w := range cur {
		if members[w] > 1 || cur[w].moved {
			cur[w].merge(dist, 4, minWeight/2)
			for _, j := range cur[w].joint[:cur[w].n] {
				holds[j]++
			}
		}
	}
	for v, in := range infl {
		if w := weld[v]; members[w] == 1 && !cur[w].moved || pinned != nil && pinned[v] >= 0 {
			for k, x := range in.Weights {
				if x > 0 {
					holds[in.Joints[k]]++
				}
			}
		}
	}
	// A bone few vertices hung on, as a joint in a short lock of hair or a thin finger, keeps a little of the one that hung on it most.
	for j, w := range heaviest {
		if w >= 0 && holds[j] == 0 {
			cur[w].keep(uint16(j), minWeight, holds)
		}
	}
	for v, w := range weld {
		if (members[w] > 1 || cur[w].moved) && (pinned == nil || pinned[v] < 0) {
			infl[v] = cur[w].influence()
		}
	}
}

// strayShare is the least share of a forearm, a hand and its fingers that makes a vertex theirs for strayArms.
const strayShare = 0.05

// strayArms takes back what a forearm or a hand holds of a belt, a skirt or a pouch it hangs against: a patch of the surface that follows one, that joins no upper arm, and that something else holds the rest of. Its vertices take the weights of the nearest ones around the patch, and what an arm holds of a loose piece it only touches (see loosePieces). A glove or a bracelet, which a forearm holds the whole of, stays with it.
func strayArms(pos [][3]float64, tris [][3]int32, cur []spread, fixed []bool, bones []Bone) {
	const (
		upper = 1 + iota
		lower
	)
	// part says which part of which arm each bone is: twice the side plus upper or lower, 0 for all others.
	part := make([]int, len(bones))
	for j, b := range bones {
		for s, side := range []string{"Left", "Right"} {
			switch {
			case b.Name == side+"UpperArm":
				part[j] = 2*s + upper
			case b.Name == side+"LowerArm" || b.Name == side+"Hand":
				part[j] = 2*s + lower
			case b.Parent >= 0 && part[b.Parent] == 2*s+lower:
				part[j] = 2*s + lower
			}
		}
	}
	n := len(cur)
	adj := make([][]int32, n)
	for _, t := range tris {
		for e := range 3 {
			a, b := t[e], t[(e+1)%3]
			adj[a], adj[b] = append(adj[a], b), append(adj[b], a)
		}
	}
	share := func(v int32, p int) float64 {
		x := 0.0
		for k, j := range cur[v].joint[:cur[v].n] {
			if part[j] == p {
				x += cur[v].weight[k]
			}
		}
		return x
	}
	loosePieces(pos, adj, cur, fixed, bones, part)
	for s := range 2 {
		seen, stray := make([]bool, n), make([]bool, n)
		any := false
		for v := range int32(n) {
			if seen[v] || share(v, 2*s+lower) <= strayShare {
				continue
			}
			seen[v] = true
			patch, arm, rim := []int32{v}, false, false
			for i := 0; i < len(patch); i++ {
				a := patch[i]
				arm = arm || fixed[a] || share(a, 2*s+upper) >= 0.5
				for _, b := range adj[a] {
					if seen[b] {
						continue
					}
					if share(b, 2*s+lower) <= strayShare {
						rim = true
						arm = arm || share(b, 2*s+upper) >= 0.5
						continue
					}
					seen[b] = true
					patch = append(patch, b)
				}
			}
			if rim && !arm {
				any = true
				for _, a := range patch {
					stray[a] = true
				}
			}
		}
		if !any {
			continue
		}
		var ring []int32
		for v := range int32(n) {
			if !stray[v] && slices.ContainsFunc(adj[v], func(b int32) bool { return stray[b] }) {
				ring = append(ring, v)
			}
		}
		for i := 0; i < len(ring); i++ {
			for _, b := range adj[ring[i]] {
				if stray[b] {
					stray[b] = false
					cur[b] = cur[ring[i]]
					cur[b].moved = true
					ring = append(ring, b)
				}
			}
		}
	}
}

// loosePieces takes back what an arm holds of a piece of the mesh that is not its own: one it holds less than half of, and that only below the middle of the upper arm, as the ends of a belt or a pouch beside the elbow. A sleeve or a shirt reaches the shoulder, and a glove or a plate on the forearm is the arm's whole. part says which arm each bone is of, as in strayArms.
func loosePieces(pos [][3]float64, adj [][]int32, cur []spread, fixed []bool, bones []Bone, part []int) {
	sideOf := func(j uint16) int { return (part[j]+1)/2 - 1 }
	var shoulder, elbow [2][3]float64
	for j, b := range bones {
		if b.Parent >= 0 && part[j] > 0 && part[b.Parent] == part[j]-1 {
			shoulder[sideOf(uint16(j))], elbow[sideOf(uint16(j))] = bones[b.Parent].Head, b.Head
		}
	}
	seen := make([]bool, len(cur))
	for v := range int32(len(cur)) {
		if seen[v] {
			continue
		}
		seen[v] = true
		piece := []int32{v}
		for i := 0; i < len(piece); i++ {
			for _, b := range adj[piece[i]] {
				if !seen[b] {
					seen[b] = true
					piece = append(piece, b)
				}
			}
		}
		for s := range 2 {
			total, own := 0.0, false
			for _, a := range piece {
				x := 0.0
				for k, j := range cur[a].joint[:cur[a].n] {
					if part[j] > 0 && sideOf(j) == s {
						x += cur[a].weight[k]
					}
				}
				total += x
				if x > strayShare {
					along := sub(elbow[s], shoulder[s])
					own = own || fixed[a] || dot(sub(pos[a], shoulder[s]), along) < 0.5*dot(along, along)
				}
			}
			if own || total == 0 || total >= 0.5*float64(len(piece)) {
				continue
			}
			// What is left of a vertex's weights without the arm's is its own; one with next to none left takes those of the nearest around it.
			var ring []int32
			bare := map[int32]bool{}
			for _, a := range piece {
				w := &cur[a]
				n, left := 0, 0.0
				for k, j := range w.joint[:w.n] {
					if part[j] == 0 || sideOf(j) != s {
						w.joint[n], w.weight[n] = j, w.weight[k]
						left += w.weight[k]
						n++
					}
				}
				if n == w.n {
					ring = append(ring, a)
					continue
				}
				w.n, w.moved = n, true
				if left < 0.1 {
					bare[a] = true
					continue
				}
				for k := range w.weight[:n] {
					w.weight[k] /= left
				}
				ring = append(ring, a)
			}
			for i := 0; i < len(ring); i++ {
				for _, b := range adj[ring[i]] {
					if bare[b] {
						delete(bare, b)
						cur[b] = cur[ring[i]]
						cur[b].moved = true
						ring = append(ring, b)
					}
				}
			}
		}
	}
}

// spread is a vertex's weights while settle works on them, heaviest first.
type spread struct {
	joint  [settleBones]uint16
	weight [settleBones]float64
	n      int
	moved  bool
}

// from sets s to w, normalised, w's joints given in js in ascending order.
func (s *spread) from(js []uint16, w []float64) {
	s.n = 0
	sum := 0.0
	for _, j := range js {
		if x := w[j]; x > 0 {
			s.insert(j, x)
		}
	}
	for k := range s.n {
		sum += s.weight[k]
	}
	for k := range s.n {
		s.weight[k] /= sum
	}
}

// insert adds weight x on joint j, which s must not hold, dropping the lightest past settleBones.
func (s *spread) insert(j uint16, x float64) {
	at := s.n
	for at > 0 && x > s.weight[at-1] {
		at--
	}
	if at >= settleBones {
		return
	}
	s.n = min(s.n+1, settleBones)
	copy(s.joint[at+1:s.n], s.joint[at:s.n-1])
	copy(s.weight[at+1:s.n], s.weight[at:s.n-1])
	s.joint[at], s.weight[at] = j, x
}

// merge brings s down to most bones, and to none under least but its heaviest, by giving the lightest bone's weight to the bone of s nearest to it on the skeleton, by dist: a vertex by the armpit that holds a little of the thigh then holds that much more of the hips, where dropping it would weigh the arm more.
func (s *spread) merge(dist [][]int, most int, least float64) {
	for s.n > most || s.n > 1 && s.weight[s.n-1] < least {
		s.n--
		j, x := s.joint[s.n], s.weight[s.n]
		to := 0
		for k := 1; k < s.n; k++ {
			if dist[j][s.joint[k]] < dist[j][s.joint[to]] {
				to = k
			}
		}
		i, x := s.joint[to], s.weight[to]+x
		copy(s.joint[to:s.n-1], s.joint[to+1:s.n])
		copy(s.weight[to:s.n-1], s.weight[to+1:s.n])
		s.n--
		s.insert(i, x)
	}
}

// keep gives joint j, which s does not hold, weight x, in place of the lightest of four that others hold too, by holds.
func (s *spread) keep(j uint16, x float64, holds []int) {
	if s.n >= 4 {
		k := s.n - 1
		for k >= 0 && holds[s.joint[k]] < 2 {
			k--
		}
		if k < 0 {
			return
		}
		holds[s.joint[k]]--
		copy(s.joint[k:s.n-1], s.joint[k+1:s.n])
		copy(s.weight[k:s.n-1], s.weight[k+1:s.n])
		s.n--
	}
	sum := 0.0
	for k := range s.n {
		sum += s.weight[k]
	}
	for k := range s.n {
		s.weight[k] *= (1 - x) / sum
	}
	s.insert(j, x)
	s.moved = true
	holds[j]++
}

func (s *spread) influence() Influence {
	var in Influence
	rest := float32(1)
	for k := range s.n {
		in.Joints[k] = s.joint[k]
		if k > 0 {
			in.Weights[k] = float32(s.weight[k])
			rest -= in.Weights[k]
		}
	}
	in.Weights[0] = rest
	return in
}

// posed is where p stands in pose under s.
func (s *spread) posed(p [3]float64, pose []turn) [3]float64 {
	var out [3]float64
	for k := range s.n {
		out = add(out, scale(pose[s.joint[k]].apply(p), s.weight[k]))
	}
	return out
}

// boneDist is, for merge, how far each bone is from each other: two for every step up the skeleton and as many and one more down it, then the chains of one skirt or of the hair by how far down them the joints are, then all others.
func boneDist(bones []Bone) [][]int {
	chain, level := make([]string, len(bones)), make([]int, len(bones))
	for i, b := range bones {
		for _, kind := range []string{"Skirt", "Hair"} {
			if strings.HasPrefix(b.Name, kind) {
				chain[i], level[i] = kind, -1
				if n, err := strconv.Atoi(b.Name[strings.LastIndexByte(b.Name, '_')+1:]); err == nil {
					level[i] = n
				}
			}
		}
	}
	out := make([][]int, len(bones))
	for i := range bones {
		out[i] = make([]int, len(bones))
		for j := range bones {
			out[i][j] = settleApart
			if chain[i] != "" && chain[i] == chain[j] {
				d := level[i] - level[j]
				out[i][j] = settleApart/2 + max(d, -d)
			}
		}
	}
	for i := range bones {
		steps := 0
		for a := i; a >= 0; a = bones[a].Parent {
			out[i][a] = 2 * steps
			if steps > 0 {
				out[a][i] = 2*steps + 1
			}
			steps++
		}
	}
	return out
}

// span is an edge between two vertices and the longest it may get in a pose.
type span struct {
	a, b int32
	most float64
}

// relax moves the weights cur of the vertices at pos until no edge of tris gets, in any of poses, longer than settleStretch times the longest edge of a triangle it is on. Every step takes, for each edge too long in a pose, the least change of its two ends' weights that would bring them near enough, among the bones the two hang on, gives each vertex the mean of what its edges ask, and evens the weights out a little with the vertices around. All vertices move at once, from the step before, so the result does not depend on their order. may, when it is not nil, says which bones a vertex may take weight on at all.
func relax(pos [][3]float64, tris [][3]int32, cur []spread, fixed []bool, poses [][]turn, bones []Bone, dist [][]int, height float64, may func(v int32, j uint16) bool) {
	spans := make([]span, 0, 3*len(tris))
	for _, t := range tris {
		most := settleStretch * longestEdge(pos[t[0]], pos[t[1]], pos[t[2]])
		for e := range 3 {
			a, b := t[e], t[(e+1)%3]
			spans = append(spans, span{min(a, b), max(a, b), most})
		}
	}
	slices.SortFunc(spans, func(p, q span) int {
		return cmp.Or(cmp.Compare(p.a, q.a), cmp.Compare(p.b, q.b), cmp.Compare(p.most, q.most))
	})
	spans = slices.CompactFunc(spans, func(p, q span) bool { return p.a == q.a && p.b == q.b })
	where := make([][][3]float64, len(poses))
	for q, pose := range poses {
		where[q] = make([][3]float64, len(pos))
		for v := range pos {
			where[q][v] = cur[v].posed(pos[v], pose)
		}
	}
	// The spans at each vertex, as offsets into one list.
	start := make([]int32, len(pos)+1)
	for _, e := range spans {
		start[e.a+1]++
		start[e.b+1]++
	}
	for v := range pos {
		start[v+1] += start[v]
	}
	at, fill := make([]int32, start[len(pos)]), slices.Clone(start[:len(pos)])
	check := make([]int32, len(spans))
	for i, e := range spans {
		at[fill[e.a]], at[fill[e.b]] = int32(i), int32(i)
		fill[e.a]++
		fill[e.b]++
		check[i] = int32(i)
	}
	// own is the bone that held most of each vertex to begin with, which says what others it may take weight on besides those it had: those of the same limb, of the trunk the limb hangs from and of the same skirt, not those of the other leg, and past the elbow and the knee only the bones beside it, nor do others take theirs. torn holds, for the vertices settleMix edges or less from a triangle between two bones that far apart, which take weight from both, a vertex of that triangle, and for the others -1; every settleGrow steps those an edge farther that still stretch join them, up to settleWide away.
	before := slices.Clone(cur)
	own, torn := make([]uint16, len(pos)), make([]int32, len(pos))
	for v := range own {
		own[v], torn[v] = cur[v].joint[0], -1
	}
	outer := make([]bool, len(bones))
	for j, b := range bones {
		outer[j] = strings.Contains(b.Name, "Lower") || strings.Contains(b.Name, "Hand") || strings.Contains(b.Name, "Foot") || strings.Contains(b.Name, "Toe")
	}
	// A tail roots between the thighs, whose skin is the tail's too.
	tailed := func(a, b uint16) bool {
		return bones[a].Parent == bones[b].Parent && strings.HasPrefix(bones[a].Name, "Tail") != strings.HasPrefix(bones[b].Name, "Tail")
	}
	near := func(a, b uint16) bool {
		d := dist[a][b]
		return d <= 3 || tailed(a, b) || d < settleApart && !outer[a] && !outer[b]
	}
	apart := func(a, b int32) bool { return !near(own[a], own[b]) }
	for _, t := range tris {
		if apart(t[0], t[1]) || apart(t[1], t[2]) || apart(t[2], t[0]) {
			torn[t[0]], torn[t[1]], torn[t[2]] = t[0], t[1], t[2]
		}
	}
	was := make([]int32, len(pos))
	widen := func(may func(v int32) bool) {
		copy(was, torn)
		for _, e := range spans {
			for _, d := range [2][2]int32{{e.a, e.b}, {e.b, e.a}} {
				if from, v := was[d[0]], d[1]; from >= 0 && torn[v] < 0 && may(v) && length(sub(pos[v], pos[from])) <= settleWide*height {
					torn[v] = from
				}
			}
		}
	}
	for range settleMix {
		widen(func(int32) bool { return true })
	}
	takes := func(v int32, j uint16) bool {
		return !fixed[v] && (may == nil || may(v, j)) && (torn[v] >= 0 || near(own[v], j) || slices.Contains(before[v].joint[:before[v].n], j))
	}

	long := make([]bool, len(spans))
	// row is each vertex's row of asks, the changes its spans ask of its weights, or -1, and count how many ask.
	row, count := make([]int32, len(pos)), make([]int32, len(pos))
	for v := range row {
		row[v] = -1
	}
	var asks []float64
	var verts []int32
	nb := len(bones)
	total := make([]float64, nb)
	seenVert, seenSpan := make([]int32, len(pos)), make([]int32, len(spans))
	var used []uint16
	var next []spread
	for step := int32(1); step <= settleSteps; step++ {
		for _, i := range check {
			e := spans[i]
			long[i] = false
			for q := range poses {
				if d := sub(where[q][e.a], where[q][e.b]); dot(d, d) > e.most*e.most {
					long[i] = true
					break
				}
			}
		}
		verts, asks = verts[:0], asks[:0]
		for i, on := range long {
			if !on {
				continue
			}
			e := spans[i]
			ends := [2]int32{e.a, e.b}
			for _, v := range ends {
				if row[v] < 0 {
					row[v] = int32(len(verts))
					verts = append(verts, v)
					asks = append(asks, make([]float64, nb)...)
				}
			}
			used = used[:0]
			for _, v := range ends {
				for _, j := range cur[v].joint[:cur[v].n] {
					if !slices.Contains(used, j) {
						used = append(used, j)
					}
				}
			}
			slices.Sort(used)
			for q, pose := range poses {
				d := sub(where[q][e.a], where[q][e.b])
				l := length(d)
				if l <= e.most {
					continue
				}
				// pull is how much each bone's weight at each end lengthens the span, over the mean of the bones that end may hang on, since its weights keep their sum.
				var pull [2][2 * settleBones]float64
				square := 1e-9 * height * height
				for s, v := range ends {
					mean, n := 0.0, 0
					for k, j := range used {
						if takes(v, j) {
							pull[s][k] = dot(d, pose[j].apply(pos[v])) / l
							mean += pull[s][k]
							n++
						}
					}
					for k, j := range used {
						if takes(v, j) {
							pull[s][k] -= mean / float64(n)
							square += float64(pull[s][k] * pull[s][k])
						}
					}
				}
				by := (l - e.most) / square
				for s, v := range ends {
					ask := asks[int(row[v])*nb:][:nb]
					for k, j := range used {
						ask[j] += float64([2]float64{-by, by}[s] * pull[s][k])
					}
					count[v]++
				}
			}
		}
		if len(verts) == 0 {
			return
		}
		next = next[:0]
		for r, v := range verts {
			ask := asks[r*nb:][:nb]
			for k, j := range cur[v].joint[:cur[v].n] {
				total[j] = cur[v].weight[k]
			}
			used = used[:0]
			for j := range ask {
				if total[j] = math.Max(0, total[j]+ask[j]/float64(count[v])); total[j] > 0 {
					used = append(used, uint16(j))
				}
			}
			s := spread{moved: true}
			s.from(used, total)
			next = append(next, s)
			clear(total)
		}
		for r, v := range verts {
			if !fixed[v] {
				cur[v] = next[r]
			}
			row[v], count[v], seenVert[v] = -1, 0, step
		}
		if step%settleGrow == 0 {
			widen(func(v int32) bool { return seenVert[v] == step })
		}
		// The vertices around those that moved even out with them.
		moved := len(verts)
		for _, v := range verts[:moved] {
			for _, i := range at[start[v]:start[v+1]] {
				if u := spans[i].a + spans[i].b - v; seenVert[u] != step {
					seenVert[u] = step
					verts = append(verts, u)
				}
			}
		}
		next = next[:0]
		for _, v := range verts {
			used = used[:0]
			gather := func(u int32, share float64) {
				for k, j := range cur[u].joint[:cur[u].n] {
					if u != v && !takes(v, j) {
						continue
					}
					if total[j] == 0 {
						used = append(used, j)
					}
					total[j] += float64(share * cur[u].weight[k])
				}
			}
			around := at[start[v]:start[v+1]]
			gather(v, 1-settleEven)
			for _, i := range around {
				gather(spans[i].a+spans[i].b-v, settleEven/float64(len(around)))
			}
			slices.Sort(used)
			s := spread{moved: true}
			s.from(used, total)
			for _, j := range used {
				total[j] = 0
			}
			s.merge(dist, 4, 0)
			next = append(next, s)
		}
		check = check[:0]
		for r, v := range verts {
			if fixed[v] {
				continue
			}
			cur[v] = next[r]
			for q, pose := range poses {
				where[q][v] = cur[v].posed(pos[v], pose)
			}
			for _, i := range at[start[v]:start[v+1]] {
				if seenSpan[i] != step {
					seenSpan[i] = step
					check = append(check, i)
				}
			}
		}
	}
}

func longestEdge(a, b, c [3]float64) float64 {
	ab, bc, ca := sub(a, b), sub(b, c), sub(c, a)
	return math.Sqrt(math.Max(dot(ab, ab), math.Max(dot(bc, bc), dot(ca, ca))))
}

// turn is a rotation, row by row, followed by a move.
type turn struct {
	r [3][3]float64
	t [3]float64
}

func (a turn) apply(p [3]float64) [3]float64 {
	return [3]float64{dot(a.r[0], p) + a.t[0], dot(a.r[1], p) + a.t[1], dot(a.r[2], p) + a.t[2]}
}

// then is a followed by b.
func (a turn) then(b turn) turn {
	var out turn
	for i := range 3 {
		for j := range 3 {
			out.r[i][j] = dot(b.r[i], [3]float64{a.r[0][j], a.r[1][j], a.r[2][j]})
		}
	}
	out.t = b.apply(a.t)
	return out
}

// about turns by deg degrees about the axis d, of length 1, through at.
func about(at, d [3]float64, deg float64) turn {
	s, c := math.Sincos(deg * math.Pi / 180)
	k := 1 - c
	x, y, z := d[0], d[1], d[2]
	r := turn{r: [3][3]float64{
		{float64(k*x*x) + c, float64(k*x*y) - float64(s*z), float64(k*x*z) + float64(s*y)},
		{float64(k*x*y) + float64(s*z), float64(k*y*y) + c, float64(k*y*z) - float64(s*x)},
		{float64(k*x*z) - float64(s*y), float64(k*y*z) + float64(s*x), float64(k*z*z) + c},
	}}
	r.t = sub(at, r.apply(at))
	return r
}

// settlePoses poses bones as far as walks, runs, waves and looks round turn them, each pose every bone's turn from rest; none for bones of a template it knows no poses of. A turn is about the canonical axes at the bone's head: forward is +Z, the left +X.
func settlePoses(bones []Bone) [][]turn {
	index := map[string]int{}
	for i, b := range bones {
		index[b.Name] = i
	}
	if _, ok := index["LeftUpperArm"]; ok {
		return humanoidPoses(bones, index)
	}
	if _, ok := index["HindLeftUpperLeg"]; ok {
		return quadrupedPoses(bones, index)
	}
	return nil
}

// poseBones is every bone's turn from rest when each named bone turns by local about its own place and carries the bones below it.
func poseBones(bones []Bone, local map[string]turn) []turn {
	out := make([]turn, len(bones))
	for i, b := range bones {
		t, ok := local[b.Name]
		if !ok {
			t = about(b.Head, [3]float64{1, 0, 0}, 0)
		}
		if b.Parent >= 0 {
			t = t.then(out[b.Parent])
		}
		out[i] = t
	}
	return out
}

// limbTurn is how far a bone turns from rest about each canonical axis, as the direction of the turn's axis times its degrees, on the left side; the right side's is its mirror image.
type limbTurn [3]float64

func (t limbTurn) about(at [3]float64, side int) turn {
	if side == 1 {
		t[1], t[2] = -t[1], -t[2]
	}
	l := length(t)
	if l == 0 {
		return about(at, [3]float64{1, 0, 0}, 0)
	}
	return about(at, scale(t, 1/l), l)
}

// The turns of a leg's thigh, knee and foot and of an arm's clavicle, upper arm and elbow at the ends of their swing in kiln clip's walk, run and wave.
type legTurn struct{ thigh, knee, foot float64 }

type armTurn struct{ clavicle, upper, elbow limbTurn }

var (
	kneeUp     = legTurn{-70, 97, -29}
	pushOff    = legTurn{-7, 77, -45}
	heelUp     = legTurn{-20, 97, -65}
	footDown   = legTurn{-36, 72, -33}
	swingFar   = legTurn{-50, 118, -66}
	reachBack  = legTurn{25, 20, -35}
	reachAhead = legTurn{-45, 30, 5}

	waving     = armTurn{limbTurn{-27, -18, 6}, limbTurn{-93, -26, 39}, limbTurn{-58, 0, 0}}
	swungBack  = armTurn{limbTurn{}, limbTurn{32, 0, 0}, limbTurn{-82, 0, 0}}
	swungAhead = armTurn{limbTurn{}, limbTurn{-32, 0, 0}, limbTurn{-90, 0, 0}}
	raised     = armTurn{limbTurn{0, 0, 15}, limbTurn{0, 0, 60}, limbTurn{0, -30, 0}}
)

func humanoidPoses(bones []Bone, index map[string]int) [][]turn {
	x, y := [3]float64{1, 0, 0}, [3]float64{0, 1, 0}
	at := func(name string) [3]float64 { return bones[index[name]].Head }
	// The legs and arms are given left first; the back twists, the head and back nod and the head looks round, in degrees, and a skirt's chains lift by lift times skirtLift, as the knees push a long robe's farther.
	body := func(legs [2]legTurn, arms [2]armTurn, twist, nod, look, lift float64) []turn {
		local := map[string]turn{}
		for s, side := range []string{"Left", "Right"} {
			for name, t := range map[string]limbTurn{
				"Shoulder": arms[s].clavicle, "UpperArm": arms[s].upper, "LowerArm": arms[s].elbow,
				"UpperLeg": {legs[s].thigh}, "LowerLeg": {legs[s].knee}, "Foot": {legs[s].foot},
			} {
				local[side+name] = t.about(at(side+name), s)
			}
		}
		for _, n := range []string{"Spine", "Chest"} {
			local[n] = about(at(n), x, nod/4).then(about(at(n), y, twist/2))
		}
		local["Neck"] = about(at("Neck"), x, 0.4*nod).then(about(at("Neck"), y, 0.4*look))
		local["Head"] = about(at("Head"), x, 0.6*nod).then(about(at("Head"), y, 0.6*look))
		for _, b := range bones {
			if strings.HasPrefix(b.Name, "Skirt") && strings.HasSuffix(b.Name, "_root") {
				local[b.Name] = about(b.Head, x, -lift*skirtLift(sub(b.Head, at("Hips")), [2]float64{-legs[0].thigh, -legs[1].thigh}))
			}
		}
		return poseBones(bones, local)
	}
	return [][]turn{
		body([2]legTurn{kneeUp, pushOff}, [2]armTurn{swungBack, waving}, 14, 10, 40, 2.5),
		body([2]legTurn{pushOff, kneeUp}, [2]armTurn{waving, swungBack}, -14, -10, -40, 2.5),
		body([2]legTurn{swingFar, footDown}, [2]armTurn{swungAhead, raised}, -14, 20, 0, 1.6),
		body([2]legTurn{footDown, swingFar}, [2]armTurn{raised, swungAhead}, 14, -20, 0, 1.6),
		body([2]legTurn{reachBack, reachAhead}, [2]armTurn{swungAhead, swungBack}, 14, 0, 0, 1),
		body([2]legTurn{reachAhead, heelUp}, [2]armTurn{swungBack, swungAhead}, -14, 0, 0, 1),
		body([2]legTurn{}, [2]armTurn{waving, waving}, 0, 0, 0, 1),
	}
}

// skirtLift is how far a skirt chain rooted at from the hips turns after the thighs, as kiln clip turns its helper: half the swing of the thighs, more of the nearer one's, on the side they swing toward.
func skirtLift(from [3]float64, thigh [2]float64) float64 {
	a := math.Atan2(from[0], from[2])
	lift := 0.0
	for s, t := range thigh {
		front := math.Cos(a)
		if t < 0 {
			front = -front
		}
		lift += float64(0.5 * (1 + float64(0.5*sign(s)*math.Sin(a))) / 2 * (1 + front) / 2 * t)
	}
	return lift
}

// The turns of an animal's front leg, from the shoulder blade down, and of its hind leg at the ends of their swing in kiln clip quadruped's gaits, in degrees about the left-right axis, and of a wing's three bones in a creature's flap.
var (
	pawFolds   = [4]float64{9, 31, -99, 106}
	pawReaches = [4]float64{-15, -34, 10, 65}
	pawPushes  = [4]float64{15, 46, -74, 56}
	pawPulls   = [4]float64{2, 0, -27, 37}
	// The same where the elbow stands ahead of the line from the shoulder to the paw, which the gaits then bend like a knee.
	kneeFolds   = [4]float64{-4, -60, 90, 10}
	kneeReaches = [4]float64{-15, -30, 0, 67}
	kneePushes  = [4]float64{15, -12, 88, -65}
	kneePulls   = [4]float64{4, -35, 62, -38}
	hindFolds   = [3]float64{-75, 59, 60}
	hindPushes  = [3]float64{36, 3, -4}
	hindLands   = [3]float64{-60, 5, 75}
	hindRolls   = [3]float64{14, 25, -25}
	// hindOut is how far a hind leg swung forward turns out besides.
	hindOut = 15.0

	wingUp     = [3]limbTurn{{0, 0, 50}, {}, {}}
	wingDown   = [3]limbTurn{{0, 0, -36}, {0, 5, 0}, {0, 8, 0}}
	wingFolded = [3]limbTurn{{0, 0, 5}, {0, 33, 0}, {-5, 42, 0}}
)

func quadrupedPoses(bones []Bone, index map[string]int) [][]turn {
	x, y := [3]float64{1, 0, 0}, [3]float64{0, 1, 0}
	folds, reaches, pushes, pulls := pawFolds, pawReaches, pawPushes, pawPulls
	if elbow, ok := index["FrontLeftLowerLeg"]; ok {
		shoulder, e, paw := bones[index["FrontLeftUpperLeg"]].Head, bones[elbow].Head, bones[index["FrontLeftFoot"]].Head
		if t := (shoulder[1] - e[1]) / math.Max(shoulder[1]-paw[1], 1e-9); e[2] > shoulder[2]+float64(t*(paw[2]-shoulder[2])) {
			folds, reaches, pushes, pulls = kneeFolds, kneeReaches, kneePushes, kneePulls
		}
	}
	// The legs are given left first; look and nod are how far the neck and the head turn together and wag how far the tail swings.
	body := func(front [2][4]float64, hind [2][3]float64, wing [3]limbTurn, look, nod, wag float64) []turn {
		local := map[string]turn{}
		at := func(name string, axis [3]float64, deg float64) {
			if i, ok := index[name]; ok {
				t := about(bones[i].Head, axis, deg)
				if was, ok := local[name]; ok {
					t = was.then(t)
				}
				local[name] = t
			}
		}
		for s, side := range []string{"Left", "Right"} {
			for k, n := range [4]string{"Shoulder", "UpperLeg", "LowerLeg", "Foot"} {
				at("Front"+side+n, x, front[s][k])
			}
			for k, n := range [3]string{"UpperLeg", "LowerLeg", "Foot"} {
				at("Hind"+side+n, x, hind[s][k])
			}
			if hind[s][0] < 0 {
				at("Hind"+side+"UpperLeg", [3]float64{0, 0, 1}, []float64{hindOut, -hindOut}[s])
			}
			for k, n := range [3]string{"Upper", "Lower", "Hand"} {
				if i, ok := index[side+"Wing"+n]; ok {
					local[bones[i].Name] = wing[k].about(bones[i].Head, s)
				}
			}
		}
		at("Neck", x, nod)
		at("Neck", y, 0.6*look)
		at("Head", y, 0.4*look)
		for _, n := range []string{"Tail1", "Tail2", "Tail3"} {
			at(n, y, wag)
		}
		return poseBones(bones, local)
	}
	return [][]turn{
		body([2][4]float64{folds, reaches}, [2][3]float64{hindFolds, hindPushes}, wingUp, 30, 15, 15),
		body([2][4]float64{reaches, folds}, [2][3]float64{hindPushes, hindFolds}, wingDown, -30, -15, -15),
		body([2][4]float64{pushes, pulls}, [2][3]float64{hindLands, hindRolls}, wingFolded, 0, 10, -10),
		body([2][4]float64{pulls, pushes}, [2][3]float64{hindRolls, hindLands}, wingUp, 0, -10, 10),
	}
}
