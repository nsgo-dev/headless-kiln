package gn

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The geometry a modifier makes beyond its mesh, carried on the .blend mesh it returns: instances as copies of meshes and objects in the object's space, point clouds as one point cloud, its own curves as they are, and the curves of its instances and Grease Pencil reported as left out.

// toBlendGeometry returns the .blend mesh of geometry set g, the modified object's mesh m standing in when g has no mesh: g's mesh with g's instances, flattened through nested instances and collections, its point clouds, those inside instances moved into place and joined, its curves, and what it leaves out.
func toBlendGeometry(env *Env, g *Geometry, m *blend.Mesh) *blend.Mesh {
	var out *blend.Mesh
	if g.Mesh != nil {
		out = g.Mesh.ToBlend()
	} else {
		out = &blend.Mesh{Name: m.Name, Materials: m.Materials}
	}
	c := *out
	c.Instances, c.Points, c.Curves, c.LeftOut = nil, nil, nil, nil
	w := &writeback{env: env, out: &c, meshes: map[*Mesh]*blend.Mesh{}}
	w.points(g.Points, Identity)
	if g.Curves != nil && g.Curves.Size(Curve) > 0 {
		mats := g.Curves.Materials
		if mats == nil && m.Curves != nil {
			mats = m.Curves.Materials
		}
		c.Curves = g.Curves.ToBlend(c.Name, mats)
	}
	w.greasePencil(g.GreasePencil)
	if g.Instances != nil {
		w.instances(g.Instances, Identity, 0)
	}
	return &c
}

type writeback struct {
	env    *Env
	out    *blend.Mesh
	meshes map[*Mesh]*blend.Mesh
}

func (w *writeback) curves(c *Curves) {
	if c == nil || c.Size(Curve) == 0 {
		return
	}
	w.out.LeftOut = append(w.out.LeftOut, fmt.Sprintf("%d curves, which kiln does not draw, as Blender's glTF exporter leaves curves out", c.Size(Curve)))
}

func (w *writeback) greasePencil(gp *GreasePencil) {
	if gp == nil || len(gp.Layers) == 0 {
		return
	}
	w.out.LeftOut = append(w.out.LeftOut, fmt.Sprintf("a Grease Pencil of %d layers, which kiln draws only as a Grease Pencil object's own data", len(gp.Layers)))
}

// points adds point cloud p, moved by m, to the mesh's point cloud.
func (w *writeback) points(p *PointCloud, m Mat4) {
	if p == nil || p.Size(Point) == 0 {
		return
	}
	pc := w.out.Points
	if pc == nil {
		pc = &blend.PointCloud{Name: w.out.Name}
		w.out.Points = pc
	}
	n, before := p.Size(Point), len(pc.Positions)
	pos, _, _ := Read(p, "position", Point)
	radius, ok, _ := Read(p, "radius", Point)
	for i := range n {
		v := m.Point(pos.Vec(i))
		pc.Positions = append(pc.Positions, [3]float32{v.X, v.Y, v.Z})
		r := float32(0.01)
		if ok {
			r = ConvertArray(radius, TFloat).Float(i)
		}
		pc.Radius = append(pc.Radius, r)
	}
	// Attributes keep their place among those already met; points without one take zeros.
	for _, a := range p.List {
		if a.Name == "position" || a.Name == "radius" || a.DataType == DString {
			continue
		}
		vals := toValues(a.DataType, a.Data.Expand(n))
		k := -1
		for j := range pc.Attributes {
			if pc.Attributes[j].Name == a.Name {
				k = j
			}
		}
		if k < 0 {
			pc.Attributes = append(pc.Attributes, blend.Attribute{Name: a.Name, Domain: "point", Type: a.DataType.Name(), Components: a.DataType.Components(), Values: make([]float32, before*a.DataType.Components())})
			k = len(pc.Attributes) - 1
		}
		pa := &pc.Attributes[k]
		if pa.Components != a.DataType.Components() {
			continue
		}
		pa.Values = append(pa.Values[:before*pa.Components], vals...)
	}
	for j := range pc.Attributes {
		pa := &pc.Attributes[j]
		for len(pa.Values) < len(pc.Positions)*pa.Components {
			pa.Values = append(pa.Values, 0)
		}
	}
}

// instances adds the copies instances in place, each moved by m after its own transform.
func (w *writeback) instances(in *Instances, m Mat4, depth int) {
	for i, r := range in.Refs {
		w.reference(in.References[r], m.Mul(in.Transform(i)), depth)
	}
}

func (w *writeback) reference(r *Reference, m Mat4, depth int) {
	switch {
	case r.Object != nil:
		w.out.Instances = append(w.out.Instances, blend.MeshInstance{Object: r.Object, Transform: blendMat(m)})
	case r.Collection.Valid() && w.env.Scene != nil:
		col := w.env.Scene.Collection(r.Collection)
		for _, o := range col.Objects {
			off := blend.Identity()
			off[12], off[13], off[14] = -col.Offset[0], -col.Offset[1], -col.Offset[2]
			w.out.Instances = append(w.out.Instances, blend.MeshInstance{Object: o, Transform: blendMat(m).Mul(off.Mul(o.World))})
		}
	case r.Geometry != nil:
		g := r.Geometry
		if g.Mesh != nil && g.Mesh.Faces()+len(g.Mesh.Edges)+g.Mesh.Verts() > 0 {
			bm := w.meshes[g.Mesh]
			if bm == nil {
				bm = g.Mesh.ToBlend()
				w.meshes[g.Mesh] = bm
			}
			w.out.Instances = append(w.out.Instances, blend.MeshInstance{Mesh: bm, Transform: blendMat(m)})
		}
		w.points(g.Points, m)
		w.curves(g.Curves)
		w.greasePencil(g.GreasePencil)
		if g.Instances != nil && depth < 64 {
			w.instances(g.Instances, m, depth+1)
		}
	}
}

func blendMat(m Mat4) blend.Mat4 {
	var out blend.Mat4
	for i, v := range m {
		out[i] = float64(v)
	}
	return out
}

func toGNMat(m blend.Mat4) Mat4 {
	var out Mat4
	for i, v := range m {
		out[i] = float32(v)
	}
	return out
}

// FromBlendGeometry returns the geometry set of .blend mesh m, with the instances, point cloud and curves an earlier Geometry Nodes modifier left on it, or the curves or points of the object it stands for (blend.Object.Geometry); a mesh without elements that carries curves or points gives no mesh component, as the geometry of a Curves object, a curve object or a point cloud has none.
func FromBlendGeometry(m *blend.Mesh) *Geometry {
	g := &Geometry{Mesh: FromBlend(m)}
	if m.Curves != nil {
		g.Curves = FromBlendCurves(m.Curves)
	}
	if len(m.Positions) == 0 && (m.Curves != nil || m.Points != nil) {
		g.Mesh = nil
	}
	if len(m.Instances) > 0 {
		in := &Instances{}
		xf := NewArray(TMatrix, len(m.Instances))
		for i, mi := range m.Instances {
			r := &Reference{Object: mi.Object}
			if mi.Mesh != nil {
				r = &Reference{Geometry: &Geometry{Mesh: FromBlend(mi.Mesh)}}
			}
			in.Refs = append(in.Refs, int32(len(in.References)))
			in.References = append(in.References, r)
			xf.SetMat(i, toGNMat(mi.Transform))
		}
		in.Set(&Attribute{Name: "instance_transform", Domain: Instance, DataType: DFloat4x4, Data: xf})
		g.Instances = in
	}
	if pc := m.Points; pc != nil && len(pc.Positions) > 0 {
		p := &PointCloud{}
		pos := NewArray(TVector, len(pc.Positions))
		for i, v := range pc.Positions {
			pos.SetVec(i, Vec3{X: v[0], Y: v[1], Z: v[2]})
		}
		p.Set(&Attribute{Name: "position", Domain: Point, DataType: DFloat3, Data: pos})
		// A point cloud that stores no radius has 0.01 at every point, as Blender reads it.
		if slices.ContainsFunc(pc.Radius, func(r float32) bool { return r != 0.01 }) {
			radius := NewArray(TFloat, len(pc.Radius))
			copy(radius.F, pc.Radius)
			p.Set(&Attribute{Name: "radius", Domain: Point, DataType: DFloat, Data: radius})
		}
		for _, a := range pc.Attributes {
			if dt, ok := DataTypeByName(a.Type); ok && dt != DString {
				p.Set(&Attribute{Name: a.Name, Domain: Point, DataType: dt, Data: fromValues(dt, a.Values)})
			}
		}
		g.Points = p
	}
	return g
}
