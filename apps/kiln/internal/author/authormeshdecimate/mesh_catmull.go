package authormeshdecimate

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/subdiv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// subdivQuality is the level semi-sharp creases are refined to at least before the limit is taken, Blender's default quality.
const subdivQuality = 3

// PolygonEdges are the edges of the polygons of a model file, by the positions of their ends, which tell the edges of its triangles from the diagonals triangulation added.
type PolygonEdges struct {
	points map[[3]float32]int32
	edges  map[[2]int32]struct{}
}

// NewPolygonEdges returns the edges of the faces whose corners lie at positions[corners[offsets[f]:offsets[f+1]]], nil when they are all triangles, which have no diagonals to tell apart.
func NewPolygonEdges(positions [][3]float32, offsets, corners []int32) *PolygonEdges {
	if 3*(len(offsets)-1) == len(corners) {
		return nil
	}
	e := &PolygonEdges{points: make(map[[3]float32]int32, len(positions)), edges: make(map[[2]int32]struct{}, len(corners)/2)}
	at := make([]int32, len(positions))
	for i, p := range positions {
		k, ok := e.points[p]
		if !ok {
			k = int32(len(e.points))
			e.points[p] = k
		}
		at[i] = k
	}
	for f := range len(offsets) - 1 {
		loop := corners[offsets[f]:offsets[f+1]]
		for i, v := range loop {
			a, b := at[v], at[loop[(i+1)%len(loop)]]
			e.edges[[2]int32{min(a, b), max(a, b)}] = struct{}{}
		}
	}
	return e
}

// polyFaces are polygons as the attribute vertices of their corners and the places those stand at.
type polyFaces struct {
	offsets     []int32
	verts, pids []int32
}

func (f *polyFaces) add(posID []uint32, vs ...uint32) {
	for _, v := range vs {
		f.verts = append(f.verts, int32(v))
		f.pids = append(f.pids, int32(posID[v]))
	}
	f.offsets = append(f.offsets, int32(len(f.verts)))
}

// subdivFaces is the polygons Catmull-Clark subdivides sm as: those of the file it came from, when polygons knows its places, or coplanar pairs of triangles joined into quads. It drops the diagonals inside the file's polygons from creases, since the polygons have no such edges. Triangles without area by position are left out.
func subdivFaces(sm *authormeshchair.SeamMesh, posID []uint32, creases subdivEdgeMarks, polygons *PolygonEdges) polyFaces {
	f := polyFaces{offsets: []int32{0}}
	tris := make([][3]uint32, 0, len(sm.Tris))
	for _, t := range sm.Tris {
		if a, b, c := posID[t[0]], posID[t[1]], posID[t[2]]; a != b && b != c && c != a {
			tris = append(tris, t)
		}
	}
	if polygons != nil && f.joinPolygons(sm.Positions, tris, posID, creases, polygons) {
		return f
	}
	pairs, paired := PairTrianglesIntoQuads(sm.Positions, tris, posID, creases.marked(), subdivQuadCoplanar)
	for _, c := range pairs {
		f.add(posID, c.Verts[:]...)
	}
	for ti, t := range tris {
		if !paired[ti] {
			f.add(posID, t[:]...)
		}
	}
	return f
}

// joinPolygons fills f with the triangles joined across the edges polygons lacks, false when the mesh has a place polygons does not know, as a mesh that did not come from the file does. A group of triangles whose outline is not one loop stays triangles.
func (f *polyFaces) joinPolygons(positions []math3d.Vec3, tris [][3]uint32, posID []uint32, creases subdivEdgeMarks, polygons *PolygonEdges) bool {
	at := make([]int32, len(positions))
	for i := range at {
		at[i] = -1
	}
	for _, t := range tris {
		for _, v := range t {
			if at[v] >= 0 {
				continue
			}
			p := positions[v]
			k, ok := polygons.points[[3]float32{p.X, p.Y, p.Z}]
			if !ok {
				return false
			}
			at[v] = k
		}
	}
	// diagonal joins the two triangles beside an edge that is no polygon's, when they run along it opposite ways. The two have the same corners of one polygon there, so attribute vertices that differ do so only by the flat normals an importer gives each triangle, and the group keeps the first of them.
	root := make([]int32, len(tris))
	for i := range root {
		root[i] = int32(i)
	}
	find := func(i int32) int32 {
		for root[i] != i {
			root[i] = root[root[i]]
			i = root[i]
		}
		return i
	}
	type side struct {
		tri  int32
		from int8
	}
	open := map[[2]int32]side{}
	joined := make([][3]bool, len(tris))
	for ti, t := range tris {
		for k := range 3 {
			a, b := at[t[k]], at[t[(k+1)%3]]
			if _, ok := polygons.edges[[2]int32{min(a, b), max(a, b)}]; ok {
				continue
			}
			if other, ok := open[[2]int32{b, a}]; ok {
				delete(open, [2]int32{b, a})
				i, j := find(int32(ti)), find(other.tri)
				root[max(i, j)] = min(i, j)
				joined[ti][k], joined[other.tri][other.from] = true, true
				continue
			}
			open[[2]int32{a, b}] = side{int32(ti), int8(k)}
		}
	}
	groups := make([][]int32, len(tris))
	for ti := range tris {
		r := find(int32(ti))
		groups[r] = append(groups[r], int32(ti))
	}
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		if len(g) == 1 {
			f.add(posID, tris[g[0]][:]...)
			continue
		}
		next, vert := make(map[int32]int32, len(g)+2), make(map[int32]uint32, len(g)+2)
		sides, first := 0, at[tris[g[0]][0]]
		for _, ti := range g {
			for k, v := range tris[ti] {
				a := at[v]
				if _, ok := vert[a]; !ok {
					vert[a] = v
				}
				if !joined[ti][k] {
					next[a] = at[tris[ti][(k+1)%3]]
					sides++
				}
			}
		}
		loop := make([]uint32, 0, len(g)+2)
		for v, ok := first, true; ok && len(loop) < sides; {
			loop = append(loop, vert[v])
			if v, ok = next[v]; v == first {
				break
			}
		}
		if sides != len(g)+2 || len(loop) != sides {
			for _, ti := range g {
				f.add(posID, tris[ti][:]...)
			}
			continue
		}
		f.add(posID, loop...)
		for _, ti := range g {
			for k := range 3 {
				if joined[ti][k] {
					delete(creases, authormeshchair.U32EdgeKey(posID[tris[ti][k]], posID[tris[ti][(k+1)%3]]))
				}
			}
		}
	}
	return true
}

// oneFan reports whether the faces around every place join edge to edge into one fan, so all of them share its normal: every edge has at most two faces and no two fans meet at a point.
func (f *polyFaces) oneFan() bool {
	n := 0
	for _, p := range f.pids {
		n = max(n, int(p)+1)
	}
	// around lists, for every place, the places before and after it in each of its faces.
	count := make([]int32, n+1)
	for _, p := range f.pids {
		count[p+1]++
	}
	for i := range n {
		count[i+1] += count[i]
	}
	around := make([][2]int32, len(f.pids))
	fill := slices.Clone(count[:n])
	for i := range len(f.offsets) - 1 {
		loop := f.pids[f.offsets[i]:f.offsets[i+1]]
		for k, p := range loop {
			around[fill[p]] = [2]int32{loop[(k+len(loop)-1)%len(loop)], loop[(k+1)%len(loop)]}
			fill[p]++
		}
	}
	for p := range n {
		sides := around[count[p]:count[p+1]]
		if len(sides) == 0 {
			continue
		}
		// The search below is quadratic; the general normals take a hub of this many faces in their stride.
		if len(sides) > 512 {
			return false
		}
		// Walk both ways from the first face, taking each face met off the list.
		left := slices.Clone(sides[1:])
		for _, at := range sides[0] {
			for {
				i := slices.IndexFunc(left, func(s [2]int32) bool { return s[0] == at || s[1] == at })
				if i < 0 {
					break
				}
				s := left[i]
				left = slices.Delete(left, i, i+1)
				if slices.ContainsFunc(left, func(s [2]int32) bool { return s[0] == at || s[1] == at }) {
					return false
				}
				at = s[0] + s[1] - at
			}
		}
		if len(left) > 0 {
			return false
		}
	}
	return true
}

// subdivCatmull subdivides sm, whose places posID gives and whose polygons are faces, opts.Levels times with OpenSubdiv's Catmull-Clark rules and splits the quads into triangles along their shorter diagonal. A crease of c is OpenSubdiv's sharpness 10c², as Blender takes it, and 1 never softens. It returns the new vertices' places and, when marks or smoothing need them, the creases on their edges.
func subdivCatmull(sm *authormeshchair.SeamMesh, posID []uint32, creases subdivEdgeMarks, faces polyFaces, opts SubdivOptions) ([]uint32, subdivEdgeMarks, error) {
	coords, pCount := BuildPosCoords(sm.Positions, posID)
	m := subdiv.Mesh{NumVerts: pCount, FaceOffsets: faces.offsets, CornerVerts: faces.pids}
	keys := make([][2]uint32, 0, len(creases))
	for e, se := range creases {
		if se.crease > 0 || !se.mark.IsZero() {
			keys = append(keys, e)
		}
	}
	slices.SortFunc(keys, compareEdgeKey)
	for _, e := range keys {
		m.Edges = append(m.Edges, [2]int32{int32(e[0]), int32(e[1])})
		m.EdgeSharpness = append(m.EdgeSharpness, subdiv.Sharpness(creases[e].crease))
	}
	u, err := subdiv.Refine(m, subdiv.Options{Levels: opts.Levels, Limit: opts.Limit, Quality: subdivQuality, PinBoundaries: opts.PinBoundaries})
	if err != nil {
		return nil, nil, fmt.Errorf("subdiv: %w", err)
	}
	coords = u.Positions(coords)

	n := len(sm.Positions)
	layout := &u.Layout
	if n != pCount || slices.ContainsFunc(faces.verts, func(v int32) bool { return int(posID[v]) != int(v) }) {
		layout = u.Split(faces.verts, n)
	}
	if !opts.KeepNormals {
		sm.Normals = nil
	}
	interpolateAttributes(sm, layout)

	at := make([]uint32, layout.NumVerts)
	copy(at, posID)
	if layout == &u.Layout {
		for v := range at {
			at[v] = uint32(v)
		}
	} else {
		for c, v := range layout.Corners {
			at[v] = uint32(u.Corners[c])
		}
	}
	sm.Positions = make([]math3d.Vec3, layout.NumVerts)
	parallelRanges(layout.NumVerts, func(lo, hi int) {
		for v := lo; v < hi; v++ {
			p := &coords[at[v]]
			sm.Positions[v] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		}
	})
	quads := layout.Corners
	sm.Tris = make([][3]uint32, len(quads)/2)
	parallelRanges(len(quads)/4, func(lo, hi int) {
		for q := lo; q < hi; q++ {
			a, b, c, d := uint32(quads[4*q]), uint32(quads[4*q+1]), uint32(quads[4*q+2]), uint32(quads[4*q+3])
			if authormeshchair.Vec3DistSq64(sm.Positions[a], sm.Positions[c]) <= authormeshchair.Vec3DistSq64(sm.Positions[b], sm.Positions[d]) {
				sm.Tris[2*q], sm.Tris[2*q+1] = [3]uint32{a, b, c}, [3]uint32{a, c, d}
			} else {
				sm.Tris[2*q], sm.Tris[2*q+1] = [3]uint32{a, b, d}, [3]uint32{b, c, d}
			}
		}
	})

	next := make(subdivEdgeMarks)
	if len(opts.Marks) > 0 || opts.SmoothIterations > 0 {
		for i, e := range keys {
			path := u.EdgePath(int32(i))
			for k := range len(path) - 1 {
				next[authormeshchair.U32EdgeKey(uint32(path[k]), uint32(path[k+1]))] = creases[e]
			}
		}
	}
	return at, next, nil
}

// interpolateAttributes carries sm's attributes but its positions onto the vertices of l, each the plain average of the ends of the edge or the corners of the face it divides, level by level.
func interpolateAttributes(sm *authormeshchair.SeamMesh, l *subdiv.Layout) {
	if len(sm.Normals) > 0 {
		sm.Normals = subdiv.Interpolate(l, sm.Normals, func(ns []math3d.Vec3, of []int32) math3d.Vec3 {
			var x, y, z float64
			for _, v := range of {
				x, y, z = x+float64(ns[v].X), y+float64(ns[v].Y), z+float64(ns[v].Z)
			}
			if l := math.Sqrt(x*x + y*y + z*z); l > 1e-12 {
				return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
			}
			return math3d.Vec3{Y: 1}
		})
	}
	mean2 := func(vs []math3d.Vec2, of []int32) math3d.Vec2 {
		var x, y float64
		for _, v := range of {
			x, y = x+float64(vs[v].X), y+float64(vs[v].Y)
		}
		k := float64(len(of))
		return math3d.Vec2{X: float32(x / k), Y: float32(y / k)}
	}
	if len(sm.Uvs) > 0 {
		sm.Uvs = subdiv.Interpolate(l, sm.Uvs, mean2)
	}
	if len(sm.Uv2s) > 0 {
		sm.Uv2s = subdiv.Interpolate(l, sm.Uv2s, mean2)
	}
	if len(sm.Colors) > 0 {
		sm.Colors = subdiv.Interpolate(l, sm.Colors, func(cs []core.Color, of []int32) core.Color {
			var out uint32
			for shift := 0; shift < 32; shift += 8 {
				sum := 0.0
				for _, v := range of {
					sum += float64(uint32(cs[v]) >> shift & 0xff)
				}
				out |= uint32(math.Round(sum/float64(len(of)))) << shift
			}
			return core.Color(out)
		})
	}
	mean4 := func(vs []math3d.Vec4, of []int32) math3d.Vec4 {
		var x, y, z, w float64
		for _, v := range of {
			x, y, z, w = x+float64(vs[v].X), y+float64(vs[v].Y), z+float64(vs[v].Z), w+float64(vs[v].W)
		}
		k := float64(len(of))
		return math3d.Vec4{X: float32(x / k), Y: float32(y / k), Z: float32(z / k), W: float32(w / k)}
	}
	if len(sm.LinearColors) > 0 {
		sm.LinearColors = subdiv.Interpolate(l, sm.LinearColors, mean4)
	}
	if len(sm.VertexColors) > 0 {
		sm.VertexColors = subdiv.Interpolate(l, sm.VertexColors, mean4)
	}
	// Tangents are computed anew from the subdivided surface.
	sm.Tangents = nil
	if sm.Skin != nil {
		type bone struct {
			joints  [4]uint16
			weights math3d.Vec4
		}
		in := make([]bone, len(sm.Skin.Joints))
		for i := range in {
			in[i] = bone{sm.Skin.Joints[i], sm.Skin.Weights[i]}
		}
		out := subdiv.Interpolate(l, in, func(bs []bone, of []int32) bone {
			var few scenemodel.PartSkin
			src := make([]uint32, len(of))
			for i, v := range of {
				src[i] = uint32(i)
				few.Joints, few.Weights = append(few.Joints, bs[v].joints), append(few.Weights, bs[v].weights)
			}
			j, w := authorcore.BlendSkinWeights(&few, src)
			return bone{j, w}
		})
		skin := &scenemodel.PartSkin{Joints: make([][4]uint16, len(out)), Weights: make([]math3d.Vec4, len(out))}
		for i, b := range out {
			skin.Joints[i], skin.Weights[i] = b.joints, b.weights
		}
		sm.Skin = skin
	}
}

// smoothNormalsAt gives every vertex the area-weighted mean normal of the triangles around its place, as ComputeWeightedNormals does where nothing splits it.
func smoothNormalsAt(sm *authormeshchair.SeamMesh, posID []uint32) {
	places := 0
	for _, p := range posID {
		places = max(places, int(p)+1)
	}
	sum := make([][3]float64, places)
	for _, t := range sm.Tris {
		a, b, c := sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]]
		ux, uy, uz := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y), float64(b.Z)-float64(a.Z)
		vx, vy, vz := float64(c.X)-float64(a.X), float64(c.Y)-float64(a.Y), float64(c.Z)-float64(a.Z)
		x, y, z := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
		for _, v := range t {
			s := &sum[posID[v]]
			s[0], s[1], s[2] = s[0]+x, s[1]+y, s[2]+z
		}
	}
	sm.Normals = make([]math3d.Vec3, len(sm.Positions))
	parallelRanges(len(sm.Normals), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			s := &sum[posID[i]]
			if l := math.Sqrt(s[0]*s[0] + s[1]*s[1] + s[2]*s[2]); l > 0 {
				sm.Normals[i] = math3d.Vec3{X: float32(s[0] / l), Y: float32(s[1] / l), Z: float32(s[2] / l)}
			} else {
				sm.Normals[i] = math3d.Vec3{Y: 1}
			}
		}
	})
}

// parallelRanges splits [0, n) among the cores; each call must write only its own outputs.
func parallelRanges(n int, f func(lo, hi int)) {
	workers := min(runtime.GOMAXPROCS(0), n/4096+1)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() { f(n*w/workers, n*(w+1)/workers) })
	}
	wg.Wait()
}
