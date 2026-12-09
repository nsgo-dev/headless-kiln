package scene

import (
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// PickResult is the raycast result for one screen pixel (X, Y) in a W x H viewport.
type PickResult struct {
	X        int     `json:"x"`
	Y        int     `json:"y"`
	Hit      bool    `json:"hit"`
	Object   string  `json:"object,omitempty"`
	Pos      *Vec    `json:"pos,omitempty"`
	Normal   *Vec    `json:"normal,omitempty"`
	Distance float64 `json:"distance,omitempty"`
}

// MeasureResult reports the exact closest distance between the meshes of two scene objects (and their subtrees): 0 when they intersect, with Penetration how deep the deepest vertex of either lies inside the other.
type MeasureResult struct {
	A            string  `json:"a"`
	B            string  `json:"b"`
	Distance     float64 `json:"distance"`
	Touching     bool    `json:"touching"`
	Intersecting bool    `json:"intersecting"`
	Penetration  float64 `json:"penetration,omitempty"`
	PointA       Vec     `json:"pointA"`
	PointB       Vec     `json:"pointB"`
	Delta        Vec     `json:"delta"`
	CenterDelta  Vec     `json:"centerDelta"`
}

// PickPixels attaches triangle mesh colliders to s.Built and casts one screen ray per (x, y) pixel through cam in a w x h viewport.
func PickPixels(s *Scene, cam *scene3d.Camera, w, h int, pts [][2]int) []PickResult {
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
	out := make([]PickResult, 0, len(pts))
	for _, pt := range pts {
		hit, ok := scene3d.Pick(s.World, cam, float32(pt[0])+0.5, float32(pt[1])+0.5, fw, fh, ^uint32(0))
		pr := PickResult{X: pt[0], Y: pt[1], Hit: ok}
		if ok {
			p := vec(hit.Point)
			n := vec(hit.Normal)
			pr.Object = resolveObj(hit.Node)
			pr.Pos = &p
			pr.Normal = &n
			pr.Distance = r4(hit.Point.Sub(cam.Pos).Len())
		}
		out = append(out, pr)
	}
	return out
}

// drawableSkinJoints returns the joint count for d if it is skinned.
func drawableSkinJoints(d *scenemodel.Drawable) int {
	if d == nil || d.Skin == nil {
		return 0
	}
	return len(d.Skin.Joints)
}
