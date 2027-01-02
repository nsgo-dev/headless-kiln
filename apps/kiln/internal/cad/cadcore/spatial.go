package cadcore

import (
	"cmp"
	"math"
	"slices"
)

// SpatialMesh is a triangulated mesh prepared for repeated clearance, containment and ray queries.
type SpatialMesh struct {
	bvh *TriBVH
}

// NewSpatialMesh triangulates m into a BVH; a mesh whose every edge joins exactly two faces counts as closed and has an inside.
func NewSpatialMesh(m *PolyMesh) *SpatialMesh {
	return &SpatialMesh{bvh: BuildMeshBVH(m)}
}

// Empty reports whether the mesh has no triangles.
func (s *SpatialMesh) Empty() bool { return len(s.bvh.tris) == 0 }

// HeightAt returns the topmost world-space surface under (x,z). Gaps in an open surface have no height.
func (s *SpatialMesh) HeightAt(x, z float64) (float64, bool) {
	if s.Empty() {
		return 0, false
	}
	b := s.bvh.nodes[0].bounds
	if x < b.Min.X || x > b.Max.X || z < b.Min.Z || z > b.Max.Z {
		return 0, false
	}
	from := Vec3{X: x, Y: b.Max.Y + max(1, b.Max.Y-b.Min.Y), Z: z}
	h := s.bvh.Raycast(from, Vec3{Y: -1}, 0, math.Inf(1))
	return h.Point.Y, h.Hit
}

// ClosestPoint returns the point of the mesh's surface nearest p.
func (s *SpatialMesh) ClosestPoint(p Vec3) Vec3 {
	_, q := s.bvh.closestPoint(p)
	return q
}

// Hit returns where the ray from origin along dir first meets the mesh, within reach, and the normal there on the side the ray comes from.
func (s *SpatialMesh) Hit(origin, dir Vec3, reach float64) (p, n Vec3, ok bool) {
	h := s.bvh.Raycast(origin, dir, 0, reach)
	if h.Normal.Dot(dir) > 0 {
		h.Normal = h.Normal.Scale(-1)
	}
	return h.Point, h.Normal, h.Hit
}

// Closed reports whether every edge of the mesh joins exactly two faces.
func (s *SpatialMesh) Closed() bool { return s.bvh.closed }

// PairQuery is the exact spatial relation between the surfaces of two meshes.
type PairQuery struct {
	State ContactState
	// Clearance is the minimum surface distance in metres, 0 when the meshes intersect.
	Clearance float64
	// PointA and PointB are the nearest points of the two surfaces; one shared point where the surfaces cross.
	PointA, PointB Vec3
	// Penetration is how deep the deepest vertex of either mesh lies inside the other, when they intersect and are closed: a lower bound on how far they must move apart.
	Penetration float64
}

// QueryPair classifies two meshes as INTERSECTING (their volumes overlap, including one inside the other), CONTACT (surfaces within contactTol), NEAR_GAP (within nearGapTol) or DISJOINT, with the exact clearance and nearest points.
func QueryPair(a, b *SpatialMesh, contactTol, nearGapTol float64) PairQuery {
	return queryPairBVH(a.bvh, b.bvh, contactTol, nearGapTol)
}

func queryPairBVH(a, b *TriBVH, contactTol, nearGapTol float64) PairQuery {
	if contactTol <= 0 {
		contactTol = 1e-4
	}
	if nearGapTol <= 0 {
		nearGapTol = 2e-3
	}
	d, pa, pb := a.ClosestPoints(b)
	q := PairQuery{Clearance: d, PointA: pa, PointB: pb}
	if math.IsInf(d, 1) {
		q.State = ContactDisjoint
		return q
	}
	var intersecting bool
	if d > contactTol {
		// Surfaces apart: the volumes overlap only when one mesh lies wholly inside the other, which one of its vertices decides.
		intersecting = a.containsVertexOf(b) || b.containsVertexOf(a)
	} else {
		intersecting = meshesVolumetricallyIntersect(a, b)
	}
	switch {
	case intersecting:
		q.State = ContactIntersecting
		q.Clearance = 0
		q.Penetration = max(penetrationDepth(a, b), penetrationDepth(b, a))
	case d <= contactTol:
		q.State = ContactTouching
	case d <= nearGapTol:
		q.State = ContactNearGap
	default:
		q.State = ContactDisjoint
	}
	return q
}

// containsVertexOf reports whether the first vertex of other lies inside b; with the surfaces apart, every vertex of other is then inside.
func (b *TriBVH) containsVertexOf(other *TriBVH) bool {
	if !b.closed || len(other.tris) == 0 {
		return false
	}
	return b.inside(other.tris[0].V[0])
}

// penetrationDepth is the largest distance from a vertex of a that lies inside b to the surface of b.
func penetrationDepth(a, b *TriBVH) float64 {
	if !b.closed || len(b.nodes) == 0 {
		return 0
	}
	box := b.nodes[0].bounds
	seen := make(map[Vec3]bool, len(a.tris))
	var deepest float64
	for i := range a.tris {
		for _, v := range a.tris[i].V {
			if seen[v] || !boxContainsPoint(box, v, 0) {
				continue
			}
			seen[v] = true
			if !b.inside(v) {
				continue
			}
			if dSq, _ := b.closestPoint(v); dSq > deepest*deepest {
				deepest = math.Sqrt(dSq)
			}
		}
	}
	return deepest
}

// insideDirs are three fixed, non-axis-aligned ray directions: a point is inside when most of them cross the surface an odd number of times, so a ray grazing an edge or vertex is outvoted.
var insideDirs = [3]Vec3{
	Vec3{0.2672612, 0.5345225, 0.8017837},
	Vec3{-0.6139406, 0.3899151, -0.6863071},
	Vec3{0.4410811, -0.7925437, 0.4211043},
}

// inside reports whether p lies inside the closed surface b by ray parity.
func (b *TriBVH) inside(p Vec3) bool {
	if !b.closed || len(b.nodes) == 0 || !boxContainsPoint(b.nodes[0].bounds, p, 0) {
		return false
	}
	votes := 0
	for _, d := range insideDirs {
		if b.countHits(p, d)%2 == 1 {
			votes++
		}
	}
	return votes >= 2
}

// countHits counts every triangle the ray origin + t*dir, t > 0, crosses.
func (b *TriBVH) countHits(origin, dir Vec3) int {
	invDir := Vec3{X: safeInv(dir.X), Y: safeInv(dir.Y), Z: safeInv(dir.Z)}
	n := 0
	stack := []int{0}
	for len(stack) > 0 {
		ni := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := &b.nodes[ni]
		if !rayHitsBox(origin, invDir, nd.bounds, 0, math.Inf(1)) {
			continue
		}
		if nd.left >= 0 {
			stack = append(stack, nd.right, nd.left)
			continue
		}
		for i := nd.start; i < nd.start+nd.count; i++ {
			tr := &b.tris[b.order[i]]
			if _, ok := rayIntersectsTri(origin, dir, tr.V[0], tr.V[1], tr.V[2], 1e-12, math.Inf(1)); ok {
				n++
			}
		}
	}
	return n
}

// closestPoint returns the squared distance from p to the surface of b and the nearest surface point.
func (b *TriBVH) closestPoint(p Vec3) (float64, Vec3) {
	best := math.Inf(1)
	var bestQ Vec3
	if len(b.nodes) == 0 {
		return best, bestQ
	}
	pBox := BBox{Min: p, Max: p}
	type entry struct {
		node int
		lb   float64
	}
	stack := []entry{{0, boxDistSq(b.nodes[0].bounds, pBox)}}
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if top.lb >= best {
			continue
		}
		nd := &b.nodes[top.node]
		if nd.left < 0 {
			for i := nd.start; i < nd.start+nd.count; i++ {
				tr := &b.tris[b.order[i]]
				q := closestOnTri(p, tr.V[0], tr.V[1], tr.V[2])
				if d := p.Sub(q).LenSq(); d < best {
					best, bestQ = d, q
				}
			}
			continue
		}
		l := entry{nd.left, boxDistSq(b.nodes[nd.left].bounds, pBox)}
		r := entry{nd.right, boxDistSq(b.nodes[nd.right].bounds, pBox)}
		// Push the farther child first so the nearer is searched first.
		if l.lb < r.lb {
			stack = append(stack, r, l)
		} else {
			stack = append(stack, l, r)
		}
	}
	return best, bestQ
}

// WallThickness measures how thick a closed mesh's walls are by casting rays inward from its surface: from every vertex along its normal, split at creases sharper than 30 degrees so a flat face keeps its own normal, and from every triangle's centre along the face normal. A ray counts when it leaves through a face that lies across from where it entered, turned within about 25 degrees of the opposite way; rays that escape, graze, or cross the sharp rim of a wedge, a cone or a thread, which is no wall, are left out.
func (s *SpatialMesh) WallThickness(thin float64) WallThicknessReport {
	return WallThicknessBVH(s.bvh, thin)
}

type wallSample struct {
	p, n Vec3
	// tri is the face a face-centre sample starts from, -1 for a vertex sample.
	tri int
}

// wallSamples lists the points and outward normals wall thickness rays start from, in a fixed order.
func wallSamples(b *TriBVH) []wallSample {
	const creaseCos = 0.8660254 // cos 30 degrees
	type corner struct {
		tri   int
		angle float64
	}
	vertIdx := make(map[Vec3]int, len(b.tris))
	var verts []Vec3
	var incident [][]corner
	for ti := range b.tris {
		tr := &b.tris[ti]
		if tr.Normal.LenSq() < 1e-12 {
			continue
		}
		for k, v := range tr.V {
			vi, ok := vertIdx[v]
			if !ok {
				vi = len(verts)
				vertIdx[v] = vi
				verts = append(verts, v)
				incident = append(incident, nil)
			}
			e1 := tr.V[(k+1)%3].Sub(v).Norm()
			e2 := tr.V[(k+2)%3].Sub(v).Norm()
			incident[vi] = append(incident[vi], corner{ti, math.Acos(math.Max(-1, math.Min(1, e1.Dot(e2))))})
		}
	}
	samples := make([]wallSample, 0, len(verts)*2+len(b.tris))
	for vi, v := range verts {
		var normals []Vec3
		for _, c := range incident[vi] {
			nt := b.tris[c.tri].Normal
			var sum Vec3
			for _, o := range incident[vi] {
				if no := b.tris[o.tri].Normal; no.Dot(nt) >= creaseCos {
					sum = sum.Add(no.Scale(o.angle))
				}
			}
			if sum.LenSq() < 1e-24 {
				continue
			}
			n := sum.Norm()
			if !slices.ContainsFunc(normals, func(o Vec3) bool { return o.Sub(n).LenSq() < 1e-12 }) {
				normals = append(normals, n)
			}
		}
		for _, n := range normals {
			samples = append(samples, wallSample{v, n, -1})
		}
	}
	for ti := range b.tris {
		tr := &b.tris[ti]
		if tr.Normal.LenSq() < 1e-12 {
			continue
		}
		samples = append(samples, wallSample{tr.V[0].Add(tr.V[1]).Add(tr.V[2]).Scale(1.0 / 3.0), tr.Normal, ti})
	}
	return samples
}

// wallHit is a wall sample whose ray found the far side of the wall, d away.
type wallHit struct {
	s wallSample
	d float64
}

// facingCos is the least a face must turn towards a ray, or away from it, to end what the ray crosses rather than graze it.
const facingCos = 0.2

// wallAcrossCos is the cosine of the angle, about 25 degrees, within which two faces lie across a wall from each other rather than form a wedge. It is under the 30 degrees between an ISO thread's flank and its end.
const wallAcrossCos = 0.9

// wallAcross casts from surface point p along dir to the far side: with facing 1, through the material until it leaves by a face turned along dir; with facing -1, through the air until it reaches a face turned back against dir. Only such a face counts as the far side, not a grazing hit on a neighbouring bevel or corner face, and through the material not a face that p itself lies on. across is whether the two sides lie across from each other, within wallAcrossCos: where they meet at an angle the material always thins to nothing at the edge, so it is no wall however thin it measures.
func (b *TriBVH) wallAcross(p, dir Vec3, facing float64) (dist float64, across, ok bool) {
	eps := math.Max(b.nodes[0].bounds.Size().Len()*1e-7, 1e-9)
	h := b.Raycast(p.Add(dir.Scale(eps)), dir, eps, math.Inf(1))
	turned := h.Normal.Dot(dir) * facing
	if !h.Hit || turned <= facingCos {
		return 0, false, false
	}
	if v := b.tris[h.TriIndex].V; facing > 0 && p.Sub(closestOnTri(p, v[0], v[1], v[2])).LenSq() <= eps*eps {
		return 0, false, false
	}
	return h.Dist + eps, turned > wallAcrossCos, true
}

func WallThicknessBVH(b *TriBVH, thin float64) WallThicknessReport {
	if len(b.tris) == 0 {
		return WallThicknessReport{}
	}
	var hits []wallHit
	for _, s := range wallSamples(b) {
		if d, across, ok := b.wallAcross(s.p, s.n.Neg(), 1); ok && across {
			hits = append(hits, wallHit{s, d})
		}
	}
	if len(hits) == 0 {
		return WallThicknessReport{}
	}
	slices.SortStableFunc(hits, func(x, y wallHit) int { return cmp.Compare(x.d, y.d) })
	n := len(hits)
	med := hits[n/2].d
	if n%2 == 0 {
		med = 0.5 * (hits[n/2-1].d + hits[n/2].d)
	}
	rep := WallThicknessReport{
		Min:     hits[0].d,
		P05:     hits[(n-1)*5/100].d,
		Median:  med,
		Samples: n,
		MinAt:   hits[0].s.p,
	}
	if thin > 0 {
		rep.Thin, _ = slices.BinarySearchFunc(hits, thin, func(x wallHit, t float64) int { return cmp.Compare(x.d, t) })
	}
	return rep
}
