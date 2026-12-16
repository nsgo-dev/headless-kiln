package author

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

// mskfMirrorListCap bounds the vertices MeshSkinMirrorReport.NoMirror lists; the counts stay exact.
const mskfMirrorListCap = 32

// mskfCentreSymmetryEpsilon is how far a centre-line vertex's weight on a joint may differ from its weight on the joint's partner before the vertex is rewritten.
const mskfCentreSymmetryEpsilon = 1e-6

// MeshSkinMirrorReport describes a FixMeshSkinGLBBytes run with Mirror set.
type MeshSkinMirrorReport struct {
	Mirror    string  `json:"mirror"`
	Tolerance float64 `json:"mirrorTolerance"`
	// Pairs lists the left and right joints whose weights swap, per skin, in the skin's joint order of the left joint.
	Pairs []anim.MirrorPair `json:"mirrorPairs,omitempty"`
	// Source counts the vertices on the source side, kept as they were.
	Source int `json:"sourceVertices"`
	// Exact counts target vertices whose mirrored position lies within the tolerance of a source vertex, which they copy.
	Exact int `json:"exactMirrors"`
	// Nearest counts target vertices with no exact mirror, interpolated from the nearest point of the source side's surface.
	Nearest int `json:"nearestMirrors"`
	// Missing counts target vertices whose mesh has nothing on the source side or the centre line to copy from, kept as they were.
	Missing int `json:"missingMirrors"`
	// Centre counts centre-line vertices rewritten to weigh each joint as its partner; already symmetric ones are kept.
	Centre int `json:"centreVertices"`
	// NoMirror lists the first target vertices without an exact mirror, nearest and missing alike.
	NoMirror []MirrorVertex `json:"noMirror,omitempty"`
}

// MirrorVertex is a target vertex with no exact mirror.
type MirrorVertex struct {
	Mesh      int        `json:"mesh"`
	Primitive int        `json:"primitive"`
	Vertex    int        `json:"vertex"`
	Position  [3]float64 `json:"position"`
	// Distance is from its mirrored position to the source surface point it was interpolated from, -1 when it was kept.
	Distance float64 `json:"distance"`
}

// mskfMirrorPrim holds one skinned primitive of the mesh being mirrored.
type mskfMirrorPrim struct {
	index      int
	jAcc, wAcc int
	pos        [][3]float64
	joints     [][4]uint32
	weights    [][4]float64
	side       []int8 // 1 source, -1 target, 0 centre line
	rewrite    []bool
	outJoints  [][4]uint16
	outWeights [][4]float32
}

type mskfVertRef struct{ prim, vert int }

// mskfMirrorGLBBytes is FixMeshSkinGLBBytes with opts.Mirror set: Blender's Symmetrize of vertex groups with X-Mirror, falling back to the nearest source surface point where the mesh is not exactly symmetric.
func mskfMirrorGLBBytes(in []byte, opts MeshSkinFixOptions) ([]byte, MeshSkinFixReport, error) {
	fail := func(err error) ([]byte, MeshSkinFixReport, error) {
		return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix -mirror: %w", err)
	}
	g, rawJSON, err := mskfUnpackGLB(in)
	if err != nil {
		return fail(err)
	}
	var view mskfDocView
	if err := json.Unmarshal(rawJSON, &view); err != nil {
		return fail(fmt.Errorf("decode glTF JSON: %w", err))
	}
	var bufferViews, accessors, meshes, buffers []map[string]any
	for _, f := range []struct {
		key string
		dst *[]map[string]any
	}{{"bufferViews", &bufferViews}, {"accessors", &accessors}, {"meshes", &meshes}, {"buffers", &buffers}} {
		if raw, ok := g.doc[f.key]; ok && len(raw) > 0 && string(raw) != "null" {
			if err := json.Unmarshal(raw, f.dst); err != nil {
				return fail(fmt.Errorf("decode %s: %w", f.key, err))
			}
		}
	}

	mr := &MeshSkinMirrorReport{Mirror: opts.Mirror, Tolerance: opts.MirrorTolerance}
	rep := MeshSkinFixReport{MaxInfluences: opts.MaxInfluences, MeshSkinMirrorReport: mr}
	sign := 1.0
	if opts.Mirror == "-x" {
		sign = -1
	}
	partnersBySkin := map[int][]int{}
	origBin := g.bin
	bin := slices.Clone(origBin)
	modified := false

	for mIdx, mesh := range view.Meshes {
		var prims []*mskfMirrorPrim
		for pIdx, prim := range mesh.Primitives {
			jAcc, hasJ := prim.Attributes["JOINTS_0"]
			wAcc, hasW := prim.Attributes["WEIGHTS_0"]
			if !hasJ || !hasW {
				continue
			}
			joints, okJ := mskfReadJoints(&view, origBin, jAcc)
			weights, okW := mskfReadWeights(&view, origBin, wAcc)
			if !okJ || !okW || len(joints) != len(weights) {
				return fail(fmt.Errorf("mesh %d primitive %d has invalid JOINTS_0/WEIGHTS_0 accessors", mIdx, pIdx))
			}
			if len(joints) == 0 {
				continue
			}
			pAcc, ok := prim.Attributes["POSITION"]
			pos, okP := mskfReadPositions(&view, origBin, pAcc)
			if !ok || !okP || len(pos) != len(joints) {
				return fail(fmt.Errorf("mesh %d primitive %d needs float VEC3 POSITION with one entry per skinned vertex", mIdx, pIdx))
			}
			prims = append(prims, &mskfMirrorPrim{index: pIdx, jAcc: jAcc, wAcc: wAcc, pos: pos, joints: joints, weights: weights})
		}
		if len(prims) == 0 {
			continue
		}
		skin := mskfMeshSkin(&view, mIdx)
		if skin < 0 {
			return fail(fmt.Errorf("mesh %d is skinned but no node binds it to a skin, so its joints have no names to pair", mIdx))
		}
		partner, ok := partnersBySkin[skin]
		if !ok {
			names := make([]string, len(view.Skins[skin].Joints))
			for k, n := range view.Skins[skin].Joints {
				if n >= 0 && n < len(view.Nodes) {
					names[k] = view.Nodes[n].Name
				}
			}
			var pairs []anim.MirrorPair
			partner, pairs = anim.MirrorJointPartners(names)
			partnersBySkin[skin] = partner
			mr.Pairs = append(mr.Pairs, pairs...)
		}
		mskfMirrorMesh(mIdx, prims, &view, origBin, partner, sign, opts, &rep)
		modified = true

		for _, p := range prims {
			rep.SkinnedPrimitives++
			rep.SkinnedVertices += len(p.pos)
			jIdx, err := mskfAppendJoints(&view, origBin, &bin, &bufferViews, &accessors, p)
			if err != nil {
				return fail(fmt.Errorf("mesh %d primitive %d: %w", mIdx, p.index, err))
			}
			wIdx := mskfAppendWeights(&view, origBin, &bin, &bufferViews, &accessors, p)
			if mIdx < len(meshes) {
				if rawPrims, ok := meshes[mIdx]["primitives"].([]any); ok && p.index < len(rawPrims) {
					if pMap, ok := rawPrims[p.index].(map[string]any); ok {
						if attrs, ok := pMap["attributes"].(map[string]any); ok {
							attrs["JOINTS_0"] = jIdx
							attrs["WEIGHTS_0"] = wIdx
						}
					}
				}
			}
		}
	}

	if modified {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		g.bin = bin
		g.hasBin = true
		if len(buffers) == 0 {
			buffers = []map[string]any{{}}
		}
		if buffers[0] == nil {
			buffers[0] = map[string]any{}
		}
		buffers[0]["byteLength"] = len(bin)
		for _, f := range []struct {
			key string
			v   []map[string]any
		}{{"buffers", buffers}, {"bufferViews", bufferViews}, {"accessors", accessors}, {"meshes", meshes}} {
			enc, err := json.Marshal(f.v)
			if err != nil {
				return fail(fmt.Errorf("marshal %s: %w", f.key, err))
			}
			g.doc[f.key] = enc
		}
	}
	out, err := mskfPackGLB(g)
	if err != nil {
		return fail(err)
	}
	return out, rep, nil
}

// mskfMeshSkin returns the skin of the first node that binds mesh, or the only skin when no node does, or -1.
func mskfMeshSkin(view *mskfDocView, mesh int) int {
	for _, nd := range view.Nodes {
		if nd.Mesh != nil && *nd.Mesh == mesh && nd.Skin != nil && *nd.Skin >= 0 && *nd.Skin < len(view.Skins) {
			return *nd.Skin
		}
	}
	if len(view.Skins) == 1 {
		return 0
	}
	return -1
}

// mskfMirrorMesh decides the new weights of the target and centre-line vertices of one mesh's skinned primitives, filling each primitive's rewrite, outJoints and outWeights.
func mskfMirrorMesh(mIdx int, prims []*mskfMirrorPrim, view *mskfDocView, bin []byte, partner []int, sign float64, opts MeshSkinFixOptions, rep *MeshSkinFixReport) {
	mr := rep.MeshSkinMirrorReport
	tol := opts.MirrorTolerance
	swap := func(j uint32) uint32 {
		if int(j) < len(partner) {
			return uint32(partner[j])
		}
		return j
	}
	// Influences as joint -> weight; resolved holds what interpolation samples: the source as it is and the centre line once symmetric.
	resolved := make([][]map[uint32]float64, len(prims))
	grid := map[[3]int64][]mskfVertRef{}
	cell := func(p [3]float64) [3]int64 {
		return [3]int64{int64(math.Floor(p[0] / tol)), int64(math.Floor(p[1] / tol)), int64(math.Floor(p[2] / tol))}
	}
	for pi, p := range prims {
		n := len(p.pos)
		p.side = make([]int8, n)
		p.rewrite = make([]bool, n)
		p.outJoints = make([][4]uint16, n)
		p.outWeights = make([][4]float32, n)
		resolved[pi] = make([]map[uint32]float64, n)
		for v := range n {
			x := sign * p.pos[v][0]
			infl := mskfInfluences(p.joints[v], p.weights[v])
			switch {
			case x > tol:
				p.side[v] = 1
				mr.Source++
				k := cell(p.pos[v])
				grid[k] = append(grid[k], mskfVertRef{pi, v})
			case x < -tol:
				p.side[v] = -1
			default:
				sym := map[uint32]float64{}
				symmetric := true
				for j, w := range infl {
					o := swap(j)
					if math.Abs(w-infl[o]) > mskfCentreSymmetryEpsilon {
						symmetric = false
					}
					sym[j] += w / 2
					sym[o] += w / 2
				}
				if !symmetric {
					infl = sym
					p.rewrite[v] = true
					mr.Centre++
				}
			}
			resolved[pi][v] = infl
		}
	}

	// Triangles whose corners all lie on the source side or the centre line carry the source surface.
	var tris [][3]mskfVertRef
	for pi, p := range prims {
		for _, t := range mskfPrimTriangles(view, bin, mIdx, p.index, len(p.pos)) {
			if p.side[t[0]] >= 0 && p.side[t[1]] >= 0 && p.side[t[2]] >= 0 && (p.side[t[0]] > 0 || p.side[t[1]] > 0 || p.side[t[2]] > 0) {
				tris = append(tris, [3]mskfVertRef{{pi, t[0]}, {pi, t[1]}, {pi, t[2]}})
			}
		}
	}

	scratch := MeshSkinFixReport{}
	for pi, p := range prims {
		for v := range p.pos {
			if p.side[v] != -1 {
				continue
			}
			q := p.pos[v]
			q[0] = -q[0]
			var infl map[uint32]float64
			if ref, ok := mskfExactMirror(grid, prims, q, tol, cell); ok {
				mr.Exact++
				infl = resolved[ref.prim][ref.vert]
			} else {
				var dist float64
				infl, dist, ok = mskfNearestSurface(prims, resolved, tris, q)
				if ok {
					mr.Nearest++
				} else {
					mr.Missing++
					dist = -1
				}
				if len(mr.NoMirror) < mskfMirrorListCap {
					mr.NoMirror = append(mr.NoMirror, MirrorVertex{Mesh: mIdx, Primitive: p.index, Vertex: v, Position: p.pos[v], Distance: dist})
				}
				if !ok {
					continue
				}
			}
			swapped := make(map[uint32]float64, len(infl))
			for j, w := range infl {
				swapped[swap(j)] += w
			}
			resolved[pi][v] = swapped
			p.rewrite[v] = true
		}
	}

	for pi, p := range prims {
		for v := range p.pos {
			if !p.rewrite[v] {
				continue
			}
			j4, w4 := mskfTopFour(resolved[pi][v])
			fallback := uint32(opts.FallbackJoint)
			if int(fallback) >= len(partner) {
				fallback = 0
			}
			p.outJoints[v], p.outWeights[v] = mskfFixVertex(j4, w4, len(partner), fallback, opts, &scratch)
		}
	}
	rep.PrunedWeights += scratch.PrunedWeights
	rep.MaxWeightErrorAfter = math.Max(rep.MaxWeightErrorAfter, scratch.MaxWeightErrorAfter)
}

// mskfInfluences sums a vertex's positive, finite weights per joint.
func mskfInfluences(j [4]uint32, w [4]float64) map[uint32]float64 {
	m := map[uint32]float64{}
	for k := range 4 {
		if w[k] > 0 && !math.IsInf(w[k], 0) {
			m[j[k]] += w[k]
		}
	}
	return m
}

// mskfTopFour returns the four heaviest influences, ties to the lower joint, as the slots mskfFixVertex takes.
func mskfTopFour(m map[uint32]float64) ([4]uint32, [4]float64) {
	keys := make([]uint32, 0, len(m))
	for j := range m {
		keys = append(keys, j)
	}
	slices.SortFunc(keys, func(a, b uint32) int {
		if m[a] != m[b] {
			if m[a] > m[b] {
				return -1
			}
			return 1
		}
		return int(a) - int(b)
	})
	var j4 [4]uint32
	var w4 [4]float64
	for k := 0; k < 4 && k < len(keys); k++ {
		j4[k], w4[k] = keys[k], m[keys[k]]
	}
	return j4, w4
}

// mskfExactMirror returns the source vertex nearest q within tol, ties to the first in primitive and vertex order.
func mskfExactMirror(grid map[[3]int64][]mskfVertRef, prims []*mskfMirrorPrim, q [3]float64, tol float64, cell func([3]float64) [3]int64) (mskfVertRef, bool) {
	c := cell(q)
	best, bestD := mskfVertRef{}, math.Inf(1)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, r := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
					d := mskfDist(prims[r.prim].pos[r.vert], q)
					if d <= tol && (d < bestD || d == bestD && (r.prim < best.prim || r.prim == best.prim && r.vert < best.vert)) {
						best, bestD = r, d
					}
				}
			}
		}
	}
	return best, !math.IsInf(bestD, 1)
}

// mskfNearestSurface interpolates the influences at the point of the source surface nearest q by its barycentric coordinates, or at the nearest source vertex when the source has no triangles, and returns the distance to that point.
func mskfNearestSurface(prims []*mskfMirrorPrim, resolved [][]map[uint32]float64, tris [][3]mskfVertRef, q [3]float64) (map[uint32]float64, float64, bool) {
	if len(tris) > 0 {
		bestD, bestT, bestB := math.Inf(1), 0, [3]float64{}
		for ti, t := range tris {
			pt, b := mskfClosestOnTriangle(q, prims[t[0].prim].pos[t[0].vert], prims[t[1].prim].pos[t[1].vert], prims[t[2].prim].pos[t[2].vert])
			if d := mskfDist(pt, q); d < bestD {
				bestD, bestT, bestB = d, ti, b
			}
		}
		out := map[uint32]float64{}
		for k, r := range tris[bestT] {
			for j, w := range resolved[r.prim][r.vert] {
				out[j] += w * bestB[k]
			}
		}
		return out, bestD, true
	}
	bestD, best := math.Inf(1), mskfVertRef{-1, -1}
	for pi, p := range prims {
		for v := range p.pos {
			if p.side[v] < 0 {
				continue
			}
			if d := mskfDist(p.pos[v], q); d < bestD {
				bestD, best = d, mskfVertRef{pi, v}
			}
		}
	}
	if best.prim < 0 {
		return nil, 0, false
	}
	return resolved[best.prim][best.vert], bestD, true
}

func mskfDist(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// mskfClosestOnTriangle returns the point of triangle abc nearest p and its barycentric weights (Ericson, Real-Time Collision Detection 5.1.5).
func mskfClosestOnTriangle(p, a, b, c [3]float64) ([3]float64, [3]float64) {
	sub := func(u, v [3]float64) [3]float64 { return [3]float64{u[0] - v[0], u[1] - v[1], u[2] - v[2]} }
	dot := func(u, v [3]float64) float64 { return u[0]*v[0] + u[1]*v[1] + u[2]*v[2] }
	at := func(bc [3]float64) ([3]float64, [3]float64) {
		var pt [3]float64
		for i := range 3 {
			pt[i] = a[i]*bc[0] + b[i]*bc[1] + c[i]*bc[2]
		}
		return pt, bc
	}
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return at([3]float64{1, 0, 0})
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return at([3]float64{0, 1, 0})
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return at([3]float64{1 - v, v, 0})
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return at([3]float64{0, 0, 1})
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return at([3]float64{1 - w, 0, w})
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return at([3]float64{0, 1 - w, w})
	}
	denom := va + vb + vc
	if denom == 0 {
		// Degenerate triangle: its first corner stands in.
		return at([3]float64{1, 0, 0})
	}
	v, w := vb/denom, vc/denom
	return at([3]float64{1 - v - w, v, w})
}

// mskfReadPositions reads a float VEC3 accessor.
func mskfReadPositions(doc *mskfDocView, bin []byte, accIdx int) ([][3]float64, bool) {
	if accIdx < 0 || accIdx >= len(doc.Accessors) {
		return nil, false
	}
	acc := doc.Accessors[accIdx]
	if acc.Type != "VEC3" || acc.ComponentType != mskfCompFloat {
		return nil, false
	}
	buf, off, stride, count, ok := mskfAccessorSlice(doc, bin, accIdx, 12)
	if !ok {
		return nil, false
	}
	out := make([][3]float64, count)
	for i := range count {
		base := off + i*stride
		for k := range 3 {
			out[i][k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[base+k*4:])))
		}
	}
	return out, true
}

// mskfPrimTriangles lists a triangle-list primitive's triangles as vertex indices, none for other modes or unreadable indices.
func mskfPrimTriangles(doc *mskfDocView, bin []byte, mIdx, pIdx, vertCount int) [][3]int {
	prim := doc.Meshes[mIdx].Primitives[pIdx]
	if prim.Mode != nil && *prim.Mode != 4 {
		return nil
	}
	var idx []int
	if prim.Indices == nil {
		for i := range vertCount {
			idx = append(idx, i)
		}
	} else {
		a := *prim.Indices
		if a < 0 || a >= len(doc.Accessors) || doc.Accessors[a].Type != "SCALAR" {
			return nil
		}
		size := map[int]int{mskfCompUByte: 1, mskfCompUShort: 2, mskfCompUInt: 4}[doc.Accessors[a].ComponentType]
		if size == 0 {
			return nil
		}
		buf, off, stride, count, ok := mskfAccessorSlice(doc, bin, a, size)
		if !ok {
			return nil
		}
		for i := range count {
			base := off + i*stride
			switch size {
			case 1:
				idx = append(idx, int(buf[base]))
			case 2:
				idx = append(idx, int(binary.LittleEndian.Uint16(buf[base:])))
			default:
				idx = append(idx, int(binary.LittleEndian.Uint32(buf[base:])))
			}
		}
	}
	var tris [][3]int
	for i := 0; i+2 < len(idx); i += 3 {
		t := [3]int{idx[i], idx[i+1], idx[i+2]}
		if t[0] < vertCount && t[1] < vertCount && t[2] < vertCount {
			tris = append(tris, t)
		}
	}
	return tris
}

// mskfCopyElements packs an accessor's elements tightly, byte for byte.
func mskfCopyElements(doc *mskfDocView, bin []byte, accIdx, elemSize int) []byte {
	buf, off, stride, count, _ := mskfAccessorSlice(doc, bin, accIdx, elemSize)
	out := make([]byte, count*elemSize)
	for i := range count {
		copy(out[i*elemSize:(i+1)*elemSize], buf[off+i*stride:])
	}
	return out
}

func mskfCompSize(compType int) int {
	switch compType {
	case mskfCompUByte:
		return 1
	case mskfCompUShort:
		return 2
	}
	return 4
}

// mskfAppendAccessor appends data as a new buffer view and VEC4 accessor and returns the accessor's index.
func mskfAppendAccessor(bin *[]byte, bufferViews, accessors *[]map[string]any, data []byte, compType, count int, normalized bool) int {
	for len(*bin)%4 != 0 {
		*bin = append(*bin, 0)
	}
	off := len(*bin)
	*bin = append(*bin, data...)
	*bufferViews = append(*bufferViews, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": len(data)})
	acc := map[string]any{"bufferView": len(*bufferViews) - 1, "componentType": compType, "count": count, "type": "VEC4"}
	if normalized {
		acc["normalized"] = true
	}
	*accessors = append(*accessors, acc)
	return len(*accessors) - 1
}

// mskfAppendJoints writes p's joints in the original component type, the kept vertices' bytes unchanged.
func mskfAppendJoints(doc *mskfDocView, bin []byte, out *[]byte, bufferViews, accessors *[]map[string]any, p *mskfMirrorPrim) (int, error) {
	ct := doc.Accessors[p.jAcc].ComponentType
	cs := mskfCompSize(ct)
	data := mskfCopyElements(doc, bin, p.jAcc, 4*cs)
	for v, rw := range p.rewrite {
		if !rw {
			continue
		}
		for k, j := range p.outJoints[v] {
			at := v*4*cs + k*cs
			switch ct {
			case mskfCompUByte:
				if j > math.MaxUint8 {
					return 0, fmt.Errorf("joint %d does not fit the UNSIGNED_BYTE JOINTS_0 accessor", j)
				}
				data[at] = byte(j)
			case mskfCompUShort:
				binary.LittleEndian.PutUint16(data[at:], j)
			default:
				binary.LittleEndian.PutUint32(data[at:], uint32(j))
			}
		}
	}
	return mskfAppendAccessor(out, bufferViews, accessors, data, ct, len(p.pos), false), nil
}

// mskfAppendWeights writes p's weights in the original component type, the kept vertices' bytes unchanged; normalized integer weights of rewritten vertices sum to exactly the type's maximum.
func mskfAppendWeights(doc *mskfDocView, bin []byte, out *[]byte, bufferViews, accessors *[]map[string]any, p *mskfMirrorPrim) int {
	acc := doc.Accessors[p.wAcc]
	ct := acc.ComponentType
	cs := mskfCompSize(ct)
	data := mskfCopyElements(doc, bin, p.wAcc, 4*cs)
	for v, rw := range p.rewrite {
		if !rw {
			continue
		}
		w := p.outWeights[v]
		switch ct {
		case mskfCompFloat:
			for k := range 4 {
				binary.LittleEndian.PutUint32(data[v*16+k*4:], math.Float32bits(w[k]))
			}
		default:
			q := mskfQuantize(w, map[int]int{mskfCompUByte: math.MaxUint8, mskfCompUShort: math.MaxUint16}[ct])
			for k := range 4 {
				if ct == mskfCompUByte {
					data[v*4+k] = byte(q[k])
				} else {
					binary.LittleEndian.PutUint16(data[v*8+k*2:], uint16(q[k]))
				}
			}
		}
	}
	return mskfAppendAccessor(out, bufferViews, accessors, data, ct, len(p.pos), acc.Normalized)
}

// mskfQuantize rounds weights summing to 1 to integers summing to maxV, giving the remainder to the largest fractions, ties to the earlier slot.
func mskfQuantize(w [4]float32, maxV int) [4]int {
	var q [4]int
	var frac [4]float64
	sum := 0
	for k := range 4 {
		x := float64(w[k]) * float64(maxV)
		q[k] = int(math.Floor(x))
		frac[k] = x - float64(q[k])
		sum += q[k]
	}
	order := []int{0, 1, 2, 3}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case frac[a] > frac[b]:
			return -1
		case frac[a] < frac[b]:
			return 1
		}
		return 0
	})
	for i := 0; sum < maxV && i < 4; i++ {
		if w[order[i]] > 0 {
			q[order[i]]++
			sum++
		}
	}
	return q
}
