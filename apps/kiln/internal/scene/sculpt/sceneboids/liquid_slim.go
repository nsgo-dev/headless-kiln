package sceneboids

import (
	"math/bits"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// The surface is meshed with triangles of one size, most of them in flat water and along the walls. Merging them may move it by slimError of a cell, and the colour of the water along a wall by slimDepth of the depth texture, and leaves at least slimLeast of them.
const (
	slimError = 0.04
	slimDepth = 0.02
	slimLeast = 0.15
)

// slim merges the triangles of m that its shape and the depth along the walls do not need. The vertices from walls on lie on the walls of the domain.
func (s *liquidSim) slim(m render3d.Mesh, walls int) (render3d.Mesh, error) {
	if len(m.Indices) == 0 {
		return m, nil
	}
	// A wall is flat, so its depth stands out from it as a relief meanwhile, whose bends then keep their vertices.
	relief := map[math3d.Vec3]math3d.Vec3{}
	for i := walls; i < len(m.Positions); i++ {
		p := m.Positions[i]
		relief[p] = relief[p].Add(m.Normals[i].Scale(m.UVs[i].X * float32(slimError/slimDepth*s.h)))
	}
	for i, p := range m.Positions {
		m.Positions[i] = p.Add(relief[p])
	}
	// How a texture slides across the surface counts as error, but depth is no place in a picture: as the second set it is only carried along.
	m.UVs, m.UV2s = nil, m.UVs
	out, err := render3d.SimplifyMesh(m, render3d.SimplifyOptions{Ratio: slimLeast, MaxError: float32(slimError * s.h)})
	out.UVs, out.UV2s = out.UV2s, nil
	n := [3]int{s.nx, s.ny, s.nz}
	for i := range out.Positions {
		p := &out.Positions[i]
		for c, x := range [3]*float32{&p.X, &p.Y, &p.Z} {
			*x = min(max(*x, float32(s.lo[c])), float32(s.lo[c]+float64(n[c])*s.h))
		}
	}
	return out, err
}

// squareWalls gives the faces of m that lie on the walls of the domain their own vertices with the wall's normal, so that the block of water has sharp edges and its sides are as flat as glass. Those vertices are the last of m, from the one it returns.
func (s *liquidSim) squareWalls(m *render3d.Mesh) int {
	n := [3]int{s.nx, s.ny, s.nz}
	near := float32(0.01 * s.h)
	// Each vertex has a bit for every wall it is on.
	walls := make([]uint8, len(m.Positions))
	for i, p := range m.Positions {
		for c, x := range [3]float32{p.X, p.Y, p.Z} {
			if x < float32(s.lo[c])+near {
				walls[i] |= 1 << (2 * c)
			}
			if x > float32(s.lo[c]+float64(n[c])*s.h)-near {
				walls[i] |= 2 << (2 * c)
			}
		}
	}
	// What is left of a vertex's normal is that of its other faces.
	rest := make([]math3d.Vec3, len(m.Positions))
	own := map[[2]uint32]uint32{}
	flat := [6]math3d.Vec3{{X: -1}, {X: 1}, {Y: -1}, {Y: 1}, {Z: -1}, {Z: 1}}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		v := [3]uint32{m.Indices[t], m.Indices[t+1], m.Indices[t+2]}
		on := walls[v[0]] & walls[v[1]] & walls[v[2]]
		if on == 0 {
			a := m.Positions[v[0]]
			face := m.Positions[v[1]].Sub(a).Cross(m.Positions[v[2]].Sub(a))
			for _, i := range v {
				if walls[i] != 0 {
					rest[i] = rest[i].Add(face)
				}
			}
			continue
		}
		wall := uint32(bits.TrailingZeros8(on))
		for c, i := range v {
			to, ok := own[[2]uint32{i, wall}]
			if !ok {
				to = uint32(len(m.Positions))
				own[[2]uint32{i, wall}] = to
				m.Positions = append(m.Positions, m.Positions[i])
				m.Normals = append(m.Normals, flat[wall])
			}
			m.Indices[t+c] = to
		}
	}
	// Leave out the vertices no face uses any more.
	at := make([]uint32, len(m.Positions))
	for _, i := range m.Indices {
		at[i] = 1
	}
	kept, first := uint32(0), 0
	for i, used := range at {
		if i == len(rest) {
			first = int(kept)
		}
		if used == 0 {
			continue
		}
		m.Positions[kept], m.Normals[kept] = m.Positions[i], m.Normals[i]
		if i < len(rest) && walls[i] != 0 && rest[i] != (math3d.Vec3{}) {
			m.Normals[kept] = rest[i].Norm()
		}
		at[i] = kept
		kept++
	}
	if len(own) == 0 {
		first = int(kept)
	}
	m.Positions, m.Normals = m.Positions[:kept], m.Normals[:kept]
	for i, v := range m.Indices {
		m.Indices[i] = at[v]
	}
	return first
}
