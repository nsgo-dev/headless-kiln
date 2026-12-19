package authorseamrepair

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MirrorMesh mirrors (and optionally bisects and seam-welds) a single render3d.Mesh.
func MirrorMesh(m render3d.Mesh, opts authormeshchair.MirrorOptions) (render3d.Mesh, authormeshchair.MirrorReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, authormeshchair.MirrorReport{}, err
	}
	sm := NewSeamMesh(m, nil, nil)
	rep := mirrorSeamMesh(&sm, opts, nil)
	rep.Parts = 1
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// MirrorBuilt mirrors (and optionally bisects and seam-welds) every visible drawable part of b in place.
func MirrorBuilt(b *scenemodel.Built, opts authormeshchair.MirrorOptions) (authormeshchair.MirrorReport, error) {
	if b == nil {
		return authormeshchair.MirrorReport{}, errors.New("mirror: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return authormeshchair.MirrorReport{}, err
	}
	total := authormeshchair.MirrorReport{
		Axis:        opts.Axis,
		Side:        opts.Side,
		PlaneOffset: opts.PlaneOffset,
		Bisect:      opts.Bisect,
		WeldEpsilon: opts.WeldEpsilon,
		FlipU:       opts.FlipU,
		UVOffsetU:   opts.UVOffsetU,
	}
	bones := authormeshchair.NewMirrorBoneMaps(opts.Bones, &total.MirrorBonesReport)
	axisIdx := authormeshchair.MirrorAxisIndex(opts.Axis)
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			jointMap := bones.Part(d, p, axisIdx)
			sm := NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			rep := mirrorSeamMesh(&sm, opts, jointMap)
			p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
			// Each detail level is mirrored like the base part, so coarser levels do not keep the unmirrored half.
			for li := range p.LODs {
				lod := &p.LODs[li]
				lsm := NewSeamMesh(lod.Mesh, lod.VertexColors, lod.Skin)
				mirrorSeamMesh(&lsm, opts, jointMap)
				m, colors, skin := lsm.ToMesh()
				authormeshchair.SetLODLevel(lod, m, colors, skin)
			}

			total.Parts++
			total.Before.Vertices += rep.Before.Vertices
			total.Before.Triangles += rep.Before.Triangles
			total.Before.BoundaryEdges += rep.Before.BoundaryEdges
			total.Before.NonManifoldEdges += rep.Before.NonManifoldEdges
			total.After.Vertices += rep.After.Vertices
			total.After.Triangles += rep.After.Triangles
			total.After.BoundaryEdges += rep.After.BoundaryEdges
			total.After.NonManifoldEdges += rep.After.NonManifoldEdges
			total.ClippedTriangles += rep.ClippedTriangles
			total.DiscardedTriangles += rep.DiscardedTriangles
			total.MirroredTriangles += rep.MirroredTriangles
			total.WeldedVertices += rep.WeldedVertices
			total.RemappedVertices += rep.RemappedVertices
		}
	}
	return total, nil
}

// mirrorSeamMesh mirrors sm in place; jointMap, when set, maps each joint to its opposite-side joint for the influences of mirrored copies off the centreline, whose copies keep the original's so the seam does not tear.
func mirrorSeamMesh(sm *authormeshchair.SeamMesh, opts authormeshchair.MirrorOptions, jointMap []uint16) authormeshchair.MirrorReport {
	rep := authormeshchair.MirrorReport{
		Axis:        opts.Axis,
		Side:        opts.Side,
		PlaneOffset: opts.PlaneOffset,
		Bisect:      opts.Bisect,
		WeldEpsilon: opts.WeldEpsilon,
		FlipU:       opts.FlipU,
		UVOffsetU:   opts.UVOffsetU,
		Before:      measureSeamMetrics(sm),
	}

	axisIdx := authormeshchair.MirrorAxisIndex(opts.Axis)
	sideSign := 1.0
	if opts.Side == authormeshchair.MirrorSideNegative {
		sideSign = -1.0
	}

	if opts.Bisect {
		rep.ClippedTriangles, rep.DiscardedTriangles = authormeshchair.BisectSeamMesh(sm, axisIdx, opts.PlaneOffset, sideSign)
	}

	origVCount := len(sm.Positions)
	origTCount := len(sm.Tris)
	if origVCount == 0 || origTCount == 0 {
		rep.After = measureSeamMetrics(sm)
		return rep
	}

	weldEnabled := opts.WeldEpsilon >= 0
	weldEps := opts.WeldEpsilon
	uvEpsSq := authormeshchair.SeamUVMatchEpsilon * authormeshchair.SeamUVMatchEpsilon

	mirrorMap := make([]uint32, origVCount)
	hasUV := len(sm.Uvs) == origVCount
	hasNormal := len(sm.Normals) == origVCount

	for i := range origVCount {
		p := sm.Positions[i]
		coord := authormeshchair.Vec3Axis64(p, axisIdx)
		distToPlane := math.Abs(coord - opts.PlaneOffset)

		var muv math3d.Vec2
		if hasUV {
			u := float64(sm.Uvs[i].X)
			if opts.FlipU {
				u = 1.0 - u
			}
			u += opts.UVOffsetU
			muv = math3d.Vec2{X: float32(u), Y: sm.Uvs[i].Y}
		}

		onCenterline := weldEnabled && distToPlane <= weldEps
		if onCenterline {
			sm.Positions[i] = authormeshchair.SetVec3Axis(p, axisIdx, float32(opts.PlaneOffset))
			if !hasUV || authormeshchair.Vec2DistSq64(sm.Uvs[i], muv) <= uvEpsSq {
				mirrorMap[i] = uint32(i)
				rep.WeldedVertices++
				if hasNormal {
					sm.Normals[i] = authormeshchair.ZeroVec3AxisAndNormalize(sm.Normals[i], axisIdx)
				}
				continue
			}
		}

		mp := authormeshchair.SetVec3Axis(p, axisIdx, float32(2*opts.PlaneOffset-coord))
		mi := sm.InternalAppendMirroredVertex(uint32(i), mp, axisIdx, hasUV, muv, opts.FlipU)
		mirrorMap[i] = mi
		if jointMap != nil && sm.Skin != nil && distToPlane > max(weldEps, 0) && authormeshchair.MirrorRemapJoints(&sm.Skin.Joints[mi], sm.Skin.Weights[mi], jointMap) {
			rep.RemappedVertices++
		}
	}

	for ti := range origTCount {
		t := sm.Tris[ti]
		ma, mb, mc := mirrorMap[t[0]], mirrorMap[t[1]], mirrorMap[t[2]]
		if ma == mb || mb == mc || mc == ma {
			continue
		}
		// Reverse winding on the mirrored copy so outward normals remain consistent.
		sm.Tris = append(sm.Tris, [3]uint32{ma, mc, mb})
		rep.MirroredTriangles++
	}

	if weldEnabled {
		extraWelded := authormeshchair.WeldCenterlineVertices(sm, axisIdx, opts.PlaneOffset, weldEps)
		rep.WeldedVertices += extraWelded
	}

	rep.After = measureSeamMetrics(sm)
	return rep
}
