package scenecore2

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/core"
)

func CloneMesh(m render3d.Mesh) render3d.Mesh {
	out := m
	if len(m.Positions) > 0 {
		out.Positions = append([]math3d.Vec3(nil), m.Positions...)
	}
	if len(m.Normals) > 0 {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if len(m.UVs) > 0 {
		out.UVs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if len(m.UV2s) > 0 {
		out.UV2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	if len(m.Tangents) > 0 {
		out.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
	}
	if len(m.Colors) > 0 {
		out.Colors = append([]core.Color(nil), m.Colors...)
	}
	if len(m.Indices) > 0 {
		out.Indices = append([]uint32(nil), m.Indices...)
	}
	if len(m.Faces) > 0 {
		out.Faces = append([]uint32(nil), m.Faces...)
	}
	return out
}

// flipMeshWinding reverses the winding of every triangle of m, which the caller owns, and returns vc, the part's vertex colours, reordered to match: a copy when m is unindexed and its vertices move, vc itself otherwise.
func FlipMeshWinding(m *render3d.Mesh, vc []math3d.Vec4) []math3d.Vec4 {
	if len(m.Indices) >= 3 {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			m.Indices[i+1], m.Indices[i+2] = m.Indices[i+2], m.Indices[i+1]
		}
		return vc
	}
	n := len(m.Positions)
	if len(vc) == n {
		vc = append([]math3d.Vec4(nil), vc...)
	}
	swap := func(i int) {
		m.Positions[i+1], m.Positions[i+2] = m.Positions[i+2], m.Positions[i+1]
		if len(m.Normals) == n {
			m.Normals[i+1], m.Normals[i+2] = m.Normals[i+2], m.Normals[i+1]
		}
		if len(m.UVs) == n {
			m.UVs[i+1], m.UVs[i+2] = m.UVs[i+2], m.UVs[i+1]
		}
		if len(m.UV2s) == n {
			m.UV2s[i+1], m.UV2s[i+2] = m.UV2s[i+2], m.UV2s[i+1]
		}
		if len(m.Tangents) == n {
			m.Tangents[i+1], m.Tangents[i+2] = m.Tangents[i+2], m.Tangents[i+1]
		}
		if len(m.Colors) == n {
			m.Colors[i+1], m.Colors[i+2] = m.Colors[i+2], m.Colors[i+1]
		}
		if len(vc) == n {
			vc[i+1], vc[i+2] = vc[i+2], vc[i+1]
		}
	}
	for i := 0; i+2 < n; i += 3 {
		swap(i)
	}
	return vc
}
