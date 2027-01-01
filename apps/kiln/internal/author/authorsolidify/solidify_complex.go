package authorsolidify

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	solidModeComplex = "complex"

	// solidComplexRankTol drops plane-normal directions whose eigenvalue is below this fraction of the largest, so faces meeting within about a degree count as one plane instead of a long miter.
	solidComplexRankTol = 1e-4
)

// solidComplexSide is one side of one corner of an input triangle: the element the complex mode groups into regions.
func solidComplexSide(face, corner, side int) int {
	return (face*3+corner)*2 + side
}

type solidComplexEdgeFace struct {
	face     int
	cornerLo int // corner of face at the edge's lower position ID
	cornerHi int
}

type solidComplexBoundary struct {
	face, corner int // the edge runs from corner to corner+1 in face winding
}

// solidApplyComplex is Blender's Solidify Complex mode. Around every edge the faces are sorted by angle, and the two face sides facing into each wedge between neighbours are joined at both ends of the edge; the joined corner sides around a position form its regions, so an edge shared by three faces (a T-junction) gives each of its three wedges its own vertex. Each region's vertex solves, in the least-squares sense, for the offset planes of the faces bounding it (outward by (1+offset)/2 of the thickness on the front, (1-offset)/2 on the back), which keeps the wall thickness at every face, and each face is emitted twice, front and reversed back, bound to its regions; edges of one face only get rim quads, and where three or more rims meet a fan caps the hole they ring. Degenerate faces are dropped.
func solidApplyComplex(sm *authormeshchair.SeamMesh, opts SolidifyOptions, origTris [][3]uint32, rep SolidifyReport) SolidifyReport {
	rep.Mode = solidModeComplex
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	origN := len(sm.Positions)

	// Face normals; faces with no area or with two corners at one position take no part.
	nF := len(origTris)
	faceN := make([][3]float64, nF)
	live := make([]bool, nF)
	for f, t := range origTris {
		if posID[t[0]] == posID[t[1]] || posID[t[1]] == posID[t[2]] || posID[t[2]] == posID[t[0]] {
			continue
		}
		n, area := solidTriNormal(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= solidMinArea {
			continue
		}
		faceN[f] = n
		live[f] = true
	}

	// Edges by position, their faces in face order.
	edgeFaces := make(map[[2]uint32][]solidComplexEdgeFace, nF*3/2)
	for f, t := range origTris {
		if !live[f] {
			continue
		}
		for k := range 3 {
			k2 := (k + 1) % 3
			pa, pb := posID[t[k]], posID[t[k2]]
			ef := solidComplexEdgeFace{face: f, cornerLo: k, cornerHi: k2}
			if pb < pa {
				ef.cornerLo, ef.cornerHi = k2, k
			}
			key := solidEdgeKey(pa, pb)
			edgeFaces[key] = append(edgeFaces[key], ef)
		}
	}

	parent := make([]int, nF*6)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra < rb {
			parent[rb] = ra
		} else if rb < ra {
			parent[ra] = rb
		}
	}

	var boundaries []solidComplexBoundary
	done := make(map[[2]uint32]bool, len(edgeFaces))
	for f, t := range origTris {
		if !live[f] {
			continue
		}
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			key := solidEdgeKey(pa, pb)
			faces := edgeFaces[key]
			if len(faces) == 1 {
				boundaries = append(boundaries, solidComplexBoundary{face: f, corner: k})
				continue
			}
			if done[key] {
				continue
			}
			done[key] = true
			if len(faces) > 2 {
				rep.NonManifold++
			}
			solidComplexJoinWedges(sm, origTris, faceN, faces, union)
		}
	}
	rep.BoundaryEdges = len(boundaries)

	// Region vertex positions: least-squares intersection of the offset planes of the face sides in each region.
	frontDist := 0.5 * (1 + opts.Offset) * opts.Thickness
	backDist := 0.5 * (1 - opts.Offset) * opts.Thickness
	maxDisp := max(frontDist, backDist) / solidEvenMinCos
	type plane struct {
		n [3]float64
		d float64
	}
	planes := make(map[int][]plane)
	var order []int
	for f := range nF {
		if !live[f] {
			continue
		}
		for k := range 3 {
			for s := range 2 {
				r := find(solidComplexSide(f, k, s))
				n, d := faceN[f], frontDist
				if s == 1 {
					n, d = [3]float64{-n[0], -n[1], -n[2]}, backDist
				}
				ps, seen := planes[r]
				if !seen {
					order = append(order, r)
				}
				dup := false
				for _, q := range ps {
					if solidDot(q.n, n) > 1-1e-9 {
						dup = true
						break
					}
				}
				if !dup {
					planes[r] = append(ps, plane{n: n, d: d})
				}
			}
		}
	}
	disp := make(map[int][3]float64, len(order))
	for _, r := range order {
		var m [3][3]float64
		var rhs [3]float64
		for _, q := range planes[r] {
			for i := range 3 {
				rhs[i] += q.n[i] * q.d
				for j := range 3 {
					m[i][j] += q.n[i] * q.n[j]
				}
			}
		}
		disp[r] = solidComplexSolve(m, rhs, maxDisp)
	}

	// Output vertices, one per input vertex and region, created in face order.
	type outKey struct {
		v      uint32
		region int
	}
	outV := make(map[outKey]uint32)
	regionV := make(map[int]uint32) // first vertex of each region, for caps
	var group []int                 // region of each created vertex, for normals
	keep := make([]math3d.Vec3, origN)
	hasNormals := len(sm.Normals) == origN
	vertexFor := func(f, k, s int) uint32 {
		v := origTris[f][k]
		r := find(solidComplexSide(f, k, s))
		key := outKey{v: v, region: r}
		if o, ok := outV[key]; ok {
			return o
		}
		o := sm.CloneVertex(v)
		p := sm.Positions[v]
		dv := disp[r]
		sm.Positions[o] = math3d.Vec3{
			X: float32(float64(p.X) + dv[0]),
			Y: float32(float64(p.Y) + dv[1]),
			Z: float32(float64(p.Z) + dv[2]),
		}
		outV[key] = o
		if _, ok := regionV[r]; !ok {
			regionV[r] = o
		}
		group = append(group, r)
		var n math3d.Vec3
		if hasNormals {
			if n = sm.Normals[v]; s == 1 {
				n = n.Neg()
			}
		}
		keep = append(keep, n)
		return o
	}

	sm.Tris = make([][3]uint32, 0, nF*2+len(boundaries)*2)
	var front, back [][3]uint32
	var picked []int
	for f := range nF {
		if !live[f] {
			continue
		}
		a, b, c := vertexFor(f, 0, 0), vertexFor(f, 1, 0), vertexFor(f, 2, 0)
		front = append(front, [3]uint32{a, b, c})
		picked = append(picked, f)
		a, b, c = vertexFor(f, 0, 1), vertexFor(f, 1, 1), vertexFor(f, 2, 1)
		back = append(back, [3]uint32{a, c, b})
	}
	if !opts.OnlyRim {
		sm.Tris = append(sm.Tris, front...)
		sm.Tris = append(sm.Tris, back...)
		sm.Faces = meshfaces.Repeat(meshfaces.Pick(sm.Faces, nF, picked), 2)
	} else {
		sm.Faces = nil
	}
	addFace := func(corners uint32) {
		if len(sm.Faces) > 0 || opts.OnlyRim {
			sm.Faces = append(sm.Faces, corners)
		}
	}
	shellEnd := len(sm.Positions)

	if opts.Rim || opts.OnlyRim {
		var spokes []solidComplexSpoke
		for _, be := range boundaries {
			f, k, k2 := be.face, be.corner, (be.corner+1)%3
			af, bf := vertexFor(f, k, 0), vertexFor(f, k2, 0)
			ab, bb := vertexFor(f, k, 1), vertexFor(f, k2, 1)
			rb, ra, ria, rib := sm.CloneVertex(bf), sm.CloneVertex(af), sm.CloneVertex(ab), sm.CloneVertex(bb)
			solidRimUVs(sm, origTris[f][k], origTris[f][k2], rb, ra, ria, rib, opts.Thickness)
			sm.Tris = append(sm.Tris, [3]uint32{rb, ra, ria}, [3]uint32{rb, ria, rib})
			addFace(4)
			rep.RimQuads++
			spokes = append(spokes,
				solidComplexSpoke{from: find(solidComplexSide(f, k, 0)), to: find(solidComplexSide(f, k, 1))},
				solidComplexSpoke{from: find(solidComplexSide(f, k2, 1)), to: find(solidComplexSide(f, k2, 0))})
		}
		// Where three or more rims meet at a vertex, as at the ends of a T-junction, their side edges ring a hole; close it with a fan.
		for _, loop := range solidComplexOpenLoops(spokes) {
			for i := 1; i+1 < len(loop); i++ {
				a, b, c := sm.CloneVertex(regionV[loop[0]]), sm.CloneVertex(regionV[loop[i+1]]), sm.CloneVertex(regionV[loop[i]])
				sm.Tris = append(sm.Tris, [3]uint32{a, b, c})
				rep.RimCaps++
			}
			addFace(uint32(max(len(loop), 3)))
		}
	}

	if opts.FlipNormals {
		for i := range sm.Tris {
			sm.Tris[i][1], sm.Tris[i][2] = sm.Tris[i][2], sm.Tris[i][1]
		}
	}

	solidComplexNormals(sm, origN, group, shellEnd)
	solidKeepNormals(sm, keep, opts.FlipNormals)
	solidCompactUsedVertices(sm)
	solidRecomputeTangents(sm)

	rep.VerticesAfter = len(sm.Positions)
	rep.TrianglesAfter = len(sm.Tris)
	return rep
}

// solidComplexSpoke is the side edge of a rim quad at one end of its boundary edge, from one region of that vertex to another.
type solidComplexSpoke struct {
	from, to int
}

// solidComplexOpenLoops cancels each spoke against an opposite one, as neighbouring rims along a sheet's border share their side edges, and chains the spokes left over into closed loops of regions in spoke order; chains that do not close are dropped.
func solidComplexOpenLoops(spokes []solidComplexSpoke) [][]int {
	net := make(map[solidComplexSpoke]int, len(spokes))
	for _, sp := range spokes {
		if sp.from == sp.to {
			continue
		}
		rev := solidComplexSpoke{from: sp.to, to: sp.from}
		if net[rev] > 0 {
			net[rev]--
		} else {
			net[sp]++
		}
	}
	var left []solidComplexSpoke
	for _, sp := range spokes {
		if net[sp] > 0 {
			net[sp]--
			left = append(left, sp)
		}
	}
	used := make([]bool, len(left))
	var loops [][]int
	for i := range left {
		if used[i] {
			continue
		}
		used[i] = true
		loop := []int{left[i].from}
		cur, closed := left[i].to, false
		for {
			if cur == loop[0] {
				closed = true
				break
			}
			next := -1
			for j := range left {
				if !used[j] && left[j].from == cur {
					next = j
					break
				}
			}
			if next < 0 {
				break
			}
			used[next] = true
			loop = append(loop, cur)
			cur = left[next].to
		}
		if closed && len(loop) >= 3 {
			loops = append(loops, loop)
		}
	}
	return loops
}

// solidComplexJoinWedges sorts the faces of one edge by angle around it and joins, at both ends of the edge, the two face sides facing into each wedge between angular neighbours (cyclically, so two faces give two wedges).
func solidComplexJoinWedges(sm *authormeshchair.SeamMesh, tris [][3]uint32, faceN [][3]float64, faces []solidComplexEdgeFace, union func(a, b int)) {
	f0 := faces[0]
	lo := sm.Positions[tris[f0.face][f0.cornerLo]]
	hi := sm.Positions[tris[f0.face][f0.cornerHi]]
	u := [3]float64{float64(hi.X) - float64(lo.X), float64(hi.Y) - float64(lo.Y), float64(hi.Z) - float64(lo.Z)}
	ul := math.Sqrt(solidDot(u, u))
	if ul <= 1e-18 {
		return
	}
	u = [3]float64{u[0] / ul, u[1] / ul, u[2] / ul}

	type around struct {
		ef    solidComplexEdgeFace
		theta float64
		turn  [3]float64 // u x w: the direction of increasing angle at this face
	}
	items := make([]around, 0, len(faces))
	var x, y [3]float64
	for _, ef := range faces {
		third := 3 - ef.cornerLo - ef.cornerHi
		c := sm.Positions[tris[ef.face][third]]
		w := [3]float64{float64(c.X) - float64(lo.X), float64(c.Y) - float64(lo.Y), float64(c.Z) - float64(lo.Z)}
		along := solidDot(w, u)
		w = [3]float64{w[0] - along*u[0], w[1] - along*u[1], w[2] - along*u[2]}
		wl := math.Sqrt(solidDot(w, w))
		if wl <= 1e-18 {
			continue
		}
		w = [3]float64{w[0] / wl, w[1] / wl, w[2] / wl}
		if x == ([3]float64{}) {
			x = w
			y = solidCross(u, x)
		}
		theta := math.Atan2(solidDot(w, y), solidDot(w, x))
		if theta < 0 {
			theta += 2 * math.Pi
		}
		items = append(items, around{ef: ef, theta: theta, turn: solidCross(u, w)})
	}
	if len(items) < 2 {
		return
	}
	slices.SortStableFunc(items, func(a, b around) int {
		switch {
		case a.theta < b.theta:
			return -1
		case a.theta > b.theta:
			return 1
		}
		return a.ef.face - b.ef.face
	})
	for i := range items {
		a, b := items[i], items[(i+1)%len(items)]
		// The side of a facing towards b looks along a's turn; the side of b facing back towards a looks against b's turn.
		sa := 1
		if solidDot(faceN[a.ef.face], a.turn) > 0 {
			sa = 0
		}
		sb := 1
		if solidDot(faceN[b.ef.face], b.turn) < 0 {
			sb = 0
		}
		union(solidComplexSide(a.ef.face, a.ef.cornerLo, sa), solidComplexSide(b.ef.face, b.ef.cornerLo, sb))
		union(solidComplexSide(a.ef.face, a.ef.cornerHi, sa), solidComplexSide(b.ef.face, b.ef.cornerHi, sb))
	}
}

// solidComplexSolve returns the minimum-norm least-squares solution of m x = rhs for the symmetric plane matrix m, ignoring directions with too little support, and caps its length at maxLen as Even Thickness caps a miter.
func solidComplexSolve(m [3][3]float64, rhs [3]float64, maxLen float64) [3]float64 {
	vals, vecs := mbndJacobiSymmetric3x3(m)
	top := max(vals[0], vals[1], vals[2])
	var x [3]float64
	if top <= 0 {
		return x
	}
	for k := range 3 {
		if vals[k] < solidComplexRankTol*top {
			continue
		}
		e := [3]float64{vecs[0][k], vecs[1][k], vecs[2][k]}
		c := solidDot(e, rhs) / vals[k]
		x[0] += c * e[0]
		x[1] += c * e[1]
		x[2] += c * e[2]
	}
	if l := math.Sqrt(solidDot(x, x)); l > maxLen && l > 0 {
		s := maxLen / l
		x = [3]float64{x[0] * s, x[1] * s, x[2] * s}
	}
	return x
}

// solidComplexNormals gives every shell vertex the angle-weighted normal of its region and every rim vertex (from shellEnd on, and the unused input vertices below origN) its own.
func solidComplexNormals(sm *authormeshchair.SeamMesh, origN int, group []int, shellEnd int) {
	n := len(sm.Positions)
	sm.Normals = make([]math3d.Vec3, n)
	key := func(v int) int {
		if v >= origN && v < shellEnd && v-origN < len(group) {
			return group[v-origN]
		}
		return -1 - v
	}
	acc := make(map[int][3]float64, n)
	for _, t := range sm.Tris {
		fn, area := solidTriNormal(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= solidMinArea {
			continue
		}
		angles := solidTriCornerAngles(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		for k := range 3 {
			w := angles[k]
			if w <= 0 {
				w = 1e-6
			}
			g := key(int(t[k]))
			a := acc[g]
			acc[g] = [3]float64{a[0] + fn[0]*w, a[1] + fn[1]*w, a[2] + fn[2]*w}
		}
	}
	for v := range n {
		a := acc[key(v)]
		if l := math.Sqrt(solidDot(a, a)); l > 1e-12 {
			sm.Normals[v] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
		} else {
			sm.Normals[v] = math3d.Vec3{Y: 1}
		}
	}
}

func solidCross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
