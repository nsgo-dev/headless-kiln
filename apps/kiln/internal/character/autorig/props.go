package autorig

import (
	"maps"
	"math"
	"slices"
	"strings"
)

// handReach is how far a hand reaches from its wrist, as a share of the body's height; armReach is the farthest an arm runs from the shoulder to the finger tips along its medial path, a human's being about 0.45. What a hand holds lies past them.
const (
	handReach = 0.1
	armReach  = 0.5
)

// Prop is a rigid part a hand holds, such as a weapon or a staff, that Fit separated from the body and bound wholly to the hand's bone.
type Prop struct {
	// Bone indexes Result.Bones: the hand that holds the prop.
	Bone int
	// Vertices counts the mesh vertices bound to it; Min and Max bound them, in metres.
	Vertices int
	Min, Max [3]float64
}

// props finds what each hand holds in m, a rigid part such as a weapon or a staff, and returns each vertex's holding side plus one (0 for none, nil when no hand holds anything) and the voxels of what is held, which the fit takes away from the body. Around the wrist of each arm the fit does not doubt, it cuts away the surface's triangles within handReach and holds a piece left that the cut parted from the body, which the surface joins to the body only at the hand, when it runs on more than half the reach past it and somewhere stands more than half the reach off the body: finger tips end within that, and a garment the hand touches, of which the cut takes a flap with the hand, lies on the body. A separate part the hand closes round is held too when it runs on past the hand and meets the body nowhere else. The body is not one surface but what the first fit's skeleton runs through (see bodyComponents), so a figure built of separate overlapping shells, such as a mannequin whose thigh, shin and knee ball are each their own shell, keeps the limb beside its hand: a shell the solid joins to the skeleton away from the hand is never held. Being cut where the surface parts, rather than through the solid, a part fused to the hand that only rests against the body elsewhere, as a bow's tip on the thigh, is still held. Within the reach, each vertex goes with the nearer, along the surface, of a held piece and the body, so the wrist stays the arm's and the grip the part's.
func (f *fitter) props(m Mesh) (held []int8, cut []bool) {
	g := f.g
	weld, nw := weldVertices(m, g.h*1e-3)
	pos := make([][3]float64, nw)
	for v, w := range weld {
		pos[w] = m.Positions[v]
	}
	adj := make([][]int32, nw)
	for _, t := range m.Triangles {
		for e := range 3 {
			a, b := weld[t[e]], weld[t[(e+1)%3]]
			if a != b {
				adj[a] = append(adj[a], b)
				adj[b] = append(adj[b], a)
			}
		}
	}
	// whole is each vertex's part of the whole surface, uncut.
	whole := newUnionFind(nw)
	for _, t := range m.Triangles {
		whole.join(weld[t[0]], weld[t[1]])
		whole.join(weld[t[0]], weld[t[2]])
	}
	heldW := make([]int8, nw)
	any := false
	r := handReach * math.Max(f.height(), f.tall)
	for s := range 2 {
		if f.lm["shoulder"+sideName(s)].Source == Estimated {
			// The fit doubts this is an arm, so it cannot tell what the hand holds.
			continue
		}
		wrist := f.lm["wrist"+sideName(s)].Pos
		comp, onBody := f.bodyComponents(s, wrist, 1.5*r)
		// attached is each vertex lying, away from the hand, in a part of the solid the skeleton runs through.
		attached := make([]bool, nw)
		for w, p := range pos {
			i, j, k := g.cell(p)
			attached[w] = onBody[comp[g.idx(i, j, k)]]
		}
		in := make([]bool, nw)
		for w, p := range pos {
			in[w] = length(sub(p, wrist)) <= r
		}
		piece := newUnionFind(nw)
		tris := map[int32]int{}
		touching := map[int32]bool{}
		for _, t := range m.Triangles {
			if a, b, c := weld[t[0]], weld[t[1]], weld[t[2]]; !in[a] && !in[b] && !in[c] {
				piece.join(a, b)
				piece.join(a, c)
			}
		}
		for _, t := range m.Triangles {
			a, b, c := weld[t[0]], weld[t[1]], weld[t[2]]
			if !in[a] && !in[b] && !in[c] {
				tris[piece.find(a)]++
				continue
			}
			for _, w := range [3]int32{a, b, c} {
				if !in[w] {
					touching[piece.find(w)] = true
				}
			}
		}
		// far is how far each piece runs from the wrist and partFar how far each part of the whole surface does; pieceOn and partOn say a piece or a part has a vertex attached to the skeleton.
		far := map[int32]float64{}
		partFar := map[int32]float64{}
		pieceOn, partOn := map[int32]bool{}, map[int32]bool{}
		for w, p := range pos {
			part := whole.find(int32(w))
			partFar[part] = math.Max(partFar[part], length(sub(p, wrist)))
			partOn[part] = partOn[part] || attached[w]
			if !in[w] {
				root := piece.find(int32(w))
				far[root] = math.Max(far[root], length(sub(p, wrist)))
				pieceOn[root] = pieceOn[root] || attached[w]
			}
		}
		// The body is the largest piece attached to the skeleton, or the largest piece when none is, as on a body the fit's grid barely holds.
		body, most, bodyOn := int32(-1), 0, false
		for root, n := range tris {
			on := pieceOn[root]
			if on && !bodyOn || on == bodyOn && (n > most || n == most && root < body) {
				body, most, bodyOn = root, n, on
			}
		}
		var near *pointHash
		// A piece the cut parted from the body is held when it runs on past the hand and stands off the body, and so is a part of its own that meets the body only within the reach.
		isHeld := func(root int32) bool {
			if root == body || !touching[root] {
				return false
			}
			part := whole.find(root)
			if part == whole.find(body) {
				if far[root] <= 1.5*r {
					// Finger tips, or a flap of what the hand touches, end about where the hand does.
					return false
				}
				if near == nil {
					near = newPointHash(r / 2)
					for w, p := range pos {
						if !in[w] && piece.find(int32(w)) == body {
							near.add(p)
						}
					}
				}
				// A garment the hand rests on lies on the body all along, while what the hand holds stands off it somewhere, as a blade or a bow's limb does.
				for w, p := range pos {
					if !in[w] && piece.find(int32(w)) == root && !near.within(p) {
						return true
					}
				}
				return false
			}
			// A part of its own meets the body only within the reach when the solid joins none of it to the skeleton beyond.
			return partFar[part] > 1.5*r && !partOn[part]
		}
		// label is 1 for a held piece and 2 for the body or anything else beside the hand, outside the reach; 0 elsewhere.
		label := make([]int8, nw)
		found := false
		verdict := map[int32]bool{}
		for w := range pos {
			if in[w] {
				continue
			}
			root := piece.find(int32(w))
			h, ok := verdict[root]
			if !ok {
				h = isHeld(root)
				verdict[root] = h
			}
			switch {
			case h:
				label[w], found = 1, true
			case root == body || touching[root]:
				label[w] = 2
			}
		}
		if !found {
			continue
		}
		// Each vertex within the reach takes the label of the labelled vertex nearest it along the surface.
		dist := make([]float64, nw)
		var hp minHeap
		for w := range dist {
			dist[w] = math.Inf(1)
			if label[w] != 0 {
				dist[w] = 0
				hp.push(hitem{0, int32(w)})
			}
		}
		for len(hp) > 0 {
			it := hp.pop()
			a := it.v
			if it.d > dist[a] {
				continue
			}
			for _, b := range adj[a] {
				if !in[b] {
					continue
				}
				if d := it.d + length(sub(pos[a], pos[b])); d < dist[b] || d == dist[b] && label[a] > label[b] {
					dist[b], label[b] = d, label[a]
					hp.push(hitem{d, b})
				}
			}
		}
		for w, l := range label {
			if l == 1 && heldW[w] == 0 {
				heldW[w], any = int8(s+1), true
			}
		}
	}
	if !any {
		return nil, nil
	}
	held = make([]int8, len(m.Positions))
	for v, w := range weld {
		held[v] = heldW[w]
	}
	// The held part's voxels are those nearer, through the solid, its own surface than the body's.
	var partTris, bodyTris [][3]int32
	for _, t := range m.Triangles {
		if held[t[0]] > 0 && held[t[1]] > 0 && held[t[2]] > 0 {
			partTris = append(partTris, t)
		} else {
			bodyTris = append(bodyTris, t)
		}
	}
	partSurf, bodySurf := make([]bool, len(g.solid)), make([]bool, len(g.solid))
	g.mark(m, partTris, partSurf)
	g.mark(m, bodyTris, bodySurf)
	var partSeeds, bodySeeds []seed
	for v, on := range g.solid {
		switch {
		case !on:
		case bodySurf[v]:
			bodySeeds = append(bodySeeds, seed{v, 0})
		case partSurf[v]:
			partSeeds = append(partSeeds, seed{v, 0})
		}
	}
	dp := g.geodesic(g.solid, partSeeds, nil, nil)
	db := g.geodesic(g.solid, bodySeeds, nil, nil)
	cut = make([]bool, len(g.solid))
	for v, on := range g.solid {
		cut[v] = on && dp[v] < db[v]
	}
	return held, cut
}

// bodyComponents labels the 26-connected components of the solid farther than reach from at, side s's wrist (0 within it), and says which of them the first fit's skeleton runs through, leaving out side s's own arm, whose hand may have been drawn out along what it holds. A held part beside the hand is a component of its own there; the torso, the other limbs, and any shell of a figure of many that touches them away from the hand, belong to the skeleton's.
func (f *fitter) bodyComponents(s int, at [3]float64, reach float64) (comp []int32, onBody []bool) {
	g := f.g
	away := make([]bool, len(g.solid))
	for v, on := range g.solid {
		away[v] = on && length(sub(g.center(v), at)) > reach
	}
	comp, sizes := g.components(away)
	onBody = make([]bool, len(sizes))
	for _, b := range HumanoidBones {
		if (b.region == regionShoulder || b.region == regionArmL || b.region == regionArmR) && strings.HasSuffix(b.Tail, sideName(s)) {
			continue
		}
		head, tail := f.lm[b.Head].Pos, f.lm[b.Tail].Pos
		steps := max(1, int(math.Ceil(length(sub(tail, head))/(g.h/3))))
		for k := 0; k <= steps; k++ {
			i, j, kk := g.cell(lerp(head, tail, float64(k)/float64(steps)))
			onBody[comp[g.idx(i, j, kk)]] = true
		}
	}
	// Label 0 is the reach and the space outside the solid, never the body.
	onBody[0] = false
	return comp, onBody
}

// pointHash finds whether a point lies within d of any point added to it, in cells d wide.
type pointHash struct {
	d     float64
	cells map[[3]int64][][3]float64
}

func newPointHash(d float64) *pointHash {
	return &pointHash{d: d, cells: map[[3]int64][][3]float64{}}
}

func (h *pointHash) cell(p [3]float64) [3]int64 {
	return [3]int64{int64(math.Floor(p[0] / h.d)), int64(math.Floor(p[1] / h.d)), int64(math.Floor(p[2] / h.d))}
}

func (h *pointHash) add(p [3]float64) {
	c := h.cell(p)
	h.cells[c] = append(h.cells[c], p)
}

// within reports whether a point added lies within d of p.
func (h *pointHash) within(p [3]float64) bool {
	c := h.cell(p)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, q := range h.cells[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
					if length(sub(p, q)) <= h.d {
						return true
					}
				}
			}
		}
	}
	return false
}

// weldVertices numbers the distinct positions of m, those within tol of each other on a grid of cells tol wide being one, and returns each vertex's number and how many there are.
func weldVertices(m Mesh, tol float64) ([]int32, int) {
	ids := map[[3]int64]int32{}
	out := make([]int32, len(m.Positions))
	for v, p := range m.Positions {
		k := [3]int64{int64(math.Round(p[0] / tol)), int64(math.Round(p[1] / tol)), int64(math.Round(p[2] / tol))}
		id, ok := ids[k]
		if !ok {
			id = int32(len(ids))
			ids[k] = id
		}
		out[v] = id
	}
	return out, len(ids)
}

// pin binds every vertex pinned to a bone (see bindWeights) wholly to it, and returns a Prop for each bone it pinned vertices to, in bone order.
func pin(m Mesh, pinned []int, infl []Influence) []Prop {
	if pinned == nil {
		return nil
	}
	byBone := map[int]*Prop{}
	for v, b := range pinned {
		if b < 0 {
			continue
		}
		infl[v] = Influence{Joints: [4]uint16{uint16(b)}, Weights: [4]float32{1}}
		p := m.Positions[v]
		pr := byBone[b]
		if pr == nil {
			pr = &Prop{Bone: b, Min: p, Max: p}
			byBone[b] = pr
		}
		pr.Vertices++
		for a := range 3 {
			pr.Min[a], pr.Max[a] = math.Min(pr.Min[a], p[a]), math.Max(pr.Max[a], p[a])
		}
	}
	var out []Prop
	for _, b := range slices.Sorted(maps.Keys(byBone)) {
		out = append(out, *byBone[b])
	}
	return out
}

// unionFind joins numbered elements into sets.
type unionFind []int32

func newUnionFind(n int) unionFind {
	u := make(unionFind, n)
	for i := range u {
		u[i] = int32(i)
	}
	return u
}

// find returns the element that stands for the set holding w.
func (u unionFind) find(w int32) int32 {
	for u[w] != w {
		u[w] = u[u[w]]
		w = u[w]
	}
	return w
}

func (u unionFind) join(a, b int32) { u[u.find(b)] = u.find(a) }
