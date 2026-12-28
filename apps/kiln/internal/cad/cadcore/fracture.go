package cadcore

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
)

// FractureInnerMaterialName is the default material name assigned to newly created
// interior cut faces produced by Voronoi cell fracture.
const FractureInnerMaterialName = "fracture_inner"

// FractureOptions configures 3D Voronoi cell fracture of a watertight PolyMesh.
type FractureOptions struct {
	// Pieces is the target number of Voronoi cells (>= 1; 0 defaults to 8).
	Pieces int
	// Seed controls deterministic Voronoi point placement.
	Seed int64
	// Impact optionally concentrates smaller shards near a world-space impact point.
	Impact *Vec3
	// ImpactBias controls how strongly seeds cluster around Impact, in [0, 1].
	// Ignored when Impact is nil.
	ImpactBias float64
	// Margin shifts every Voronoi bisector plane inward by Margin/2, leaving a Margin
	// gap between adjacent shards so rigid-body physics engines do not interpenetrate.
	Margin float64
	// Explode offsets each shard's Position outward from the input mesh center by Explode
	// while keeping CenterOfMass at the rest-pose location.
	Explode float64
	// InnerMaterial is the material name assigned to newly created interior cut faces.
	// Empty defaults to FractureInnerMaterialName.
	InnerMaterial string
}

// FractureShard is one watertight fractured piece whose Mesh vertices are translated so
// its local origin (0, 0, 0) lies at its own volumetric center of mass.
type FractureShard struct {
	Name         string
	Mesh         *PolyMesh
	CenterOfMass Vec3
	Position     Vec3
	Volume       float64
	SurfaceArea  float64
	Bounds       BBox
	Triangles    int
	Vertices     int
	Watertight   bool
	// Solids are the closed solids Mesh joins, in Mesh's space, when the shard is made of more than one, as a cell of a crate of touching planks is; nil when Mesh is a single solid. FractureSolids fractures them again.
	Solids []*PolyMesh
}

// FractureResult holds all generated shards and aggregate metrics from Fracture.
type FractureResult struct {
	Shards      []FractureShard
	Seeds       []Vec3
	InputVolume float64
	TotalVolume float64
	InputBounds BBox
}

// Fracture partitions a closed outward watertight PolyMesh into 3D Voronoi cell shards.
// Each shard is intersected against its convex Voronoi cell via manifold CSG boolean so
// concave and multi-genus meshes produce watertight pieces with interior cut faces tagged
// with opts.InnerMaterial.
func Fracture(m *PolyMesh, opts FractureOptions) (*FractureResult, error) {
	if m == nil {
		return nil, fmt.Errorf("fracture: input mesh is empty")
	}
	return FractureSolids([]*PolyMesh{m}, opts)
}

// FractureSolids is Fracture for a prop built of several closed solids that touch or overlap, such as the planks of a crate, which welded together are no closed surface: one set of Voronoi cells cuts each solid on its own, and the pieces a cell holds that touch each other are one shard. Solids that overlap count their common volume twice, so unite those first.
func FractureSolids(solids []*PolyMesh, opts FractureOptions) (*FractureResult, error) {
	if len(solids) == 0 || slices.ContainsFunc(solids, func(m *PolyMesh) bool { return m == nil || len(m.Faces) == 0 }) {
		return nil, fmt.Errorf("fracture: input mesh is empty")
	}
	if opts.Pieces == 0 {
		opts.Pieces = 8
	}
	if opts.Pieces < 1 {
		return nil, fmt.Errorf("fracture: pieces must be >= 1, got %d", opts.Pieces)
	}
	if math.IsNaN(opts.ImpactBias) || math.IsInf(opts.ImpactBias, 0) || opts.ImpactBias < 0 || opts.ImpactBias > 1 {
		return nil, fmt.Errorf("fracture: impact bias must be in [0, 1], got %v", opts.ImpactBias)
	}
	if math.IsNaN(opts.Margin) || math.IsInf(opts.Margin, 0) || opts.Margin < 0 {
		return nil, fmt.Errorf("fracture: margin must be >= 0, got %v", opts.Margin)
	}
	if math.IsNaN(opts.Explode) || math.IsInf(opts.Explode, 0) || opts.Explode < 0 {
		return nil, fmt.Errorf("fracture: explode must be >= 0, got %v", opts.Explode)
	}

	innerMat := opts.InnerMaterial
	if innerMat == "" {
		innerMat = FractureInnerMaterialName
	}

	var solidVol float64
	shells := 0
	inputBounds := EmptyBBox()
	solidBounds := make([]BBox, len(solids))
	for i, m := range solids {
		topo := m.CheckTopology()
		if !topo.Watertight || topo.NonManifoldEdges > 0 || topo.OrientationErrors > 0 || topo.Volume <= 0 {
			return nil, fmt.Errorf("fracture: input mesh is not a closed outward solid (boundary=%d, nonManifold=%d, orientErr=%d, volume=%.6g)",
				topo.BoundaryEdges, topo.NonManifoldEdges, topo.OrientationErrors, topo.Volume)
		}
		solidVol += topo.Volume
		shells += topo.Shells
		solidBounds[i] = m.Bounds()
		inputBounds.ExpandBox(solidBounds[i])
	}
	m := mergeSolids(solids)

	inputCenter, inputVol := meshCenterOfMass(m)
	if inputVol <= 0 {
		inputVol = solidVol
		inputCenter = inputBounds.Center()
	}

	// Single-piece fast path: no Voronoi cuts required.
	if opts.Pieces == 1 {
		pieces := make([]*PolyMesh, len(solids))
		for i, p := range solids {
			pieces[i] = p.Clone()
		}
		shard := newFractureShard(pieces, inputCenter, inputVol)
		shard.Name, shard.Position = "shard_000", inputCenter
		shard.Bounds.Min = shard.Bounds.Min.Add(inputCenter)
		shard.Bounds.Max = shard.Bounds.Max.Add(inputCenter)
		return &FractureResult{
			Shards:      []FractureShard{shard},
			Seeds:       []Vec3{inputCenter},
			InputVolume: inputVol,
			TotalVolume: inputVol,
			InputBounds: inputBounds,
		}, nil
	}

	// Build BVH over input mesh for exact inside/outside seed point sampling.
	welder := newPointWelder(csgWeldEps / normScale(inputBounds))
	_, bvhTris := meshToCSGTris(m, 0, welder)
	bvh := NewTriBVH(bvhTris)

	seeds := generateVoronoiSeeds(bvh, bvhTris, inputBounds, opts.Pieces, opts.Seed, opts.Impact, opts.ImpactBias)
	if len(seeds) < 2 {
		return nil, fmt.Errorf("fracture: failed to sample interior Voronoi seed points")
	}

	diag := inputBounds.Size().Len()
	pad := max(diag*0.15, 1e-3)
	paddedBounds := BBox{
		Min: inputBounds.Min.Sub(Vec3{pad, pad, pad}),
		Max: inputBounds.Max.Add(Vec3{pad, pad, pad}),
	}

	minShardVol := inputVol * 1e-9
	var shards []FractureShard
	var totalVol float64

	for i := range seeds {
		cell := buildVoronoiCell(seeds, i, paddedBounds, opts.Margin, innerMat)
		if cell == nil {
			continue
		}
		cellBounds := cell.Bounds()
		var pieces []*PolyMesh
		for si, solid := range solids {
			if !BoxesOverlap(solidBounds[si], cellBounds, 1e-6) {
				continue
			}
			piece, err := Boolean(solid, cell, BoolIntersect)
			for try := 1; try <= fractureCellRetries && err != nil && !fractureCellMissed(err); try++ {
				// A side that passes almost exactly through a vertex or a sliver of the solid can leave the cut open, and one moved in by less than anyone can see does not.
				nudged := buildVoronoiCell(seeds, i, paddedBounds, opts.Margin+float64(try)*2e-5*diag, innerMat)
				if nudged == nil {
					break
				}
				piece, err = Boolean(solid, nudged, BoolIntersect)
			}
			if err != nil {
				// Skip cells that do not intersect a concave solid or vanished due to margin.
				if fractureCellMissed(err) {
					continue
				}
				return nil, fmt.Errorf("fracture cell %d: %w", i, err)
			}
			// Split disconnected shells (possible on concave meshes) so every shard is a single rigid body.
			for _, sh := range splitConnectedShells(piece) {
				if st := sh.CheckTopology(); st.Watertight && st.Volume > minShardVol {
					pieces = append(pieces, sh)
				}
			}
		}

		groups := make([][]*PolyMesh, 0, len(pieces))
		if shells == 1 {
			for _, sh := range pieces {
				groups = append(groups, []*PolyMesh{sh})
			}
		} else {
			groups = touchingSolids(pieces, 1e-6*diag)
		}
		for _, g := range groups {
			com, vol := meshCenterOfMass(mergeSolids(g))
			if vol <= minShardVol {
				continue
			}

			pos := com
			if opts.Explode > 0 {
				dir := com.Sub(inputCenter)
				if dir.LenSq() < 1e-18 {
					dir = fallbackExplodeDir(len(shards))
				} else {
					dir = dir.Norm()
				}
				pos = com.Add(dir.Scale(opts.Explode))
			}

			shard := newFractureShard(g, com, vol)
			shard.Name, shard.Position = fmt.Sprintf("shard_%03d", len(shards)), pos
			shard.Bounds.Min = shard.Bounds.Min.Add(pos)
			shard.Bounds.Max = shard.Bounds.Max.Add(pos)
			shards = append(shards, shard)
			totalVol += vol
		}
	}

	if len(shards) == 0 {
		return nil, fmt.Errorf("fracture: no valid shards produced (margin may exceed mesh thickness)")
	}

	return &FractureResult{
		Shards:      shards,
		Seeds:       seeds,
		InputVolume: inputVol,
		TotalVolume: totalVol,
		InputBounds: inputBounds,
	}, nil
}

// fractureCellRetries is how many times a Voronoi cell that fails to cut a solid is moved in a little and tried again.
const fractureCellRetries = 6

// fractureCellMissed reports whether err is that of a cell with none of the solid in it.
func fractureCellMissed(err error) bool {
	return strings.Contains(err.Error(), "empty geometry") || strings.Contains(err.Error(), "disjoint")
}

// mergeSolids joins solids into one mesh with a shell each, or returns the only one itself.
func mergeSolids(solids []*PolyMesh) *PolyMesh {
	if len(solids) == 1 {
		return solids[0]
	}
	m := NewPolyMesh()
	for _, s := range solids {
		m.Merge(s)
	}
	return m
}

// newFractureShard makes the shard of the closed solids pieces, which it moves so com, their common center of mass, is the origin; Bounds is left around that origin.
func newFractureShard(pieces []*PolyMesh, com Vec3, vol float64) FractureShard {
	sh := FractureShard{CenterOfMass: com, Volume: vol, Watertight: true}
	for _, p := range pieces {
		t := p.CheckTopology()
		p.Translate(com.Neg())
		sh.SurfaceArea += t.SurfaceArea
		sh.Triangles += t.Triangles
		sh.Vertices += t.Vertices
		sh.Watertight = sh.Watertight && t.Watertight
	}
	sh.Mesh = mergeSolids(pieces)
	sh.Bounds = sh.Mesh.Bounds()
	if len(pieces) > 1 {
		sh.Solids = pieces
	}
	return sh
}

// touchingSolids groups the solids that come within tol of each other, directly or through others between them, each group in the order of solids.
func touchingSolids(solids []*PolyMesh, tol float64) [][]*PolyMesh {
	bvhs := make([]*TriBVH, len(solids))
	bounds := make([]BBox, len(solids))
	group := make([]int, len(solids))
	for i, m := range solids {
		bvhs[i], bounds[i], group[i] = BuildMeshBVH(m), m.Bounds(), i
	}
	for i := range solids {
		for j := range i {
			gi, gj := group[i], group[j]
			if gi == gj || !BoxesOverlap(bounds[i], bounds[j], tol) || bvhs[i].MinDistance(bvhs[j]) > tol && !bvhs[i].Inside(solids[j].Verts[0]) && !bvhs[j].Inside(solids[i].Verts[0]) {
				continue
			}
			for k := range i + 1 {
				if group[k] == max(gi, gj) {
					group[k] = min(gi, gj)
				}
			}
		}
	}
	var out [][]*PolyMesh
	at := map[int]int{}
	for i, g := range group {
		k, ok := at[g]
		if !ok {
			k = len(out)
			at[g] = k
			out = append(out, nil)
		}
		out[k] = append(out[k], solids[i])
	}
	return out
}

// meshCenterOfMass computes the exact volumetric center of mass and signed volume of a closed
// outward PolyMesh, shifting vertices by the bounding-box center for numerical stability.
func meshCenterOfMass(m *PolyMesh) (Vec3, float64) {
	ref := m.Bounds().Center()
	var totalVol float64
	var weightedSum Vec3
	for _, f := range m.Faces {
		if len(f.Verts) < 3 {
			continue
		}
		for _, t := range m.TriangulateFace(f.Verts) {
			q0 := m.Verts[t[0]].Sub(ref)
			q1 := m.Verts[t[1]].Sub(ref)
			q2 := m.Verts[t[2]].Sub(ref)
			v6 := q0.Dot(q1.Cross(q2))
			totalVol += v6
			weightedSum = weightedSum.Add(q0.Add(q1).Add(q2).Scale(v6))
		}
	}
	vol := totalVol / 6.0
	if math.Abs(totalVol) < 1e-24 {
		return ref, vol
	}
	com := ref.Add(weightedSum.Scale(1.0 / (4.0 * totalVol)))
	return com, vol
}

// generateVoronoiSeeds deterministically samples n interior seed points inside bvh.
// When impact != nil and impactBias > 0, seeds are biased toward clustering near *impact.
func generateVoronoiSeeds(bvh *TriBVH, tris []BVHTri, bb BBox, n int, seed int64, impact *Vec3, impactBias float64) []Vec3 {
	rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15))
	sz := bb.Size()
	diag := sz.Len()
	minDistSq := (diag * 1e-4) * (diag * 1e-4)

	seeds := make([]Vec3, 0, n)
	tooClose := func(p Vec3) bool {
		for _, s := range seeds {
			if s.Sub(p).LenSq() < minDistSq {
				return true
			}
		}
		return false
	}

	sampleUniformBox := func() Vec3 {
		return Vec3{
			X: bb.Min.X + rng.Float64()*sz.X,
			Y: bb.Min.Y + rng.Float64()*sz.Y,
			Z: bb.Min.Z + rng.Float64()*sz.Z,
		}
	}

	sampleUnitSphere := func() Vec3 {
		for range 16 {
			u := rng.Float64()*2 - 1
			v := rng.Float64()*2 - 1
			w := rng.Float64()*2 - 1
			lSq := u*u + v*v + w*w
			if lSq > 1e-12 && lSq <= 1 {
				return Vec3{u, v, w}.Scale(1.0 / math.Sqrt(lSq))
			}
		}
		return Vec3{1, 0, 0}
	}

	for len(seeds) < n {
		placed := false
		wantImpact := impact != nil && impactBias > 0 && rng.Float64() < impactBias

		for range 64 {
			var p Vec3
			if wantImpact {
				dir := sampleUnitSphere()
				// Power-law radial distribution pulls seeds tighter around impact as bias increases.
				r := diag * 0.5 * math.Pow(rng.Float64(), 1.0+2.0*impactBias)
				p = impact.Add(dir.Scale(r))
				if !boxContainsPoint(bb, p, 0) {
					continue
				}
			} else {
				p = sampleUniformBox()
			}
			if !tooClose(p) && bvh.WindingNumber(p) > 0.5 {
				seeds = append(seeds, p)
				placed = true
				break
			}
		}
		if placed {
			continue
		}

		// Fallback for thin-walled or sparse meshes: nudge inward from random surface triangles.
		if len(tris) > 0 {
			for range 64 {
				t := &tris[rng.IntN(len(tris))]
				r1 := math.Sqrt(rng.Float64())
				r2 := rng.Float64()
				p := t.V[0].Scale(1 - r1).Add(t.V[1].Scale(r1 * (1 - r2))).Add(t.V[2].Scale(r1 * r2))
				step := diag * (1e-4 + 0.02*rng.Float64())
				cand := p.Sub(t.Normal.Scale(step))
				if !tooClose(cand) && bvh.WindingNumber(cand) > 0.5 {
					seeds = append(seeds, cand)
					placed = true
					break
				}
			}
		}
		if !placed {
			// Last-resort fallback: accept a unique point inside bb so we never loop forever.
			p := sampleUniformBox()
			if !tooClose(p) {
				seeds = append(seeds, p)
			} else {
				break
			}
		}
	}
	return seeds
}

type convexFace struct {
	verts []Vec3
}

// buildVoronoiCell constructs the exact 3D convex Voronoi cell for seeds[idx] by clipping
// paddedBounds against the bisector half-spaces of all neighboring seeds, optionally inset
// by margin/2 on each bisector plane.
func buildVoronoiCell(seeds []Vec3, idx int, paddedBounds BBox, margin float64, innerMat string) *PolyMesh {
	origin := seeds[idx]
	diag := paddedBounds.Size().Len()
	planeEps := 1e-9 * max(1.0, diag)
	weldEps := 1e-7 * max(1.0, diag)

	// Sort other seeds by squared distance to origin so close neighbors clip first
	// and far neighbors can be pruned once their bisector cannot reach the cell.
	type neighbor struct {
		idx    int
		distSq float64
	}
	neighbors := make([]neighbor, 0, len(seeds)-1)
	for j, s := range seeds {
		if j == idx {
			continue
		}
		neighbors = append(neighbors, neighbor{
			idx:    j,
			distSq: s.Sub(origin).LenSq(),
		})
	}
	slices.SortFunc(neighbors, func(a, b neighbor) int {
		return cmp.Or(cmp.Compare(a.distSq, b.distSq), cmp.Compare(a.idx, b.idx))
	})

	faces := bboxConvexFaces(paddedBounds)
	maxRadiusSq := maxFaceVertDistSq(faces, origin)

	for _, nb := range neighbors {
		// If the bisector plane distance (d/2 - margin/2) exceeds the farthest cell vertex,
		// neither this seed nor any farther seed can intersect the cell.
		dist := math.Sqrt(nb.distSq)
		if dist <= planeEps {
			continue
		}
		bisectorDist := 0.5*dist - 0.5*margin
		if bisectorDist > 0 && bisectorDist*bisectorDist > maxRadiusSq+planeEps {
			break
		}

		s := seeds[nb.idx]
		normal := s.Sub(origin).Scale(1.0 / dist)
		mid := origin.Add(s).Scale(0.5)
		if margin > 0 {
			mid = mid.Sub(normal.Scale(0.5 * margin))
		}

		var clipped bool
		faces, clipped = clipConvexPolyhedron(faces, mid, normal, planeEps, weldEps)
		if len(faces) < 4 {
			return nil
		}
		if clipped {
			maxRadiusSq = maxFaceVertDistSq(faces, origin)
		}
	}

	return convexFacesToPolyMesh(faces, weldEps, innerMat)
}

func bboxConvexFaces(b BBox) []convexFace {
	x0, y0, z0 := b.Min.X, b.Min.Y, b.Min.Z
	x1, y1, z1 := b.Max.X, b.Max.Y, b.Max.Z
	return []convexFace{
		// -X
		{verts: []Vec3{{x0, y0, z0}, {x0, y0, z1}, {x0, y1, z1}, {x0, y1, z0}}},
		// +X
		{verts: []Vec3{{x1, y0, z0}, {x1, y1, z0}, {x1, y1, z1}, {x1, y0, z1}}},
		// -Y
		{verts: []Vec3{{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1}}},
		// +Y
		{verts: []Vec3{{x0, y1, z0}, {x0, y1, z1}, {x1, y1, z1}, {x1, y1, z0}}},
		// -Z
		{verts: []Vec3{{x0, y0, z0}, {x0, y1, z0}, {x1, y1, z0}, {x1, y0, z0}}},
		// +Z
		{verts: []Vec3{{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1}}},
	}
}

func maxFaceVertDistSq(faces []convexFace, origin Vec3) float64 {
	best := 0.0
	for _, f := range faces {
		for _, v := range f.verts {
			if d := v.Sub(origin).LenSq(); d > best {
				best = d
			}
		}
	}
	return best
}

// clipConvexPolyhedron clips a convex polyhedron against the half-space (p - planePt) · planeN <= 0,
// capping the cut plane with a single outward-oriented convex polygon.
func clipConvexPolyhedron(faces []convexFace, planePt, planeN Vec3, planeEps, weldEps float64) ([]convexFace, bool) {
	out := make([]convexFace, 0, len(faces)+1)
	var capPts []Vec3
	anyOutside := false
	weldSq := weldEps * weldEps

	for _, f := range faces {
		n := len(f.verts)
		if n < 3 {
			continue
		}
		dists := make([]float64, n)
		allIn := true
		allOut := true
		for i, v := range f.verts {
			d := v.Sub(planePt).Dot(planeN)
			dists[i] = d
			if d > planeEps {
				allIn = false
				anyOutside = true
			}
			if d <= planeEps {
				allOut = false
			}
		}
		if allOut {
			continue
		}
		if allIn {
			for i, v := range f.verts {
				if math.Abs(dists[i]) <= planeEps {
					capPts = append(capPts, v)
				}
			}
			out = append(out, f)
			continue
		}

		// Sutherland-Hodgman polygon clip against d <= 0.
		clipped := make([]Vec3, 0, n+1)
		for i := range n {
			j := (i + 1) % n
			a, b := f.verts[i], f.verts[j]
			da, db := dists[i], dists[j]
			aIn := da <= planeEps
			bIn := db <= planeEps

			if aIn {
				clipped = append(clipped, a)
				if math.Abs(da) <= planeEps {
					capPts = append(capPts, a)
				}
			}
			if aIn != bIn {
				t := da / (da - db)
				q := a.Lerp(b, t)
				clipped = append(clipped, q)
				capPts = append(capPts, q)
			}
		}
		clipped = dedupPolygonVerts(clipped, weldSq)
		if len(clipped) >= 3 {
			out = append(out, convexFace{verts: clipped})
		}
	}

	if !anyOutside {
		return faces, false
	}
	if len(out) < 3 {
		return nil, true
	}

	// Build the cap polygon on the cut plane with outward CCW winding around planeN.
	uniqueCap := dedupUnorderedPoints(capPts, weldSq)
	if len(uniqueCap) >= 3 {
		var cent Vec3
		for _, p := range uniqueCap {
			cent = cent.Add(p)
		}
		cent = cent.Scale(1.0 / float64(len(uniqueCap)))

		uAxis, vAxis := orthoPlaneBasis(planeN)
		type angPt struct {
			p   Vec3
			ang float64
		}
		ordered := make([]angPt, len(uniqueCap))
		for i, p := range uniqueCap {
			d := p.Sub(cent)
			ordered[i] = angPt{
				p:   p,
				ang: math.Atan2(d.Dot(vAxis), d.Dot(uAxis)),
			}
		}
		slices.SortFunc(ordered, func(a, b angPt) int {
			return cmp.Compare(a.ang, b.ang)
		})
		capVerts := make([]Vec3, len(ordered))
		for i, ap := range ordered {
			capVerts[i] = ap.p
		}
		out = append(out, convexFace{verts: capVerts})
	}
	return out, true
}

func dedupPolygonVerts(verts []Vec3, epsSq float64) []Vec3 {
	if len(verts) == 0 {
		return nil
	}
	out := make([]Vec3, 0, len(verts))
	for _, v := range verts {
		if len(out) > 0 && out[len(out)-1].Sub(v).LenSq() <= epsSq {
			continue
		}
		out = append(out, v)
	}
	if len(out) > 1 && out[0].Sub(out[len(out)-1]).LenSq() <= epsSq {
		out = out[:len(out)-1]
	}
	return out
}

func dedupUnorderedPoints(pts []Vec3, epsSq float64) []Vec3 {
	out := make([]Vec3, 0, len(pts))
	for _, p := range pts {
		dup := false
		for _, q := range out {
			if p.Sub(q).LenSq() <= epsSq {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, p)
		}
	}
	return out
}

// orthoPlaneBasis returns unit vectors (u, v) spanning the plane with normal n such that u × v = n.
func orthoPlaneBasis(n Vec3) (Vec3, Vec3) {
	ref := Vec3{1, 0, 0}
	if math.Abs(n.X) > 0.9 {
		ref = Vec3{0, 1, 0}
	}
	u := ref.Cross(n).Norm()
	v := n.Cross(u).Norm()
	return u, v
}

func convexFacesToPolyMesh(faces []convexFace, weldEps float64, innerMat string) *PolyMesh {
	w := newPointWelder(weldEps)
	pm := NewPolyMesh()
	faceIndices := make([][]int, 0, len(faces))

	for _, f := range faces {
		idxs := make([]int, 0, len(f.verts))
		for _, v := range f.verts {
			vi := w.Add(v)
			if len(idxs) > 0 && idxs[len(idxs)-1] == vi {
				continue
			}
			idxs = append(idxs, vi)
		}
		if len(idxs) > 1 && idxs[0] == idxs[len(idxs)-1] {
			idxs = idxs[:len(idxs)-1]
		}
		if len(idxs) < 3 {
			continue
		}
		faceIndices = append(faceIndices, idxs)
	}
	if len(faceIndices) < 4 {
		return nil
	}
	pm.Verts = slices.Clone(w.pts)
	for _, idxs := range faceIndices {
		fi := pm.AddFace(idxs, "inner", false)
		pm.Faces[fi].Material = innerMat
	}
	pm.MarkAllEdgesSharp(1.0)
	pm.EnsureOutwardWinding()
	if rep := pm.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
		return nil
	}
	return pm
}

// splitConnectedShells splits m into its connected face components (shells).
// When m has only one connected component, it returns []*PolyMesh{m}.
func splitConnectedShells(m *PolyMesh) []*PolyMesh {
	if len(m.Faces) == 0 {
		return nil
	}
	canon := m.weldedVerts()
	parent := make([]int, len(m.Verts))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			if ra < rb {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}

	for _, f := range m.Faces {
		if len(f.Verts) < 3 {
			continue
		}
		c0 := canon[f.Verts[0]]
		for _, vi := range f.Verts[1:] {
			union(c0, canon[vi])
		}
	}

	compFaces := make(map[int][]int)
	var compOrder []int
	for fi, f := range m.Faces {
		if len(f.Verts) < 3 {
			continue
		}
		r := find(canon[f.Verts[0]])
		if _, ok := compFaces[r]; !ok {
			compOrder = append(compOrder, r)
		}
		compFaces[r] = append(compFaces[r], fi)
	}
	if len(compOrder) <= 1 {
		return []*PolyMesh{m}
	}

	out := make([]*PolyMesh, 0, len(compOrder))
	for _, r := range compOrder {
		fis := compFaces[r]
		if len(fis) < 4 {
			continue
		}
		sub := NewPolyMesh()
		vRemap := make(map[int]int)
		getV := func(vi int) int {
			if nv, ok := vRemap[vi]; ok {
				return nv
			}
			nv := sub.AddVert(m.Verts[vi])
			vRemap[vi] = nv
			return nv
		}
		for _, fi := range fis {
			f := m.Faces[fi]
			nv := make([]int, len(f.Verts))
			for i, vi := range f.Verts {
				nv[i] = getV(vi)
			}
			nfi := sub.AddFace(nv, f.Tag, f.Smooth)
			sub.Faces[nfi].Material = f.Material
			sub.Faces[nfi].Surface = f.Surface
			for i := range len(f.Verts) {
				a, b := f.Verts[i], f.Verts[(i+1)%len(f.Verts)]
				if w := m.EdgeCrease(a, b); w > 0 {
					sub.SetEdgeSharp(nv[i], nv[(i+1)%len(nv)], w)
				}
			}
		}
		out = append(out, sub)
	}
	return out
}

func fallbackExplodeDir(idx int) Vec3 {
	// Golden-angle Fibonacci sphere direction for deterministic fallback when com == center.
	phi := math.Pi * (3 - math.Sqrt(5))
	y := 1 - 2*float64((idx%17)+1)/18.0
	r := math.Sqrt(max(0, 1-y*y))
	theta := phi * float64(idx+1)
	return Vec3{X: math.Cos(theta) * r, Y: y, Z: math.Sin(theta) * r}.Norm()
}
