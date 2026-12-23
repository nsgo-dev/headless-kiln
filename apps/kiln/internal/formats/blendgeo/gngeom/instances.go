package gngeom

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// newInstances returns instances placing refs[idx[i]] at transform xf[i].
func newInstances(refs []*gn.Reference, idx []int32, xf []gn.Mat4) *gn.Instances {
	in := &gn.Instances{References: refs, Refs: idx}
	setTransforms(in, xf)
	return in
}

func setTransforms(in *gn.Instances, xf []gn.Mat4) {
	a := gn.NewArray(gn.TMatrix, len(xf))
	for i, m := range xf {
		a.SetMat(i, m)
	}
	in.Set(&gn.Attribute{Name: "instance_transform", Domain: gn.Instance, DataType: gn.DFloat4x4, Data: a})
}

func transforms(in *gn.Instances) []gn.Mat4 {
	out := make([]gn.Mat4, len(in.Refs))
	for i := range out {
		out[i] = in.Transform(i)
	}
	return out
}

// toMat is a transform of package blend as a matrix value.
func toMat(m blend.Mat4) gn.Mat4 {
	var out gn.Mat4
	for i, v := range m {
		out[i] = float32(v)
	}
	return out
}

func translation(v gn.Vec3) gn.Mat4 {
	m := gn.Identity
	m[12], m[13], m[14] = v.X, v.Y, v.Z
	return m
}

func scaling(v gn.Vec3) gn.Mat4 {
	m := gn.Identity
	m[0], m[5], m[10] = v.X, v.Y, v.Z
	return m
}

func neg(v gn.Vec3) gn.Vec3 { return gn.Vec3{X: -v.X, Y: -v.Y, Z: -v.Z} }

// Propagated are the attributes component c carries to what it makes of its points: every one but the built-in ones, its ID among them, read on domain d.
func Propagated(c gn.Component, d gn.Domain) ([]*gn.Attribute, error) {
	var out []*gn.Attribute
	for _, a := range c.Attrs().List {
		if _, ok := gn.Builtin(c, a.Name); ok && a.Name != "id" {
			continue
		}
		data, _, err := gn.Read(c, a.Name, d)
		if err != nil {
			return nil, err
		}
		out = append(out, &gn.Attribute{Name: a.Name, Domain: d, DataType: a.DataType, Data: data})
	}
	return out, nil
}

// gather returns attributes as, on domain d, with the elements keep lists.
func gather(as []*gn.Attribute, d gn.Domain, keep []int) []*gn.Attribute {
	out := make([]*gn.Attribute, len(as))
	for k, a := range as {
		data := gn.NewArray(a.Data.Type, len(keep))
		for i, j := range keep {
			data.Copy(i, a.Data, j)
		}
		out[k] = &gn.Attribute{Name: a.Name, Domain: d, DataType: a.DataType, Data: data}
	}
	return out
}

// instanceOnPoints places Instance on the selected points of the meshes, point clouds and curves of Points, each at its point turned by Rotation and scaled by Scale, with the points' attributes. With Pick Instance a point places the instance of Instance that Instance Index picks, wrapping around, at that instance's transform after its own.
func instanceOnPoints(x *gn.Exec) error {
	pts, err := x.Geometry("Points")
	if err != nil {
		return err
	}
	inst, err := x.Geometry("Instance")
	if err != nil {
		return err
	}
	fs, err := x.Fields(gn.TBool, "Selection", "Pick Instance")
	if err != nil {
		return err
	}
	index, err := x.Field("Instance Index", gn.TInt)
	if err != nil {
		return err
	}
	rot, err := x.Field("Rotation", gn.TRotation)
	if err != nil {
		return err
	}
	scale, err := x.Field("Scale", gn.TVector)
	if err != nil {
		return err
	}
	var parts []*gn.Instances
	for _, c := range pts.Components() {
		if _, ok := c.(*gn.Instances); ok || c.Size(gn.Point) == 0 {
			continue
		}
		ctx := gn.NewContext(c, gn.Point)
		var vals []*gn.Array
		for _, f := range []*gn.Field{fs[0], fs[1], index, rot, scale} {
			a, err := ctx.Eval(f)
			if err != nil {
				return err
			}
			vals = append(vals, a)
		}
		pos, _, err := gn.Read(c, "position", gn.Point)
		if err != nil {
			return err
		}
		var refs []*gn.Reference
		whole := int32(-1)
		var picks *gn.Instances
		if inst.Instances != nil && len(inst.Instances.Refs) > 0 {
			// The instances' references are kept only when some point picks one; otherwise each point places the whole geometry, its instances among it.
			for i := range ctx.N {
				if vals[0].Bool(i) && vals[1].Bool(i) {
					picks = inst.Instances
					refs = append(refs, picks.References...)
					break
				}
			}
		}
		var idx []int32
		var xf []gn.Mat4
		var keep []int
		for i := range ctx.N {
			if !vals[0].Bool(i) {
				continue
			}
			m := translation(pos.Vec(i)).Mul(gn.QuatToMat4(vals[3].Quat(i))).Mul(scaling(vals[4].Vec(i)))
			if vals[1].Bool(i) && picks != nil {
				n := int32(len(picks.Refs))
				k := (vals[2].Int(i)%n + n) % n
				idx = append(idx, picks.Refs[k])
				xf = append(xf, m.Mul(picks.Transform(int(k))))
			} else {
				if whole < 0 {
					whole = int32(len(refs))
					refs = append(refs, &gn.Reference{Geometry: inst})
				}
				idx = append(idx, whole)
				xf = append(xf, m)
			}
			keep = append(keep, i)
		}
		in := newInstances(refs, idx, xf)
		as, err := Propagated(c, gn.Point)
		if err != nil {
			return err
		}
		for _, a := range gather(as, gn.Instance, keep) {
			in.Set(a)
		}
		parts = append(parts, in)
	}
	out := &gn.Geometry{Instances: joinInstances(parts)}
	x.Set("Instances", gn.GeometryValue(out))
	return nil
}

// instanceInputs reads each instance's transform, rotation, scale or reference index.
type instanceInput int

const (
	instanceTransform instanceInput = iota
	instanceRotation
	instanceScale
	instanceReference
)

func (k instanceInput) Eval(c *gn.Context) (*gn.Array, error) {
	in, ok := c.Comp.(*gn.Instances)
	if !ok || c.Domain != gn.Instance {
		switch k {
		case instanceTransform:
			return gn.MatValue(gn.Identity), nil
		case instanceRotation:
			return gn.QuatValue(gn.QuatIdentity), nil
		case instanceReference:
			return gn.IntValue(0), nil
		}
		return gn.VecValue(gn.Vec3{X: 1, Y: 1, Z: 1}), nil
	}
	n := len(in.Refs)
	switch k {
	case instanceReference:
		out := gn.NewArray(gn.TInt, n)
		copy(out.I, in.Refs)
		return out, nil
	case instanceTransform:
		out := gn.NewArray(gn.TMatrix, n)
		for i := range n {
			out.SetMat(i, in.Transform(i))
		}
		return out, nil
	case instanceRotation:
		out := gn.NewArray(gn.TRotation, n)
		for i := range n {
			_, r, _ := gn.Decompose(in.Transform(i))
			out.SetQuat(i, gn.Mat3ToQuat(r))
		}
		return out, nil
	}
	out := gn.NewArray(gn.TVector, n)
	for i := range n {
		_, _, s := gn.Decompose(in.Transform(i))
		out.SetVec(i, gn.Vec3{X: float32(s[0]), Y: float32(s[1]), Z: float32(s[2])})
	}
	return out, nil
}

func instanceInputNode(out string, k instanceInput, t gn.Type) gn.NodeFunc {
	return func(x *gn.Exec) error {
		x.SetField(out, gn.FromInput(t, k))
		return nil
	}
}

// eachInstance replaces the transform of each selected instance of input Instances by what fn makes of it, fn reading the node's other inputs evaluated on the instances.
func eachInstance(x *gn.Exec, keys []string, types []gn.Type, fn func(m gn.Mat4, v []*gn.Array, i int) gn.Mat4) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	fs := make([]*gn.Field, len(keys))
	for k, key := range keys {
		if fs[k], err = x.Field(key, types[k]); err != nil {
			return err
		}
	}
	g, err := x.Geometry("Instances")
	if err != nil {
		return err
	}
	out := g.Copy()
	if in := g.Instances; in != nil && len(in.Refs) > 0 {
		ctx := gn.NewContext(in, gn.Instance)
		s, err := ctx.Eval(sel)
		if err != nil {
			return err
		}
		vals := make([]*gn.Array, len(fs))
		for k, f := range fs {
			if vals[k], err = ctx.Eval(f); err != nil {
				return err
			}
		}
		xf := transforms(in)
		for i := range xf {
			if s.Bool(i) {
				xf[i] = fn(xf[i], vals, i)
			}
		}
		c := in.Copy()
		setTransforms(c, xf)
		out.Instances = c
	}
	x.Set("Instances", gn.GeometryValue(out))
	return nil
}

func translateInstances(x *gn.Exec) error {
	return eachInstance(x, []string{"Translation", "Local Space"}, []gn.Type{gn.TVector, gn.TBool}, func(m gn.Mat4, v []*gn.Array, i int) gn.Mat4 {
		if v[1].Bool(i) {
			return m.Mul(translation(v[0].Vec(i)))
		}
		return translation(v[0].Vec(i)).Mul(m)
	})
}

func rotateInstances(x *gn.Exec) error {
	return eachInstance(x, []string{"Rotation", "Pivot Point", "Local Space"}, []gn.Type{gn.TRotation, gn.TVector, gn.TBool}, func(m gn.Mat4, v []*gn.Array, i int) gn.Mat4 {
		p, r := v[1].Vec(i), gn.QuatToMat4(v[0].Quat(i))
		if v[2].Bool(i) {
			// In local space the rotation turns about the instance's own axes, around the pivot as the instance places it.
			_, rot, _ := gn.Decompose(m)
			var own, back gn.Mat4 = gn.Identity, gn.Identity
			for k := range 3 {
				for c := range 3 {
					own.Set(k, c, float32(rot[k][c]))
					back.Set(c, k, float32(rot[k][c]))
				}
			}
			r = own.Mul(r).Mul(back)
			p = m.Point(p)
		}
		return translation(p).Mul(r).Mul(translation(neg(p))).Mul(m)
	})
}

func scaleInstances(x *gn.Exec) error {
	return eachInstance(x, []string{"Scale", "Center", "Local Space"}, []gn.Type{gn.TVector, gn.TVector, gn.TBool}, func(m gn.Mat4, v []*gn.Array, i int) gn.Mat4 {
		p := v[1].Vec(i)
		s := translation(p).Mul(scaling(v[0].Vec(i))).Mul(translation(neg(p)))
		if v[2].Bool(i) {
			return m.Mul(s)
		}
		return s.Mul(m)
	})
}

func setInstanceTransform(x *gn.Exec) error {
	return eachInstance(x, []string{"Transform"}, []gn.Type{gn.TMatrix}, func(_ gn.Mat4, v []*gn.Array, i int) gn.Mat4 { return v[0].Mat(i) })
}

// instancesToPoints makes a point of each selected instance, at Position with Radius, carrying the instances' attributes.
func instancesToPoints(x *gn.Exec) error {
	g, err := x.Geometry("Instances")
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	pos, err := x.Field("Position", gn.TVector)
	if err != nil {
		return err
	}
	radius, err := x.Field("Radius", gn.TFloat)
	if err != nil {
		return err
	}
	out := &gn.Geometry{}
	if in := g.Instances; in != nil && len(in.Refs) > 0 {
		ctx := gn.NewContext(in, gn.Instance)
		var vals []*gn.Array
		for _, f := range []*gn.Field{sel, pos, radius} {
			a, err := ctx.Eval(f)
			if err != nil {
				return err
			}
			vals = append(vals, a)
		}
		var keep []int
		for i := range ctx.N {
			if vals[0].Bool(i) {
				keep = append(keep, i)
			}
		}
		if len(keep) > 0 {
			p := &gn.PointCloud{}
			for _, a := range gather([]*gn.Attribute{
				{Name: "position", DataType: gn.DFloat3, Data: vals[1].Expand(ctx.N)},
				{Name: "radius", DataType: gn.DFloat, Data: vals[2].Expand(ctx.N)},
			}, gn.Point, keep) {
				p.Set(a)
			}
			as, err := Propagated(in, gn.Instance)
			if err != nil {
				return err
			}
			for _, a := range gather(as, gn.Point, keep) {
				if a.Name != "position" && a.Name != "radius" {
					p.Set(a)
				}
			}
			out.Points = p
		}
	}
	x.Set("Points", gn.GeometryValue(out))
	return nil
}

// geometryToInstance makes an instance of each of its inputs, in turn, where it is.
func geometryToInstance(x *gn.Exec) error {
	vs, err := x.Ins("Geometry")
	if err != nil {
		return err
	}
	var refs []*gn.Reference
	var idx []int32
	var xf []gn.Mat4
	for _, v := range vs {
		if v.Geometry == nil {
			continue
		}
		idx = append(idx, int32(len(refs)))
		refs = append(refs, &gn.Reference{Geometry: v.Geometry})
		xf = append(xf, gn.Identity)
	}
	x.Set("Instances", gn.GeometryValue(&gn.Geometry{Instances: newInstances(refs, idx, xf)}))
	return nil
}
