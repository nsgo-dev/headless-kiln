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

// mikkTangents are the MikkTSpace tangents of uv at each corner of m, whose corner normals are ns: triangles and quads as they are, which MikkTSpace cuts on the diagonal shorter in UV space and joins again, and other faces as the triangles Blender draws them with, a corner of an n-gon on more than one triangle taking the frame of the last.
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
	// Each face lists its corners, which MikkTSpace welds where they are equal.
	bm := m.ToBlend()
	var faces [][]uint32
	for f := range m.Faces() {
		a, b := m.FaceOffsets[f], m.FaceOffsets[f+1]
		if b-a <= 4 {
			face := make([]uint32, 0, b-a)
			for c := a; c < b; c++ {
				face = append(face, uint32(c))
			}
			faces = append(faces, face)
			continue
		}
		for _, tri := range bm.Triangles(f) {
			faces = append(faces, []uint32{uint32(tri[0]), uint32(tri[1]), uint32(tri[2])})
		}
	}
	out := gn.NewArray(gn.TVector, n)
	if len(faces) == 0 {
		return out, nil
	}
	ts, err := mesh3d.GenerateMikkTSpaceCorners(faces, pos, nrm, uvs)
	if err != nil {
		return nil, err
	}
	i := 0
	for _, face := range faces {
		for _, c := range face {
			t := ts[i]
			out.SetVec(int(c), gn.Vec3{X: t.X, Y: t.Y, Z: t.Z})
			i++
		}
	}
	return out, nil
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
