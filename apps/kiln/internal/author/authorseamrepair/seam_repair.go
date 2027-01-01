package authorseamrepair

import (
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair/holepaint"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func NewSeamMesh(m render3d.Mesh, vertexColors []math3d.Vec4, skin *scenemodel.PartSkin) authormeshchair.SeamMesh {
	n := len(m.Positions)
	sm := authormeshchair.SeamMesh{
		Positions: slices.Clone(m.Positions),
	}
	if m.FacesValid() {
		sm.Faces = meshfaces.Read(&m).Counts()
	}
	if len(m.Normals) == n {
		sm.Normals = slices.Clone(m.Normals)
	}
	if len(m.UVs) == n {
		sm.Uvs = slices.Clone(m.UVs)
	}
	if len(m.UV2s) == n {
		sm.Uv2s = slices.Clone(m.UV2s)
	}
	if len(m.Colors) == n {
		sm.Colors = slices.Clone(m.Colors)
	}
	if len(m.LinearColors) == n {
		sm.LinearColors = slices.Clone(m.LinearColors)
	}
	if len(m.Tangents) == n {
		sm.Tangents = slices.Clone(m.Tangents)
	}
	if len(vertexColors) == n {
		sm.VertexColors = slices.Clone(vertexColors)
	}
	if skin != nil && len(skin.Joints) == n && len(skin.Weights) == n {
		sm.Skin = &scenemodel.PartSkin{
			Joints:  slices.Clone(skin.Joints),
			Weights: slices.Clone(skin.Weights),
		}
	}

	if len(m.Indices) >= 3 {
		nt := len(m.Indices) / 3
		sm.Tris = make([][3]uint32, nt)
		for i := range nt {
			sm.Tris[i] = [3]uint32{m.Indices[3*i], m.Indices[3*i+1], m.Indices[3*i+2]}
		}
	} else if n >= 3 {
		nt := n / 3
		sm.Tris = make([][3]uint32, nt)
		for i := range nt {
			sm.Tris[i] = [3]uint32{uint32(3 * i), uint32(3*i + 1), uint32(3*i + 2)}
		}
	}
	return sm
}

// RepairMeshSeams runs the configured seam-repair, hole-fill, winding and weighted-normal passes on a single mesh.
func RepairMeshSeams(m render3d.Mesh, opts authormeshchair.SeamRepairOptions) (render3d.Mesh, authormeshchair.SeamRepairReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, authormeshchair.SeamRepairReport{}, err
	}
	sm := NewSeamMesh(m, nil, nil)
	rep := repairSeamParts([]*hfillPart{{sm: &sm}}, opts, nil)
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// RepairBuiltSeams runs the configured seam-repair passes on every visible drawable part of b in place, filling the holes of all of them together as HoleFillBuilt does, so a border between two materials is none.
func RepairBuiltSeams(b *scenemodel.Built, opts authormeshchair.SeamRepairOptions) (authormeshchair.SeamRepairReport, error) {
	if b == nil {
		return authormeshchair.SeamRepairReport{}, errors.New("seam: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return authormeshchair.SeamRepairReport{}, err
	}
	parts := seamParts(b)
	var paint *holepaint.Painter
	if opts.FillHoles {
		paint = holepaint.New(b)
	}
	rep := repairSeamParts(parts, opts, paint)
	paint.Finish()
	for _, hp := range parts {
		p := &hp.d.Parts[hp.pi]
		p.Mesh, p.VertexColors, p.Skin = hp.sm.ToMesh()
	}
	return rep, nil
}

// seamParts returns the meshes of b's visible parts for a repair.
func seamParts(b *scenemodel.Built) []*hfillPart {
	var parts []*hfillPart
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			parts = append(parts, newHFillPart(&sm, d, pi))
		}
	}
	return parts
}

// MeasureBuiltSeams counts what RepairBuiltSeams reports as Before, for a caller that edits b ahead of the repair.
func MeasureBuiltSeams(b *scenemodel.Built) authormeshchair.SeamMetrics {
	var m authormeshchair.SeamMetrics
	for _, p := range seamParts(b) {
		addSeamMetrics(&m, p.sm)
	}
	return m
}

func addSeamMetrics(m *authormeshchair.SeamMetrics, sm *authormeshchair.SeamMesh) {
	n := measureSeamMetrics(sm)
	m.Vertices += n.Vertices
	m.Triangles += n.Triangles
	m.BoundaryEdges += n.BoundaryEdges
	m.NonManifoldEdges += n.NonManifoldEdges
}

func repairSeamParts(parts []*hfillPart, opts authormeshchair.SeamRepairOptions, paint *holepaint.Painter) authormeshchair.SeamRepairReport {
	rep := authormeshchair.SeamRepairReport{Parts: len(parts)}
	// preWinding holds the triangles before the winding passes, so FlippedFaces counts the net flips of the faces that were there.
	preWinding := make([][][3]uint32, len(parts))
	for i, p := range parts {
		sm := p.sm
		addSeamMetrics(&rep.Before, sm)
		if opts.Weld {
			eps := opts.WeldEpsilon
			if eps <= authormeshchair.DefaultSeamWeldEpsilon && closedOnGrid(sm) {
				// There is no crack to weld, and joining corners this near each other could only pinch the surface.
				eps = 0
			}
			welded, collapsed := weldSeamVertices(sm, eps, opts.KeepUVSeams)
			rep.WeldedVertices += welded
			rep.DegenerateRemoved += collapsed
		}
		if opts.Clean {
			degen, dup, loose := cleanSeamMesh(sm, opts.CleanAreaEps)
			rep.DegenerateRemoved += degen
			rep.DuplicateFacesRemoved += dup
			rep.LooseVerticesRemoved += loose
		}
		preWinding[i] = slices.Clone(sm.Tris)
		if opts.RecalcNormals && opts.FillHoles {
			// Propagate consistent winding before hole fill so boundary loops have coherent orientation.
			propagateWinding(sm)
		}
	}

	if opts.FillHoles {
		fill := hfillParts(parts, HoleFillOptions{Mode: HoleFillModeEarClip, MaxEdges: opts.MaxHoleEdges, skipSheets: true, paint: paint})
		rep.HolesFilled = fill.HolesFilled
		rep.FillTriangles = fill.TrianglesAdded
		rep.HolesSkipped, rep.LargestSkipped, rep.Sheets = fill.HolesSkipped, fill.LargestSkipped, fill.Sheets
		for i, p := range parts {
			for _, ti := range slices.Backward(p.pinched) {
				preWinding[i] = slices.Delete(preWinding[i], ti, ti+1)
			}
			if len(p.pinched) > 0 && opts.Clean {
				rep.LooseVerticesRemoved += dropLooseVertices(p.sm)
			}
		}
	}

	for i, p := range parts {
		sm := p.sm
		if opts.RecalcNormals {
			propagateWinding(sm)
			ensureOutwardClosedShells(sm)
			for ti, t := range preWinding[i] {
				if ti < len(sm.Tris) && !authormeshchair.SameTriWinding(t, sm.Tris[ti]) {
					rep.FlippedFaces++
				}
			}
			if !opts.WeightedNormals {
				RecomputeSmoothNormals(sm)
				if opts.Weld && opts.KeepUVSeams {
					smoothAcrossSeams(sm)
				}
			}
		}
		if opts.WeightedNormals {
			rep.HardEdgesSplit += ComputeWeightedNormals(sm, opts.HardAngleDeg, opts.WeightMode, opts.WeightPower)
		}
	}
	if opts.RecalcNormals || opts.WeightedNormals {
		// The parts of each level of detail meet only each other.
		byLevel := map[int][]borderMesh{}
		for _, p := range parts {
			byLevel[p.level()] = append(byLevel[p.level()], borderMesh{sm: p.sm, world: p.world})
		}
		hardAngle := 180.0
		if opts.WeightedNormals {
			hardAngle = opts.HardAngleDeg
		}
		for _, level := range byLevel {
			joinBorderNormals(level, hardAngle)
		}
	}
	for _, p := range parts {
		sm := p.sm

		// Refresh or drop tangents if normals were rebuilt so tangent buffers stay consistent.
		if (opts.RecalcNormals || opts.WeightedNormals) && len(sm.Tangents) > 0 {
			if len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) {
				tmp, _, _ := sm.ToMesh()
				if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
					sm.Tangents = tmp.Tangents
				} else {
					sm.Tangents = nil
				}
			} else {
				sm.Tangents = nil
			}
		}
		addSeamMetrics(&rep.After, sm)
	}
	return rep
}

// closedOnGrid reports whether sm is a closed surface with its vertices welded by place as kiln check welds them.
func closedOnGrid(sm *authormeshchair.SeamMesh) bool {
	ids := make(map[scenecore3.QuantVert]uint32, len(sm.Positions))
	at := make([]uint32, len(sm.Positions))
	for i, p := range sm.Positions {
		q := scenecore5.QuantizeWorld(p)
		id, ok := ids[q]
		if !ok {
			id = uint32(i)
			ids[q] = id
		}
		at[i] = id
	}
	boundary, nonManifold := authormeshchair.CountEdges(sm.Tris, at)
	return boundary == 0 && nonManifold == 0
}

// measureSeamMetrics counts edges with the vertices at one place taken as one, as kiln check does, so a UV or normal seam is no open edge.
func measureSeamMetrics(sm *authormeshchair.SeamMesh) authormeshchair.SeamMetrics {
	boundary, nonManifold := authormeshchair.CountEdges(sm.Tris, hfillGroupPositions(sm.Positions))
	return authormeshchair.SeamMetrics{
		Vertices:         len(sm.Positions),
		Triangles:        len(sm.Tris),
		BoundaryEdges:    boundary,
		NonManifoldEdges: nonManifold,
	}
}

// weldSeamVertices merges vertices within eps using spatial hashing while optionally preserving UV seams, whose vertices then stay apart but move to one place, so no crack is left along them.
func weldSeamVertices(sm *authormeshchair.SeamMesh, eps float64, keepUVSeams bool) (welded, collapsedTris int) {
	n := len(sm.Positions)
	if n == 0 {
		return 0, 0
	}
	epsSq := eps * eps
	uvEpsSq := authormeshchair.SeamUVMatchEpsilon * authormeshchair.SeamUVMatchEpsilon
	hasUV := keepUVSeams && len(sm.Uvs) == n
	hasUV2 := keepUVSeams && len(sm.Uv2s) == n

	cellOf := func(p math3d.Vec3) [3]int64 {
		if eps <= 0 {
			return [3]int64{authormeshchair.CanonFloat32Bits(p.X), authormeshchair.CanonFloat32Bits(p.Y), authormeshchair.CanonFloat32Bits(p.Z)}
		}
		return [3]int64{
			int64(math.Floor(float64(p.X) / eps)),
			int64(math.Floor(float64(p.Y) / eps)),
			int64(math.Floor(float64(p.Z) / eps)),
		}
	}

	grid := make(map[[3]int64][]uint32, n)
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)

	for i := range n {
		p := sm.Positions[i]
		c := cellOf(p)
		best, near := -1, -1
		if eps <= 0 {
			for _, outIdx := range grid[c] {
				srcIdx := keepOrder[outIdx]
				if hasUV && authormeshchair.Vec2DistSq64(sm.Uvs[srcIdx], sm.Uvs[i]) > uvEpsSq {
					continue
				}
				if hasUV2 && authormeshchair.Vec2DistSq64(sm.Uv2s[srcIdx], sm.Uv2s[i]) > uvEpsSq {
					continue
				}
				if best < 0 || int(outIdx) < best {
					best = int(outIdx)
				}
			}
		} else {
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						for _, outIdx := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
							if best >= 0 && int(outIdx) >= best {
								continue
							}
							srcIdx := keepOrder[outIdx]
							if authormeshchair.Vec3DistSq64(sm.Positions[srcIdx], p) > epsSq {
								continue
							}
							if near < 0 || int(outIdx) < near {
								near = int(outIdx)
							}
							if hasUV && authormeshchair.Vec2DistSq64(sm.Uvs[srcIdx], sm.Uvs[i]) > uvEpsSq {
								continue
							}
							if hasUV2 && authormeshchair.Vec2DistSq64(sm.Uv2s[srcIdx], sm.Uv2s[i]) > uvEpsSq {
								continue
							}
							best = int(outIdx)
						}
					}
				}
			}
		}
		if best >= 0 {
			remap[i] = uint32(best)
			welded++
			continue
		}
		if near >= 0 {
			sm.Positions[i] = sm.Positions[keepOrder[near]]
			c = cellOf(sm.Positions[i])
		}
		outIdx := uint32(len(keepOrder))
		remap[i] = outIdx
		keepOrder = append(keepOrder, uint32(i))
		grid[c] = append(grid[c], outIdx)
	}

	if welded == 0 {
		return 0, 0
	}

	sm.RemapVertices(keepOrder)
	keptTris := make([][3]uint32, 0, len(sm.Tris))
	picked := make([]int, 0, len(sm.Tris))
	for ti, t := range sm.Tris {
		if int(t[0]) >= n || int(t[1]) >= n || int(t[2]) >= n {
			collapsedTris++
			continue
		}
		a, b, c := remap[t[0]], remap[t[1]], remap[t[2]]
		if a == b || b == c || c == a {
			collapsedTris++
			continue
		}
		keptTris = append(keptTris, [3]uint32{a, b, c})
		picked = append(picked, ti)
	}
	sm.Tris, sm.Faces = keptTris, meshfaces.Pick(sm.Faces, len(sm.Tris), picked)
	return welded, collapsedTris
}

// cleanSeamMesh removes degenerate/sliver triangles, duplicate faces and unreferenced loose vertices.
func cleanSeamMesh(sm *authormeshchair.SeamMesh, areaEps float64) (degen, dup, loose int) {
	n := uint32(len(sm.Positions))
	seen := make(map[[3]uint32]struct{}, len(sm.Tris))
	kept := make([][3]uint32, 0, len(sm.Tris))
	picked := make([]int, 0, len(sm.Tris))
	for ti, t := range sm.Tris {
		if t[0] >= n || t[1] >= n || t[2] >= n || t[0] == t[1] || t[1] == t[2] || t[2] == t[0] {
			degen++
			continue
		}
		area := authormeshchair.TriArea64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if math.IsNaN(area) || math.IsInf(area, 0) || area < areaEps {
			degen++
			continue
		}
		key := authormeshchair.SortedTriKey(t)
		if _, exists := seen[key]; exists {
			dup++
			continue
		}
		seen[key] = struct{}{}
		kept = append(kept, t)
		picked = append(picked, ti)
	}
	sm.Tris, sm.Faces = kept, meshfaces.Pick(sm.Faces, len(sm.Tris), picked)

	return degen, dup, dropLooseVertices(sm)
}

// dropLooseVertices removes the vertices no triangle has and returns how many there were.
func dropLooseVertices(sm *authormeshchair.SeamMesh) (loose int) {
	used := make([]bool, len(sm.Positions))
	for _, t := range sm.Tris {
		used[t[0]] = true
		used[t[1]] = true
		used[t[2]] = true
	}
	remap := make([]uint32, len(sm.Positions))
	keepOrder := make([]uint32, 0, len(sm.Positions))
	for i, u := range used {
		if u {
			remap[i] = uint32(len(keepOrder))
			keepOrder = append(keepOrder, uint32(i))
		} else {
			loose++
		}
	}
	if loose > 0 {
		sm.RemapVertices(keepOrder)
		for i, t := range sm.Tris {
			sm.Tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
		}
	}
	return loose
}

// propagateWinding makes every connected shell consistently oriented across manifold position-edges via BFS.
func propagateWinding(sm *authormeshchair.SeamMesh) {
	if len(sm.Tris) == 0 {
		return
	}
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	edgeToTris := make(map[[2]uint32][]int, len(sm.Tris)*3/2)
	for ti, t := range sm.Tris {
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa == pb {
				continue
			}
			e := authormeshchair.U32EdgeKey(pa, pb)
			edgeToTris[e] = append(edgeToTris[e], ti)
		}
	}

	visited := make([]bool, len(sm.Tris))
	queue := make([]int, 0, len(sm.Tris))
	for seed := range sm.Tris {
		if visited[seed] {
			continue
		}
		visited[seed] = true
		queue = append(queue[:0], seed)
		for len(queue) > 0 {
			ti := queue[0]
			queue = queue[1:]
			t := sm.Tris[ti]
			for k := range 3 {
				pa, pb := posID[t[k]], posID[t[(k+1)%3]]
				if pa == pb {
					continue
				}
				ns := edgeToTris[authormeshchair.U32EdgeKey(pa, pb)]
				if len(ns) != 2 {
					continue
				}
				for _, oi := range ns {
					if oi == ti || visited[oi] {
						continue
					}
					if authormeshchair.TriHasDirectedPosEdge(sm.Tris[oi], posID, pa, pb) {
						sm.Tris[oi][1], sm.Tris[oi][2] = sm.Tris[oi][2], sm.Tris[oi][1]
					}
					visited[oi] = true
					queue = append(queue, oi)
				}
			}
		}
	}
}

// ensureOutwardClosedShells checks each connected shell; if closed and signed volume < 0, flips all its triangles.
func ensureOutwardClosedShells(sm *authormeshchair.SeamMesh) {
	if len(sm.Tris) == 0 {
		return
	}
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	edgeToTris := make(map[[2]uint32][]int, len(sm.Tris)*3/2)
	for ti, t := range sm.Tris {
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa == pb {
				continue
			}
			e := authormeshchair.U32EdgeKey(pa, pb)
			edgeToTris[e] = append(edgeToTris[e], ti)
		}
	}

	comp := make([]int, len(sm.Tris))
	for i := range comp {
		comp[i] = -1
	}
	var shells [][]int
	queue := make([]int, 0, len(sm.Tris))
	for seed := range sm.Tris {
		if comp[seed] >= 0 {
			continue
		}
		id := len(shells)
		comp[seed] = id
		shell := []int{seed}
		queue = append(queue[:0], seed)
		for len(queue) > 0 {
			ti := queue[0]
			queue = queue[1:]
			t := sm.Tris[ti]
			for k := range 3 {
				pa, pb := posID[t[k]], posID[t[(k+1)%3]]
				if pa == pb {
					continue
				}
				for _, oi := range edgeToTris[authormeshchair.U32EdgeKey(pa, pb)] {
					if comp[oi] >= 0 {
						continue
					}
					comp[oi] = id
					shell = append(shell, oi)
					queue = append(queue, oi)
				}
			}
		}
		shells = append(shells, shell)
	}

	for _, shell := range shells {
		edgeCounts := make(map[[2]uint32]int, len(shell)*3/2)
		var cx, cy, cz float64
		for _, ti := range shell {
			t := sm.Tris[ti]
			for k := range 3 {
				p := sm.Positions[t[k]]
				cx += float64(p.X)
				cy += float64(p.Y)
				cz += float64(p.Z)
				pa, pb := posID[t[k]], posID[t[(k+1)%3]]
				if pa != pb {
					edgeCounts[authormeshchair.U32EdgeKey(pa, pb)]++
				}
			}
		}
		closed := len(edgeCounts) > 0
		for _, c := range edgeCounts {
			if c != 2 {
				closed = false
				break
			}
		}
		if !closed {
			continue
		}
		inv := 1.0 / float64(len(shell)*3)
		cx *= inv
		cy *= inv
		cz *= inv

		var vol6 float64
		for _, ti := range shell {
			t := sm.Tris[ti]
			p0, p1, p2 := sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]]
			ax, ay, az := float64(p0.X)-cx, float64(p0.Y)-cy, float64(p0.Z)-cz
			bx, by, bz := float64(p1.X)-cx, float64(p1.Y)-cy, float64(p1.Z)-cz
			dx, dy, dz := float64(p2.X)-cx, float64(p2.Y)-cy, float64(p2.Z)-cz
			vol6 += ax*(by*dz-bz*dy) + ay*(bz*dx-bx*dz) + az*(bx*dy-by*dx)
		}
		if vol6 < -1e-12 {
			for _, ti := range shell {
				sm.Tris[ti][1], sm.Tris[ti][2] = sm.Tris[ti][2], sm.Tris[ti][1]
			}
		}
	}
}

// recomputeSmoothNormals computes area-weighted smooth vertex normals without splitting edges.
func RecomputeSmoothNormals(sm *authormeshchair.SeamMesh) {
	n := len(sm.Positions)
	acc := make([][3]float64, n)
	for _, t := range sm.Tris {
		fn, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= 0 {
			continue
		}
		for _, vi := range t {
			acc[vi][0] += fn[0] * area
			acc[vi][1] += fn[1] * area
			acc[vi][2] += fn[2] * area
		}
	}
	sm.Normals = make([]math3d.Vec3, n)
	for i, a := range acc {
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > 1e-12 {
			sm.Normals[i] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
		} else {
			sm.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
}

// smoothAcrossSeams recomputes smooth normals with the vertices at one place taken as one, so UV seams do not show in the shading.
func smoothAcrossSeams(sm *authormeshchair.SeamMesh) {
	at := authormeshchair.BuildPositionIDs(sm.Positions)
	first := map[uint32]uint32{}
	for i, p := range at {
		if _, ok := first[p]; !ok {
			first[p] = uint32(i)
		}
	}
	whole := authormeshchair.SeamMesh{Positions: sm.Positions, Tris: slices.Clone(sm.Tris)}
	for i := range whole.Tris {
		for k, v := range whole.Tris[i] {
			whole.Tris[i][k] = first[at[v]]
		}
	}
	RecomputeSmoothNormals(&whole)
	for i, p := range at {
		sm.Normals[i] = whole.Normals[first[p]]
	}
}
