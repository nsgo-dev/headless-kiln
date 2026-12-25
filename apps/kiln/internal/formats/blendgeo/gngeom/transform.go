package gngeom

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// transformGeometry moves every component by one transform, made of Translation, Rotation and Scale in components mode and the Transform input in matrix mode: the positions of meshes, point clouds and curves (and curves' handles), and the transforms of instances. A point cloud's radii do not change.
func transformGeometry(x *gn.Exec) error {
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	var m gn.Mat4
	if mode.I[0] == 1 {
		a, err := x.Single("Transform", gn.TMatrix)
		if err != nil {
			return err
		}
		m = a.Mat(0)
	} else {
		t, err := x.Single("Translation", gn.TVector)
		if err != nil {
			return err
		}
		r, err := x.Single("Rotation", gn.TRotation)
		if err != nil {
			return err
		}
		s, err := x.Single("Scale", gn.TVector)
		if err != nil {
			return err
		}
		v64 := func(v gn.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }
		m = gn.Recompose(v64(t.Vec(0)), normalize(r.Quat(0)), v64(s.Vec(0)))
	}
	return geometryNode(x, "Geometry", func(c gn.Component) (gn.Component, error) {
		return Transform(c, m), nil
	})
}

func normalize(q gn.Quat) gn.Quat {
	l := float32(0)
	for _, v := range q {
		l += v * v
	}
	if l == 0 {
		return gn.QuatIdentity
	}
	l = float32(1 / math.Sqrt(float64(l)))
	return gn.Quat{q[0] * l, q[1] * l, q[2] * l, q[3] * l}
}

// Transform returns component c moved by m; a volume's grids keep their voxels and move by their transforms.
func Transform(c gn.Component, m gn.Mat4) gn.Component {
	if v, ok := c.(*gn.Volume); ok {
		out := v.Copy()
		for i, ng := range out.Grids {
			g := ng.Grid.Copy()
			g.Transform = gn.MulTransform(m, g.Transform)
			out.Grids[i].Grid = g
		}
		return out
	}
	if gp, ok := c.(*gn.GreasePencil); ok {
		// A Grease Pencil moves by its layers' transforms; the drawings keep their points.
		out := gp.Copy()
		for i, l := range gp.Layers {
			nl := *l
			nl.Transform = m.Mul(l.Transform)
			out.Layers[i] = &nl
		}
		return out
	}
	if in, ok := c.(*gn.Instances); ok {
		out := in.Copy()
		tr := gn.NewArray(gn.TMatrix, len(in.Refs))
		for i := range in.Refs {
			tr.SetMat(i, m.Mul(in.Transform(i)))
		}
		out.Set(&gn.Attribute{Name: "instance_transform", Domain: gn.Instance, DataType: gn.DFloat4x4, Data: tr})
		return out
	}
	names := []string{"position"}
	if _, ok := c.(*gn.Curves); ok {
		names = append(names, "handle_left", "handle_right")
	}
	out := gn.CopyComponent(c)
	for _, name := range names {
		a := c.Attrs().Get(name)
		if a == nil || a.Data.Type != gn.TVector {
			continue
		}
		moved := gn.NewArray(gn.TVector, a.Data.Len())
		for i := range a.Data.Len() {
			moved.SetVec(i, m.Point(a.Data.Vec(i)))
		}
		b := *a
		b.Data = moved
		out.Attrs().Set(&b)
	}
	return out
}

// setPosition moves the selected points of meshes, point clouds and curves, and the selected instances, to Position plus Offset, both evaluated before any moves; an instance moves by the translation of its transform, and the geometry it places stays as it is.
func setPosition(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	fs, err := x.Fields(gn.TVector, "Position", "Offset")
	if err != nil {
		return err
	}
	moved := gn.Map("Set Position", fs, gn.TVector, func(c *gn.Call, i int) {
		p, o := c.Vec(0, i), c.Vec(1, i)
		c.Out(0).SetVec(i, gn.Vec3{X: p.X + o.X, Y: p.Y + o.Y, Z: p.Z + o.Z})
	})
	return geometryNode(x, "Geometry", func(c gn.Component) (gn.Component, error) {
		if in, ok := c.(*gn.Instances); ok {
			return setInstancePositions(in, sel, moved)
		}
		out, err := write(c, "position", gn.Point, gn.DFloat3, sel, moved)
		if cv, ok := out.(*gn.Curves); ok && err == nil && gn.MoveHandles != nil {
			return gn.MoveHandles(cv, c.(*gn.Curves)), nil
		}
		return out, err
	})
}

// setInstancePositions gives the selected instances of in the translations moved, evaluated on the instance domain.
func setInstancePositions(in *gn.Instances, sel, moved *gn.Field) (gn.Component, error) {
	if len(in.Refs) == 0 {
		return in, nil
	}
	ctx := gn.NewContext(in, gn.Instance)
	s, err := ctx.Eval(sel)
	if err != nil {
		return nil, err
	}
	p, err := ctx.Eval(moved)
	if err != nil {
		return nil, err
	}
	xf := transforms(in)
	for i := range xf {
		if s.Bool(i) {
			v := p.Vec(i)
			xf[i][12], xf[i][13], xf[i][14] = v.X, v.Y, v.Z
		}
	}
	out := in.Copy()
	setTransforms(out, xf)
	return out, nil
}

// points makes a point cloud of Count points, each at its Position with its Radius, both evaluated per point.
func points(x *gn.Exec) error {
	count, err := x.Single("Count", gn.TInt)
	if err != nil {
		return err
	}
	n := int(count.I[0])
	if n <= 0 {
		x.Set("Geometry", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	if err := blend.CheckSize("points", n); err != nil {
		return err
	}
	pc := &gn.PointCloud{}
	pc.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: gn.NewArray(gn.TVector, n)})
	ctx := gn.NewContext(pc, gn.Point)
	pos, err := x.Field("Position", gn.TVector)
	if err != nil {
		return err
	}
	radius, err := x.Field("Radius", gn.TFloat)
	if err != nil {
		return err
	}
	p, err := ctx.EvalFull(pos)
	if err != nil {
		return fmt.Errorf("its position: %w", err)
	}
	r, err := ctx.EvalFull(radius)
	if err != nil {
		return fmt.Errorf("its radius: %w", err)
	}
	out := &gn.PointCloud{}
	out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: p})
	out.Set(&gn.Attribute{Name: "radius", Domain: gn.Point, DataType: gn.DFloat, Data: r})
	x.Set("Geometry", gn.GeometryValue(&gn.Geometry{Points: out}))
	return nil
}
