package authormeshrocket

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultMeshRepairWeldEpsilon is the default spatial weld distance in metres (0 disables).
	DefaultMeshRepairWeldEpsilon = 1e-5
	// DefaultMeshRepairAreaEpsilon is the default minimum triangle area in square metres kept by degenerate removal.
	DefaultMeshRepairAreaEpsilon = 1e-10

	mrprUVEps        = 1e-4
	mrprMinNormalLen = 1e-6
	mrprUnitNormTol  = 1e-4
	mrprVolEps       = 1e-12
)

// MeshRepairOptions configures RepairMeshBuilt and RepairMeshGLB
// (Blender Mesh > Clean Up geometry repair pipeline).
type MeshRepairOptions struct {
	// WeldEpsilon is the spatial weld distance in metres (>= 0, default 1e-5; 0 disables welding).
	WeldEpsilon float64
	// PreserveUVSeams prevents welding vertices whose UVs differ by more than 1e-4 (default true).
	PreserveUVSeams bool
	// DropDegenerate removes triangles with repeated vertex indices or area < AreaEpsilon (default true).
	DropDegenerate bool
	// AreaEpsilon is the minimum triangle area in square metres kept by DropDegenerate (>= 0, default 1e-10).
	AreaEpsilon float64
	// DropDuplicateTris removes exact duplicate triangles sharing the same unordered vertex triple (default true).
	DropDuplicateTris bool
	// CompactUnused removes unreferenced/orphan vertices and remaps indices densely (default true).
	CompactUnused bool
	// FixWinding flips closed connected components (0 boundary edges) with negative signed volume outward (default true).
	FixWinding bool
	// FixNormals replaces NaN/Inf/near-zero normals (|n| < 1e-6) with incident smooth normals and normalizes all normals (default true).
	FixNormals bool
}

// DefaultMeshRepairOptions returns the default game-ready mesh repair settings.
func DefaultMeshRepairOptions() MeshRepairOptions {
	return MeshRepairOptions{
		WeldEpsilon:       DefaultMeshRepairWeldEpsilon,
		PreserveUVSeams:   true,
		DropDegenerate:    true,
		AreaEpsilon:       DefaultMeshRepairAreaEpsilon,
		DropDuplicateTris: true,
		CompactUnused:     true,
		FixWinding:        true,
		FixNormals:        true,
	}
}

// MeshRepairReport summarizes before/after geometry counts and repairs performed.
type MeshRepairReport struct {
	Input                 string `json:"input,omitempty"`
	Output                string `json:"output,omitempty"`
	InputVertices         int    `json:"inputVertices"`
	OutputVertices        int    `json:"outputVertices"`
	InputTriangles        int    `json:"inputTriangles"`
	OutputTriangles       int    `json:"outputTriangles"`
	WeldedVertices        int    `json:"weldedVertices"`
	RemovedDegenerateTris int    `json:"removedDegenerateTris"`
	RemovedDuplicateTris  int    `json:"removedDuplicateTris"`
	RemovedUnusedVerts    int    `json:"removedUnusedVerts"`
	FixedNormals          int    `json:"fixedNormals"`
	FlippedComponents     int    `json:"flippedComponents"`
}

func mrprValidateOptions(o *MeshRepairOptions) error {
	if math.IsNaN(o.WeldEpsilon) || math.IsInf(o.WeldEpsilon, 0) || o.WeldEpsilon < 0 {
		return fmt.Errorf("meshrepair: weld must be finite and >= 0, got %v", o.WeldEpsilon)
	}
	if math.IsNaN(o.AreaEpsilon) || math.IsInf(o.AreaEpsilon, 0) || o.AreaEpsilon < 0 {
		return fmt.Errorf("meshrepair: area-eps must be finite and >= 0, got %v", o.AreaEpsilon)
	}
	return nil
}

// RepairMeshBuilt runs the configured mesh repair pipeline on b in place.
func RepairMeshBuilt(b *scenemodel.Built, opts MeshRepairOptions) (MeshRepairReport, error) {
	if b == nil {
		return MeshRepairReport{}, errors.New("meshrepair: nil built scene")
	}
	if err := mrprValidateOptions(&opts); err != nil {
		return MeshRepairReport{}, err
	}

	var rep MeshRepairReport
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			rep.InputVertices += len(p.Mesh.Positions)
			rep.InputTriangles += mrprTriCount(&p.Mesh)

			morphs := d.MorphTargets(pi)
			att := &scenemesh.VertexFetchAttachments{
				VertexColors: p.VertexColors,
				Skin:         p.Skin,
				MorphTargets: morphs,
			}
			mrprRepairPart(&p.Mesh, att, opts, &rep)
			p.VertexColors = att.VertexColors
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			p.Skin = att.Skin
			if len(morphs) > 0 {
				_ = d.SetMorphTargets(pi, att.MorphTargets)
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodAtt := &scenemesh.VertexFetchAttachments{
					VertexColors: lod.VertexColors,
					Skin:         lod.Skin,
				}
				var lodRep MeshRepairReport
				mrprRepairPart(&lod.Mesh, lodAtt, opts, &lodRep)
				lod.VertexColors = lodAtt.VertexColors
				if len(lod.VertexColors) == len(lod.Mesh.Positions) && len(lod.Mesh.LinearColors) == len(lod.Mesh.Positions) {
					lod.Mesh.LinearColors = lod.VertexColors
				}
				lod.Skin = lodAtt.Skin
				lod.Vertices = uint32(len(lod.Mesh.Positions))
				lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
			}

			rep.OutputVertices += len(p.Mesh.Positions)
			rep.OutputTriangles += mrprTriCount(&p.Mesh)
		}
	}

	return rep, nil
}

// RepairMeshGLB loads inPath, repairs every mesh primitive according to opts,
// and writes the resulting deterministic GLB atomically to outPath.
func RepairMeshGLB(inPath, outPath string, opts MeshRepairOptions) (MeshRepairReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshRepairReport{}, errors.New("meshrepair: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshRepairReport{}, errors.New("meshrepair: output path is required")
	}
	if err := mrprValidateOptions(&opts); err != nil {
		return MeshRepairReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshRepairReport{}, fmt.Errorf("meshrepair: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshRepairReport{}, fmt.Errorf("meshrepair: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshRepairReport{}, fmt.Errorf("meshrepair: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshRepairReport{}, fmt.Errorf("meshrepair: load %s: %s", inPath, d.Message)
			}
		}
		return MeshRepairReport{}, fmt.Errorf("meshrepair: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := RepairMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshRepairReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshRepairReport{}, fmt.Errorf("meshrepair: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRepairReport{}, fmt.Errorf("meshrepair: mkdir: %w", err)
	}
	if err := mrprWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRepairReport{}, fmt.Errorf("meshrepair: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mrprRepairPart(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, opts MeshRepairOptions, rep *MeshRepairReport) {
	if len(m.Positions) == 0 {
		m.Indices = nil
		return
	}
	// Materialize sequential indices for unindexed triangle soup so all stages operate uniformly.
	if len(m.Indices) == 0 && len(m.Positions) >= 3 {
		triCount := len(m.Positions) / 3
		m.Indices = make([]uint32, triCount*3)
		for i := range triCount * 3 {
			m.Indices[i] = uint32(i)
		}
	}

	// Stage 1: Weld near-coincident vertices (preserving UV seams when enabled).
	if opts.WeldEpsilon > 0 {
		rep.WeldedVertices += mrprWeldVertices(m, att, opts.WeldEpsilon, opts.PreserveUVSeams)
	}

	// Stage 2: Drop degenerate triangles (repeated indices, out-of-range, or area < AreaEpsilon).
	if opts.DropDegenerate {
		rep.RemovedDegenerateTris += mrprDropDegenerateTris(m, opts.AreaEpsilon)
	}

	// Stage 3: Drop exact duplicate triangles (same unordered vertex triple).
	if opts.DropDuplicateTris {
		rep.RemovedDuplicateTris += mrprDropDuplicateTris(m)
	}

	// Stage 4: Compact unused/orphan vertices and remap indices densely.
	if opts.CompactUnused {
		rep.RemovedUnusedVerts += mrprCompactUnusedVerts(m, att)
	}

	// Stage 5: Fix inverted outward winding on closed connected components.
	if opts.FixWinding && len(m.Indices) >= 3 {
		rep.FlippedComponents += mrprFixWinding(m, opts.WeldEpsilon)
	}

	// Stage 6: Sanitize NaN/Inf/near-zero normals and normalize all normals to unit length.
	if opts.FixNormals && len(m.Positions) > 0 {
		rep.FixedNormals += mrprFixNormals(m)
	}
}

// mrprWeldVertices spatially hashes vertices within weldEps and merges coincident vertices,
// optionally preserving UV seams (UV distance > 1e-4).
func mrprWeldVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, weldEps float64, preserveUVSeams bool) int {
	n := len(m.Positions)
	if n == 0 {
		return 0
	}
	hasUV := len(m.UVs) == n
	hasUV2 := len(m.UV2s) == n
	epsSq := weldEps * weldEps
	uvEpsSq := mrprUVEps * mrprUVEps

	uvMatch := func(a, b int) bool {
		if !preserveUVSeams {
			return true
		}
		if hasUV && mrprVec2DistSq(m.UVs[a], m.UVs[b]) > uvEpsSq {
			return false
		}
		if hasUV2 && mrprVec2DistSq(m.UV2s[a], m.UV2s[b]) > uvEpsSq {
			return false
		}
		return true
	}

	grid := make(map[[3]int64][]uint32, n)
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)
	welded := 0

	for i := range n {
		p := m.Positions[i]
		if !mrprIsFiniteVec3(p) {
			outIdx := uint32(len(keepOrder))
			remap[i] = outIdx
			keepOrder = append(keepOrder, uint32(i))
			continue
		}
		c := [3]int64{
			int64(math.Floor(float64(p.X) / weldEps)),
			int64(math.Floor(float64(p.Y) / weldEps)),
			int64(math.Floor(float64(p.Z) / weldEps)),
		}
		best := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, outIdx := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if best >= 0 && int(outIdx) >= best {
							continue
						}
						srcIdx := int(keepOrder[outIdx])
						if mrprVec3DistSq(m.Positions[srcIdx], p) > epsSq {
							continue
						}
						if uvMatch(srcIdx, i) {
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
		outIdx := uint32(len(keepOrder))
		remap[i] = outIdx
		keepOrder = append(keepOrder, uint32(i))
		grid[c] = append(grid[c], outIdx)
	}

	if welded == 0 {
		return 0
	}

	mrprRemapVertices(m, att, keepOrder)
	for i, idx := range m.Indices {
		if int(idx) < n {
			m.Indices[i] = remap[idx]
		}
	}
	return welded
}

// mrprDropDegenerateTris removes triangles with out-of-range indices, repeated indices,
// or area < areaEps (or non-finite area).
func mrprDropDegenerateTris(m *render3d.Mesh, areaEps float64) int {
	n := uint32(len(m.Positions))
	triCount := len(m.Indices) / 3
	kept := make([]uint32, 0, len(m.Indices))
	removed := 0

	for t := range triCount {
		a, b, c := m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
		if a >= n || b >= n || c >= n || a == b || b == c || c == a {
			removed++
			continue
		}
		area := mrprTriArea(m.Positions[a], m.Positions[b], m.Positions[c])
		if math.IsNaN(area) || math.IsInf(area, 0) || area < areaEps {
			removed++
			continue
		}
		kept = append(kept, a, b, c)
	}
	m.Indices = kept
	return removed
}

// mrprDropDuplicateTris removes exact duplicate triangles sharing the same unordered vertex triple.
func mrprDropDuplicateTris(m *render3d.Mesh) int {
	triCount := len(m.Indices) / 3
	kept := make([]uint32, 0, len(m.Indices))
	seen := make(map[[3]uint32]struct{}, triCount)
	removed := 0

	for t := range triCount {
		a, b, c := m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
		key := mrprSortTriple(a, b, c)
		if _, exists := seen[key]; exists {
			removed++
			continue
		}
		seen[key] = struct{}{}
		kept = append(kept, a, b, c)
	}
	m.Indices = kept
	return removed
}

// mrprCompactUnusedVerts removes unreferenced vertices and remaps indices densely.
func mrprCompactUnusedVerts(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments) int {
	n := len(m.Positions)
	if n == 0 {
		return 0
	}
	used := make([]bool, n)
	for _, idx := range m.Indices {
		if int(idx) < n {
			used[idx] = true
		}
	}
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)
	for i, u := range used {
		if u {
			remap[i] = uint32(len(keepOrder))
			keepOrder = append(keepOrder, uint32(i))
		}
	}
	removed := n - len(keepOrder)
	if removed == 0 {
		return 0
	}
	mrprRemapVertices(m, att, keepOrder)
	for i, idx := range m.Indices {
		if int(idx) < n {
			m.Indices[i] = remap[idx]
		}
	}
	return removed
}

// mrprFixWinding partitions triangles into connected components across spatially coincident
// vertices and flips any closed component (0 boundary edges) whose signed volume is negative.
func mrprFixWinding(m *render3d.Mesh, weldEps float64) int {
	n := len(m.Positions)
	triCount := len(m.Indices) / 3
	if n == 0 || triCount < 4 {
		return 0
	}

	eps := weldEps
	if eps <= 0 {
		eps = DefaultMeshRepairWeldEpsilon
	}
	epsSq := eps * eps
	grid := make(map[[3]int64][]int, n)
	spatialID := make([]int, n)
	spatialRep := make([]math3d.Vec3, 0, n)

	for i, p := range m.Positions {
		if !mrprIsFiniteVec3(p) {
			sid := len(spatialRep)
			spatialID[i] = sid
			spatialRep = append(spatialRep, p)
			continue
		}
		c := [3]int64{
			int64(math.Floor(float64(p.X) / eps)),
			int64(math.Floor(float64(p.Y) / eps)),
			int64(math.Floor(float64(p.Z) / eps)),
		}
		found := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, sid := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if found >= 0 && sid >= found {
							continue
						}
						if mrprVec3DistSq(spatialRep[sid], p) <= epsSq {
							found = sid
						}
					}
				}
			}
		}
		if found >= 0 {
			spatialID[i] = found
		} else {
			sid := len(spatialRep)
			spatialID[i] = sid
			spatialRep = append(spatialRep, p)
			grid[c] = append(grid[c], sid)
		}
	}

	type mrprEdge struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	makeEdge := func(u, v int) mrprEdge {
		if u < v {
			return mrprEdge{u, v}
		}
		return mrprEdge{v, u}
	}

	edgeTris := make(map[mrprEdge][]int, triCount*3/2)
	triEdges := make([][3]mrprEdge, triCount)
	triValid := make([]bool, triCount)

	for t := range triCount {
		i0, i1, i2 := int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		s0, s1, s2 := spatialID[i0], spatialID[i1], spatialID[i2]
		if s0 == s1 || s1 == s2 || s2 == s0 {
			continue
		}
		e0 := makeEdge(s0, s1)
		e1 := makeEdge(s1, s2)
		e2 := makeEdge(s2, s0)
		triEdges[t] = [3]mrprEdge{e0, e1, e2}
		triValid[t] = true
		edgeTris[e0] = append(edgeTris[e0], t)
		edgeTris[e1] = append(edgeTris[e1], t)
		edgeTris[e2] = append(edgeTris[e2], t)
	}

	visited := make([]bool, triCount)
	queue := make([]int, 0, triCount)
	flippedVerts := make([]bool, n)
	flippedCount := 0

	for start := range triCount {
		if visited[start] || !triValid[start] {
			continue
		}
		visited[start] = true
		queue = queue[:0]
		queue = append(queue, start)
		for head := 0; head < len(queue); head++ {
			t := queue[head]
			for _, e := range triEdges[t] {
				for _, nb := range edgeTris[e] {
					if !visited[nb] {
						visited[nb] = true
						queue = append(queue, nb)
					}
				}
			}
		}

		if len(queue) < 4 {
			continue
		}

		// Closed connected component: 0 boundary edges (every edge shared by >= 2 triangles).
		closed := true
		for _, t := range queue {
			for _, e := range triEdges[t] {
				if len(edgeTris[e]) < 2 {
					closed = false
					break
				}
			}
			if !closed {
				break
			}
		}
		if !closed {
			continue
		}

		var cx, cy, cz float64
		for _, t := range queue {
			p0 := m.Positions[m.Indices[3*t]]
			p1 := m.Positions[m.Indices[3*t+1]]
			p2 := m.Positions[m.Indices[3*t+2]]
			cx += float64(p0.X) + float64(p1.X) + float64(p2.X)
			cy += float64(p0.Y) + float64(p1.Y) + float64(p2.Y)
			cz += float64(p0.Z) + float64(p1.Z) + float64(p2.Z)
		}
		invN := 1.0 / float64(len(queue)*3)
		cx *= invN
		cy *= invN
		cz *= invN

		var vol6 float64
		for _, t := range queue {
			p0 := m.Positions[m.Indices[3*t]]
			p1 := m.Positions[m.Indices[3*t+1]]
			p2 := m.Positions[m.Indices[3*t+2]]
			ax, ay, az := float64(p0.X)-cx, float64(p0.Y)-cy, float64(p0.Z)-cz
			bx, by, bz := float64(p1.X)-cx, float64(p1.Y)-cy, float64(p1.Z)-cz
			dx, dy, dz := float64(p2.X)-cx, float64(p2.Y)-cy, float64(p2.Z)-cz
			crx := by*dz - bz*dy
			cry := bz*dx - bx*dz
			crz := bx*dy - by*dx
			vol6 += ax*crx + ay*cry + az*crz
		}

		if vol6 < -mrprVolEps {
			for _, t := range queue {
				base := 3 * t
				m.Indices[base+1], m.Indices[base+2] = m.Indices[base+2], m.Indices[base+1]
				flippedVerts[m.Indices[base]] = true
				flippedVerts[m.Indices[base+1]] = true
				flippedVerts[m.Indices[base+2]] = true
			}
			flippedCount++
		}
	}

	if flippedCount > 0 {
		if len(m.Normals) == n {
			for i, flipped := range flippedVerts {
				if !flipped {
					continue
				}
				v := m.Normals[i]
				if mrprIsFiniteVec3(v) {
					m.Normals[i] = math3d.Vec3{
						X: mrprCleanZero(-v.X),
						Y: mrprCleanZero(-v.Y),
						Z: mrprCleanZero(-v.Z),
					}
				}
			}
		}
		if len(m.Tangents) == n {
			for i, flipped := range flippedVerts {
				if flipped {
					m.Tangents[i].W = mrprCleanZero(-m.Tangents[i].W)
				}
			}
		}
	}

	return flippedCount
}

// mrprFixNormals replaces any missing, NaN, Inf, or near-zero normal (|n| < 1e-6)
// with the incident area-weighted smooth/face normal, and normalizes all normals to unit length.
func mrprFixNormals(m *render3d.Mesh) int {
	n := len(m.Positions)
	if n == 0 {
		return 0
	}

	// Accumulate area-weighted incident face normals for fallback replacement.
	acc := make([][3]float64, n)
	triCount := len(m.Indices) / 3
	for t := range triCount {
		i0, i1, i2 := int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		e1x, e1y, e1z := float64(p1.X)-float64(p0.X), float64(p1.Y)-float64(p0.Y), float64(p1.Z)-float64(p0.Z)
		e2x, e2y, e2z := float64(p2.X)-float64(p0.X), float64(p2.Y)-float64(p0.Y), float64(p2.Z)-float64(p0.Z)
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		if math.IsNaN(nx) || math.IsInf(nx, 0) || math.IsNaN(ny) || math.IsInf(ny, 0) || math.IsNaN(nz) || math.IsInf(nz, 0) {
			continue
		}
		acc[i0][0] += nx
		acc[i0][1] += ny
		acc[i0][2] += nz
		acc[i1][0] += nx
		acc[i1][1] += ny
		acc[i1][2] += nz
		acc[i2][0] += nx
		acc[i2][1] += ny
		acc[i2][2] += nz
	}

	fallbackNormal := func(i int) math3d.Vec3 {
		nx, ny, nz := acc[i][0], acc[i][1], acc[i][2]
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if l > 1e-12 && !math.IsNaN(l) && !math.IsInf(l, 0) {
			return math3d.Vec3{
				X: mrprCleanZero(float32(nx / l)),
				Y: mrprCleanZero(float32(ny / l)),
				Z: mrprCleanZero(float32(nz / l)),
			}
		}
		return math3d.Vec3{Y: 1}
	}

	fixed := 0
	if len(m.Normals) != n {
		norms := make([]math3d.Vec3, n)
		for i := range n {
			norms[i] = fallbackNormal(i)
		}
		m.Normals = norms
		return n
	}

	for i := range n {
		v := m.Normals[i]
		x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
		if !mrprIsFiniteVec3(v) {
			m.Normals[i] = fallbackNormal(i)
			fixed++
			continue
		}
		l := math.Sqrt(x*x + y*y + z*z)
		if l < mrprMinNormalLen || math.IsNaN(l) || math.IsInf(l, 0) {
			m.Normals[i] = fallbackNormal(i)
			fixed++
			continue
		}
		m.Normals[i] = math3d.Vec3{
			X: mrprCleanZero(float32(x / l)),
			Y: mrprCleanZero(float32(y / l)),
			Z: mrprCleanZero(float32(z / l)),
		}
		if math.Abs(l-1.0) > mrprUnitNormTol {
			fixed++
		}
	}
	return fixed
}

func mrprRemapVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, keepOrder []uint32) {
	origN := len(m.Positions)
	newN := len(keepOrder)

	pos := make([]math3d.Vec3, newN)
	for i, old := range keepOrder {
		pos[i] = m.Positions[old]
	}
	m.Positions = pos

	if len(m.Normals) == origN {
		dst := make([]math3d.Vec3, newN)
		for i, old := range keepOrder {
			dst[i] = m.Normals[old]
		}
		m.Normals = dst
	}
	if len(m.UVs) == origN {
		dst := make([]math3d.Vec2, newN)
		for i, old := range keepOrder {
			dst[i] = m.UVs[old]
		}
		m.UVs = dst
	}
	if len(m.UV2s) == origN {
		dst := make([]math3d.Vec2, newN)
		for i, old := range keepOrder {
			dst[i] = m.UV2s[old]
		}
		m.UV2s = dst
	}
	if len(m.Colors) == origN {
		dst := make([]core.Color, newN)
		for i, old := range keepOrder {
			dst[i] = m.Colors[old]
		}
		m.Colors = dst
	}
	if len(m.LinearColors) == origN {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = m.LinearColors[old]
		}
		m.LinearColors = dst
	}
	if len(m.Tangents) == origN {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = m.Tangents[old]
		}
		m.Tangents = dst
	}

	if att == nil {
		return
	}
	if len(att.VertexColors) == origN {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = att.VertexColors[old]
		}
		att.VertexColors = dst
	}
	if att.Skin != nil && len(att.Skin.Joints) == origN && len(att.Skin.Weights) == origN {
		joints := make([][4]uint16, newN)
		weights := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			joints[i] = att.Skin.Joints[old]
			weights[i] = att.Skin.Weights[old]
		}
		att.Skin.Joints = joints
		att.Skin.Weights = weights
	}
	for mi := range att.MorphTargets {
		mt := &att.MorphTargets[mi]
		if len(mt.Positions) == origN {
			dst := make([]math3d.Vec3, newN)
			for i, old := range keepOrder {
				dst[i] = mt.Positions[old]
			}
			mt.Positions = dst
		}
		if len(mt.Normals) == origN {
			dst := make([]math3d.Vec3, newN)
			for i, old := range keepOrder {
				dst[i] = mt.Normals[old]
			}
			mt.Normals = dst
		}
	}
}

func mrprTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	if len(m.Positions) >= 3 {
		return len(m.Positions) / 3
	}
	return 0
}

func mrprIsFiniteVec3(v math3d.Vec3) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsInf(float64(v.X), 0) &&
		!math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.Y), 0) &&
		!math.IsNaN(float64(v.Z)) && !math.IsInf(float64(v.Z), 0)
}

func mrprVec2DistSq(a, b math3d.Vec2) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	return dx*dx + dy*dy
}

func mrprVec3DistSq(a, b math3d.Vec3) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	dz := float64(a.Z) - float64(b.Z)
	return dx*dx + dy*dy + dz*dz
}

func mrprTriArea(a, b, c math3d.Vec3) float64 {
	e1x, e1y, e1z := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y), float64(b.Z)-float64(a.Z)
	e2x, e2y, e2z := float64(c.X)-float64(a.X), float64(c.Y)-float64(a.Y), float64(c.Z)-float64(a.Z)
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func mrprSortTriple(a, b, c uint32) [3]uint32 {
	if a > b {
		a, b = b, a
	}
	if b > c {
		b, c = c, b
	}
	if a > b {
		a, b = b, a
	}
	return [3]uint32{a, b, c}
}

func mrprCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mrprWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshrepair-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
