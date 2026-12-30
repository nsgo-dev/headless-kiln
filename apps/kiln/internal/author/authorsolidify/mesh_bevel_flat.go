package authorsolidify

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// needleHeight is the height, as a share of the mesh's size, under which a triangle with its apex over the middle of its longest side is all rounding: the vertices of a file written with six decimals lie that far off a line or a plane they should be on, which turns such a triangle's normal anywhere.
const needleHeight = 4e-6

// spanOf is the longest side of the box round ps.
func spanOf(ps [][3]float64) float64 {
	lo, hi := ps[0], ps[0]
	for _, p := range ps {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	return max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
}

// sameVertex says a and b come out as one vertex of the mesh.
func sameVertex(a, b [3]float64) bool {
	for k := range 3 {
		if float32(a[k]) != float32(b[k]) {
			return false
		}
	}
	return true
}

// flattenNeedles gives each such needle, as booleans and triangulators leave where a vertex lies on a straight edge, the normal and plane of the triangle across its longest side, so it joins that triangle's face rather than being a face of its own with sharp edges to bevel. One without any area is not valid and in neither map until it is found to be all that closes the mesh between its neighbours. It returns the height.
func flattenNeedles(sm *authormeshchair.SeamMesh, posID []uint32, posP [][3]float64, triN [][3]float64, triD []float64, valid []bool, edgeToTris, dirEdgeToTri map[[2]uint32][]int) float64 {
	limit := needleHeight * spanOf(posP)
	// on is edgeToTris with the triangles of no area.
	on := edgeToTris
	if slices.Contains(valid, false) {
		on = make(map[[2]uint32][]int, len(edgeToTris))
		for ti, t := range sm.Tris {
			if a, b, c := posID[t[0]], posID[t[1]], posID[t[2]]; a != b && b != c && c != a {
				for _, e := range [3][2]uint32{{a, b}, {b, c}, {c, a}} {
					e = authormeshchair.U32EdgeKey(e[0], e[1])
					on[e] = append(on[e], ti)
				}
			}
		}
	}
	// across is the triangle over the longest side of needle ti, -1 for none, and -2 when ti is no needle.
	across := func(ti int) int {
		t := sm.Tris[ti]
		k, long := 0, 0.0
		for i := range 3 {
			if l := vec3Len64(vec3Sub64(posP[posID[t[(i+1)%3]]], posP[posID[t[i]]])); l > long {
				k, long = i, l
			}
		}
		a, b, c := posID[t[k]], posID[t[(k+1)%3]], posID[t[(k+2)%3]]
		if long == 0 {
			return -2
		}
		dir := vec3Scale64(vec3Sub64(posP[b], posP[a]), 1/long)
		ac := vec3Sub64(posP[c], posP[a])
		along := authormeshchair.Dot64(ac, dir)
		h := vec3Len64(authormeshchair.Cross64(ac, dir))
		if h > limit || min(along, long-along) < 10*h || c == a || c == b {
			return -2
		}
		es := on[authormeshchair.U32EdgeKey(a, b)]
		if len(es) != 2 {
			return -1
		}
		return es[0] + es[1] - ti
	}
	for ti, t := range sm.Tris {
		to := across(ti)
		if to < 0 {
			continue
		}
		// The triangle across may be a needle too.
		for range 8 {
			next := across(to)
			if next < 0 || next == ti {
				break
			}
			to = next
		}
		if !valid[ti] {
			closes := valid[to] && across(to) == -2
			for k := range 3 {
				closes = closes && len(on[authormeshchair.U32EdgeKey(posID[t[k]], posID[t[(k+1)%3]])]) == 2
			}
			if !closes {
				continue
			}
			valid[ti] = true
			for k := range 3 {
				a, b := posID[t[k]], posID[t[(k+1)%3]]
				e := authormeshchair.U32EdgeKey(a, b)
				edgeToTris[e] = append(edgeToTris[e], ti)
				dirEdgeToTri[[2]uint32{a, b}] = append(dirEdgeToTri[[2]uint32{a, b}], ti)
			}
		} else if !valid[to] {
			continue
		}
		triN[ti] = triN[to]
		triD[ti] = authormeshchair.Dot64(triN[to], posP[posID[t[0]]])
	}
	return limit
}

// componentOutlines returns the closed outlines of the flat component comp, as vertices of sm in the order its triangles wind, so one round a hole runs the other way. It returns nil when an edge has more than two triangles of the component.
func componentOutlines(sm *authormeshchair.SeamMesh, posID []uint32, comp []int) [][]uint32 {
	of := make(map[[2]uint32][2]int, len(comp)*3)
	for _, ti := range comp {
		t := sm.Tris[ti]
		for k := range 3 {
			a, b := posID[t[k]], posID[t[(k+1)%3]]
			if a == b {
				return nil
			}
			if _, ok := of[[2]uint32{a, b}]; ok {
				return nil
			}
			of[[2]uint32{a, b}] = [2]int{ti, k}
		}
	}
	var loops [][]uint32
	seen := make(map[[2]uint32]bool)
	for _, ti := range comp {
		for k := range 3 {
			at := [2]int{ti, k}
			var loop []uint32
			for {
				t := sm.Tris[at[0]]
				a, b := posID[t[at[1]]], posID[t[(at[1]+1)%3]]
				if _, inside := of[[2]uint32{b, a}]; inside || seen[[2]uint32{a, b}] {
					break
				}
				seen[[2]uint32{a, b}] = true
				loop = append(loop, t[at[1]])
				// Turn about b to the next side of the component's outline.
				at[1] = (at[1] + 1) % 3
				for {
					t = sm.Tris[at[0]]
					twin, ok := of[[2]uint32{posID[t[(at[1]+1)%3]], b}]
					if !ok {
						break
					}
					at = [2]int{twin[0], (twin[1] + 1) % 3}
				}
			}
			if len(loop) > 0 && len(loop) < 3 {
				return nil
			}
			if loop != nil {
				loops = append(loops, loop)
			}
		}
	}
	return loops
}

// edgeChains numbers the runs of bevelled edges that hang together: of holds each position's, -1 where no bevelled edge ends.
type edgeChains struct {
	of []int
	n  int
}

func bevelChains(positions, edges int, edge func(int) [2]uint32) edgeChains {
	parent := make([]uint32, positions)
	for i := range parent {
		parent[i] = uint32(i)
	}
	find := func(x uint32) uint32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	ch := edgeChains{of: make([]int, positions)}
	for i := range ch.of {
		ch.of[i] = -1
	}
	for i := range edges {
		e := edge(i)
		a, b := find(e[0]), find(e[1])
		parent[max(a, b)] = min(a, b)
	}
	number := make(map[uint32]int)
	for i := range edges {
		for _, p := range edge(i) {
			r := find(p)
			if _, ok := number[r]; !ok {
				number[r] = ch.n
				ch.n++
			}
			ch.of[p] = number[r]
		}
	}
	return ch
}

// partBevels narrows, in widths, the chains whose bevels would meet or cross in a flat face, as those of a bore and of a pocket beside it, to nine tenths of the width at which they touch. disp is how far each corner of each face moves for a width of 1, and whole says faces of one ring are the outlines of one face.
func partBevels(faces []polyFace, whole bool, posP [][3]float64, disp [][][3]float64, chain edgeChains, widths []float64) {
	type flat struct {
		at, by [][]cadcore.Vec2
		ids    [][]int
		outer  []bool
	}
	var flats []flat
	place := func(f flat) [][]cadcore.Vec2 {
		rings := make([][]cadcore.Vec2, len(f.at))
		for r := range f.at {
			rings[r] = make([]cadcore.Vec2, len(f.at[r]))
			for k, p := range f.at[r] {
				if c := chain.of[f.ids[r][k]]; c >= 0 {
					p = p.Add(f.by[r][k].Scale(widths[c]))
				}
				rings[r][k] = p
			}
		}
		return rings
	}
	area := func(pts []cadcore.Vec2) float64 {
		sum := 0.0
		for i, p := range pts {
			sum += p.Cross(pts[(i+1)%len(pts)])
		}
		return sum
	}
	crosses := func(f flat, fold func(ids ...int)) {
		rings := place(f)
		for r, pts := range rings {
			if (area(pts) > 0) != f.outer[r] {
				fold(f.ids[r]...)
			}
		}
		cadcore.CrossingSides(rings, f.ids, func(r, i, s, j int) {
			a, b := f.ids[r], f.ids[s]
			fold(a[i], a[(i+1)%len(a)], b[j], b[(j+1)%len(b)])
		})
	}
	asked := slices.Clone(widths)
	for c := range widths {
		widths[c] = 0
	}
	for i := 0; i < len(faces); {
		j := i + 1
		for whole && faces[i].ring != 0 && j < len(faces) && faces[j].ring == faces[i].ring {
			j++
		}
		group, moves := faces[i:j], disp[i:j]
		i = j
		if len(group) == 1 && len(group[0].pids) < 5 {
			continue
		}
		u, v, scale := planeFrame(group[0].normal), [3]float64{}, 0.0
		v = authormeshchair.Cross64(group[0].normal, u)
		var f flat
		moved := false
		for g, face := range group {
			at, by, ids := make([]cadcore.Vec2, len(face.pids)), make([]cadcore.Vec2, len(face.pids)), make([]int, len(face.pids))
			for k, pid := range face.pids {
				d := vec3Sub64(posP[pid], posP[group[0].pids[0]])
				at[k] = cadcore.Vec2{X: authormeshchair.Dot64(d, u), Y: authormeshchair.Dot64(d, v)}
				by[k] = cadcore.Vec2{X: authormeshchair.Dot64(moves[g][k], u), Y: authormeshchair.Dot64(moves[g][k], v)}
				ids[k] = int(pid)
				scale = max(scale, math.Abs(at[k].X), math.Abs(at[k].Y))
				moved = moved || by[k] != cadcore.Vec2{}
			}
			f.at, f.by, f.ids = append(f.at, at), append(f.by, by), append(f.ids, ids)
			f.outer = append(f.outer, area(at) > 0)
		}
		if !moved || scale == 0 {
			continue
		}
		for r := range f.at {
			for k := range f.at[r] {
				f.at[r][k], f.by[r][k] = f.at[r][k].Scale(32/scale), f.by[r][k].Scale(32/scale)
			}
		}
		// A face that crosses itself before it is bevelled says nothing of the width.
		ok := true
		crosses(f, func(...int) { ok = false })
		if ok {
			flats = append(flats, f)
		}
	}
	copy(widths, asked)
	folded := func() map[int]bool {
		on := map[int]bool{}
		for _, f := range flats {
			crosses(f, func(ids ...int) {
				for _, id := range ids {
					if c := chain.of[id]; c >= 0 {
						on[c] = true
					}
				}
			})
		}
		return on
	}
	// Halve the way between a width that fits and one that does not, for every chain that ever folds.
	const steps = 10
	fits, folds := make([]float64, len(widths)), make([]float64, len(widths))
	for step := range steps {
		on := folded()
		if len(on) == 0 && step == 0 {
			return
		}
		for c := range widths {
			switch {
			case on[c]:
				folds[c] = widths[c]
			case folds[c] > 0:
				fits[c] = widths[c]
			default:
				continue
			}
			widths[c] = (fits[c] + folds[c]) / 2
		}
	}
	// Bevels as narrow as rounding would lose their faces to it and leave the mesh open, so none is narrowed that far.
	least := 4 * needleHeight * spanOf(posP)
	stuck := make([]bool, len(widths))
	for c := range widths {
		if folds[c] > 0 {
			widths[c] = 0.9 * fits[c]
		}
	}
	for range steps {
		for c := range widths {
			if widths[c] < asked[c] && widths[c] <= least {
				widths[c], stuck[c] = min(asked[c], least), true
			}
		}
		narrowed := false
		for c := range folded() {
			if !stuck[c] {
				widths[c] *= 0.8
				narrowed = true
			}
		}
		if !narrowed {
			return
		}
	}
}

// planeFrame is a unit vector square to the unit normal n.
func planeFrame(n [3]float64) [3]float64 {
	a := [3]float64{1}
	if math.Abs(n[0]) > 0.9 {
		a = [3]float64{0, 1}
	}
	u, _ := vec3Norm64(authormeshchair.Cross64(n, a))
	return u
}

// onPlane returns the builder's vertices vs in the plane of normal n.
func (b *bevelBuilder) onPlane(vs []uint32, n [3]float64) []cadcore.Vec2 {
	u := planeFrame(n)
	v := authormeshchair.Cross64(n, u)
	out := make([]cadcore.Vec2, len(vs))
	o := b.sm.Positions[vs[0]]
	for i, id := range vs {
		p := b.sm.Positions[id]
		d := [3]float64{float64(p.X) - float64(o.X), float64(p.Y) - float64(o.Y), float64(p.Z) - float64(o.Z)}
		out[i] = cadcore.Vec2{X: authormeshchair.Dot64(d, u), Y: authormeshchair.Dot64(d, v)}
	}
	return out
}

// emitOutlines triangulates the flat face of normal n between the outlines loops, one of them round it and the others round its holes, and says whether it could.
func (b *bevelBuilder) emitOutlines(loops [][]uint32, n [3]float64) bool {
	var starts []int
	all := slices.Concat(loops...)
	pts := b.onPlane(all, n)
	at := 0
	outer := -1
	for i, l := range loops {
		starts = append(starts, at)
		sum := 0.0
		for k := range l {
			sum += pts[at+k].Cross(pts[at+(k+1)%len(l)])
		}
		if sum > 0 {
			if outer >= 0 {
				return false
			}
			outer = i
		}
		at += len(l)
	}
	if outer < 0 {
		return false
	}
	order := slices.Clone(loops[outer])
	var holes [][]cadcore.Vec2
	for i, l := range loops {
		if i != outer {
			order = append(order, l...)
			holes = append(holes, pts[starts[i]:starts[i]+len(l)])
		}
	}
	tris, err := cadcore.FillOutlines(pts[starts[outer]:starts[outer]+len(loops[outer])], holes)
	if err != nil {
		return false
	}
	for _, t := range tris {
		b.AddTri(order[t[0]], order[t[1]], order[t[2]], faceStrengthStrong)
	}
	return true
}

// emitFaceTris adds the triangles tris of the face loop of normal n, cut another way where one of them is a needle: a triangle of three corners in line has no area, and left out would open the face along them.
func (b *bevelBuilder) emitFaceTris(loop []uint32, tris [][3]int, n [3]float64) {
	pts := b.onPlane(loop, n)
	if slices.ContainsFunc(tris, func(t [3]int) bool {
		x, y, z := pts[t[1]].Sub(pts[t[0]]), pts[t[2]].Sub(pts[t[1]]), pts[t[0]].Sub(pts[t[2]])
		return math.Abs(x.Cross(y)) < 1e-5*(x.LenSq()+y.LenSq()+z.LenSq())
	}) {
		cadcore.EvenTriangles(pts, tris)
	}
	for _, t := range tris {
		b.AddTri(loop[t[0]], loop[t[1]], loop[t[2]], faceStrengthStrong)
	}
}
