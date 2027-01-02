package autorig

import (
	"math"
	"slices"
	"strings"
)

// LoosePiece is a solid of a skinned mesh that does not keep to the figure as it moves.
type LoosePiece struct {
	// Piece indexes the pieces as Pieces returns them.
	Piece int
	// From is the piece it lay on at rest and leaves, and Gap how far apart the two come, in metres.
	From int
	Gap  float64
}

// FoldedPiece is a solid of a skinned mesh that crumples as the figure moves: Share of its surface folds over on itself where a joint bends it too sharply for how thick it is.
type FoldedPiece struct {
	Piece int
	Share float64
	// At is the middle of what folds.
	At [3]float64
}

// FoldedShare is the share of a solid that may fold over on itself in a clip's poses: the inside of an elbow does, over little of a sleeve.
const FoldedShare = 0.055

const (
	// looseReach is how close two solids lie at rest, as a share of the height, to belong together, looseGap how much farther apart they may come, and looseStay the share of where they touched that must stay that close.
	looseReach = 0.012
	looseGap   = 0.02
	looseStay  = 0.4
)

// Shells bends a skinned humanoid, whose bones have HumanoidBones' names, as walks, runs and waves do, and finds the solids of m that leave the rest of it and those that crumple. A solid belongs to the figure while it keeps touching a solid that does, in every pose; it may slide over it, as a hand turns in a sleeve, and a solid that touches nothing at rest is left alone. It finds nothing for a mesh of one solid or bones it has no poses for.
func Shells(m Mesh, bones []Bone, infl []Influence) (loose []LoosePiece, folded []FoldedPiece) {
	poses := settlePoses(bones)
	if len(poses) == 0 || len(infl) != len(m.Positions) {
		return nil, nil
	}
	pm := splitPieces(m)
	if len(pm.pieces) > 4096 {
		return nil, nil
	}
	lo, hi := bounds(Mesh{Positions: pm.pos})
	h := hi[1] - lo[1]
	if !(h > 0) {
		return nil, nil
	}
	// Two pieces may meet in one place and part from there, so each piece gets places of its own.
	own := pm.ownPlaces()
	at := make([][][3]float64, len(poses))
	for q, pose := range poses {
		at[q] = make([][3]float64, len(own.pos))
		for v, w := range own.weld {
			at[q][w] = infl[v].posed(m.Positions[v], pose)
		}
	}
	rest := newSurfaces(own, 0.02*h)
	folded = slices.DeleteFunc(folds(own, rest, at), func(f FoldedPiece) bool { return own.creased(f, bones) })
	if len(pm.pieces) < 2 {
		return nil, folded
	}
	loose = own.leaving(rest, at, h)
	return loose, folded
}

// posed is where p stands in pose under in.
func (in Influence) posed(p [3]float64, pose []turn) [3]float64 {
	var out [3]float64
	for k, x := range in.Weights {
		if x > 0 {
			out = add(out, scale(pose[in.Joints[k]].apply(p), float64(x)))
		}
	}
	return out
}

// ownPlaces is pm with welded vertices no two pieces share.
func (pm *pieceMesh) ownPlaces() *pieceMesh {
	out := &pieceMesh{of: pm.of, weld: make([]int32, len(pm.weld)), pieces: slices.Clone(pm.pieces)}
	ids := map[[2]int32]int32{}
	for v, w := range pm.weld {
		k := [2]int32{w, pm.of[v]}
		id, ok := ids[k]
		if !ok {
			id = int32(len(out.pos))
			ids[k] = id
			out.pos = append(out.pos, pm.pos[w])
		}
		out.weld[v] = id
	}
	for i := range out.pieces {
		p := &out.pieces[i]
		re := func(ws []int32) []int32 {
			var to []int32
			for _, w := range ws {
				if id, ok := ids[[2]int32{w, int32(i)}]; ok {
					to = append(to, id)
				}
			}
			return to
		}
		p.verts, p.rim = re(p.verts), re(p.rim)
		tris := make([][3]int32, 0, len(p.tris))
		for _, t := range p.tris {
			a, ok1 := ids[[2]int32{t[0], int32(i)}]
			b, ok2 := ids[[2]int32{t[1], int32(i)}]
			c, ok3 := ids[[2]int32{t[2], int32(i)}]
			if ok1 && ok2 && ok3 {
				tris = append(tris, [3]int32{a, b, c})
			}
		}
		p.tris = tris
	}
	return out
}

// moved is pm with its vertices at pos.
func (pm *pieceMesh) moved(pos [][3]float64) *pieceMesh {
	out := &pieceMesh{pos: pos, weld: pm.weld, of: pm.of, pieces: slices.Clone(pm.pieces)}
	for i := range out.pieces {
		p := &out.pieces[i]
		p.Min = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		p.Max = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, w := range p.verts {
			for a := range 3 {
				p.Min[a], p.Max[a] = math.Min(p.Min[a], pos[w][a]), math.Max(p.Max[a], pos[w][a])
			}
		}
	}
	return out
}

// leaving lists the pieces that touched the figure at rest and in some of the poses at no longer do.
func (pm *pieceMesh) leaving(rest *surfaces, at [][][3]float64, h float64) []LoosePiece {
	type touching struct {
		a, b  int
		verts []int32
		stay  float64
		gap   float64
	}
	const most = 48
	from := make([][]*touching, len(pm.pieces))
	eachPiece(len(pm.pieces), func(i int) {
		p := &pm.pieces[i]
		on := map[int][]int32{}
		var hosts []int
		add := func(j int, w int32) {
			if on[j] == nil {
				hosts = append(hosts, j)
			}
			on[j] = append(on[j], w)
		}
		for k := 0; k < len(p.verts); k += max(1, len(p.verts)/most) {
			w := p.verts[k]
			q := pm.pos[w]
			for j := range pm.pieces {
				o := &pm.pieces[j]
				if j == i {
					continue
				}
				in := true
				for a := range 3 {
					in = in && q[a] >= o.Min[a]-looseReach*h && q[a] <= o.Max[a]+looseReach*h
				}
				if !in {
					continue
				}
				if rest.touches(q, looseReach*h, j) || rest.inside(j, q) {
					add(j, w)
				}
			}
		}
		for _, j := range hosts {
			from[i] = append(from[i], &touching{a: i, b: j, verts: on[j], stay: 1})
		}
	})
	links := slices.Concat(from...)
	if len(links) == 0 {
		return nil
	}
	for q := range at {
		surf := newSurfaces(pm.moved(at[q]), 0.03*h)
		eachPiece(len(links), func(i int) {
			l := links[i]
			var off []int32
			for _, w := range l.verts {
				if !surf.touches(at[q][w], (looseReach+looseGap)*h, l.b) && !surf.inside(l.b, at[q][w]) {
					off = append(off, w)
				}
			}
			stay := 1 - float64(len(off))/float64(len(l.verts))
			if stay >= l.stay {
				return
			}
			l.stay = stay
			if stay < looseStay {
				gap := 0.0
				for _, w := range off {
					f, _ := surf.nearest(at[q][w], 0.25*h, func(x int) bool { return x == l.b })
					gap += f.dist
				}
				l.gap = gap / float64(len(off))
			}
		})
	}
	join := func(least float64) unionFind {
		u := newUnionFind(len(pm.pieces))
		for _, l := range links {
			if l.stay >= least {
				u.join(int32(l.a), int32(l.b))
			}
		}
		return u
	}
	was, is := join(0), join(looseStay)
	// The figure is the part of what hung together at rest that still does and holds the most vertices.
	size := map[int32]int{}
	for i := range pm.pieces {
		size[is.find(int32(i))] += len(pm.pieces[i].verts)
	}
	main := map[int32]int32{}
	for i := range pm.pieces {
		r, s := was.find(int32(i)), is.find(int32(i))
		if m, ok := main[r]; !ok || size[s] > size[m] {
			main[r] = s
		}
	}
	var out []LoosePiece
	for i := range pm.pieces {
		s := is.find(int32(i))
		if s == main[was.find(int32(i))] {
			continue
		}
		// What it left: the piece outside its own part it touched most of.
		l := LoosePiece{Piece: i, From: -1}
		n := 0
		for _, k := range links {
			a, b := k.a, k.b
			if b == i {
				a, b = b, a
			}
			if a == i && is.find(int32(b)) != s && len(k.verts) > n {
				l.From, l.Gap, n = b, k.gap, len(k.verts)
			}
		}
		if l.From >= 0 {
			out = append(out, l)
		}
	}
	return out
}

// creased reports whether what folds of a piece is the crease in the crook of a knee or an elbow it runs across, which closes however it is weighted: a small part of the piece, or more where the limb is hardly longer than it is thick, as a gnome's between its tunic and its boots. So do the armpits of a tunic, over little of it. A boot, which reaches no higher than the knee and can keep to the foot, has no such excuse.
func (pm *pieceMesh) creased(f FoldedPiece, bones []Bone) bool {
	p := &pm.pieces[f.Piece]
	arms := 0
	for _, b := range bones {
		if strings.HasSuffix(b.Name, "UpperArm") && b.Head[0] > p.Min[0] && b.Head[0] < p.Max[0] && b.Head[1] > p.Min[1] && b.Head[1] < p.Max[1]+0.05*(p.Max[1]-p.Min[1]) {
			arms++
		}
	}
	if arms == 2 && f.Share < 0.08 {
		return true
	}
	for _, b := range bones {
		if !strings.HasSuffix(b.Name, "LowerLeg") && !strings.HasSuffix(b.Name, "LowerArm") || b.Parent < 0 {
			continue
		}
		up, down := sub(b.Head, bones[b.Parent].Head), sub(b.Tail, b.Head)
		long := math.Min(length(up), length(down))
		if long == 0 {
			continue
		}
		dir := scale(down, 1/length(down))
		thick, top, n := 0.0, 0.0, 0
		for _, w := range p.verts {
			q := sub(pm.pos[w], b.Head)
			x := dot(q, dir)
			top = math.Max(top, -x)
			if math.Abs(x) < long/2 {
				if e := length(sub(q, scale(dir, x))); e < 2*long {
					thick += e
					n++
				}
			}
		}
		if n == 0 || top < length(up)/2 {
			continue
		}
		if thick /= float64(n); (f.Share < 0.25 || long < 1.5*thick) && length(sub(f.At, b.Head)) < 2*thick {
			return true
		}
	}
	return false
}

// folds lists the pieces that crumple in some of the poses at: those with enough of their surface about edges that were open at rest and close up. What lies inside another solid at rest, as the top of a leg does in a tunic, does not count.
func folds(pm *pieceMesh, surf *surfaces, at [][][3]float64) []FoldedPiece {
	var out []FoldedPiece
	for i := range pm.pieces {
		p := &pm.pieces[i]
		edges := map[[2]int32][2]int32{}
		for t, tri := range p.tris {
			for e := range 3 {
				a, b := tri[e], tri[(e+1)%3]
				k := [2]int32{min(a, b), max(a, b)}
				if x, ok := edges[k]; ok {
					edges[k] = [2]int32{x[0], int32(t)}
				} else {
					edges[k] = [2]int32{int32(t), -1}
				}
			}
		}
		keys := make([][2]int32, 0, len(edges))
		for k, x := range edges {
			if x[1] >= 0 {
				keys = append(keys, k)
			}
		}
		slices.SortFunc(keys, func(a, b [2]int32) int {
			if a[0] != b[0] {
				return int(a[0]) - int(b[0])
			}
			return int(a[1]) - int(b[1])
		})
		normal := func(pos [][3]float64, t int32) [3]float64 {
			a, b, c := pos[p.tris[t][0]], pos[p.tris[t][1]], pos[p.tris[t][2]]
			return cross(sub(b, a), sub(c, a))
		}
		cos := func(a, b [3]float64) float64 { return dot(a, b) / math.Max(length(a)*length(b), 1e-30) }
		area := 0.0
		rest := make([][3]float64, len(p.tris))
		for t := range p.tris {
			rest[t] = normal(pm.pos, int32(t))
			area += length(rest[t])
		}
		// hidden is 1 for a triangle inside another solid and 2 for one that is not, once asked.
		hidden := make([]uint8, len(p.tris))
		seen := func(t int32) bool {
			if hidden[t] == 0 {
				hidden[t] = 2
				a, b, c := pm.pos[p.tris[t][0]], pm.pos[p.tris[t][1]], pm.pos[p.tris[t][2]]
				mid := scale(add(add(a, b), c), 1.0/3)
				for j := range pm.pieces {
					if j != i && surf.inside(j, mid) {
						hidden[t] = 1
						break
					}
				}
			}
			return hidden[t] == 2
		}
		worst := FoldedPiece{Piece: i}
		for q := range at {
			now := make([][3]float64, len(p.tris))
			for t := range p.tris {
				now[t] = normal(at[q], int32(t))
			}
			bad := make([]bool, len(p.tris))
			for _, k := range keys {
				x := edges[k]
				if cos(rest[x[0]], rest[x[1]]) > 0.5 && cos(now[x[0]], now[x[1]]) < -0.2 && (seen(x[0]) || seen(x[1])) {
					bad[x[0]], bad[x[1]] = true, true
				}
			}
			sum := 0.0
			var mid [3]float64
			for t, b := range bad {
				if b {
					l := length(rest[t])
					sum += l
					mid = add(mid, scale(pm.pos[p.tris[t][0]], l))
				}
			}
			if s := sum / math.Max(area, 1e-30); s > worst.Share {
				worst.Share, worst.At = s, scale(mid, 1/sum)
			}
		}
		if worst.Share > 0 {
			out = append(out, worst)
		}
	}
	return out
}
