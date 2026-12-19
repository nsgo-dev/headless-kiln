package authorsolidify

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mbndDefaultGroundTol = 1e-3
	mbndEps              = 1e-12
	mbndJacobiMaxSweeps  = 50
	mbndJacobiTol        = 1e-15
)

// MeshBoundsOptions configures AnalyzeMeshBoundsBuilt and AnalyzeMeshBoundsGLB.
type MeshBoundsOptions struct {
	// PerPrimitive populates the per-primitive breakdown in MeshBoundsReport.Primitives.
	PerPrimitive bool
	// GroundTol is the maximum |Min[1]| distance in metres considered grounded (default 1e-3).
	GroundTol float64
	// MaxExtent fails the budget gate when > 0 and any AABB dimension exceeds MaxExtent.
	MaxExtent float64
	// MaxRadius fails the budget gate when > 0 and the bounding sphere radius exceeds MaxRadius.
	MaxRadius float64
	// RequireGrounded fails the budget gate when true and |Min[1]| > GroundTol.
	RequireGrounded bool
}

// DefaultMeshBoundsOptions returns the default mesh bounds analysis options.
func DefaultMeshBoundsOptions() MeshBoundsOptions {
	return MeshBoundsOptions{
		GroundTol: mbndDefaultGroundTol,
	}
}

// MeshBoundsSphere describes a tight bounding sphere enclosing all mesh vertices.
type MeshBoundsSphere struct {
	Center [3]float64 `json:"center"`
	Radius float64    `json:"radius"`
}

// MeshBoundsOBB describes a PCA-derived oriented bounding box.
type MeshBoundsOBB struct {
	Center    [3]float64    `json:"center"`
	Axes      [3][3]float64 `json:"axes"`
	Extents   [3]float64    `json:"extents"`
	Volume    float64       `json:"volume"`
	FillRatio float64       `json:"fillRatio"`
}

// MeshBoundsPrimitive holds spatial metrics for one mesh primitive.
type MeshBoundsPrimitive struct {
	Index         int              `json:"index"`
	Object        string           `json:"object,omitempty"`
	Material      string           `json:"material,omitempty"`
	VertexCount   int              `json:"vertexCount"`
	TriangleCount int              `json:"triangleCount"`
	Min           [3]float64       `json:"min"`
	Max           [3]float64       `json:"max"`
	Size          [3]float64       `json:"size"`
	Center        [3]float64       `json:"center"`
	Sphere        MeshBoundsSphere `json:"sphere"`
	SurfaceArea   float64          `json:"surfaceArea"`
	SignedVolume  float64          `json:"signedVolume"`
}

// MeshBoundsReport summarizes spatial, collider, navigation, and mass-property metrics for a mesh.
type MeshBoundsReport struct {
	Input           string                `json:"input,omitempty"`
	VertexCount     int                   `json:"vertexCount"`
	TriangleCount   int                   `json:"triangleCount"`
	PrimitiveCount  int                   `json:"primitiveCount"`
	Min             [3]float64            `json:"min"`
	Max             [3]float64            `json:"max"`
	Size            [3]float64            `json:"size"`
	Center          [3]float64            `json:"center"`
	Diagonal        float64               `json:"diagonal"`
	AABBVolume      float64               `json:"aabbVolume"`
	Grounded        bool                  `json:"grounded"`
	Sphere          MeshBoundsSphere      `json:"sphere"`
	OBB             MeshBoundsOBB         `json:"obb"`
	FootprintRadius float64               `json:"footprintRadius"`
	FootprintArea   float64               `json:"footprintArea"`
	CapsuleRadius   float64               `json:"capsuleRadius"`
	CapsuleHeight   float64               `json:"capsuleHeight"`
	SurfaceArea     float64               `json:"surfaceArea"`
	SignedVolume    float64               `json:"signedVolume"`
	VolumeCentroid  [3]float64            `json:"volumeCentroid"`
	Pass            bool                  `json:"pass"`
	Violations      []string              `json:"violations,omitempty"`
	Primitives      []MeshBoundsPrimitive `json:"primitives,omitempty"`
}

func mbndNormalizeOptions(o *MeshBoundsOptions) error {
	if !mbndIsFiniteFloat(o.GroundTol) || o.GroundTol < 0 {
		return fmt.Errorf("meshbounds: ground tolerance must be finite and >= 0, got %v", o.GroundTol)
	}
	if !mbndIsFiniteFloat(o.MaxExtent) || o.MaxExtent < 0 {
		return fmt.Errorf("meshbounds: max-extent must be finite and >= 0, got %v", o.MaxExtent)
	}
	if !mbndIsFiniteFloat(o.MaxRadius) || o.MaxRadius < 0 {
		return fmt.Errorf("meshbounds: max-radius must be finite and >= 0, got %v", o.MaxRadius)
	}
	return nil
}

// AnalyzeMeshBoundsBuilt computes tight AABB, Ritter bounding sphere, PCA OBB,
// navigation/character capsule footprint, surface area, signed volume, and
// area-weighted centroid for all drawables in b without mutating b.
func AnalyzeMeshBoundsBuilt(b *scenemodel.Built, opts MeshBoundsOptions) (MeshBoundsReport, error) {
	if b == nil {
		return MeshBoundsReport{}, errors.New("meshbounds: nil built scene")
	}
	if err := mbndNormalizeOptions(&opts); err != nil {
		return MeshBoundsReport{}, err
	}

	rep := MeshBoundsReport{Pass: true}
	ident := math3d.Mat4Identity()

	var allPts [][3]float64
	var gMin, gMax [3]float64
	hasGlobal := false
	totalVerts := 0
	totalTris := 0
	primIdx := 0

	var totalArea float64
	var totalSignedVol float64
	var areaCentroidSum [3]float64
	var vertSum [3]float64

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm math3d.Mat4
		hasWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}

			worldPos := make([][3]float64, n)
			validPos := make([]bool, n)
			primPts := make([][3]float64, 0, n)
			var pMin, pMax [3]float64
			hasPrim := false

			for i, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				if !mbndIsFiniteVec3(wp) {
					continue
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				worldPos[i] = v
				validPos[i] = true
				primPts = append(primPts, v)
				allPts = append(allPts, v)
				mbndIncludeBounds(v, &pMin, &pMax, &hasPrim)
				mbndIncludeBounds(v, &gMin, &gMax, &hasGlobal)
				vertSum[0] += v[0]
				vertSum[1] += v[1]
				vertSum[2] += v[2]
			}

			pArea, pSignedVol, pCentroidSum, pTris := mbndAccumulateTriangles(worldPos, validPos, p.Mesh.Indices)
			totalArea += pArea
			totalSignedVol += pSignedVol
			areaCentroidSum[0] += pCentroidSum[0]
			areaCentroidSum[1] += pCentroidSum[1]
			areaCentroidSum[2] += pCentroidSum[2]
			totalVerts += n
			totalTris += pTris

			if opts.PerPrimitive {
				var pSize, pCenter [3]float64
				if hasPrim {
					pSize = [3]float64{
						mbndCleanZero(pMax[0] - pMin[0]),
						mbndCleanZero(pMax[1] - pMin[1]),
						mbndCleanZero(pMax[2] - pMin[2]),
					}
					pCenter = [3]float64{
						mbndCleanZero(0.5 * (pMin[0] + pMax[0])),
						mbndCleanZero(0.5 * (pMin[1] + pMax[1])),
						mbndCleanZero(0.5 * (pMin[2] + pMax[2])),
					}
				}
				rep.Primitives = append(rep.Primitives, MeshBoundsPrimitive{
					Index:         primIdx,
					Object:        d.Object,
					Material:      p.Material.Name,
					VertexCount:   n,
					TriangleCount: pTris,
					Min:           mbndCleanVec3(pMin),
					Max:           mbndCleanVec3(pMax),
					Size:          pSize,
					Center:        pCenter,
					Sphere:        mbndComputeBoundingSphere(primPts, pMin, pMax, hasPrim),
					SurfaceArea:   mbndCleanZero(pArea),
					SignedVolume:  mbndCleanZero(pSignedVol),
				})
			}

			primIdx++
		}
	}

	rep.VertexCount = totalVerts
	rep.TriangleCount = totalTris
	rep.PrimitiveCount = primIdx
	rep.SurfaceArea = mbndCleanZero(totalArea)
	rep.SignedVolume = mbndCleanZero(totalSignedVol)

	if hasGlobal {
		rep.Min = mbndCleanVec3(gMin)
		rep.Max = mbndCleanVec3(gMax)
		rep.Size = [3]float64{
			mbndCleanZero(gMax[0] - gMin[0]),
			mbndCleanZero(gMax[1] - gMin[1]),
			mbndCleanZero(gMax[2] - gMin[2]),
		}
		rep.Center = [3]float64{
			mbndCleanZero(0.5 * (gMin[0] + gMax[0])),
			mbndCleanZero(0.5 * (gMin[1] + gMax[1])),
			mbndCleanZero(0.5 * (gMin[2] + gMax[2])),
		}
		rep.Diagonal = mbndCleanZero(math.Sqrt(
			rep.Size[0]*rep.Size[0] +
				rep.Size[1]*rep.Size[1] +
				rep.Size[2]*rep.Size[2],
		))
		rep.AABBVolume = mbndCleanZero(rep.Size[0] * rep.Size[1] * rep.Size[2])
		rep.Grounded = math.Abs(rep.Min[1]) <= opts.GroundTol

		rep.Sphere = mbndComputeBoundingSphere(allPts, gMin, gMax, true)
		rep.OBB = mbndComputeOBB(allPts, rep.AABBVolume)

		rep.FootprintArea = mbndCleanZero(rep.Size[0] * rep.Size[2])
		rep.FootprintRadius, rep.CapsuleRadius, rep.CapsuleHeight = mbndComputeFootprintAndCapsule(allPts, rep.Center)

		if totalArea > mbndEps {
			invA := 1.0 / totalArea
			rep.VolumeCentroid = [3]float64{
				mbndCleanZero(areaCentroidSum[0] * invA),
				mbndCleanZero(areaCentroidSum[1] * invA),
				mbndCleanZero(areaCentroidSum[2] * invA),
			}
		} else if len(allPts) > 0 {
			invN := 1.0 / float64(len(allPts))
			rep.VolumeCentroid = [3]float64{
				mbndCleanZero(vertSum[0] * invN),
				mbndCleanZero(vertSum[1] * invN),
				mbndCleanZero(vertSum[2] * invN),
			}
		}
	}

	mbndEvaluateGates(&rep, opts)
	return rep, nil
}

// AnalyzeMeshBoundsGLB loads inPath read-only and computes its MeshBoundsReport.
func AnalyzeMeshBoundsGLB(inPath string, opts MeshBoundsOptions) (MeshBoundsReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshBoundsReport{}, errors.New("meshbounds: input path is required")
	}
	if err := mbndNormalizeOptions(&opts); err != nil {
		return MeshBoundsReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshBoundsReport{}, fmt.Errorf("meshbounds: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshBoundsReport{}, fmt.Errorf("meshbounds: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshBoundsReport{}, fmt.Errorf("meshbounds: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshBoundsReport{}, fmt.Errorf("meshbounds: load %s: %s", inPath, d.Message)
			}
		}
		return MeshBoundsReport{}, fmt.Errorf("meshbounds: load %s: empty scene", inPath)
	}

	rep, err := AnalyzeMeshBoundsBuilt(sc.Built, opts)
	if err != nil {
		return MeshBoundsReport{}, err
	}
	rep.Input = inPath
	return rep, nil
}

func mbndEvaluateGates(rep *MeshBoundsReport, opts MeshBoundsOptions) {
	var violations []string
	if opts.MaxExtent > 0 {
		maxDim := max(rep.Size[0], max(rep.Size[1], rep.Size[2]))
		if maxDim > opts.MaxExtent {
			violations = append(violations, fmt.Sprintf("max extent %.4g exceeds limit %.4g", maxDim, opts.MaxExtent))
		}
	}
	if opts.MaxRadius > 0 && rep.Sphere.Radius > opts.MaxRadius {
		violations = append(violations, fmt.Sprintf("bounding sphere radius %.4g exceeds limit %.4g", rep.Sphere.Radius, opts.MaxRadius))
	}
	if opts.RequireGrounded && !rep.Grounded {
		violations = append(violations, fmt.Sprintf("mesh is not grounded: |minY|=%.4g exceeds tolerance %.4g", math.Abs(rep.Min[1]), opts.GroundTol))
	}
	rep.Violations = violations
	rep.Pass = len(violations) == 0
}

func mbndAccumulateTriangles(worldPos [][3]float64, validPos []bool, indices []uint32) (area, signedVol float64, areaCentroidSum [3]float64, triCount int) {
	n := len(worldPos)
	addTri := func(i0, i1, i2 int) {
		if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
			return
		}
		triCount++
		if !validPos[i0] || !validPos[i1] || !validPos[i2] {
			return
		}
		v0, v1, v2 := worldPos[i0], worldPos[i1], worldPos[i2]
		e1 := mbndSub(v1, v0)
		e2 := mbndSub(v2, v0)
		cr := mbndCross(e1, e2)
		a := 0.5 * mbndLen(cr)
		if mbndIsFiniteFloat(a) && a > 0 {
			area += a
			areaCentroidSum[0] += a * (v0[0] + v1[0] + v2[0]) / 3.0
			areaCentroidSum[1] += a * (v0[1] + v1[1] + v2[1]) / 3.0
			areaCentroidSum[2] += a * (v0[2] + v1[2] + v2[2]) / 3.0
		}
		sv := mbndDot(v0, mbndCross(v1, v2)) / 6.0
		if mbndIsFiniteFloat(sv) {
			signedVol += sv
		}
	}

	if len(indices) > 0 {
		for i := 0; i+2 < len(indices); i += 3 {
			addTri(int(indices[i]), int(indices[i+1]), int(indices[i+2]))
		}
	} else {
		for i := 0; i+2 < n; i += 3 {
			addTri(i, i+1, i+2)
		}
	}
	return area, signedVol, areaCentroidSum, triCount
}

// mbndComputeBoundingSphere computes a tight bounding sphere using Ritter's
// algorithm (axis-extremal and farthest-pair seeds) compared against the
// AABB-centered sphere, picking the tightest and enforcing strict enclosure.
func mbndComputeBoundingSphere(pts [][3]float64, bMin, bMax [3]float64, hasBounds bool) MeshBoundsSphere {
	n := len(pts)
	if n == 0 || !hasBounds {
		return MeshBoundsSphere{}
	}
	if n == 1 {
		return MeshBoundsSphere{Center: mbndCleanVec3(pts[0]), Radius: 0}
	}

	// Candidate 1: Ritter seeded from the widest axis-extremal pair.
	var minIdx, maxIdx [3]int
	for i := 1; i < n; i++ {
		for a := range 3 {
			if pts[i][a] < pts[minIdx[a]][a] {
				minIdx[a] = i
			}
			if pts[i][a] > pts[maxIdx[a]][a] {
				maxIdx[a] = i
			}
		}
	}
	bestA, bestB := minIdx[0], maxIdx[0]
	bestDistSq := mbndDistSq(pts[bestA], pts[bestB])
	for a := 1; a < 3; a++ {
		if d := mbndDistSq(pts[minIdx[a]], pts[maxIdx[a]]); d > bestDistSq {
			bestDistSq = d
			bestA, bestB = minIdx[a], maxIdx[a]
		}
	}
	c1, r1 := mbndRitterFromPair(pts, bestA, bestB)

	// Candidate 2: Ritter seeded from 2-hop farthest pair from pts[0].
	farA := mbndFarthestIndex(pts, pts[0])
	farB := mbndFarthestIndex(pts, pts[farA])
	c2, r2 := mbndRitterFromPair(pts, farA, farB)

	// Candidate 3: AABB-centered bounding sphere (optimal for symmetric shapes like boxes).
	c3 := [3]float64{
		0.5 * (bMin[0] + bMax[0]),
		0.5 * (bMin[1] + bMax[1]),
		0.5 * (bMin[2] + bMax[2]),
	}
	r3 := mbndMaxDist(pts, c3)

	bestC, bestR := c1, r1
	if r2 < bestR {
		bestC, bestR = c2, r2
	}
	if r3 < bestR {
		bestC, bestR = c3, r3
	}

	// Enforce strict enclosure over all vertices.
	if maxD := mbndMaxDist(pts, bestC); maxD > bestR {
		bestR = maxD
	}
	return MeshBoundsSphere{
		Center: mbndCleanVec3(bestC),
		Radius: mbndCleanZero(bestR),
	}
}

func mbndRitterFromPair(pts [][3]float64, ia, ib int) ([3]float64, float64) {
	pa, pb := pts[ia], pts[ib]
	center := [3]float64{
		0.5 * (pa[0] + pb[0]),
		0.5 * (pa[1] + pb[1]),
		0.5 * (pa[2] + pb[2]),
	}
	radius := 0.5 * math.Sqrt(mbndDistSq(pa, pb))

	for _, p := range pts {
		dSq := mbndDistSq(p, center)
		if dSq > radius*radius {
			d := math.Sqrt(dSq)
			newR := 0.5 * (radius + d)
			k := (newR - radius) / d
			center[0] += k * (p[0] - center[0])
			center[1] += k * (p[1] - center[1])
			center[2] += k * (p[2] - center[2])
			radius = newR
		}
	}
	if maxD := mbndMaxDist(pts, center); maxD > radius {
		radius = maxD
	}
	return center, radius
}

func mbndFarthestIndex(pts [][3]float64, ref [3]float64) int {
	best := 0
	bestD := mbndDistSq(pts[0], ref)
	for i := 1; i < len(pts); i++ {
		if d := mbndDistSq(pts[i], ref); d > bestD {
			bestD = d
			best = i
		}
	}
	return best
}

func mbndMaxDist(pts [][3]float64, center [3]float64) float64 {
	maxSq := 0.0
	for _, p := range pts {
		if d := mbndDistSq(p, center); d > maxSq {
			maxSq = d
		}
	}
	return math.Sqrt(maxSq)
}

// mbndComputeOBB computes a PCA oriented bounding box via 3x3 vertex covariance
// and symmetric Jacobi eigendecomposition.
func mbndComputeOBB(pts [][3]float64, aabbVol float64) MeshBoundsOBB {
	n := len(pts)
	if n == 0 {
		return MeshBoundsOBB{}
	}

	var mean [3]float64
	for _, p := range pts {
		mean[0] += p[0]
		mean[1] += p[1]
		mean[2] += p[2]
	}
	invN := 1.0 / float64(n)
	mean[0] *= invN
	mean[1] *= invN
	mean[2] *= invN

	var cov [3][3]float64
	for _, p := range pts {
		dx := p[0] - mean[0]
		dy := p[1] - mean[1]
		dz := p[2] - mean[2]
		cov[0][0] += dx * dx
		cov[0][1] += dx * dy
		cov[0][2] += dx * dz
		cov[1][1] += dy * dy
		cov[1][2] += dy * dz
		cov[2][2] += dz * dz
	}
	cov[0][0] *= invN
	cov[0][1] *= invN
	cov[0][2] *= invN
	cov[1][1] *= invN
	cov[1][2] *= invN
	cov[2][2] *= invN
	cov[1][0] = cov[0][1]
	cov[2][0] = cov[0][2]
	cov[2][1] = cov[1][2]

	evals, evecs := mbndJacobiSymmetric3x3(cov)

	// Sort principal axes by descending eigenvalue (deterministic tie-break).
	order := [3]int{0, 1, 2}
	for i := range 2 {
		for j := i + 1; j < 3; j++ {
			if evals[order[j]] > evals[order[i]] {
				order[i], order[j] = order[j], order[i]
			}
		}
	}

	var axes [3][3]float64
	for k := range 3 {
		col := order[k]
		axes[k] = mbndNormalize([3]float64{evecs[0][col], evecs[1][col], evecs[2][col]}, k)
	}

	// Canonicalize axis signs for determinism and enforce right-handedness.
	axes[0] = mbndCanonicalSign(axes[0])
	axes[1] = mbndCanonicalSign(axes[1])
	// Re-orthogonalize axis 1 against axis 0 in case of numerical drift.
	proj01 := mbndDot(axes[1], axes[0])
	axes[1] = mbndNormalize([3]float64{
		axes[1][0] - proj01*axes[0][0],
		axes[1][1] - proj01*axes[0][1],
		axes[1][2] - proj01*axes[0][2],
	}, 1)
	axes[1] = mbndCanonicalSign(axes[1])
	axes[2] = mbndNormalize(mbndCross(axes[0], axes[1]), 2)

	var pMin, pMax [3]float64
	for i, p := range pts {
		for k := range 3 {
			d := mbndDot(p, axes[k])
			if i == 0 {
				pMin[k] = d
				pMax[k] = d
			} else {
				pMin[k] = min(pMin[k], d)
				pMax[k] = max(pMax[k], d)
			}
		}
	}

	var extents, mid [3]float64
	for k := range 3 {
		extents[k] = mbndCleanZero(0.5 * (pMax[k] - pMin[k]))
		mid[k] = 0.5 * (pMin[k] + pMax[k])
	}

	center := [3]float64{
		mbndCleanZero(mid[0]*axes[0][0] + mid[1]*axes[1][0] + mid[2]*axes[2][0]),
		mbndCleanZero(mid[0]*axes[0][1] + mid[1]*axes[1][1] + mid[2]*axes[2][1]),
		mbndCleanZero(mid[0]*axes[0][2] + mid[1]*axes[1][2] + mid[2]*axes[2][2]),
	}
	for k := range 3 {
		axes[k] = mbndCleanVec3(axes[k])
	}

	vol := mbndCleanZero(8.0 * extents[0] * extents[1] * extents[2])
	fillRatio := 0.0
	if aabbVol > mbndEps {
		fillRatio = mbndCleanZero(vol / aabbVol)
	}

	return MeshBoundsOBB{
		Center:    center,
		Axes:      axes,
		Extents:   extents,
		Volume:    vol,
		FillRatio: fillRatio,
	}
}

// mbndJacobiSymmetric3x3 computes eigenvalues and eigenvector columns of a real symmetric 3x3 matrix.
func mbndJacobiSymmetric3x3(a [3][3]float64) ([3]float64, [3][3]float64) {
	v := [3][3]float64{
		{1, 0, 0},
		{0, 1, 0},
		{0, 0, 1},
	}
	pairs := [3][2]int{{0, 1}, {0, 2}, {1, 2}}

	for range mbndJacobiMaxSweeps {
		maxOff := max(math.Abs(a[0][1]), max(math.Abs(a[0][2]), math.Abs(a[1][2])))
		if maxOff <= mbndJacobiTol {
			break
		}
		for _, pair := range pairs {
			p, q := pair[0], pair[1]
			apq := a[p][q]
			if math.Abs(apq) <= mbndJacobiTol {
				continue
			}
			tau := (a[q][q] - a[p][p]) / (2.0 * apq)
			var t float64
			if tau >= 0 {
				t = 1.0 / (tau + math.Sqrt(1.0+tau*tau))
			} else {
				t = -1.0 / (-tau + math.Sqrt(1.0+tau*tau))
			}
			c := 1.0 / math.Sqrt(1.0+t*t)
			s := t * c

			app := a[p][p]
			aqq := a[q][q]
			a[p][p] = app - t*apq
			a[q][q] = aqq + t*apq
			a[p][q] = 0
			a[q][p] = 0

			for r := range 3 {
				if r != p && r != q {
					arp := a[r][p]
					arq := a[r][q]
					a[r][p] = c*arp - s*arq
					a[p][r] = a[r][p]
					a[r][q] = s*arp + c*arq
					a[q][r] = a[r][q]
				}
				vrp := v[r][p]
				vrq := v[r][q]
				v[r][p] = c*vrp - s*vrq
				v[r][q] = s*vrp + c*vrq
			}
		}
	}

	return [3]float64{a[0][0], a[1][1], a[2][2]}, v
}

// mbndComputeFootprintAndCapsule computes max XZ radius from the AABB XZ center
// and a tight vertical Y-up capsule enclosing all vertices.
func mbndComputeFootprintAndCapsule(pts [][3]float64, center [3]float64) (footprintRadius, capsuleRadius, capsuleHeight float64) {
	if len(pts) == 0 {
		return 0, 0, 0
	}
	maxXZSq := 0.0
	for _, p := range pts {
		dx := p[0] - center[0]
		dz := p[2] - center[2]
		if dSq := dx*dx + dz*dz; dSq > maxXZSq {
			maxXZSq = dSq
		}
	}
	r := math.Sqrt(maxXZSq)
	rSq := r * r

	// Minimum cylinder half-height hh >= 0 so every vertex lies inside the
	// vertical capsule of radius r centered at center.
	hh := 0.0
	for _, p := range pts {
		dx := p[0] - center[0]
		dz := p[2] - center[2]
		dy := math.Abs(p[1] - center[1])
		rem := rSq - (dx*dx + dz*dz)
		if rem < 0 {
			rem = 0
		}
		needHH := dy - math.Sqrt(rem)
		if needHH > hh {
			hh = needHH
		}
	}

	return mbndCleanZero(r), mbndCleanZero(r), mbndCleanZero(2.0*hh + 2.0*r)
}

func mbndNormalize(v [3]float64, fallbackAxis int) [3]float64 {
	l := mbndLen(v)
	if !mbndIsFiniteFloat(l) || l < mbndEps {
		var out [3]float64
		out[fallbackAxis%3] = 1
		return out
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}
}

func mbndCanonicalSign(v [3]float64) [3]float64 {
	bestIdx := 0
	bestAbs := math.Abs(v[0])
	for i := 1; i < 3; i++ {
		if a := math.Abs(v[i]); a > bestAbs {
			bestAbs = a
			bestIdx = i
		}
	}
	if v[bestIdx] < 0 {
		return [3]float64{-v[0], -v[1], -v[2]}
	}
	return v
}

func mbndSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbndDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mbndCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbndLen(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mbndDistSq(a, b [3]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	dz := a[2] - b[2]
	return dx*dx + dy*dy + dz*dz
}

func mbndIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbndIsFiniteVec3(v math3d.Vec3) bool {
	return mbndIsFiniteFloat(float64(v.X)) &&
		mbndIsFiniteFloat(float64(v.Y)) &&
		mbndIsFiniteFloat(float64(v.Z))
}

func mbndCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mbndCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbndCleanZero(v[0]), mbndCleanZero(v[1]), mbndCleanZero(v[2])}
}

func mbndIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMin[2] = min(bMin[2], p[2])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
	bMax[2] = max(bMax[2], p[2])
}
