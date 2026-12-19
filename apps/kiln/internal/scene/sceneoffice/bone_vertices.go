package sceneoffice

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BoneVertices is a joint and the rest world positions of the vertices it dominates: those whose largest skin weight is its.
type BoneVertices struct {
	Joint  *scene3d.Node
	Points []math3d.Vec3
}

// BoneVertexGroups returns, for every joint of the skins of b's visible drawables that dominates a vertex, the vertices it dominates at rest, in the order of the skins and their joints. A vertex whose largest weights tie goes to the first of them in its influence list.
func BoneVertexGroups(b *scenemodel.Built) []BoneVertices {
	var out []BoneVertices
	if b == nil {
		return nil
	}
	index := map[*scene3d.Node]int{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Skin == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if _, ok := jms[d.Skin]; !ok {
			jms[d.Skin] = scenecore2.SkinRestJointMatrices(d.Skin)
			for _, j := range d.Skin.Joints {
				if _, seen := index[j]; j != nil && !seen {
					index[j] = len(out)
					out = append(out, BoneVertices{Joint: j})
				}
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) {
				continue
			}
			rest := scenecore5.RestVertexMatrices(d, p, jms)
			for v, pos := range p.Mesh.Positions {
				w := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
				ws := [4]float32{w.X, w.Y, w.Z, w.W}
				best := 0
				for k := 1; k < 4; k++ {
					if ws[k] > ws[best] {
						best = k
					}
				}
				ji := int(p.Skin.Joints[v][best])
				if ws[best] <= 0 || ji >= len(d.Skin.Joints) || d.Skin.Joints[ji] == nil {
					continue
				}
				g := &out[index[d.Skin.Joints[ji]]]
				g.Points = append(g.Points, rest(v).TransformPoint(pos))
			}
		}
	}
	kept := out[:0]
	for _, g := range out {
		if len(g.Points) > 0 {
			kept = append(kept, g)
		}
	}
	return kept
}
