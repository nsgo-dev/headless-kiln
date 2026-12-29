package authorwinding

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Thicken makes a closed wall of an open sheet, such as a tube without ends, a bucket or a dish, whose back a renderer would leave out. The sheet is the triangles from offset from of indices on, facing the way their vertex normals point. Its other side is added thickness behind it, and a rim along its open edges. Where faces meet at an angle, as the side and the bottom of a bucket do, neither wall gets thinner than thickness. It is the even solidify of package authorsolidify, which depends on the generators and so cannot serve them, for a part of a mesh under construction.
func Thicken(positions, normals *[]math3d.Vec3, uvs *[]math3d.Vec2, indices *[]uint32, from int, thickness float32) {
	sheet := (*indices)[from:]
	beside := neighbours(*positions, sheet, false)
	place := places(*positions)
	count := len(sheet) / 3

	// The faces at each place, by which the sheet's other side is offset.
	type corner struct {
		normal math3d.Vec3 // unit normal
		angle  float32
	}
	corners := map[int32][]corner{}
	for i := range count {
		if beside[i*3] == flat {
			continue
		}
		t := sheet[i*3 : i*3+3]
		normal := faceNormal(*positions, t).Norm()
		if normal.Dot((*normals)[t[0]].Add((*normals)[t[1]]).Add((*normals)[t[2]])) < 0 {
			normal = normal.Scale(-1)
		}
		for k, v := range t {
			p := (*positions)[v]
			a, b := (*positions)[t[(k+1)%3]].Sub(p).Norm(), (*positions)[t[(k+2)%3]].Sub(p).Norm()
			corners[place[v]] = append(corners[place[v]], corner{normal, float32(math.Acos(float64(math3d.Clamp(a.Dot(b), -1, 1))))})
		}
	}
	offsets := make(map[int32]math3d.Vec3, len(corners))
	for at, faces := range corners {
		var mean math3d.Vec3
		for _, f := range faces {
			mean = mean.Add(f.normal.Scale(f.angle))
		}
		mean = mean.Norm()
		steepest := float32(1)
		for _, f := range faces {
			steepest = min(steepest, mean.Dot(f.normal))
		}
		offsets[at] = mean.Scale(-thickness / max(steepest, 0.5))
	}

	behind := map[uint32]uint32{} // vertex of the sheet to that of its other side
	back := func(v uint32) uint32 {
		w, ok := behind[v]
		if !ok {
			w = uint32(len(*positions))
			behind[v] = w
			*positions = append(*positions, (*positions)[v].Add(offsets[place[v]]))
			*normals = append(*normals, (*normals)[v].Scale(-1))
			*uvs = append(*uvs, (*uvs)[v])
		}
		return w
	}
	for i := range count {
		if beside[i*3] == flat {
			continue
		}
		t := [3]uint32{sheet[i*3], sheet[i*3+1], sheet[i*3+2]}
		*indices = append(*indices, back(t[0]), back(t[2]), back(t[1]))
		for k := range 3 {
			if beside[i*3+k] != none {
				continue
			}
			a, b := t[k], t[(k+1)%3]
			rim := [4]math3d.Vec3{(*positions)[b], (*positions)[a], (*positions)[back(a)], (*positions)[back(b)]}
			normal := rim[1].Sub(rim[0]).Cross(rim[3].Sub(rim[0])).Norm()
			// The rim's texture goes on from the edge at the scale it has along it.
			along := (*uvs)[a].Sub((*uvs)[b])
			across := math3d.Vec2{X: -along.Y, Y: along.X}.Scale(thickness / max(rim[1].Sub(rim[0]).Len(), 1e-9))
			first := uint32(len(*positions))
			*positions = append(*positions, rim[:]...)
			*normals = append(*normals, normal, normal, normal, normal)
			*uvs = append(*uvs, (*uvs)[b], (*uvs)[a], (*uvs)[a].Add(across), (*uvs)[b].Add(across))
			*indices = append(*indices, first, first+1, first+2, first, first+2, first+3)
		}
	}
}
