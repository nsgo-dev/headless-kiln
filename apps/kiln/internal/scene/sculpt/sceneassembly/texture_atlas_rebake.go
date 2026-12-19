package sceneassembly

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rebakeSource copies b's visible parts, with their materials and UVs, into a rigid scene at their rest world positions, which the later joins, unwraps and node detaches do not touch.
func RebakeSource(b *scenemodel.Built) *scenemodel.Built {
	root := scene3d.NewNode("atlas_source")
	out := &scenemodel.Built{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		nd := &scenemodel.Drawable{Node: root, Object: d.Object}
		for pi := range d.Parts {
			p := d.Parts[pi]
			p.Mesh = scenecore2.CloneMesh(p.Mesh)
			pl := NewBakePlacement(d, &p, jms)
			if pl.PerVtx != nil {
				p.Mesh = RestPoseMesh(p.Mesh, pl.PerVtx)
			} else {
				p = scenelod.TransformPart(p, pl.World)
			}
			p.Skin, p.LODs, p.Lightmap = nil, nil, nil
			nd.Parts = append(nd.Parts, p)
		}
		out.Drawables = append(out.Drawables, nd)
	}
	return out
}
