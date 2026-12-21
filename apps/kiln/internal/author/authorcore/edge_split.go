package authorcore

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultEdgeSplitAngleDeg is the default dihedral angle threshold in degrees (matching Blender's Edge Split modifier).
	DefaultEdgeSplitAngleDeg = 30.0

	esplitPosInvTol = 1e5  // 1e-5 m spatial quantization tolerance for coincident vertex grouping
	esplitUVEps     = 1e-4 // UV discontinuity tolerance
	esplitAttrEps   = 1e-4 // color and skin weight compatibility tolerance
	esplitAngleEps  = 1e-5 // floating-point tolerance in degrees for dihedral comparisons
)

// Edge split normal weightings: how much each face counts towards a smooth group's normal.
const (
	EdgeSplitWeightAreaAngle = "area-angle"
	EdgeSplitWeightArea      = "area"
	EdgeSplitWeightUniform   = "uniform"
)

// EdgeSplitOptions configures EdgeSplitMesh and EdgeSplitBuilt.
type EdgeSplitOptions struct {
	AngleDeg          float64
	AngleSet          bool
	SplitUVSeams      bool
	Reweld            bool
	ReweldSet         bool
	RecalcTangents    bool
	RecalcTangentsSet bool
	// Weight is EdgeSplitWeightAreaAngle (the default when empty), EdgeSplitWeightArea or EdgeSplitWeightUniform.
	Weight string
	// WeldUVSeams lets a smooth group share one vertex across a UV seam, keeping the first corner's UVs; it cannot be combined with SplitUVSeams.
	WeldUVSeams bool
	// Marks are edge marks in world space (mesh space for EdgeSplitMesh); their sharp edges split whatever their angle, and EdgeSplitBuiltMarks carries every mark onto the result.
	Marks []edgemarks.Edge
}

// DefaultEdgeSplitOptions returns Blender-matching defaults for Edge Split:
// 30-degree crease angle, UV seams off, reweld on, tangent recalculation on.
func DefaultEdgeSplitOptions() EdgeSplitOptions {
	return EdgeSplitOptions{
		AngleDeg:          DefaultEdgeSplitAngleDeg,
		AngleSet:          true,
		SplitUVSeams:      false,
		Reweld:            true,
		ReweldSet:         true,
		RecalcTangents:    true,
		RecalcTangentsSet: true,
	}
}

func (o *EdgeSplitOptions) esplitNormalize() error {
	if !o.AngleSet && o.AngleDeg == 0 {
		o.AngleDeg = DefaultEdgeSplitAngleDeg
	}
	if math.IsNaN(o.AngleDeg) || math.IsInf(o.AngleDeg, 0) || o.AngleDeg < 0 || o.AngleDeg > 180 {
		return fmt.Errorf("edgesplit: angle must be in [0, 180], got %v", o.AngleDeg)
	}
	if !o.ReweldSet {
		o.Reweld = true
	}
	if !o.RecalcTangentsSet {
		o.RecalcTangents = true
	}
	switch o.Weight {
	case "", EdgeSplitWeightAreaAngle, EdgeSplitWeightArea, EdgeSplitWeightUniform:
	default:
		return fmt.Errorf("edgesplit: weight must be area-angle, area or uniform, got %q", o.Weight)
	}
	if o.WeldUVSeams && o.SplitUVSeams {
		return errors.New("edgesplit: weld-uv-seams cannot be combined with split-uv-seams")
	}
	return nil
}

// EdgeSplitReport summarizes the topology and shading groups produced by EdgeSplitMesh or EdgeSplitBuilt.
type EdgeSplitReport struct {
	AngleDeg       float64 `json:"angleDeg"`
	SplitUVSeams   bool    `json:"splitUVSeams"`
	VerticesBefore int     `json:"verticesBefore"`
	VerticesAfter  int     `json:"verticesAfter"`
	SharpEdges     int     `json:"sharpEdges"`
	SmoothEdges    int     `json:"smoothEdges"`
	BoundaryEdges  int     `json:"boundaryEdges"`
	Triangles      int     `json:"triangles"`
	// MarkedEdges counts the input edges Options.Marks matched.
	MarkedEdges int `json:"markedEdges,omitempty"`
	// Weight is set when the normals use a weighting other than area-angle.
	Weight      string `json:"weight,omitempty"`
	WeldUVSeams bool   `json:"weldUVSeams,omitempty"`
}

type esplitPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type esplitEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type esplitEdgeUse struct {
	tri int
	vA  int
	vB  int
	sA  int
	sB  int
}

type esplitCorner struct {
	tri      int
	corner   int
	origVert int
}

type esplitPartStats struct {
	verticesBefore int
	verticesAfter  int
	sharpEdges     int
	smoothEdges    int
	boundaryEdges  int
	triangles      int
	markedEdges    int
}

// EdgeSplitMesh splits sharp edges exceeding opts.AngleDeg (and optionally UV seams) on a single render3d.Mesh,
// recomputing area/angle-weighted unit normals per smooth fan group and optional glTF tangents.
func EdgeSplitMesh(m render3d.Mesh, opts EdgeSplitOptions) (render3d.Mesh, EdgeSplitReport, error) {
	if err := opts.esplitNormalize(); err != nil {
		return render3d.Mesh{}, EdgeSplitReport{}, err
	}
	out := m
	var vc []math3d.Vec4
	var skin *scenemodel.PartSkin
	stats, _ := esplitProcessPart(&out, &vc, &skin, opts, esplitMarkCoord(math3d.Mat4Identity()))
	return out, EdgeSplitReport{
		AngleDeg:       opts.AngleDeg,
		SplitUVSeams:   opts.SplitUVSeams,
		Weight:         esplitReportWeight(opts.Weight),
		WeldUVSeams:    opts.WeldUVSeams,
		VerticesBefore: stats.verticesBefore,
		VerticesAfter:  stats.verticesAfter,
		SharpEdges:     stats.sharpEdges,
		SmoothEdges:    stats.smoothEdges,
		BoundaryEdges:  stats.boundaryEdges,
		Triangles:      stats.triangles,
		MarkedEdges:    stats.markedEdges,
	}, nil
}

// EdgeSplitBuilt applies Blender-style edge splitting and smooth-group normal computation across every drawable part of b in place.
func EdgeSplitBuilt(b *scenemodel.Built, opts EdgeSplitOptions) (EdgeSplitReport, error) {
	rep, _, err := EdgeSplitBuiltMarks(b, opts)
	return rep, err
}

// EdgeSplitBuiltMarks is EdgeSplitBuilt that also returns opts.Marks carried onto the split parts in world space; splitting moves no vertex, so every mark stays.
func EdgeSplitBuiltMarks(b *scenemodel.Built, opts EdgeSplitOptions) (EdgeSplitReport, []edgemarks.Edge, error) {
	if b == nil {
		return EdgeSplitReport{}, nil, errors.New("edgesplit: nil built scene")
	}
	if err := opts.esplitNormalize(); err != nil {
		return EdgeSplitReport{}, nil, err
	}
	var marks []edgemarks.Edge
	hit := make([]bool, len(opts.Marks))

	rep := EdgeSplitReport{
		AngleDeg:     opts.AngleDeg,
		SplitUVSeams: opts.SplitUVSeams,
		Weight:       esplitReportWeight(opts.Weight),
		WeldUVSeams:  opts.WeldUVSeams,
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		world := esplitMarkCoord(wm)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			origN := len(p.Mesh.Positions)
			if origN == 0 {
				continue
			}
			stats, srcIdx := esplitProcessPart(&p.Mesh, &p.VertexColors, &p.Skin, opts, world)
			if len(opts.Marks) > 0 {
				coords, edges := esplitSpatialEdges(&p.Mesh, true, world)
				marks = append(marks, edgemarks.Edges(coords, edgemarks.MatchHits(opts.Marks, coords, edges, hit))...)
			}
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			if len(srcIdx) > 0 {
				if targets := d.MorphTargets(pi); len(targets) > 0 {
					_ = d.SetMorphTargets(pi, esplitRemapMorphTargets(targets, srcIdx, origN))
				}
			}
			rep.VerticesBefore += stats.verticesBefore
			rep.VerticesAfter += stats.verticesAfter
			rep.SharpEdges += stats.sharpEdges
			rep.SmoothEdges += stats.smoothEdges
			rep.BoundaryEdges += stats.boundaryEdges
			rep.Triangles += stats.triangles
			rep.MarkedEdges += stats.markedEdges

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				esplitProcessPart(&lod.Mesh, &lod.VertexColors, &lod.Skin, opts, world)
				if len(lod.VertexColors) == len(lod.Mesh.Positions) && len(lod.Mesh.LinearColors) == len(lod.Mesh.Positions) {
					lod.Mesh.LinearColors = lod.VertexColors
				}
				lod.Vertices = uint32(len(lod.Mesh.Positions))
				lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
			}
		}
	}
	// Marks no part it split has, such as a hidden part's, are kept as they are.
	marks = append(marks, edgemarks.Unhit(opts.Marks, hit)...)
	return rep, edgemarks.Canonical(marks), nil
}

// esplitMarkCoord maps a mesh-space position to world space through wm, as every command reading or writing edge marks computes it.
func esplitMarkCoord(wm math3d.Mat4) func(math3d.Vec3) [3]float64 {
	return func(p math3d.Vec3) [3]float64 {
		w := wm.TransformPoint(p)
		return [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
	}
}

// esplitSpatialEdges is each spatial vertex's world position, from its first vertex, and the spatial edges of m's triangles, grouped as esplitGroupPositions groups them.
func esplitSpatialEdges(m *render3d.Mesh, reweld bool, world func(math3d.Vec3) [3]float64) ([][3]float64, [][2]uint32) {
	vertToSpatial, numSpatial := esplitGroupPositions(m.Positions, reweld)
	coords := make([][3]float64, numSpatial)
	seen := make([]bool, numSpatial)
	for v, s := range vertToSpatial {
		if !seen[s] {
			coords[s] = world(m.Positions[v])
			seen[s] = true
		}
	}
	var edges [][2]uint32
	for _, t := range esplitExtractTriangles(m) {
		for c := range 3 {
			if a, b := vertToSpatial[t[c]], vertToSpatial[t[(c+1)%3]]; a != b {
				edges = append(edges, [2]uint32{uint32(min(a, b)), uint32(max(a, b))})
			}
		}
	}
	return coords, edges
}

func esplitProcessPart(m *render3d.Mesh, vertexColors *[]math3d.Vec4, skin **scenemodel.PartSkin, opts EdgeSplitOptions, world func(math3d.Vec3) [3]float64) (esplitPartStats, []int) {
	origN := len(m.Positions)
	if origN == 0 {
		return esplitPartStats{}, nil
	}
	tris := esplitExtractTriangles(m)
	if len(tris) == 0 {
		return esplitPartStats{
			verticesBefore: origN,
			verticesAfter:  origN,
		}, nil
	}

	// Step 1: Group spatially coincident positions when reweld is enabled; otherwise keep each vertex distinct.
	vertToSpatial, numSpatial := esplitGroupPositions(m.Positions, opts.Reweld)

	// Step 2: Compute per-triangle geometric face normals, areas, and interior corner angles.
	numTris := len(tris)
	faceNormals := make([][3]float64, numTris)
	faceAreas := make([]float64, numTris)
	cornerAngles := make([][3]float64, numTris)
	for ti, tri := range tris {
		p0 := esplitVec3To64(m.Positions[tri[0]])
		p1 := esplitVec3To64(m.Positions[tri[1]])
		p2 := esplitVec3To64(m.Positions[tri[2]])
		faceNormals[ti], faceAreas[ti] = esplitTriangleNormalArea(p0, p1, p2)
		cornerAngles[ti][0] = esplitCornerAngle(p0, p1, p2)
		cornerAngles[ti][1] = esplitCornerAngle(p1, p2, p0)
		cornerAngles[ti][2] = esplitCornerAngle(p2, p0, p1)
	}

	// Step 3: Build spatial edge incidence map and per-spatial-vertex incident corner lists.
	edgeMap := make(map[esplitEdgeKey][]esplitEdgeUse, numTris*2)
	incCorners := make([][]esplitCorner, numSpatial)
	for ti, tri := range tris {
		for c := range 3 {
			v := int(tri[c])
			s := vertToSpatial[v]
			incCorners[s] = append(incCorners[s], esplitCorner{
				tri:      ti,
				corner:   c,
				origVert: v,
			})
			vNext := int(tri[(c+1)%3])
			sNext := vertToSpatial[vNext]
			if s == sNext {
				continue
			}
			key := esplitEdgeKey{A: s, B: sNext}
			if key.A > key.B {
				key.A, key.B = key.B, key.A
			}
			edgeMap[key] = append(edgeMap[key], esplitEdgeUse{
				tri: ti,
				vA:  v,
				vB:  vNext,
				sA:  s,
				sB:  sNext,
			})
		}
	}

	// Step 4: Classify every unique spatial edge in deterministic sorted order.
	edgeKeys := make([]esplitEdgeKey, 0, len(edgeMap))
	for k := range edgeMap {
		edgeKeys = append(edgeKeys, k)
	}
	sort.Slice(edgeKeys, func(i, j int) bool {
		if edgeKeys[i].A != edgeKeys[j].A {
			return edgeKeys[i].A < edgeKeys[j].A
		}
		return edgeKeys[i].B < edgeKeys[j].B
	})

	var marked map[[2]uint32]edgemarks.Mark
	if len(opts.Marks) > 0 {
		coords, edges := esplitSpatialEdges(m, opts.Reweld, world)
		marked = edgemarks.Match(opts.Marks, coords, edges)
	}

	hasUVs := len(m.UVs) == origN
	smoothLinks := make([][][2]int, numSpatial)
	var sharpEdges, smoothEdges, boundaryEdges int

	for _, key := range edgeKeys {
		uses := edgeMap[key]
		switch len(uses) {
		case 1:
			boundaryEdges++
		case 2:
			u0, u1 := uses[0], uses[1]
			sharp := marked[[2]uint32{uint32(key.A), uint32(key.B)}].Sharp || esplitEdgeIsSharp(u0, u1, faceNormals, faceAreas, m.UVs, hasUVs, opts)
			if sharp {
				sharpEdges++
			} else {
				smoothEdges++
				link := [2]int{u0.tri, u1.tri}
				smoothLinks[key.A] = append(smoothLinks[key.A], link)
				smoothLinks[key.B] = append(smoothLinks[key.B], link)
			}
		default:
			// Non-manifold edge: treat as sharp and do not smooth across it.
			sharpEdges++
		}
	}

	// Step 5: Partition incident corners around each spatial vertex into smooth fan groups,
	// compute area/angle-weighted smooth unit normals, and emit deduplicated output vertices.
	hasNormals := len(m.Normals) == origN
	hasUV2s := len(m.UV2s) == origN
	hasColors := len(m.Colors) == origN
	hasLinearColors := len(m.LinearColors) == origN
	hasTangents := len(m.Tangents) == origN && !opts.RecalcTangents
	hasVertexColors := vertexColors != nil && len(*vertexColors) == origN
	hasSkin := skin != nil && *skin != nil && len((*skin).Joints) == origN && len((*skin).Weights) == origN

	outPos := make([]math3d.Vec3, 0, origN)
	outNorm := make([]math3d.Vec3, 0, origN)
	var outUVs []math3d.Vec2
	if hasUVs {
		outUVs = make([]math3d.Vec2, 0, origN)
	}
	var outUV2s []math3d.Vec2
	if hasUV2s {
		outUV2s = make([]math3d.Vec2, 0, origN)
	}
	var outColors []core.Color
	if hasColors {
		outColors = make([]core.Color, 0, origN)
	}
	var outLinearColors []math3d.Vec4
	if hasLinearColors {
		outLinearColors = make([]math3d.Vec4, 0, origN)
	}
	var outTangents []math3d.Vec4
	if hasTangents {
		outTangents = make([]math3d.Vec4, 0, origN)
	}
	var outVertexColors []math3d.Vec4
	if hasVertexColors {
		outVertexColors = make([]math3d.Vec4, 0, origN)
	}
	var outSkin *scenemodel.PartSkin
	if hasSkin {
		outSkin = &scenemodel.PartSkin{
			Joints:  make([][4]uint16, 0, origN),
			Weights: make([]math3d.Vec4, 0, origN),
		}
	}

	srcIdx := make([]int, 0, origN)
	outIndices := make([]uint32, numTris*3)

	var vcolsSlice []math3d.Vec4
	if hasVertexColors {
		vcolsSlice = *vertexColors
	}
	var skinPtr *scenemodel.PartSkin
	if hasSkin {
		skinPtr = *skin
	}

	for s := range numSpatial {
		corners := incCorners[s]
		if len(corners) == 0 {
			continue
		}
		groups := esplitPartitionFan(corners, smoothLinks[s])
		for _, grp := range groups {
			normal := esplitComputeGroupNormal(grp, corners, faceNormals, faceAreas, cornerAngles, m.Normals, hasNormals, opts.Weight)
			// Sub-group corners by attribute compatibility so existing UV/color/skin seams are preserved
			// while still sharing the exact smooth fan normal.
			subGroups := esplitGroupByAttributes(grp, corners, m, vcolsSlice, skinPtr, opts.WeldUVSeams)
			for _, sub := range subGroups {
				repV := corners[sub[0]].origVert
				outIdx := uint32(len(outPos))
				outPos = append(outPos, m.Positions[repV])
				outNorm = append(outNorm, normal)
				if hasUVs {
					outUVs = append(outUVs, m.UVs[repV])
				}
				if hasUV2s {
					outUV2s = append(outUV2s, m.UV2s[repV])
				}
				if hasColors {
					outColors = append(outColors, m.Colors[repV])
				}
				if hasLinearColors {
					outLinearColors = append(outLinearColors, m.LinearColors[repV])
				}
				if hasTangents {
					outTangents = append(outTangents, m.Tangents[repV])
				}
				if hasVertexColors {
					outVertexColors = append(outVertexColors, vcolsSlice[repV])
				}
				if hasSkin {
					outSkin.Joints = append(outSkin.Joints, skinPtr.Joints[repV])
					outSkin.Weights = append(outSkin.Weights, skinPtr.Weights[repV])
				}
				srcIdx = append(srcIdx, repV)
				for _, localIdx := range sub {
					c := corners[localIdx]
					outIndices[c.tri*3+c.corner] = outIdx
				}
			}
		}
	}

	// Write back rebuilt mesh and attachments.
	m.Positions = outPos
	m.Normals = outNorm
	m.Indices = outIndices
	if hasUVs {
		m.UVs = outUVs
	} else {
		m.UVs = nil
	}
	if hasUV2s {
		m.UV2s = outUV2s
	} else {
		m.UV2s = nil
	}
	if hasColors {
		m.Colors = outColors
	} else {
		m.Colors = nil
	}
	if hasLinearColors {
		m.LinearColors = outLinearColors
	} else {
		m.LinearColors = nil
	}
	if hasTangents {
		m.Tangents = outTangents
	} else {
		m.Tangents = nil
	}
	if vertexColors != nil {
		if hasVertexColors {
			*vertexColors = outVertexColors
		} else {
			*vertexColors = nil
		}
	}
	if skin != nil {
		if hasSkin {
			*skin = outSkin
		} else {
			*skin = nil
		}
	}

	if opts.RecalcTangents {
		esplitRefreshTangents(m)
	}

	return esplitPartStats{
		verticesBefore: origN,
		verticesAfter:  len(outPos),
		sharpEdges:     sharpEdges,
		smoothEdges:    smoothEdges,
		boundaryEdges:  boundaryEdges,
		triangles:      numTris,
		markedEdges:    len(marked),
	}, srcIdx
}

func esplitExtractTriangles(m *render3d.Mesh) [][3]uint32 {
	n := uint32(len(m.Positions))
	if n < 3 {
		return nil
	}
	var tris [][3]uint32
	if len(m.Indices) >= 3 {
		nt := len(m.Indices) / 3
		tris = make([][3]uint32, 0, nt)
		for i := range nt {
			a, b, c := m.Indices[3*i], m.Indices[3*i+1], m.Indices[3*i+2]
			if a < n && b < n && c < n {
				tris = append(tris, [3]uint32{a, b, c})
			}
		}
		return tris
	}
	nt := int(n) / 3
	tris = make([][3]uint32, nt)
	for i := range nt {
		tris[i] = [3]uint32{uint32(3 * i), uint32(3*i + 1), uint32(3*i + 2)}
	}
	return tris
}

func esplitGroupPositions(positions []math3d.Vec3, reweld bool) ([]int, int) {
	n := len(positions)
	vertToSpatial := make([]int, n)
	if !reweld {
		for i := range n {
			vertToSpatial[i] = i
		}
		return vertToSpatial, n
	}
	grid := make(map[esplitPosKey]int, n)
	nextID := 0
	for i, p := range positions {
		k := esplitPosKey{
			X: int64(math.Round(float64(p.X) * esplitPosInvTol)),
			Y: int64(math.Round(float64(p.Y) * esplitPosInvTol)),
			Z: int64(math.Round(float64(p.Z) * esplitPosInvTol)),
		}
		id, ok := grid[k]
		if !ok {
			id = nextID
			grid[k] = id
			nextID++
		}
		vertToSpatial[i] = id
	}
	return vertToSpatial, nextID
}

func esplitVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func esplitTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	len2 := cx*cx + cy*cy + cz*cz
	if len2 <= 1e-24 {
		return [3]float64{}, 0
	}
	l := math.Sqrt(len2)
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func esplitCornerAngle(apex, p1, p2 [3]float64) float64 {
	ux, uy, uz := p1[0]-apex[0], p1[1]-apex[1], p1[2]-apex[2]
	vx, vy, vz := p2[0]-apex[0], p2[1]-apex[1], p2[2]-apex[2]
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	vl := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if ul <= 1e-12 || vl <= 1e-12 {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (ul * vl)
	if dot > 1 {
		dot = 1
	} else if dot < -1 {
		dot = -1
	}
	return math.Acos(dot)
}

func esplitEdgeIsSharp(u0, u1 esplitEdgeUse, faceNormals [][3]float64, faceAreas []float64, uvs []math3d.Vec2, hasUVs bool, opts EdgeSplitOptions) bool {
	if faceAreas[u0.tri] > 0 && faceAreas[u1.tri] > 0 {
		n0 := faceNormals[u0.tri]
		n1 := faceNormals[u1.tri]
		dot := n0[0]*n1[0] + n0[1]*n1[1] + n0[2]*n1[2]
		if dot > 1 {
			dot = 1
		} else if dot < -1 {
			dot = -1
		}
		dihedralDeg := math.Acos(dot) * (180.0 / math.Pi)
		if dihedralDeg > opts.AngleDeg+esplitAngleEps {
			return true
		}
	}
	if opts.SplitUVSeams && hasUVs {
		uv0A := uvs[u0.vA]
		uv0B := uvs[u0.vB]
		var uv1A, uv1B math3d.Vec2
		if u1.sA == u0.sA {
			uv1A = uvs[u1.vA]
			uv1B = uvs[u1.vB]
		} else {
			uv1A = uvs[u1.vB]
			uv1B = uvs[u1.vA]
		}
		if !esplitVec2Near(uv0A, uv1A, esplitUVEps) || !esplitVec2Near(uv0B, uv1B, esplitUVEps) {
			return true
		}
	}
	return false
}

func esplitPartitionFan(corners []esplitCorner, links [][2]int) [][]int {
	k := len(corners)
	if k <= 1 {
		if k == 0 {
			return nil
		}
		return [][]int{{0}}
	}
	adj := make([][]int, k)
	if len(links) > 0 {
		triToLocals := make(map[int][]int, k)
		for i, c := range corners {
			triToLocals[c.tri] = append(triToLocals[c.tri], i)
		}
		for _, link := range links {
			ls0 := triToLocals[link[0]]
			ls1 := triToLocals[link[1]]
			for _, i := range ls0 {
				for _, j := range ls1 {
					if i != j {
						adj[i] = append(adj[i], j)
						adj[j] = append(adj[j], i)
					}
				}
			}
		}
	}

	visited := make([]bool, k)
	var groups [][]int
	queue := make([]int, 0, k)
	for start := range k {
		if visited[start] {
			continue
		}
		visited[start] = true
		queue = queue[:0]
		queue = append(queue, start)
		var grp []int
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			grp = append(grp, cur)
			for _, nb := range adj[cur] {
				if !visited[nb] {
					visited[nb] = true
					queue = append(queue, nb)
				}
			}
		}
		sort.Ints(grp)
		groups = append(groups, grp)
	}
	return groups
}

func esplitComputeGroupNormal(grp []int, corners []esplitCorner, faceNormals [][3]float64, faceAreas []float64, cornerAngles [][3]float64, origNormals []math3d.Vec3, hasNormals bool, weight string) math3d.Vec3 {
	var sx, sy, sz float64
	for _, localIdx := range grp {
		c := corners[localIdx]
		area := faceAreas[c.tri]
		if area <= 0 {
			continue
		}
		var w float64
		switch weight {
		case EdgeSplitWeightArea:
			w = area
		case EdgeSplitWeightUniform:
			w = 1
		default:
			angle := cornerAngles[c.tri][c.corner]
			w = area * angle
			if w <= 1e-18 {
				w = angle
			}
			if w <= 1e-18 {
				w = area
			}
		}
		fn := faceNormals[c.tri]
		sx += fn[0] * w
		sy += fn[1] * w
		sz += fn[2] * w
	}
	l := math.Sqrt(sx*sx + sy*sy + sz*sz)
	if l > 1e-12 {
		return math3d.Vec3{
			X: float32(sx / l),
			Y: float32(sy / l),
			Z: float32(sz / l),
		}
	}
	// Fallback: first non-zero face normal in the group.
	for _, localIdx := range grp {
		c := corners[localIdx]
		if faceAreas[c.tri] > 0 {
			fn := faceNormals[c.tri]
			return math3d.Vec3{X: float32(fn[0]), Y: float32(fn[1]), Z: float32(fn[2])}
		}
	}
	if hasNormals && len(grp) > 0 {
		n := origNormals[corners[grp[0]].origVert]
		nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if nl > 1e-12 {
			return math3d.Vec3{X: float32(float64(n.X) / nl), Y: float32(float64(n.Y) / nl), Z: float32(float64(n.Z) / nl)}
		}
	}
	return math3d.Vec3{Y: 1}
}

func esplitGroupByAttributes(grp []int, corners []esplitCorner, m *render3d.Mesh, vertexColors []math3d.Vec4, skin *scenemodel.PartSkin, weldUVs bool) [][]int {
	if len(grp) <= 1 {
		return [][]int{grp}
	}
	var subs [][]int
	for _, localIdx := range grp {
		v := corners[localIdx].origVert
		placed := false
		for si := range subs {
			repV := corners[subs[si][0]].origVert
			if repV == v || esplitAttrsCompatible(repV, v, m, vertexColors, skin, weldUVs) {
				subs[si] = append(subs[si], localIdx)
				placed = true
				break
			}
		}
		if !placed {
			subs = append(subs, []int{localIdx})
		}
	}
	return subs
}

func esplitAttrsCompatible(a, b int, m *render3d.Mesh, vertexColors []math3d.Vec4, skin *scenemodel.PartSkin, weldUVs bool) bool {
	origN := len(m.Positions)
	if !weldUVs && len(m.UVs) == origN && !esplitVec2Near(m.UVs[a], m.UVs[b], esplitUVEps) {
		return false
	}
	if !weldUVs && len(m.UV2s) == origN && !esplitVec2Near(m.UV2s[a], m.UV2s[b], esplitUVEps) {
		return false
	}
	if len(m.Colors) == origN && m.Colors[a] != m.Colors[b] {
		return false
	}
	if len(m.LinearColors) == origN && !esplitVec4Near(m.LinearColors[a], m.LinearColors[b], esplitAttrEps) {
		return false
	}
	if len(vertexColors) == origN && !esplitVec4Near(vertexColors[a], vertexColors[b], esplitAttrEps) {
		return false
	}
	if skin != nil && len(skin.Joints) == origN && len(skin.Weights) == origN {
		if skin.Joints[a] != skin.Joints[b] {
			return false
		}
		if !esplitVec4Near(skin.Weights[a], skin.Weights[b], esplitAttrEps) {
			return false
		}
	}
	return true
}

func esplitVec2Near(a, b math3d.Vec2, eps float64) bool {
	return math.Abs(float64(a.X-b.X)) <= eps && math.Abs(float64(a.Y-b.Y)) <= eps
}

func esplitVec4Near(a, b math3d.Vec4, eps float64) bool {
	return math.Abs(float64(a.X-b.X)) <= eps &&
		math.Abs(float64(a.Y-b.Y)) <= eps &&
		math.Abs(float64(a.Z-b.Z)) <= eps &&
		math.Abs(float64(a.W-b.W)) <= eps
}

func esplitRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	if len(m.Tangents) > 0 {
		m.Tangents = nil
	}
}

func esplitRemapMorphTargets(targets []scenemodel.MorphTarget, srcIdx []int, origN int) []scenemodel.MorphTarget {
	out := make([]scenemodel.MorphTarget, len(targets))
	for ti, mt := range targets {
		cp := scenemodel.MorphTarget{Name: mt.Name}
		if len(mt.Positions) == origN {
			cp.Positions = make([]math3d.Vec3, len(srcIdx))
			for i, src := range srcIdx {
				cp.Positions[i] = mt.Positions[src]
			}
		}
		if len(mt.Normals) == origN {
			cp.Normals = make([]math3d.Vec3, len(srcIdx))
			for i, src := range srcIdx {
				cp.Normals[i] = mt.Normals[src]
			}
		}
		out[ti] = cp
	}
	return out
}

// esplitReportWeight leaves the default weighting out of the report so its JSON stays as it was.
func esplitReportWeight(w string) string {
	if w == EdgeSplitWeightAreaAngle {
		return ""
	}
	return w
}
