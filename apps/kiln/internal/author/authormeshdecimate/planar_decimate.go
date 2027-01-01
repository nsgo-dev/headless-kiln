package authormeshdecimate

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultPlanarAngleDeg is the default dihedral angle limit in degrees for merging coplanar faces.
	DefaultPlanarAngleDeg = 5.0
	// DefaultPlanarCollinearAngleDeg is the default turning-angle limit in degrees for dissolving collinear boundary vertices.
	DefaultPlanarCollinearAngleDeg = 1.0

	pdecPosQuantScale = 1e5 // 1e-5 m spatial quantization for manifold edge matching
	PdecMinArea       = 1e-12
	pdecUVMatchEpsSq  = 1e-8 // (1e-4)^2 UV continuity tolerance
)

// PlanarDecimateOptions configures PlanarDecimateMesh and PlanarDecimateBuilt.
type PlanarDecimateOptions struct {
	// AngleDeg is the maximum dihedral angle in degrees (0..180) between coplanar triangles in a region.
	AngleDeg float64
	// CollinearAngleDeg is the maximum boundary turning angle in degrees (0..180) for dissolving collinear boundary vertices.
	// When 0, defaults to DefaultPlanarCollinearAngleDeg.
	CollinearAngleDeg float64
	// DelimitUV preserves UV seams and non-linear UV boundaries when merging planar faces and simplifying loops.
	DelimitUV bool
	// RecalcNormals recomputes area-weighted vertex normals after decimation.
	RecalcNormals bool
}

// PlanarDecimateReport summarizes planar face dissolution and retriangulation results.
type PlanarDecimateReport struct {
	Parts             int     `json:"parts"`
	AngleDeg          float64 `json:"angleDeg"`
	DelimitUV         bool    `json:"delimitUV"`
	VerticesBefore    int     `json:"verticesBefore"`
	VerticesAfter     int     `json:"verticesAfter"`
	TrianglesBefore   int     `json:"trianglesBefore"`
	TrianglesAfter    int     `json:"trianglesAfter"`
	ReductionPct      float64 `json:"reductionPct"`
	PlanarRegions     int     `json:"planarRegions"`
	RegionsSimplified int     `json:"regionsSimplified"`
	RegionsSkipped    int     `json:"regionsSkipped"`
}

func (o *PlanarDecimateOptions) Normalize() error {
	if math.IsNaN(o.AngleDeg) || math.IsInf(o.AngleDeg, 0) || o.AngleDeg < 0 || o.AngleDeg > 180 {
		return fmt.Errorf("planar: angle must be in [0, 180], got %v", o.AngleDeg)
	}
	if math.IsNaN(o.CollinearAngleDeg) || math.IsInf(o.CollinearAngleDeg, 0) || o.CollinearAngleDeg < 0 || o.CollinearAngleDeg > 180 {
		return fmt.Errorf("planar: collinear-angle must be in [0, 180], got %v", o.CollinearAngleDeg)
	}
	if o.CollinearAngleDeg == 0 {
		o.CollinearAngleDeg = DefaultPlanarCollinearAngleDeg
	}
	return nil
}

// PlanarDecimateMesh dissolves coplanar interior edges and collinear boundary vertices on a single mesh.
func PlanarDecimateMesh(m render3d.Mesh, opts PlanarDecimateOptions) (render3d.Mesh, PlanarDecimateReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, PlanarDecimateReport{}, err
	}
	sm := authorseamrepair.NewSeamMesh(m, nil, nil)
	rep := pdecSeamMesh(&sm, opts)
	rep.Parts = 1
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// PlanarDecimateBuilt applies planar decimation to every visible drawable part of b in place.
func PlanarDecimateBuilt(b *scenemodel.Built, opts PlanarDecimateOptions) (PlanarDecimateReport, error) {
	if b == nil {
		return PlanarDecimateReport{}, errors.New("planar: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return PlanarDecimateReport{}, err
	}
	total := PlanarDecimateReport{
		AngleDeg:  opts.AngleDeg,
		DelimitUV: opts.DelimitUV,
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			rep := pdecSeamMesh(&sm, opts)
			p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()

			total.Parts++
			total.VerticesBefore += rep.VerticesBefore
			total.VerticesAfter += rep.VerticesAfter
			total.TrianglesBefore += rep.TrianglesBefore
			total.TrianglesAfter += rep.TrianglesAfter
			total.PlanarRegions += rep.PlanarRegions
			total.RegionsSimplified += rep.RegionsSimplified
			total.RegionsSkipped += rep.RegionsSkipped
		}
	}
	if total.TrianglesBefore > 0 {
		total.ReductionPct = float64(total.TrianglesBefore-total.TrianglesAfter) / float64(total.TrianglesBefore) * 100.0
	}
	return total, nil
}

type PdecPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type PdecUndirectedEdge struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type pdecHalfEdge struct {
	triIdx int
	fromP  int
	toP    int
	fromV  uint32
	toV    uint32
}

type pdecAdjEdge struct {
	neighbor int
}

type pdecDirEdge struct {
	fromP int
	toP   int
}

func PdecQuantizePos(p math3d.Vec3) PdecPosKey {
	return PdecPosKey{
		X: int64(math.Round(float64(p.X) * pdecPosQuantScale)),
		Y: int64(math.Round(float64(p.Y) * pdecPosQuantScale)),
		Z: int64(math.Round(float64(p.Z) * pdecPosQuantScale)),
	}
}

func PdecMakeUndirected(a, b int) PdecUndirectedEdge {
	if a < b {
		return PdecUndirectedEdge{A: a, B: b}
	}
	return PdecUndirectedEdge{A: b, B: a}
}

func pdecSeamMesh(sm *authormeshchair.SeamMesh, opts PlanarDecimateOptions) PlanarDecimateReport {
	rep := PlanarDecimateReport{
		AngleDeg:        opts.AngleDeg,
		DelimitUV:       opts.DelimitUV,
		VerticesBefore:  len(sm.Positions),
		TrianglesBefore: len(sm.Tris),
	}
	if len(sm.Positions) == 0 || len(sm.Tris) == 0 {
		rep.VerticesAfter = rep.VerticesBefore
		rep.TrianglesAfter = rep.TrianglesBefore
		return rep
	}

	// Assign each vertex a deterministic spatial position ID so manifold edges match even across split vertices.
	posID := make([]int, len(sm.Positions))
	posMap := make(map[PdecPosKey]int, len(sm.Positions))
	nextPosID := 0
	for i, p := range sm.Positions {
		k := PdecQuantizePos(p)
		id, ok := posMap[k]
		if !ok {
			id = nextPosID
			posMap[k] = id
			nextPosID++
		}
		posID[i] = id
	}

	numTris := len(sm.Tris)
	triNormals := make([][3]float64, numTris)
	triAreas := make([]float64, numTris)
	triValid := make([]bool, numTris)

	edgeMap := make(map[PdecUndirectedEdge][]pdecHalfEdge, numTris*2)
	edgeOrder := make([]PdecUndirectedEdge, 0, numTris*2)

	for ti, t := range sm.Tris {
		if int(t[0]) >= len(sm.Positions) || int(t[1]) >= len(sm.Positions) || int(t[2]) >= len(sm.Positions) {
			continue
		}
		p0, p1, p2 := posID[t[0]], posID[t[1]], posID[t[2]]
		if p0 == p1 || p1 == p2 || p2 == p0 {
			continue
		}
		n, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= PdecMinArea {
			continue
		}
		triNormals[ti] = n
		triAreas[ti] = area
		triValid[ti] = true

		ps := [3]int{p0, p1, p2}
		for k := range 3 {
			kn := (k + 1) % 3
			ue := PdecMakeUndirected(ps[k], ps[kn])
			if _, exists := edgeMap[ue]; !exists {
				edgeOrder = append(edgeOrder, ue)
			}
			edgeMap[ue] = append(edgeMap[ue], pdecHalfEdge{
				triIdx: ti,
				fromP:  ps[k],
				toP:    ps[kn],
				fromV:  t[k],
				toV:    t[kn],
			})
		}
	}

	cosAngle := math.Cos(opts.AngleDeg * math.Pi / 180.0)
	cosCollinear := math.Cos(opts.CollinearAngleDeg * math.Pi / 180.0)
	hasUV := len(sm.Uvs) == len(sm.Positions)
	hasUV2 := len(sm.Uv2s) == len(sm.Positions)

	// Build deterministic manifold coplanar adjacency between triangles.
	adj := make([][]pdecAdjEdge, numTris)
	for _, ue := range edgeOrder {
		hes := edgeMap[ue]
		if len(hes) != 2 {
			continue
		}
		h0, h1 := hes[0], hes[1]
		if h0.triIdx == h1.triIdx {
			continue
		}
		// Require opposite half-edge directions for consistent manifold winding.
		if h0.fromP != h1.toP || h0.toP != h1.fromP {
			continue
		}
		if PdecDot3(triNormals[h0.triIdx], triNormals[h1.triIdx]) < cosAngle {
			continue
		}
		if opts.DelimitUV {
			if hasUV {
				if pdecUVDistSq(sm.Uvs[h0.fromV], sm.Uvs[h1.toV]) > pdecUVMatchEpsSq ||
					pdecUVDistSq(sm.Uvs[h0.toV], sm.Uvs[h1.fromV]) > pdecUVMatchEpsSq {
					continue
				}
			}
			if hasUV2 {
				if pdecUVDistSq(sm.Uv2s[h0.fromV], sm.Uv2s[h1.toV]) > pdecUVMatchEpsSq ||
					pdecUVDistSq(sm.Uv2s[h0.toV], sm.Uv2s[h1.fromV]) > pdecUVMatchEpsSq {
					continue
				}
			}
		}
		adj[h0.triIdx] = append(adj[h0.triIdx], pdecAdjEdge{neighbor: h1.triIdx})
		adj[h1.triIdx] = append(adj[h1.triIdx], pdecAdjEdge{neighbor: h0.triIdx})
	}
	for ti := range adj {
		slices.SortFunc(adj[ti], func(a, b pdecAdjEdge) int {
			return a.neighbor - b.neighbor
		})
	}

	// Flood-fill planar regions deterministically by ascending triangle index.
	visited := make([]bool, numTris)
	outTris := make([][3]uint32, 0, numTris)
	of := meshfaces.Of(sm.Faces, numTris)
	var cuts []meshfaces.Cut
	keep := func(ti int) {
		outTris = append(outTris, sm.Tris[ti])
		if of != nil {
			cuts = append(cuts, meshfaces.Cut{Tri: sm.Tris[ti], Face: of[ti], Piece: ti})
		}
	}
	queue := make([]int, 0, 64)

	for seed := range numTris {
		if visited[seed] {
			continue
		}
		visited[seed] = true
		if !triValid[seed] {
			keep(seed)
			continue
		}

		queue = queue[:0]
		queue = append(queue, seed)
		region := []int{seed}
		seedNormal := triNormals[seed]
		sumN := [3]float64{
			seedNormal[0] * triAreas[seed],
			seedNormal[1] * triAreas[seed],
			seedNormal[2] * triAreas[seed],
		}

		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			for _, ae := range adj[cur] {
				nb := ae.neighbor
				if visited[nb] {
					continue
				}
				// Guard against cumulative normal drift across curved surfaces.
				avgN, ok := PdecNormalize3(sumN)
				if !ok {
					avgN = seedNormal
				}
				if PdecDot3(triNormals[nb], seedNormal) < cosAngle || PdecDot3(triNormals[nb], avgN) < cosAngle {
					continue
				}
				visited[nb] = true
				queue = append(queue, nb)
				region = append(region, nb)
				sumN[0] += triNormals[nb][0] * triAreas[nb]
				sumN[1] += triNormals[nb][1] * triAreas[nb]
				sumN[2] += triNormals[nb][2] * triAreas[nb]
			}
		}

		if len(region) < 2 {
			keep(seed)
			continue
		}

		rep.PlanarRegions++
		slices.Sort(region)

		avgN, ok := PdecNormalize3(sumN)
		if !ok {
			rep.RegionsSkipped++
			for _, ti := range region {
				keep(ti)
			}
			continue
		}

		simplified, ok := pdecSimplifyRegion(sm, posID, region, avgN, cosCollinear, opts.DelimitUV)
		if !ok || len(simplified) >= len(region) {
			rep.RegionsSkipped++
			for _, ti := range region {
				keep(ti)
			}
			continue
		}

		rep.RegionsSimplified++
		outTris = append(outTris, simplified...)
		for _, t := range simplified {
			cuts = append(cuts, meshfaces.Cut{Tri: t, Face: -1, Piece: region[0]})
		}
	}

	sm.Tris = outTris
	if of != nil {
		sm.Tris, sm.Faces, _ = meshfaces.Rejoin(cuts, sm.Positions, nil)
	}
	authormeshchair.CompactLooseVertices(sm)
	if opts.RecalcNormals {
		authorseamrepair.RecomputeSmoothNormals(sm)
	}
	PdecRefreshTangents(sm)

	rep.VerticesAfter = len(sm.Positions)
	rep.TrianglesAfter = len(sm.Tris)
	if rep.TrianglesBefore > 0 {
		rep.ReductionPct = float64(rep.TrianglesBefore-rep.TrianglesAfter) / float64(rep.TrianglesBefore) * 100.0
	}
	return rep
}

func pdecSimplifyRegion(
	sm *authormeshchair.SeamMesh,
	posID []int,
	region []int,
	avgN [3]float64,
	cosCollinear float64,
	delimitUV bool,
) ([][3]uint32, bool) {
	loop, ok := pdecExtractSingleBoundaryLoop(sm, posID, region)
	if !ok || len(loop) < 3 {
		return nil, false
	}

	simplified := pdecSimplifyBoundaryLoop(sm, loop, cosCollinear, delimitUV)
	if len(simplified) < 3 {
		return nil, false
	}

	// Build orthonormal 2D basis (U, V) on the region's best-fit plane such that U x V = avgN.
	basisU, basisV := PdecPlaneBasis(avgN)
	origin := sm.Positions[simplified[0]]
	pts2D := make([][2]float64, len(simplified))
	for i, vi := range simplified {
		p := sm.Positions[vi]
		dx := float64(p.X) - float64(origin.X)
		dy := float64(p.Y) - float64(origin.Y)
		dz := float64(p.Z) - float64(origin.Z)
		pts2D[i] = [2]float64{
			dx*basisU[0] + dy*basisU[1] + dz*basisU[2],
			dx*basisV[0] + dy*basisV[1] + dz*basisV[2],
		}
	}

	signedArea := PdecSignedArea2D(pts2D)
	if signedArea <= PdecMinArea {
		return nil, false
	}

	triLocal, ok := PdecEarClip(pts2D, signedArea)
	if !ok || len(triLocal) == 0 {
		return nil, false
	}

	out := make([][3]uint32, 0, len(triLocal))
	for _, t := range triLocal {
		v0, v1, v2 := simplified[t[0]], simplified[t[1]], simplified[t[2]]
		if v0 == v1 || v1 == v2 || v2 == v0 {
			return nil, false
		}
		fn, area := authormeshchair.TriNormal64(sm.Positions[v0], sm.Positions[v1], sm.Positions[v2])
		if area <= PdecMinArea {
			return nil, false
		}
		if PdecDot3(fn, avgN) < 0 {
			v1, v2 = v2, v1
		}
		out = append(out, [3]uint32{v0, v1, v2})
	}
	return out, true
}

// pdecExtractSingleBoundaryLoop extracts the unique CCW outer boundary loop of a planar triangle region.
// Returns ok=false if the region has interior holes, duplicate directed edges, or non-manifold pinch vertices.
func pdecExtractSingleBoundaryLoop(sm *authormeshchair.SeamMesh, posID []int, region []int) ([]uint32, bool) {
	dirCount := make(map[pdecDirEdge]int, len(region)*3)
	dirVert := make(map[pdecDirEdge]uint32, len(region)*3)
	dirOrder := make([]pdecDirEdge, 0, len(region)*3)

	for _, ti := range region {
		t := sm.Tris[ti]
		ps := [3]int{posID[t[0]], posID[t[1]], posID[t[2]]}
		for k := range 3 {
			kn := (k + 1) % 3
			de := pdecDirEdge{fromP: ps[k], toP: ps[kn]}
			if dirCount[de] == 0 {
				dirOrder = append(dirOrder, de)
				dirVert[de] = t[k]
			}
			dirCount[de]++
			if dirCount[de] > 1 {
				// Duplicate directed edge (overlapping triangles) -> non-manifold.
				return nil, false
			}
		}
	}

	// Keep directed edges whose opposite edge is not present in the region.
	nextEdge := make(map[int]pdecDirEdge)
	inDeg := make(map[int]int)
	boundaryCount := 0
	var startP int
	hasStart := false

	for _, de := range dirOrder {
		opp := pdecDirEdge{fromP: de.toP, toP: de.fromP}
		if dirCount[opp] > 0 {
			continue
		}
		if _, exists := nextEdge[de.fromP]; exists {
			// Out-degree > 1 -> pinch / non-manifold boundary vertex.
			return nil, false
		}
		nextEdge[de.fromP] = de
		inDeg[de.toP]++
		if inDeg[de.toP] > 1 {
			// In-degree > 1 -> pinch / non-manifold boundary vertex.
			return nil, false
		}
		boundaryCount++
		if !hasStart || de.fromP < startP {
			startP = de.fromP
			hasStart = true
		}
	}

	if boundaryCount < 3 || !hasStart {
		return nil, false
	}

	loop := make([]uint32, 0, boundaryCount)
	cur := startP
	for range boundaryCount {
		de, ok := nextEdge[cur]
		if !ok {
			return nil, false
		}
		loop = append(loop, dirVert[de])
		cur = de.toP
	}
	// Must close back to startP and consume every boundary edge (no interior holes or extra loops).
	if cur != startP || len(loop) != boundaryCount {
		return nil, false
	}
	return loop, true
}

// pdecSimplifyBoundaryLoop removes collinear boundary vertices whose turning angle is within cosCollinear
// and (when delimitUV is true) whose UVs are linearly continuous along the simplified segment.
func pdecSimplifyBoundaryLoop(sm *authormeshchair.SeamMesh, loop []uint32, cosCollinear float64, delimitUV bool) []uint32 {
	m := len(loop)
	if m <= 3 {
		return slices.Clone(loop)
	}
	hasUV := delimitUV && len(sm.Uvs) == len(sm.Positions)
	hasUV2 := delimitUV && len(sm.Uv2s) == len(sm.Positions)

	kept := make([]int, m)
	for i := range m {
		kept[i] = i
	}

	changed := true
	for changed && len(kept) > 3 {
		changed = false
		for i := 0; i < len(kept) && len(kept) > 3; {
			prevIdx := (i - 1 + len(kept)) % len(kept)
			nextIdx := (i + 1) % len(kept)
			kPrev := kept[prevIdx]
			kCurr := kept[i]
			kNext := kept[nextIdx]

			if pdecCanDropBoundaryVert(sm, loop, kPrev, kCurr, kNext, cosCollinear, hasUV, hasUV2) {
				kept = slices.Delete(kept, i, i+1)
				changed = true
				continue
			}
			i++
		}
	}

	out := make([]uint32, len(kept))
	for i, k := range kept {
		out[i] = loop[k]
	}
	return out
}

func pdecCanDropBoundaryVert(
	sm *authormeshchair.SeamMesh,
	loop []uint32,
	kPrev, kCurr, kNext int,
	cosCollinear float64,
	hasUV, hasUV2 bool,
) bool {
	m := len(loop)
	vPrev := loop[kPrev]
	vCurr := loop[kCurr]
	vNext := loop[kNext]

	pPrev := sm.Positions[vPrev]
	pCurr := sm.Positions[vCurr]
	pNext := sm.Positions[vNext]

	dSpan := PdecSub3(pNext, pPrev)
	spanLenSq := PdecDot3(dSpan, dSpan)
	if spanLenSq <= 1e-24 {
		// Never collapse a 180-degree hairpin to a zero-length edge.
		return false
	}
	spanLen := math.Sqrt(spanLenSq)
	spanDir := [3]float64{dSpan[0] / spanLen, dSpan[1] / spanLen, dSpan[2] / spanLen}

	d1 := PdecSub3(pCurr, pPrev)
	d2 := PdecSub3(pNext, pCurr)
	l1 := math.Sqrt(PdecDot3(d1, d1))
	l2 := math.Sqrt(PdecDot3(d2, d2))
	if l1 > 1e-12 && l2 > 1e-12 {
		cosTurn := PdecDot3(d1, d2) / (l1 * l2)
		if cosTurn < cosCollinear {
			return false
		}
	}

	// Verify every original vertex strictly between kPrev and kNext remains collinear and UV-linear along vPrev -> vNext.
	for k := (kPrev + 1) % m; k != kNext; k = (k + 1) % m {
		vk := loop[k]
		pk := sm.Positions[vk]
		toK := PdecSub3(pk, pPrev)
		t := PdecDot3(toK, dSpan) / spanLenSq
		if t < -1e-6 || t > 1.0+1e-6 {
			return false
		}
		lk := math.Sqrt(PdecDot3(toK, toK))
		if lk > 1e-12 {
			if PdecDot3(toK, spanDir)/lk < cosCollinear {
				return false
			}
		}
		fromK := PdecSub3(pNext, pk)
		lfk := math.Sqrt(PdecDot3(fromK, fromK))
		if lfk > 1e-12 {
			if PdecDot3(fromK, spanDir)/lfk < cosCollinear {
				return false
			}
		}
		tc := max(0.0, min(1.0, t))
		if hasUV {
			uInterp := pdecLerpUV(sm.Uvs[vPrev], sm.Uvs[vNext], tc)
			if pdecUVDistSq(sm.Uvs[vk], uInterp) > pdecUVMatchEpsSq {
				return false
			}
		}
		if hasUV2 {
			uInterp := pdecLerpUV(sm.Uv2s[vPrev], sm.Uv2s[vNext], tc)
			if pdecUVDistSq(sm.Uv2s[vk], uInterp) > pdecUVMatchEpsSq {
				return false
			}
		}
	}
	return true
}

func PdecPlaneBasis(n [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{1, 0, 0}
	if math.Abs(n[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	u, _ := PdecNormalize3(pdecCross3(ref, n))
	v := pdecCross3(n, u)
	return u, v
}

func PdecSignedArea2D(pts [][2]float64) float64 {
	n := len(pts)
	if n < 3 {
		return 0
	}
	var sum float64
	for i := range n {
		j := (i + 1) % n
		sum += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	return 0.5 * sum
}

func pdecCross2D(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func pdecPointInTri2D(p, a, b, c [2]float64, eps float64) bool {
	c1 := pdecCross2D(a, b, p)
	c2 := pdecCross2D(b, c, p)
	c3 := pdecCross2D(c, a, p)
	return c1 >= -eps && c2 >= -eps && c3 >= -eps
}

func pdecTriQuality2D(a, b, c [2]float64, cross float64) float64 {
	d0x, d0y := b[0]-a[0], b[1]-a[1]
	d1x, d1y := c[0]-b[0], c[1]-b[1]
	d2x, d2y := a[0]-c[0], a[1]-c[1]
	sumSq := d0x*d0x + d0y*d0y + d1x*d1x + d1y*d1y + d2x*d2x + d2y*d2y
	if sumSq <= 1e-24 {
		return 0
	}
	return cross / sumSq
}

// pdecEarClip triangulates a simple CCW 2D polygon using deterministic quality-ranked ear clipping.
func PdecEarClip(pts [][2]float64, totalArea float64) ([][3]int, bool) {
	n := len(pts)
	if n < 3 {
		return nil, false
	}
	if n == 3 {
		if pdecCross2D(pts[0], pts[1], pts[2]) <= 0 {
			return nil, false
		}
		return [][3]int{{0, 1, 2}}, true
	}

	rem := make([]int, n)
	for i := range n {
		rem[i] = i
	}
	tris := make([][3]int, 0, n-2)
	areaEps := max(totalArea*1e-12, 1e-15)

	for len(rem) > 3 {
		m := len(rem)
		bestPos := -1
		bestScore := -1.0

		for i := range m {
			iPrev := rem[(i-1+m)%m]
			iCurr := rem[i]
			iNext := rem[(i+1)%m]
			a, b, c := pts[iPrev], pts[iCurr], pts[iNext]

			cross := pdecCross2D(a, b, c)
			if cross <= areaEps {
				continue
			}

			eps := max(cross*1e-9, 1e-12)
			contains := false
			for j := range m {
				idx := rem[j]
				if idx == iPrev || idx == iCurr || idx == iNext {
					continue
				}
				if pdecPointInTri2D(pts[idx], a, b, c, eps) {
					contains = true
					break
				}
			}
			if contains {
				continue
			}

			score := pdecTriQuality2D(a, b, c, cross)
			if bestPos < 0 || score > bestScore {
				bestPos = i
				bestScore = score
			}
		}

		if bestPos < 0 {
			return nil, false
		}

		iPrev := rem[(bestPos-1+m)%m]
		iCurr := rem[bestPos]
		iNext := rem[(bestPos+1)%m]
		tris = append(tris, [3]int{iPrev, iCurr, iNext})
		rem = slices.Delete(rem, bestPos, bestPos+1)
	}

	if pdecCross2D(pts[rem[0]], pts[rem[1]], pts[rem[2]]) <= areaEps {
		return nil, false
	}
	tris = append(tris, [3]int{rem[0], rem[1], rem[2]})
	return tris, true
}

func PdecRefreshTangents(sm *authormeshchair.SeamMesh) {
	if len(sm.Positions) == 0 || len(sm.Tris) == 0 {
		sm.Tangents = nil
		return
	}
	if len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) {
		tmp, _, _ := sm.ToMesh()
		if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
			sm.Tangents = tmp.Tangents
			return
		}
	}
	sm.Tangents = nil
}

func PdecSub3(a, b math3d.Vec3) [3]float64 {
	return [3]float64{
		float64(a.X) - float64(b.X),
		float64(a.Y) - float64(b.Y),
		float64(a.Z) - float64(b.Z),
	}
}

func PdecDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func pdecCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func PdecNormalize3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(PdecDot3(v, v))
	if l <= 1e-12 {
		return [3]float64{}, false
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, true
}

func pdecUVDistSq(a, b math3d.Vec2) float64 {
	du := float64(a.X) - float64(b.X)
	dv := float64(a.Y) - float64(b.Y)
	return du*du + dv*dv
}

func pdecLerpUV(a, b math3d.Vec2, t float64) math3d.Vec2 {
	return math3d.Vec2{
		X: float32(float64(a.X) + (float64(b.X)-float64(a.X))*t),
		Y: float32(float64(a.Y) + (float64(b.Y)-float64(a.Y))*t),
	}
}
