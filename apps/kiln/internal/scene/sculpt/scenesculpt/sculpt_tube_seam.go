package scenesculpt

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Thinned is m, a Skin of p, decimated to at most tris triangles. Its two rims, and that of its first end, are seams to the decimation, which keeps a seam where it is: on a thin lock both sides of a rim are nearly one plane, and a corner cut out of it would cost the decimation nothing, though it notches the outline.
func (p *CompiledPrim) Thinned(m render3d.Mesh, tris int) (render3d.Mesh, error) {
	if len(m.Indices)/3 <= tris {
		return m, nil
	}
	const around = skinAround
	bent := p.Tube.curl > 0
	first := 1
	if bent {
		first = 0
	}
	end := len(m.Positions) - 1
	// side is which of its sides the triangle at i of m's indices lies on: 0 and 1 between the rims, 2 across the first end.
	side := func(i int) int {
		low, past := true, false
		for _, v := range m.Indices[i : i+3] {
			c := int(v)
			if c < first {
				return 2
			}
			if c == end {
				low = false
				continue
			}
			low = low && c-first < around
			// Only a triangle below the second rim has a corner past it.
			past = past || (c-first)%around > around/2
		}
		switch {
		case low:
			return 2
		case past:
			return 1
		}
		return 0
	}
	type key struct {
		v    uint32
		side int
	}
	split := render3d.Mesh{}
	of := map[key]uint32{}
	for i := 0; i < len(m.Indices); i += 3 {
		s := side(i)
		for _, v := range m.Indices[i : i+3] {
			n, ok := of[key{v, s}]
			if !ok {
				n = uint32(len(split.Positions))
				of[key{v, s}] = n
				split.Positions = append(split.Positions, m.Positions[v])
				split.Normals = append(split.Normals, [3]math3d.Vec3{{Z: 1}, {Z: -1}, {Y: 1}}[s])
			}
			split.Indices = append(split.Indices, n)
		}
	}
	out, err := render3d.SimplifyMesh(split, render3d.SimplifyOptions{TargetTriangles: tris})
	if err != nil {
		return render3d.Mesh{}, err
	}
	whole := render3d.Mesh{}
	at := map[math3d.Vec3]uint32{}
	for i := 0; i < len(out.Indices); i += 3 {
		var t [3]uint32
		for k := range t {
			q := out.Positions[out.Indices[i+k]]
			n, ok := at[q]
			if !ok {
				n = uint32(len(whole.Positions))
				at[q] = n
				whole.Positions = append(whole.Positions, q)
			}
			t[k] = n
		}
		if t[0] != t[1] && t[1] != t[2] && t[2] != t[0] {
			whole.Indices = append(whole.Indices, t[0], t[1], t[2])
		}
	}
	whole.Normals = cornerNormals(whole.Positions, whole.Indices)
	return whole, nil
}
