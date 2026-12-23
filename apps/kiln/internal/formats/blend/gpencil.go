package blend

import "slices"

// Grease Pencil was read from the DNA the file carries (DNA_grease_pencil_types.h and DNA_material_types.h for the flag and enum values), the Blender manual and the behaviour of Blender 5.2 observed through bpy, without reference to Blender's source; the gpencil fixture in testdata holds it to that behaviour.

// GreasePencil is a Grease Pencil object's data, as Blender 4.3 and later store it: layers that each show one drawing at a time, keyed on the timeline, and the drawings, each a set of strokes.
type GreasePencil struct {
	Name string
	// Layers are the layers in drawing order, bottom first, those in layer groups in their place in the tree.
	Layers []GreasePencilLayer
	// Drawings are the drawings layers' frames show, by index; nil where the slot holds a reference to another Grease Pencil object's drawings, which is not read.
	Drawings []*Drawing
	// Materials are the data's own material slots; a material's GreasePencil holds its stroke and fill settings.
	Materials []*Material
	// Anim is what animates the data, such as a layer's opacity.
	Anim *AnimData
	// Depth3D says strokes are drawn in the order of their depth in 3D rather than in layer and stroke order (the Stroke Depth Order).
	Depth3D bool
	Value   Value
}

// GreasePencilLayer is one layer of a Grease Pencil object.
type GreasePencilLayer struct {
	Name string
	// Hidden says the layer, or a group it is in, is hidden.
	Hidden bool
	// Groups are the names of the layer groups the layer is in, outermost first.
	Groups []string
	// Pass is the layer's pass index, which modifiers can be limited to.
	Pass int
	// Opacity scales the alpha of everything the layer draws.
	Opacity float32
	// Translation, Rotation (XYZ Euler, radians) and Scale place the layer's drawings in the object; Matrix is their transform.
	Translation, Rotation, Scale [3]float32
	Matrix                       Mat4
	// Frames are the layer's keys in frame order: each shows its drawing from its frame until the next key, and the layer shows nothing before its first key.
	Frames []GreasePencilFrame
}

// GreasePencilFrame is a key on a layer's timeline: from Frame on the layer shows Drawings[Drawing], or nothing when Drawing is -1, an end key.
type GreasePencilFrame struct {
	Frame   int
	Drawing int
}

// At returns the index of the drawing the layer shows at frame, -1 for none.
func (l *GreasePencilLayer) At(frame float64) int {
	d := -1
	for _, k := range l.Frames {
		if float64(k.Frame) > frame {
			break
		}
		d = k.Drawing
	}
	return d
}

// Drawing is one drawing: its strokes in drawing order.
type Drawing struct {
	Strokes []Stroke
	// VertexGroups are the names of the vertex groups the strokes' Weights index.
	VertexGroups []string
	// CurveOffsets and Attributes are the drawing as the curves geometry it is: the first point of each stroke and, last, the point count, and every generic point and curve attribute as Mesh.Attributes holds them, domain point or curve.
	CurveOffsets []int32
	Attributes   []Attribute
}

// Stroke is one stroke of a drawing, with a value per point.
type Stroke struct {
	// Positions are in the layer's space.
	Positions [][3]float32
	// Radius is each point's radius and Opacity its alpha.
	Radius, Opacity []float32
	// Colors are the points' vertex colours, linear RGBA, nil when the drawing has none: the alpha mixes the colour over the material's stroke colour.
	Colors [][4]float32
	// Cyclic says the stroke closes back to its first point.
	Cyclic bool
	// Material indexes the object's material slots.
	Material int
	// FillColor is the stroke's own fill colour, linear RGBA, whose alpha mixes it over the material's fill colour; FillOpacity scales the fill's alpha.
	FillColor   [4]float32
	FillOpacity float32
	// Type is the stroke's curve type: CurvePoly, CurveCatmullRom, CurveBezier or CurveNURBS.
	Type int
	// Weights are each point's vertex group weights, nil when the drawing has none.
	Weights [][]Weight
	// InitTime is when the stroke was drawn, in seconds, and DeltaTime each point's time after it (the init_time and delta_time attributes), nil when the drawing has none.
	InitTime  float32
	DeltaTime []float32
}

// Curve types (the curve_type attribute), as Blender numbers them.
const (
	CurveCatmullRom = 0
	CurvePoly       = 1
	CurveBezier     = 2
	CurveNURBS      = 3
)

// GreasePencilStyle is a material's Grease Pencil settings.
type GreasePencilStyle struct {
	// Stroke and Fill say the material draws strokes and fills; Hidden that it draws nothing.
	Stroke, Fill, Hidden bool
	// Color is the stroke colour and FillColor the fill colour, linear RGBA.
	Color, FillColor [4]float32
	// Mode is the line's kind: GPLine, GPDots or GPSquares; StrokeStyle and FillStyle say a stroke or fill is a texture or gradient rather than solid colour.
	Mode                   int
	StrokeStyle, FillStyle int
	// Pass is the material's pass index, which modifiers can be limited to.
	Pass int
}

// Material Grease Pencil line modes (MaterialGPencilStyle.mode), and the solid stroke and fill styles.
const (
	GPLine     = 0
	GPDots     = 1
	GPSquares  = 2
	GPSolid    = 0
	gpMatHide  = 1 << 1
	gpMatStrok = 1 << 8
	gpMatFill  = 1 << 9
)

// readGPStyle reads a material's Grease Pencil settings, nil when it has none.
func readGPStyle(v Value) *GreasePencilStyle {
	st := v.Get("gp_style")
	if !st.Valid() {
		return nil
	}
	rgba := func(name string) [4]float32 {
		var c [4]float32
		for i, x := range st.Floats(name) {
			if i < 4 {
				c[i] = float32(x)
			}
		}
		return c
	}
	flag := st.Int("flag")
	return &GreasePencilStyle{
		Stroke: flag&gpMatStrok != 0, Fill: flag&gpMatFill != 0, Hidden: flag&gpMatHide != 0,
		Color: rgba("stroke_rgba"), FillColor: rgba("fill_rgba"),
		Mode: int(st.Int("mode")), StrokeStyle: int(st.Int("stroke_style")), FillStyle: int(st.Int("fill_style")),
		Pass: int(st.Int("index")),
	}
}

// defaultStrokeRadius is the radius Blender gives a Grease Pencil point without a radius attribute.
const defaultStrokeRadius = 0.01

// Layer tree node flags and types (GreasePencilLayerTreeNode), layer blend modes and drawing types.
const (
	gpNodeHide      = 1 << 0
	gpNodeHideMasks = 1 << 7
	gpNodeLayer     = 0
	gpBlendNone     = 0
	gpDrawing       = 0
	gpStrokeOrder3D = 1 << 2
)

// curveDomain is the curve domain of a curves geometry's attributes, and layerDomain the layer domain of a Grease Pencil's.
const (
	curveDomain = 4
	layerDomain = 6
)

func init() {
	objectReaders["grease_pencil"] = func(r *reader, o *Object, data Value) {
		if !data.Valid() {
			return
		}
		// Object type 26 is the Grease Pencil Blender 4.2 and earlier wrote, 30 the one 4.3 and later write.
		if o.Value.Int("type") != 30 {
			r.warn("object_type", o.Name, "the legacy Grease Pencil object is left out; open and save the file in Blender 4.3 or later to convert it%s", keepGLTF)
			return
		}
		o.GreasePencil = r.greasePencil(o.Name, data)
		o.Materials = r.slots(o.Value, o.GreasePencil.Materials)
	}
}

func (r *reader) greasePencil(object string, v Value) *GreasePencil {
	defer r.within(v.Block())()
	f := r.f
	gp := &GreasePencil{Name: v.IDName(), Depth3D: v.Int("flag")&gpStrokeOrder3D != 0, Value: v}
	if v.Sub("id").Ptr("lib") != 0 {
		r.warn("linked_library", gp.Name, "the Grease Pencil data is linked from another file and is left out%s", keepGLTF)
		return gp
	}
	gp.Anim = r.animData(v)
	n := int(v.Int("drawing_array_size"))
	for i, p := range f.Pointers(v.Deref("drawing_array")) {
		if i >= n {
			break
		}
		b := f.Resolve(v.Block(), p)
		if b == nil || f.ViewAs(b, "GreasePencilDrawingBase").Int("type") != gpDrawing {
			r.warn("grease_pencil", object, "a drawing that references another Grease Pencil object is left out")
			gp.Drawings = append(gp.Drawings, nil)
			continue
		}
		gp.Drawings = append(gp.Drawings, r.drawing(object, f.ViewAs(b, "GreasePencilDrawing").Sub("geometry")))
	}
	if root := v.Deref("root_group_ptr"); root != nil {
		r.layerTree(gp, object, f.ViewAs(root, "GreasePencilLayerTreeGroup"), false, nil)
	}
	for _, a := range r.attrs(v, [][]string{nil, nil, nil, nil, nil, nil, {"layers_data"}}, nil) {
		if a.domain == layerDomain && a.name == "pass_index" && a.kind == "int32" {
			for i, p := range r.int32s(&a, len(gp.Layers), 1) {
				gp.Layers[i].Pass = int(p)
			}
		}
	}
	for _, p := range f.Pointers(v.Deref("material_array")) {
		var mat *Material
		if b := f.ResolveID(p); b != nil {
			mat = r.material(f.View(b))
		}
		gp.Materials = append(gp.Materials, mat)
	}
	if k := int(v.Int("material_array_size")); len(gp.Materials) > k {
		gp.Materials = gp.Materials[:k]
	}
	return gp
}

// layerTree adds the layers of group g to gp in drawing order, hidden when the group or one it is in is hidden; groups names the groups g is in and g itself, outermost first.
func (r *reader) layerTree(gp *GreasePencil, object string, g Value, hidden bool, groups []string) {
	for _, c := range g.List("children") {
		node := c.As("GreasePencilLayerTreeNode")
		flag := node.Int("flag")
		hide := hidden || flag&gpNodeHide != 0
		if node.Int("type") != gpNodeLayer {
			r.layerTree(gp, object, c.As("GreasePencilLayerTreeGroup"), hide, append(slices.Clip(groups), node.CString("name")))
			continue
		}
		v := c.As("GreasePencilLayer")
		l := GreasePencilLayer{Name: node.CString("name"), Hidden: hide, Groups: groups, Opacity: float32(v.Float("opacity"))}
		for i := range 3 {
			l.Translation[i] = float32(at(v.Floats("translation"), i))
			l.Rotation[i] = float32(at(v.Floats("rotation"), i))
			l.Scale[i] = float32(at(v.Floats("scale"), i))
		}
		t, e, s := v.Floats("translation"), v.Floats("rotation"), v.Floats("scale")
		l.Matrix = compose([3]float64{at(t, 0), at(t, 1), at(t, 2)}, eulerRot(e, 1), [3]float64{at(s, 0), at(s, 1), at(s, 2)})
		fs := v.Sub("frames_storage")
		keys := r.f.Int32s(fs.Deref("keys"))
		frames := r.f.ElemsAs(fs.Deref("values"), "GreasePencilFrame")
		for i := range min(len(keys), len(frames), int(fs.Int("size", "num"))) {
			d := int(frames[i].Int("drawing_index"))
			if d >= len(gp.Drawings) {
				d = -1
			}
			l.Frames = append(l.Frames, GreasePencilFrame{Frame: int(keys[i]), Drawing: d})
		}
		if v.Ptr("parent") != 0 {
			r.warn("grease_pencil", object, "layer %s is parented to another object, which is left out; it is placed by its own transform", l.Name)
		}
		if bm := v.Int("blend_mode"); bm != gpBlendNone {
			r.warn("grease_pencil", object, "layer %s blends with blend mode %d, which is drawn as a regular layer", l.Name, bm)
		}
		if len(v.List("masks")) > 0 && flag&gpNodeHideMasks == 0 {
			r.warn("grease_pencil", object, "layer %s is masked by other layers, which is left out", l.Name)
		}
		gp.Layers = append(gp.Layers, l)
	}
}

// drawing reads a drawing's strokes from its curves geometry: curve_offsets bound each stroke's points, and the point and curve attributes give their values.
func (r *reader) drawing(object string, geo Value) *Drawing {
	d := &Drawing{}
	np, nc := int(geo.Int("point_size")), int(geo.Int("curve_size"))
	offsets := r.f.Int32s(geo.Deref("curve_offsets"))
	if nc == 0 || len(offsets) < nc+1 || int(offsets[nc]) != np {
		return d
	}
	var pos, radius, opacity, colors, fill, fillOpacity []float32
	var cyclic []bool
	var material []int32
	var types []byte
	var weights [][]Weight
	var initTime, deltaTime []float32
	d.CurveOffsets = offsets[:nc+1]
	for _, a := range r.attrs(geo, [][]string{{"point_data"}, nil, nil, nil, {"curve_data"}}, nil) {
		if comps, ok := kindComponents[a.kind]; ok && (a.domain == domainPoint || a.domain == curveDomain) {
			out := Attribute{Name: a.name, Domain: "point", Type: a.kind, Components: comps}
			n := np
			if a.domain == curveDomain {
				out.Domain, n = "curve", nc
			}
			if comps > 0 {
				out.Values = r.attrValues(&a, n, comps)
			}
			if comps == 0 || out.Values != nil {
				d.Attributes = append(d.Attributes, out)
			}
		}
		switch a.domain {
		case domainPoint:
			switch {
			case a.kind == "MDeformVert":
				if dverts := r.f.ElemsAs(a.block, "MDeformVert"); len(dverts) == np {
					weights = make([][]Weight, np)
					for i, dv := range dverts {
						for _, w := range r.f.ElemsAs(dv.Deref("dw"), "MDeformWeight") {
							weights[i] = append(weights[i], Weight{Group: int(w.Int("def_nr")), Weight: float32(w.Float("weight"))})
						}
					}
				}
			case a.name == "position" && a.kind == "float3":
				pos = r.floats(&a, np, 3)
			case a.name == "radius" && a.kind == "float":
				radius = r.floats(&a, np, 1)
			case a.name == "opacity" && a.kind == "float":
				opacity = r.floats(&a, np, 1)
			case a.name == "vertex_color" && a.kind == "float_color":
				colors = r.floats(&a, np, 4)
			case a.name == "delta_time" && a.kind == "float":
				deltaTime = r.floats(&a, np, 1)
			}
		case curveDomain:
			switch {
			case a.name == "cyclic" && a.kind == "bool":
				cyclic = r.bools(&a, nc)
			case a.name == "material_index" && a.kind == "int32":
				material = r.int32s(&a, nc, 1)
			case a.name == "fill_color" && a.kind == "float_color":
				fill = r.floats(&a, nc, 4)
			case a.name == "fill_opacity" && a.kind == "float":
				fillOpacity = r.floats(&a, nc, 1)
			case a.name == "curve_type" && a.kind == "int8":
				types = r.raw(&a, nc, 1)
			case a.name == "init_time" && a.kind == "float":
				initTime = r.floats(&a, nc, 1)
			}
		}
	}
	if pos == nil {
		r.warn("grease_pencil", object, "a drawing's %d point positions could not be read and it is left out", np)
		return &Drawing{}
	}
	for _, g := range geo.List("vertex_group_names") {
		d.VertexGroups = append(d.VertexGroups, g.String("name"))
	}
	for c := range nc {
		lo, hi := int(offsets[c]), int(offsets[c+1])
		if lo < 0 || hi < lo || hi > np {
			continue
		}
		s := Stroke{Type: CurvePoly, FillOpacity: 1}
		for i := lo; i < hi; i++ {
			s.Positions = append(s.Positions, [3]float32{pos[i*3], pos[i*3+1], pos[i*3+2]})
			s.Radius = append(s.Radius, orDefault(radius, i, defaultStrokeRadius))
			s.Opacity = append(s.Opacity, orDefault(opacity, i, 1))
			if colors != nil {
				s.Colors = append(s.Colors, [4]float32{colors[i*4], colors[i*4+1], colors[i*4+2], colors[i*4+3]})
			}
			if weights != nil {
				s.Weights = append(s.Weights, weights[i])
			}
			if deltaTime != nil {
				s.DeltaTime = append(s.DeltaTime, deltaTime[i])
			}
		}
		s.InitTime = orDefault(initTime, c, 0)
		if cyclic != nil {
			s.Cyclic = cyclic[c]
		}
		if material != nil {
			s.Material = int(material[c])
		}
		if fill != nil {
			s.FillColor = [4]float32{fill[c*4], fill[c*4+1], fill[c*4+2], fill[c*4+3]}
		}
		s.FillOpacity = orDefault(fillOpacity, c, 1)
		if types != nil {
			s.Type = int(int8(types[c]))
		}
		d.Strokes = append(d.Strokes, s)
	}
	return d
}

// orDefault returns vs[i], or def when the attribute is absent.
func orDefault(vs []float32, i int, def float32) float32 {
	if vs == nil {
		return def
	}
	return vs[i]
}
