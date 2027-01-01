package authorseamrepair

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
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
	rep := mirrorSeamMeshAxes(&sm, opts, nil, nil)
	rep.Parts = 1
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// MirrorBuilt mirrors (and optionally bisects and seam-welds) every visible drawable part of b in place, and drops the parts a bisect leaves nothing of.
func MirrorBuilt(b *scenemodel.Built, opts authormeshchair.MirrorOptions) (authormeshchair.MirrorReport, error) {
	if b == nil {
		return authormeshchair.MirrorReport{}, errors.New("mirror: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return authormeshchair.MirrorReport{}, err
	}
	total := mirrorReportHeader(opts)
	bones := authormeshchair.NewMirrorBoneMaps(opts.Bones, &total.MirrorBonesReport)
	axes := opts.AxisList()
	axisIdxs := make([]int, len(axes))
	for i, a := range axes {
		axisIdxs[i] = authormeshchair.MirrorAxisIndex(a)
	}
	emptied := map[*scenemodel.Drawable][]int{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		var space *mirrorSpace
		if opts.World {
			space = newMirrorSpace(d.Node.WorldMatrix())
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			jointMap := bones.Part(d, p, axisIdxs...)
			sm := NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			rep := mirrorSeamMeshAxes(&sm, opts, jointMap, space)
			p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
			if len(p.Mesh.Positions) == 0 {
				emptied[d] = append(emptied[d], pi)
			}
			// Each detail level is mirrored like the base part, so coarser levels do not keep the unmirrored half.
			for li := range p.LODs {
				lod := &p.LODs[li]
				lsm := NewSeamMesh(lod.Mesh, lod.VertexColors, lod.Skin)
				mirrorSeamMeshAxes(&lsm, opts, jointMap, space)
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
	dropParts(b, emptied)
	return total, nil
}

// mirrorReportHeader is the report of opts before any part is mirrored; several axes are named together, such as xz.
func mirrorReportHeader(opts authormeshchair.MirrorOptions) authormeshchair.MirrorReport {
	axis := opts.Axis
	if len(opts.Axes) > 0 {
		var name string
		for _, a := range opts.Axes {
			name += string(a)
		}
		axis = authormeshchair.MirrorAxis(name)
	}
	return authormeshchair.MirrorReport{
		Axis:             axis,
		Side:             opts.Side,
		PlaneOffset:      opts.PlaneOffset,
		Bisect:           opts.Bisect,
		WeldEpsilon:      opts.WeldEpsilon,
		FlipU:            opts.FlipU,
		UVOffsetU:        opts.UVOffsetU,
		FlipV:            opts.FlipV,
		RecomputeNormals: opts.RecomputeNormals,
		RecalcTangents:   opts.RecalcTangents,
		World:            opts.World,
	}
}

// mirrorSeamMeshAxes mirrors sm across each axis of opts in turn, in world space when space is set, then recomputes normals and tangents as opts asks; jointMap rebinds the copies on the axes opts.Bones rebinds.
func mirrorSeamMeshAxes(sm *authormeshchair.SeamMesh, opts authormeshchair.MirrorOptions, jointMap []uint16, space *mirrorSpace) authormeshchair.MirrorReport {
	space.toWorld(sm)
	var rep authormeshchair.MirrorReport
	for i, axis := range opts.AxisList() {
		pass := opts
		pass.Axis = axis
		var jm []uint16
		if opts.Bones.Remaps(authormeshchair.MirrorAxisIndex(axis)) {
			jm = jointMap
		}
		r := mirrorSeamMesh(sm, pass, jm)
		if i == 0 {
			rep = r
		} else {
			rep.After = r.After
			rep.ClippedTriangles += r.ClippedTriangles
			rep.DiscardedTriangles += r.DiscardedTriangles
			rep.MirroredTriangles += r.MirroredTriangles
			rep.WeldedVertices += r.WeldedVertices
			rep.RemappedVertices += r.RemappedVertices
		}
	}
	space.toLocal(sm)
	if opts.RecomputeNormals {
		recomputePositionSmoothNormals(sm)
	}
	if opts.RecalcTangents {
		bisectRefreshTangents(sm)
	}
	return rep
}

// mirrorSpace carries a part's node transform so a mirror can run in world space; nil leaves the part in its own space.
type mirrorSpace struct {
	world, local math3d.Mat4
}

// newMirrorSpace returns the space of a node with world matrix wm, or nil when wm is the identity or cannot be inverted.
func newMirrorSpace(wm math3d.Mat4) *mirrorSpace {
	if wm == math3d.Mat4Identity() {
		return nil
	}
	inv, ok := wm.Inverse()
	if !ok {
		return nil
	}
	return &mirrorSpace{world: wm, local: inv}
}

func (s *mirrorSpace) toWorld(sm *authormeshchair.SeamMesh) {
	if s != nil {
		transformSeamMesh(sm, s.world, s.local)
	}
}

func (s *mirrorSpace) toLocal(sm *authormeshchair.SeamMesh) {
	if s != nil {
		transformSeamMesh(sm, s.local, s.world)
	}
}

// transformSeamMesh moves sm's positions, normals and tangents by m, whose inverse is inv.
func transformSeamMesh(sm *authormeshchair.SeamMesh, m, inv math3d.Mat4) {
	for i, p := range sm.Positions {
		sm.Positions[i] = m.TransformPoint(p)
	}
	nm := inv.Mat3().Transpose()
	for i, n := range sm.Normals {
		if t := nm.MulVec3(n); t.LenSq() > 1e-24 {
			sm.Normals[i] = t.Norm()
		}
	}
	dm := m.Mat3()
	for i, t := range sm.Tangents {
		d := dm.MulVec3(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
		if d.LenSq() > 1e-24 {
			d = d.Norm()
		}
		sm.Tangents[i] = math3d.Vec4{X: d.X, Y: d.Y, Z: d.Z, W: t.W}
	}
}

// recomputePositionSmoothNormals computes area-weighted smooth normals shared by every vertex at one position, so a seam whose vertices stay split for their UVs still shades smoothly across.
func recomputePositionSmoothNormals(sm *authormeshchair.SeamMesh) {
	ids := authormeshchair.BuildPositionIDs(sm.Positions)
	acc := make([][3]float64, len(sm.Positions))
	for _, t := range sm.Tris {
		fn, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= 0 {
			continue
		}
		for _, vi := range t {
			id := ids[vi]
			acc[id][0] += fn[0] * area
			acc[id][1] += fn[1] * area
			acc[id][2] += fn[2] * area
		}
	}
	sm.Normals = make([]math3d.Vec3, len(sm.Positions))
	for i := range sm.Positions {
		a := acc[ids[i]]
		if l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]); l > 1e-12 {
			sm.Normals[i] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
		} else {
			sm.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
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
			v := sm.Uvs[i].Y
			if opts.FlipV {
				v = 1 - v
			}
			muv = math3d.Vec2{X: float32(u), Y: v}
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
		// A UV flip on one axis cancels the handedness reversal of the reflection; flips on both axes restore it.
		mi := sm.InternalAppendMirroredVertex(uint32(i), mp, axisIdx, hasUV, muv, opts.FlipU != opts.FlipV)
		mirrorMap[i] = mi
		if jointMap != nil && sm.Skin != nil && distToPlane > max(weldEps, 0) && authormeshchair.MirrorRemapJoints(&sm.Skin.Joints[mi], sm.Skin.Weights[mi], jointMap) {
			rep.RemappedVertices++
		}
	}

	picked := make([]int, 0, origTCount)
	for ti := range origTCount {
		t := sm.Tris[ti]
		ma, mb, mc := mirrorMap[t[0]], mirrorMap[t[1]], mirrorMap[t[2]]
		if ma == mb || mb == mc || mc == ma {
			continue
		}
		// Reverse winding on the mirrored copy so outward normals remain consistent.
		sm.Tris = append(sm.Tris, [3]uint32{ma, mc, mb})
		picked = append(picked, ti)
		rep.MirroredTriangles++
	}
	sm.Faces = meshfaces.Extend(sm.Faces, origTCount, meshfaces.PickAll(sm.Faces, origTCount, picked)...)

	if weldEnabled {
		extraWelded := authormeshchair.WeldCenterlineVertices(sm, axisIdx, opts.PlaneOffset, weldEps)
		rep.WeldedVertices += extraWelded
	}

	rep.After = measureSeamMetrics(sm)
	return rep
}
