package sceneassembly

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BakeCageOptions configures BuildBakeCage.
type BakeCageOptions struct {
	// Offset is the base outward extrusion distance along averaged smooth vertex normals in metres.
	// When <= 0 and High is nil, defaults to 0.02 * bounding-box diagonal of the low-poly mesh.
	// When <= 0 and High is non-nil, local high-poly envelope fitting determines each vertex's push distance.
	Offset float64
	// High is an optional high-poly scene whose surface the generated cage auto-fits to enclose.
	High *scenemodel.Built
	// Padding is the extra outward safety margin in metres added on top of the local high-poly
	// envelope distance when High is provided (defaults to 0.005 when <= 0 and !PaddingSet).
	Padding float64
	// PaddingSet distinguishes an explicit Padding of 0 from the default.
	PaddingSet bool
	// Smooth is the number of envelope-preserving Laplacian smoothing passes applied to the
	// per-welded-vertex offset field (defaults to 2 when == 0 and !SmoothSet).
	Smooth int
	// SmoothSet distinguishes an explicit Smooth of 0 from the default.
	SmoothSet bool
	// Relative multiplies Offset by the bounding-box diagonal of the low-poly mesh, so Offset is a fraction of the model's size.
	Relative bool
	// MaxOffset caps every vertex's extrusion distance in metres after fitting and smoothing; 0 leaves it unlimited.
	MaxOffset float64
}

// BakeCageReport summarizes a generated baking cage mesh.
type BakeCageReport struct {
	Parts                int      `json:"parts"`
	Vertices             int      `json:"vertices"`
	WeldedVertices       int      `json:"weldedVertices"`
	MinOffset            float64  `json:"minOffset"`
	MaxOffset            float64  `json:"maxOffset"`
	MeanOffset           float64  `json:"meanOffset"`
	EnclosedHighVertsPct *float64 `json:"enclosedHighVertsPct,omitempty"`
	// LODVertices counts the vertices of the parts' coarser detail levels, which follow the cage of the finest level.
	LODVertices int `json:"lodVertices,omitempty"`
}

// DefaultBakeCagePadding is the default safety margin in metres added when auto-fitting to a high-poly mesh.
const DefaultBakeCagePadding = 0.005

// DefaultBakeCageSmooth is the default number of Laplacian smoothing passes on the offset field.
const DefaultBakeCageSmooth = 2

type cagePartRef struct {
	d      *scenemodel.Drawable
	part   *scenemodel.Part
	pl     bakePlacement
	detNeg bool
}

type cageTriMeta struct {
	wids  [3]int
	faceN [3]float64
}

// BuildBakeCage extrudes low in-place along spatially welded, area-weighted smooth vertex normals
// to produce a topology-exact baking cage mesh compatible with BakeMaps (BakeMapsOptions.Cage).
// Part count, vertex count, vertex ordering, indices, UVs, and skinning attributes are preserved.
func BuildBakeCage(low *scenemodel.Built, opts BakeCageOptions) (BakeCageReport, error) {
	if low == nil {
		return BakeCageReport{}, errors.New("cage: nil low-poly scene")
	}
	if math.IsNaN(opts.Offset) || math.IsInf(opts.Offset, 0) || opts.Offset < 0 {
		return BakeCageReport{}, fmt.Errorf("cage: offset must be finite and non-negative, got %v", opts.Offset)
	}
	if math.IsNaN(opts.Padding) || math.IsInf(opts.Padding, 0) || opts.Padding < 0 {
		return BakeCageReport{}, fmt.Errorf("cage: padding must be finite and non-negative, got %v", opts.Padding)
	}
	if opts.Smooth < 0 {
		return BakeCageReport{}, fmt.Errorf("cage: smooth passes must be non-negative, got %d", opts.Smooth)
	}
	if math.IsNaN(opts.MaxOffset) || math.IsInf(opts.MaxOffset, 0) || opts.MaxOffset < 0 {
		return BakeCageReport{}, fmt.Errorf("cage: max offset must be finite and non-negative, got %v", opts.MaxOffset)
	}

	padding := opts.Padding
	if !opts.PaddingSet && padding == 0 {
		padding = DefaultBakeCagePadding
	}
	smoothPasses := opts.Smooth
	if !opts.SmoothSet && smoothPasses == 0 {
		smoothPasses = DefaultBakeCageSmooth
	}

	// Collect visible low-poly parts in the exact traversal order of extractBakeCage / BakeMaps.
	var parts []cagePartRef
	lowJMs := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range low.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			pl := NewBakePlacement(d, p, lowJMs)
			parts = append(parts, cagePartRef{
				d:      d,
				part:   p,
				pl:     pl,
				detNeg: Mat4LinearDet(pl.World) < 0,
			})
		}
	}
	if len(parts) == 0 {
		return BakeCageReport{}, errors.New("cage: low-poly scene has no visible parts")
	}

	// Transform low-poly vertices to world space and compute bounding box diagonal.
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	wPos := make([][][3]float64, len(parts))
	totalVerts := 0
	for mi, pr := range parts {
		n := len(pr.part.Mesh.Positions)
		totalVerts += n
		wp := make([][3]float64, n)
		for i, vp := range pr.part.Mesh.Positions {
			p := pr.pl.At(i).TransformPoint(vp)
			v := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			wp[i] = v
			for a := range 3 {
				if v[a] < lo[a] {
					lo[a] = v[a]
				}
				if v[a] > hi[a] {
					hi[a] = v[a]
				}
			}
		}
		wPos[mi] = wp
	}
	diagVec := scenecore3.Sub3(hi, lo)
	diagLen := math.Sqrt(scenecore3.Dot3(diagVec, diagVec))
	if diagLen < 1e-6 {
		diagLen = 1e-4
	}
	offset := opts.Offset
	if opts.Relative {
		offset *= diagLen
	}

	// Spatially weld coincident vertices in deterministic part/vertex order so hard-edge and
	// UV-seam split vertices share one smooth normal and one extrusion distance.
	weldScale := 1e5 / max(diagLen, 1e-6)
	type weldKey [3]int64
	keyOf := func(p [3]float64) weldKey {
		return weldKey{
			int64(math.Round(p[0] * weldScale)),
			int64(math.Round(p[1] * weldScale)),
			int64(math.Round(p[2] * weldScale)),
		}
	}

	weldMap := make(map[weldKey]int, totalVerts)
	vertToWelded := make([][]int, len(parts))
	var weldedPos [][3]float64
	for mi, wp := range wPos {
		v2w := make([]int, len(wp))
		for i, p := range wp {
			k := keyOf(p)
			wid, ok := weldMap[k]
			if !ok {
				wid = len(weldedPos)
				weldMap[k] = wid
				weldedPos = append(weldedPos, p)
			}
			v2w[i] = wid
		}
		vertToWelded[mi] = v2w
	}
	nWelded := len(weldedPos)

	// Accumulate area-weighted outward smooth normals, triangle list, and welded adjacency graph.
	normAccum := make([][3]float64, nWelded)
	adj := make([][]int, nWelded)
	var lowTris [][3][3]float64
	var lowTriMeta []cageTriMeta

	for mi, pr := range parts {
		m := &pr.part.Mesh
		nVerts := len(m.Positions)
		wp := wPos[mi]
		v2w := vertToWelded[mi]

		nTris := nVerts / 3
		indexed := len(m.Indices) >= 3
		if indexed {
			nTris = len(m.Indices) / 3
		}
		for t := range nTris {
			var idx [3]int
			if indexed {
				idx = [3]int{int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])}
			} else {
				idx = [3]int{3 * t, 3*t + 1, 3*t + 2}
			}
			if idx[0] >= nVerts || idx[1] >= nVerts || idx[2] >= nVerts {
				continue
			}
			p0, p1, p2 := wp[idx[0]], wp[idx[1]], wp[idx[2]]
			fn := scenecore3.Cross3(scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0))
			if pr.detNeg {
				fn = scenesculpt.Scale3(fn, -1)
			}
			if scenecore3.Dot3(fn, fn) < 1e-24 {
				continue
			}
			unitFN := scenesculpt.Unit3(fn)
			w0, w1, w2 := v2w[idx[0]], v2w[idx[1]], v2w[idx[2]]
			// Angle-weighted smooth normals: invariant to quad triangulation and exact for
			// Voronoi pseudonormals at hard-edge corners.
			triPts := [3][3]float64{p0, p1, p2}
			triWids := [3]int{w0, w1, w2}
			for k := range 3 {
				eA := scenesculpt.Unit3(scenecore3.Sub3(triPts[(k+1)%3], triPts[k]))
				eB := scenesculpt.Unit3(scenecore3.Sub3(triPts[(k+2)%3], triPts[k]))
				ang := math.Acos(scenesculpt.ClampF64(scenecore3.Dot3(eA, eB), -1, 1))
				if ang < 1e-9 {
					ang = 1e-9
				}
				normAccum[triWids[k]] = scenecore1.Add3(normAccum[triWids[k]], scenesculpt.Scale3(unitFN, ang))
			}
			if w0 != w1 {
				adj[w0] = append(adj[w0], w1)
				adj[w1] = append(adj[w1], w0)
			}
			if w1 != w2 {
				adj[w1] = append(adj[w1], w2)
				adj[w2] = append(adj[w2], w1)
			}
			if w2 != w0 {
				adj[w2] = append(adj[w2], w0)
				adj[w0] = append(adj[w0], w2)
			}
			lowTris = append(lowTris, [3][3]float64{p0, p1, p2})
			lowTriMeta = append(lowTriMeta, cageTriMeta{
				wids:  [3]int{w0, w1, w2},
				faceN: unitFN,
			})
		}
	}

	// Deduplicate and sort neighbor lists deterministically.
	for w := range nWelded {
		if len(adj[w]) > 1 {
			slices.Sort(adj[w])
			adj[w] = slices.Compact(adj[w])
		}
	}

	// Normalize welded smooth normals with deterministic fallback to mesh normals.
	weldedNorm := make([][3]float64, nWelded)
	hasNorm := make([]bool, nWelded)
	for w := range nWelded {
		if scenecore3.Dot3(normAccum[w], normAccum[w]) > 1e-24 {
			weldedNorm[w] = scenesculpt.Unit3(normAccum[w])
			hasNorm[w] = true
		}
	}
	for mi, pr := range parts {
		m := &pr.part.Mesh
		v2w := vertToWelded[mi]
		nMat, hasNMat := scenecore1.WorldNormalMatrix(pr.pl.World)
		for i := range m.Positions {
			w := v2w[i]
			if hasNorm[w] {
				continue
			}
			if i < len(m.Normals) {
				n := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
				if hasNMat {
					n = scenecore1.MulMat3Vec(nMat, n)
				}
				if scenecore3.Dot3(n, n) > 1e-24 {
					weldedNorm[w] = scenesculpt.Unit3(n)
					hasNorm[w] = true
					continue
				}
			}
			weldedNorm[w] = [3]float64{0, 1, 0}
			hasNorm[w] = true
		}
	}

	// Compute per-welded-vertex extrusion offsets.
	reqOffset := make([]float64, nWelded)
	var highVerts [][3]float64

	if opts.High == nil {
		baseOff := offset
		if baseOff <= 0 {
			baseOff = 0.02 * diagLen
		}
		for w := range nWelded {
			reqOffset[w] = baseOff
		}
	} else {
		highTris, highFaceNs, hVerts, err := extractCageHighPoly(opts.High)
		if err != nil {
			return BakeCageReport{}, err
		}
		highVerts = hVerts

		floorOff := max(offset, padding)
		for w := range nWelded {
			reqOffset[w] = floorOff
		}

		// 1. Project every high-poly vertex (and triangle centroid) onto its nearest low-poly triangle
		// and lift the triangle's corners enough to clear the high-poly point + padding.
		if len(lowTris) > 0 {
			lowBVH := scenecore8.NewSurfaceBVH(lowTris)
			fitPoint := func(hp [3]float64) {
				ti, _ := lowBVH.Closest(hp, nil)
				if ti < 0 {
					return
				}
				tri := &lowTris[ti]
				meta := &lowTriMeta[ti]
				q, u, v := scenecore4.ClosestPointOnTri(hp, tri[0], tri[1], tri[2])
				bw := [3]float64{1 - u - v, u, v}
				nQ := scenecore1.Add3(
					scenesculpt.Scale3(weldedNorm[meta.wids[0]], bw[0]),
					scenecore1.Add3(scenesculpt.Scale3(weldedNorm[meta.wids[1]], bw[1]), scenesculpt.Scale3(weldedNorm[meta.wids[2]], bw[2])),
				)
				if scenecore3.Dot3(nQ, nQ) > 1e-24 {
					nQ = scenesculpt.Unit3(nQ)
				} else {
					nQ = meta.faceN
				}
				dVec := scenecore3.Sub3(hp, q)
				signedH := scenecore3.Dot3(dVec, nQ)
				faceH := scenecore3.Dot3(dVec, meta.faceN)
				if signedH <= 0 && faceH <= 0 {
					return
				}
				for k := range 3 {
					if bw[k] <= 1e-4 {
						continue
					}
					wid := meta.wids[k]
					if signedH > 0 {
						cosA := max(scenecore3.Dot3(weldedNorm[wid], nQ), 0.35)
						if req := (signedH + padding) / cosA; req > reqOffset[wid] {
							reqOffset[wid] = req
						}
					}
					if faceH > 0 {
						cosF := max(scenecore3.Dot3(weldedNorm[wid], meta.faceN), 0.35)
						if req := (faceH + padding) / cosF; req > reqOffset[wid] {
							reqOffset[wid] = req
						}
					}
				}
			}

			for _, hp := range highVerts {
				fitPoint(hp)
			}
			for _, tri := range highTris {
				centroid := [3]float64{
					(tri[0][0] + tri[1][0] + tri[2][0]) / 3,
					(tri[0][1] + tri[1][1] + tri[2][1]) / 3,
					(tri[0][2] + tri[1][2] + tri[2][2]) / 3,
				}
				fitPoint(centroid)
			}
		}

		// 2. Shoot outward rays from each low-poly welded vertex along weldedNorm against highBVH
		// to catch high-poly faces passing over a low-poly vertex without nearby high-poly vertices.
		highBVH := scenecore8.NewSurfaceBVH(highTris)
		searchMax := max(0.25*diagLen, offset*2.0)
		for w := range nWelded {
			orig := weldedPos[w]
			dir := weldedNorm[w]
			bestT := math.Inf(1)
			highBVH.Walk(orig, dir, 1e-9, searchMax, func(ti int32) bool {
				if scenecore3.Dot3(highFaceNs[ti], dir) <= 0.1 {
					return true
				}
				if t, ok := scenecore6.RayTri(orig, dir, &highTris[ti]); ok && t > 1e-9 && t <= searchMax && t < bestT {
					bestT = t
				}
				return true
			})
			if !math.IsInf(bestT, 1) {
				req := bestT + padding
				if req > reqOffset[w] {
					reqOffset[w] = req
				}
			}
		}
	}

	if opts.MaxOffset > 0 {
		for w := range reqOffset {
			reqOffset[w] = min(reqOffset[w], opts.MaxOffset)
		}
	}

	// Envelope-preserving Laplacian smoothing of the offset field: smooth transitions between
	// neighboring vertices while never dropping below reqOffset[w].
	offsets := make([]float64, nWelded)
	copy(offsets, reqOffset)
	if smoothPasses > 0 && nWelded > 1 {
		next := make([]float64, nWelded)
		for range smoothPasses {
			for w := range nWelded {
				nbrs := adj[w]
				if len(nbrs) == 0 {
					next[w] = offsets[w]
					continue
				}
				sum := 0.0
				for _, nb := range nbrs {
					sum += offsets[nb]
				}
				smoothed := 0.5*offsets[w] + 0.5*(sum/float64(len(nbrs)))
				if opts.High != nil && smoothed < reqOffset[w] {
					smoothed = reqOffset[w]
				}
				if opts.MaxOffset > 0 {
					smoothed = min(smoothed, opts.MaxOffset)
				}
				next[w] = smoothed
			}
			copy(offsets, next)
		}
	}

	// Extrude every low-poly vertex in world space and map back to local/bind space.
	minOff := math.Inf(1)
	maxOff := math.Inf(-1)
	sumOff := 0.0
	cageWPos := make([][][3]float64, len(parts))

	for mi, pr := range parts {
		m := &pr.part.Mesh
		nVerts := len(m.Positions)
		wp := wPos[mi]
		v2w := vertToWelded[mi]
		cwp := make([][3]float64, nVerts)

		var invWorld math3d.Mat4
		hasInvWorld := false
		if pr.pl.PerVtx == nil {
			invWorld, hasInvWorld = pr.pl.World.Inverse()
		}

		for i := range nVerts {
			wid := v2w[i]
			off := offsets[wid]
			if off < minOff {
				minOff = off
			}
			if off > maxOff {
				maxOff = off
			}
			sumOff += off

			cw := scenecore1.Add3(wp[i], scenesculpt.Scale3(weldedNorm[wid], off))
			cwp[i] = cw

			invM := invWorld
			hasInv := hasInvWorld
			if pr.pl.PerVtx != nil {
				invM, hasInv = pr.pl.At(i).Inverse()
			}
			if hasInv {
				lp := invM.TransformPoint(math3d.Vec3{X: float32(cw[0]), Y: float32(cw[1]), Z: float32(cw[2])})
				m.Positions[i] = lp
			} else {
				// Degenerate singular world matrix: apply offset directly in local space.
				m.Positions[i] = math3d.Vec3{
					X: float32(float64(m.Positions[i].X) + weldedNorm[wid][0]*off),
					Y: float32(float64(m.Positions[i].Y) + weldedNorm[wid][1]*off),
					Z: float32(float64(m.Positions[i].Z) + weldedNorm[wid][2]*off),
				}
			}
		}
		cageWPos[mi] = cwp

		// Recompute local-space smooth normals for the extruded cage and drop stale tangents.
		m.Normals = make([]math3d.Vec3, nVerts)
		invNormMat, hasInvNM := scenecore1.WorldNormalMatrix(invWorld)
		for i := range nVerts {
			wn := weldedNorm[v2w[i]]
			ln := wn
			if pr.pl.PerVtx == nil && hasInvNM {
				ln = scenesculpt.Unit3(scenecore1.MulMat3Vec(invNormMat, wn))
			} else if pr.pl.PerVtx != nil {
				if invM, ok := pr.pl.At(i).Inverse(); ok {
					if nm, okN := scenecore1.WorldNormalMatrix(invM); okN {
						ln = scenesculpt.Unit3(scenecore1.MulMat3Vec(nm, wn))
					}
				}
			}
			m.Normals[i] = math3d.Vec3{X: float32(ln[0]), Y: float32(ln[1]), Z: float32(ln[2])}
		}
		m.Tangents = nil
	}

	rep := BakeCageReport{
		Parts:          len(parts),
		Vertices:       totalVerts,
		WeldedVertices: nWelded,
		MinOffset:      minOff,
		MaxOffset:      maxOff,
		MeanOffset:     sumOff / float64(totalVerts),
		LODVertices:    extrudeCageLODs(parts, lowTris, lowTriMeta, weldedNorm, offsets, lowJMs),
	}

	// When a high-poly mesh is provided, measure what percentage of its vertices are enclosed by the cage.
	if opts.High != nil && len(highVerts) > 0 {
		pct := measureCageEnclosurePct(parts, cageWPos, vertToWelded, weldedNorm, highVerts)
		rep.EnclosedHighVertsPct = &pct
	}

	return rep, nil
}

// extractCageHighPoly extracts world-space triangles, unit face normals, and vertex positions from high.
func extractCageHighPoly(high *scenemodel.Built) (tris [][3][3]float64, faceNs [][3]float64, verts [][3]float64, err error) {
	highJMs := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range high.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 {
				continue
			}
			pl := NewBakePlacement(d, p, highJMs)
			detNeg := Mat4LinearDet(pl.World) < 0
			wp := make([][3]float64, nVerts)
			for i, vp := range p.Mesh.Positions {
				w := pl.At(i).TransformPoint(vp)
				v := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				wp[i] = v
				verts = append(verts, v)
			}
			nTris := nVerts / 3
			indexed := len(p.Mesh.Indices) >= 3
			if indexed {
				nTris = len(p.Mesh.Indices) / 3
			}
			for t := range nTris {
				var idx [3]int
				if indexed {
					idx = [3]int{int(p.Mesh.Indices[3*t]), int(p.Mesh.Indices[3*t+1]), int(p.Mesh.Indices[3*t+2])}
				} else {
					idx = [3]int{3 * t, 3*t + 1, 3*t + 2}
				}
				if idx[0] >= nVerts || idx[1] >= nVerts || idx[2] >= nVerts {
					continue
				}
				p0, p1, p2 := wp[idx[0]], wp[idx[1]], wp[idx[2]]
				fn := scenecore3.Cross3(scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0))
				if detNeg {
					fn = scenesculpt.Scale3(fn, -1)
				}
				if scenecore3.Dot3(fn, fn) < 1e-24 {
					continue
				}
				tris = append(tris, [3][3]float64{p0, p1, p2})
				faceNs = append(faceNs, scenesculpt.Unit3(fn))
			}
		}
	}
	if len(tris) == 0 {
		return nil, nil, nil, errors.New("cage: high-poly scene has no visible triangles")
	}
	return tris, faceNs, verts, nil
}

// measureCageEnclosurePct computes the percentage of highVerts that lie on the inward side of
// the generated cage surface (works for both closed and open meshes).
func measureCageEnclosurePct(
	parts []cagePartRef,
	cageWPos [][][3]float64,
	vertToWelded [][]int,
	weldedNorm [][3]float64,
	highVerts [][3]float64,
) float64 {
	var cageTris [][3][3]float64
	var cageMeta []cageTriMeta
	for mi, pr := range parts {
		m := &pr.part.Mesh
		nVerts := len(m.Positions)
		cwp := cageWPos[mi]
		v2w := vertToWelded[mi]
		nTris := nVerts / 3
		indexed := len(m.Indices) >= 3
		if indexed {
			nTris = len(m.Indices) / 3
		}
		for t := range nTris {
			var idx [3]int
			if indexed {
				idx = [3]int{int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])}
			} else {
				idx = [3]int{3 * t, 3*t + 1, 3*t + 2}
			}
			if idx[0] >= nVerts || idx[1] >= nVerts || idx[2] >= nVerts {
				continue
			}
			p0, p1, p2 := cwp[idx[0]], cwp[idx[1]], cwp[idx[2]]
			fn := scenecore3.Cross3(scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0))
			if pr.detNeg {
				fn = scenesculpt.Scale3(fn, -1)
			}
			if scenecore3.Dot3(fn, fn) < 1e-24 {
				continue
			}
			cageTris = append(cageTris, [3][3]float64{p0, p1, p2})
			cageMeta = append(cageMeta, cageTriMeta{
				wids:  [3]int{v2w[idx[0]], v2w[idx[1]], v2w[idx[2]]},
				faceN: scenesculpt.Unit3(fn),
			})
		}
	}
	if len(cageTris) == 0 || len(highVerts) == 0 {
		return 0
	}
	cageBVH := scenecore8.NewSurfaceBVH(cageTris)
	enclosed := 0
	for _, hp := range highVerts {
		ti, _ := cageBVH.Closest(hp, nil)
		if ti < 0 {
			continue
		}
		tri := &cageTris[ti]
		meta := &cageMeta[ti]
		q, u, v := scenecore4.ClosestPointOnTri(hp, tri[0], tri[1], tri[2])
		b0, b1, b2 := 1-u-v, u, v
		var nOut [3]float64
		if b0 > 1e-6 && b1 > 1e-6 && b2 > 1e-6 {
			nOut = meta.faceN
		} else {
			nQ := scenecore1.Add3(
				scenesculpt.Scale3(weldedNorm[meta.wids[0]], b0),
				scenecore1.Add3(scenesculpt.Scale3(weldedNorm[meta.wids[1]], b1), scenesculpt.Scale3(weldedNorm[meta.wids[2]], b2)),
			)
			if scenecore3.Dot3(nQ, nQ) > 1e-24 {
				nOut = scenesculpt.Unit3(nQ)
			} else {
				nOut = meta.faceN
			}
		}
		if scenecore3.Dot3(scenecore3.Sub3(hp, q), nOut) <= 1e-5 {
			enclosed++
		}
	}
	return 100.0 * float64(enclosed) / float64(len(highVerts))
}

// extrudeCageLODs moves every vertex of the parts' coarser detail levels by the cage of the finest level: the offset and normal interpolated at the closest point of the finest level's surface, so each level's cage matches the finest one wherever they share a surface. It returns the number of level vertices moved.
func extrudeCageLODs(parts []cagePartRef, lowTris [][3][3]float64, lowTriMeta []cageTriMeta, weldedNorm [][3]float64, offsets []float64, jms map[*scenemodel.Skin][]math3d.Mat4) int {
	hasLODs := false
	for _, pr := range parts {
		if len(pr.part.LODs) > 0 {
			hasLODs = true
			break
		}
	}
	if !hasLODs || len(lowTris) == 0 {
		return 0
	}
	lowBVH := scenecore8.NewSurfaceBVH(lowTris)
	moved := 0
	for _, pr := range parts {
		for li := range pr.part.LODs {
			lod := &pr.part.LODs[li]
			m := &lod.Mesh
			if len(m.Positions) == 0 {
				continue
			}
			lp := scenemodel.Part{Mesh: lod.Mesh, Skin: lod.Skin}
			pl := NewBakePlacement(pr.d, &lp, jms)
			m.Normals = make([]math3d.Vec3, len(m.Positions))
			for i, vp := range m.Positions {
				wm := pl.At(i)
				wp3 := wm.TransformPoint(vp)
				wp := [3]float64{float64(wp3.X), float64(wp3.Y), float64(wp3.Z)}
				n := [3]float64{0, 1, 0}
				off := 0.0
				if ti, _ := lowBVH.Closest(wp, nil); ti >= 0 {
					tri := &lowTris[ti]
					meta := &lowTriMeta[ti]
					_, u, v := scenecore4.ClosestPointOnTri(wp, tri[0], tri[1], tri[2])
					bw := [3]float64{1 - u - v, u, v}
					var acc [3]float64
					for k := range 3 {
						acc = scenecore1.Add3(acc, scenesculpt.Scale3(weldedNorm[meta.wids[k]], bw[k]))
						off += offsets[meta.wids[k]] * bw[k]
					}
					if scenecore3.Dot3(acc, acc) > 1e-24 {
						n = scenesculpt.Unit3(acc)
					} else {
						n = meta.faceN
					}
				}
				cw := scenecore1.Add3(wp, scenesculpt.Scale3(n, off))
				ln := n
				if inv, ok := wm.Inverse(); ok {
					m.Positions[i] = inv.TransformPoint(math3d.Vec3{X: float32(cw[0]), Y: float32(cw[1]), Z: float32(cw[2])})
					if nm, okN := scenecore1.WorldNormalMatrix(inv); okN {
						ln = scenesculpt.Unit3(scenecore1.MulMat3Vec(nm, n))
					}
				} else {
					m.Positions[i] = math3d.Vec3{
						X: float32(float64(vp.X) + n[0]*off),
						Y: float32(float64(vp.Y) + n[1]*off),
						Z: float32(float64(vp.Z) + n[2]*off),
					}
				}
				m.Normals[i] = math3d.Vec3{X: float32(ln[0]), Y: float32(ln[1]), Z: float32(ln[2])}
			}
			m.Tangents = nil
			moved += len(m.Positions)
		}
	}
	return moved
}
