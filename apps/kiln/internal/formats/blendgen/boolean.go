package blendgen

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Boolean modifier's operation, flag bits and material modes as Blender saves them.
const (
	booleanIntersect  = 0
	booleanUnion      = 1
	booleanDifference = 2

	booleanCollection = 4

	booleanTransfer = 1

	booleanFloat    = 0
	booleanManifold = 2
)

// BooleanSolver is the solver whose treatment of attributes a Boolean follows; the cut itself is Exact's for each.
type BooleanSolver int

const (
	// BooleanExact gives an operand's vertex the values of the joined vertex at its index in its own mesh and interpolates the corners of cut faces.
	BooleanExact BooleanSolver = iota
	// BooleanFloat keeps each vertex's own values, and in BooleanJoined, as in the Mesh Boolean node, gives the corners of every face that is cut no values.
	BooleanFloat
	// BooleanManifold keeps each vertex's own values and gives a piece of an edge between two new vertices none of its edge's values.
	BooleanManifold
)

// maxBooleanCorners is how many face corners the cuts of one Boolean go through at most. Each operand is cut against all that came before it, so an operand counts the corners up to and including its own. A cut through half as many takes about half a minute and 4 GB.
const maxBooleanCorners = 1 << 23

// BooleanWork adds up the face corners the cuts of one Boolean go through as its operands are added.
type BooleanWork struct{ corners, cuts int }

// Add adds a mesh of corners face corners, named what in the error it returns when the cuts would go through more than maxBooleanCorners.
func (w *BooleanWork) Add(what string, corners int) error {
	first := w.corners == 0
	w.corners += corners
	if !first {
		w.cuts += w.corners
	}
	if n := max(w.corners, w.cuts); n > maxBooleanCorners {
		return fmt.Errorf("%s brings its cuts to %d face corners, and kiln cuts through at most %d", what, n, maxBooleanCorners)
	}
	return nil
}

// Boolean is Blender's Boolean modifier: the mesh cut by, joined with or intersected with its operand objects, the modifier's object or every object of its collection and its child collections, each with its own modifiers when md.Evaluate evaluates them. Every solver cuts as Exact does, the operands one after another: each face that is kept, whole or in part, stays one face of the result, a part with a hole split into faces without one, and the vertices where the operands cross are added, a face that is not flat crossing along the diagonals Blender cuts it along. A kept face keeps its source face's attributes and material, and its corners take the source face's corner values (UV maps, colour and other float attributes) interpolated at their positions by mean value coordinates; a vertex keeps its vertex's attributes and weights, as an operand's vertex does at its index in the joined mesh, as Blender's Exact solver does, where Float's and Manifold's keep their own, and a new vertex has none. The operands' material slots follow the mesh's, those it lacks added after it: Index Based gives an operand face the object's slot that holds its material and, where none does, keeps its slot index within the object's slots, 0 past them, and Transfer gives it its material's slot. The meshes must be closed and not intersect themselves; Blender's own order of vertices and faces is not kept, and a face with a hole may be split along other edges than Blender's.
func Boolean(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	val := md.Value
	var operands []*blend.Object
	if val.Int("flag")&booleanCollection != 0 {
		for _, x := range md.Collections["collection"] {
			if x.Mesh == nil {
				return nil, fmt.Errorf("the collection holds %q, which is not a mesh, so Blender does not evaluate the modifier", x.Name)
			}
			if x != o {
				operands = append(operands, x)
			}
		}
	} else if x := md.Objects["object"]; x != nil && x.Mesh != nil && x != o {
		operands = append(operands, x)
	}
	if len(operands) == 0 || m.Faces() == 0 {
		return m, nil
	}
	var op cadcore.BooleanOp
	switch val.Int("operation") {
	case booleanIntersect:
		op = cadcore.BoolIntersect
	case booleanUnion:
		op = cadcore.BoolUnion
	case booleanDifference:
		op = cadcore.BoolSubtract
	default:
		return nil, fmt.Errorf("operation %d is not evaluated", val.Int("operation"))
	}
	inv, ok := o.World.Inverse()
	if !ok {
		return nil, errors.New("the object's transform has no inverse")
	}
	transfer := val.Int("material_mode") == booleanTransfer
	// slots are the object's material slots and mats the mesh's materials, the operands' that it lacks added after them. The two differ where a slot is linked to the object.
	slots := o.SlotMaterials(m.Materials)
	mats := slices.Clone(m.Materials)
	for len(mats) < len(slots) {
		mats = append(mats, nil)
	}
	groups := m.VertexGroups
	if len(groups) == 0 {
		groups = o.VertexGroups
	}
	// joined holds the mesh and the operands one after another; starts the index of each one's first vertex and face in it.
	joined := m
	starts := [][2]int{{0, 0}}
	var work BooleanWork
	if err := work.Add("the mesh", len(m.CornerVerts)); err != nil {
		return nil, err
	}
	for _, x := range operands {
		b := x.Mesh
		if md.Evaluate != nil {
			if e := md.Evaluate(x); e != nil {
				b = e
			}
		}
		if b == nil || b.Faces() == 0 {
			continue
		}
		if err := work.Add(fmt.Sprintf("the operand %q", x.Name), len(b.CornerVerts)); err != nil {
			return nil, err
		}
		bslots := x.SlotMaterials(b.Materials)
		// slot is where each of the operand's slots goes: for Transfer to the mesh's place of its material, for Index Based to the object's slot that holds its material, or is empty as it is, and to its own index where none does.
		slot := make([]int32, len(bslots))
		for i, mt := range bslots {
			if mt != nil && !slices.Contains(mats, mt) {
				mats = append(mats, mt)
			}
			j := slices.Index(mats, mt)
			if !transfer {
				if j = slices.Index(slots, mt); j < 0 && i < len(slots) {
					j = i
				}
			}
			slot[i] = int32(max(j, 0))
		}
		bm := *b
		bm.MaterialIndex = make([]int32, b.Faces())
		for f := range bm.MaterialIndex {
			var k int32
			if f < len(b.MaterialIndex) {
				k = b.MaterialIndex[f]
			}
			switch {
			case k >= 0 && int(k) < len(slot):
				bm.MaterialIndex[f] = slot[k]
			case !transfer && k >= 0 && int(k) < len(slots):
				bm.MaterialIndex[f] = k
			}
		}
		bgroups := b.VertexGroups
		if len(bgroups) == 0 {
			bgroups = x.VertexGroups
		}
		starts = append(starts, [2]int{len(joined.Positions), joined.Faces()})
		joined = joined.Join(&bm, inv.Mul(x.World), groups, bgroups)
		groups = joined.VertexGroups
	}
	if len(starts) == 1 {
		return m, nil
	}
	starts = append(starts, [2]int{len(joined.Positions), joined.Faces()})
	solver := BooleanExact
	switch val.Int("solver") {
	case booleanFloat:
		solver = BooleanFloat
	case booleanManifold:
		solver = BooleanManifold
	}
	out, err := booleanJoined(joined, starts, op, solver, false, md.Differs)
	if err != nil {
		return nil, err
	}
	out.Materials = mats
	return out, nil
}

// BooleanJoined is the Boolean of the meshes joined holds one after another, the first vertex and face of each at starts, which ends with joined's vertex and face counts: the first cut by, joined with or intersected with each of the others in turn by op, as Boolean describes, its attributes carried as solver's are. differs, when set, takes what it reports of the cut (skinCut).
func BooleanJoined(joined *blend.Mesh, starts [][2]int, op cadcore.BooleanOp, solver BooleanSolver, differs func(detail string)) (*blend.Mesh, error) {
	return booleanJoined(joined, starts, op, solver, solver == BooleanFloat, differs)
}

// booleanJoined is BooleanJoined, the corners of the faces it cuts left without values when clearCut is set.
func booleanJoined(joined *blend.Mesh, starts [][2]int, op cadcore.BooleanOp, solver BooleanSolver, clearCut bool, differs func(detail string)) (*blend.Mesh, error) {
	pos := make([]vec3, len(joined.Positions))
	for i, p := range joined.Positions {
		pos[i] = f64(p)
	}
	lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range pos {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
		}
	}
	tol := 1e-6 * max(len3(sub3(hi, lo)), 1e-12)
	// The edges of joined's faces, along which the cut keeps the vertices it adds.
	var segs []cadcore.BVHTri
	for f := range joined.Faces() {
		a, b := joined.Face(f)
		for c := a; c < b; c++ {
			n := c + 1
			if n == b {
				n = a
			}
			p, q := cadVec(pos[joined.CornerVerts[c]]), cadVec(pos[joined.CornerVerts[n]])
			bb := cadcore.EmptyBBox()
			bb.Expand(p)
			bb.Expand(q)
			segs = append(segs, cadcore.BVHTri{V: [3]cadcore.Vec3{p, q, q}, Bounds: bb})
		}
	}
	// Each operand goes to the engine as a mesh of its own whose faces name their face in joined, a face that is not flat cut into the triangles Blender cuts it into.
	meshes := make([]*cadcore.PolyMesh, len(starts)-1)
	for k := range meshes {
		pm := cadcore.NewPolyMesh()
		v0, v1 := starts[k][0], starts[k+1][0]
		for _, p := range pos[v0:v1] {
			pm.AddVert(cadcore.Vec3{X: p[0], Y: p[1], Z: p[2]})
		}
		for f := starts[k][1]; f < starts[k+1][1]; f++ {
			a, b := joined.Face(f)
			if b-a < 3 {
				continue
			}
			add := func(cs ...int32) {
				vs := make([]int, len(cs))
				for i, c := range cs {
					vs[i] = int(joined.CornerVerts[c]) - v0
				}
				pm.Faces = append(pm.Faces, cadcore.Face{Verts: vs, Material: strconv.Itoa(f)})
			}
			if b-a == 3 || flatFace(joined, pos, f, tol) {
				cs := make([]int32, b-a)
				for i := range cs {
					cs[i] = int32(a + i)
				}
				add(cs...)
				continue
			}
			for _, t := range joined.Triangles(f) {
				add(t[0], t[1], t[2])
			}
		}
		meshes[k] = pm
	}
	edges := cadcore.NewTriBVH(segs)
	// The operands cut one after another, as Blender's do, each cut's faces merged before the next so that the engine gets a mesh without cracks.
	res := meshes[0]
	for _, b := range meshes[1:] {
		r, err := cadcore.Boolean(res, b, op)
		if err != nil {
			return nil, err
		}
		if res, err = mergeResult(r, segs, edges, tol); err != nil {
			return nil, err
		}
	}
	return booleanMesh(joined, pos, starts, res, tol, solver, clearCut, differs)
}

// mergeResult is res, the engine's result, whose faces name their source faces by number, with each source face's parts that share edges merged into faces without holes, less the vertices the engine adds only where its triangles' diagonals cross a flat face: those on none of segs, the edges of the source faces as triangles of no width, which edges finds by position, whose neighbours lie on a straight line in every face around them. Where a diagonal folds a face that is not flat the line bends there, and the vertex stays. The faces come in the order of their source faces.
func mergeResult(res *cadcore.PolyMesh, segs []cadcore.BVHTri, edges *cadcore.TriBVH, tol float64) (*cadcore.PolyMesh, error) {
	parts := map[int][][]int{}
	var sources []int
	for _, f := range res.Faces {
		src, err := strconv.Atoi(f.Material)
		if err != nil {
			return nil, fmt.Errorf("the boolean lost the source of a face: %w", err)
		}
		if _, ok := parts[src]; !ok {
			sources = append(sources, src)
		}
		parts[src] = append(parts[src], slices.Clone(f.Verts))
	}
	slices.Sort(sources)
	rv := func(v int) vec3 { p := res.Verts[v]; return vec3{p.X, p.Y, p.Z} }
	merged := make([][][]int, len(sources))
	bent := map[int]bool{}
	for i, src := range sources {
		merged[i] = mergeParts(parts[src])
		for _, loop := range merged[i] {
			for k, v := range loop {
				p, n := rv(loop[(k+len(loop)-1)%len(loop)]), rv(loop[(k+1)%len(loop)])
				if !onSegment(rv(v), p, n, tol) {
					bent[v] = true
				}
			}
		}
	}
	keep := map[int]bool{}
	var near []int
	kept := func(v int) bool {
		if bent[v] {
			return true
		}
		k, ok := keep[v]
		if !ok {
			p := rv(v)
			// onSegment allows a point tol off the segment and tol past its ends.
			near = edges.QueryPoint(cadVec(p), 3*tol, near[:0])
			for _, i := range near {
				if k = onSegment(p, vec(segs[i].V[0]), vec(segs[i].V[1]), tol); k {
					break
				}
			}
			keep[v] = k
		}
		return k
	}
	out := &cadcore.PolyMesh{Verts: res.Verts}
	for i, src := range sources {
		for _, loop := range merged[i] {
			if loop = slices.DeleteFunc(loop, func(v int) bool { return !kept(v) }); len(loop) >= 3 {
				out.Faces = append(out.Faces, cadcore.Face{Verts: loop, Material: strconv.Itoa(src)})
			}
		}
	}
	return out, nil
}

func cadVec(p vec3) cadcore.Vec3 { return cadcore.Vec3{X: p[0], Y: p[1], Z: p[2]} }

func vec(p cadcore.Vec3) vec3 { return vec3{p.X, p.Y, p.Z} }

// booleanMesh is joined made into the faces of res, mergeResult's mesh, their vertices, edges, faces and corners taking joined's attributes as Boolean describes for solver.
func booleanMesh(joined *blend.Mesh, pos []vec3, starts [][2]int, res *cadcore.PolyMesh, tol float64, solver BooleanSolver, clearCut bool, differs func(detail string)) (*blend.Mesh, error) {
	byIndex := solver == BooleanExact
	rv := func(v int) vec3 { p := res.Verts[v]; return vec3{p.X, p.Y, p.Z} }
	// Output vertices in the order the faces first use them, each with the joined vertex at its place on its first face's source face, if any.
	index := make([]int32, len(res.Verts))
	for i := range index {
		index[i] = -1
	}
	var d blend.Derived
	d.Positions = [][3]float32{}
	var faceSrc []int32
	for _, f := range res.Faces {
		src, _ := strconv.Atoi(f.Material)
		a, b := joined.Face(src)
		corners := joined.CornerVerts[a:b]
		d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
		faceSrc = append(faceSrc, int32(src))
		for _, v := range f.Verts {
			if index[v] < 0 {
				index[v] = int32(len(d.Positions))
				p := rv(v)
				d.Positions = append(d.Positions, f32(p))
				from := int32(-1)
				for _, c := range corners {
					if len3(sub3(pos[c], p)) <= tol {
						from = c
						break
					}
				}
				// An operand's vertex takes the values the joined mesh has at its index in its own mesh, as Blender's do.
				for k := len(starts) - 2; byIndex && k > 0 && from >= 0; k-- {
					if int(from) >= starts[k][0] {
						from -= int32(starts[k][0])
						break
					}
				}
				d.Verts = append(d.Verts, from)
			}
			d.CornerVerts = append(d.CornerVerts, index[v])
		}
	}
	d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
	d.FaceSource = faceSrc

	// Corners: the source face's corner nearest in weight, whose values interpolate later.
	weights := make([][]float64, len(d.CornerVerts))
	d.CornerSource = make([]int32, len(d.CornerVerts))
	for f := range faceSrc {
		a, b := joined.Face(int(faceSrc[f]))
		ring := make([]vec3, b-a)
		for i, v := range joined.CornerVerts[a:b] {
			ring[i] = pos[v]
		}
		for c := d.FaceOffsets[f]; c < d.FaceOffsets[f+1]; c++ {
			w := meanValueWeights(ring, f64(d.Positions[d.CornerVerts[c]]))
			weights[c] = w
			best := 0
			for i := range w {
				if w[i] > w[best] {
					best = i
				}
			}
			d.CornerSource[c] = int32(a + best)
		}
	}

	// Edges: each face's edges in the order the faces first use them, one lying along an edge of its face's source face taking that edge.
	if joined.Edges != nil {
		jEdge := make(map[[2]int32]int32, len(joined.Edges))
		for i, e := range joined.Edges {
			jEdge[blend.EdgeKey(e[0], e[1])] = int32(i)
		}
		seen := map[[2]int32]int{}
		for f := range faceSrc {
			a, b := d.FaceOffsets[f], d.FaceOffsets[f+1]
			sa, sb := joined.Face(int(faceSrc[f]))
			src := joined.CornerVerts[sa:sb]
			for c := a; c < b; c++ {
				u, w := d.CornerVerts[c], d.CornerVerts[a+(c-a+1)%(b-a)]
				k := blend.EdgeKey(u, w)
				i, ok := seen[k]
				if !ok {
					i = len(d.Edges)
					seen[k] = i
					d.Edges = append(d.Edges, [2]int32{u, w})
					d.EdgeSource = append(d.EdgeSource, -1)
				}
				// The Manifold solver gives a piece of an edge between two new vertices none of its edge's values.
				if d.EdgeSource[i] >= 0 || solver == BooleanManifold && d.Verts[u] < 0 && d.Verts[w] < 0 {
					continue
				}
				pu, pw := f64(d.Positions[u]), f64(d.Positions[w])
				for j, s := range src {
					t := src[(j+1)%len(src)]
					if onSegment(pu, pos[s], pos[t], tol) && onSegment(pw, pos[s], pos[t], tol) {
						if e, ok := jEdge[blend.EdgeKey(s, t)]; ok {
							d.EdgeSource[i] = e
						}
						break
					}
				}
			}
		}
	}
	out := joined.Derive(d)
	interpolateCorners(out, joined, d.FaceOffsets, faceSrc, weights)
	if !skinCut(out, joined, d.FaceOffsets, faceSrc, weights, pos, tol) && differs != nil {
		differs("the armature moves what it cuts by different weights along the cut; kiln cuts in rest pose and the skin moves the cut, where Blender cuts the posed mesh at each frame, so the cut is approximate")
	}
	if clearCut {
		clearCutCorners(out, joined, d.FaceOffsets, faceSrc, d.Verts)
	}
	// The material_index attribute follows the slots the operands' faces moved to.
	for i := range out.Attributes {
		if a := &out.Attributes[i]; a.Name == "material_index" && a.Domain == "face" && a.Components == 1 && len(a.Values) == out.Faces() {
			for f := range a.Values {
				a.Values[f] = 0
				if f < len(out.MaterialIndex) {
					a.Values[f] = float32(out.MaterialIndex[f])
				}
			}
		}
	}
	return out, nil
}

// mergeParts joins the parts of one source face, loops of vertices, across the edges they share while the joined loop stays simple: two parts join when the edges they share run in one chain and the loop around both does not meet itself.
func mergeParts(loops [][]int) [][]int {
	type half struct{ a, b int }
	owner := map[half]int{}
	for i, l := range loops {
		for j, v := range l {
			owner[half{v, l[(j+1)%len(l)]}] = i
		}
	}
	alive := make([]bool, len(loops))
	for i := range alive {
		alive[i] = true
	}
	for changed := true; changed; {
		changed = false
		for i := range loops {
			for k := 0; alive[i] && k < len(loops[i]); k++ {
				l := loops[i]
				j, ok := owner[half{l[(k+1)%len(l)], l[k]}]
				if !ok || j == i || !alive[j] {
					continue
				}
				joined, ok := joinLoops(l, loops[j])
				if !ok {
					continue
				}
				loops[i], alive[j], changed = joined, false, true
				for n, v := range joined {
					owner[half{v, joined[(n+1)%len(joined)]}] = i
				}
				k = -1
			}
		}
	}
	var out [][]int
	for i, l := range loops {
		if alive[i] {
			out = append(out, l)
		}
	}
	return out
}

// joinLoops is the loop around p and q, which share edges wound opposite ways, when the shared edges run in one chain and the loop does not meet itself.
func joinLoops(p, q []int) ([]int, bool) {
	n := len(p)
	qNext := make(map[int]int, len(q))
	for i, v := range q {
		qNext[v] = q[(i+1)%len(q)]
	}
	shared := make([]bool, n)
	count := 0
	for i := range n {
		if qNext[p[(i+1)%n]] == p[i] {
			shared[i] = true
			count++
		}
	}
	if count == 0 || count == n {
		return nil, false
	}
	// The chain starts at the shared edge after an unshared one and must hold every shared edge.
	s := -1
	for i := range n {
		if shared[i] && !shared[(i+n-1)%n] {
			if s >= 0 {
				return nil, false
			}
			s = i
		}
	}
	e := (s + count) % n // the first unshared edge after the chain, starting at the chain's last vertex
	// p from the chain's end round to its start, then q from after the chain's start round to before its end.
	var out []int
	for i := e; ; i = (i + 1) % n {
		out = append(out, p[i])
		if i == s {
			break
		}
	}
	start, end := p[s], p[e]
	qi := slices.Index(q, start)
	if qi < 0 {
		return nil, false
	}
	for i, k := (qi+1)%len(q), 0; q[i] != end; i, k = (i+1)%len(q), k+1 {
		if k == len(q) {
			return nil, false
		}
		out = append(out, q[i])
	}
	seen := make(map[int]bool, len(out))
	for _, v := range out {
		if seen[v] {
			return nil, false
		}
		seen[v] = true
	}
	return out, len(out) >= 3
}

// meanValueWeights are the mean value coordinates of point x in the polygon ring (Floater, "Mean value coordinates", 2003), with the angles signed about the ring's normal: a point on a corner takes it alone and a point on an edge its two ends by distance.
func meanValueWeights(ring []vec3, x vec3) []float64 {
	n := len(ring)
	w := make([]float64, n)
	var normal vec3
	for i, a := range ring {
		b := ring[(i+1)%n]
		normal = add3(normal, vec3{(a[1] - b[1]) * (a[2] + b[2]), (a[2] - b[2]) * (a[0] + b[0]), (a[0] - b[0]) * (a[1] + b[1])})
	}
	normal = norm3(normal)
	d := make([]vec3, n)
	r := make([]float64, n)
	scale := 0.0
	for i, p := range ring {
		d[i] = sub3(p, x)
		r[i] = len3(d[i])
		scale = max(scale, r[i])
	}
	eps := 1e-9 * max(scale, 1e-30)
	for i := range n {
		if r[i] <= eps {
			w[i] = 1
			return w
		}
	}
	half := make([]float64, n)
	for i := range n {
		j := (i + 1) % n
		cr := cross3(d[i], d[j])
		sin, cos := dot3(cr, normal), dot3(d[i], d[j])
		if math.Abs(sin) <= 1e-9*r[i]*r[j] && cos < 0 {
			// x lies on the edge from corner i to j.
			w[i], w[j] = r[j]/(r[i]+r[j]), r[i]/(r[i]+r[j])
			return w
		}
		half[i] = math.Tan(math.Atan2(sin, cos) / 2)
	}
	sum := 0.0
	for i := range n {
		w[i] = (half[(i+n-1)%n] + half[i]) / r[i]
		sum += w[i]
	}
	if sum == 0 || math.IsNaN(sum) {
		clear(w)
		w[0] = 1
		return w
	}
	for i := range w {
		w[i] /= sum
	}
	return w
}

// onSegment reports whether p lies on the segment from a to b, within tol.
func onSegment(p, a, b vec3, tol float64) bool {
	ab := sub3(b, a)
	l2 := dot3(ab, ab)
	if l2 == 0 {
		return len3(sub3(p, a)) <= tol
	}
	t := dot3(sub3(p, a), ab) / l2
	if t < -tol/math.Sqrt(l2) || t > 1+tol/math.Sqrt(l2) {
		return false
	}
	return len3(sub3(p, add3(a, scale3(ab, t)))) <= tol
}

// interpolateCorners sets the float corner values of out, joined's derived mesh, to its source faces' corner values weighted by weights: its UV maps, corner colours and float corner attributes.
func interpolateCorners(out, joined *blend.Mesh, offsets, faceSrc []int32, weights [][]float64) {
	mix := func(c int, comps int, get func(src int, k int) float64, set func(k int, v float64)) {
		f := faceOf(offsets, int32(c))
		a, _ := joined.Face(int(faceSrc[f]))
		for k := range comps {
			s := 0.0
			for i, w := range weights[c] {
				if w != 0 {
					s += w * get(a+i, k)
				}
			}
			set(k, s)
		}
	}
	for u := range out.UVs {
		src, dst := joined.UVs[u].Data, out.UVs[u].Data
		for c := range dst {
			mix(c, 2, func(i, k int) float64 { return float64(src[i][k]) }, func(k int, v float64) { dst[c][k] = float32(v) })
		}
	}
	for i := range out.Colors {
		if !out.Colors[i].Corner {
			continue
		}
		src, dst := joined.Colors[i].Data, out.Colors[i].Data
		for c := range dst {
			mix(c, 4, func(i, k int) float64 { return float64(src[i][k]) }, func(k int, v float64) { dst[c][k] = float32(v) })
		}
	}
	for i := range out.Attributes {
		a := &out.Attributes[i]
		switch a.Type {
		case "float", "float2", "float3", "float_color", "byte_color":
		default:
			continue
		}
		if a.Domain != "corner" || len(a.Values) == 0 {
			continue
		}
		src, n := joined.Attributes[i].Values, a.Components
		for c := range len(a.Values) / n {
			mix(c, n, func(i, k int) float64 { return float64(src[i*n+k]) }, func(k int, v float64) { a.Values[c*n+k] = float32(v) })
		}
	}
}

// skinCut sets the weights out, joined's derived mesh, has in the blend.SkinGroups by where each vertex comes from: a corner of one of its source faces takes that vertex's, and one the cut makes those of the first of its source faces that has any there, its corners' weighted by weights, the corners' of out. It reports whether each vertex the cut makes moves alike by every face it lies on, so that cutting before the skin moves the meshes is as good as after.
func skinCut(out, joined *blend.Mesh, offsets, faceSrc []int32, weights [][]float64, pos []vec3, tol float64) bool {
	n := len(joined.VertexGroups)
	skins := make([]bool, n)
	for g, name := range joined.VertexGroups {
		skins[g] = strings.HasPrefix(name, blend.SkinGroup)
	}
	if !slices.Contains(skins, true) || len(joined.Weights) == 0 {
		return true
	}
	// add adds the skin weights of joined's vertex v to row, times by.
	add := func(row []blend.Weight, v int32, by float64) []blend.Weight {
		if int(v) >= len(joined.Weights) {
			return row
		}
		for _, w := range joined.Weights[v] {
			if w.Group < 0 || w.Group >= n || !skins[w.Group] || w.Weight <= 0 {
				continue
			}
			w.Weight = float32(by * float64(w.Weight))
			if i := slices.IndexFunc(row, func(x blend.Weight) bool { return x.Group == w.Group }); i >= 0 {
				row[i].Weight += w.Weight
			} else {
				row = append(row, w)
			}
		}
		return row
	}
	// moves reports whether the skin moves what is weighed by row, the group blend.SkinGroup alone holding what it does not.
	moves := func(row []blend.Weight) bool {
		return slices.ContainsFunc(row, func(w blend.Weight) bool { return joined.VertexGroups[w.Group] != blend.SkinGroup })
	}
	// within reports whether no group moves what is weighed by a more than what is weighed by b.
	within := func(a, b []blend.Weight) bool {
		return !slices.ContainsFunc(a, func(w blend.Weight) bool {
			other := float32(0)
			if i := slices.IndexFunc(b, func(x blend.Weight) bool { return x.Group == w.Group }); i >= 0 {
				other = b[i].Weight
			}
			return joined.VertexGroups[w.Group] != blend.SkinGroup && w.Weight-other > 1e-3
		})
	}
	alike := func(a, b []blend.Weight) bool { return within(a, b) && within(b, a) }
	const (
		still = iota + 1
		moved
		own
	)
	type vertex struct {
		row  []blend.Weight
		from int
		even bool
	}
	vs := make([]vertex, len(out.Positions))
	var at []blend.Weight
	for f := range faceSrc {
		a, b := joined.Face(int(faceSrc[f]))
		corners := joined.CornerVerts[a:b]
		for c := offsets[f]; c < offsets[f+1]; c++ {
			v := out.CornerVerts[c]
			x := &vs[v]
			if x.from == own {
				continue
			}
			p := f64(out.Positions[v])
			if i := slices.IndexFunc(corners, func(s int32) bool { return len3(sub3(pos[s], p)) <= tol }); i >= 0 {
				x.row, x.from, x.even = add(nil, corners[i], 1), own, true
				continue
			}
			sum := 0.0
			for _, w := range weights[c] {
				sum += max(w, 0)
			}
			var row []blend.Weight
			for i, w := range weights[c] {
				if w > 0 {
					row = add(row, corners[i], w/sum)
				}
			}
			even := x.from == 0 || x.even && alike(row, x.row)
			for i, w := range weights[c] {
				if even && w > 1e-6 {
					at = add(at[:0], corners[i], 1)
					even = alike(at, row)
				}
			}
			from := still
			if moves(row) {
				from = moved
			}
			if from > x.from {
				x.row, x.from = row, from
			}
			x.even = even
		}
	}
	if out.Weights == nil {
		out.Weights = make([][]blend.Weight, len(vs))
	}
	even := true
	for v, x := range vs {
		even = even && (x.from == 0 || x.even)
		out.Weights[v] = append(slices.DeleteFunc(out.Weights[v], func(w blend.Weight) bool { return w.Group >= 0 && w.Group < n && skins[w.Group] }), x.row...)
	}
	return even
}

// clearCutCorners gives the corners of each face of out that is not its source face of joined whole, the same vertices in the same order, no values in any corner attribute, as the Mesh Boolean node's Float solver does; verts are the joined vertices out's come from.
func clearCutCorners(out, joined *blend.Mesh, offsets, faceSrc, verts []int32) {
	var cut []int32
	for f := range faceSrc {
		a, b := offsets[f], offsets[f+1]
		sa, sb := joined.Face(int(faceSrc[f]))
		whole := int(b-a) == sb-sa
		if whole {
			src := joined.CornerVerts[sa:sb]
			k := slices.Index(src, verts[out.CornerVerts[a]])
			for i := a; whole && i < b; i++ {
				whole = k >= 0 && verts[out.CornerVerts[i]] == src[(k+int(i-a))%len(src)]
			}
		}
		for c := a; !whole && c < b; c++ {
			cut = append(cut, c)
		}
	}
	for _, uv := range out.UVs {
		for _, c := range cut {
			uv.Data[c] = [2]float32{}
		}
	}
	for _, col := range out.Colors {
		for _, c := range cut {
			if col.Corner {
				col.Data[c] = [4]float32{}
			}
		}
	}
	for _, a := range out.Attributes {
		if a.Domain != "corner" || len(a.Values) == 0 {
			continue
		}
		for _, c := range cut {
			clear(a.Values[int(c)*a.Components : int(c+1)*a.Components])
		}
	}
}

// faceOf is the face whose corners, by offsets, hold corner c.
func faceOf(offsets []int32, c int32) int {
	i, found := slices.BinarySearch(offsets, c)
	if found {
		return i
	}
	return i - 1
}

// flatFace reports whether face f of m, its corners at pos, lies within tol of one plane.
func flatFace(m *blend.Mesh, pos []vec3, f int, tol float64) bool {
	a, b := m.Face(f)
	var n, c vec3
	for i := a; i < b; i++ {
		p, q := pos[m.CornerVerts[i]], pos[m.CornerVerts[a+(i-a+1)%(b-a)]]
		n = add3(n, vec3{(p[1] - q[1]) * (p[2] + q[2]), (p[2] - q[2]) * (p[0] + q[0]), (p[0] - q[0]) * (p[1] + q[1])})
		c = add3(c, p)
	}
	l := len3(n)
	if l == 0 {
		return true
	}
	n, c = scale3(n, 1/l), scale3(c, 1/float64(b-a))
	for i := a; i < b; i++ {
		if math.Abs(dot3(sub3(pos[m.CornerVerts[i]], c), n)) > tol {
			return false
		}
	}
	return true
}
