package gnmesh

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Mesh Boolean's operations and solvers, as its custom1 and custom2 number them.
const (
	boolIntersect  = 0
	boolUnion      = 1
	boolDifference = 2

	boolFloat    = 1
	boolManifold = 2
)

// meshBoolean is Mesh Boolean: in Difference, the mesh of Mesh 1 cut by each mesh of Mesh 2 in turn; in Union and Intersect, the first mesh of Mesh 2 joined with or intersected with each of the others. It is the Boolean modifier's Exact cut, blendgen.BooleanJoined, with the attributes each solver carries, and Intersecting Edges is on for the edges where faces of different meshes meet; the meshes must be closed and not intersect themselves, and Self Intersection and Hole Tolerant are not evaluated. Meshes inside instances are left out. The vertex and face order is not Blender's.
func meshBoolean(x *gn.Exec) error {
	op := x.Prop("custom1")
	var meshes []*gn.Mesh
	if op == boolDifference {
		g, err := x.Geometry("Mesh 1")
		if err != nil {
			return err
		}
		if g == nil || g.Mesh == nil || g.Mesh.Faces() == 0 {
			x.Set("Mesh", gn.GeometryValue(&gn.Geometry{}))
			x.SetField("Intersecting Edges", gn.Single(gn.BoolValue(false)))
			return nil
		}
		meshes = append(meshes, g.Mesh)
	}
	ins, err := x.Ins("Mesh 2")
	if err != nil {
		return err
	}
	for _, v := range ins {
		if v.Geometry != nil && v.Geometry.Mesh != nil && v.Geometry.Mesh.Faces() > 0 {
			meshes = append(meshes, v.Geometry.Mesh)
		}
	}
	var cop cadcore.BooleanOp
	switch op {
	case boolIntersect:
		cop = cadcore.BoolIntersect
	case boolUnion:
		cop = cadcore.BoolUnion
	case boolDifference:
		cop = cadcore.BoolSubtract
	default:
		return fmt.Errorf("Mesh Boolean operation %d is not evaluated", op)
	}
	out := &gn.Geometry{}
	if len(meshes) > 0 {
		var work blendgen.BooleanWork
		for k, m := range meshes {
			if err := work.Add(fmt.Sprintf("mesh %d", k+1), len(m.CornerVerts)); err != nil {
				return err
			}
		}
		meshes, mats := booleanMaterials(meshes, op == boolDifference)
		if len(meshes) == 1 {
			m := meshes[0].Copy()
			src := &blend.Mesh{}
			if m.Src != nil {
				c := *m.Src
				src = &c
			}
			src.Materials = mats
			m.Src = src
			x.Set("Mesh", gn.GeometryValue(&gn.Geometry{Mesh: m}))
			x.SetField("Intersecting Edges", gn.Single(gn.BoolValue(false)))
			return nil
		}
		// Each face names the mesh it comes from, so that the edges where two meshes meet can be told apart.
		srcName := gn.NewAnonymous("Source")
		tagged := func(k int) *blend.Mesh {
			m := meshes[k].Copy()
			id := gn.NewArray(gn.TInt, m.Faces())
			for f := range id.I {
				id.I[f] = int32(k)
			}
			m.Set(&gn.Attribute{Name: srcName, Domain: gn.Face, DataType: gn.DInt, Data: id})
			return m.ToBlend()
		}
		joined := tagged(0)
		starts := [][2]int{{0, 0}}
		for k := range meshes[1:] {
			starts = append(starts, [2]int{len(joined.Positions), joined.Faces()})
			b := tagged(k + 1)
			joined = joined.Join(b, blend.Identity(), joined.VertexGroups, b.VertexGroups)
		}
		starts = append(starts, [2]int{len(joined.Positions), joined.Faces()})
		solver := blendgen.BooleanExact
		switch x.Prop("custom2") {
		case boolFloat:
			solver = blendgen.BooleanFloat
		case boolManifold:
			solver = blendgen.BooleanManifold
		}
		differs := func(detail string) {
			if x.Env.Differs != nil {
				x.Env.Differs("Mesh Boolean: " + detail)
			}
		}
		res, err := blendgen.BooleanJoined(joined, starts, cop, solver, differs)
		if err != nil {
			return err
		}
		res.Materials = mats
		m := gn.FromBlend(res)
		ieName := gn.NewAnonymous("Intersecting Edges")
		m.Set(&gn.Attribute{Name: ieName, Domain: gn.Edge, DataType: gn.DBool, Data: intersectingEdges(m, m.Get(srcName))})
		m.Remove(srcName)
		out.Mesh = m
		x.Set("Mesh", gn.GeometryValue(out))
		x.SetField("Intersecting Edges", gn.FromInput(gn.TBool, gn.NamedInput{Name: ieName, Type: gn.TBool}))
		return nil
	}
	x.Set("Mesh", gn.GeometryValue(out))
	x.SetField("Intersecting Edges", gn.Single(gn.BoolValue(false)))
	return nil
}

// intersectingEdges is on for each edge of m between faces that come from different meshes, by the face attribute src.
func intersectingEdges(m *gn.Mesh, src *gn.Attribute) *gn.Array {
	out := gn.NewArray(gn.TBool, len(m.Edges))
	if src == nil {
		return out
	}
	from := make([]int32, len(m.Edges))
	for i := range from {
		from[i] = -1
	}
	edges := gn.MeshCornerEdges(m)
	for f := range m.Faces() {
		k := src.Data.Int(f)
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			e := edges[c]
			if from[e] < 0 {
				from[e] = k
			} else if from[e] != k {
				out.B[e] = true
			}
		}
	}
	return out
}

// booleanMaterials returns meshes with their material_index moved to the material slots of the result, and those slots: each mesh's slots in turn, one empty slot for a mesh without any, each kept once where it first comes. The empty slots are left out of the result's slots, all but that of Mesh 1 in Difference, but the indices still count them, as Blender's do.
func booleanMaterials(meshes []*gn.Mesh, first bool) ([]*gn.Mesh, []*blend.Material) {
	var all []*blend.Material
	slots := make([][]int32, len(meshes))
	for k, m := range meshes {
		own := []*blend.Material{nil}
		if m.Src != nil && len(m.Src.Materials) > 0 {
			own = m.Src.Materials
		}
		for _, mat := range own {
			i := slices.Index(all, mat)
			if i < 0 {
				i = len(all)
				all = append(all, mat)
			}
			slots[k] = append(slots[k], int32(i))
		}
	}
	var mats []*blend.Material
	for i, mat := range all {
		if mat != nil || first && slices.Contains(slots[0], int32(i)) {
			mats = append(mats, mat)
		}
	}
	if len(all) < 2 {
		return meshes, mats
	}
	out := make([]*gn.Mesh, len(meshes))
	for k, m := range meshes {
		src := gn.NewArray(gn.TInt, 1)
		if a := m.Get("material_index"); a != nil && a.Domain == gn.Face {
			src = gn.ConvertArray(a.Data, gn.TInt)
		}
		idx := gn.NewArray(gn.TInt, m.Faces())
		for f := range m.Faces() {
			i := src.Int(f)
			if i < 0 || int(i) >= len(slots[k]) {
				i = 0
			}
			idx.SetInt(f, slots[k][i])
		}
		out[k] = m.Copy()
		out[k].Set(&gn.Attribute{Name: "material_index", Domain: gn.Face, DataType: gn.DInt, Data: idx})
	}
	return out, mats
}
