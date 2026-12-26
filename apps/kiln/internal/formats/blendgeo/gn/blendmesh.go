package gn

import (
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// FromBlend returns the mesh component of .blend mesh m: its positions, topology and generic attributes, the UV maps, sharp faces and material indices of files that store them outside the generic attributes, and its vertex groups as float point attributes, as geometry nodes read them by name. A mesh with faces and no stored edges, such as a swept curve's or a metaball's, gets the edges of its faces.
func FromBlend(m *blend.Mesh) *Mesh {
	out := &Mesh{Edges: m.Edges, FaceOffsets: m.FaceOffsets, CornerVerts: m.CornerVerts, Src: m}
	if len(out.FaceOffsets) == 0 {
		out.FaceOffsets = []int32{0}
	}
	if len(out.Edges) == 0 && out.Faces() > 0 {
		out.Edges = faceEdges(out)
		out.made = out.Edges
	}
	pos := NewArray(TVector, len(m.Positions))
	for i, p := range m.Positions {
		pos.SetVec(i, Vec3{X: p[0], Y: p[1], Z: p[2]})
	}
	out.Set(&Attribute{Name: "position", Domain: Point, DataType: DFloat3, Data: pos})
	for _, a := range m.Attributes {
		d, ok1 := DomainByName(a.Domain)
		dt, ok2 := DataTypeByName(a.Type)
		if !ok1 || !ok2 || dt == DString {
			continue
		}
		out.Set(&Attribute{Name: a.Name, Domain: d, DataType: dt, Data: fromValues(dt, a.Values)})
	}
	for _, uv := range m.UVs {
		if out.Get(uv.Name) != nil {
			continue
		}
		data := NewArray(TVector, len(uv.Data))
		for i, p := range uv.Data {
			data.SetVec(i, Vec3{X: p[0], Y: p[1]})
		}
		out.Set(&Attribute{Name: uv.Name, Domain: Corner, DataType: DFloat2, Data: data})
	}
	if out.Get("sharp_face") == nil && slices.Contains(m.SharpFaces, true) {
		data := NewArray(TBool, len(m.SharpFaces))
		copy(data.B, m.SharpFaces)
		out.Set(&Attribute{Name: "sharp_face", Domain: Face, DataType: DBool, Data: data})
	}
	if out.Get("material_index") == nil && slices.ContainsFunc(m.MaterialIndex, func(i int32) bool { return i != 0 }) {
		data := NewArray(TInt, len(m.MaterialIndex))
		copy(data.I, m.MaterialIndex)
		out.Set(&Attribute{Name: "material_index", Domain: Face, DataType: DInt, Data: data})
	}
	if len(m.Weights) == len(m.Positions) {
		used := make([]bool, len(m.VertexGroups))
		for _, ws := range m.Weights {
			for _, w := range ws {
				if w.Group >= 0 && w.Group < len(used) {
					used[w.Group] = true
				}
			}
		}
		for g, name := range m.VertexGroups {
			if out.Get(name) != nil || !used[g] && strings.HasPrefix(name, blend.SkinGroup) {
				continue
			}
			data := NewArray(TFloat, len(m.Positions))
			for v, ws := range m.Weights {
				for _, w := range ws {
					if w.Group == g {
						data.F[v] = w.Weight
					}
				}
			}
			out.Set(&Attribute{Name: name, Domain: Point, DataType: DFloat, Data: data})
			out.groups = append(out.groups, name)
		}
	}
	out.read = map[string]*Array{}
	for _, a := range out.List {
		out.read[a.Name] = a.Data
	}
	return out
}

// faceEdges lists the edges of m's faces, each once, in the order they first appear.
func faceEdges(m *Mesh) [][2]int32 {
	var out [][2]int32
	seen := map[[2]int32]bool{}
	for f := range m.Faces() {
		cs := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		for i, a := range cs {
			b := cs[(i+1)%len(cs)]
			if k := edgeKey(a, b); !seen[k] {
				seen[k] = true
				out = append(out, [2]int32{a, b})
			}
		}
	}
	return out
}

// fromValues converts blend.Attribute values of data type dt to an Array of the field type dt evaluates as. blend.Attribute holds integers as float32, where 2147483647 rounds up to 2^31, so they convert back saturating: Go leaves an out-of-range conversion to the architecture, and amd64 gives the minimum where arm64 saturates.
func fromValues(dt DataType, vals []float32) *Array {
	t := dt.Type()
	comps := dt.Components()
	n := 0
	if comps > 0 {
		n = len(vals) / comps
	}
	out := NewArray(t, n)
	for i := range n {
		v := vals[i*comps : (i+1)*comps]
		switch t {
		case TFloat:
			out.F[i] = v[0]
		case TInt:
			out.I[i] = floatToInt(v[0])
		case TBool:
			out.B[i] = v[0] != 0
		case TVector:
			copy(out.F[i*3:i*3+3], v)
		case TIntVector:
			for k := range min(3, comps) {
				out.I[i*3+k] = floatToInt(v[k])
			}
		case TColor, TRotation, TMatrix:
			copy(out.F[i*t.Comps():], v)
		}
	}
	return out
}

// toValues converts an Array to blend.Attribute values of data type dt.
func toValues(dt DataType, a *Array) []float32 {
	comps := dt.Components()
	n := a.Len()
	out := make([]float32, n*comps)
	for i := range n {
		v := out[i*comps : (i+1)*comps]
		switch a.Type {
		case TFloat:
			v[0] = a.F[i]
		case TInt:
			v[0] = float32(a.I[i])
		case TBool:
			if a.B[i] {
				v[0] = 1
			}
		case TVector:
			copy(v, a.F[i*3:i*3+3])
		case TIntVector:
			for k := range comps {
				v[k] = float32(a.I[i*3+k])
			}
		case TColor, TRotation, TMatrix:
			copy(v, a.F[i*a.Type.Comps():(i+1)*a.Type.Comps()])
		}
	}
	return out
}

// ToBlend returns the .blend mesh of component m: its source mesh when nothing changed, else a copy with the positions, topology and attributes nodes set, and the fields the importer reads from attributes (sharp edges and faces, material indices, creases, bevel weights, seams, UV maps, colour attributes and custom normals on the corners) set again from those that changed.
func (m *Mesh) ToBlend() *blend.Mesh {
	src := m.Src
	if src == nil {
		src = &blend.Mesh{}
	}
	changed := map[string]bool{}
	for name, a := range m.read {
		if b := m.Get(name); b == nil || b.Data != a {
			changed[name] = true
		}
	}
	for _, a := range m.List {
		if _, ok := m.read[a.Name]; !ok {
			changed[a.Name] = true
		}
	}
	if m.Src != nil && len(changed) == 0 {
		return m.Src
	}
	out := *src
	if m.topologyChanged() {
		out.Edges, out.FaceOffsets, out.CornerVerts = m.Edges, m.FaceOffsets, m.CornerVerts
		// What is kept per element outside the attributes no longer fits the new topology.
		out.ShapeKeys, out.Weights, out.CustomNormals, out.CustomNormalData = nil, nil, nil, nil
		out.SharpEdges, out.SharpFaces, out.MaterialIndex, out.UVs, out.Colors = nil, nil, nil, nil, nil
		out.EdgeCrease, out.EdgeBevelWeight, out.VertexCrease, out.VertexBevelWeight, out.Seams = nil, nil, nil, nil, nil
		for _, a := range m.List {
			changed[a.Name] = true
		}
		out.Weights = m.groupWeights(src.VertexGroups)
	}
	if changed["position"] {
		pos := m.Positions()
		out.Positions = make([][3]float32, pos.Len())
		for i := range out.Positions {
			v := pos.Vec(i)
			out.Positions[i] = [3]float32{v.X, v.Y, v.Z}
		}
	}
	out.Attributes = nil
	for _, a := range m.List {
		if a.Name == "position" || slices.Contains(m.groups, a.Name) || a.DataType == DString || out.Weights != nil && isGroup(a, src.VertexGroups) {
			continue
		}
		out.Attributes = append(out.Attributes, blend.Attribute{Name: a.Name, Domain: a.Domain.String(), Type: a.DataType.Name(), Components: a.DataType.Components(), Values: toValues(a.DataType, a.Data)})
	}
	for _, name := range changedOrder(changed, src, m.List) {
		a := m.Get(name)
		bools := func() []bool {
			if a == nil || a.Data.Type != TBool {
				return nil
			}
			return slices.Clone(a.Data.B)
		}
		floats := func() []float32 {
			if a == nil || a.Data.Type != TFloat {
				return nil
			}
			return slices.Clone(a.Data.F)
		}
		switch name {
		case "sharp_edge":
			out.SharpEdges = bools()
		case "sharp_face":
			out.SharpFaces = bools()
		case "material_index":
			out.MaterialIndex = nil
			if a != nil && a.Data.Type == TInt {
				out.MaterialIndex = slices.Clone(a.Data.I)
			}
		case "crease_edge":
			out.EdgeCrease = floats()
		case "bevel_weight_edge":
			out.EdgeBevelWeight = floats()
		case "crease_vert":
			out.VertexCrease = floats()
		case "bevel_weight_vert":
			out.VertexBevelWeight = floats()
		case "uv_seam":
			out.Seams = bools()
		case "custom_normal":
			// Corner normals follow the custom normals Set Mesh Normal stores on the corners, free or in each corner's fan.
			out.CustomNormals, out.CustomNormalData = nil, nil
			if a != nil && a.Domain == Corner && a.DataType == DInt16x2 {
				out.CustomNormalData = make([][2]int16, a.Data.Len())
				for c := range out.CustomNormalData {
					out.CustomNormalData[c] = [2]int16{int16(a.Data.I[c*3]), int16(a.Data.I[c*3+1])}
				}
			} else if a != nil && a.Domain == Corner && a.DataType == DFloat3 {
				out.CustomNormals = make([][3]float32, a.Data.Len())
				for c := range out.CustomNormals {
					v := a.Data.Vec(c)
					out.CustomNormals[c] = [3]float32{v.X, v.Y, v.Z}
				}
			}
		}
		out.UVs = setUV(out.UVs, name, a)
		out.Colors = setColor(out.Colors, name, a)
	}
	return &out
}

// Hidden reports whether nodes that go through a geometry's attributes by name pass over the one named name: Blender's own, which start with a dot, and kiln's (blend.SkinGroup).
func Hidden(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, blend.SkinGroup)
}

// isGroup reports whether attribute a holds the weights of one of the vertex groups names: Blender keeps a number per vertex of such a name as the group's weights whatever nodes make of the mesh.
func isGroup(a *Attribute, names []string) bool {
	return a.Domain == Point && a.DataType == DFloat && slices.Contains(names, a.Name)
}

// groupWeights returns each vertex's weights in the vertex groups names, by their index, from the attributes that hold them (isGroup), a weight of zero left out, or nil when no attribute does.
func (m *Mesh) groupWeights(names []string) [][]blend.Weight {
	var out [][]blend.Weight
	for g, name := range names {
		a := m.Get(name)
		if a == nil || !isGroup(a, names) || a.Data.Type != TFloat {
			continue
		}
		if out == nil {
			out = make([][]blend.Weight, m.Size(Point))
		}
		for v, w := range a.Data.Expand(len(out)).F {
			if w != 0 {
				out[v] = append(out[v], blend.Weight{Group: g, Weight: w})
			}
		}
	}
	return out
}

// changedOrder lists the names of the changed attributes in the order ToBlend sets them again: the source mesh's UV maps and colour attributes in their order, the render ones first, then the rest of list in its order, then any left, which nodes removed, by name. UV maps and colours a topology change rebuilds are appended in this order, so they keep the order Blender keeps for them, which never depends on Go's map iteration.
func changedOrder(changed map[string]bool, src *blend.Mesh, list []*Attribute) []string {
	out := make([]string, 0, len(changed))
	seen := make(map[string]bool, len(changed))
	add := func(name string) {
		if changed[name] && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, uv := range src.UVs {
		add(uv.Name)
	}
	for _, c := range src.Colors {
		add(c.Name)
	}
	for _, a := range list {
		add(a.Name)
	}
	for _, name := range slices.Sorted(maps.Keys(changed)) {
		add(name)
	}
	return out
}

// topologyChanged reports whether m's vertices, edges or faces are not those of its source mesh.
func (m *Mesh) topologyChanged() bool {
	if m.Src == nil {
		return true
	}
	same := func(a, b []int32) bool { return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0]) }
	edges := m.Src.Edges
	if len(edges) == 0 {
		edges = m.made
	}
	return m.Verts() != len(m.Src.Positions) || len(m.Edges) != len(edges) || (len(edges) > 0 && &m.Edges[0] != &edges[0]) ||
		!same(m.CornerVerts, m.Src.CornerVerts) || !same(m.FaceOffsets, m.Src.FaceOffsets)
}

// setUV returns uvs with the UV map name replaced by attribute a, added when a is a new UV map (a 2D vector on corners), and removed when a is nil.
func setUV(uvs []blend.UVMap, name string, a *Attribute) []blend.UVMap {
	i := slices.IndexFunc(uvs, func(u blend.UVMap) bool { return u.Name == name })
	if a == nil || a.Domain != Corner || a.DataType != DFloat2 {
		if i >= 0 {
			return slices.Delete(slices.Clone(uvs), i, i+1)
		}
		return uvs
	}
	uv := blend.UVMap{Name: name, Data: make([][2]float32, a.Data.Len())}
	for c := range uv.Data {
		v := a.Data.Vec(c)
		uv.Data[c] = [2]float32{v.X, v.Y}
	}
	out := slices.Clone(uvs)
	if i >= 0 {
		out[i] = uv
	} else {
		out = append(out, uv)
	}
	return out
}

// setColor is setUV for colour attributes, colours on points or corners.
func setColor(cs []blend.ColorAttribute, name string, a *Attribute) []blend.ColorAttribute {
	i := slices.IndexFunc(cs, func(c blend.ColorAttribute) bool { return c.Name == name })
	if a == nil || (a.Domain != Point && a.Domain != Corner) || (a.DataType != DFloatCol && a.DataType != DByteColor) {
		if i >= 0 {
			return slices.Delete(slices.Clone(cs), i, i+1)
		}
		return cs
	}
	c := blend.ColorAttribute{Name: name, Corner: a.Domain == Corner, Data: make([][4]float32, a.Data.Len())}
	for k := range c.Data {
		v := a.Data.Color(k)
		c.Data[k] = [4]float32{v.R, v.G, v.B, v.A}
	}
	out := slices.Clone(cs)
	if i >= 0 {
		out[i] = c
	} else {
		out = append(out, c)
	}
	return out
}
