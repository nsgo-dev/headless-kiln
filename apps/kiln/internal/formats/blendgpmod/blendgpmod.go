// Package blendgpmod evaluates the modifiers of a Grease Pencil object on the drawings of its layers, as Blender 4.3 and later do before drawing them: each modifier on in the viewport, in stack order, changes the strokes of the drawing a layer shows, limited to the layers and materials its influence settings name.
//
// The evaluators are written from Blender's manual, the DNA the file carries (DNA_modifier_types.h for the flag and enum values) and the strokes Blender itself evaluates for the fixtures testdata/gen makes, which the tests compare against; no Blender source was read to write them.
package blendgpmod

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Modifiers evaluate the Grease Pencil modifiers by blend.Modifier.Kind (the SDNA struct name without ModifierData, lower case): each changes the strokes of e's drawing, and returns an error for a setting it does not cover, which leaves the modifier out.
var Modifiers = map[string]func(e *Eval, md blend.Modifier) error{
	"greasepencilthick":           thickness,
	"greasepencilopacity":         opacity,
	"greasepenciltint":            tint,
	"greasepencilcolor":           hsv,
	"greasepenciloffset":          offset,
	"greasepencilmirror":          mirror,
	"greasepencilarray":           array,
	"greasepencilsubdiv":          subdivide,
	"greasepencilsimplify":        simplify,
	"greasepencilsmooth":          smooth,
	"greasepencillength":          length,
	"greasepencillattice":         lattice,
	"greasepencilhook":            hook,
	"greasepencilarmature":        armature,
	"greasepencilmulti":           multiply,
	"greasepencilenvelope":        envelope,
	"greasepencilbuild":           build,
	"greasepencillineart":         lineart,
	"greasepencildash":            dash,
	"greasepencilshrinkwrap":      shrinkwrap,
	"greasepenciltexture":         texture,
	"greasepencilweightproximity": weightProximity,
	"greasepencilweightangle":     weightAngle,
	"greasepenciloutline":         outline,
	"greasepencilnoise":           noise,
}

// names are the modifiers' names in Blender's interface, by kind, for notes.
var names = map[string]string{
	"greasepencilthick":           "Thickness",
	"greasepencilopacity":         "Opacity",
	"greasepenciltint":            "Tint",
	"greasepencilcolor":           "Hue/Saturation",
	"greasepenciloffset":          "Offset",
	"greasepencilmirror":          "Mirror",
	"greasepencilarray":           "Array",
	"greasepencilnoise":           "Noise",
	"greasepencilsmooth":          "Smooth",
	"greasepencilsubdiv":          "Subdivide",
	"greasepencilsimplify":        "Simplify",
	"greasepencillength":          "Length",
	"greasepencilbuild":           "Build",
	"greasepencilmulti":           "Multiple Strokes",
	"greasepencilenvelope":        "Envelope",
	"greasepenciloutline":         "Outline",
	"greasepencillattice":         "Lattice",
	"greasepencilarmature":        "Armature",
	"greasepencilhook":            "Hook",
	"greasepenciltime":            "Time Offset",
	"greasepencildash":            "Dot Dash",
	"greasepencilshrinkwrap":      "Shrinkwrap",
	"greasepenciltexture":         "Texture Mapping",
	"greasepencilweightproximity": "Vertex Weight Proximity",
	"greasepencilweightangle":     "Vertex Weight Angle",
	"greasepencillineart":         "Line Art",
}

// Name returns how Blender's interface names a modifier of kind, its kind when it has no entry.
func Name(kind string) string {
	if n := names[kind]; n != "" {
		return n
	}
	return kind
}

// Eval is the evaluation of one object's modifiers on the drawing one of its layers shows.
type Eval struct {
	Object *blend.Object
	// Layer is the index of the layer in the object's Grease Pencil data.
	Layer int
	// Drawing is the drawing as the modifiers so far have made it.
	Drawing *blend.Drawing
	// Key says when the drawing is shown.
	Key   Key
	notes []string
}

// Note records something the evaluation does differently from Blender, once.
func (e *Eval) Note(format string, args ...any) {
	n := fmt.Sprintf(format, args...)
	if !slices.Contains(e.notes, n) {
		e.notes = append(e.notes, n)
	}
}

// Apply returns drawing d, shown by layer li of Grease Pencil object o as k says, after the layer's tint and radius offset, the object's Grease Pencil modifiers on in the viewport and, for a legacy object, the modifiers its conversion adds (legacy), and notes on what it evaluates differently from Blender: a modifier it does not evaluate, or a setting it leaves out, is noted and the drawing goes on as it was. Time Offset modifiers, which choose the drawing rather than change it, are Frame's. d itself is not changed.
func Apply(o *blend.Object, li int, d *blend.Drawing, k Key) (*blend.Drawing, []string) {
	e := &Eval{Object: o, Layer: li, Drawing: clone(d), Key: k}
	adjust(e.Drawing, &o.GreasePencil.Layers[li])
	for _, md := range o.Modifiers {
		if !md.Viewport || md.Kind == "greasepenciltime" {
			continue
		}
		fn := Modifiers[md.Kind]
		if fn == nil {
			e.Note("the %s modifier %s is left out", Name(md.Kind), md.Name)
			continue
		}
		before := e.Drawing
		e.Drawing = clone(before)
		if err := fn(e, md); err != nil {
			e.Note("the %s modifier %s is left out: %v", Name(md.Kind), md.Name, err)
			e.Drawing = before
		}
	}
	if lg := o.GreasePencil.Legacy; lg != nil {
		e.legacy(lg)
	}
	return e.Drawing, e.notes
}

// legacy applies the modifiers Blender adds to the end of a legacy Grease Pencil object's stack when it converts the object: a Tint modifier on the strokes and fills of e's layer, uniform, for the layer's tint, then a Thickness modifier scaling every radius by the data's thickness scale.
func (e *Eval) legacy(lg *blend.GreasePencilLegacy) {
	if e.Layer < len(lg.Tints) {
		if t := lg.Tints[e.Layer]; t[3] > 0 {
			all := make([]int, len(e.Drawing.Strokes))
			for i := range all {
				all[i] = i
			}
			recolorStrokes(e, all, colorBoth, true, func(c [4]float32) [4]float32 {
				for k := range 3 {
					c[k] += (t[k] - c[k]) * t[3]
				}
				return c
			})
		}
	}
	if lg.ThicknessScale != 1 && lg.ThicknessScale > 0 {
		for i := range e.Drawing.Strokes {
			for p := range e.Drawing.Strokes[i].Radius {
				e.Drawing.Strokes[i].Radius[p] *= lg.ThicknessScale
			}
		}
	}
}

// adjust bakes layer l's adjustments into drawing d, as Blender does before the modifiers: the radius offset is added to every point's radius, and every point's vertex colour and stroke's fill colour, alpha too, is mixed by the tint's factor toward the tint colour with the factor as its alpha.
func adjust(d *blend.Drawing, l *blend.GreasePencilLayer) {
	tint := func(c [4]float32) [4]float32 {
		for i := range c {
			c[i] += (l.Tint[i] - c[i]) * l.Tint[3]
		}
		return c
	}
	for i := range d.Strokes {
		s := &d.Strokes[i]
		if l.RadiusOffset != 0 {
			for p := range s.Radius {
				s.Radius[p] += l.RadiusOffset
			}
		}
		if l.Tint[3] == 0 {
			continue
		}
		if s.Colors == nil {
			s.Colors = make([][4]float32, len(s.Positions))
		}
		for p := range s.Colors {
			s.Colors[p] = tint(s.Colors[p])
		}
		s.FillColor = tint(s.FillColor)
	}
}

// clone returns a deep copy of d.
func clone(d *blend.Drawing) *blend.Drawing {
	c := &blend.Drawing{Strokes: make([]blend.Stroke, len(d.Strokes)), VertexGroups: d.VertexGroups}
	for i, s := range d.Strokes {
		c.Strokes[i] = cloneStroke(s)
	}
	return c
}

func cloneStroke(s blend.Stroke) blend.Stroke {
	s.Weights = slices.Clone(s.Weights)
	s.Positions = slices.Clone(s.Positions)
	s.Radius = slices.Clone(s.Radius)
	s.Opacity = slices.Clone(s.Opacity)
	s.Colors = slices.Clone(s.Colors)
	s.DeltaTime = slices.Clone(s.DeltaTime)
	s.Rotation = slices.Clone(s.Rotation)
	return s
}

// Influence flags (GreasePencilModifierInfluenceData.flag).
const (
	invertLayer        = 1 << 0
	useLayerPass       = 1 << 1
	invertLayerPass    = 1 << 2
	invertMaterial     = 1 << 3
	useMaterialPass    = 1 << 4
	invertMaterialPass = 1 << 5
	useCustomCurve     = 1 << 7
	useLayerGroup      = 1 << 8
)

// Strokes returns the indices of the strokes of e's drawing that modifier md's influence settings let it change: none when they leave out the layer, else those of the materials they let in. A vertex group the influence names, which would weigh each point, and a custom curve along the stroke are noted and left out.
func (e *Eval) Strokes(md blend.Modifier) []int {
	inf := md.Value.Sub("influence")
	flag := inf.Int("flag")
	l := &e.Object.GreasePencil.Layers[e.Layer]
	if name := inf.String("layer_name"); name != "" {
		in := l.Name == name
		if flag&useLayerGroup != 0 {
			in = slices.Contains(l.Groups, name)
		}
		if in == (flag&invertLayer != 0) {
			return nil
		}
	}
	if flag&useLayerPass != 0 && (l.Pass == int(inf.Int("layer_pass"))) == (flag&invertLayerPass != 0) {
		return nil
	}
	if inf.String("vertex_group_name") != "" && !weighted[md.Kind] {
		e.Note("the %s modifier %s changes every point fully: the weights of its vertex group are left out", Name(md.Kind), md.Name)
	}
	if flag&useCustomCurve != 0 {
		e.Note("the %s modifier %s changes every point of a stroke alike: its custom curve along the stroke is left out", Name(md.Kind), md.Name)
	}
	mat := inf.Deref("material")
	var out []int
	for i, s := range e.Drawing.Strokes {
		m := e.material(s.Material)
		if mat != nil && (m != nil && m.Value.Block() == mat) == (flag&invertMaterial != 0) {
			continue
		}
		if flag&useMaterialPass != 0 {
			pass := 0
			if m != nil && m.GreasePencil != nil {
				pass = m.GreasePencil.Pass
			}
			if (pass == int(inf.Int("material_pass"))) == (flag&invertMaterialPass != 0) {
				continue
			}
		}
		out = append(out, i)
	}
	return out
}

// material returns the material in slot of e's object, nil when the object has no materials.
func (e *Eval) material(slot int) *blend.Material {
	ms := e.Object.Materials
	if len(ms) == 0 {
		return nil
	}
	return ms[max(0, min(slot, len(ms)-1))]
}

// style returns the Grease Pencil settings of the material in slot, black strokes and fills when it has none.
func (e *Eval) style(slot int) blend.GreasePencilStyle {
	if m := e.material(slot); m != nil && m.GreasePencil != nil {
		return *m.GreasePencil
	}
	return blend.GreasePencilStyle{Stroke: true, Color: [4]float32{0, 0, 0, 1}, FillColor: [4]float32{0, 0, 0, 1}}
}

// unsupported returns an error naming settings of a modifier that are not evaluated.
func unsupported(what ...string) error {
	verb := "are"
	if len(what) == 1 {
		verb = "is"
	}
	return fmt.Errorf("%s %s not evaluated", strings.Join(what, " and "), verb)
}
