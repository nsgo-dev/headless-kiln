package scenecore2

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// skinSingularDet is the smallest |determinant| a vertex's rest blend matrix may have before ApplyMeshModifiers refuses to map the vertex between its bind space and world space.
const SkinSingularDet = 1e-12

// partSkinned reports whether part p of d deforms with d's skin, the case in which scenemodel skins it and the exporters write JOINTS_0/WEIGHTS_0.
func PartSkinned(d *scenemodel.Drawable, p *scenemodel.Part) bool {
	return d != nil && d.Skin != nil && p != nil && p.Skin != nil
}

// skinLengthsMatch reports whether every vertex of p has one joint and one weight entry.
func SkinLengthsMatch(p *scenemodel.Part) bool {
	n := len(p.Mesh.Positions)
	return p.Skin == nil || (len(p.Skin.Joints) == n && len(p.Skin.Weights) == n)
}

// skinRestJointMatrices returns J_j * IBM_j for every joint of sk from the joints' current world matrices: the matrices that, blended by a vertex's weights, take it from the skin's bind space to its rest world position, as glTF skinning does (the mesh node's own transform is ignored).
func SkinRestJointMatrices(sk *scenemodel.Skin) []math3d.Mat4 {
	out := make([]math3d.Mat4, len(sk.Joints))
	for i, j := range sk.Joints {
		m := math3d.Mat4Identity()
		if j != nil {
			m = j.WorldMatrix()
		}
		if i < len(sk.InverseBind) {
			m = m.Mul(sk.InverseBind[i])
		}
		out[i] = m
	}
	return out
}

// blendRestMatrix returns sum_k w_k * jm[joints_k] for one vertex, with the weights normalised as render3d.SkinVertex normalises them and a joint index past jm counting as the identity, as SkinVertex does.
func BlendRestMatrix(joints [4]uint16, weights math3d.Vec4, jm []math3d.Mat4) math3d.Mat4 {
	w := render3d.NormalizeSkinWeights(weights)
	ws := [4]float32{w.X, w.Y, w.Z, w.W}
	var out math3d.Mat4
	for k := range 4 {
		if ws[k] == 0 {
			continue
		}
		m := math3d.Mat4Identity()
		if idx := int(joints[k]); idx < len(jm) {
			m = jm[idx]
		}
		for e := range 16 {
			out[e] += m[e] * ws[k]
		}
	}
	return out
}

// triangleCount returns the number of triangles of m, indexed or not.
func TriangleCount(m render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

// flipTriangles reverses the winding of the triangles of m, which the caller owns, that flip marks, by swapping their last two indices. An unindexed mesh first gets the identity index buffer, so no vertex moves and per-vertex data held outside m, such as a skin, stays aligned.
func FlipTriangles(m *render3d.Mesh, flip []bool) {
	if len(m.Indices) < 3 {
		m.Indices = make([]uint32, len(m.Positions)/3*3)
		for i := range m.Indices {
			m.Indices[i] = uint32(i)
		}
	}
	for t, f := range flip {
		if f {
			m.Indices[t*3+1], m.Indices[t*3+2] = m.Indices[t*3+2], m.Indices[t*3+1]
		}
	}
}
