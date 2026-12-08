package cad

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// ContactState classifies the spatial relationship between two solid parts.
type ContactState string

const (
	ContactIntersecting ContactState = "INTERSECTING"
	ContactTouching     ContactState = "CONTACT"
	ContactNearGap      ContactState = "NEAR_GAP"
	ContactDisjoint     ContactState = "DISJOINT"
)

// PartContact records the exact pairwise relationship between two assembly parts.
type PartContact struct {
	PartA     string       `json:"partA"`
	PartB     string       `json:"partB"`
	State     ContactState `json:"state"`
	Clearance float64      `json:"clearance"` // minimum 3D Euclidean distance in metres
}

// CrossSectionLoop is one closed 2D contour from a planar cross-section slice.
type CrossSectionLoop struct {
	Points    []Vec2  `json:"points,omitempty"`
	Area      float64 `json:"area"` // positive for outer boundary, negative for inner hole
	Perimeter float64 `json:"perimeter"`
}

// CrossSectionResult holds the 2D loop and area measurements of a planar slice.
type CrossSectionResult struct {
	Axis      string             `json:"axis"`
	Coord     float64            `json:"coord"`
	Loops     []CrossSectionLoop `json:"loops,omitempty"`
	LoopCount int                `json:"loopCount"`
	Area      float64            `json:"area"`
	Perimeter float64            `json:"perimeter"`
}

// WallThicknessReport summarizes inward ray-sampled wall thickness on a solid part.
type WallThicknessReport struct {
	Min     float64 `json:"min"`
	Median  float64 `json:"median"`
	Samples int     `json:"samples"`
}

// PartCraftsmanship summarizes geometric craftsmanship metrics for one part.
type PartCraftsmanship struct {
	Name            string              `json:"name"`
	WallThickness   WallThicknessReport `json:"wallThickness"`
	MidSectionArea  float64             `json:"midSectionArea"`
	MidSectionLoops int                 `json:"midSectionLoops"`
}

// CraftsmanshipReport holds assembly-wide contact graph and per-part craftsmanship metrics.
type CraftsmanshipReport struct {
	Contacts          []PartContact       `json:"contacts,omitempty"`
	IntersectingPairs int                 `json:"intersectingPairs"`
	ContactPairs      int                 `json:"contactPairs"`
	NearGapPairs      int                 `json:"nearGapPairs"`
	DisjointPairs     int                 `json:"disjointPairs"`
	Parts             []PartCraftsmanship `json:"parts,omitempty"`
}

// CraftsmanshipOptions tunes tolerances for contact classification and critique warnings.
type CraftsmanshipOptions struct {
	ContactTol       float64 // max distance (m) treated as CONTACT (default 1e-4 = 0.1 mm)
	NearGapTol       float64 // max distance (m) treated as NEAR_GAP (default 2e-3 = 2 mm)
	MinWallThreshold float64 // wall thickness (m) below which critique warns (default 5e-4 = 0.5 mm)
	IncludeDisjoint  bool    // include DISJOINT pairs in Contacts slice
}

func (o *CraftsmanshipOptions) withDefaults() CraftsmanshipOptions {
	out := *o
	if out.ContactTol <= 0 {
		out.ContactTol = 1e-4
	}
	if out.NearGapTol <= 0 {
		out.NearGapTol = 2e-3
	}
	if out.MinWallThreshold <= 0 {
		out.MinWallThreshold = 5e-4
	}
	return out
}

// Clearance returns the exact minimum 3D Euclidean distance between the surfaces
// of two PolyMeshes, accelerated by BVH branch-and-bound.
func Clearance(a, b *PolyMesh) float64 {
	if a == nil || b == nil || len(a.Faces) == 0 || len(b.Faces) == 0 {
		return math.Inf(1)
	}
	return buildMeshBVH(a).MinDistance(buildMeshBVH(b))
}

// ClassifyPair determines the ContactState and exact minimum 3D clearance between a and b.
func ClassifyPair(a, b *PolyMesh, contactTol, nearGapTol float64) (ContactState, float64) {
	if contactTol <= 0 {
		contactTol = 1e-4
	}
	if nearGapTol <= 0 {
		nearGapTol = 2e-3
	}
	bvhA := buildMeshBVH(a)
	bvhB := buildMeshBVH(b)
	return classifyPairBVH(a, b, bvhA, bvhB, contactTol, nearGapTol)
}

func classifyPairBVH(a, b *PolyMesh, bvhA, bvhB *TriBVH, contactTol, nearGapTol float64) (ContactState, float64) {
	// Quick BBox lower bound check for clearly disjoint pairs.
	bbA, bbB := a.Bounds(), b.Bounds()
	boxDist := math.Sqrt(boxDistSq(bbA, bbB))
	if boxDist > nearGapTol {
		// Still compute exact clearance for reporting.
		return ContactDisjoint, bvhA.MinDistance(bvhB)
	}

	dist := bvhA.MinDistance(bvhB)
	if dist > nearGapTol {
		return ContactDisjoint, dist
	}
	if dist > contactTol {
		return ContactNearGap, dist
	}

	// dist <= contactTol: distinguish volumetric INTERSECTING from surface-flush CONTACT.
	if meshesVolumetricallyIntersect(bvhA, bvhB) {
		return ContactIntersecting, 0
	}
	return ContactTouching, dist
}

// meshesVolumetricallyIntersect reports whether two closed meshes strictly
// overlap in 3D volume (as opposed to merely touching flush at a shared face/edge).
func meshesVolumetricallyIntersect(bvhA, bvhB *TriBVH) bool {
	// 1. Check if any triangle pair strictly crosses (vertices strictly on both sides of each other's plane).
	pairs := bvhA.OverlapPairs(bvhB, 1e-7)
	for _, pair := range pairs {
		tA := &bvhA.tris[pair[0]]
		tB := &bvhB.tris[pair[1]]
		if trisStrictlyCross(tA.V, tA.Normal, tB.V, tB.Normal) {
			return true
		}
	}

	// 2. Check if any triangle centroid of A is strictly inside B (or vice versa),
	// which catches complete containment or interior penetration without edge crossings.
	const insideEps = 1e-5
	for i := range bvhA.tris {
		tr := &bvhA.tris[i]
		c := tr.V[0].Add(tr.V[1]).Add(tr.V[2]).Scale(1.0 / 3.0)
		// Nudge slightly inward along -normal to test interior volume of A.
		pIn := c.Sub(tr.Normal.Scale(insideEps))
		if bvhB.WindingNumber(pIn) > 0.5 {
			// Verify pIn is not on B's boundary.
			if !pointNearBVH(pIn, bvhB, insideEps*0.5) {
				return true
			}
		}
	}
	for i := range bvhB.tris {
		tr := &bvhB.tris[i]
		c := tr.V[0].Add(tr.V[1]).Add(tr.V[2]).Scale(1.0 / 3.0)
		pIn := c.Sub(tr.Normal.Scale(insideEps))
		if bvhA.WindingNumber(pIn) > 0.5 {
			if !pointNearBVH(pIn, bvhA, insideEps*0.5) {
				return true
			}
		}
	}
	return false
}

func pointNearBVH(p Vec3, bvh *TriBVH, eps float64) bool {
	cands := bvh.QueryPoint(p, eps, nil)
	epsSq := eps * eps
	for _, ti := range cands {
		tr := &bvh.tris[ti]
		if pointTriDistSq(p, tr.V[0], tr.V[1], tr.V[2]) <= epsSq {
			return true
		}
	}
	return false
}

func trisStrictlyCross(pA [3]Vec3, nA Vec3, pB [3]Vec3, nB Vec3) bool {
	const eps = 1e-6
	dB := [3]float64{
		pB[0].Sub(pA[0]).Dot(nA),
		pB[1].Sub(pA[0]).Dot(nA),
		pB[2].Sub(pA[0]).Dot(nA),
	}
	hasPosB, hasNegB := false, false
	for _, d := range dB {
		if d > eps {
			hasPosB = true
		}
		if d < -eps {
			hasNegB = true
		}
	}
	if !(hasPosB && hasNegB) {
		return false
	}

	dA := [3]float64{
		pA[0].Sub(pB[0]).Dot(nB),
		pA[1].Sub(pB[0]).Dot(nB),
		pA[2].Sub(pB[0]).Dot(nB),
	}
	hasPosA, hasNegA := false, false
	for _, d := range dA {
		if d > eps {
			hasPosA = true
		}
		if d < -eps {
			hasNegA = true
		}
	}
	if !(hasPosA && hasNegA) {
		return false
	}

	// Both triangles straddle each other's planes; check whether their intersection segments overlap.
	sA, _ := intersectTriangles3D(pA, nA, pB, nB)
	return len(sA) > 0
}

// SampleWallThickness samples inward wall thickness across every triangle of m
// using BVH ray casting from face centroids along -normal.
func SampleWallThickness(m *PolyMesh) WallThicknessReport {
	if m == nil || len(m.Faces) == 0 {
		return WallThicknessReport{}
	}
	bvh := buildMeshBVH(m)
	return sampleWallThicknessBVH(bvh)
}

func sampleWallThicknessBVH(bvh *TriBVH) WallThicknessReport {
	if len(bvh.tris) == 0 {
		return WallThicknessReport{}
	}
	dists := make([]float64, 0, len(bvh.tris))
	const eps = 1e-6
	for i := range bvh.tris {
		tr := &bvh.tris[i]
		if tr.Normal.LenSq() < 1e-12 {
			continue
		}
		cent := tr.V[0].Add(tr.V[1]).Add(tr.V[2]).Scale(1.0 / 3.0)
		dir := tr.Normal.Neg()
		orig := cent.Add(dir.Scale(eps))
		hit := bvh.Raycast(orig, dir, eps, math.Inf(1))
		// Only count true opposing-wall hits (skip grazing hits on adjacent bevel/corner faces).
		if hit.Hit && hit.Dist > eps && hit.Normal.Dot(tr.Normal) < -0.2 {
			dists = append(dists, hit.Dist+eps)
		}
	}
	if len(dists) == 0 {
		return WallThicknessReport{}
	}
	slices.Sort(dists)
	med := dists[len(dists)/2]
	if len(dists)%2 == 0 {
		med = 0.5 * (dists[len(dists)/2-1] + dists[len(dists)/2])
	}
	return WallThicknessReport{
		Min:     dists[0],
		Median:  med,
		Samples: len(dists),
	}
}

// CrossSection slices m with the axis-aligned plane axis == coord ("x", "y", or "z")
// and returns the closed 2D cross-section loops, net enclosed area, and total perimeter.
func CrossSection(m *PolyMesh, axis string, coord float64) (CrossSectionResult, error) {
	if m == nil || len(m.Faces) == 0 {
		return CrossSectionResult{}, fmt.Errorf("cross-section: empty mesh")
	}
	ax := -1
	axName := strings.ToLower(strings.TrimSpace(axis))
	switch axName {
	case "x":
		ax = 0
	case "y":
		ax = 1
	case "z":
		ax = 2
	default:
		return CrossSectionResult{}, fmt.Errorf("cross-section: invalid axis %q (expected x, y or z)", axis)
	}

	// Perturb slice plane slightly if it coincides exactly with any mesh vertex
	// so every triangle intersection is cleanly transversal.
	sliceCoord := coord
	for _, v := range m.Verts {
		if math.Abs(v.Axis(ax)-sliceCoord) < 1e-9 {
			sliceCoord += 1.37e-7
			break
		}
	}

	proj2 := func(p Vec3) Vec2 {
		switch ax {
		case 0:
			return Vec2{p.Y, p.Z}
		case 1:
			return Vec2{p.X, -p.Z}
		default:
			return Vec2{p.X, p.Y}
		}
	}
	planeNorm := Vec3{}
	planeNorm.SetAxis(ax, 1.0)

	type seg2D struct{ a, b Vec2 }
	var segs []seg2D

	for _, f := range m.Faces {
		for _, t := range m.triangulateFace(f.Verts) {
			pts := [3]Vec3{m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]}
			d := [3]float64{
				pts[0].Axis(ax) - sliceCoord,
				pts[1].Axis(ax) - sliceCoord,
				pts[2].Axis(ax) - sliceCoord,
			}
			var hits [2]Vec3
			nh := 0
			for i := range 3 {
				j := (i + 1) % 3
				if (d[i] > 0 && d[j] < 0) || (d[i] < 0 && d[j] > 0) {
					u := d[i] / (d[i] - d[j])
					if nh < 2 {
						hits[nh] = pts[i].Lerp(pts[j], u)
						nh++
					}
				}
			}
			if nh != 2 {
				continue
			}
			// Orient segment consistently using outward face normal so outer loops are CCW.
			fn := pts[1].Sub(pts[0]).Cross(pts[2].Sub(pts[0]))
			dir3 := hits[1].Sub(hits[0])
			if planeNorm.Cross(fn).Dot(dir3) < 0 {
				hits[0], hits[1] = hits[1], hits[0]
			}
			a2, b2 := proj2(hits[0]), proj2(hits[1])
			if b2.Sub(a2).LenSq() > 1e-18 {
				segs = append(segs, seg2D{a2, b2})
			}
		}
	}

	if len(segs) == 0 {
		return CrossSectionResult{Axis: axName, Coord: coord}, nil
	}

	// Weld 2D endpoints and chain directed segments into closed loops.
	type ptKey struct{ x, y int64 }
	const snap = 1e6
	keyOf := func(p Vec2) ptKey {
		return ptKey{int64(math.Round(p.X * snap)), int64(math.Round(p.Y * snap))}
	}
	nextByStart := make(map[ptKey][]int, len(segs))
	for i, s := range segs {
		k := keyOf(s.a)
		nextByStart[k] = append(nextByStart[k], i)
	}

	used := make([]bool, len(segs))
	var loops []CrossSectionLoop
	for i := range segs {
		if used[i] {
			continue
		}
		var pts []Vec2
		cur := i
		for !used[cur] {
			used[cur] = true
			pts = append(pts, segs[cur].a)
			endKey := keyOf(segs[cur].b)
			cands := nextByStart[endKey]
			nextIdx := -1
			for _, ci := range cands {
				if !used[ci] {
					nextIdx = ci
					break
				}
			}
			if nextIdx < 0 {
				break
			}
			cur = nextIdx
		}
		if len(pts) < 3 {
			continue
		}
		area := signedArea2D(pts)
		var perim float64
		for j := range pts {
			perim += pts[(j+1)%len(pts)].Sub(pts[j]).Len()
		}
		loops = append(loops, CrossSectionLoop{
			Points:    pts,
			Area:      area,
			Perimeter: perim,
		})
	}

	// Sort loops deterministically by descending |Area|.
	slices.SortFunc(loops, func(a, b CrossSectionLoop) int {
		return cmp.Or(cmp.Compare(math.Abs(b.Area), math.Abs(a.Area)), cmp.Compare(b.Perimeter, a.Perimeter))
	})

	var totalArea, totalPerim float64
	for _, l := range loops {
		totalArea += l.Area
		totalPerim += l.Perimeter
	}

	return CrossSectionResult{
		Axis:      axName,
		Coord:     coord,
		Loops:     loops,
		LoopCount: len(loops),
		Area:      math.Abs(totalArea),
		Perimeter: totalPerim,
	}, nil
}

// AnalyzeCraftsmanship computes the deterministic pairwise assembly contact graph,
// exact 3D clearances, wall-thickness sampling, and mid-plane cross-section summary.
func AnalyzeCraftsmanship(asm *CompiledAssembly, opts CraftsmanshipOptions) *CraftsmanshipReport {
	o := opts.withDefaults()
	rep := &CraftsmanshipReport{}
	if asm == nil || len(asm.Parts) == 0 {
		return rep
	}

	bvhs := make([]*TriBVH, len(asm.Parts))
	rep.Parts = make([]PartCraftsmanship, len(asm.Parts))
	for i, p := range asm.Parts {
		bvhs[i] = buildMeshBVH(p.Mesh)
		wt := sampleWallThicknessBVH(bvhs[i])
		midY := 0.5 * (p.Bounds.Min.Y + p.Bounds.Max.Y)
		cs, _ := CrossSection(p.Mesh, "y", midY)
		rep.Parts[i] = PartCraftsmanship{
			Name:            p.Name,
			WallThickness:   wt,
			MidSectionArea:  cs.Area,
			MidSectionLoops: cs.LoopCount,
		}
	}

	for i := 0; i < len(asm.Parts); i++ {
		for j := i + 1; j < len(asm.Parts); j++ {
			state, dist := classifyPairBVH(asm.Parts[i].Mesh, asm.Parts[j].Mesh, bvhs[i], bvhs[j], o.ContactTol, o.NearGapTol)
			switch state {
			case ContactIntersecting:
				rep.IntersectingPairs++
			case ContactTouching:
				rep.ContactPairs++
			case ContactNearGap:
				rep.NearGapPairs++
			case ContactDisjoint:
				rep.DisjointPairs++
			}
			if state != ContactDisjoint || o.IncludeDisjoint {
				rep.Contacts = append(rep.Contacts, PartContact{
					PartA:     asm.Parts[i].Name,
					PartB:     asm.Parts[j].Name,
					State:     state,
					Clearance: dist,
				})
			}
		}
	}

	return rep
}

// CritiqueDiagnostics converts craftsmanship findings (intersections, near-gaps,
// and thin walls) into deterministic warning diagnostics.
func CritiqueDiagnostics(file string, rep *CraftsmanshipReport, opts CraftsmanshipOptions) []diag.Diagnostic {
	if rep == nil {
		return nil
	}
	o := opts.withDefaults()
	var ds []diag.Diagnostic
	for _, c := range rep.Contacts {
		switch c.State {
		case ContactIntersecting:
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeCADGeometry,
				Stage:    diag.StageCAD,
				File:     file,
				Object:   c.PartA,
				Message:  fmt.Sprintf("parts %q and %q intersect volumetrically", c.PartA, c.PartB),
				Fix:      "separate the parts with on/align or combine them with a union/subtract boolean op",
			})
		case ContactNearGap:
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeCADGeometry,
				Stage:    diag.StageCAD,
				File:     file,
				Object:   c.PartA,
				Message:  fmt.Sprintf("near-gap of %.4fm between parts %q and %q", c.Clearance, c.PartA, c.PartB),
				Fix:      "snap the parts flush with on/align or widen the intended clearance",
			})
		}
	}
	for _, p := range rep.Parts {
		if p.WallThickness.Samples > 0 && p.WallThickness.Min < o.MinWallThreshold {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeCADGeometry,
				Stage:    diag.StageCAD,
				File:     file,
				Object:   p.Name,
				Message:  fmt.Sprintf("part %q has thin wall (min=%.4fm, median=%.4fm, threshold=%.4fm)", p.Name, p.WallThickness.Min, p.WallThickness.Median, o.MinWallThreshold),
				Fix:      "increase shell thickness or part dimensions",
			})
		}
	}
	diag.Sort(ds)
	return ds
}
