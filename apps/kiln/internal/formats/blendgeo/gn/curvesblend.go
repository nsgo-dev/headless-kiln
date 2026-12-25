package gn

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// FromBlendCurves returns the curves component of .blend curves c: their offsets, positions and other attributes, and of the built-in ones Curves holds in its own fields (radius, curve type, resolution, cyclic, Bézier handles and NURBS settings) those that c says it stores or that differ from the value Blender gives curves that lack them, as a Curves object's curves enter its modifiers.
func FromBlendCurves(c *blend.Curves) *Curves {
	out := &Curves{CurveOffsets: slices.Clone(c.Offsets), Materials: c.Materials}
	if len(out.CurveOffsets) == 0 {
		out.CurveOffsets = []int32{0}
	}
	np, nc := out.Size(Point), out.Size(Curve)
	pos := NewArray(TVector, np)
	for i, p := range c.Positions[:np] {
		pos.SetVec(i, Vec3{X: p[0], Y: p[1], Z: p[2]})
	}
	out.Set(&Attribute{Name: "position", Domain: Point, DataType: DFloat3, Data: pos})
	stored := func(name string) bool { return slices.Contains(c.Stored, name) }
	if (stored("radius") || slices.ContainsFunc(c.Radius, func(r float32) bool { return r != 0 })) && len(c.Radius) == np {
		a := NewArray(TFloat, np)
		copy(a.F, c.Radius)
		out.Set(&Attribute{Name: "radius", Domain: Point, DataType: DFloat, Data: a})
	}
	if (stored("curve_type") || slices.ContainsFunc(c.Types, func(t int8) bool { return t != blend.CurveCatmullRom })) && len(c.Types) == nc {
		a := NewArray(TInt, nc)
		for i, t := range c.Types {
			a.I[i] = int32(t)
		}
		out.Set(&Attribute{Name: "curve_type", Domain: Curve, DataType: DInt8, Data: a})
	}
	if (stored("resolution") || slices.ContainsFunc(c.Resolution, func(r int32) bool { return r != int32(curveDefaults["resolution"]) })) && len(c.Resolution) == nc {
		a := NewArray(TInt, nc)
		copy(a.I, c.Resolution)
		out.Set(&Attribute{Name: "resolution", Domain: Curve, DataType: DInt, Data: a})
	}
	if (stored("cyclic") || slices.Contains(c.Cyclic, true)) && len(c.Cyclic) == nc {
		a := NewArray(TBool, nc)
		copy(a.B, c.Cyclic)
		out.Set(&Attribute{Name: "cyclic", Domain: Curve, DataType: DBool, Data: a})
	}
	for _, hs := range []struct {
		name string
		h    [][3]float32
	}{{"handle_left", c.HandleLeft}, {"handle_right", c.HandleRight}} {
		name, h := hs.name, hs.h
		if len(h) != np {
			continue
		}
		a := NewArray(TVector, np)
		for i, p := range h {
			a.SetVec(i, Vec3{X: p[0], Y: p[1], Z: p[2]})
		}
		out.Set(&Attribute{Name: name, Domain: Point, DataType: DFloat3, Data: a})
	}
	setInt8s := func(name string, d Domain, vs []int8, n int, def int8) {
		if len(vs) != n || (!stored(name) && !slices.ContainsFunc(vs, func(v int8) bool { return v != def })) {
			return
		}
		a := NewArray(TInt, n)
		for i, v := range vs {
			a.I[i] = int32(v)
		}
		out.Set(&Attribute{Name: name, Domain: d, DataType: DInt8, Data: a})
	}
	setInt8s("handle_type_left", Point, c.HandleTypeLeft, np, 0)
	setInt8s("handle_type_right", Point, c.HandleTypeRight, np, 0)
	setInt8s("nurbs_order", Curve, c.NURBSOrder, nc, int8(curveDefaults["nurbs_order"]))
	setInt8s("knots_mode", Curve, c.KnotsMode, nc, 0)
	setInt8s("normal_mode", Curve, c.NormalMode, nc, blend.NormalMinimumTwist)
	if len(c.NURBSWeight) == np && (stored("nurbs_weight") || slices.ContainsFunc(c.NURBSWeight, func(w float32) bool { return w != float32(curveDefaults["nurbs_weight"]) })) {
		a := NewArray(TFloat, np)
		copy(a.F, c.NURBSWeight)
		out.Set(&Attribute{Name: "nurbs_weight", Domain: Point, DataType: DFloat, Data: a})
	}
	for _, a := range c.Attributes {
		d, ok1 := DomainByName(a.Domain)
		dt, ok2 := DataTypeByName(a.Type)
		if !ok1 || !ok2 || dt == DString {
			continue
		}
		out.Set(&Attribute{Name: a.Name, Domain: d, DataType: dt, Data: fromValues(dt, a.Values)})
	}
	return out
}

// ToBlend returns curves c as .blend curves named name with material slots mats: their offsets, positions, radius, curve types, resolution, cyclic flags, Bézier handles, NURBS settings and normal modes, the built-in ones c lacks at Blender's defaults, handles nil, and every other attribute but strings and Blender's own.
func (c *Curves) ToBlend(name string, mats []*blend.Material) *blend.Curves {
	np, nc := c.Size(Point), c.Size(Curve)
	out := &blend.Curves{Name: name, Offsets: slices.Clone(c.CurveOffsets), Materials: mats, Positions: make([][3]float32, np), Radius: make([]float32, np), Types: make([]int8, nc), Resolution: make([]int32, nc), Cyclic: make([]bool, nc)}
	if pos, ok, _ := Read(c, "position", Point); ok {
		for i := range np {
			v := pos.Vec(i)
			out.Positions[i] = [3]float32{v.X, v.Y, v.Z}
		}
	}
	if r, ok, _ := Read(c, "radius", Point); ok {
		copy(out.Radius, ConvertArray(r, TFloat).F)
	}
	if t, ok, _ := Read(c, "curve_type", Curve); ok {
		for i, v := range ConvertArray(t, TInt).I[:nc] {
			out.Types[i] = int8(v)
		}
	}
	for i := range out.Resolution {
		out.Resolution[i] = int32(curveDefaults["resolution"])
	}
	if r, ok, _ := Read(c, "resolution", Curve); ok {
		copy(out.Resolution, ConvertArray(r, TInt).I)
	}
	if cy, ok, _ := Read(c, "cyclic", Curve); ok {
		copy(out.Cyclic, ConvertArray(cy, TBool).B)
	}
	handles := func(name string) [][3]float32 {
		h, ok, _ := Read(c, name, Point)
		if !ok {
			return nil
		}
		h = ConvertArray(h, TVector)
		out := make([][3]float32, np)
		for i := range out {
			v := h.Vec(i)
			out[i] = [3]float32{v.X, v.Y, v.Z}
		}
		return out
	}
	out.HandleLeft, out.HandleRight = handles("handle_left"), handles("handle_right")
	int8s := func(name string, d Domain, n int, def int8) []int8 {
		vs := make([]int8, n)
		a, ok, _ := Read(c, name, d)
		if !ok {
			for i := range vs {
				vs[i] = def
			}
			return vs
		}
		for i, v := range ConvertArray(a, TInt).I[:n] {
			vs[i] = int8(v)
		}
		return vs
	}
	out.HandleTypeLeft, out.HandleTypeRight = int8s("handle_type_left", Point, np, 0), int8s("handle_type_right", Point, np, 0)
	out.NURBSOrder, out.KnotsMode = int8s("nurbs_order", Curve, nc, int8(curveDefaults["nurbs_order"])), int8s("knots_mode", Curve, nc, 0)
	out.NormalMode = int8s("normal_mode", Curve, nc, blend.NormalMinimumTwist)
	out.NURBSWeight = make([]float32, np)
	for i := range out.NURBSWeight {
		out.NURBSWeight[i] = float32(curveDefaults["nurbs_weight"])
	}
	if w, ok, _ := Read(c, "nurbs_weight", Point); ok {
		copy(out.NURBSWeight, ConvertArray(w, TFloat).F)
	}
	for _, a := range c.List {
		if a.Name != "position" && blend.IsCurvesBuiltin(a.Name) {
			out.Stored = append(out.Stored, a.Name)
		}
		if blend.IsCurvesBuiltin(a.Name) || strings.HasPrefix(a.Name, ".") || a.DataType == DString {
			continue
		}
		n := np
		domain := "point"
		if a.Domain == Curve {
			n, domain = nc, "curve"
		}
		out.Attributes = append(out.Attributes, blend.Attribute{Name: a.Name, Domain: domain, Type: a.DataType.Name(), Components: a.DataType.Components(), Values: toValues(a.DataType, a.Data.Expand(n))})
	}
	return out
}
