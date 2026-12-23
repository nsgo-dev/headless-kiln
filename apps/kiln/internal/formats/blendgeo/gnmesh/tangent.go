package gnmesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/mesh3d"
)

// tangentFast is UV Tangent's Fast method, as its Method menu numbers it; Exact is 0.
const tangentFast = 1

// uvTangent gives each corner the tangent of the UV field at it: by MikkTSpace in the Exact method, the one Blender's tangents and normal maps use, and in the Fast method the tangent of the corner's last triangle. Elements of other components and other domains read the corners' values interpolated to them. Blender 5.2 gives other tangents in the Exact method on flat-shaded faces far from flat, and in the Fast method on quads far from flat, which it may cut on the other diagonal, and for a UV field that varies only from vertex to vertex, which it seems to evaluate per vertex.
func uvTangent(x *gn.Exec) error {
	mode, err := x.Single("Method", gn.TMenu)
	if err != nil {
		return err
	}
	uv, err := x.Field("UV", gn.TVector)
	if err != nil {
		return err
	}
	fast := mode.Int(0) == tangentFast
	x.SetField("Tangent", gn.FromInput(gn.TVector, meshInput{t: gn.TVector, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		uvs, err := c.On(gn.Corner).Eval(uv)
		if err != nil {
			return nil, err
		}
		ns, err := c.On(gn.Corner).Eval(gn.FromInput(gn.TVector, gn.NormalInput{}))
		if err != nil {
			return nil, err
		}
		m := t.m
		var a *gn.Array
		if fast {
			a = fastTangents(m, uvs)
		} else if a, err = mikkTangents(m, uvs, ns); err != nil {
			return nil, err
		}
		if c.Domain == gn.Corner {
			return a, nil
		}
		return m.Adapt(a, gn.Corner, c.Domain)
	}}))
	return nil
}

// mikkTangents are the MikkTSpace tangents of uv at each corner of m, whose corner normals are ns, over tangentTriangles. A corner of an n-gon on more than one triangle takes the frame of the last, where MikkTSpace gives them different ones: mesh3d's MikkTSpace takes triangles only and gives one tangent per vertex (https://github.com/nsgo-dev/nsgo-game/issues/4934).
func mikkTangents(m *gn.Mesh, uv, ns *gn.Array) (*gn.Array, error) {
	ps := m.Positions()
	n := len(m.CornerVerts)
	pos, nrm, uvs := make([]math3d.Vec3, n), make([]math3d.Vec3, n), make([]math3d.Vec2, n)
	for c, v := range m.CornerVerts {
		p, nn, t := ps.Vec(int(v)), ns.Vec(c), uv.Vec(c)
		pos[c] = math3d.Vec3{X: p.X, Y: p.Y, Z: p.Z}
		nrm[c] = math3d.Vec3{X: nn.X, Y: nn.Y, Z: nn.Z}
		// mesh3d takes UVs as glTF lays them out, V down; the flip leaves the tangent as it is.
		uvs[c] = math3d.Vec2{X: t.X, Y: 1 - t.Y}
	}
	// Each triangle's corners are vertices of their own, so that mesh3d, which welds equal vertices itself, gives each its triangle's frame.
	var corners []int32
	for _, tri := range tangentTriangles(m, uv) {
		corners = append(corners, tri[0], tri[1], tri[2])
	}
	out := gn.NewArray(gn.TVector, n)
	if len(corners) == 0 {
		return out, nil
	}
	mm := &mesh3d.Mesh{Positions: make([]math3d.Vec3, len(corners)), Normals: make([]math3d.Vec3, len(corners)), UVs: make([]math3d.Vec2, len(corners)), Indices: make([]uint32, len(corners))}
	for i, c := range corners {
		mm.Positions[i], mm.Normals[i], mm.UVs[i], mm.Indices[i] = pos[c], nrm[c], uvs[c], uint32(i)
	}
	if err := mm.GenerateMikkTSpaceTangents(); err != nil {
		return nil, err
	}
	for i, c := range corners {
		t := mm.Tangents[i]
		out.SetVec(int(c), gn.Vec3{X: t.X, Y: t.Y, Z: t.Z})
	}
	return out, nil
}

// tangentTriangles are the triangles UV Tangent cuts m's faces into, as corner indices: those Blender draws them with, but for quads, which MikkTSpace cuts on their diagonal shorter in UV space, or, the two being as long, in space.
func tangentTriangles(m *gn.Mesh, uv *gn.Array) [][3]int32 {
	ps := m.Positions()
	bm := m.ToBlend()
	var out [][3]int32
	for f := range m.Faces() {
		a := m.FaceOffsets[f]
		if m.FaceOffsets[f+1]-a != 4 {
			out = append(out, bm.Triangles(f)...)
			continue
		}
		dist := func(i, j int32, v func(c int32) gn.Vec3) float32 {
			p, q := v(a+i), v(a+j)
			x, y, z := q.X-p.X, q.Y-p.Y, q.Z-p.Z
			return x*x + y*y + z*z
		}
		uv2 := func(c int32) gn.Vec3 { t := uv.Vec(int(c)); return gn.Vec3{X: t.X, Y: t.Y} }
		pos := func(c int32) gn.Vec3 { return ps.Vec(int(m.CornerVerts[c])) }
		d02, d13 := dist(0, 2, uv2), dist(1, 3, uv2)
		if d02 == d13 {
			d02, d13 = dist(0, 2, pos), dist(1, 3, pos)
		}
		if d13 < d02 {
			out = append(out, [3]int32{a, a + 1, a + 3}, [3]int32{a + 1, a + 2, a + 3})
		} else {
			out = append(out, [3]int32{a, a + 1, a + 2}, [3]int32{a, a + 2, a + 3})
		}
	}
	return out
}

// fastTangents gives each corner of m the unit tangent of uv over the last of its face's triangles that holds it, the triangles Blender draws the face with.
func fastTangents(m *gn.Mesh, uv *gn.Array) *gn.Array {
	ps := m.Positions()
	out := gn.NewArray(gn.TVector, len(m.CornerVerts))
	bm := m.ToBlend()
	for f := range m.Faces() {
		for _, tri := range bm.Triangles(f) {
			p0, p1, p2 := ps.Vec(int(m.CornerVerts[tri[0]])), ps.Vec(int(m.CornerVerts[tri[1]])), ps.Vec(int(m.CornerVerts[tri[2]]))
			t0, t1, t2 := uv.Vec(int(tri[0])), uv.Vec(int(tri[1])), uv.Vec(int(tri[2]))
			e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
			e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
			du1, dv1 := float64(t1.X-t0.X), float64(t1.Y-t0.Y)
			du2, dv2 := float64(t2.X-t0.X), float64(t2.Y-t0.Y)
			var tan [3]float64
			for k := range 3 {
				tan[k] = e1[k]*dv2 - e2[k]*dv1
			}
			if du1*dv2-du2*dv1 < 0 {
				tan = [3]float64{-tan[0], -tan[1], -tan[2]}
			}
			l := math.Sqrt(tan[0]*tan[0] + tan[1]*tan[1] + tan[2]*tan[2])
			if l > 0 {
				tan = [3]float64{tan[0] / l, tan[1] / l, tan[2] / l}
			}
			for _, c := range tri {
				out.SetVec(int(c), gn.Vec3{X: float32(tan[0]), Y: float32(tan[1]), Z: float32(tan[2])})
			}
		}
	}
	return out
}
