package gn

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Helpers for nodes that change geometry: matrices, instance transforms, the corner edges of a mesh, anonymous attributes, built-in attributes and the components of a set one by one.

// Mul returns a times b.
func (a Mat4) Mul(b Mat4) Mat4 {
	var out Mat4
	for c := range 4 {
		for r := range 4 {
			var s float32
			for k := range 4 {
				s += a[k*4+r] * b[c*4+k]
			}
			out[c*4+r] = s
		}
	}
	return out
}

// Point returns point v transformed by m.
func (m Mat4) Point(v Vec3) Vec3 {
	return Vec3{
		X: m[0]*v.X + m[4]*v.Y + m[8]*v.Z + m[12],
		Y: m[1]*v.X + m[5]*v.Y + m[9]*v.Z + m[13],
		Z: m[2]*v.X + m[6]*v.Y + m[10]*v.Z + m[14],
	}
}

// Transform returns the transform of instance i, the identity when the instances have none.
func (in *Instances) Transform(i int) Mat4 {
	if a := in.Get("instance_transform"); a != nil && a.Data.Type == TMatrix && i < a.Data.Len() {
		return a.Data.Mat(i)
	}
	return Identity
}

// MeshCornerEdges returns the edge of each corner of m, from the corner to the next one of its face: m.CornerEdges when the mesh has them, else found by the edges' vertices.
func MeshCornerEdges(m *Mesh) []int32 {
	if len(m.CornerEdges) == len(m.CornerVerts) {
		return m.CornerEdges
	}
	type key struct{ a, b int32 }
	byVerts := make(map[key]int32, len(m.Edges))
	for i, e := range m.Edges {
		a, b := min(e[0], e[1]), max(e[0], e[1])
		if _, ok := byVerts[key{a, b}]; !ok {
			byVerts[key{a, b}] = int32(i)
		}
	}
	out := make([]int32, len(m.CornerVerts))
	for f := range m.Faces() {
		s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
		for c := s; c < e; c++ {
			n := c + 1
			if n == e {
				n = s
			}
			a, b := m.CornerVerts[c], m.CornerVerts[n]
			out[c] = byVerts[key{min(a, b), max(a, b)}]
		}
	}
	return out
}

// AnonymousPrefix starts the names of the attributes nodes such as Capture Attribute keep their values in, which no output of the modifier keeps.
const AnonymousPrefix = ".anonymous."

var anonymousCount atomic.Int64

// NewAnonymous returns a name no other anonymous attribute has, for label.
func NewAnonymous(label string) string {
	return fmt.Sprintf("%s%d.%s", AnonymousPrefix, anonymousCount.Add(1), label)
}

// IsAnonymous reports whether name is an anonymous attribute's.
func IsAnonymous(name string) bool { return strings.HasPrefix(name, AnonymousPrefix) }

// StripAnonymous returns g without its anonymous attributes, in every component and in the geometry its instances place.
func StripAnonymous(g *Geometry) *Geometry {
	if g == nil {
		return nil
	}
	out := g.Copy()
	strip := func(as *Attributes) bool {
		for _, a := range as.List {
			if IsAnonymous(a.Name) {
				return true
			}
		}
		return false
	}
	clean := func(as *Attributes) {
		kept := as.List[:0:0]
		for _, a := range as.List {
			if !IsAnonymous(a.Name) {
				kept = append(kept, a)
			}
		}
		as.List = kept
	}
	if out.Mesh != nil && strip(&out.Mesh.Attributes) {
		out.Mesh = out.Mesh.Copy()
		clean(&out.Mesh.Attributes)
	}
	if out.Points != nil && strip(&out.Points.Attributes) {
		out.Points = out.Points.Copy()
		clean(&out.Points.Attributes)
	}
	if out.Curves != nil && strip(&out.Curves.Attributes) {
		out.Curves = out.Curves.Copy()
		clean(&out.Curves.Attributes)
	}
	if out.Instances != nil {
		in := out.Instances.Copy()
		clean(&in.Attributes)
		refs := make([]*Reference, len(in.References))
		for i, r := range in.References {
			rr := *r
			rr.Geometry = StripAnonymous(r.Geometry)
			refs[i] = &rr
		}
		in.References = refs
		out.Instances = in
	}
	return out
}

// ModifyAll returns g with fn applied to it and to every geometry its instances place, however deeply nested, as Blender's mesh and point operations reach into instances. fn is given each geometry set with the instances already modified and must not change it in place; references to objects and collections are left as they are.
func ModifyAll(g *Geometry, fn func(*Geometry) (*Geometry, error)) (*Geometry, error) {
	if g == nil {
		return fn(&Geometry{})
	}
	if in := g.Instances; in != nil && len(in.References) > 0 {
		refs := make([]*Reference, len(in.References))
		for i, r := range in.References {
			rr := *r
			if r.Geometry != nil {
				ng, err := ModifyAll(r.Geometry, fn)
				if err != nil {
					return nil, err
				}
				rr.Geometry = ng
			}
			refs[i] = &rr
		}
		ni := in.Copy()
		ni.References = refs
		g = g.Replace(ni)
	}
	return fn(g)
}

// Replace returns a copy of g with component c in place of the one of its kind.
func (g *Geometry) Replace(c Component) *Geometry {
	out := g.Copy()
	switch c := c.(type) {
	case *Mesh:
		out.Mesh = c
	case *PointCloud:
		out.Points = c
	case *Curves:
		out.Curves = c
	case *Instances:
		out.Instances = c
	case *Volume:
		out.Volume = c
	case *GreasePencil:
		out.GreasePencil = c
	}
	return out
}

// CopyComponent returns a copy of component c whose attribute list can be changed.
func CopyComponent(c Component) Component {
	switch c := c.(type) {
	case *Mesh:
		return c.Copy()
	case *PointCloud:
		return c.Copy()
	case *Curves:
		return c.Copy()
	case *Instances:
		return c.Copy()
	case *Volume:
		return c.Copy()
	case *GreasePencil:
		return c.Copy()
	}
	return c
}

// Domains returns the domains component c has, in Blender's order.
func Domains(c Component) []Domain {
	switch c.(type) {
	case *Mesh:
		return []Domain{Point, Edge, Face, Corner}
	case *PointCloud:
		return []Domain{Point}
	case *Curves:
		return []Domain{Point, Curve}
	case *Instances:
		return []Domain{Instance}
	case *GreasePencil:
		return []Domain{Layer}
	}
	return nil
}

// BuiltinAttr is a built-in attribute of a kind of component: one whose domain and data type are fixed, so storing a value to it converts the value rather than replacing the attribute, and that renaming another attribute to it needs the same domain and type. Required ones, such as the position, are never removed or renamed.
type BuiltinAttr struct {
	Domain   Domain
	DataType DataType
	Required bool
}

var builtins = map[string]map[string]BuiltinAttr{
	"mesh": {
		"position":       {Point, DFloat3, true},
		"id":             {Point, DInt, false},
		"material_index": {Face, DInt, false},
		"sharp_face":     {Face, DBool, false},
		"sharp_edge":     {Edge, DBool, false},
	},
	"points": {
		"position": {Point, DFloat3, true},
		"radius":   {Point, DFloat, false},
		"id":       {Point, DInt, false},
	},
	"curves": {
		"position":     {Point, DFloat3, true},
		"radius":       {Point, DFloat, false},
		"tilt":         {Point, DFloat, false},
		"id":           {Point, DInt, false},
		"handle_left":  {Point, DFloat3, false},
		"handle_right": {Point, DFloat3, false},
		"resolution":   {Curve, DInt, false},
		"cyclic":       {Curve, DBool, false},
		// The curve type, handle types, NURBS order, knots mode and normal mode are numbered as Blender numbers them (CurveType, HandleType, KnotsMode, NormalMode).
		"curve_type":        {Curve, DInt8, false},
		"handle_type_left":  {Point, DInt8, false},
		"handle_type_right": {Point, DInt8, false},
		"nurbs_order":       {Curve, DInt8, false},
		"nurbs_weight":      {Point, DFloat, false},
		"knots_mode":        {Curve, DInt8, false},
		"normal_mode":       {Curve, DInt8, false},
	},
	"instances": {
		"instance_transform": {Instance, DFloat4x4, true},
		"id":                 {Instance, DInt, false},
	},
}

// curveDefaults are the values the built-in attributes of curves that are not zero by default hold where the curves lack them.
var curveDefaults = map[string]float64{"resolution": 12, "nurbs_order": 4, "nurbs_weight": 1}

// BuiltinDefault returns the value built-in attribute name of component c holds where c lacks it, false when that is zero.
func BuiltinDefault(c Component, name string) (float64, bool) {
	cv, ok := c.(*Curves)
	if !ok {
		return 0, false
	}
	if v, ok := drawingDefaults[name]; ok && cv.Layer != nil {
		return v, true
	}
	v, ok := curveDefaults[name]
	return v, ok
}

// drawingDefaults are the values the attributes of a Grease Pencil drawing that are not zero by default hold where the drawing lacks them.
var drawingDefaults = map[string]float64{"opacity": 1, "fill_opacity": 1}

// Builtin returns the built-in attribute name of component c, false when name is not one.
func Builtin(c Component, name string) (BuiltinAttr, bool) {
	kind := ""
	switch c.(type) {
	case *Mesh:
		kind = "mesh"
	case *PointCloud:
		kind = "points"
	case *Curves:
		kind = "curves"
	case *Instances:
		kind = "instances"
	}
	b, ok := builtins[kind][name]
	return b, ok
}
