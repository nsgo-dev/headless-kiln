package gnmesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// tri is a triangle of a face's tessellation: three of the face's corners, in its winding, and the face.
type tri struct {
	c [3]int32
	f int32
}

// tessellate splits m's faces into triangles as Blender 5.2 does for sampling and scattering: a triangle as it is, a quad along its first and third corners unless the two triangles that makes face opposite ways, when it goes along its second and fourth as corners (0, 1, 3) and (1, 2, 3), and a larger face by clipping ears (clipEars). The quads were observed through the points Distribute Points on Faces scatters on non-planar and concave quads.
func tessellate(m *gn.Mesh, ps [][3]float64) []tri {
	var out []tri
	for f := range m.Faces() {
		s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
		switch e - s {
		case 0, 1, 2:
		case 3:
			out = append(out, tri{[3]int32{s, s + 1, s + 2}, int32(f)})
		case 4:
			var p [4][3]float64
			for k := range p {
				p[k] = ps[m.CornerVerts[s+int32(k)]]
			}
			d := sub3(p[2], p[0])
			if dot(crossv(sub3(p[1], p[0]), d), crossv(d, sub3(p[3], p[0]))) < 0 {
				out = append(out, tri{[3]int32{s, s + 1, s + 3}, int32(f)}, tri{[3]int32{s + 1, s + 2, s + 3}, int32(f)})
				continue
			}
			out = append(out, tri{[3]int32{s, s + 1, s + 2}, int32(f)}, tri{[3]int32{s, s + 2, s + 3}, int32(f)})
		default:
			for _, t := range clipEars(m, ps, f) {
				out = append(out, tri{t, int32(f)})
			}
		}
	}
	return out
}

// clipEars triangulates face f of m, given its vertex positions ps, by blend.EarClip in the plane across the face's Newell normal, which gives Blender 5.2's triangles, in its corner order, for every polygon probed.
func clipEars(m *gn.Mesh, ps [][3]float64, f int) [][3]int32 {
	s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
	n := unit(newell(m, ps, f))
	// An axis pair across the normal, turning counter-clockwise seen from its tip.
	ref := [3]float64{1, 0, 0}
	if math.Abs(n[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	u := unit(crossv(ref, n))
	v := crossv(n, u)
	q := make([][2]float64, 0, e-s)
	for c := s; c < e; c++ {
		p := ps[m.CornerVerts[c]]
		q = append(q, [2]float64{dot(p, u), dot(p, v)})
	}
	out := make([][3]int32, 0, e-s-2)
	for _, t := range blend.EarClip(q) {
		out = append(out, [3]int32{s + int32(t[0]), s + int32(t[1]), s + int32(t[2])})
	}
	return out
}

func crossv(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
