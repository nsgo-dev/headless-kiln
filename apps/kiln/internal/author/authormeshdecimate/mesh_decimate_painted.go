package authormeshdecimate

import (
	"context"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mdcmPainted reports whether b carries a picture its triangles must not lose, texture maps or vertex colours, or parts split from one surface by material, and opts asks for nothing only the collapses of this package do. Such a model goes through the simplifier kiln mesh uses (mdcmDecimatePainted), which keeps UV seams closed and in place.
func mdcmPainted(b *scenemodel.Built, opts MeshDecimateOptions) bool {
	if opts.Symmetry != "" || opts.VGroup != "" || opts.MaxError > 0 || opts.AllowSeams || opts.LockPartBorders {
		return false
	}
	painted := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !mdcmNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			if len(p.LODs) > 0 || len(p.Mesh.Indices) == 0 {
				return false
			}
			painted = painted || len(p.VertexColors) == n || len(p.Mesh.LinearColors) == n || len(p.Mesh.UVs) == n && len(sceneuvsets.Textures(&p.Material)) > 0
		}
		painted = painted || len(scenemesh.MeetingGroups(d)) > 0
	}
	return painted
}

// mdcmDecimatePainted decimates b to the triangles opts asks for as kiln mesh -target-tris does: parts that meet as the one surface they are, UV seams closed, and the triangles shared among the parts by the error each suffers.
func mdcmDecimatePainted(b *scenemodel.Built, opts MeshDecimateOptions) (MeshDecimateReport, error) {
	var rep MeshDecimateReport
	places := func() int {
		seen := map[mdcmPosKey]bool{}
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !mdcmNodeVisible(d.Node) {
				continue
			}
			wm := d.Node.WorldMatrix()
			for pi := range d.Parts {
				for _, p := range d.Parts[pi].Mesh.Positions {
					w := wm.TransformPoint(p)
					seen[mdcmQuantizePos(float64(w.X), float64(w.Y), float64(w.Z))] = true
				}
			}
		}
		return len(seen)
	}
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil && mdcmNodeVisible(d.Node) {
			for pi := range d.Parts {
				if len(d.Parts[pi].Mesh.Positions) > 0 {
					rep.PrimitivesProcessed++
				}
			}
		}
	}
	before := places()
	mo := scenemesh.MeshProcessOptions{
		WholeModel:  true,
		JoinMeeting: true,
		LockBorder:  opts.PreserveBorders,
		Share:       scenemeshops.ShareByError(nil),
	}
	if opts.TargetTris > 0 {
		mo.TargetTriangles = opts.TargetTris
	} else {
		mo.DecimateRatio = float32(opts.Ratio)
	}
	mr, err := scenemeshops.ApplyMeshModifiersProtected(context.Background(), b, mo, nil)
	if err != nil {
		return rep, err
	}
	rep.VerticesBefore, rep.VerticesAfter = mr.BeforeVertices, mr.AfterVertices
	rep.TrianglesBefore, rep.TrianglesAfter = mr.BeforeTriangles, mr.AfterTriangles
	rep.EdgesCollapsed = max(before-places(), 0)
	rep.ReductionRatio = 1
	if rep.TrianglesBefore > 0 {
		rep.ReductionRatio = float64(rep.TrianglesAfter) / float64(rep.TrianglesBefore)
	}
	if box, ok := scenemesh.RestWorldBounds(b); ok {
		at := func(v math3d.Vec3) [3]float64 {
			return mdcmCleanVec3_64([3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
		}
		rep.BoundsMin, rep.BoundsMax = at(box.Min), at(box.Max)
	}
	return rep, nil
}
