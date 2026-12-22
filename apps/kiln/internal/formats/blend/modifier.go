package blend

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Modifiers evaluate Blender modifiers on a mesh as Blender does, by Modifier.Kind: each takes the object, the mesh the modifiers before it made and the modifier, and returns the mesh it makes. Read leaves every modifier as it is; the importer runs them in stack order (sceneimport's blendModifiers).
//
// The ports keep Blender's element order and attribute handling where it shows in the result: positions and corner normals, UV maps, colour attributes, vertex group weights, shape keys, sharp edges and faces and material indices all follow the geometry.
var Modifiers = map[string]func(o *Object, m *Mesh, md Modifier) (*Mesh, error){
	"mirror":    Mirror,
	"array":     Array,
	"weld":      Weld,
	"edgesplit": EdgeSplit,
	"displace":  Displace,
}

// layout returns an empty mesh with m's attribute layers, which the modifiers fill element by element.
func (m *Mesh) layout() *Mesh {
	out := &Mesh{Name: m.Name, AutoSmooth: m.AutoSmooth, AutoSmoothAngle: m.AutoSmoothAngle, VertexGroups: m.VertexGroups, Materials: m.Materials, KeyAnim: m.KeyAnim, Value: m.Value, version: m.version}
	out.FaceOffsets = []int32{0}
	for _, uv := range m.UVs {
		out.UVs = append(out.UVs, UVMap{Name: uv.Name})
	}
	for _, c := range m.Colors {
		out.Colors = append(out.Colors, ColorAttribute{Name: c.Name, Corner: c.Corner})
	}
	for _, k := range m.ShapeKeys {
		k.Positions = nil
		out.ShapeKeys = append(out.ShapeKeys, k)
	}
	if m.Weights != nil {
		out.Weights = [][]Weight{}
	}
	if m.SharpEdges != nil {
		out.SharpEdges = []bool{}
	}
	if m.SharpFaces != nil {
		out.SharpFaces = []bool{}
	}
	if m.MaterialIndex != nil {
		out.MaterialIndex = []int32{}
	}
	if m.CustomNormals != nil {
		out.CustomNormals = [][3]float32{}
	}
	return out
}

// addVert appends vertex v of src at position p, with its weights, vertex colours and shape key positions moved by the same transform as its position (shape applies it to a shape key position).
func (m *Mesh) addVert(src *Mesh, v int, p [3]float32, shape func([3]float32) [3]float32) int32 {
	m.Positions = append(m.Positions, p)
	if m.Weights != nil {
		m.Weights = append(m.Weights, slices.Clone(src.Weights[v]))
	}
	for i := range m.Colors {
		if !m.Colors[i].Corner {
			m.Colors[i].Data = append(m.Colors[i].Data, src.Colors[i].Data[v])
		}
	}
	for i := range m.ShapeKeys {
		m.ShapeKeys[i].Positions = append(m.ShapeKeys[i].Positions, shape(src.ShapeKeys[i].Positions[v]))
	}
	return int32(len(m.Positions) - 1)
}

// addEdge appends edge e of src between vertices a and b.
func (m *Mesh) addEdge(src *Mesh, e int, a, b int32) {
	m.Edges = append(m.Edges, [2]int32{a, b})
	if m.SharpEdges != nil {
		m.SharpEdges = append(m.SharpEdges, e < len(src.SharpEdges) && src.SharpEdges[e])
	}
}

// addFace appends face f of src with corners taken from src's corners and placed on verts, one per corner.
func (m *Mesh) addFace(src *Mesh, f int, corners []int, verts []int32) {
	for k, c := range corners {
		m.addCorner(src, []int{c}, verts[k])
	}
	m.endFace(src, f)
}

// addCorner appends a corner on vertex v whose attributes are the average of src's corners cs, as Blender interpolates the corners a weld collapses into one.
func (m *Mesh) addCorner(src *Mesh, cs []int, v int32) {
	m.CornerVerts = append(m.CornerVerts, v)
	w := float32(1) / float32(len(cs))
	for i := range m.UVs {
		var uv [2]float32
		for _, c := range cs {
			uv[0] += src.UVs[i].Data[c][0] * w
			uv[1] += src.UVs[i].Data[c][1] * w
		}
		m.UVs[i].Data = append(m.UVs[i].Data, uv)
	}
	for i := range m.Colors {
		if m.Colors[i].Corner {
			var col [4]float32
			for _, c := range cs {
				for k := range 4 {
					col[k] += src.Colors[i].Data[c][k] * w
				}
			}
			m.Colors[i].Data = append(m.Colors[i].Data, col)
		}
	}
	if m.CustomNormals != nil {
		var n [3]float64
		for _, c := range cs {
			n = add3(n, f64(src.CustomNormals[c]))
		}
		m.CustomNormals = append(m.CustomNormals, f32(norm3(n)))
	}
}

// endFace closes the face whose corners were added last, with face f of src's attributes.
func (m *Mesh) endFace(src *Mesh, f int) {
	m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
	if m.SharpFaces != nil {
		m.SharpFaces = append(m.SharpFaces, src.SharpFaces[f])
	}
	if m.MaterialIndex != nil {
		m.MaterialIndex = append(m.MaterialIndex, src.MaterialIndex[f])
	}
}

// freeNormals returns m with any custom normals stored in fan space decoded to free ones, which survive the topology changes a modifier makes; Blender re-encodes them in the new fans, which gives the same normals.
func (m *Mesh) freeNormals() *Mesh {
	if m.CustomNormalData == nil {
		return m
	}
	c := *m
	c.CustomNormals = m.CornerNormals(m.version)
	c.CustomNormalData = nil
	return &c
}

// edgesOf returns m's edges, made from its faces when the file stored none.
func (m *Mesh) edgesOf() [][2]int32 {
	if m.Edges != nil {
		return m.Edges
	}
	seen := map[[2]int32]bool{}
	var out [][2]int32
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			u, v := m.CornerVerts[c], m.CornerVerts[a+(c-a+1)%(b-a)]
			k := [2]int32{min(u, v), max(u, v)}
			if !seen[k] {
				seen[k] = true
				out = append(out, [2]int32{u, v})
			}
		}
	}
	return out
}

// copyMesh appends all of src to m, each position moved by xf and each shape key position by shape; flip reverses each face's winding, keeping its first corner, as Blender's mirror does so quads split the same way on both sides.
func (m *Mesh) copyMesh(src *Mesh, xf, shape func([3]float32) [3]float32, flip bool) {
	base := int32(len(m.Positions))
	for v, p := range src.Positions {
		m.addVert(src, v, xf(p), shape)
	}
	for e, ed := range src.edgesOf() {
		m.addEdge(src, e, ed[0]+base, ed[1]+base)
	}
	for f := range src.Faces() {
		a, b := src.Face(f)
		corners := make([]int, 0, b-a)
		corners = append(corners, a)
		if flip {
			for c := b - 1; c > a; c-- {
				corners = append(corners, c)
			}
		} else {
			for c := a + 1; c < b; c++ {
				corners = append(corners, c)
			}
		}
		verts := make([]int32, len(corners))
		for k, c := range corners {
			verts[k] = src.CornerVerts[c] + base
		}
		m.addFace(src, f, corners, verts)
	}
}

// mergeVerts merges each vertex v with dest[v] >= 0 into vertex dest[v], as Blender's mesh_merge_verts does: the vertex keeps its target's data, or with mix the average of all merged into it; an edge left with one vertex goes and edges left the same are one; a face's corners left on one vertex become one corner with their attributes averaged, a face left with fewer than three corners goes and a face left on the same vertices as an earlier one is that face.
func (m *Mesh) mergeVerts(dest []int32, mix bool) *Mesh {
	out := m.layout()
	final := make([]int32, len(m.Positions))
	target := func(v int32) int32 {
		if dest[v] >= 0 {
			return dest[v]
		}
		return v
	}
	groups := map[int32][]int32{}
	if mix {
		for v := range m.Positions {
			if t := dest[v]; t >= 0 {
				groups[t] = append(groups[t], int32(v))
			}
		}
	}
	for v := range m.Positions {
		if dest[v] >= 0 && dest[v] != int32(v) {
			continue
		}
		final[v] = out.addVert(m, v, m.Positions[v], func(p [3]float32) [3]float32 { return p })
		if g := groups[int32(v)]; len(g) > 1 {
			out.mixVert(m, int(final[v]), g)
		}
	}
	for v := range m.Positions {
		final[v] = final[target(int32(v))]
	}
	seenEdge := map[[2]int32]bool{}
	for e, ed := range m.edgesOf() {
		a, b := final[ed[0]], final[ed[1]]
		k := [2]int32{min(a, b), max(a, b)}
		if a == b || seenEdge[k] {
			continue
		}
		seenEdge[k] = true
		out.addEdge(m, e, a, b)
	}
	seenFace := map[string]bool{}
	for f := range m.Faces() {
		a, b := m.Face(f)
		// Start at a corner that begins a run, so a run that wraps round the face's end stays one.
		start := a
		for c := a; c < b; c++ {
			prev := a + (c-a+b-a-1)%(b-a)
			if final[m.CornerVerts[c]] != final[m.CornerVerts[prev]] {
				start = c
				break
			}
		}
		var runs [][]int
		var verts []int32
		for k := 0; k < b-a; k++ {
			c := a + (start-a+k)%(b-a)
			v := final[m.CornerVerts[c]]
			if len(verts) > 0 && verts[len(verts)-1] == v {
				runs[len(runs)-1] = append(runs[len(runs)-1], c)
				continue
			}
			runs = append(runs, []int{c})
			verts = append(verts, v)
		}
		if len(verts) < 3 {
			continue
		}
		key := slices.Clone(verts)
		slices.Sort(key)
		k := fmt.Sprint(key)
		if seenFace[k] {
			continue
		}
		seenFace[k] = true
		// Keep the face's first corner first, wherever its run starts.
		first := slices.IndexFunc(runs, func(r []int) bool { return slices.Contains(r, a) })
		for i := range runs {
			r := runs[(first+i)%len(runs)]
			out.addCorner(m, r, verts[(first+i)%len(runs)])
		}
		out.endFace(m, f)
	}
	return out
}

// mixVert sets vertex v of m to the average of src's vertices g: position, weights, vertex colours and shape key positions.
func (m *Mesh) mixVert(src *Mesh, v int, g []int32) {
	w := float32(1) / float32(len(g))
	avg := func(get func(int32) [3]float32) [3]float32 {
		var p [3]float32
		for _, u := range g {
			q := get(u)
			p[0], p[1], p[2] = p[0]+q[0]*w, p[1]+q[1]*w, p[2]+q[2]*w
		}
		return p
	}
	m.Positions[v] = avg(func(u int32) [3]float32 { return src.Positions[u] })
	for i := range m.ShapeKeys {
		m.ShapeKeys[i].Positions[v] = avg(func(u int32) [3]float32 { return src.ShapeKeys[i].Positions[u] })
	}
	for i := range m.Colors {
		if m.Colors[i].Corner {
			continue
		}
		var col [4]float32
		for _, u := range g {
			for k := range 4 {
				col[k] += src.Colors[i].Data[u][k] * w
			}
		}
		m.Colors[i].Data[v] = col
	}
	if m.Weights != nil {
		sum := map[int]float32{}
		var order []int
		for _, u := range g {
			for _, x := range src.Weights[u] {
				if _, ok := sum[x.Group]; !ok {
					order = append(order, x.Group)
				}
				sum[x.Group] += x.Weight * w
			}
		}
		ws := make([]Weight, 0, len(order))
		for _, gi := range order {
			ws = append(ws, Weight{Group: gi, Weight: sum[gi]})
		}
		m.Weights[v] = ws
	}
}

// Mirror is Blender's mirror modifier (MOD_mirror.cc, mesh_mirror.cc): for each axis on, in X, Y, Z order, the mesh so far and a copy mirrored across the object's origin, or the mirror object's, with the copy's faces turned, its UVs flipped and offset and its vertex groups swapped left for right as asked, and, unless merging is off, each mirrored vertex within the merge distance of its original merged with it at their midpoint. Bisecting is not ported: a mirror that bisects is an error, which the importer reports.
func Mirror(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	const (
		mirrorU, mirrorV, axisX, vgroup, noMerge, bisect, udim = 1 << 1, 1 << 2, 1 << 3, 1 << 6, 1 << 7, 7 << 8, 1 << 14
	)
	if flag&bisect != 0 {
		return nil, fmt.Errorf("bisecting is not evaluated")
	}
	if flag&udim != 0 && flag&(mirrorU|mirrorV) != 0 {
		return nil, fmt.Errorf("flipping UVs per UDIM tile is not evaluated")
	}
	tol := float32(v.Float("tolerance"))
	correctOrder := v.Int("use_correct_order_on_merge") != 0
	uvOff, uvCopy := v.Floats("uv_offset"), v.Floats("uv_offset_copy")
	flipMap := groupFlipMap(o.groupNames(m))
	m = m.freeNormals()
	for axis := range 3 {
		if flag&(axisX<<axis) == 0 {
			continue
		}
		mtx := Identity()
		mtx[axis*5] = -1
		if ob := md.Objects["mirror_ob"]; ob != nil {
			if inv, ok := ob.World.Inverse(); ok {
				tmp := inv.Mul(o.World)
				if itmp, ok := tmp.Inverse(); ok {
					mtx = itmp.Mul(mtx).Mul(tmp)
				}
			}
		}
		n := len(m.Positions)
		out := m.layout()
		out.copyMesh(m, func(p [3]float32) [3]float32 { return p }, func(p [3]float32) [3]float32 { return p }, false)
		xf := func(p [3]float32) [3]float32 { return f32(mtx.Point(f64(p))) }
		out.copyMesh(m, xf, xf, true)
		// The copy's corners: mirror the free custom normals by the transform's inverse transpose.
		if out.CustomNormals != nil {
			for c := len(m.CornerVerts); c < len(out.CornerVerts); c++ {
				out.CustomNormals[c] = f32(mtx.Normal(f64(out.CustomNormals[c])))
			}
		}
		for i := range out.UVs {
			for c := len(m.CornerVerts); c < len(out.CornerVerts); c++ {
				uv := &out.UVs[i].Data[c]
				if flag&mirrorU != 0 {
					uv[0] = 1 - uv[0] + float32(at(uvOff, 0))
				}
				if flag&mirrorV != 0 {
					uv[1] = 1 - uv[1] + float32(at(uvOff, 1))
				}
				uv[0] += float32(at(uvCopy, 0))
				uv[1] += float32(at(uvCopy, 1))
			}
		}
		dest := make([]int32, 2*n)
		for i := range dest {
			dest[i] = -1
		}
		merged := 0
		if flag&noMerge == 0 {
			for i := range n {
				a, b := &out.Positions[i], &out.Positions[n+i]
				if dist2f(*a, *b) < tol*tol {
					mid := [3]float32{(a[0] + b[0]) * 0.5, (a[1] + b[1]) * 0.5, (a[2] + b[2]) * 0.5}
					*a, *b = mid, mid
					if correctOrder {
						dest[n+i] = int32(i)
					} else {
						dest[i] = int32(n + i)
					}
					merged++
				}
			}
		}
		if flag&vgroup != 0 && out.Weights != nil && flipMap != nil {
			for i := range n {
				w := &out.Weights[n+i]
				switch {
				case correctOrder && dest[n+i] >= 0:
					out.Weights[i] = flipMerged(out.Weights[i], flipMap)
				case !correctOrder && dest[i] >= 0:
					*w = flipMerged(*w, flipMap)
				default:
					for k := range *w {
						if g := (*w)[k].Group; g < len(flipMap) && flipMap[g] >= 0 {
							(*w)[k].Group = flipMap[g]
						}
					}
				}
			}
		}
		if merged > 0 {
			out = out.mergeVerts(dest, false)
		}
		m = out
	}
	return m, nil
}

// groupNames returns the vertex group names o's mesh m uses: the mesh's own from Blender 3.0 on, the object's before.
func (o *Object) groupNames(m *Mesh) []string {
	if len(m.VertexGroups) > 0 {
		return m.VertexGroups
	}
	return o.VertexGroups
}

// groupFlipMap maps each vertex group to the group of its other side's name, as Blender's BKE_object_defgroup_flip_map does, -1 for one without.
func groupFlipMap(names []string) []int {
	if len(names) == 0 {
		return nil
	}
	out := make([]int, len(names))
	for i := range out {
		out[i] = -1
	}
	for i, name := range names {
		if out[i] != -1 {
			continue
		}
		flip := FlipSideName(name)
		if flip == name {
			continue
		}
		if j := slices.Index(names, flip); j >= 0 {
			out[i], out[j] = j, i
		}
	}
	return out
}

// flipMerged gives a vertex on the mirror plane both sides' groups, each at the average of the two, as Blender's BKE_defvert_flip_merged does.
func flipMerged(ws []Weight, flipMap []int) []Weight {
	ws = slices.Clone(ws)
	for i := 0; i < len(ws); i++ {
		g := ws[i].Group
		if g >= len(flipMap) || flipMap[g] < 0 {
			continue
		}
		j := slices.IndexFunc(ws, func(x Weight) bool { return x.Group == flipMap[g] })
		if j < 0 {
			ws = append(ws, Weight{Group: flipMap[g]})
			j = len(ws) - 1
		}
		w := 0.5 * (ws[j].Weight + ws[i].Weight)
		ws[i].Weight, ws[j].Weight = w, w
	}
	return ws
}

// FlipSideName swaps the side a name says, as Blender's BLI_string_flip_side_name does: a separated l, r, L or R at the end or the start, or left or right (in any case) at the start or the end; a .### number suffix is kept.
func FlipSideName(name string) string {
	if len(name) < 3 {
		return name
	}
	number := ""
	if isDigit(name[len(name)-1]) {
		if i := strings.LastIndexByte(name, '.'); i >= 0 && i+1 < len(name) && isDigit(name[i+1]) {
			number, name = name[i:], name[:i]
		}
	}
	sep := func(c byte) bool { return c == '.' || c == ' ' || c == '-' || c == '_' }
	swap := map[byte]string{'l': "r", 'r': "l", 'L': "R", 'R': "L"}
	n := len(name)
	if n > 1 && sep(name[n-2]) {
		if s, ok := swap[name[n-1]]; ok {
			return name[:n-1] + s + number
		}
	}
	if n > 1 && sep(name[1]) {
		if s, ok := swap[name[0]]; ok {
			return s + name[1:] + number
		}
	}
	if n > 5 {
		lower := strings.ToLower(name)
		if i := strings.Index(lower, "right"); i == 0 || (i >= 0 && i == n-5) {
			rep := "left"
			if name[i] != 'r' {
				rep = "Left"
				if name[i+1] == 'I' {
					rep = "LEFT"
				}
			}
			return name[:i] + rep + name[i+5:] + number
		}
		if i := strings.Index(lower, "left"); i == 0 || (i >= 0 && i == n-4) {
			rep := "right"
			if name[i] != 'l' {
				rep = "Right"
				if name[i+1] == 'E' {
					rep = "RIGHT"
				}
			}
			return name[:i] + rep + name[i+4:] + number
		}
	}
	return name + number
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// Array is Blender's array modifier (MOD_array.cc) for a fixed count or a count fitting a length: copies of the mesh each moved by one more step of the offset, the sum of the constant offset, the relative offset times the mesh's size and the offset object's transform relative to the object, with UVs offset per copy and, with merging, each copy's vertices within the merge distance of the copy before's merged into them (the last's into the first's as well when asked). Start and end caps and fitting a curve are not ported and are errors, which the importer reports.
func Array(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	const (
		fitLength, fitCurve      = 1, 2
		offConst, offRel, offObj = 1, 2, 4
		merge, mergeFinal        = 1, 2
	)
	if md.Objects["start_cap"] != nil || md.Objects["end_cap"] != nil {
		return nil, fmt.Errorf("start and end caps are not evaluated")
	}
	fit := v.Int("fit_type")
	if fit == fitCurve {
		return nil, fmt.Errorf("fitting a curve is not evaluated")
	}
	m = m.freeNormals()
	offType, flags := v.Int("offset_type"), v.Int("flags")
	offset := Identity()
	if offType&offConst != 0 {
		c := v.Floats("offset")
		offset[12], offset[13], offset[14] = at(c, 0), at(c, 1), at(c, 2)
	}
	if offType&offRel != 0 && len(m.Positions) > 0 {
		lo, hi := m.Positions[0], m.Positions[0]
		for _, p := range m.Positions {
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			}
		}
		s := v.Floats("scale")
		for k := range 3 {
			offset[12+k] += float64(float32(at(s, k)) * (hi[k] - lo[k]))
		}
	}
	if ob := md.Objects["offset_ob"]; offType&offObj != 0 && ob != nil {
		inv, ok := o.World.Inverse()
		if !ok {
			inv = Identity()
		}
		offset = offset.Mul(inv).Mul(ob.World)
	}
	count := int(v.Int("count"))
	if fit == fitLength {
		count = 1
		if d := math.Sqrt(offset[12]*offset[12] + offset[13]*offset[13] + offset[14]*offset[14]); float32(d) > 1e-6 {
			count = int((float32(v.Float("length"))+1e-6)/float32(d) + 1)
		}
	}
	count = max(count, 1)
	if count*len(m.Positions) > 1<<26 {
		count = 1
	}
	scale := [3]float64{math.Hypot(math.Hypot(offset[0], offset[1]), offset[2]), math.Hypot(math.Hypot(offset[4], offset[5]), offset[6]), math.Hypot(math.Hypot(offset[8], offset[9]), offset[10])}
	hasScale := math.Abs(scale[0]-1) > 1e-6 || math.Abs(scale[1]-1) > 1e-6 || math.Abs(scale[2]-1) > 1e-6
	uvOff := v.Floats("uv_offset")
	n, nc := len(m.Positions), len(m.CornerVerts)
	out := m.layout()
	cur := Identity()
	for c := range count {
		if c > 0 {
			cur = cur.Mul(offset)
		}
		mc := cur
		xf := func(p [3]float32) [3]float32 { return f32(mc.Point(f64(p))) }
		out.copyMesh(m, xf, xf, false)
		if c > 0 && out.CustomNormals != nil {
			for k := c * nc; k < (c+1)*nc; k++ {
				out.CustomNormals[k] = f32(mc.Normal(f64(out.CustomNormals[k])))
			}
		}
		for i := range out.UVs {
			for k := c * nc; k < (c+1)*nc; k++ {
				out.UVs[i].Data[k][0] += float32(at(uvOff, 0)) * float32(c)
				out.UVs[i].Data[k][1] += float32(at(uvOff, 1)) * float32(c)
			}
		}
	}
	if flags&merge == 0 || count < 2 {
		return out, nil
	}
	dist := float32(v.Float("merge_dist"))
	full := make([]int32, len(out.Positions))
	for i := range full {
		full[i] = -1
	}
	for c := 1; c < count; c++ {
		if !hasScale && c >= 2 {
			// Mapping a copy to the one before is the mapping before moved by one copy.
			for k := range n {
				this, prev := c*n+k, (c-1)*n+k
				t := full[prev]
				if t != -1 {
					t += int32(n)
					for t != -1 && full[t] != -1 && full[t] != t {
						if dist2f(out.Positions[this], out.Positions[full[t]]) <= dist*dist {
							t = full[t]
						} else {
							t = -1
						}
					}
				}
				full[this] = t
			}
			continue
		}
		mapDoubles(full, out.Positions, (c-1)*n, n, c*n, n, dist)
	}
	if flags&mergeFinal != 0 {
		mapDoubles(full, out.Positions, (count-1)*n, n, 0, n, dist)
	}
	doubles := 0
	for i := range full {
		t := full[i]
		if t == -1 {
			continue
		}
		for full[t] != -1 && full[t] != t {
			t = full[t]
		}
		if int(t) == i {
			full[i] = -1
		} else {
			full[i] = t
			doubles++
		}
	}
	if doubles == 0 {
		return out, nil
	}
	return out.mergeVerts(full, false), nil
}

// mapDoubles maps each source vertex not mapped yet to the nearest target vertex within dist, following a target already mapped only while its own target stays within dist, as Blender's dm_mvert_map_doubles does (scanning vertices sorted by the sum of their coordinates).
func mapDoubles(full []int32, pos [][3]float32, targetStart, targetN, sourceStart, sourceN int, dist float32) {
	type sv struct {
		i   int
		sum float32
	}
	sorted := func(start, n int) []sv {
		out := make([]sv, n)
		for k := range n {
			p := pos[start+k]
			out[k] = sv{start + k, p[0] + p[1] + p[2]}
		}
		// qsort is not stable; ties keep index order here, which only matters for vertices on the same sum.
		slices.SortStableFunc(out, func(a, b sv) int { return cmp.Compare(a.sum, b.sum) })
		return out
	}
	targets, sources := sorted(targetStart, targetN), sorted(sourceStart, sourceN)
	dist3 := (float32(math.Sqrt(3)) + 0.00005) * dist
	low := 0
	done := false
	for _, s := range sources {
		if full[s.i] != -1 {
			continue
		}
		if done {
			full[s.i] = -1
			continue
		}
		for low < len(targets) && targets[low].sum < s.sum-dist3 {
			low++
		}
		if low >= len(targets) {
			full[s.i] = -1
			done = true
			continue
		}
		best := int32(-1)
		bestD := dist * dist
		for t := low; t < len(targets) && targets[t].sum <= s.sum+dist3; t++ {
			d := dist2f(pos[s.i], pos[targets[t].i])
			if d > bestD {
				continue
			}
			bestD = d
			best = int32(targets[t].i)
			for best != -1 && full[best] != -1 && full[best] != best {
				if dist2f(pos[s.i], pos[full[best]]) <= dist*dist {
					best = full[best]
				} else {
					best = -1
				}
			}
		}
		full[s.i] = best
	}
}

// Weld is Blender's weld modifier (MOD_weld.cc, mesh_merge_by_distance.cc) in its All mode: in vertex order, each vertex not merged yet takes every other one within the distance, and each merged vertex sits at the average of those merged into it, its attributes averaged too. The Connected mode and a vertex group limiting it are not ported and are errors, which the importer reports.
func Weld(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	if v.Int("mode") != 0 {
		return nil, fmt.Errorf("the Connected mode is not evaluated")
	}
	if v.String("defgrp_name") != "" {
		return nil, fmt.Errorf("limiting it to a vertex group is not evaluated")
	}
	m = m.freeNormals()
	dist := float32(v.Float("merge_dist"))
	dest := make([]int32, len(m.Positions))
	for i := range dest {
		dest[i] = -1
	}
	// A grid of cells the merge distance wide finds the neighbours.
	cell := float64(dist)
	if cell <= 0 {
		cell = 1e-9
	}
	key := func(p [3]float32) [3]int64 {
		return [3]int64{int64(math.Floor(float64(p[0]) / cell)), int64(math.Floor(float64(p[1]) / cell)), int64(math.Floor(float64(p[2]) / cell))}
	}
	grid := map[[3]int64][]int32{}
	for i, p := range m.Positions {
		k := key(p)
		grid[k] = append(grid[k], int32(i))
	}
	found := 0
	for i, p := range m.Positions {
		if dest[i] != -1 && dest[i] != int32(i) {
			continue
		}
		k := key(p)
		before := found
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, j := range grid[[3]int64{k[0] + dx, k[1] + dy, k[2] + dz}] {
						if int(j) != i && dest[j] == -1 && dist2f(p, m.Positions[j]) <= dist*dist {
							dest[j] = int32(i)
							found++
						}
					}
				}
			}
		}
		if found != before {
			dest[i] = int32(i)
		}
	}
	if found == 0 {
		return m, nil
	}
	return m.mergeVerts(dest, true), nil
}

// EdgeSplit is Blender's edge split modifier (MOD_edgesplit.cc): edges whose faces meet at more than the split angle, or marked sharp, as asked, are split, each vertex on them getting a copy per fan of faces the split edges separate. Boundary edges and edges of more than two faces split too.
func EdgeSplit(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	const fromAngle, fromFlag = 1 << 1, 1 << 2
	flags := v.Int("flags")
	angle := v.Float("split_angle")
	m = m.freeNormals()
	nf := m.Faces()
	faceN := make([][3]float64, nf)
	for f := range nf {
		a, b := m.Face(f)
		faceN[f] = m.faceNormal(a, b)
	}
	type edgeUse struct {
		face   int
		corner int
	}
	edges := m.edgesOf()
	index := map[[2]int32]int{}
	for e, ed := range edges {
		index[[2]int32{min(ed[0], ed[1]), max(ed[0], ed[1])}] = e
	}
	uses := make([][]edgeUse, len(edges))
	cornerEdge := make([]int, len(m.CornerVerts))
	for f := range nf {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			u, w := m.CornerVerts[c], m.CornerVerts[a+(c-a+1)%(b-a)]
			e := index[[2]int32{min(u, w), max(u, w)}]
			cornerEdge[c] = e
			uses[e] = append(uses[e], edgeUse{f, c})
		}
	}
	split := make([]bool, len(edges))
	for e, us := range uses {
		if len(us) != 2 {
			split[e] = len(us) > 2
			continue
		}
		if flags&fromFlag != 0 && e < len(m.SharpEdges) && m.SharpEdges[e] {
			split[e] = true
		}
		if flags&fromAngle != 0 {
			// Blender compares the cosine of the angle between the faces' normals.
			if float32(dot3(faceN[us[0].face], faceN[us[1].face])) < float32(math.Cos(angle)) {
				split[e] = true
			}
		}
	}
	// Corners round each vertex joined across edges that stay whole form its fans.
	parent := make([]int, len(m.CornerVerts))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	next := func(c int, f int) int {
		a, b := m.Face(f)
		return a + (c-a+1)%(b-a)
	}
	faceOf := make([]int, len(m.CornerVerts))
	for f := range nf {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			faceOf[c] = f
		}
	}
	for e, us := range uses {
		if split[e] || len(us) != 2 {
			continue
		}
		c0, c1 := us[0].corner, us[1].corner
		n0, n1 := next(c0, us[0].face), next(c1, us[1].face)
		// The corners on the edge's first vertex in each face, and on its second.
		if m.CornerVerts[c0] == m.CornerVerts[n1] {
			parent[find(c0)] = find(n1)
			parent[find(n0)] = find(c1)
		} else {
			parent[find(c0)] = find(c1)
			parent[find(n0)] = find(n1)
		}
	}
	out := m.layout()
	for i := range m.Positions {
		out.addVert(m, i, m.Positions[i], func(p [3]float32) [3]float32 { return p })
	}
	vertOf := map[int]int32{}
	owner := make([]int, len(m.Positions))
	for i := range owner {
		owner[i] = -1
	}
	corner := make([]int32, len(m.CornerVerts))
	for c, vv := range m.CornerVerts {
		r := find(c)
		if nv, ok := vertOf[r]; ok {
			corner[c] = nv
			continue
		}
		if owner[vv] == -1 {
			owner[vv] = r
			vertOf[r] = vv
		} else {
			vertOf[r] = out.addVert(m, int(vv), m.Positions[vv], func(p [3]float32) [3]float32 { return p })
		}
		corner[c] = vertOf[r]
	}
	seen := map[[2]int32]bool{}
	for f := range nf {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			u, w := corner[c], corner[next(c, f)]
			k := [2]int32{min(u, w), max(u, w)}
			if !seen[k] {
				seen[k] = true
				out.addEdge(m, cornerEdge[c], u, w)
			}
		}
	}
	for f := range nf {
		a, b := m.Face(f)
		cs := make([]int, 0, b-a)
		for c := a; c < b; c++ {
			cs = append(cs, c)
		}
		out.addFace(m, f, cs, corner[a:b])
	}
	return out, nil
}

// Displace is Blender's displace modifier (MOD_displace.cc) without a texture: every vertex moves by strength times (1 - midlevel), times its weight in the vertex group if one is named, along its normal, a local axis or, in global space, a world axis. A texture is not evaluated and is an error, which the importer reports.
func Displace(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	if v.Ptr("texture") != 0 {
		return nil, fmt.Errorf("a texture is not evaluated")
	}
	const (
		dirNormal, dirRGB, dirCustomNormal = 3, 4, 5
		invertGroup                        = 1
		spaceGlobal                        = 1
	)
	dir := v.Int("direction")
	if dir == dirRGB || dir == dirCustomNormal {
		return nil, fmt.Errorf("displacing along custom normals or texture colours is not evaluated")
	}
	delta := float32(v.Float("strength")) * (1 - float32(v.Float("midlevel")))
	weights := m.groupWeights(o, v.String("defgrp_name"), v.Int("flag")&invertGroup != 0)
	out := *m
	out.Positions = slices.Clone(m.Positions)
	var normals [][3]float64
	if dir == dirNormal {
		normals = m.vertexNormals()
	}
	axis := [3]float64{}
	if dir < 3 {
		axis[dir] = 1
		if v.Int("space") == spaceGlobal {
			// Blender moves along the row of the object's world matrix, the world axis in the object's frame for a rotation without scale.
			w := o.World
			axis = [3]float64{w[dir], w[4+dir], w[8+dir]}
		}
	}
	for i := range out.Positions {
		d := delta
		if weights != nil {
			d *= weights[i]
		}
		d = max(-10000, min(10000, d))
		var n [3]float64
		if dir == dirNormal {
			n = normals[i]
		} else {
			n = axis
		}
		for k := range 3 {
			out.Positions[i][k] += float32(n[k]) * d
		}
	}
	return &out, nil
}

// groupWeights returns each vertex's weight in o's vertex group name, inverted as asked, nil for no group; a vertex outside the group weighs 0.
func (m *Mesh) groupWeights(o *Object, name string, invert bool) []float32 {
	if name == "" {
		return nil
	}
	g := slices.Index(o.groupNames(m), name)
	if g < 0 {
		return nil
	}
	out := make([]float32, len(m.Positions))
	for i := range out {
		if i < len(m.Weights) {
			for _, w := range m.Weights[i] {
				if w.Group == g {
					out[i] = w.Weight
				}
			}
		}
		if invert {
			out[i] = 1 - out[i]
		}
	}
	return out
}

// vertexNormals returns each vertex's normal as Blender computes it: its faces' normals weighted by their corner angles at it.
func (m *Mesh) vertexNormals() [][3]float64 {
	out := make([][3]float64, len(m.Positions))
	for f := range m.Faces() {
		a, b := m.Face(f)
		fn := m.faceNormal(a, b)
		for c := a; c < b; c++ {
			p := f64(m.Positions[m.CornerVerts[c]])
			d0 := norm3(sub3(f64(m.Positions[m.CornerVerts[a+(c-a+b-a-1)%(b-a)]]), p))
			d1 := norm3(sub3(f64(m.Positions[m.CornerVerts[a+(c-a+1)%(b-a)]]), p))
			v := m.CornerVerts[c]
			out[v] = add3(out[v], scale3(fn, safeAcos(dot3(d0, d1))))
		}
	}
	for i := range out {
		out[i] = norm3(out[i])
	}
	return out
}

func f64(p [3]float32) [3]float64 { return [3]float64{float64(p[0]), float64(p[1]), float64(p[2])} }
func f32(p [3]float64) [3]float32 { return [3]float32{float32(p[0]), float32(p[1]), float32(p[2])} }

func dist2f(a, b [3]float32) float32 {
	x, y, z := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return x*x + y*y + z*z
}
