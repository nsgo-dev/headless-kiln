package blend

import (
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
)

// Attribute domains, as Blender numbers them.
const (
	domainPoint = iota
	domainEdge
	domainFace
	domainCorner
)

// attr is one mesh attribute or CustomData layer: its name, domain, kind and the block holding its data, or one value for the whole domain.
type attr struct {
	name   string
	domain int
	// kind is bool, int8, int16_2d, int32, int32_2d, float, float2, float3, byte_color, float_color, or the SDNA struct of a legacy layer (MVert, MEdge, MPoly, MLoop, MLoopUV, MLoopCol, MDeformVert).
	kind   string
	block  *Block
	single bool
	// active and render say the layer is its type's active or render layer.
	active, render bool
}

// attrTypes are Blender 5's attribute types by number (bke::AttrType).
var attrTypes = []string{"bool", "int8", "int16_2d", "int32", "int32_2d", "float", "float2", "float3", "float4x4", "byte_color", "float_color", "quaternion", "string"}

// layerTypes are the CustomData layer types a mesh's generic attributes and legacy layers use, by number (eCustomDataType).
var layerTypes = map[int64]string{0: "MVert", 2: "MDeformVert", 3: "MEdge", 10: "float", 11: "int32", 16: "MLoopUV", 17: "byte_color", 25: "MPoly", 26: "MLoop", 41: "custom_normal", 45: "int8", 46: "int32_2d", 47: "float_color", 48: "float3", 49: "float2", 50: "bool"}

// kindSizes are the bytes per element of each generic kind.
var kindSizes = map[string]int{"bool": 1, "int8": 1, "int16_2d": 4, "int32": 4, "int32_2d": 8, "float": 4, "float2": 8, "float3": 12, "float4x4": 64, "byte_color": 4, "float_color": 16, "quaternion": 16, "custom_normal": 4}

func (r *reader) mesh(v Value) *Mesh {
	if m := r.meshes[v.Block()]; m != nil {
		return m
	}
	defer r.within(v.Block())()
	f := r.f
	m := &Mesh{Name: v.IDName(), Value: v, version: r.f.Version}
	r.meshes[v.Block()] = m
	if v.Sub("id").Ptr("lib") != 0 {
		r.warn("linked_library", m.Name, "the mesh is linked from another file and is left out%s", keepGLTF)
		return m
	}
	counts := [4]int{int(v.Int("totvert", "verts_num")), int(v.Int("totedge", "edges_num")), int(v.Int("totpoly", "faces_num")), int(v.Int("totloop", "corners_num"))}
	if n := min(counts[0], counts[1], counts[2], counts[3]); n < 0 {
		r.warn("mesh", m.Name, "the mesh counts %d elements of a kind, as only a damaged file does, and is left out", n)
		return m
	}
	attrs := r.attrs(v, [][]string{{"vdata", "vert_data"}, {"edata", "edge_data"}, {"pdata", "face_data"}, {"ldata", "corner_data"}}, func(a attr) bool { return emptyUVMap(a, counts) })
	find := func(domain int, name string, kinds ...string) *attr {
		for i := range attrs {
			a := &attrs[i]
			if a.domain != domain || (name != "" && a.name != name) {
				continue
			}
			for _, k := range kinds {
				if a.kind == k {
					return a
				}
			}
		}
		return nil
	}
	// Positions, faces and corners: the generic attributes of 3.5 and later, else the MVert, MPoly and MLoop structs before them.
	if a := find(domainPoint, "position", "float3"); a != nil {
		if fs := r.floats(a, counts[domainPoint], 3); fs != nil {
			m.Positions = make([][3]float32, counts[domainPoint])
			for i := range m.Positions {
				m.Positions[i] = [3]float32{fs[i*3], fs[i*3+1], fs[i*3+2]}
			}
		}
	} else if a := find(domainPoint, "", "MVert"); a != nil {
		for _, mv := range f.ElemsAs(a.block, "MVert") {
			co := mv.Floats("co")
			m.Positions = append(m.Positions, [3]float32{float32(at(co, 0)), float32(at(co, 1)), float32(at(co, 2))})
		}
	}
	if len(m.Positions) != counts[domainPoint] {
		r.warn("mesh", m.Name, "the mesh's %d vertex positions could not be read", counts[domainPoint])
		return &Mesh{Name: m.Name, Value: v}
	}
	if offs := v.Deref("poly_offset_indices", "face_offset_indices"); offs != nil && counts[domainFace] > 0 {
		m.FaceOffsets = f.Int32s(offs)
		if len(m.FaceOffsets) > counts[domainFace]+1 {
			m.FaceOffsets = m.FaceOffsets[:counts[domainFace]+1]
		}
	}
	var polys []Value
	if a := find(domainFace, "", "MPoly"); a != nil && m.FaceOffsets == nil {
		polys = f.ElemsAs(a.block, "MPoly")
		m.FaceOffsets = make([]int32, 0, len(polys)+1)
		for _, p := range polys {
			m.FaceOffsets = append(m.FaceOffsets, int32(p.Int("loopstart")))
		}
		m.FaceOffsets = append(m.FaceOffsets, int32(counts[domainCorner]))
	}
	if a := find(domainCorner, ".corner_vert", "int32"); a != nil {
		m.CornerVerts = r.int32s(a, counts[domainCorner], 1)
	} else if a := find(domainCorner, "", "MLoop"); a != nil {
		for _, l := range f.ElemsAs(a.block, "MLoop") {
			m.CornerVerts = append(m.CornerVerts, int32(l.Int("v")))
		}
	}
	if counts[domainFace] > 0 && (len(m.FaceOffsets) != counts[domainFace]+1 || len(m.CornerVerts) != counts[domainCorner]) {
		if counts[domainCorner] == 0 && v.Int("totface") > 0 {
			r.warn("mesh", m.Name, "the mesh only has the tessellated faces of Blender before 2.63 and is left out; open and save it in a newer Blender")
		} else {
			r.warn("mesh", m.Name, "the mesh's faces could not be read")
		}
		return &Mesh{Name: m.Name, Value: v, Positions: m.Positions}
	}
	if !r.checkFaces(m) {
		return &Mesh{Name: m.Name, Value: v, Positions: m.Positions}
	}
	if a := find(domainEdge, ".edge_verts", "int32_2d"); a != nil {
		es := r.int32s(a, counts[domainEdge], 2)
		for i := 0; i+1 < len(es); i += 2 {
			m.Edges = append(m.Edges, [2]int32{es[i], es[i+1]})
		}
	} else if a := find(domainEdge, "", "MEdge"); a != nil {
		for _, e := range upTo(f.ElemsAs(a.block, "MEdge"), counts[domainEdge]) {
			m.Edges = append(m.Edges, [2]int32{int32(e.Int("v1")), int32(e.Int("v2"))})
			if e.Int("flag")&(1<<9) != 0 {
				if m.SharpEdges == nil {
					m.SharpEdges = make([]bool, counts[domainEdge])
				}
				m.SharpEdges[len(m.Edges)-1] = true
			}
		}
	}
	for i, e := range m.Edges {
		if e[0] < 0 || e[1] < 0 || int(max(e[0], e[1])) >= len(m.Positions) {
			r.warn("mesh", m.Name, "edge %d joins vertices %d and %d of %d; the mesh is left out", i, e[0], e[1], len(m.Positions))
			return &Mesh{Name: m.Name, Value: v, Positions: m.Positions}
		}
	}
	if a := find(domainEdge, "sharp_edge", "bool"); a != nil {
		m.SharpEdges = r.bools(a, counts[domainEdge])
	}
	if a := find(domainFace, "sharp_face", "bool"); a != nil {
		m.SharpFaces = r.bools(a, counts[domainFace])
	} else if polys != nil {
		m.SharpFaces = make([]bool, len(polys))
		for i, p := range polys {
			m.SharpFaces[i] = p.Int("flag")&1 == 0
		}
	}
	if a := find(domainFace, "material_index", "int32"); a != nil {
		m.MaterialIndex = r.int32s(a, counts[domainFace], 1)
	} else if polys != nil {
		m.MaterialIndex = make([]int32, len(polys))
		for i, p := range polys {
			m.MaterialIndex[i] = int32(p.Int("mat_nr"))
		}
	}
	if a := find(domainFace, "__mod_weightednormals_faceweight", "int32"); a != nil {
		m.faceStrength = r.int32s(a, counts[domainFace], 1)
	}
	if f.Version < 401 && v.Int("flag")&(1<<5) != 0 {
		m.AutoSmooth, m.AutoSmoothAngle = true, v.Float("smoothresh", "smoothresh_legacy")
	}
	r.attributes(m, attrs, counts)
	r.uvs(m, v, attrs, counts[domainCorner])
	r.colors(m, v, attrs, counts)
	if a := find(domainCorner, "custom_normal", "float3"); a != nil {
		if fs := r.floats(a, counts[domainCorner], 3); fs != nil {
			m.CustomNormals = make([][3]float32, counts[domainCorner])
			for i := range m.CustomNormals {
				m.CustomNormals[i] = [3]float32{fs[i*3], fs[i*3+1], fs[i*3+2]}
			}
		}
	} else if a := find(domainCorner, "", "custom_normal", "int16_2d"); a != nil && (a.kind == "custom_normal" || a.name == "custom_normal") {
		if b := r.raw(a, counts[domainCorner], 4); b != nil {
			m.CustomNormalData = make([][2]int16, counts[domainCorner])
			for i := range m.CustomNormalData {
				m.CustomNormalData[i] = [2]int16{int16(f.Order.Uint16(b[i*4:])), int16(f.Order.Uint16(b[i*4+2:]))}
			}
		}
	} else if a := find(domainPoint, "custom_normal", "float3", "int16_2d"); a != nil {
		r.warn("custom_normals", m.Name, "the mesh's custom normals per vertex are left out; its normals are computed from its faces and sharp edges%s", keepGLTF)
	}
	if a := find(domainPoint, "", "MDeformVert"); a != nil {
		dverts := f.ElemsAs(a.block, "MDeformVert")
		if len(dverts) == counts[domainPoint] {
			m.Weights = make([][]Weight, len(dverts))
			for i, dv := range dverts {
				for _, w := range f.ElemsAs(dv.Deref("dw"), "MDeformWeight") {
					m.Weights[i] = append(m.Weights[i], Weight{Group: int(w.Int("def_nr")), Weight: float32(w.Float("weight"))})
				}
			}
		}
	}
	for _, g := range v.List("vertex_group_names") {
		m.VertexGroups = append(m.VertexGroups, g.String("name"))
	}
	r.shapeKeys(m, v.Get("key"))
	if key := v.Get("key"); key.Valid() {
		m.KeyAnim = r.animData(key)
	}
	for _, p := range f.Pointers(v.Deref("mat")) {
		var mat *Material
		if b := f.ResolveID(p); b != nil {
			mat = r.material(f.View(b))
		}
		m.Materials = append(m.Materials, mat)
	}
	m.Materials = upTo(m.Materials, int(v.Int("totcol")))
	return m
}

// upTo returns the first n elements of s, n being a count the file stores beside them: all of them when it counts more, none when it is negative, as in a damaged file.
func upTo[T any](s []T, n int) []T { return s[:max(0, min(n, len(s)))] }

// attrs lists the generic attributes of the geometry v views, a mesh's or a point cloud's: those Blender 5 keeps in its attribute storage, then the CustomData layers of each domain, customData naming each domain's CustomData field by its old and new names in domain order; an attribute without data is left out unless keepEmpty, when set, keeps it.
func (r *reader) attrs(v Value, customData [][]string, keepEmpty func(attr) bool) []attr {
	f := r.f
	var attrs []attr
	// Blender 5 keeps generic attributes in an attribute storage, and the rest (vertex weights) in CustomData.
	if st := v.Sub("attribute_storage"); st.Valid() {
		if ab := st.Deref("dna_attributes"); ab != nil {
			n := int(st.Int("dna_attributes_num"))
			for i, a := range f.Elems(ab) {
				if i >= n {
					break
				}
				at := attr{domain: int(a.Int("domain"))}
				if nb := a.Deref("name"); nb != nil {
					at.name = cString(nb.Data)
				}
				t := int(a.Int("data_type"))
				if t < 0 || t >= len(attrTypes) {
					continue
				}
				at.kind = attrTypes[t]
				switch a.Int("storage_type") {
				case 0:
					at.block = f.ViewAs(a.Deref("data"), "AttributeArray").Deref("data")
				case 1:
					at.block, at.single = f.ViewAs(a.Deref("data"), "AttributeSingle").Deref("data"), true
				}
				if at.block != nil || keepEmpty != nil && keepEmpty(at) {
					attrs = append(attrs, at)
				}
			}
		}
	}
	for d, names := range customData {
		cd := v.Sub(names...)
		lb := cd.Deref("layers")
		if lb == nil {
			continue
		}
		layers := f.Elems(lb)
		if len(layers) == 0 {
			layers = []Value{f.ViewAs(lb, "CustomDataLayer")}
		}
		n := int(cd.Int("totlayer"))
		seenType := map[int64]int{}
		for i, l := range layers {
			if i >= n || !l.Valid() {
				break
			}
			typ := l.Int("type")
			kind, ok := layerTypes[typ]
			idx := seenType[typ]
			seenType[typ]++
			if !ok {
				continue
			}
			at := attr{name: l.String("name"), domain: d, kind: kind, block: l.Deref("data"), active: int64(idx) == l.Int("active"), render: int64(idx) == l.Int("active_rnd")}
			if at.block != nil || keepEmpty != nil && keepEmpty(at) {
				attrs = append(attrs, at)
			}
		}
	}
	return attrs
}

// checkFaces reports whether the faces' offsets rise and every corner names a vertex.
func (r *reader) checkFaces(m *Mesh) bool {
	for i := 1; i < len(m.FaceOffsets); i++ {
		if m.FaceOffsets[i] < m.FaceOffsets[i-1] || int(m.FaceOffsets[i]) > len(m.CornerVerts) {
			r.warn("mesh", m.Name, "face %d's corners are out of range; the mesh is left out", i-1)
			return false
		}
	}
	if len(m.FaceOffsets) > 0 && m.FaceOffsets[0] != 0 {
		r.warn("mesh", m.Name, "the first face does not start at corner 0; the mesh is left out")
		return false
	}
	for _, c := range m.CornerVerts {
		if c < 0 || int(c) >= len(m.Positions) {
			r.warn("mesh", m.Name, "a corner names vertex %d of %d; the mesh is left out", c, len(m.Positions))
			return false
		}
	}
	return true
}

// domainNames names the attribute domains by number.
var domainNames = [4]string{"point", "edge", "face", "corner"}

// kindComponents are the numbers per element of each generic kind Mesh.Attributes holds.
var kindComponents = map[string]int{"bool": 1, "int8": 1, "int16_2d": 2, "int32": 1, "int32_2d": 2, "float": 1, "float2": 2, "float3": 3, "float4x4": 16, "byte_color": 4, "float_color": 4, "quaternion": 4, "string": 0}

// topology names the attributes Read takes as the mesh's positions and topology rather than as attributes.
var topology = map[string]bool{"position": true, ".edge_verts": true, ".corner_vert": true, ".corner_edge": true}

// attributes reads the generic attributes into m.Attributes, and the edge and vertex creases, bevel weights and UV seams Blender 4.0 and later store as attributes (.uv_seam before 5.0) into their fields.
func (r *reader) attributes(m *Mesh, attrs []attr, counts [4]int) {
	for i := range attrs {
		a := &attrs[i]
		comps, ok := kindComponents[a.kind]
		if !ok || topology[a.name] || a.domain < 0 || a.domain >= len(domainNames) {
			continue
		}
		out := Attribute{Name: a.name, Domain: domainNames[a.domain], Type: a.kind, Components: comps}
		n := counts[a.domain]
		if comps > 0 {
			if out.Values = r.attrValues(a, n, comps); out.Values == nil {
				continue
			}
		}
		m.Attributes = append(m.Attributes, out)
		if a.kind != "float" && a.kind != "bool" {
			continue
		}
		switch {
		case a.name == "crease_edge" && a.domain == domainEdge:
			m.EdgeCrease = out.Values
		case a.name == "bevel_weight_edge" && a.domain == domainEdge:
			m.EdgeBevelWeight = out.Values
		case a.name == "crease_vert" && a.domain == domainPoint:
			m.VertexCrease = out.Values
		case a.name == "bevel_weight_vert" && a.domain == domainPoint:
			m.VertexBevelWeight = out.Values
		case (a.name == "uv_seam" || a.name == ".uv_seam") && a.domain == domainEdge && a.kind == "bool":
			m.Seams = make([]bool, n)
			for e, x := range out.Values {
				m.Seams[e] = x != 0
			}
		}
	}
}

// attrValues returns n elements of comps numbers of a generic attribute as Attribute holds them, nil when its data does not hold them.
func (r *reader) attrValues(a *attr, n, comps int) []float32 {
	o := r.f.Order
	switch a.kind {
	case "bool", "int8":
		b := r.raw(a, n, 1)
		if b == nil {
			return nil
		}
		out := make([]float32, n)
		for i := range out {
			if a.kind == "bool" {
				if b[i] != 0 {
					out[i] = 1
				}
			} else {
				out[i] = float32(int8(b[i]))
			}
		}
		return out
	case "int16_2d":
		b := r.raw(a, n, 4)
		if b == nil {
			return nil
		}
		out := make([]float32, 2*n)
		for i := range out {
			out[i] = float32(int16(o.Uint16(b[i*2:])))
		}
		return out
	case "int32", "int32_2d":
		is := r.int32s(a, n, comps)
		if is == nil {
			return nil
		}
		out := make([]float32, len(is))
		for i, x := range is {
			out[i] = float32(x)
		}
		return out
	case "byte_color":
		b := r.raw(a, n, 4)
		if b == nil {
			return nil
		}
		out := make([]float32, 4*n)
		for i := range n {
			out[i*4], out[i*4+1], out[i*4+2], out[i*4+3] = srgbToLinear(b[i*4]), srgbToLinear(b[i*4+1]), srgbToLinear(b[i*4+2]), float32(b[i*4+3])/255
		}
		return out
	}
	return r.floats(a, n, comps)
}

// emptyUVMap reports whether a is a UV map of a mesh without corners, which has no data but which a generate modifier such as Screw fills.
func emptyUVMap(a attr, counts [4]int) bool {
	return a.domain == domainCorner && counts[domainCorner] == 0 && (a.kind == "float2" || a.kind == "MLoopUV") && !strings.HasPrefix(a.name, ".")
}

// uvs reads the UV maps: float2 corner attributes from 3.5, MLoopUV layers before; the render one first.
func (r *reader) uvs(m *Mesh, v Value, attrs []attr, corners int) {
	render := ""
	if b := v.Deref("default_uv_map_attribute"); b != nil {
		render = cString(b.Data)
	}
	for i := range attrs {
		a := &attrs[i]
		if a.domain != domainCorner || strings.HasPrefix(a.name, ".") {
			continue
		}
		var uv UVMap
		switch {
		case a.block == nil:
			uv = UVMap{Name: a.name, Data: [][2]float32{}}
		case a.kind == "float2":
			fs := r.floats(a, corners, 2)
			if fs == nil {
				continue
			}
			uv = UVMap{Name: a.name, Data: make([][2]float32, corners)}
			for c := range uv.Data {
				uv.Data[c] = [2]float32{fs[c*2], fs[c*2+1]}
			}
		case a.kind == "MLoopUV":
			els := r.f.ElemsAs(a.block, "MLoopUV")
			if len(els) != corners {
				continue
			}
			uv = UVMap{Name: a.name, Data: make([][2]float32, corners)}
			for c, e := range els {
				x := e.Floats("uv")
				uv.Data[c] = [2]float32{float32(at(x, 0)), float32(at(x, 1))}
			}
		default:
			continue
		}
		if a.name == render || (render == "" && a.render) {
			m.UVs = append([]UVMap{uv}, m.UVs...)
		} else {
			m.UVs = append(m.UVs, uv)
		}
	}
}

// colors reads the colour attributes: byte colours (sRGB) and float colours (linear) per vertex or corner, as linear RGBA; the render one first.
func (r *reader) colors(m *Mesh, v Value, attrs []attr, counts [4]int) {
	render := ""
	for _, n := range []string{"default_color_attribute", "active_color_attribute"} {
		if b := v.Deref(n); b != nil && render == "" {
			render = cString(b.Data)
		}
	}
	for i := range attrs {
		a := &attrs[i]
		if (a.domain != domainPoint && a.domain != domainCorner) || strings.HasPrefix(a.name, ".") {
			continue
		}
		n := counts[a.domain]
		var data [][4]float32
		switch a.kind {
		case "byte_color":
			b := r.raw(a, n, 4)
			if b == nil {
				continue
			}
			data = make([][4]float32, n)
			for k := range data {
				data[k] = [4]float32{srgbToLinear(b[k*4]), srgbToLinear(b[k*4+1]), srgbToLinear(b[k*4+2]), float32(b[k*4+3]) / 255}
			}
		case "float_color":
			fs := r.floats(a, n, 4)
			if fs == nil {
				continue
			}
			data = make([][4]float32, n)
			for k := range data {
				data[k] = [4]float32{fs[k*4], fs[k*4+1], fs[k*4+2], fs[k*4+3]}
			}
		default:
			continue
		}
		c := ColorAttribute{Name: a.name, Corner: a.domain == domainCorner, Data: data}
		if a.name == render || (render == "" && a.render && a.kind == "byte_color" && a.domain == domainCorner) {
			m.Colors = append([]ColorAttribute{c}, m.Colors...)
		} else {
			m.Colors = append(m.Colors, c)
		}
	}
}

func srgbToLinear(b byte) float32 {
	c := float64(b) / 255
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

// raw returns n elements of size bytes of an attribute's data, repeating a single value, or nil when the data does not hold them.
func (r *reader) raw(a *attr, n, size int) []byte {
	if a.block == nil || n < 0 {
		return nil
	}
	if a.single {
		if len(a.block.Data) < size {
			return nil
		}
		out := make([]byte, n*size)
		for i := range n {
			copy(out[i*size:], a.block.Data[:size])
		}
		return out
	}
	if len(a.block.Data) < n*size {
		r.warn("mesh_attribute", a.name, "the attribute holds %d bytes, fewer than its %d elements need", len(a.block.Data), n)
		return nil
	}
	return a.block.Data[:n*size]
}

// int8s reads the n one-byte integers of attribute a, nil when it cannot.
func (r *reader) int8s(a *attr, n int) []int8 {
	b := r.raw(a, n, 1)
	if b == nil {
		return nil
	}
	out := make([]int8, n)
	for i := range out {
		out[i] = int8(b[i])
	}
	return out
}

func (r *reader) floats(a *attr, n, width int) []float32 {
	b := r.raw(a, n, 4*width)
	if b == nil {
		return nil
	}
	out := make([]float32, n*width)
	for i := range out {
		out[i] = math.Float32frombits(r.f.Order.Uint32(b[i*4:]))
	}
	return out
}

func (r *reader) int32s(a *attr, n, width int) []int32 {
	b := r.raw(a, n, 4*width)
	if b == nil {
		return nil
	}
	out := make([]int32, n*width)
	for i := range out {
		out[i] = int32(r.f.Order.Uint32(b[i*4:]))
	}
	return out
}

func (r *reader) bools(a *attr, n int) []bool {
	b := r.raw(a, n, 1)
	if b == nil {
		return nil
	}
	out := make([]bool, n)
	for i := range out {
		out[i] = b[i] != 0
	}
	return out
}

// shapeKeys reads a mesh's shape keys, relative or absolute, the reference key first.
func (r *reader) shapeKeys(m *Mesh, key Value) {
	if !key.Valid() {
		return
	}
	blocks := key.List("block")
	if len(blocks) == 0 {
		return
	}
	// Key.type: absolute (0) or relative (1).
	m.AbsoluteKeys, m.EvalTime = key.Int("type") == 0, key.Float("ctime")
	ref := key.Deref("refkey")
	var keys []ShapeKey
	refIndex := 0
	for i, kb := range blocks {
		if kb.Block() == ref {
			refIndex = i
		}
		k := ShapeKey{Name: kb.String("name"), Value: float32(kb.Float("curval")), Relative: int(kb.Int("relative")), Mute: kb.Int("flag")&1 != 0, SliderMin: float32(kb.Float("slidermin")), SliderMax: float32(kb.Float("slidermax")), VertexGroup: kb.String("vgroup")}
		if !kb.Has("slidermax") {
			k.SliderMin, k.SliderMax = 0, 1
		}
		// KeyBlock.pos holds the key's frame in hundreds of frames.
		k.Frame, k.Interp = float64(float32(kb.Float("pos"))*100), int(kb.Int("type"))
		if m.AbsoluteKeys {
			// An absolute key is not relative to another nor masked, and its weight, which can pass 0 and 1 between keys, has no slider range.
			k.Relative, k.VertexGroup, k.SliderMin, k.SliderMax = 0, "", -math.MaxFloat32, math.MaxFloat32
		}
		fs := r.f.Float32s(kb.Deref("data"))
		if len(fs) < 3*len(m.Positions) {
			r.warn("shape_keys", m.Name, "shape key %s holds %d of the mesh's %d vertices and is left out", k.Name, len(fs)/3, len(m.Positions))
			continue
		}
		k.Positions = make([][3]float32, len(m.Positions))
		for v := range k.Positions {
			k.Positions[v] = [3]float32{fs[v*3], fs[v*3+1], fs[v*3+2]}
		}
		keys = append(keys, k)
	}
	if len(keys) != len(blocks) {
		return
	}
	if refIndex != 0 {
		keys[0], keys[refIndex] = keys[refIndex], keys[0]
		for i := range keys {
			switch keys[i].Relative {
			case 0:
				keys[i].Relative = refIndex
			case refIndex:
				keys[i].Relative = 0
			}
		}
	}
	m.ShapeKeys = keys
}

// Derived describes a mesh made from another element by element, as a generate modifier makes one: each of its vertices, edges, faces and corners names the element of the source mesh whose data it carries, -1 for none, which carries zeros.
type Derived struct {
	// Verts names each vertex's source vertex; Positions, when set, are the vertices' positions, else each takes its source's.
	Verts     []int32
	Positions [][3]float32
	// Edges are the edges' vertex pairs and EdgeSource their source edges; nil Edges leaves the mesh without stored edges.
	Edges      [][2]int32
	EdgeSource []int32
	// FaceOffsets and CornerVerts are the faces as Mesh holds them; FaceSource names each face's source face and CornerSource each corner's source corner.
	FaceOffsets  []int32
	FaceSource   []int32
	CornerVerts  []int32
	CornerSource []int32
}

// Derive returns the mesh d describes, with the weights, colours, UV maps, edge and face flags, material slots and generic attributes of each element's source. Shape keys and custom normals are carried only when the vertices keep their sources' positions, since moved vertices make them meaningless.
func (m *Mesh) Derive(d Derived) *Mesh {
	out := m.shell()
	keep := d.Positions == nil
	out.Positions = d.Positions
	if keep {
		out.Positions = pick(m.Positions, d.Verts)
	}
	if m.Weights != nil {
		out.Weights = make([][]Weight, len(d.Verts))
		for i, v := range d.Verts {
			if v >= 0 && int(v) < len(m.Weights) {
				out.Weights[i] = slices.Clone(m.Weights[v])
			}
		}
	}
	if d.Edges != nil {
		out.Edges = d.Edges
		out.SharpEdges, out.EdgeCrease, out.EdgeBevelWeight, out.Seams = pick(m.SharpEdges, d.EdgeSource), pick(m.EdgeCrease, d.EdgeSource), pick(m.EdgeBevelWeight, d.EdgeSource), pick(m.Seams, d.EdgeSource)
	}
	if len(d.FaceOffsets) > 1 {
		out.FaceOffsets, out.CornerVerts = d.FaceOffsets, d.CornerVerts
		out.SharpFaces, out.MaterialIndex, out.faceStrength = pick(m.SharpFaces, d.FaceSource), pick(m.MaterialIndex, d.FaceSource), pick(m.faceStrength, d.FaceSource)
	}
	for _, uv := range m.UVs {
		out.UVs = append(out.UVs, UVMap{Name: uv.Name, Data: pickZero(uv.Data, d.CornerSource)})
	}
	for _, col := range m.Colors {
		src := d.Verts
		if col.Corner {
			src = d.CornerSource
		}
		out.Colors = append(out.Colors, ColorAttribute{Name: col.Name, Corner: col.Corner, Data: pickZero(col.Data, src)})
	}
	if keep {
		if len(m.CustomNormals) == len(m.CornerVerts) && m.CustomNormals != nil {
			out.CustomNormals = pickZero(m.CustomNormals, d.CornerSource)
		} else if len(m.CustomNormalData) == len(m.CornerVerts) && m.CustomNormalData != nil {
			// Fan-space normals depend on the faces around them; carry them as the normals they decode to.
			out.CustomNormals = pickZero(m.CornerNormals(m.version), d.CornerSource)
		}
		for _, sk := range m.ShapeKeys {
			k := sk
			k.Positions = pick(sk.Positions, d.Verts)
			out.ShapeKeys = append(out.ShapeKeys, k)
		}
	}
	out.VertexCrease, out.VertexBevelWeight = pick(m.VertexCrease, d.Verts), pick(m.VertexBevelWeight, d.Verts)
	out.Attributes = pickAttributes(pickAttributes(pickAttributes(pickAttributes(m.Attributes, "point", d.Verts), "edge", d.EdgeSource), "face", d.FaceSource), "corner", d.CornerSource)
	return out
}

// SkinGroup begins the names of the vertex groups the importer gives a mesh besides the file's: they hold how a skin moves each vertex, where later modifiers read and change the file's own groups. No group of a file has a NUL in its name, so no modifier finds one by name.
const SkinGroup = "\x00"

// Join returns m with o after it, as Blender joins the operands of a Boolean: o's vertices, edges, faces and corners follow m's, its positions moved by xf and its faces turned over, keeping their first corner, when xf mirrors. UV maps, colour attributes and generic attributes are matched by name, those only o has following m's; an element takes zeros for a layer its mesh lacks or holds on another domain or type. o's weights move from the groups oGroups names to the same-named groups of m's, groups, those m lacks added after them as the result's VertexGroups lists. Material indices, edge and face flags, creases, bevel weights and the result's material slots are m's and o's as they are; shape keys and custom normals are left out.
func (m *Mesh) Join(o *Mesh, xf Mat4, groups, oGroups []string) *Mesh {
	out := m.shell()
	nv, nf, nc := len(m.Positions), m.Faces(), len(m.CornerVerts)
	ov, of := len(o.Positions), o.Faces()
	out.Positions = slices.Clone(m.Positions)
	for _, p := range o.Positions {
		out.Positions = append(out.Positions, xfPoint(xf, p))
	}
	flip := xf.Det3() < 0
	// order lists o's corners in the order the result holds them.
	order := make([]int32, 0, len(o.CornerVerts))
	out.FaceOffsets = slices.Clone(m.FaceOffsets[:nf])
	for f := range of {
		a, b := o.Face(f)
		out.FaceOffsets = append(out.FaceOffsets, int32(nc+len(order)))
		order = append(order, int32(a))
		for i := 1; i < b-a; i++ {
			c := a + i
			if flip {
				c = b - i
			}
			order = append(order, int32(c))
		}
	}
	if nf+of > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(nc+len(order)))
	}
	out.CornerVerts = slices.Clone(m.CornerVerts)
	for _, c := range order {
		out.CornerVerts = append(out.CornerVerts, o.CornerVerts[c]+int32(nv))
	}
	ne, oe := len(m.Edges), len(o.Edges)
	if m.Edges != nil && o.Edges != nil {
		out.Edges = slices.Clone(m.Edges)
		for _, e := range o.Edges {
			out.Edges = append(out.Edges, [2]int32{e[0] + int32(nv), e[1] + int32(nv)})
		}
		out.SharpEdges, out.Seams = joinSlices(m.SharpEdges, ne, o.SharpEdges, oe), joinSlices(m.Seams, ne, o.Seams, oe)
		out.EdgeCrease, out.EdgeBevelWeight = joinSlices(m.EdgeCrease, ne, o.EdgeCrease, oe), joinSlices(m.EdgeBevelWeight, ne, o.EdgeBevelWeight, oe)
	}
	out.SharpFaces, out.MaterialIndex, out.faceStrength = joinSlices(m.SharpFaces, nf, o.SharpFaces, of), joinSlices(m.MaterialIndex, nf, o.MaterialIndex, of), joinSlices(m.faceStrength, nf, o.faceStrength, of)
	out.VertexCrease, out.VertexBevelWeight = joinSlices(m.VertexCrease, nv, o.VertexCrease, ov), joinSlices(m.VertexBevelWeight, nv, o.VertexBevelWeight, ov)
	// The UV maps by name.
	uvs := func(i int) [][2]float32 { return pick(o.UVs[i].Data, order) }
	for _, uv := range m.UVs {
		data := slices.Clone(uv.Data)
		if i := slices.IndexFunc(o.UVs, func(x UVMap) bool { return x.Name == uv.Name }); i >= 0 {
			data = append(data, uvs(i)...)
		} else {
			data = append(data, make([][2]float32, len(order))...)
		}
		out.UVs = append(out.UVs, UVMap{Name: uv.Name, Data: data})
	}
	for i, uv := range o.UVs {
		if !slices.ContainsFunc(m.UVs, func(x UVMap) bool { return x.Name == uv.Name }) {
			out.UVs = append(out.UVs, UVMap{Name: uv.Name, Data: append(make([][2]float32, nc), uvs(i)...)})
		}
	}
	// The colour attributes by name, on the same domain.
	cols := func(c ColorAttribute) [][4]float32 {
		if c.Corner {
			return pick(c.Data, order)
		}
		return c.Data
	}
	for _, c := range m.Colors {
		data := slices.Clone(c.Data)
		if i := slices.IndexFunc(o.Colors, func(x ColorAttribute) bool { return x.Name == c.Name && x.Corner == c.Corner }); i >= 0 {
			data = append(data, cols(o.Colors[i])...)
		} else if c.Corner {
			data = append(data, make([][4]float32, len(order))...)
		} else {
			data = append(data, make([][4]float32, ov)...)
		}
		out.Colors = append(out.Colors, ColorAttribute{Name: c.Name, Corner: c.Corner, Data: data})
	}
	for _, c := range o.Colors {
		if slices.ContainsFunc(m.Colors, func(x ColorAttribute) bool { return x.Name == c.Name }) {
			continue
		}
		n := nv
		if c.Corner {
			n = nc
		}
		out.Colors = append(out.Colors, ColorAttribute{Name: c.Name, Corner: c.Corner, Data: append(make([][4]float32, n), cols(c)...)})
	}
	// The generic attributes by name, on the same domain and of the same type.
	counts := map[string][2]int{"point": {nv, ov}, "edge": {ne, oe}, "face": {nf, of}, "corner": {nc, len(order)}}
	vals := func(a Attribute) []float32 {
		if a.Domain != "corner" {
			return a.Values
		}
		out := make([]float32, 0, len(order)*a.Components)
		for _, c := range order {
			out = append(out, a.Values[int(c)*a.Components:int(c+1)*a.Components]...)
		}
		return out
	}
	for _, a := range m.Attributes {
		b := a
		b.Values = slices.Clone(a.Values)
		if i := slices.IndexFunc(o.Attributes, func(x Attribute) bool { return x.Name == a.Name }); i >= 0 && o.Attributes[i].Domain == a.Domain && o.Attributes[i].Type == a.Type && o.Attributes[i].Components == a.Components {
			b.Values = append(b.Values, vals(o.Attributes[i])...)
		} else if len(a.Values) > 0 {
			b.Values = append(b.Values, make([]float32, counts[a.Domain][1]*a.Components)...)
		}
		out.Attributes = append(out.Attributes, b)
	}
	for _, a := range o.Attributes {
		if slices.ContainsFunc(m.Attributes, func(x Attribute) bool { return x.Name == a.Name }) {
			continue
		}
		b := a
		if len(a.Values) > 0 {
			b.Values = append(make([]float32, counts[a.Domain][0]*a.Components), vals(a)...)
		}
		out.Attributes = append(out.Attributes, b)
	}
	// The vertex groups by name.
	out.VertexGroups = slices.Clone(groups)
	to := make([]int, len(oGroups))
	for i, g := range oGroups {
		j := slices.Index(out.VertexGroups, g)
		if j < 0 {
			j = len(out.VertexGroups)
			out.VertexGroups = append(out.VertexGroups, g)
		}
		to[i] = j
	}
	if m.Weights != nil || o.Weights != nil {
		out.Weights = make([][]Weight, nv+ov)
		for v, ws := range m.Weights {
			out.Weights[v] = slices.Clone(ws)
		}
		for v, ws := range o.Weights {
			for _, w := range ws {
				if w.Group >= 0 && w.Group < len(to) {
					out.Weights[nv+v] = append(out.Weights[nv+v], Weight{Group: to[w.Group], Weight: w.Weight})
				}
			}
		}
	}
	return out
}

// joinSlices is a's n elements followed by b's m, zeros standing for either that is nil; nil when both are.
func joinSlices[T any](a []T, n int, b []T, m int) []T {
	if a == nil && b == nil {
		return nil
	}
	out := make([]T, n+m)
	copy(out, a)
	copy(out[n:], b)
	return out
}

// pickZero is pick that gives an empty slice rather than nil for an empty selection of a set the mesh has.
func pickZero[T any](s []T, src []int32) []T {
	out := pick(s, src)
	if out == nil {
		out = []T{}
	}
	return out
}

// EdgeKey is the edge between vertices a and b as Derive and the generate modifiers match edges: its vertices in increasing order.
func EdgeKey(a, b int32) [2]int32 { return edgeKey(a, b) }

// PointCloud is a point cloud's points: a position and radius each, and the generic point attributes it stores but these.
type PointCloud struct {
	Name      string
	Positions [][3]float32
	// Radius is each point's radius, 0.01 for every point when the point cloud stores none, as Blender draws it.
	Radius []float32
	// Attributes holds the point cloud's other point attributes, in the file's order, as Mesh.Attributes holds a mesh's.
	Attributes []Attribute
	// Materials are the point cloud's own material slots.
	Materials []*Material
	Value     Value
}

// defaultPointRadius is the radius Blender gives a point without a radius attribute.
const defaultPointRadius = 0.01

func init() {
	objectReaders["point_cloud"] = func(r *reader, o *Object, data Value) {
		if !data.Valid() {
			return
		}
		o.PointCloud = r.pointCloud(data)
		o.Materials = r.slots(o.Value, o.PointCloud.Materials)
	}
}

func (r *reader) pointCloud(v Value) *PointCloud {
	defer r.within(v.Block())()
	pc := &PointCloud{Name: v.IDName(), Value: v}
	if v.Sub("id").Ptr("lib") != 0 {
		r.warn("linked_library", pc.Name, "the point cloud is linked from another file and is left out%s", keepGLTF)
		return pc
	}
	n := int(v.Int("totpoint", "points_num"))
	for _, a := range r.attrs(v, [][]string{{"pdata", "point_data"}}, nil) {
		if a.domain != domainPoint {
			continue
		}
		switch {
		case a.name == "position" && a.kind == "float3":
			if fs := r.floats(&a, n, 3); fs != nil {
				pc.Positions = make([][3]float32, n)
				for i := range pc.Positions {
					pc.Positions[i] = [3]float32{fs[i*3], fs[i*3+1], fs[i*3+2]}
				}
			}
		case a.name == "radius" && a.kind == "float":
			pc.Radius = r.floats(&a, n, 1)
		default:
			comps, ok := kindComponents[a.kind]
			if !ok {
				continue
			}
			out := Attribute{Name: a.name, Domain: domainNames[domainPoint], Type: a.kind, Components: comps}
			if comps > 0 {
				if out.Values = r.attrValues(&a, n, comps); out.Values == nil {
					continue
				}
			}
			pc.Attributes = append(pc.Attributes, out)
		}
	}
	if len(pc.Positions) != n {
		r.warn("point_cloud", pc.Name, "the point cloud's %d point positions could not be read", n)
		return &PointCloud{Name: pc.Name, Value: v}
	}
	if pc.Radius == nil {
		pc.Radius = make([]float32, n)
		for i := range pc.Radius {
			pc.Radius[i] = defaultPointRadius
		}
	}
	for _, p := range r.f.Pointers(v.Deref("mat")) {
		var mat *Material
		if b := r.f.ResolveID(p); b != nil {
			mat = r.material(r.f.View(b))
		}
		pc.Materials = append(pc.Materials, mat)
	}
	pc.Materials = upTo(pc.Materials, int(v.Int("totcol")))
	return pc
}

// Curves is a Curves object's curves as Blender's CurvesGeometry keeps them: the control points of every curve in one run, and the curves' types and settings.
type Curves struct {
	Name string
	// Offsets bounds the curves' points: curve c has points Offsets[c] up to Offsets[c+1], and Offsets ends with the point count.
	Offsets   []int32
	Positions [][3]float32
	// Radius is each point's radius, 0 for every point when the curves store none, as Blender reads them.
	Radius []float32
	// Types is each curve's type, CurveCatmullRom unless the curves store another: CurvePoly, CurveBezier or CurveNURBS.
	Types []int8
	// Resolution is each curve's number of evaluated segments per control segment, 12 unless the curves store another.
	Resolution []int32
	// Cyclic is whether each curve closes, false unless the curves store it.
	Cyclic []bool
	// HandleLeft and HandleRight are the points' Bézier handles, nil when the curves store none, and HandleTypeLeft and HandleTypeRight their types, HandleFree unless the curves store another: HandleAuto, HandleVector or HandleAlign.
	HandleLeft, HandleRight         [][3]float32
	HandleTypeLeft, HandleTypeRight []int8
	// NURBSOrder is each curve's NURBS order, 4 unless the curves store another, NURBSWeight each point's NURBS weight, 1 unless the curves store another, and KnotsMode each curve's knots, KnotsNormal unless the curves store another: KnotsEndpoint, KnotsBezier, KnotsEndpointBezier or KnotsCustom.
	NURBSOrder  []int8
	NURBSWeight []float32
	KnotsMode   []int8
	// NormalMode is how each curve's normals turn along it: NormalMinimumTwist unless the curves store another, NormalZUp or NormalFree.
	NormalMode []int8
	// Stored names the attributes above that the curves store even where every value is the one curves without the attribute have, for a node that reads an attribute by its name; nil when Read does not say, as of a Curves object.
	Stored []string
	// Attributes holds the curves' other point and curve attributes, Domain "point" or "curve", in the file's order; Blender's own, whose names start with a dot, and those of Bézier handles and NURBS curves are left out.
	Attributes []Attribute
	// Materials are the curves' own material slots.
	Materials []*Material
	Value     Value
}

// defaultCurveResolution is the resolution Blender gives curves that do not store one.
const defaultCurveResolution = 12

// defaultNURBSOrder is the NURBS order Blender gives curves that do not store one.
const defaultNURBSOrder = 4

// The Bézier handle types of Curves.HandleTypeLeft and HandleTypeRight.
const (
	HandleFree   = 0
	HandleAuto   = 1
	HandleVector = 2
	HandleAlign  = 3
)

// The NURBS knots of Curves.KnotsMode.
const (
	KnotsNormal         = 0
	KnotsEndpoint       = 1
	KnotsBezier         = 2
	KnotsEndpointBezier = 3
	KnotsCustom         = 4
)

// The ways a curve's normals turn along it, of Curves.NormalMode.
const (
	NormalMinimumTwist = 0
	NormalZUp          = 1
	NormalFree         = 2
)

// curvesBuiltins are the point and curve attributes Curves holds in its own fields, or leaves out as Bézier and NURBS settings.
var curvesBuiltins = map[string]bool{"position": true, "radius": true, "curve_type": true, "resolution": true, "cyclic": true, "handle_left": true, "handle_right": true, "handle_type_left": true, "handle_type_right": true, "nurbs_order": true, "nurbs_weight": true, "knots_mode": true, "normal_mode": true}

// IsCurvesBuiltin reports whether name is a point or curve attribute Curves holds in its own fields or leaves out, rather than in Attributes.
func IsCurvesBuiltin(name string) bool { return curvesBuiltins[name] }

func init() {
	objectReaders["curves"] = func(r *reader, o *Object, data Value) {
		if !data.Valid() {
			return
		}
		o.Curves = r.curves(data)
		o.Materials = r.slots(o.Value, o.Curves.Materials)
	}
}

func (r *reader) curves(v Value) *Curves {
	defer r.within(v.Block())()
	c := &Curves{Name: v.IDName(), Value: v}
	if v.Sub("id").Ptr("lib") != 0 {
		r.warn("linked_library", c.Name, "the curves are linked from another file and are left out%s", keepGLTF)
		return c
	}
	geo := v.Sub("geometry")
	np, nc := int(geo.Int("point_size", "point_num")), int(geo.Int("curve_size", "curve_num"))
	offsets := r.f.Int32s(geo.Deref("curve_offsets"))
	if nc == 0 {
		return r.curveMaterials(v, c)
	}
	if nc < 0 || len(offsets) < nc+1 || offsets[0] != 0 || int(offsets[nc]) != np || !slices.IsSorted(offsets[:nc+1]) {
		r.warn("curves", c.Name, "the curves' offsets do not bound their %d points, and they are left out", np)
		return c
	}
	c.Offsets = slices.Clone(offsets[:nc+1])
	for _, a := range r.attrs(geo, [][]string{{"point_data"}, nil, nil, nil, {"curve_data"}}, nil) {
		n := np
		switch a.domain {
		case domainPoint:
		case curveDomain:
			n = nc
		default:
			continue
		}
		switch {
		case a.domain == domainPoint && a.name == "position" && a.kind == "float3":
			if fs := r.floats(&a, np, 3); fs != nil {
				c.Positions = make([][3]float32, np)
				for i := range c.Positions {
					c.Positions[i] = [3]float32{fs[i*3], fs[i*3+1], fs[i*3+2]}
				}
			}
		case a.domain == domainPoint && a.name == "radius" && a.kind == "float":
			c.Radius = r.floats(&a, np, 1)
		case a.domain == curveDomain && a.name == "curve_type" && a.kind == "int8":
			c.Types = r.int8s(&a, nc)
		case a.domain == curveDomain && a.name == "resolution" && a.kind == "int32":
			c.Resolution = r.int32s(&a, nc, 1)
			for i, n := range c.Resolution {
				if n > MaxGrown/int32(max(np, 1)) && n > defaultCurveResolution {
					r.warn("curves", c.Name, "curve %d's resolution is %d, too high to evaluate, and is read as %d", i, n, defaultCurveResolution)
					c.Resolution[i] = defaultCurveResolution
				}
			}
		case a.domain == curveDomain && a.name == "cyclic" && a.kind == "bool":
			c.Cyclic = r.bools(&a, nc)
		case a.domain == domainPoint && (a.name == "handle_left" || a.name == "handle_right") && a.kind == "float3":
			if fs := r.floats(&a, np, 3); fs != nil {
				h := make([][3]float32, np)
				for i := range h {
					h[i] = [3]float32{fs[i*3], fs[i*3+1], fs[i*3+2]}
				}
				if a.name == "handle_left" {
					c.HandleLeft = h
				} else {
					c.HandleRight = h
				}
			}
		case a.domain == domainPoint && (a.name == "handle_type_left" || a.name == "handle_type_right") && a.kind == "int8":
			if t := r.int8s(&a, np); t != nil {
				if a.name == "handle_type_left" {
					c.HandleTypeLeft = t
				} else {
					c.HandleTypeRight = t
				}
			}
		case a.domain == domainPoint && a.name == "nurbs_weight" && a.kind == "float":
			c.NURBSWeight = r.floats(&a, np, 1)
		case a.domain == curveDomain && a.name == "nurbs_order" && a.kind == "int8":
			c.NURBSOrder = r.int8s(&a, nc)
		case a.domain == curveDomain && a.name == "knots_mode" && a.kind == "int8":
			c.KnotsMode = r.int8s(&a, nc)
		case a.domain == curveDomain && a.name == "normal_mode" && a.kind == "int8":
			c.NormalMode = r.int8s(&a, nc)
		case curvesBuiltins[a.name] || strings.HasPrefix(a.name, "."):
		default:
			comps, ok := kindComponents[a.kind]
			if !ok {
				continue
			}
			out := Attribute{Name: a.name, Domain: "point", Type: a.kind, Components: comps}
			if a.domain == curveDomain {
				out.Domain = "curve"
			}
			if comps > 0 {
				if out.Values = r.attrValues(&a, n, comps); out.Values == nil {
					continue
				}
			}
			c.Attributes = append(c.Attributes, out)
		}
	}
	if len(c.Positions) != np {
		r.warn("curves", c.Name, "the curves' %d point positions could not be read, and they are left out", np)
		return &Curves{Name: c.Name, Value: v}
	}
	if c.Radius == nil {
		c.Radius = make([]float32, np)
	}
	if c.Types == nil {
		c.Types = make([]int8, nc)
	}
	if c.Resolution == nil {
		c.Resolution = make([]int32, nc)
		for i := range c.Resolution {
			c.Resolution[i] = defaultCurveResolution
		}
	}
	if c.Cyclic == nil {
		c.Cyclic = make([]bool, nc)
	}
	if c.HandleTypeLeft == nil {
		c.HandleTypeLeft = make([]int8, np)
	}
	if c.HandleTypeRight == nil {
		c.HandleTypeRight = make([]int8, np)
	}
	if c.NURBSOrder == nil {
		c.NURBSOrder = make([]int8, nc)
		for i := range c.NURBSOrder {
			c.NURBSOrder[i] = defaultNURBSOrder
		}
	}
	if c.NURBSWeight == nil {
		c.NURBSWeight = make([]float32, np)
		for i := range c.NURBSWeight {
			c.NURBSWeight[i] = 1
		}
	}
	if c.KnotsMode == nil {
		c.KnotsMode = make([]int8, nc)
	}
	if c.NormalMode == nil {
		c.NormalMode = make([]int8, nc)
	}
	return r.curveMaterials(v, c)
}

// curveMaterials reads the material slots of curves v into c.
func (r *reader) curveMaterials(v Value, c *Curves) *Curves {
	for _, p := range r.f.Pointers(v.Deref("mat")) {
		var mat *Material
		if b := r.f.ResolveID(p); b != nil {
			mat = r.material(r.f.View(b))
		}
		c.Materials = append(c.Materials, mat)
	}
	c.Materials = upTo(c.Materials, int(v.Int("totcol")))
	return c
}

// Geometry returns what a Geometry Nodes tree that reads object o gets of it before its modifiers: its mesh, or a mesh without elements that carries a Curves object's curves, a point cloud's points, or the curves of a curve or text object Blender gives no faces (SplineCurves); nil for an object with none of them.
func (o *Object) Geometry() *Mesh {
	if o.Curves != nil {
		return &Mesh{Name: o.Curves.Name, Materials: o.Curves.Materials, Curves: o.Curves}
	}
	if pc := o.PointCloud; pc != nil {
		return &Mesh{Name: pc.Name, Materials: pc.Materials, Points: pc}
	}
	// Without modifiers to run on them, reading the control points cannot fail.
	if m, _ := o.SplineCurves(nil); m != nil {
		return m
	}
	return o.Mesh
}

// GivesCurves reports whether Blender 5.2 gives a Geometry Nodes tree that reads curve or text object o its splines as curves, rather than the mesh it draws: it has no bevel depth, extrusion or bevel object, and is not a 2D curve that fills on either side, even one with nothing to fill. A surface object always gives its mesh.
func (o *Object) GivesCurves() bool {
	cu := o.Value.Get("data")
	if (o.Type != "curve" && o.Type != "text") || o.Mesh == nil || !cu.Valid() {
		return false
	}
	flag := cu.Int("flag")
	filled := flag&cu3D == 0 && flag&(cuFront|cuBack) != 0
	return !filled && cu.Float("ext1") <= 0 && cu.Float("ext2") <= 0 && (cu.Int("bevel_mode") != bevelObject || cu.Deref("bevobj") == nil)
}

// SplineCurves returns a mesh without elements that carries the splines of an object that GivesCurves as the curves Blender makes of them, nil for another object. The modifiers Blender runs on the control points (PointModifiers), its own or those of the curve a text follows, move them through eval first; a nil eval leaves them where they are saved.
func (o *Object) SplineCurves(eval PointEval) (*Mesh, error) {
	if !o.GivesCurves() {
		return nil, nil
	}
	splines := o.glyphs
	if o.Type == "curve" {
		c := o.Curve()
		if eval != nil {
			var err error
			if c, err = o.DeformedCurve(eval); err != nil {
				return nil, err
			}
		}
		splines = c.Splines
	} else if eval != nil && o.text != nil {
		r, err := o.movedOutlines(eval)
		if err != nil {
			return nil, err
		}
		if r.moved != nil {
			splines = o.laidOut(r)
		}
	}
	cu := o.Value.Get("data")
	c := curvesOf(splines)
	if o.Type == "text" {
		i := 0
		for _, s := range splines {
			for _, p := range s.Points {
				if s.Type == blendcurve.Bezier && p.Smooth() {
					c.HandleTypeLeft[i], c.HandleTypeRight[i] = HandleAlign, HandleAlign
				}
				i++
			}
		}
	}
	c.Name, c.Materials, c.Value = cu.IDName(), o.Mesh.Materials, cu
	if twist := blendcurve.TwistMode(cu.Int("twist_mode")); twist == blendcurve.ZUp || twist == blendcurve.Tangent {
		for i := range c.NormalMode {
			c.NormalMode[i] = NormalZUp
		}
	}
	return &Mesh{Name: c.Name, Materials: c.Materials, Curves: c}, nil
}

// curvesOf returns splines as curves, storing the attributes Blender 5.2 stores on the curves it makes of a curve object's splines: always the curve types, cyclic flags, radii, tilts and normal modes; the resolutions when a spline is Bezier or NURBS; the handles when one is Bezier and the NURBS settings when one is NURBS. A poly spline keeps the default resolution, whatever its own, and what is not a spline's kind of setting stays at its default.
func curvesOf(splines []blendcurve.Spline) *Curves {
	n := 0
	bezier, nurbs := false, false
	for _, s := range splines {
		n += len(s.Points)
		bezier = bezier || s.Type == blendcurve.Bezier
		nurbs = nurbs || s.Type == blendcurve.NURBS
	}
	c := &Curves{Offsets: []int32{0}, Stored: []string{"curve_type", "cyclic", "radius", "normal_mode"}, NormalMode: make([]int8, len(splines)), HandleTypeLeft: make([]int8, n), HandleTypeRight: make([]int8, n)}
	if bezier || nurbs {
		c.Stored = append(c.Stored, "resolution")
	}
	if bezier {
		c.Stored = append(c.Stored, "handle_left", "handle_right", "handle_type_left", "handle_type_right")
		c.HandleLeft, c.HandleRight = make([][3]float32, n), make([][3]float32, n)
	}
	if nurbs {
		c.Stored = append(c.Stored, "nurbs_weight", "nurbs_order", "knots_mode")
	}
	tilt := Attribute{Name: "tilt", Domain: "point", Type: "float", Components: 1}
	side := func(vector, auto, aligned bool) int8 {
		switch {
		case vector:
			return HandleVector
		case auto:
			return HandleAuto
		case aligned:
			return HandleAlign
		}
		return HandleFree
	}
	i := 0
	for _, s := range splines {
		kind, res, order, knots := int8(CurvePoly), int32(defaultCurveResolution), int8(defaultNURBSOrder), int8(KnotsNormal)
		switch s.Type {
		case blendcurve.Bezier:
			kind, res = CurveBezier, int32(s.U.Resolution)
		case blendcurve.NURBS:
			kind, res, order = CurveNURBS, int32(s.U.Resolution), int8(s.U.Order)
			if s.U.Endpoint {
				knots |= KnotsEndpoint
			}
			if s.U.BezierKnots {
				knots |= KnotsBezier
			}
		}
		for _, p := range s.Points {
			w := float32(1)
			switch s.Type {
			case blendcurve.Bezier:
				c.HandleLeft[i], c.HandleRight[i] = vec32(p.Left), vec32(p.Right)
				c.HandleTypeLeft[i], c.HandleTypeRight[i] = side(p.LeftVector, p.LeftAuto, p.LeftAligned), side(p.RightVector, p.RightAuto, p.RightAligned)
			case blendcurve.NURBS:
				w = float32(p.Weight)
			}
			c.Positions = append(c.Positions, vec32(p.Pos))
			c.Radius = append(c.Radius, float32(p.Radius))
			c.NURBSWeight = append(c.NURBSWeight, w)
			tilt.Values = append(tilt.Values, float32(p.Tilt))
			i++
		}
		c.Offsets = append(c.Offsets, int32(i))
		c.Types, c.Resolution, c.Cyclic = append(c.Types, kind), append(c.Resolution, res), append(c.Cyclic, s.U.Cyclic)
		c.NURBSOrder, c.KnotsMode = append(c.NURBSOrder, order), append(c.KnotsMode, knots)
	}
	c.Attributes = []Attribute{tilt}
	return c
}
