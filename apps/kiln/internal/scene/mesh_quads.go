package scene

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

const (
	// DefaultQuadMaxAngleDeg is the default maximum dihedral angle in degrees for Blender-style Tris-to-Quads pairing (matches Blender Alt+J default of 40°).
	DefaultQuadMaxAngleDeg = 40.0
	// SliverAspectThreshold is the maximum edge-to-altitude aspect ratio above which a triangle is flagged as a sliver.
	SliverAspectThreshold = 10.0
	// SliverMinAngleDeg is the minimum interior angle in degrees below which a triangle is flagged as a sliver.
	SliverMinAngleDeg = 5.0
	// VertexCacheSize is the 16-entry FIFO GPU post-transform vertex cache size used for ACMR.
	VertexCacheSize = 16
)

// MeshEdge identifies an undirected edge between two welded vertex indices (A < B).
type MeshEdge struct {
	A, B int
}

func makeMeshEdge(u, v int) MeshEdge {
	if u < v {
		return MeshEdge{A: u, B: v}
	}
	return MeshEdge{A: v, B: u}
}

// QuadPairingResult holds the result of Blender-style greedy Tris-to-Quads pairing.
type QuadPairingResult struct {
	Quads           int
	RemainingTris   int
	QuadCoverage    float64
	PairedDiagonals map[MeshEdge]struct{}
	// HiddenTriEdges has one bitmask per input triangle: bit 0 hides edge (v0,v1), bit 1 hides (v1,v2), bit 2 hides (v2,v0).
	HiddenTriEdges []uint8
}

// GameTopologyInfo holds game-mesh topology quality metrics for an object or mesh.
type GameTopologyInfo struct {
	Quads            int     `json:"quads"`
	RemainingTris    int     `json:"remainingTris"`
	QuadRatio        float64 `json:"quadRatio"`
	NonManifoldEdges int     `json:"nonManifoldEdges"`
	BoundaryEdges    int     `json:"boundaryEdges"`
	HighValencePoles int     `json:"highValencePoles"`
	SliverTriangles  int     `json:"sliverTriangles"`
	ACMR             float64 `json:"acmr"`
}

// PairTrisToQuads greedily pairs adjacent triangles sharing an interior manifold edge into convex quads sorted by smallest dihedral angle (with quad shape quality tie-breaking for coplanar faces), rejecting UV seams, sharp normal splits, inconsistent winding and non-convex pairs.
func PairTrisToQuads(m render3d.Mesh, maxAngleDeg float64) QuadPairingResult {
	return pairTrisToQuadsParts([]render3d.Mesh{m}, maxAngleDeg)
}

// AuditGameTopology computes game-mesh health metrics (quad coverage, manifoldness, high-valence poles, sliver triangles and 16-entry FIFO post-transform vertex cache ACMR) for m.
func AuditGameTopology(m render3d.Mesh) GameTopologyInfo {
	return auditGameTopologyParts([]render3d.Mesh{m})
}

func pairTrisToQuadsParts(parts []render3d.Mesh, maxAngleDeg float64) QuadPairingResult {
	if maxAngleDeg < 0 {
		maxAngleDeg = 0
	}
	// Small epsilon in degrees keeps exact coplanar float32 triangles eligible when maxAngleDeg == 0.
	maxAngleRad := (maxAngleDeg + 1e-3) * math.Pi / 180.0
	cosMaxNormal := math.Cos(maxAngleRad)

	type triRec struct {
		partIdx int
		origIdx int
		raw     [3]int
		weld    [3]int
		normal  [3]float64
	}
	type edgeUse struct {
		tri       int
		localEdge int
		directed  bool // true when weld[localEdge] < weld[(localEdge+1)%3]
	}

	verts := make(map[quantVert]int)
	var pos [][3]float64
	intern := func(p math3d.Vec3) int {
		k := quantizeWorld(p)
		if idx, ok := verts[k]; ok {
			return idx
		}
		idx := len(verts)
		verts[k] = idx
		pos = append(pos, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
		return idx
	}

	totalRawTris := 0
	partOffsets := make([]int, len(parts))
	for pi, m := range parts {
		partOffsets[pi] = totalRawTris
		if len(m.Positions) < 3 {
			continue
		}
		if len(m.Indices) >= 3 {
			totalRawTris += len(m.Indices) / 3
		} else {
			totalRawTris += len(m.Positions) / 3
		}
	}
	hidden := make([]uint8, totalRawTris)

	var tris []triRec
	edgeMap := make(map[MeshEdge][]edgeUse)

	for pi, m := range parts {
		if len(m.Positions) < 3 {
			continue
		}
		indexed := len(m.Indices) >= 3
		triCount := len(m.Positions) / 3
		if indexed {
			triCount = len(m.Indices) / 3
		}
		for ti := range triCount {
			var r0, r1, r2 int
			if indexed {
				r0, r1, r2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
			} else {
				r0, r1, r2 = ti*3, ti*3+1, ti*3+2
			}
			if r0 >= len(m.Positions) || r1 >= len(m.Positions) || r2 >= len(m.Positions) {
				continue
			}
			v0, v1, v2 := intern(m.Positions[r0]), intern(m.Positions[r1]), intern(m.Positions[r2])
			if v0 == v1 || v1 == v2 || v2 == v0 {
				continue
			}
			e1 := qSub3(pos[v1], pos[v0])
			e2 := qSub3(pos[v2], pos[v0])
			cr := qCross3(e1, e2)
			nLen := qLen3(cr)
			if nLen <= 1e-12 {
				continue
			}
			n := [3]float64{cr[0] / nLen, cr[1] / nLen, cr[2] / nLen}
			tIdx := len(tris)
			tris = append(tris, triRec{
				partIdx: pi,
				origIdx: partOffsets[pi] + ti,
				raw:     [3]int{r0, r1, r2},
				weld:    [3]int{v0, v1, v2},
				normal:  n,
			})
			wv := [3]int{v0, v1, v2}
			for e := range 3 {
				a, b := wv[e], wv[(e+1)%3]
				me := makeMeshEdge(a, b)
				edgeMap[me] = append(edgeMap[me], edgeUse{
					tri:       tIdx,
					localEdge: e,
					directed:  a < b,
				})
			}
		}
	}

	type candidate struct {
		edge     MeshEdge
		triA     int
		triB     int
		edgeA    int
		edgeB    int
		dihedral float64
		shapeErr float64
	}
	var cands []candidate

	for edge, uses := range edgeMap {
		// Only interior manifold edges shared by exactly two triangles can form a quad.
		if len(uses) != 2 {
			continue
		}
		u0, u1 := uses[0], uses[1]
		// Consistently oriented neighbors traverse the shared edge in opposite directions.
		if u0.directed == u1.directed {
			continue
		}
		tA, tB := tris[u0.tri], tris[u1.tri]
		dot := clamp64(qDot3(tA.normal, tB.normal), -1, 1)
		dihedral := math.Acos(dot)
		if dihedral > maxAngleRad {
			continue
		}

		eA, eB := u0.localEdge, u1.localEdge
		su := tA.weld[eA]
		sv := tA.weld[(eA+1)%3]
		oppA := tA.weld[(eA+2)%3]
		oppB := tB.weld[(eB+2)%3]
		if oppA == oppB {
			continue
		}

		// Reject UV seams and sharp vertex-normal splits across the shared edge.
		mA, mB := parts[tA.partIdx], parts[tB.partIdx]
		rawAu, rawAv := tA.raw[eA], tA.raw[(eA+1)%3]
		rawBv, rawBu := tB.raw[eB], tB.raw[(eB+1)%3]

		if len(mA.UVs) == len(mA.Positions) && len(mB.UVs) == len(mB.Positions) {
			if uvDistSq(mA.UVs[rawAu], mB.UVs[rawBu]) > 1e-8 || uvDistSq(mA.UVs[rawAv], mB.UVs[rawBv]) > 1e-8 {
				continue
			}
		}
		if len(mA.Normals) == len(mA.Positions) && len(mB.Normals) == len(mB.Positions) {
			if normDot(mA.Normals[rawAu], mB.Normals[rawBu]) < cosMaxNormal || normDot(mA.Normals[rawAv], mB.Normals[rawBv]) < cosMaxNormal {
				continue
			}
		}

		// Verify strict convexity of quad (su -> oppB -> sv -> oppA) and measure deviation from 90-degree corners.
		nSum := qAdd3(tA.normal, tB.normal)
		nSumLen := qLen3(nSum)
		if nSumLen <= 1e-12 {
			continue
		}
		nQuad := [3]float64{nSum[0] / nSumLen, nSum[1] / nSumLen, nSum[2] / nSumLen}
		q := [4][3]float64{pos[su], pos[oppB], pos[sv], pos[oppA]}
		convex := true
		shapeErr := 0.0
		for i := range 4 {
			prev := qSub3(q[i], q[(i+3)%4])
			next := qSub3(q[(i+1)%4], q[i])
			lp, ln := qLen3(prev), qLen3(next)
			if lp <= 1e-12 || ln <= 1e-12 {
				convex = false
				break
			}
			cr := qCross3(prev, next)
			if qDot3(cr, nQuad)/(lp*ln) <= 1e-4 {
				convex = false
				break
			}
			eIn := [3]float64{-prev[0], -prev[1], -prev[2]}
			angle := math.Atan2(qLen3(qCross3(eIn, next)), qDot3(eIn, next))
			shapeErr += math.Abs(angle - math.Pi/2)
		}
		if !convex {
			continue
		}

		t0, t1, le0, le1 := u0.tri, u1.tri, eA, eB
		if t1 < t0 {
			t0, t1, le0, le1 = t1, t0, le1, le0
		}
		cands = append(cands, candidate{
			edge:     edge,
			triA:     t0,
			triB:     t1,
			edgeA:    le0,
			edgeB:    le1,
			dihedral: dihedral,
			shapeErr: shapeErr,
		})
	}

	slices.SortFunc(cands, func(a, b candidate) int {
		if math.Abs(a.dihedral-b.dihedral) > 1e-6 {
			return cmp.Compare(a.dihedral, b.dihedral)
		}
		if math.Abs(a.shapeErr-b.shapeErr) > 1e-6 {
			return cmp.Compare(a.shapeErr, b.shapeErr)
		}
		if a.triA != b.triA {
			return cmp.Compare(a.triA, b.triA)
		}
		return cmp.Compare(a.triB, b.triB)
	})

	used := make([]bool, len(tris))
	diags := make(map[MeshEdge]struct{})
	quads := 0
	for _, c := range cands {
		if used[c.triA] || used[c.triB] {
			continue
		}
		used[c.triA] = true
		used[c.triB] = true
		quads++
		diags[c.edge] = struct{}{}
		hidden[tris[c.triA].origIdx] |= 1 << c.edgeA
		hidden[tris[c.triB].origIdx] |= 1 << c.edgeB
	}

	validTris := len(tris)
	remaining := validTris - 2*quads
	coverage := 0.0
	if validTris > 0 {
		coverage = float64(2*quads) / float64(validTris)
	}
	return QuadPairingResult{
		Quads:           quads,
		RemainingTris:   remaining,
		QuadCoverage:    coverage,
		PairedDiagonals: diags,
		HiddenTriEdges:  hidden,
	}
}

func auditGameTopologyParts(parts []render3d.Mesh) GameTopologyInfo {
	pairing := pairTrisToQuadsParts(parts, DefaultQuadMaxAngleDeg)

	verts := make(map[quantVert]int)
	var pos [][3]float64
	intern := func(p math3d.Vec3) int {
		k := quantizeWorld(p)
		if idx, ok := verts[k]; ok {
			return idx
		}
		idx := len(verts)
		verts[k] = idx
		pos = append(pos, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
		return idx
	}

	edges := make(map[MeshEdge]int)
	slivers := 0
	totalCacheMisses := 0
	totalCacheTris := 0

	for _, m := range parts {
		if len(m.Positions) < 3 {
			continue
		}
		indexed := len(m.Indices) >= 3
		triCount := len(m.Positions) / 3
		if indexed {
			triCount = len(m.Indices) / 3
		}

		// 16-entry FIFO post-transform vertex cache per draw-call part.
		var fifo [VertexCacheSize]uint32
		fifoCount := 0
		fifoHead := 0
		cacheAccess := func(idx uint32) {
			for k := range fifoCount {
				if fifo[k] == idx {
					return
				}
			}
			totalCacheMisses++
			if fifoCount < VertexCacheSize {
				fifo[fifoCount] = idx
				fifoCount++
			} else {
				fifo[fifoHead] = idx
				fifoHead = (fifoHead + 1) % VertexCacheSize
			}
		}

		for ti := range triCount {
			var r0, r1, r2 int
			if indexed {
				r0, r1, r2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
			} else {
				r0, r1, r2 = ti*3, ti*3+1, ti*3+2
			}
			if r0 >= len(m.Positions) || r1 >= len(m.Positions) || r2 >= len(m.Positions) {
				continue
			}

			cacheAccess(uint32(r0))
			cacheAccess(uint32(r1))
			cacheAccess(uint32(r2))
			totalCacheTris++

			v0, v1, v2 := intern(m.Positions[r0]), intern(m.Positions[r1]), intern(m.Positions[r2])
			if v0 == v1 || v1 == v2 || v2 == v0 {
				continue
			}
			edges[makeMeshEdge(v0, v1)]++
			edges[makeMeshEdge(v1, v2)]++
			edges[makeMeshEdge(v2, v0)]++

			if isSliverTriangle(pos[v0], pos[v1], pos[v2]) {
				slivers++
			}
		}
	}

	boundary, nonManifold := 0, 0
	valence := make([]int, len(pos))
	for e, cnt := range edges {
		if cnt == 1 {
			boundary++
		} else if cnt > 2 {
			nonManifold++
		}
		// Exclude paired interior quad diagonals when counting quad-dominant vertex valence.
		if _, isDiag := pairing.PairedDiagonals[e]; !isDiag {
			valence[e.A]++
			valence[e.B]++
		}
	}

	highValence := 0
	for _, val := range valence {
		if val >= 6 {
			highValence++
		}
	}

	acmr := 0.0
	if totalCacheTris > 0 {
		acmr = float64(totalCacheMisses) / float64(totalCacheTris)
	}

	return GameTopologyInfo{
		Quads:            pairing.Quads,
		RemainingTris:    pairing.RemainingTris,
		QuadRatio:        round4Topo(pairing.QuadCoverage),
		NonManifoldEdges: nonManifold,
		BoundaryEdges:    boundary,
		HighValencePoles: highValence,
		SliverTriangles:  slivers,
		ACMR:             round4Topo(acmr),
	}
}

// isSliverTriangle reports whether triangle (a, b, c) has aspect ratio > SliverAspectThreshold or minimum interior angle < SliverMinAngleDeg.
func isSliverTriangle(a, b, c [3]float64) bool {
	ab := qSub3(b, a)
	bc := qSub3(c, b)
	ca := qSub3(a, c)
	lab, lbc, lca := qLen3(ab), qLen3(bc), qLen3(ca)
	maxEdge := math.Max(lab, math.Max(lbc, lca))
	if maxEdge <= 1e-12 {
		return true
	}
	area2 := qLen3(qCross3(ab, qSub3(c, a))) // 2 * area
	if area2 <= 1e-12 {
		return true
	}
	// aspect = maxEdge / minAltitude = maxEdge^2 / (2 * area)
	if (maxEdge*maxEdge)/area2 > SliverAspectThreshold {
		return true
	}
	ac := qSub3(c, a)
	ba := qSub3(a, b)
	cb := qSub3(b, c)
	angA := math.Atan2(qLen3(qCross3(ab, ac)), qDot3(ab, ac))
	angB := math.Atan2(qLen3(qCross3(bc, ba)), qDot3(bc, ba))
	angC := math.Atan2(qLen3(qCross3(ca, cb)), qDot3(ca, cb))
	minAngleDeg := math.Min(angA, math.Min(angB, angC)) * 180.0 / math.Pi
	return minAngleDeg < SliverMinAngleDeg
}

func qAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func qSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func qDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func qCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func qLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func clamp64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func uvDistSq(a, b math3d.Vec2) float64 {
	du := float64(a.X) - float64(b.X)
	dv := float64(a.Y) - float64(b.Y)
	return du*du + dv*dv
}

func normDot(a, b math3d.Vec3) float64 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	la := math.Sqrt(ax*ax + ay*ay + az*az)
	lb := math.Sqrt(bx*bx + by*by + bz*bz)
	if la <= 1e-12 || lb <= 1e-12 {
		return 1
	}
	return (ax*bx + ay*by + az*bz) / (la * lb)
}
