package sceneimport

import (
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// armatureSkins keeps the joints of each armature of the scene that no skin uses, as Blender's glTF exporter writes them whether a mesh deforms them or not, and returns the skins ExportGLB writes for them (scenemodel.ExportOptions.Skins): named after the armature, the joints in bone order, each inverse bind matrix taking the scene to the bone's rest frame as a deforming armature's skin does.
func (bi *blendImport) armatureSkins(keep map[*scene3d.Node]bool, used map[*scene3d.Node]bool) []*scenemodel.Skin {
	var out []*scenemodel.Skin
	for _, o := range bi.sc.Objects {
		joints := bi.joints[o]
		if o.Armature == nil || bi.nodes[o] == nil || len(joints) == 0 || joints[0].node == nil || used[joints[0].node] {
			continue
		}
		var ibm []polymesh.Mat4
		for _, b := range o.Armature.Bones {
			inv, ok := o.World.Mul(b.Rest).Mul(boneAxes).Inverse()
			if !ok {
				inv = polymesh.Identity()
			}
			ibm = append(ibm, inv)
		}
		ibm = append(ibm, bi.bboneIBMs(o)...)
		if len(ibm) != len(joints) || slices.ContainsFunc(joints, func(j *ixNode) bool { return j.node == nil }) {
			continue
		}
		sk := &scenemodel.Skin{Name: o.Name}
		for i, j := range joints {
			keep[j.node] = true
			sk.Joints = append(sk.Joints, j.node)
			sk.InverseBind = append(sk.InverseBind, bi.bd.glMatrix(ibm[i]))
		}
		out = append(out, sk)
	}
	return out
}
