package animclipedit

import (
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// restSkin calls fn with the rest model-space position of every skinned vertex of doc, the rig joint weighted most to it and that weight.
func RestSkin(doc *gltf.Document, rp *RigPose, fn func(p math3d.Vec3, joint int, weight float32)) {
	for si := range doc.Skins {
		skin := &doc.Skins[si]
		mats := make([]math3d.Mat4, len(skin.Joints))
		rigJ := make([]int, len(skin.Joints))
		ok := len(skin.InverseBindMatrices) == len(skin.Joints)
		for k, n := range skin.Joints {
			if !ok || n < 0 || n >= len(doc.Nodes) {
				ok = false
				break
			}
			j, has := rp.Rig.BoneIndex(doc.Nodes[n].Name)
			if !has {
				ok = false
				break
			}
			mats[k] = rp.RestG[j].ToMat4().Mul(skin.InverseBindMatrices[k])
			rigJ[k] = j
		}
		if !ok {
			continue
		}
		seen := map[int]bool{}
		for ni := range doc.Nodes {
			node := &doc.Nodes[ni]
			if node.Skin != si || node.Mesh < 0 || node.Mesh >= len(doc.Meshes) || seen[node.Mesh] {
				continue
			}
			seen[node.Mesh] = true
			for pi := range doc.Meshes[node.Mesh].Primitives {
				prim := &doc.Meshes[node.Mesh].Primitives[pi]
				if len(prim.Joints0) != len(prim.Positions) || len(prim.Weights0) != len(prim.Positions) {
					continue
				}
				for v, pos := range prim.Positions {
					js, ws := prim.Joints0[v], prim.Weights0[v]
					w := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
					var at math3d.Vec3
					best := -1
					for c := range 4 {
						if w[c] > 0 && int(js[c]) < len(mats) {
							at = at.Add(mats[js[c]].TransformPoint(pos).Scale(w[c]))
							if best < 0 || w[c] > w[best] {
								best = c
							}
						}
					}
					if best >= 0 {
						fn(at, rigJ[js[best]], w[best])
					}
				}
			}
		}
	}
}

// children returns j's child joints in joint order.
func (p *RigPose) Children(j int) []int {
	var out []int
	for c, q := range p.Parents {
		if q == j {
			out = append(out, c)
		}
	}
	return out
}
