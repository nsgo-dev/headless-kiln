package scenecore8

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TargetBounds computes the world-space AABB of objectID (including all descendant drawables, point clouds and lines), or of all visible drawables, point clouds and lines in b when objectID is empty.
// Returns (bounds, found, err) where err is non-nil only when objectID does not exist in b.
func TargetBounds(b *scenemodel.Built, objectID string) (math3d.AABB, bool, error) {
	return TargetPosedBounds(b, objectID, nil)
}

// TargetPosedBounds is TargetBounds for the pose posed was measured in, which must be b's present one.
func TargetPosedBounds(b *scenemodel.Built, objectID string, posed scenecore6.PosedParts) (math3d.AABB, bool, error) {
	if b == nil {
		return math3d.AABB{}, false, nil
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return math3d.AABB{}, false, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	var box math3d.AABB
	have := false
	include := func(nb math3d.AABB) {
		if !have {
			box = nb
			have = true
		} else {
			box = box.Union(nb)
		}
	}

	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		if lb, ok := scenecore7.DrawablePosedBounds(d, posed); ok {
			include(lb)
		}
	}
	// Point clouds and lines, such as glTF POINTS and LINES primitives, are framed by their positions.
	includePoints := func(n *scene3d.Node, pos []math3d.Vec3) {
		if n == nil || len(pos) == 0 || !scenecore4.NodeChainVisible(n) || root != nil && !scenecore4.IsDescendantOrSelf(n, root) {
			return
		}
		world := n.WorldMatrix()
		for _, p := range pos {
			wp := world.TransformPoint(p)
			include(math3d.AABB{Min: wp, Max: wp})
		}
	}
	for _, pc := range b.PointClouds {
		if pc != nil {
			includePoints(pc.Node, pc.Cloud.Positions)
		}
	}
	for _, l := range b.Lines {
		if l != nil {
			includePoints(l.Node, l.Mesh.Positions)
		}
	}
	if !have && root != nil {
		// Empty pivot with no drawables: frame a 1 m cube around its world position.
		p := root.WorldTransform().Pos
		half := math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}
		return math3d.AABB{Min: p.Sub(half), Max: p.Add(half)}, true, nil
	}
	return box, have, nil
}

// FrameCameraOn repositions (and resizes orthoHeight if orthographic) a copy of cam to tightly frame bounds while keeping cam's viewing direction and projection kind.
func FrameCameraOn(cam *scene3d.Camera, bounds math3d.AABB, aspect float32) *scene3d.Camera {
	if cam == nil {
		c, _ := scenecore7.ViewCamera(bounds, scenecore4.ViewIso, aspect)
		return c
	}
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	cp := *cam
	cp.Projection.Aspect = aspect
	center := bounds.Center()
	size := bounds.Size()
	radius := scenecore5.FrameRadius(size)
	fwd := cp.Forward()
	if cp.Projection.Kind == scene3d.ProjectionOrthographic {
		dist := radius*2.5 + 1.0
		cp.Pos = center.Sub(fwd.Scale(dist))
		cp.Projection.OrthoHeight = scenecore5.FramedOrthoHeight(bounds, cp.Right(), cp.Up(), aspect, 1.15)
		cp.Projection.Near = 0.05
		cp.Projection.Far = max(cp.Projection.Far, radius*6+20)
		return &cp
	}
	fovY := cp.Projection.FOVY
	if fovY <= 0 {
		fovY = math3d.DegToRad(40)
	}
	halfV := float64(fovY) * 0.5
	halfH := math.Atan(math.Tan(halfV) * float64(aspect))
	halfMin := math.Min(halfV, halfH)
	dist := float32((float64(radius) / math.Sin(halfMin)) * 1.15)
	cp.Pos = center.Sub(fwd.Scale(dist))
	cp.Projection.Near = scenecore4.NearPlane(dist)
	cp.Projection.Far = max(cp.Projection.Far, dist+radius*4+20)
	return &cp
}
