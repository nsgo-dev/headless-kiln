package blend

// The Smooth by Angle node group Blender 4.1 and later add for Shade Auto Smooth, evaluated without a geometry node evaluator. This file was written from the Blender manual (Modeling > Geometry Nodes > Smooth by Angle, and Shade Auto Smooth), from the node group's interface as Blender's Python API lists it and from the edges Blender marks sharp for the fixtures, without reference to Blender's source code.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// smoothByAngleNodes are the node types the Smooth by Angle group is built from, which together with its name and inputs identify it.
var smoothByAngleNodes = []string{"FunctionNodeBooleanMath", "FunctionNodeBooleanMath", "FunctionNodeBooleanMath", "FunctionNodeCompare", "GeometryNodeInputEdgeSmooth", "GeometryNodeInputMeshEdgeAngle", "GeometryNodeInputShadeSmooth", "GeometryNodeSetShadeSmooth", "GeometryNodeSetShadeSmooth"}

// ErrNodeGroup is returned for a geometry nodes modifier whose node group kiln does not evaluate.
var ErrNodeGroup = errors.New("the node group is not evaluated")

// nodesModifier evaluates a geometry nodes modifier whose group is Smooth by Angle, recognised by its name, its nodes and its inputs: every face is shaded smooth, and an edge is marked sharp when the angle between its two faces is more than the Angle input, or, unless Ignore Sharpness is on, when it was marked sharp before. An edge with other than two faces has no angle. Any other node group is ErrNodeGroup.
func nodesModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	group := md.Value.Get("node_group")
	if !group.Valid() {
		return m, nil
	}
	inputs, ok := smoothByAngle(group)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNodeGroup, group.IDName())
	}
	props := idProps(md.Value.f, md.Value.Sub("settings").Get("properties"))
	value := func(name string) (idProp, error) {
		id := inputs[name]
		if props[id+"_use_attribute"].i != 0 {
			return idProp{}, fmt.Errorf("the %s input reads an attribute", name)
		}
		return props[id], nil
	}
	angle, err := value("Angle")
	if err != nil {
		return nil, err
	}
	if !angle.set {
		return nil, errors.New("the Angle input has no value")
	}
	ignore := false
	if _, ok := inputs["Ignore Sharpness"]; ok {
		p, err := value("Ignore Sharpness")
		if err != nil {
			return nil, err
		}
		ignore = p.i != 0
	}
	if m.Edges == nil && m.Faces() > 0 {
		return nil, errors.New("the mesh stores no edges")
	}
	t := m.corners()
	fn := m.faceNormals()
	out := *m
	out.SharpFaces = nil
	out.SharpEdges = make([]bool, len(m.Edges))
	for e, ev := range m.Edges {
		sharp := !ignore && m.SharpEdges != nil && m.SharpEdges[e]
		if uses := t.edges[edgeKey(ev[0], ev[1])]; len(uses) == 2 && angle3(fn[t.face[uses[0]]], fn[t.face[uses[1]]]) > angle.f {
			sharp = true
		}
		out.SharpEdges[e] = sharp
	}
	return &out, nil
}

// smoothByAngle reports whether node tree group is the Smooth by Angle group, and returns its inputs' identifiers by name.
func smoothByAngle(group Value) (map[string]string, bool) {
	name := group.IDName()
	if i := strings.LastIndexByte(name, '.'); i > 0 && strings.Trim(name[i+1:], "0123456789") == "" {
		name = name[:i]
	}
	if name != "Smooth by Angle" {
		return nil, false
	}
	var types []string
	for _, n := range group.List("nodes") {
		if t := n.String("idname"); t != "NodeGroupInput" && t != "NodeGroupOutput" {
			types = append(types, t)
		}
	}
	slices.Sort(types)
	if !slices.Equal(types, smoothByAngleNodes) {
		return nil, false
	}
	inputs := map[string]string{}
	root := group.Sub("tree_interface").Sub("root_panel")
	f := group.f
	for _, p := range f.Pointers(root.Deref("items_array")) {
		s := f.View(f.Resolve(root.Block(), p))
		if s.Type() != "bNodeTreeInterfaceSocket" || s.Int("flag")&1 == 0 {
			continue
		}
		inputs[s.CString("name")] = s.CString("identifier")
	}
	if inputs["Angle"] == "" {
		return nil, false
	}
	return inputs, true
}

// idProp is one ID property's value: f for a float or double, i for an int or bool; set says the property is there.
type idProp struct {
	f   float64
	i   int64
	set bool
	// def is the default its UI data sets, 0 without one.
	def float64
}

// The ID property types the modifier settings use.
const (
	idpString = 0
	idpInt    = 1
	idpFloat  = 2
	idpGroup  = 6
	idpDouble = 8
	idpBool   = 10
)

// idProps reads the scalar properties of ID property group g by name.
func idProps(f *File, g Value) map[string]idProp {
	out := map[string]idProp{}
	if !g.Valid() || g.Int("type") != idpGroup {
		return out
	}
	for _, p := range g.Sub("data").List("group") {
		d := p.Sub("data")
		v := idProp{set: true}
		val, val2 := uint32(d.Int("val")), uint32(d.Int("val2"))
		switch p.Int("type") {
		case idpInt, idpBool:
			v.i = int64(int32(val))
			v.f = float64(v.i)
		case idpFloat:
			v.f = float64(math.Float32frombits(val))
		case idpDouble:
			bits := uint64(val) | uint64(val2)<<32
			if f.Order == binary.BigEndian {
				bits = uint64(val2) | uint64(val)<<32
			}
			v.f = math.Float64frombits(bits)
		default:
			continue
		}
		v.def = idPropDefault(f, p)
		out[p.String("name")] = v
	}
	return out
}

// idPropDefault reads the default value of a number ID property p from its UI data.
func idPropDefault(f *File, p Value) float64 {
	b := p.Deref("ui_data")
	if b == nil {
		return 0
	}
	switch p.Int("type") {
	case idpFloat, idpDouble:
		return f.ViewAs(b, "IDPropertyUIDataFloat").Float("default_value")
	case idpInt:
		return f.ViewAs(b, "IDPropertyUIDataInt").Float("default_value")
	case idpBool:
		return f.ViewAs(b, "IDPropertyUIDataBool").Float("default_value")
	}
	return 0
}
