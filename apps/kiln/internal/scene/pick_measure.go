package scene

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/physics3d"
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

// MeasureResult reports the exact closest distance between two scene objects (and their subtrees).
type MeasureResult struct {
	A           string  `json:"a"`
	B           string  `json:"b"`
	Distance    float64 `json:"distance"`
	Touching    bool    `json:"touching"`
	PointA      Vec     `json:"pointA"`
	PointB      Vec     `json:"pointB"`
	Delta       Vec     `json:"delta"`
	CenterDelta Vec     `json:"centerDelta"`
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

// MeasureObjects measures the shortest world-space surface distance between object idA and object idB (including their descendant drawables, falling back to world position for empty pivots).
func MeasureObjects(s *Scene, idA, idB string) (*MeasureResult, error) {
	if s == nil || s.Built == nil {
		return nil, fmt.Errorf("scene is not built")
	}
	nodeA := s.Built.Objects[idA]
	if nodeA == nil {
		return nil, fmt.Errorf("unknown object id %q", idA)
	}
	nodeB := s.Built.Objects[idB]
	if nodeB == nil {
		return nil, fmt.Errorf("unknown object id %q", idB)
	}

	type partShape struct {
		box     math3d.AABB
		hull    physics3d.Shape
		hasHull bool
	}
	collect := func(root *scene3d.Node) ([]partShape, math3d.Vec3) {
		var parts []partShape
		var union math3d.AABB
		have := false
		for _, d := range s.Built.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) || !isDescendantOrSelf(d.Node, root) {
				continue
			}
			b := drawableBounds(d)
			if b.Empty() {
				continue
			}
			h, ok := drawableHull(d)
			parts = append(parts, partShape{box: b, hull: h, hasHull: ok})
			if !have {
				union, have = b, true
			} else {
				union = union.Union(b)
			}
		}
		if !have {
			p := root.WorldTransform().Pos
			return nil, p
		}
		return parts, union.Center()
	}

	partsA, centerA := collect(nodeA)
	partsB, centerB := collect(nodeB)

	pointShape := func(p math3d.Vec3) physics3d.Shape {
		return physics3d.SphereShape(physics3d.Sphere{Center: physics3d.Vec3{X: p.X, Y: p.Y, Z: p.Z}, Radius: 0})
	}
	boxShape := func(b math3d.AABB) physics3d.Shape {
		c := b.Center()
		he := b.Size().Scale(0.5)
		return physics3d.BoxShape(physics3d.Box{
			Center:      physics3d.Vec3{X: c.X, Y: c.Y, Z: c.Z},
			HalfExtents: physics3d.Vec3{X: he.X, Y: he.Y, Z: he.Z},
		})
	}

	shapesA := make([]physics3d.Shape, 0, max(1, len(partsA)))
	if len(partsA) == 0 {
		shapesA = append(shapesA, pointShape(centerA))
	} else {
		for _, p := range partsA {
			if p.hasHull {
				shapesA = append(shapesA, p.hull)
			} else {
				shapesA = append(shapesA, boxShape(p.box))
			}
		}
	}
	shapesB := make([]physics3d.Shape, 0, max(1, len(partsB)))
	if len(partsB) == 0 {
		shapesB = append(shapesB, pointShape(centerB))
	} else {
		for _, p := range partsB {
			if p.hasHull {
				shapesB = append(shapesB, p.hull)
			} else {
				shapesB = append(shapesB, boxShape(p.box))
			}
		}
	}

	bestDist := float32(math.Inf(1))
	var bestA, bestB math3d.Vec3
	for _, sa := range shapesA {
		for _, sb := range shapesB {
			pa, pb, d, _ := physics3d.ClosestPoints(sa, sb)
			if d < bestDist {
				bestDist = d
				bestA = math3d.Vec3{X: pa.X, Y: pa.Y, Z: pa.Z}
				bestB = math3d.Vec3{X: pb.X, Y: pb.Y, Z: pb.Z}
			}
		}
	}
	if math.IsInf(float64(bestDist), 0) {
		bestA, bestB = centerA, centerB
		bestDist = bestB.Sub(bestA).Len()
	}
	return &MeasureResult{
		A:           idA,
		B:           idB,
		Distance:    r4(bestDist),
		Touching:    bestDist <= 2*IslandGap,
		PointA:      vec(bestA),
		PointB:      vec(bestB),
		Delta:       vec(bestB.Sub(bestA)),
		CenterDelta: vec(centerB.Sub(centerA)),
	}, nil
}

// drawableSkinJoints returns the joint count for d if it is skinned.
func drawableSkinJoints(d *scenemodel.Drawable) int {
	if d == nil || d.Skin == nil {
		return 0
	}
	return len(d.Skin.Joints)
}
