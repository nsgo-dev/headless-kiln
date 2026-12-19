package scenetemple

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// PickPixels attaches triangle mesh colliders to s.Built and casts one screen ray per (x, y) pixel through cam in a w x h viewport.
func PickPixels(s *sceneclothedit1.Scene, cam *scene3d.Camera, w, h int, pts [][2]int) []scenecore5.PickResult {
	if s == nil || s.Built == nil || s.World == nil || cam == nil || len(pts) == 0 {
		return nil
	}
	s.Built.AttachMeshColliders()
	nodeToObj := make(map[*scene3d.Node]string, len(s.Built.Drawables)+len(s.Built.Objects))
	for id, n := range s.Built.Objects {
		if n != nil {
			nodeToObj[n] = id
		}
	}
	for _, d := range s.Built.Drawables {
		if d != nil && d.Node != nil {
			nodeToObj[d.Node] = d.Object
		}
	}
	resolveObj := func(n *scene3d.Node) string {
		for cur := n; cur != nil; cur = cur.Parent() {
			if id, ok := nodeToObj[cur]; ok && id != "" {
				return id
			}
		}
		return ""
	}

	fw, fh := float32(w), float32(h)
	out := make([]scenecore5.PickResult, 0, len(pts))
	for _, pt := range pts {
		hit, ok := scene3d.Pick(s.World, cam, float32(pt[0])+0.5, float32(pt[1])+0.5, fw, fh, ^uint32(0))
		pr := scenecore5.PickResult{X: pt[0], Y: pt[1], Hit: ok}
		if ok {
			p := scenescatter.InternalVec(hit.Point)
			n := scenescatter.InternalVec(hit.Normal)
			pr.Object = resolveObj(hit.Node)
			pr.Pos = &p
			pr.Normal = &n
			pr.Distance = scenecore2.R4(hit.Point.Sub(cam.Pos).Len())
		}
		out = append(out, pr)
	}
	return out
}
