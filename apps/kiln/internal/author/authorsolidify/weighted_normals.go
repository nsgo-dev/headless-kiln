package authorsolidify

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultWeightedNormalsWeight is the default Blender-style weight slider in [1, 100].
	DefaultWeightedNormalsWeight = 50
	// MinWeightedNormalsWeight is the minimum allowed weight value.
	MinWeightedNormalsWeight = 1
	// MaxWeightedNormalsWeight is the maximum allowed weight value.
	MaxWeightedNormalsWeight = 100
	// DefaultWeightedNormalsSharpAngleDeg is the default sharp edge dihedral angle in degrees.
	DefaultWeightedNormalsSharpAngleDeg = 60.0
	// DefaultWeightedNormalsCoplanarAngleDeg is the default coplanar angle in degrees for grouping triangles into logical planar faces.
	DefaultWeightedNormalsCoplanarAngleDeg = 1.0
	// DefaultWeightedNormalsThreshold is the default relative weight threshold below which two face weights are treated as equal.
	DefaultWeightedNormalsThreshold = 0.01

	wnormPosInvTol     = 1e5 // 1e-5 m spatial welding tolerance for UV/split seams
	wnormMinArea       = 1e-12
	wnormUpdatedEpsDeg = 1e-4
	wnormMinPower      = 0.25
	wnormMaxPowerRatio = 40.0 // spans [0.25, 10.0] across weight 1..100
)

// WeightedNormalsMode selects how incident logical planar faces are weighted at each vertex.
type WeightedNormalsMode string

const (
	WeightedNormalsFaceArea    WeightedNormalsMode = "face-area"
	WeightedNormalsCornerAngle WeightedNormalsMode = "corner-angle"
	WeightedNormalsAreaAngle   WeightedNormalsMode = "area-angle"
	// WeightedNormalsFlat gives every flat face its own normal, splitting the vertices faces share.
	WeightedNormalsFlat WeightedNormalsMode = "flat"
	// WeightedNormalsSmooth averages the corner-angle-weighted normals of every triangle at a position, across all edges.
	WeightedNormalsSmooth WeightedNormalsMode = "smooth"
)

// ParseWeightedNormalsMode validates a weighted-normal mode string.
func ParseWeightedNormalsMode(s string) (WeightedNormalsMode, error) {
	switch mode := WeightedNormalsMode(strings.ToLower(strings.TrimSpace(s))); mode {
	case "":
		return WeightedNormalsFaceArea, nil
	case WeightedNormalsFaceArea, WeightedNormalsCornerAngle, WeightedNormalsAreaAngle, WeightedNormalsFlat, WeightedNormalsSmooth:
		return mode, nil
	default:
		return "", fmt.Errorf("unknown weighted normals mode %q (want face-area, corner-angle, area-angle, flat or smooth)", s)
	}
}

// WeightedNormalsOptions configures ApplyWeightedNormalsMesh and ApplyWeightedNormalsBuilt.
type WeightedNormalsOptions struct {
	// Mode is the weighting; WeightedNormalsFlat and WeightedNormalsSmooth set the sharp, coplanar and threshold options themselves and ignore Weight.
	Mode             WeightedNormalsMode
	Weight           int
	WeightSet        bool
	KeepSharp        bool
	SharpAngleDeg    float64
	SharpAngleSet    bool
	CoplanarAngleDeg float64
	CoplanarAngleSet bool
	Threshold        float64
	ThresholdSet     bool
	RecalcTangents   bool
}

// DefaultWeightedNormalsOptions returns the default Blender Weighted Normal modifier settings.
func DefaultWeightedNormalsOptions() WeightedNormalsOptions {
	return WeightedNormalsOptions{
		Mode:             WeightedNormalsFaceArea,
		Weight:           DefaultWeightedNormalsWeight,
		WeightSet:        true,
		KeepSharp:        true,
		SharpAngleDeg:    DefaultWeightedNormalsSharpAngleDeg,
		SharpAngleSet:    true,
		CoplanarAngleDeg: DefaultWeightedNormalsCoplanarAngleDeg,
		CoplanarAngleSet: true,
		Threshold:        DefaultWeightedNormalsThreshold,
		ThresholdSet:     true,
		RecalcTangents:   true,
	}
}

func (o *WeightedNormalsOptions) Normalize() error {
	mode, err := ParseWeightedNormalsMode(string(o.Mode))
	if err != nil {
		return fmt.Errorf("wnormals: %w", err)
	}
	o.Mode = mode
	switch mode {
	case WeightedNormalsFlat:
		o.KeepSharp, o.SharpAngleDeg, o.SharpAngleSet, o.CoplanarAngleDeg, o.CoplanarAngleSet = true, 0, true, 0, true
	case WeightedNormalsSmooth:
		o.KeepSharp, o.CoplanarAngleDeg, o.CoplanarAngleSet, o.Threshold, o.ThresholdSet = false, 0, true, 0, true
	}

	if !o.WeightSet && o.Weight == 0 {
		o.Weight = DefaultWeightedNormalsWeight
	}
	if o.Weight < MinWeightedNormalsWeight || o.Weight > MaxWeightedNormalsWeight {
		return fmt.Errorf("wnormals: weight must be in [%d, %d], got %d", MinWeightedNormalsWeight, MaxWeightedNormalsWeight, o.Weight)
	}

	if !o.SharpAngleSet && o.SharpAngleDeg == 0 {
		o.SharpAngleDeg = DefaultWeightedNormalsSharpAngleDeg
	}
	if math.IsNaN(o.SharpAngleDeg) || math.IsInf(o.SharpAngleDeg, 0) || o.SharpAngleDeg < 0 || o.SharpAngleDeg > 180 {
		return fmt.Errorf("wnormals: sharp-angle must be in [0, 180], got %v", o.SharpAngleDeg)
	}

	if !o.CoplanarAngleSet && o.CoplanarAngleDeg == 0 {
		o.CoplanarAngleDeg = DefaultWeightedNormalsCoplanarAngleDeg
	}
	if math.IsNaN(o.CoplanarAngleDeg) || math.IsInf(o.CoplanarAngleDeg, 0) || o.CoplanarAngleDeg < 0 || o.CoplanarAngleDeg > 90 {
		return fmt.Errorf("wnormals: coplanar-angle must be in [0, 90], got %v", o.CoplanarAngleDeg)
	}

	if !o.ThresholdSet && o.Threshold == 0 {
		o.Threshold = DefaultWeightedNormalsThreshold
	}
	if math.IsNaN(o.Threshold) || math.IsInf(o.Threshold, 0) || o.Threshold < 0 || o.Threshold > 1 {
		return fmt.Errorf("wnormals: threshold must be in [0, 1], got %v", o.Threshold)
	}

	return nil
}

// WeightedNormalsReport summarizes weighted-normal generation metrics across processed parts.
type WeightedNormalsReport struct {
	Mode              WeightedNormalsMode `json:"mode"`
	Weight            int                 `json:"weight"`
	KeepSharp         bool                `json:"keepSharp"`
	SharpAngleDeg     float64             `json:"sharpAngleDeg"`
	VerticesTotal     int                 `json:"verticesTotal"`
	VerticesUpdated   int                 `json:"verticesUpdated"`
	PlanarFaces       int                 `json:"planarFaces"`
	SharpSplits       int                 `json:"sharpSplits"`
	MeanAngleDeltaDeg float64             `json:"meanAngleDeltaDeg"`
	MaxAngleDeltaDeg  float64             `json:"maxAngleDeltaDeg"`
}

type wnormPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type wnormUndirectedEdge struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type wnormHalfEdge struct {
	triIdx int
	fromP  int
	toP    int
}

type wnormCorner struct {
	triIdx int
	corner int
	vert   uint32
	angle  float64
}

type wnormFaceEntry struct {
	faceID int
	area   float64
	angle  float64
	normal [3]float64
}

type wnormPartStats struct {
	verticesTotal   int
	verticesUpdated int
	planarFaces     int
	sharpSplits     int
	sumAngleDelta   float64
	maxAngleDelta   float64
	// origVert is the original index of each final vertex, the split ones included.
	origVert []int
}

// ApplyWeightedNormalsMesh computes Blender-style weighted vertex normals for a single mesh.
func ApplyWeightedNormalsMesh(m render3d.Mesh, opts WeightedNormalsOptions) (render3d.Mesh, WeightedNormalsReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, WeightedNormalsReport{}, err
	}
	rep := WeightedNormalsReport{
		Mode:          opts.Mode,
		Weight:        opts.Weight,
		KeepSharp:     opts.KeepSharp,
		SharpAngleDeg: opts.SharpAngleDeg,
	}
	if len(m.Positions) == 0 {
		return m, rep, nil
	}

	sm := authorseamrepair.NewSeamMesh(m, nil, nil)
	st := wnormProcessSeamMesh(&sm, math3d.Mat4Identity(), false, opts)
	outMesh, _, _ := sm.ToMesh()

	rep.VerticesTotal = st.verticesTotal
	rep.VerticesUpdated = st.verticesUpdated
	rep.PlanarFaces = st.planarFaces
	rep.SharpSplits = st.sharpSplits
	if st.verticesTotal > 0 {
		rep.MeanAngleDeltaDeg = st.sumAngleDelta / float64(st.verticesTotal)
	}
	rep.MaxAngleDeltaDeg = st.maxAngleDelta
	return outMesh, rep, nil
}

// ApplyWeightedNormalsBuilt computes Blender-style weighted vertex normals for all visible drawable parts of b in place.
func ApplyWeightedNormalsBuilt(b *scenemodel.Built, opts WeightedNormalsOptions) (WeightedNormalsReport, error) {
	if b == nil {
		return WeightedNormalsReport{}, errors.New("wnormals: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return WeightedNormalsReport{}, err
	}

	rep := WeightedNormalsReport{
		Mode:          opts.Mode,
		Weight:        opts.Weight,
		KeepSharp:     opts.KeepSharp,
		SharpAngleDeg: opts.SharpAngleDeg,
	}

	ident := math3d.Mat4Identity()
	var sumDelta float64

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		hasWorld := wm != ident
		if hasWorld {
			if _, ok := wm.Inverse(); !ok {
				wm = ident
				hasWorld = false
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			st := wnormProcessSeamMesh(&sm, wm, hasWorld, opts)
			morphs := d.MorphTargets(pi)
			n := len(p.Mesh.Positions)
			p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
			if len(morphs) > 0 && len(p.Mesh.Positions) != n {
				if err := d.SetMorphTargets(pi, sceneuvproject.ExpandMorphTargets(morphs, st.origVert, n)); err != nil {
					return WeightedNormalsReport{}, fmt.Errorf("wnormals: %w", err)
				}
			}

			rep.VerticesTotal += st.verticesTotal
			rep.VerticesUpdated += st.verticesUpdated
			rep.PlanarFaces += st.planarFaces
			rep.SharpSplits += st.sharpSplits
			sumDelta += st.sumAngleDelta
			if st.maxAngleDelta > rep.MaxAngleDeltaDeg {
				rep.MaxAngleDeltaDeg = st.maxAngleDelta
			}
		}
	}

	if rep.VerticesTotal > 0 {
		rep.MeanAngleDeltaDeg = sumDelta / float64(rep.VerticesTotal)
	}
	return rep, nil
}

func wnormProcessSeamMesh(sm *authormeshchair.SeamMesh, worldMat math3d.Mat4, hasWorld bool, opts WeightedNormalsOptions) wnormPartStats {
	numVerts := len(sm.Positions)
	numTris := len(sm.Tris)
	if numVerts == 0 || numTris == 0 {
		return wnormPartStats{verticesTotal: numVerts}
	}

	// Capture original normals in local space before modification for delta metrics.
	hadOrigNormals := len(sm.Normals) == numVerts
	origNormals := make([]math3d.Vec3, numVerts)
	if hadOrigNormals {
		copy(origNormals, sm.Normals)
	} else {
		sm.Normals = make([]math3d.Vec3, numVerts)
		for i := range numVerts {
			sm.Normals[i] = math3d.Vec3{Y: 1}
		}
	}

	// Transform vertex positions to world space so face areas and corner angles reflect node scaling.
	worldPos := make([][3]float64, numVerts)
	for i, p := range sm.Positions {
		wp := p
		if hasWorld {
			wp = worldMat.TransformPoint(p)
		}
		worldPos[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
	}

	// Group spatially coincident vertices across UV/split seams.
	posID := make([]int, numVerts)
	posMap := make(map[wnormPosKey]int, numVerts)
	numPos := 0
	for i, p := range worldPos {
		k := wnormQuantizePos(p)
		id, ok := posMap[k]
		if !ok {
			id = numPos
			posMap[k] = id
			numPos++
		}
		posID[i] = id
	}

	// Compute per-triangle normals, areas, corner angles and spatial edge incidence.
	triNormal := make([][3]float64, numTris)
	triArea := make([]float64, numTris)
	triValid := make([]bool, numTris)
	triCornerAngles := make([][3]float64, numTris)
	triPosIDs := make([][3]int, numTris)

	edgeMap := make(map[wnormUndirectedEdge][]wnormHalfEdge, numTris*2)
	edgeOrder := make([]wnormUndirectedEdge, 0, numTris*2)
	posCorners := make([][]wnormCorner, numPos)

	for ti, t := range sm.Tris {
		if int(t[0]) >= numVerts || int(t[1]) >= numVerts || int(t[2]) >= numVerts {
			continue
		}
		p0, p1, p2 := posID[t[0]], posID[t[1]], posID[t[2]]
		if p0 == p1 || p1 == p2 || p2 == p0 {
			continue
		}
		v0, v1, v2 := worldPos[t[0]], worldPos[t[1]], worldPos[t[2]]
		n, area := wnormTriNormalArea(v0, v1, v2)
		if area <= wnormMinArea {
			continue
		}
		triNormal[ti] = n
		triArea[ti] = area
		triValid[ti] = true
		triPosIDs[ti] = [3]int{p0, p1, p2}
		triCornerAngles[ti] = [3]float64{
			wnormCornerAngle(v0, v1, v2),
			wnormCornerAngle(v1, v2, v0),
			wnormCornerAngle(v2, v0, v1),
		}

		for k := range 3 {
			kn := (k + 1) % 3
			ue := wnormMakeEdge(triPosIDs[ti][k], triPosIDs[ti][kn])
			if _, exists := edgeMap[ue]; !exists {
				edgeOrder = append(edgeOrder, ue)
			}
			edgeMap[ue] = append(edgeMap[ue], wnormHalfEdge{
				triIdx: ti,
				fromP:  triPosIDs[ti][k],
				toP:    triPosIDs[ti][kn],
			})
			posCorners[triPosIDs[ti][k]] = append(posCorners[triPosIDs[ti][k]], wnormCorner{
				triIdx: ti,
				corner: k,
				vert:   t[k],
				angle:  triCornerAngles[ti][k],
			})
		}
	}

	// Build triangle adjacency across shared spatial edges for coplanar grouping.
	cosCoplanar := math.Cos(opts.CoplanarAngleDeg * math.Pi / 180.0)
	coplanarAdj := make([][]int, numTris)
	for _, ue := range edgeOrder {
		hes := edgeMap[ue]
		if len(hes) < 2 {
			continue
		}
		for i := 0; i < len(hes); i++ {
			for j := i + 1; j < len(hes); j++ {
				h0, h1 := hes[i], hes[j]
				if h0.triIdx == h1.triIdx {
					continue
				}
				if h0.fromP != h1.toP || h0.toP != h1.fromP {
					continue
				}
				if wnormDot3(triNormal[h0.triIdx], triNormal[h1.triIdx]) >= cosCoplanar {
					coplanarAdj[h0.triIdx] = append(coplanarAdj[h0.triIdx], h1.triIdx)
					coplanarAdj[h1.triIdx] = append(coplanarAdj[h1.triIdx], h0.triIdx)
				}
			}
		}
	}
	for ti := range numTris {
		if len(coplanarAdj[ti]) > 1 {
			slices.Sort(coplanarAdj[ti])
			coplanarAdj[ti] = slices.Compact(coplanarAdj[ti])
		}
	}

	// Group coplanar adjacent triangles into logical planar faces via deterministic BFS.
	planarFaceID := make([]int, numTris)
	for i := range planarFaceID {
		planarFaceID[i] = -1
	}
	var faceArea []float64
	var faceNormal [][3]float64
	queue := make([]int, 0, 64)

	for ti := range numTris {
		if !triValid[ti] || planarFaceID[ti] >= 0 {
			continue
		}
		fid := len(faceArea)
		seedN := triNormal[ti]
		planarFaceID[ti] = fid
		queue = append(queue[:0], ti)

		var totalArea float64
		var accN [3]float64

		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			a := triArea[cur]
			n := triNormal[cur]
			totalArea += a
			accN[0] += n[0] * a
			accN[1] += n[1] * a
			accN[2] += n[2] * a

			for _, nb := range coplanarAdj[cur] {
				if planarFaceID[nb] >= 0 {
					continue
				}
				if wnormDot3(seedN, triNormal[nb]) < cosCoplanar {
					continue
				}
				planarFaceID[nb] = fid
				queue = append(queue, nb)
			}
		}

		fn, ok := wnormNormalize3(accN)
		if !ok {
			fn = seedN
		}
		faceArea = append(faceArea, totalArea)
		faceNormal = append(faceNormal, fn)
	}

	power := wnormWeightPower(opts.Weight)
	cosSharp := math.Cos(opts.SharpAngleDeg * math.Pi / 180.0)
	var normalToLocal math3d.Mat3
	if hasWorld {
		normalToLocal = worldMat.Mat3().Transpose()
	}

	// Track which original vertex indices have already been claimed by a smooth group so
	// sharp splits clone vertices when one index is shared across distinct smooth fans.
	vertClaimed := make([]bool, numVerts)
	// origVertOf maps each final vertex index (including newly cloned vertices) back to its
	// original vertex index for accurate angle delta reporting.
	origVertOf := make([]int, numVerts)
	for i := range numVerts {
		origVertOf[i] = i
	}
	vertTouched := make([]bool, numVerts)

	sharpSplits := 0

	// Process each spatial vertex position independently in deterministic order.
	for pid := range numPos {
		corners := posCorners[pid]
		if len(corners) == 0 {
			continue
		}

		groups := wnormBuildSmoothGroups(pid, corners, triPosIDs, planarFaceID, faceNormal, opts.KeepSharp, cosSharp)
		if len(groups) > 1 {
			sharpSplits += len(groups) - 1
		}

		for _, group := range groups {
			worldN := wnormComputeGroupNormal(group, corners, planarFaceID, faceArea, faceNormal, opts.Mode, power, opts.Threshold)
			localN := math3d.Vec3{X: float32(worldN[0]), Y: float32(worldN[1]), Z: float32(worldN[2])}
			if hasWorld {
				localN = normalToLocal.MulVec3(localN)
				localN = wnormNormalizeVec3(localN)
			}

			// Map original vertex indices within this smooth group: reuse unclaimed indices,
			// clone once per (group, originalVert) when a vertex was already claimed by another smooth group.
			localRemap := make(map[uint32]uint32, len(group))
			for _, ci := range group {
				c := corners[ci]
				origV := c.vert
				dstV, mapped := localRemap[origV]
				if !mapped {
					if int(origV) < len(vertClaimed) && !vertClaimed[origV] {
						vertClaimed[origV] = true
						dstV = origV
					} else {
						dstV = sm.CloneVertex(origV)
						vertClaimed = append(vertClaimed, true)
						origVertOf = append(origVertOf, origVertOf[origV])
						vertTouched = append(vertTouched, false)
					}
					localRemap[origV] = dstV
				}
				if dstV != origV {
					sm.Tris[c.triIdx][c.corner] = dstV
				}
				sm.Normals[dstV] = localN
				vertTouched[dstV] = true
			}
		}
	}

	// Recompute glTF-convention tangents when requested and UVs are present.
	if opts.RecalcTangents && len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) && len(sm.Tris) > 0 {
		tmp, _, _ := sm.ToMesh()
		if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
			sm.Tangents = tmp.Tangents
		}
	}

	// Compute normal delta statistics across all final vertices.
	finalVerts := len(sm.Positions)
	var (
		updated  int
		sumDelta float64
		maxDelta float64
	)
	for vi := range finalVerts {
		if !vertTouched[vi] {
			continue
		}
		if !hadOrigNormals {
			updated++
			continue
		}
		oldN := wnormNormalizeVec3(origNormals[origVertOf[vi]])
		newN := wnormNormalizeVec3(sm.Normals[vi])
		dot := float64(oldN.X)*float64(newN.X) + float64(oldN.Y)*float64(newN.Y) + float64(oldN.Z)*float64(newN.Z)
		if dot > 1 {
			dot = 1
		} else if dot < -1 {
			dot = -1
		}
		deg := math.Acos(dot) * 180.0 / math.Pi
		sumDelta += deg
		if deg > maxDelta {
			maxDelta = deg
		}
		if deg > wnormUpdatedEpsDeg {
			updated++
		}
	}

	return wnormPartStats{
		verticesTotal:   finalVerts,
		verticesUpdated: updated,
		planarFaces:     len(faceArea),
		sharpSplits:     sharpSplits,
		sumAngleDelta:   sumDelta,
		maxAngleDelta:   maxDelta,
		origVert:        origVertOf,
	}
}

func wnormBuildSmoothGroups(
	pid int,
	corners []wnormCorner,
	triPosIDs [][3]int,
	planarFaceID []int,
	faceNormal [][3]float64,
	keepSharp bool,
	cosSharp float64,
) [][]int {
	nc := len(corners)
	if !keepSharp || nc <= 1 {
		all := make([]int, nc)
		for i := range nc {
			all[i] = i
		}
		return [][]int{all}
	}

	// Two corners at pid are smooth-connected when their triangles share an edge incident to pid
	// and the angle between their logical planar face normals does not exceed sharpAngleDeg.
	otherVertMap := make(map[int][]int, nc*2)
	for ci, c := range corners {
		ps := triPosIDs[c.triIdx]
		for k := range 3 {
			if ps[k] != pid {
				otherVertMap[ps[k]] = append(otherVertMap[ps[k]], ci)
			}
		}
	}

	adj := make([][]int, nc)
	for _, list := range otherVertMap {
		if len(list) < 2 {
			continue
		}
		for i := 0; i < len(list); i++ {
			for j := i + 1; j < len(list); j++ {
				a, b := list[i], list[j]
				fa := planarFaceID[corners[a].triIdx]
				fb := planarFaceID[corners[b].triIdx]
				if fa == fb || wnormDot3(faceNormal[fa], faceNormal[fb]) >= cosSharp {
					adj[a] = append(adj[a], b)
					adj[b] = append(adj[b], a)
				}
			}
		}
	}
	for i := range nc {
		if len(adj[i]) > 1 {
			slices.Sort(adj[i])
			adj[i] = slices.Compact(adj[i])
		}
	}

	visited := make([]bool, nc)
	var groups [][]int
	queue := make([]int, 0, nc)

	for start := range nc {
		if visited[start] {
			continue
		}
		visited[start] = true
		queue = append(queue[:0], start)
		var grp []int
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			grp = append(grp, cur)
			for _, nb := range adj[cur] {
				if !visited[nb] {
					visited[nb] = true
					queue = append(queue, nb)
				}
			}
		}
		slices.Sort(grp)
		groups = append(groups, grp)
	}
	return groups
}

func wnormComputeGroupNormal(
	group []int,
	corners []wnormCorner,
	planarFaceID []int,
	faceArea []float64,
	faceNormal [][3]float64,
	mode WeightedNormalsMode,
	power float64,
	threshold float64,
) [3]float64 {
	// Aggregate incident logical planar faces in this smooth fan group so a triangulated
	// quad/ngon contributes its combined polygon area and combined corner angle once.
	byFace := make(map[int]int, len(group))
	entries := make([]wnormFaceEntry, 0, len(group))
	for _, ci := range group {
		c := corners[ci]
		fid := planarFaceID[c.triIdx]
		if fid < 0 {
			continue
		}
		if idx, ok := byFace[fid]; ok {
			entries[idx].angle += c.angle
		} else {
			byFace[fid] = len(entries)
			entries = append(entries, wnormFaceEntry{
				faceID: fid,
				area:   faceArea[fid],
				angle:  c.angle,
				normal: faceNormal[fid],
			})
		}
	}
	if len(entries) == 0 {
		return [3]float64{0, 1, 0}
	}
	if len(entries) == 1 {
		return entries[0].normal
	}

	// Deterministic face ordering by logical planar face ID.
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].faceID < entries[j].faceID
	})

	ne := len(entries)
	order := make([]int, ne)
	maxArea := 0.0
	maxAngle := 0.0
	for i, e := range entries {
		order[i] = i
		if e.area > maxArea {
			maxArea = e.area
		}
		if e.angle > maxAngle {
			maxAngle = e.angle
		}
	}

	normAreas := make([]float64, ne)
	normAngles := make([]float64, ne)
	for i, e := range entries {
		if maxArea > 0 {
			normAreas[i] = e.area / maxArea
		} else {
			normAreas[i] = 1.0
		}
		if maxAngle > 0 {
			normAngles[i] = e.angle / maxAngle
		} else {
			normAngles[i] = 1.0
		}
	}

	effAreas := wnormApplyThreshold(normAreas, order, threshold)
	effAngles := wnormApplyThreshold(normAngles, order, threshold)

	var acc [3]float64
	for i, e := range entries {
		var w float64
		switch mode {
		case WeightedNormalsFaceArea:
			w = math.Pow(effAreas[i], power)
		case WeightedNormalsCornerAngle, WeightedNormalsSmooth:
			w = effAngles[i]
		case WeightedNormalsAreaAngle:
			w = math.Pow(effAreas[i], power) * effAngles[i]
		default:
			w = math.Pow(effAreas[i], power)
		}
		acc[0] += e.normal[0] * w
		acc[1] += e.normal[1] * w
		acc[2] += e.normal[2] * w
	}

	if n, ok := wnormNormalize3(acc); ok {
		return n
	}

	// Fallback to unweighted average of incident planar face normals.
	var fb [3]float64
	for _, e := range entries {
		fb[0] += e.normal[0]
		fb[1] += e.normal[1]
		fb[2] += e.normal[2]
	}
	if n, ok := wnormNormalize3(fb); ok {
		return n
	}
	return [3]float64{0, 1, 0}
}

func wnormWeightPower(weight int) float64 {
	t := float64(weight-MinWeightedNormalsWeight) / float64(MaxWeightedNormalsWeight-MinWeightedNormalsWeight)
	return wnormMinPower * math.Pow(wnormMaxPowerRatio, t)
}

func wnormApplyThreshold(vals []float64, order []int, threshold float64) []float64 {
	out := make([]float64, len(vals))
	if len(vals) == 0 {
		return out
	}
	sorted := slices.Clone(order)
	sort.SliceStable(sorted, func(i, j int) bool {
		vi, vj := vals[sorted[i]], vals[sorted[j]]
		if vi != vj {
			return vi > vj
		}
		return sorted[i] < sorted[j]
	})
	bucketVal := vals[sorted[0]]
	out[sorted[0]] = bucketVal
	for _, idx := range sorted[1:] {
		v := vals[idx]
		if bucketVal-v <= threshold {
			out[idx] = bucketVal
		} else {
			bucketVal = v
			out[idx] = v
		}
	}
	return out
}

func wnormQuantizePos(p [3]float64) wnormPosKey {
	return wnormPosKey{
		X: int64(math.Round(p[0] * wnormPosInvTol)),
		Y: int64(math.Round(p[1] * wnormPosInvTol)),
		Z: int64(math.Round(p[2] * wnormPosInvTol)),
	}
}

func wnormMakeEdge(a, b int) wnormUndirectedEdge {
	if a > b {
		a, b = b, a
	}
	return wnormUndirectedEdge{A: a, B: b}
}

func wnormTriNormalArea(v0, v1, v2 [3]float64) ([3]float64, float64) {
	e1 := [3]float64{v1[0] - v0[0], v1[1] - v0[1], v1[2] - v0[2]}
	e2 := [3]float64{v2[0] - v0[0], v2[1] - v0[1], v2[2] - v0[2]}
	c := [3]float64{
		e1[1]*e2[2] - e1[2]*e2[1],
		e1[2]*e2[0] - e1[0]*e2[2],
		e1[0]*e2[1] - e1[1]*e2[0],
	}
	lenC := math.Sqrt(c[0]*c[0] + c[1]*c[1] + c[2]*c[2])
	if lenC <= wnormMinArea {
		return [3]float64{}, 0
	}
	inv := 1.0 / lenC
	return [3]float64{c[0] * inv, c[1] * inv, c[2] * inv}, 0.5 * lenC
}

func wnormCornerAngle(origin, a, b [3]float64) float64 {
	u := [3]float64{a[0] - origin[0], a[1] - origin[1], a[2] - origin[2]}
	v := [3]float64{b[0] - origin[0], b[1] - origin[1], b[2] - origin[2]}
	lu := math.Sqrt(u[0]*u[0] + u[1]*u[1] + u[2]*u[2])
	lv := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if lu <= 1e-12 || lv <= 1e-12 {
		return 0
	}
	dot := (u[0]*v[0] + u[1]*v[1] + u[2]*v[2]) / (lu * lv)
	if dot > 1 {
		dot = 1
	} else if dot < -1 {
		dot = -1
	}
	return math.Acos(dot)
}

func wnormDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func wnormNormalize3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func wnormNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	n, ok := wnormNormalize3([3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
	if !ok {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
}
