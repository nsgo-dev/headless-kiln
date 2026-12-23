package blend

import (
	"slices"
	"strings"
)

// The legacy Grease Pencil was read from the DNA the file carries (bGPdata, bGPDlayer, bGPDframe, bGPDstroke and bGPDspoint) and from what Blender 5.2 converts files that Blender 4.2 saved to, observed through bpy, without reference to Blender's source; the gpencil2 fixture in testdata holds it to that conversion.

// GreasePencilLegacy is what Blender 4.3 and later add to the end of a legacy Grease Pencil object's modifier stack when they convert it: a Tint modifier on the strokes and fills of each layer with a tint, then a Thickness modifier scaling every radius by the data's thickness scale.
type GreasePencilLegacy struct {
	// Tints are each layer's tint by layer index, linear RGB with the factor as alpha; a factor of 0 adds no modifier.
	Tints [][4]float32
	// ThicknessScale scales every radius after the tints; 1, or 0 in a file without it, adds no modifier.
	ThicknessScale float32
}

// Legacy Grease Pencil flags: the data's (bGPdata.flag and draw_mode), a layer's (bGPDlayer.flag) and a stroke's (bGPDstroke.flag).
const (
	gp2ScreenSpace   = 1 << 15
	gp2Draw3D        = 1
	gp2LayerHide     = 1 << 0
	gp2LayerUseMasks = 1 << 13
	gp2StrokeCyclic  = 1 << 7
	gp2ParentBone    = 7
)

// gp2PixelRadius is the radius Blender gives a point of a legacy stroke one pixel thick at full pressure.
const gp2PixelRadius = 1.0 / 2000

// gp2Modifiers names the legacy Grease Pencil modifiers by their SDNA struct name without GpencilModifierData, as Blender's interface does.
var gp2Modifiers = map[string]string{"Noise": "Noise", "Subdiv": "Subdivide", "Thick": "Thickness", "Tint": "Tint", "Array": "Array", "Build": "Build", "Opacity": "Opacity", "Color": "Hue/Saturation", "Lattice": "Lattice", "Simplify": "Simplify", "Smooth": "Smooth", "Hook": "Hook", "Offset": "Offset", "Mirror": "Mirror", "Armature": "Armature", "Time": "Time Offset", "Multiply": "Multiple Strokes", "Texture": "Texture Mapping", "Lineart": "Line Art", "Length": "Length", "WeightProx": "Vertex Weight Proximity", "WeightAngle": "Vertex Weight Angle", "Dash": "Dot Dash", "Shrinkwrap": "Shrinkwrap", "Envelope": "Envelope", "Outline": "Outline"}

// greasePencil2 reads the data of legacy Grease Pencil object o (bGPdata, written by Blender 4.2 and earlier) as Blender 4.3 and later convert it: each frame of a layer becomes a key showing a drawing of its own, and each stroke a poly curve whose points' radius is their pressure times the stroke's thickness in pixels times gp2PixelRadius, their opacity their strength and their vertex colour and the stroke's fill colour as they were. The layers' tints and the data's thickness scale go to Legacy; a layer's thickness change, which the conversion turns into a Geometry Nodes modifier that changes nothing, and the object's legacy modifiers, which kiln does not read, are reported.
func (r *reader) greasePencil2(o *Object, v Value) *GreasePencil {
	defer r.within(v.Block())()
	object := o.Name
	gp := &GreasePencil{Name: v.IDName(), Depth3D: v.Int("draw_mode") == gp2Draw3D, Value: v, Legacy: &GreasePencilLegacy{ThicknessScale: float32(v.Float("pixfactor"))}}
	for _, md := range o.Value.List("greasepencil_modifiers") {
		kind := strings.TrimSuffix(md.Type(), "GpencilModifierData")
		if n, ok := gp2Modifiers[kind]; ok {
			kind = n
		}
		r.warn("modifier", object, "the legacy %s modifier %s is left out; open and save the file in Blender 4.3 or later to convert it", kind, md.Sub("modifier").String("name"))
	}
	if v.Sub("id").Ptr("lib") != 0 {
		r.warn("linked_library", gp.Name, "the Grease Pencil data is linked from another file and is left out%s", keepGLTF)
		return gp
	}
	gp.Anim = r.animData(v)
	if v.Int("flag")&gp2ScreenSpace != 0 {
		r.warn("grease_pencil", object, "the strokes' thickness is in screen space, which is read as in the world")
	}
	var groups []string
	for _, g := range v.List("vertex_group_names") {
		groups = append(groups, g.String("name"))
	}
	for _, lv := range v.List("layers") {
		flag := lv.Int("flag")
		l := GreasePencilLayer{Name: lv.String("info"), Hidden: flag&gp2LayerHide != 0, Pass: int(lv.Int("pass_index")), Opacity: float32(lv.Float("opacity")), ParentInverse: Identity()}
		t, e, s := lv.Floats("location"), lv.Floats("rotation"), lv.Floats("scale")
		for i := range 3 {
			l.Translation[i], l.Rotation[i], l.Scale[i] = float32(at(t, i)), float32(at(e, i)), float32(at(s, i))
		}
		l.Matrix = compose([3]float64{at(t, 0), at(t, 1), at(t, 2)}, eulerRot(e, 1), [3]float64{at(s, 0), at(s, 1), at(s, 2)})
		var tint [4]float32
		for i, x := range lv.Floats("tintcolor") {
			if i < 4 {
				tint[i] = float32(x)
			}
		}
		gp.Legacy.Tints = append(gp.Legacy.Tints, tint)
		if c := lv.Int("line_change"); c != 0 {
			r.warn("grease_pencil", object, "layer %s's thickness change of %d pixels is left out, as Blender 4.3 and later leave it out when they convert the file", l.Name, c)
		}
		bone := ""
		if lv.Int("partype") == gp2ParentBone {
			bone = lv.String("parsubstr")
		}
		r.gpParent(object, &l, lv.Deref("parent"), bone, lv.Floats("inverse"))
		var masks []gpMask
		if flag&gp2LayerUseMasks != 0 {
			for _, m := range lv.List("mask_layers") {
				masks = append(masks, gpMask{m.String("name"), m.Int("flag")})
			}
		}
		r.gpLayerReports(object, l.Name, lv.Int("blend_mode"), masks)
		for _, fv := range lv.List("frames") {
			l.Frames = append(l.Frames, GreasePencilFrame{Frame: int(fv.Int("framenum")), Drawing: len(gp.Drawings)})
			gp.Drawings = append(gp.Drawings, r.drawing2(fv, groups))
		}
		slices.SortStableFunc(l.Frames, func(a, b GreasePencilFrame) int { return a.Frame - b.Frame })
		gp.Layers = append(gp.Layers, l)
	}
	for _, p := range r.f.Pointers(v.Deref("mat")) {
		var mat *Material
		if b := r.f.ResolveID(p); b != nil {
			mat = r.material(r.f.View(b))
		}
		gp.Materials = append(gp.Materials, mat)
	}
	if k := int(v.Int("totcol")); len(gp.Materials) > k {
		gp.Materials = gp.Materials[:k]
	}
	return gp
}

// gp2Material converts legacy Grease Pencil material m as Blender 4.3 and later do: a stroke or fill it hides gets an alpha of 0. Converting it again changes nothing.
func gp2Material(m *Material) {
	if m == nil || m.GreasePencil == nil {
		return
	}
	if st := m.GreasePencil; !st.Stroke {
		st.Color[3] = 0
	}
	if st := m.GreasePencil; !st.Fill {
		st.FillColor[3] = 0
	}
}

// drawing2 reads the strokes of legacy frame fv as a drawing, the curves geometry it converts to among them; groups are the data's vertex group names.
func (r *reader) drawing2(fv Value, groups []string) *Drawing {
	d := &Drawing{VertexGroups: groups, CurveOffsets: []int32{0}}
	for _, sv := range fv.List("strokes") {
		n := int(sv.Int("totpoints"))
		points := r.f.ElemsAs(sv.Deref("points"), "bGPDspoint")
		if n <= 0 || len(points) < n {
			continue
		}
		s := Stroke{Type: CurvePoly, Cyclic: sv.Int("flag")&gp2StrokeCyclic != 0, Material: int(sv.Int("mat_nr")), FillOpacity: float32(sv.Float("fill_opacity_fac")), InitTime: float32(sv.Float("inittime"))}
		for i, x := range sv.Floats("vert_color_fill") {
			if i < 4 {
				s.FillColor[i] = float32(x)
			}
		}
		thickness := float32(sv.Int("thickness"))
		for _, p := range points[:n] {
			s.Positions = append(s.Positions, [3]float32{float32(p.Float("x")), float32(p.Float("y")), float32(p.Float("z"))})
			s.Radius = append(s.Radius, float32(p.Float("pressure"))*thickness*gp2PixelRadius)
			s.Opacity = append(s.Opacity, float32(p.Float("strength")))
			var c [4]float32
			for i, x := range p.Floats("vert_color") {
				if i < 4 {
					c[i] = float32(x)
				}
			}
			s.Colors = append(s.Colors, c)
			s.DeltaTime = append(s.DeltaTime, float32(p.Float("time")))
		}
		if dverts := r.f.ElemsAs(sv.Deref("dvert"), "MDeformVert"); len(dverts) >= n {
			s.Weights = make([][]Weight, n)
			for i, dv := range dverts[:n] {
				for _, w := range r.f.ElemsAs(dv.Deref("dw"), "MDeformWeight") {
					s.Weights[i] = append(s.Weights[i], Weight{Group: int(w.Int("def_nr")), Weight: float32(w.Float("weight"))})
				}
			}
		}
		d.Strokes = append(d.Strokes, s)
		d.CurveOffsets = append(d.CurveOffsets, d.CurveOffsets[len(d.CurveOffsets)-1]+int32(n))
	}
	d.Attributes = strokeAttributes(d.Strokes)
	return d
}

// strokeAttributes returns the point and curve attributes of strokes as the curves geometry Blender converts them to holds them.
func strokeAttributes(strokes []Stroke) []Attribute {
	pos := Attribute{Name: "position", Domain: "point", Type: "float3", Components: 3}
	radius := Attribute{Name: "radius", Domain: "point", Type: "float", Components: 1}
	opacity := Attribute{Name: "opacity", Domain: "point", Type: "float", Components: 1}
	color := Attribute{Name: "vertex_color", Domain: "point", Type: "float_color", Components: 4}
	cyclic := Attribute{Name: "cyclic", Domain: "curve", Type: "bool", Components: 1}
	material := Attribute{Name: "material_index", Domain: "curve", Type: "int32", Components: 1}
	fill := Attribute{Name: "fill_color", Domain: "curve", Type: "float_color", Components: 4}
	fillOpacity := Attribute{Name: "fill_opacity", Domain: "curve", Type: "float", Components: 1}
	for _, s := range strokes {
		for i, p := range s.Positions {
			pos.Values = append(pos.Values, p[:]...)
			radius.Values = append(radius.Values, s.Radius[i])
			opacity.Values = append(opacity.Values, s.Opacity[i])
			color.Values = append(color.Values, s.Colors[i][:]...)
		}
		c := float32(0)
		if s.Cyclic {
			c = 1
		}
		cyclic.Values = append(cyclic.Values, c)
		material.Values = append(material.Values, float32(s.Material))
		fill.Values = append(fill.Values, s.FillColor[:]...)
		fillOpacity.Values = append(fillOpacity.Values, s.FillOpacity)
	}
	return []Attribute{pos, radius, opacity, color, cyclic, material, fill, fillOpacity}
}
