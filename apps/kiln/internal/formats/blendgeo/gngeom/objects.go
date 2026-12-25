package gngeom

import (
	"cmp"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The transform spaces of Object Info and Collection Info, as their storage's transform_space holds them.
const (
	spaceOriginal = 0
	spaceRelative = 1
)

// object reads the object data-block of input key, nil for none.
func object(x *gn.Exec, key string) (*blend.Object, error) {
	v, err := x.In(key)
	if err != nil || !v.ID.Valid() || x.Env.Scene == nil {
		return nil, err
	}
	return x.Env.Scene.Object(v.ID), nil
}

// selfInverse is the inverse of the evaluated object's world transform, the identity without one.
func selfInverse(x *gn.Exec) blend.Mat4 {
	if x.Env.Object == nil {
		return blend.Identity()
	}
	if inv, ok := x.Env.Object.World.Inverse(); ok {
		return inv
	}
	return blend.Identity()
}

// objectGeometry is the geometry object o evaluates to in its own space: its mesh, points or curves, the splines of a curve or text object that Blender gives no faces among them, with what its modifiers make of them when the scene evaluates them, else as saved; a Grease Pencil object's visible layers at the scene frame, named as the object; empty for an object with none.
func objectGeometry(env *gn.Env, o *blend.Object) *gn.Geometry {
	if o != nil && o.GreasePencil != nil {
		gp := gn.FromBlendGreasePencil(o.GreasePencil, env.Frame)
		gp.Materials = o.Materials
		return &gn.Geometry{GreasePencil: gp, Name: o.Name}
	}
	if o == nil {
		return &gn.Geometry{}
	}
	var m *blend.Mesh
	if env.Geometry != nil {
		m = env.Geometry(o)
	}
	if m == nil {
		m = o.Geometry()
	}
	if m == nil {
		return &gn.Geometry{}
	}
	return gn.FromBlendGeometry(m)
}

// transformed returns g moved by m.
func transformed(g *gn.Geometry, m gn.Mat4) *gn.Geometry {
	if m == gn.Identity {
		return g
	}
	out := g.Copy()
	for _, c := range g.Components() {
		out = out.Replace(Transform(c, m))
	}
	return out
}

// objectInfo gives an object's transform, in world space or, Relative, in the evaluated object's space, its parts, and its geometry moved by that transform when Relative, or an instance of the object there with As Instance; the evaluated object itself gives no geometry, as Blender reads none of it.
func objectInfo(x *gn.Exec) error {
	o, err := object(x, "Object")
	if err != nil {
		return err
	}
	inst, err := x.Single("As Instance", gn.TBool)
	if err != nil {
		return err
	}
	if o == nil {
		x.SetField("Transform", gn.Single(gn.MatValue(gn.Identity)))
		x.SetField("Location", gn.Single(gn.VecValue(gn.Vec3{})))
		x.SetField("Rotation", gn.Single(gn.QuatValue(gn.QuatIdentity)))
		x.SetField("Scale", gn.Single(gn.VecValue(gn.Vec3{})))
		x.Set("Geometry", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	m := toMat(o.World)
	if x.Storage().Int("transform_space") == spaceRelative {
		m = toMat(selfInverse(x).Mul(o.World))
	}
	loc, r, s := gn.Decompose(m)
	x.SetField("Transform", gn.Single(gn.MatValue(m)))
	x.SetField("Location", gn.Single(gn.VecValue(gn.Vec3{X: float32(loc[0]), Y: float32(loc[1]), Z: float32(loc[2])})))
	x.SetField("Rotation", gn.Single(gn.QuatValue(gn.Mat3ToQuat(r))))
	x.SetField("Scale", gn.Single(gn.VecValue(gn.Vec3{X: float32(s[0]), Y: float32(s[1]), Z: float32(s[2])})))
	if o == x.Env.Object {
		x.Set("Geometry", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	place := gn.Identity
	if x.Storage().Int("transform_space") == spaceRelative {
		place = m
	}
	if inst.Bool(0) {
		x.Set("Geometry", gn.GeometryValue(&gn.Geometry{Instances: newInstances([]*gn.Reference{{Object: o}}, []int32{0}, []gn.Mat4{place}), Name: o.Name}))
		return nil
	}
	g := transformed(objectGeometry(x.Env, o), place).Copy()
	g.Name = o.Name
	x.Set("Geometry", gn.GeometryValue(g))
	return nil
}

func selfObject(x *gn.Exec) error {
	v := gn.Value{Type: gn.TObject}
	if x.Env.Object != nil {
		v.ID = x.Env.Object.Value
	}
	x.Set("Self Object", v)
	return nil
}

// idInput gives the data-block the node names, as the Object and Collection inputs do.
func idInput(out string, t gn.Type) gn.NodeFunc {
	return func(x *gn.Exec) error {
		x.Set(out, gn.Value{Type: t, ID: x.Node.V.Get("id")})
		return nil
	}
}

// collectionInfo makes an instance of a collection, its objects where they are less its instance offset, in world space or, Relative, in the evaluated object's space. Separate Children makes an instance of each of its child collections and objects instead, at its own place, or with Reset Children without it, ordered by name (naturalCompare), collections and objects together.
func collectionInfo(x *gn.Exec) error {
	v, err := x.In("Collection")
	if err != nil {
		return err
	}
	sep, err := x.Single("Separate Children", gn.TBool)
	if err != nil {
		return err
	}
	reset, err := x.Single("Reset Children", gn.TBool)
	if err != nil {
		return err
	}
	out := &gn.Geometry{}
	if !v.ID.Valid() || x.Env.Scene == nil {
		x.Set("Instances", gn.GeometryValue(out))
		return nil
	}
	col := x.Env.Scene.Collection(v.ID)
	out.Name = col.Name
	// The collection places its objects less its instance offset; Relative puts them where they are in the evaluated object's space, the offset undone.
	relative := x.Storage().Int("transform_space") == spaceRelative
	space := blend.Identity()
	if relative {
		space = selfInverse(x)
	}
	if !sep.Bool(0) {
		m := space
		if relative {
			m = m.Mul(offsetBy(col, 1))
		}
		out.Instances = newInstances([]*gn.Reference{{Collection: v.ID}}, []int32{0}, []gn.Mat4{toMat(m)})
		x.Set("Instances", gn.GeometryValue(out))
		return nil
	}
	var refs []*gn.Reference
	var names []string
	var own []gn.Mat4
	add := func(r *gn.Reference, name string, w blend.Mat4) {
		m := gn.Identity
		if !reset.Bool(0) {
			if !relative {
				w = offsetBy(col, -1).Mul(w)
			}
			m = toMat(space.Mul(w))
		}
		refs, names, own = append(refs, r), append(names, name), append(own, m)
	}
	for _, cc := range v.ID.List("children") {
		if c := cc.Get("collection"); c.Valid() {
			child := x.Env.Scene.Collection(c)
			add(&gn.Reference{Collection: c}, child.Name, offsetBy(child, 1))
		}
	}
	for _, o := range directObjects(x.Env.Scene, v.ID) {
		add(&gn.Reference{Object: o}, o.Name, o.World)
	}
	idx := make([]int32, len(refs))
	for i := range idx {
		idx[i] = int32(i)
	}
	byName := func(a, b int32) int { return naturalCompare(names[a], names[b]) }
	slices.SortStableFunc(idx, byName)
	xf := make([]gn.Mat4, len(idx))
	for i, k := range idx {
		xf[i] = own[k]
	}
	out.Instances = newInstances(refs, idx, xf)
	x.Set("Instances", gn.GeometryValue(out))
	return nil
}

// naturalCompare orders names as Blender 5.2 orders the children Collection Info separates: without regard to case, numbers by their value and then the one of fewer leading zeros first, a full stop before every other character, and names equal so far by their bytes.
func naturalCompare(a, b string) int {
	digits := func(s string) (zeros, end int) {
		for zeros < len(s) && s[zeros] == '0' {
			zeros++
		}
		for end = zeros; end < len(s) && s[end] >= '0' && s[end] <= '9'; end++ {
		}
		return zeros, end
	}
	rank := func(c byte) int {
		switch {
		case c == '.':
			return 0
		case c >= 'A' && c <= 'Z':
			c += 'a' - 'A'
		}
		return int(c)
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		za, ea := digits(a[i:])
		zb, eb := digits(b[j:])
		if ea > 0 && eb > 0 {
			na, nb := a[i+za:i+ea], b[j+zb:j+eb]
			if c := cmp.Or(cmp.Compare(len(na), len(nb)), cmp.Compare(na, nb), cmp.Compare(za, zb)); c != 0 {
				return c
			}
			i, j = i+ea, j+eb
			continue
		}
		if c := cmp.Compare(rank(a[i]), rank(b[j])); c != 0 {
			return c
		}
		i, j = i+1, j+1
	}
	return cmp.Or(cmp.Compare(len(a)-i, len(b)-j), cmp.Compare(a, b))
}

// offsetBy moves by sign times a collection's instance offset.
func offsetBy(c *blend.Collection, sign float64) blend.Mat4 {
	m := blend.Identity()
	if c != nil {
		m[12], m[13], m[14] = sign*c.Offset[0], sign*c.Offset[1], sign*c.Offset[2]
	}
	return m
}

// directObjects are the objects linked to collection col itself, in order.
func directObjects(sc *blend.Scene, col blend.Value) []*blend.Object {
	var out []*blend.Object
	for _, co := range col.List("gobject") {
		if o := sc.Object(co.Get("ob")); o != nil {
			out = append(out, o)
		}
	}
	return out
}

// maxPlaced bounds the objects one collection places, which child collections linked to several parents can multiply at each level.
const maxPlaced = 1 << 20

// placedObjects are the objects an instance of collection col places, in Blender's order: those of its child collections first, in the order they are linked and each with its own children first, then its own. An object linked to several of them is placed once for each.
func placedObjects(sc *blend.Scene, col *blend.Collection) []*blend.Object {
	in := make(map[*blend.Object]bool, len(col.Objects))
	for _, o := range col.Objects {
		in[o] = true
	}
	done := map[*blend.Collection][]*blend.Object{}
	var walk func(c *blend.Collection) []*blend.Object
	walk = func(c *blend.Collection) []*blend.Object {
		if out, ok := done[c]; ok {
			return out
		}
		// A damaged file's collection inside itself places nothing there.
		done[c] = nil
		var out []*blend.Object
		for _, cc := range c.Value.List("children") {
			if v := cc.Get("collection"); v.Valid() {
				out = append(out, walk(sc.Collection(v))...)
			}
		}
		for _, o := range directObjects(sc, c.Value) {
			if in[o] {
				out = append(out, o)
			}
		}
		done[c] = out[:min(len(out), maxPlaced)]
		return done[c]
	}
	return walk(col)
}

// referenceGeometry is the geometry instance reference r places, in its own space: its geometry, its object's, or the objects of its collection where they are less its instance offset, as instances.
func referenceGeometry(env *gn.Env, r *gn.Reference) *gn.Geometry {
	switch {
	case r.Geometry != nil:
		return r.Geometry
	case r.Object != nil:
		return objectGeometry(env, r.Object)
	case r.Collection.Valid() && env.Scene != nil:
		col := env.Scene.Collection(r.Collection)
		var refs []*gn.Reference
		var idx []int32
		var xf []gn.Mat4
		for _, o := range placedObjects(env.Scene, col) {
			idx = append(idx, int32(len(refs)))
			refs = append(refs, &gn.Reference{Object: o})
			xf = append(xf, toMat(offsetBy(col, -1).Mul(o.World)))
		}
		return &gn.Geometry{Instances: newInstances(refs, idx, xf)}
	}
	return &gn.Geometry{}
}

// realizeInstances replaces the selected instances by the geometry they place, moved by their transforms and with their attributes; nested instances are realized too, all of them with Realize All, else Depth levels below.
func realizeInstances(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	all, err := x.Single("Realize All", gn.TBool)
	if err != nil {
		return err
	}
	depth, err := x.Single("Depth", gn.TInt)
	if err != nil {
		return err
	}
	levels := int(depth.Int(0))
	if all.Bool(0) {
		levels = -1
	}
	out, err := realize(x.Env, g, gn.Identity, sel, levels)
	if err != nil {
		return err
	}
	x.Set("Geometry", gn.GeometryValue(out))
	return nil
}

// realize returns g moved by place with the instances sel selects realized, and levels more levels of instances within them, every level when negative. Each piece is moved before it is joined to others, so the handles that curves without them take in the join stay zero.
func realize(env *gn.Env, g *gn.Geometry, place gn.Mat4, sel *gn.Field, levels int) (*gn.Geometry, error) {
	in := g.Instances
	if in == nil || len(in.Refs) == 0 {
		return transformed(g, place), nil
	}
	s := gn.BoolValue(true)
	if sel != nil {
		var err error
		if s, err = gn.NewContext(in, gn.Instance).Eval(sel); err != nil {
			return nil, err
		}
	}
	attrs, err := Propagated(in, gn.Instance)
	if err != nil {
		return nil, err
	}
	parts := []*gn.Geometry{transformed(&gn.Geometry{Mesh: g.Mesh, Points: g.Points, Curves: g.Curves, Volume: g.Volume, Bundle: g.Bundle}, place)}
	var kept []int
	for i := range in.Refs {
		if !s.Bool(i) {
			kept = append(kept, i)
			continue
		}
		piece := referenceGeometry(env, in.References[in.Refs[i]])
		at := in.Transform(i)
		if place != gn.Identity {
			at = place.Mul(at)
		}
		if levels == 0 {
			piece = transformed(piece, at)
		} else if piece, err = realize(env, piece, at, nil, levels-1); err != nil {
			return nil, err
		}
		for _, c := range piece.Components() {
			nc := gn.CopyComponent(c)
			// An instance's attributes go on the points it places, and on the curves of curves.
			d := pointDomain(c)
			if _, ok := c.(*gn.Curves); ok {
				d = gn.Curve
			}
			for _, a := range attrs {
				if nc.Attrs().Get(a.Name) != nil {
					continue
				}
				v := gn.NewArray(a.Data.Type, 1)
				v.Copy(0, a.Data, i)
				nc.Attrs().Set(&gn.Attribute{Name: a.Name, Domain: d, DataType: a.DataType, Data: v.Expand(c.Size(d))})
			}
			piece = piece.Replace(nc)
		}
		parts = append(parts, piece)
	}
	if len(kept) > 0 {
		rest := &gn.Instances{References: in.References}
		for _, k := range kept {
			rest.Refs = append(rest.Refs, in.Refs[k])
		}
		gatherAttrs(&rest.Attributes, in.Attributes, map[gn.Domain][]int{gn.Instance: kept})
		parts = append(parts, transformed(&gn.Geometry{Instances: rest}, place))
	}
	out := Join(parts...)
	out.Name = g.Name
	return out, nil
}

// instanceBounds gives the corners of the box around the geometry each instance places, in the instance's own space, with points' radii when Use Radius says so; zero for an instance of nothing.
type instanceBoundsInput struct {
	env    *gn.Env
	max    bool
	radius *gn.Field
}

func (b instanceBoundsInput) Eval(c *gn.Context) (*gn.Array, error) {
	in, ok := c.Comp.(*gn.Instances)
	if !ok || c.Domain != gn.Instance {
		return gn.VecValue(gn.Vec3{}), nil
	}
	r, err := c.Eval(b.radius)
	if err != nil {
		return nil, err
	}
	out := gn.NewArray(gn.TVector, len(in.Refs))
	for i, ref := range in.Refs {
		lo, hi, ok := bounds(b.env, referenceGeometry(b.env, in.References[ref]), r.Bool(i), gn.Identity)
		p := lo
		if b.max {
			p = hi
		}
		if ok {
			out.SetVec(i, gn.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		}
	}
	return out, nil
}

func instanceBounds(x *gn.Exec) error {
	r, err := x.Field("Use Radius", gn.TBool)
	if err != nil {
		return err
	}
	x.SetField("Min", gn.FromInput(gn.TVector, instanceBoundsInput{x.Env, false, r}))
	x.SetField("Max", gn.FromInput(gn.TVector, instanceBoundsInput{x.Env, true, r}))
	return nil
}
