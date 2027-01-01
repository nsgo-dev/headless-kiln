package authornormal

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultMeshCleanWeld is the default spatial weld distance in metres (0 disables).
	DefaultMeshCleanWeld = 1e-5
	// DefaultMeshCleanUVEps is the default UV seam distance threshold when welding.
	DefaultMeshCleanUVEps = 1e-4
	// DefaultMeshCleanNormalAngleDeg is the default normal angle threshold in degrees when welding.
	DefaultMeshCleanNormalAngleDeg = 30.0
	// DefaultMeshCleanMinArea is the default minimum triangle area in square metres kept by degenerate removal, the one kiln check counts as no area.
	DefaultMeshCleanMinArea = 1e-10

	mcleanAttrEps = 1e-4

	mcleanMinNormalLen = 1e-6
	mcleanUnitNormTol  = 1e-4
	mcleanTangentTol   = 1e-5
)

// MeshCleanOptions configures CleanBuiltMesh.
type MeshCleanOptions struct {
	Weld                 float64
	UVEps                float64
	NormalAngleDeg       float64
	IgnoreSeams          bool
	RemoveDegenerate     bool
	MinArea              float64
	RemoveLoose          bool
	FixWinding           bool
	RecalcNormals        bool
	StripUnusedMaterials bool
	DropEmpty            bool
	// WeldLater is the weld distance of a pass the caller runs afterwards, for whose surface RemoveDegenerate counts corners at one place as joined.
	WeldLater float64
	// RemoveDuplicates removes exact duplicate triangles sharing an unordered vertex triple.
	RemoveDuplicates bool
	// FixNormals replaces missing, NaN, Inf and near-zero normals with smooth face normals and normalizes the rest.
	FixNormals bool
	// FixNaN replaces NaN and Inf in positions, normals, tangents, UVs, colours and skin weights with 0 before every other pass.
	FixNaN bool
	// FixTangents makes existing tangents unit length and perpendicular to their normals, with w -1 or +1, after FixNormals.
	FixTangents bool
}

// DefaultMeshCleanOptions returns the default Blender-style mesh cleanup settings.
func DefaultMeshCleanOptions() MeshCleanOptions {
	return MeshCleanOptions{
		Weld:                 DefaultMeshCleanWeld,
		UVEps:                DefaultMeshCleanUVEps,
		NormalAngleDeg:       DefaultMeshCleanNormalAngleDeg,
		IgnoreSeams:          false,
		RemoveDegenerate:     true,
		MinArea:              DefaultMeshCleanMinArea,
		RemoveLoose:          true,
		FixWinding:           true,
		RecalcNormals:        false,
		StripUnusedMaterials: true,
		DropEmpty:            true,
		RemoveDuplicates:     true,
	}
}

// MeshCleanReport summarizes before/after geometry, topology and material cleanup metrics.
type MeshCleanReport struct {
	VerticesBefore       int `json:"verticesBefore"`
	VerticesAfter        int `json:"verticesAfter"`
	VerticesWelded       int `json:"verticesWelded"`
	LooseVerticesRemoved int `json:"looseVerticesRemoved"`
	TrianglesBefore      int `json:"trianglesBefore"`
	TrianglesAfter       int `json:"trianglesAfter"`
	DegenerateRemoved    int `json:"degenerateRemoved"`
	// DegenerateKept counts the triangles without area that stay because the surface would open without them.
	DegenerateKept         int `json:"degenerateKept,omitempty"`
	DuplicatesRemoved      int `json:"duplicatesRemoved"`
	ShellsFlipped          int `json:"shellsFlipped"`
	MaterialsBefore        int `json:"materialsBefore"`
	MaterialsAfter         int `json:"materialsAfter"`
	EmptyPrimitivesRemoved int `json:"emptyPrimitivesRemoved"`
	NormalsFixed           int `json:"normalsFixed,omitempty"`
	NaNsFixed              int `json:"nansFixed,omitempty"`
	TangentsFixed          int `json:"tangentsFixed,omitempty"`
}

func mcleanValidateOptions(o *MeshCleanOptions) error {
	if math.IsNaN(o.Weld) || math.IsInf(o.Weld, 0) || o.Weld < 0 {
		return fmt.Errorf("meshclean: weld must be >= 0, got %v", o.Weld)
	}
	if math.IsNaN(o.UVEps) || math.IsInf(o.UVEps, 0) || o.UVEps < 0 {
		return fmt.Errorf("meshclean: uv-eps must be >= 0, got %v", o.UVEps)
	}
	if math.IsNaN(o.NormalAngleDeg) || math.IsInf(o.NormalAngleDeg, 0) || o.NormalAngleDeg < 0 || o.NormalAngleDeg > 180 {
		return fmt.Errorf("meshclean: normal-angle must be in [0, 180], got %v", o.NormalAngleDeg)
	}
	if math.IsNaN(o.MinArea) || math.IsInf(o.MinArea, 0) || o.MinArea < 0 {
		return fmt.Errorf("meshclean: min-area must be >= 0, got %v", o.MinArea)
	}
	return nil
}

// CleanBuiltMesh runs the configured Blender-style mesh cleanup passes on b in place.
func CleanBuiltMesh(b *scenemodel.Built, opts MeshCleanOptions) (MeshCleanReport, error) {
	if b == nil {
		return MeshCleanReport{}, errors.New("meshclean: nil built scene")
	}
	if err := mcleanValidateOptions(&opts); err != nil {
		return MeshCleanReport{}, err
	}

	var rep MeshCleanReport
	rep.VerticesBefore, rep.TrianglesBefore, rep.MaterialsBefore = mcleanMeasureBefore(b)

	spaces := authormeshchair.ModelSpaces(b)
	if near := max(opts.Weld, opts.WeldLater); near > 0 {
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			parts := make([]authormeshchair.WeldMesh, len(d.Parts))
			for pi := range d.Parts {
				p := &d.Parts[pi]
				parts[pi] = authormeshchair.WeldMesh{Mesh: &p.Mesh, Match: mcleanAttrsMatch(&p.Mesh, &scenemesh.VertexFetchAttachments{VertexColors: p.VertexColors, Skin: p.Skin, MorphTargets: d.MorphTargets(pi)}, opts)}
			}
			space := spaces(d)
			authormeshchair.WeldPlaces(parts, near, space)
			for pi := range d.Parts {
				for li := range d.Parts[pi].LODs {
					lod := &d.Parts[pi].LODs[li]
					authormeshchair.WeldPlaces([]authormeshchair.WeldMesh{{Mesh: &lod.Mesh, Match: mcleanAttrsMatch(&lod.Mesh, &scenemesh.VertexFetchAttachments{VertexColors: lod.VertexColors, Skin: lod.Skin}, opts)}}, near, space)
				}
			}
		}
	}

	var edges map[[2]scenecore3.QuantVert]int32
	if opts.RemoveDegenerate {
		edges = authormeshchair.ModelEdges(b, spaces)
	}

	// Run per-primitive geometry passes: weld, degenerate/duplicate removal, loose vertex removal, winding & normals.
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		space := spaces(d)
		space.Edges = edges
		for pi := range d.Parts {
			p := &d.Parts[pi]
			morphs := d.MorphTargets(pi)
			att := &scenemesh.VertexFetchAttachments{
				VertexColors: p.VertexColors,
				Skin:         p.Skin,
				MorphTargets: morphs,
			}
			mcleanPart(&p.Mesh, att, opts, space, &rep)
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
				var lodRep MeshCleanReport
				mcleanPart(&lod.Mesh, lodAtt, opts, authormeshchair.SliverSpace{World: space.World}, &lodRep)
				lod.VertexColors = lodAtt.VertexColors
				if len(lod.VertexColors) == len(lod.Mesh.Positions) && len(lod.Mesh.LinearColors) == len(lod.Mesh.Positions) {
					lod.Mesh.LinearColors = lod.VertexColors
				}
				lod.Skin = lodAtt.Skin
				lod.Vertices = uint32(len(lod.Mesh.Positions))
				lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
			}
		}
	}

	// Pass 6: Drop empty primitives that have 0 remaining triangles.
	if opts.DropEmpty {
		rep.EmptyPrimitivesRemoved = mcleanDropEmptyPrimitives(b)
	}

	// Pass 5: Strip unused materials and compact material indices.
	if opts.StripUnusedMaterials {
		rep.MaterialsAfter = mcleanStripUnusedMaterials(b)
	} else {
		rep.MaterialsAfter = rep.MaterialsBefore
	}

	// Reassign sequential mesh IDs and refresh scene counts.
	var nextMesh uint32 = 1
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = nextMesh
			nextMesh++
			rep.VerticesAfter += len(d.Parts[pi].Mesh.Positions)
			rep.TrianglesAfter += len(d.Parts[pi].Mesh.Indices) / 3
		}
	}
	b.Meshes = int(nextMesh - 1)
	b.Materials = rep.MaterialsAfter

	return rep, nil
}

func mcleanMeasureBefore(b *scenemodel.Built) (verts, tris, mats int) {
	activeMats := make(map[uint32]bool)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			verts += len(p.Mesh.Positions)
			if len(p.Mesh.Indices) > 0 {
				tris += len(p.Mesh.Indices) / 3
			} else if len(p.Mesh.Positions) >= 3 {
				tris += len(p.Mesh.Positions) / 3
			}
			activeMats[p.MaterialID] = true
		}
	}
	unusedDoc := mcleanCountUnusedDocMaterials(b)
	mats = len(activeMats) + unusedDoc
	if b.Materials > mats {
		mats = b.Materials
	}
	return verts, tris, mats
}

func mcleanCountUnusedDocMaterials(b *scenemodel.Built) int {
	if b == nil || len(b.Models) == 0 {
		return 0
	}
	keys := make([]string, 0, len(b.Models))
	for k := range b.Models {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	unused := 0
	for _, k := range keys {
		m := b.Models[k]
		if m == nil || m.Doc == nil || len(m.Doc.Materials) == 0 {
			continue
		}
		used := make([]bool, len(m.Doc.Materials))
		for _, mesh := range m.Doc.Meshes {
			for _, prim := range mesh.Primitives {
				if prim.Mode != gltf.ModeTriangles && prim.Mode != gltf.ModeTriangleStrip && prim.Mode != gltf.ModeTriangleFan {
					continue
				}
				if prim.Material >= 0 && prim.Material < len(used) {
					used[prim.Material] = true
				}
			}
		}
		for _, u := range used {
			if !u {
				unused++
			}
		}
	}
	return unused
}

// mcleanPart runs opts' passes on one part's mesh, whose vertices stand in space.
func mcleanPart(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, opts MeshCleanOptions, space authormeshchair.SliverSpace, rep *MeshCleanReport) {
	if len(m.Positions) == 0 {
		m.Indices = nil
		return
	}
	// Materialize sequential indices for unindexed triangle soup so all passes operate uniformly.
	if len(m.Indices) == 0 && len(m.Positions) >= 3 {
		triCount := len(m.Positions) / 3
		m.Indices = make([]uint32, triCount*3)
		for i := range triCount * 3 {
			m.Indices[i] = uint32(i)
		}
	}

	// Pass 0: Replace NaN and Inf values, so the passes below see finite geometry.
	if opts.FixNaN {
		rep.NaNsFixed += mcleanFixNaN(m, att)
	}

	// Pass 1: Merge by Distance.
	if opts.Weld > 0 {
		rep.VerticesWelded += mcleanWeldVertices(m, att, opts)
	}

	// Pass 2: Remove Degenerate & Duplicate Triangles.
	if opts.RemoveDegenerate {
		removed, kept := authormeshchair.DissolveSlivers(m, att, opts.MinArea, max(opts.Weld, opts.WeldLater), space)
		rep.DegenerateRemoved += removed
		rep.DegenerateKept += kept
	}
	if opts.RemoveDuplicates {
		rep.DuplicatesRemoved += mcleanRemoveDuplicateTriangles(m)
	}

	// Pass 3: Remove Loose / Unreferenced Vertices.
	if opts.RemoveLoose {
		rep.LooseVerticesRemoved += mcleanRemoveLooseVertices(m, att)
	}

	// Pass 4: Fix inside-out shell winding and/or recalculate normals & tangents.
	flipped := 0
	if opts.FixWinding && len(m.Indices) >= 3 {
		flipped = mcleanFixShellWinding(m, opts.Weld/space.Scale())
		rep.ShellsFlipped += flipped
	}
	if (opts.RecalcNormals || flipped > 0) && len(m.Positions) > 0 && len(m.Indices) >= 3 {
		mcleanRecomputeNormalsAndTangents(m)
	}

	// Pass 5: Replace invalid normals and normalize the rest.
	if opts.FixNormals {
		rep.NormalsFixed += mcleanFixNormals(m)
	}

	// Pass 6: Orthonormalize existing tangents against the normals.
	if opts.FixTangents {
		rep.TangentsFixed += mcleanFixTangents(m)
	}
}

// mcleanFixNaN sets every NaN or Inf component of the positions, normals, tangents, UVs, colours and skin weights to 0 and returns how many it set.
func mcleanFixNaN(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments) int {
	fixed := 0
	fix := func(v *float32) {
		if f := float64(*v); math.IsNaN(f) || math.IsInf(f, 0) {
			*v = 0
			fixed++
		}
	}
	for i := range m.Positions {
		fix(&m.Positions[i].X)
		fix(&m.Positions[i].Y)
		fix(&m.Positions[i].Z)
	}
	for i := range m.Normals {
		fix(&m.Normals[i].X)
		fix(&m.Normals[i].Y)
		fix(&m.Normals[i].Z)
	}
	vec2s := func(s []math3d.Vec2) {
		for i := range s {
			fix(&s[i].X)
			fix(&s[i].Y)
		}
	}
	vec4s := func(s []math3d.Vec4) {
		for i := range s {
			fix(&s[i].X)
			fix(&s[i].Y)
			fix(&s[i].Z)
			fix(&s[i].W)
		}
	}
	vec2s(m.UVs)
	vec2s(m.UV2s)
	vec4s(m.Tangents)
	vec4s(m.LinearColors)
	if att != nil {
		// The part's vertex colours often share the mesh's linear colours; fix them once.
		if len(att.VertexColors) > 0 && (len(m.LinearColors) == 0 || &att.VertexColors[0] != &m.LinearColors[0]) {
			vec4s(att.VertexColors)
		}
		if att.Skin != nil {
			vec4s(att.Skin.Weights)
		}
	}
	return fixed
}

// mcleanFixTangents makes every existing tangent unit length and perpendicular to its normal by Gram-Schmidt, with w -1 or +1, replacing one it cannot orthonormalize with a vector perpendicular to the normal, and returns how many it changed.
func mcleanFixTangents(m *render3d.Mesh) int {
	n := len(m.Positions)
	if len(m.Tangents) != n || n == 0 {
		return 0
	}
	unit := func(v [3]float64) ([3]float64, bool) {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
			return [3]float64{}, false
		}
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}, true
	}
	var faceNormals []math3d.Vec3
	fixed := 0
	for i := range n {
		var nv [3]float64
		ok := false
		if len(m.Normals) == n {
			nv, ok = unit(mcleanNorm64(m.Normals[i]))
		}
		if !ok {
			if faceNormals == nil {
				tmp := render3d.Mesh{Positions: m.Positions, Indices: m.Indices}
				mcleanFixNormals(&tmp)
				faceNormals = tmp.Normals
			}
			nv = mcleanNorm64(faceNormals[i])
		}
		t := m.Tangents[i]
		tv := [3]float64{float64(t.X), float64(t.Y), float64(t.Z)}
		tw := float64(t.W)
		finite := mcleanIsFiniteVec3(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}) && !math.IsNaN(tw) && !math.IsInf(tw, 0)
		w := 1.0
		if finite && tw < 0 {
			w = -1
		}
		if finite {
			l := math.Sqrt(tv[0]*tv[0] + tv[1]*tv[1] + tv[2]*tv[2])
			d := nv[0]*tv[0] + nv[1]*tv[1] + nv[2]*tv[2]
			if math.Abs(l-1) <= mcleanTangentTol && math.Abs(d) <= mcleanTangentTol && math.Abs(tw-w) <= mcleanTangentTol {
				continue
			}
		}
		tu, ok := [3]float64{}, false
		if finite {
			d := nv[0]*tv[0] + nv[1]*tv[1] + nv[2]*tv[2]
			tu, ok = unit([3]float64{tv[0] - nv[0]*d, tv[1] - nv[1]*d, tv[2] - nv[2]*d})
		}
		if !ok {
			// Any vector perpendicular to the normal: X projected off it, or Y when the normal is near X.
			ref := [3]float64{1, 0, 0}
			if math.Abs(nv[0]) >= 0.9 {
				ref = [3]float64{0, 1, 0}
			}
			d := nv[0]*ref[0] + nv[1]*ref[1] + nv[2]*ref[2]
			if tu, ok = unit([3]float64{ref[0] - nv[0]*d, ref[1] - nv[1]*d, ref[2] - nv[2]*d}); !ok {
				tu = [3]float64{1, 0, 0}
			}
		}
		m.Tangents[i] = math3d.Vec4{X: mcleanCleanZero(float32(tu[0])), Y: mcleanCleanZero(float32(tu[1])), Z: mcleanCleanZero(float32(tu[2])), W: float32(w)}
		fixed++
	}
	return fixed
}

// mcleanAttrsMatch reports whether two vertices of m may become one: always with IgnoreSeams, else when their normals, UVs, colours, skin weights and morphs agree within the options' tolerances.
func mcleanAttrsMatch(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, opts MeshCleanOptions) func(a, b int) bool {
	n := len(m.Positions)
	hasNorm := len(m.Normals) == n
	hasUV := len(m.UVs) == n
	hasUV2 := len(m.UV2s) == n
	hasCol := len(m.Colors) == n
	hasLinCol := len(m.LinearColors) == n
	hasVCol := att != nil && len(att.VertexColors) == n
	hasSkin := att != nil && att.Skin != nil && len(att.Skin.Joints) == n && len(att.Skin.Weights) == n
	var morphs []scenemodel.MorphTarget
	if att != nil && len(att.MorphTargets) > 0 {
		morphs = att.MorphTargets
	}

	uvEpsSq := opts.UVEps * opts.UVEps
	attrEpsSq := mcleanAttrEps * mcleanAttrEps
	minNormDot := math.Cos(opts.NormalAngleDeg*math.Pi/180.0) - 1e-6

	return func(a, b int) bool {
		if !opts.IgnoreSeams {
			if hasNorm {
				na := mcleanNorm64(m.Normals[a])
				nb := mcleanNorm64(m.Normals[b])
				la := na[0]*na[0] + na[1]*na[1] + na[2]*na[2]
				lb := nb[0]*nb[0] + nb[1]*nb[1] + nb[2]*nb[2]
				if la > 0 && lb > 0 {
					dot := na[0]*nb[0] + na[1]*nb[1] + na[2]*nb[2]
					if dot < minNormDot {
						return false
					}
				} else if (la > 0) != (lb > 0) {
					return false
				}
			}
			if hasUV && mcleanVec2DistSq(m.UVs[a], m.UVs[b]) > uvEpsSq {
				return false
			}
			if hasUV2 && mcleanVec2DistSq(m.UV2s[a], m.UV2s[b]) > uvEpsSq {
				return false
			}
			if hasCol && m.Colors[a] != m.Colors[b] {
				return false
			}
			if hasLinCol && mcleanVec4DistSq(m.LinearColors[a], m.LinearColors[b]) > attrEpsSq {
				return false
			}
			if hasVCol && mcleanVec4DistSq(att.VertexColors[a], att.VertexColors[b]) > attrEpsSq {
				return false
			}
			if hasSkin {
				if att.Skin.Joints[a] != att.Skin.Joints[b] {
					return false
				}
				if mcleanVec4DistSq(att.Skin.Weights[a], att.Skin.Weights[b]) > attrEpsSq {
					return false
				}
			}
			for mi := range morphs {
				mt := &morphs[mi]
				if len(mt.Positions) == n && mcleanVec3DistSq(mt.Positions[a], mt.Positions[b]) > attrEpsSq {
					return false
				}
				if len(mt.Normals) == n && mcleanVec3DistSq(mt.Normals[a], mt.Normals[b]) > attrEpsSq {
					return false
				}
			}
		}
		return true
	}
}

// mcleanWeldVertices merges the vertices of m at one position whose attributes match, which authormeshchair.WeldPlaces has brought together from the weld distance around, and returns how many went.
func mcleanWeldVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, opts MeshCleanOptions) int {
	n := len(m.Positions)
	if n == 0 {
		return 0
	}
	match := mcleanAttrsMatch(m, att, opts)
	at := make(map[math3d.Vec3][]uint32, n)
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)
	welded := 0
	for i, p := range m.Positions {
		same := at[p]
		if k := slices.IndexFunc(same, func(out uint32) bool { return match(int(keepOrder[out]), i) }); k >= 0 {
			remap[i] = same[k]
			welded++
			continue
		}
		remap[i] = uint32(len(keepOrder))
		at[p] = append(same, remap[i])
		keepOrder = append(keepOrder, uint32(i))
	}

	if welded == 0 {
		return 0
	}

	mcleanRemapVertices(m, att, keepOrder)
	for i, idx := range m.Indices {
		if int(idx) < n {
			m.Indices[i] = remap[idx]
		}
	}
	return welded
}

// mcleanRemoveDuplicateTriangles drops the triangles whose vertices an earlier one has, in any order, and those with an index out of range.
func mcleanRemoveDuplicateTriangles(m *render3d.Mesh) (dups int) {
	n := uint32(len(m.Positions))
	triCount := len(m.Indices) / 3
	kept := make([]uint32, 0, len(m.Indices))
	picked := make([]int, 0, triCount)
	seen := make(map[[3]uint32]struct{}, triCount)

	for t := range triCount {
		a, b, c := m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
		if a >= n || b >= n || c >= n {
			continue
		}
		key := mcleanSortTriple(a, b, c)
		if _, exists := seen[key]; exists {
			dups++
			continue
		}
		seen[key] = struct{}{}
		kept = append(kept, a, b, c)
		picked = append(picked, t)
	}
	m.Faces = meshfaces.Pick(m.Faces, len(m.Indices)/3, picked)
	m.Indices = kept
	return dups
}

// mcleanRemoveLooseVertices compacts vertex buffers and remaps indices so zero unreferenced vertices remain.
func mcleanRemoveLooseVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments) int {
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
	mcleanRemapVertices(m, att, keepOrder)
	for i, idx := range m.Indices {
		if int(idx) < n {
			m.Indices[i] = remap[idx]
		}
	}
	return removed
}

// mcleanFixShellWinding partitions triangles into connected shells (joining across coincident spatial vertices
// so hard-edged closed meshes are recognized as single closed shells) and flips any closed shell whose
// signed volume is negative.
func mcleanFixShellWinding(m *render3d.Mesh, weldEps float64) int {
	n := len(m.Positions)
	triCount := len(m.Indices) / 3
	if n == 0 || triCount < 4 {
		return 0
	}

	// Group spatially coincident vertices so split-normal hard edges stay connected in shell topology.
	eps := weldEps
	if eps <= 0 {
		eps = DefaultMeshCleanWeld
	}
	epsSq := eps * eps
	grid := make(map[[3]int64][]int, n)
	spatialID := make([]int, n)
	spatialRep := make([]math3d.Vec3, 0, n)
	for i, p := range m.Positions {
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
						if mcleanVec3DistSq(spatialRep[sid], p) <= epsSq {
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

	type mcleanEdge struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	makeEdge := func(u, v int) mcleanEdge {
		if u < v {
			return mcleanEdge{u, v}
		}
		return mcleanEdge{v, u}
	}

	edgeTris := make(map[mcleanEdge][]int, triCount*3/2)
	triEdges := make([][3]mcleanEdge, triCount)
	for t := range triCount {
		i0, i1, i2 := int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		s0, s1, s2 := spatialID[i0], spatialID[i1], spatialID[i2]
		e0 := makeEdge(s0, s1)
		e1 := makeEdge(s1, s2)
		e2 := makeEdge(s2, s0)
		triEdges[t] = [3]mcleanEdge{e0, e1, e2}
		edgeTris[e0] = append(edgeTris[e0], t)
		edgeTris[e1] = append(edgeTris[e1], t)
		edgeTris[e2] = append(edgeTris[e2], t)
	}

	visited := make([]bool, triCount)
	queue := make([]int, 0, triCount)
	shellsFlipped := 0

	for start := range triCount {
		if visited[start] {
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

		// A shell is closed iff every edge in the shell is shared by at least 2 triangles.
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

		// Compute centroid for numerically stable signed volume.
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
			// dot(a, cross(b, d))
			crx := by*dz - bz*dy
			cry := bz*dx - bx*dz
			crz := bx*dy - by*dx
			vol6 += ax*crx + ay*cry + az*crz
		}

		if vol6 < -1e-12 {
			for _, t := range queue {
				m.Indices[3*t+1], m.Indices[3*t+2] = m.Indices[3*t+2], m.Indices[3*t+1]
			}
			shellsFlipped++
		}
	}

	return shellsFlipped
}

// mcleanRecomputeNormalsAndTangents computes clean area-weighted unit vertex normals and,
// when UVs are present, regenerates glTF tangents.
func mcleanRecomputeNormalsAndTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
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
	norms := make([]math3d.Vec3, n)
	for i := range n {
		nx, ny, nz := acc[i][0], acc[i][1], acc[i][2]
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if l > 1e-12 {
			norms[i] = math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
		} else {
			norms[i] = math3d.Vec3{Y: 1}
		}
	}
	m.Normals = norms
	if len(m.UVs) == n && len(m.Indices) >= 3 {
		_ = authorcore.GenerateGLTFAwareTangents(m)
	}
}

func mcleanDropEmptyPrimitives(b *scenemodel.Built) int {
	if b == nil {
		return 0
	}
	protected := make(map[*scene3d.Node]bool)
	for _, s := range b.Skins {
		if s == nil {
			continue
		}
		for _, j := range s.Joints {
			if j != nil {
				protected[j] = true
			}
		}
	}
	for _, m := range b.Models {
		if m == nil || m.Doc == nil {
			continue
		}
		for _, anim := range m.Doc.Animations {
			for _, ch := range anim.Channels {
				if ch.TargetNode >= 0 && ch.TargetNode < len(m.Nodes) && m.Nodes[ch.TargetNode] != nil {
					protected[m.Nodes[ch.TargetNode]] = true
				}
			}
		}
	}

	removed := 0
	out := b.Drawables[:0]
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		kept := make([]scenemodel.Part, 0, len(d.Parts))
		keptMorphs := make([][]scenemodel.MorphTarget, 0, len(d.Parts))
		hasAnyMorph := false
		for pi := range d.Parts {
			p := d.Parts[pi]
			if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) < 3 {
				removed++
				continue
			}
			mt := d.MorphTargets(pi)
			if len(mt) > 0 {
				hasAnyMorph = true
			}
			kept = append(kept, p)
			keptMorphs = append(keptMorphs, mt)
		}
		if len(kept) == 0 {
			if d.Node != nil && len(d.Node.Children()) == 0 && !protected[d.Node] {
				for name, n := range b.Objects {
					if n == d.Node {
						delete(b.Objects, name)
					}
				}
				d.Node.Detach(false)
			}
			continue
		}
		d.Parts = kept
		if hasAnyMorph {
			for pi, mt := range keptMorphs {
				if len(mt) > 0 {
					_ = d.SetMorphTargets(pi, mt)
				}
			}
		}
		out = append(out, d)
	}
	b.Drawables = out
	return removed
}

func mcleanStripUnusedMaterials(b *scenemodel.Built) int {
	if b == nil {
		return 0
	}
	remap := make(map[uint32]uint32)
	var nextID uint32 = 1
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			oldID := d.Parts[pi].MaterialID
			newID, ok := remap[oldID]
			if !ok {
				newID = nextID
				nextID++
				remap[oldID] = newID
			}
			d.Parts[pi].MaterialID = newID
		}
	}

	// Compact b.Models[k].Doc.Materials in deterministic key order so unused glTF materials are dropped.
	keys := make([]string, 0, len(b.Models))
	for k := range b.Models {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		m := b.Models[k]
		if m == nil || m.Doc == nil || len(m.Doc.Materials) == 0 {
			continue
		}
		used := make([]bool, len(m.Doc.Materials))
		for _, mesh := range m.Doc.Meshes {
			for _, prim := range mesh.Primitives {
				if prim.Mode != gltf.ModeTriangles && prim.Mode != gltf.ModeTriangleStrip && prim.Mode != gltf.ModeTriangleFan {
					continue
				}
				if prim.Material >= 0 && prim.Material < len(used) {
					used[prim.Material] = true
				}
			}
		}
		docRemap := make([]int, len(m.Doc.Materials))
		keptMats := make([]gltf.Material, 0, len(m.Doc.Materials))
		for mi, u := range used {
			if u {
				docRemap[mi] = len(keptMats)
				keptMats = append(keptMats, m.Doc.Materials[mi])
			} else {
				docRemap[mi] = -1
			}
		}
		if len(keptMats) < len(m.Doc.Materials) {
			m.Doc.Materials = keptMats
			for mi := range m.Doc.Meshes {
				for pi := range m.Doc.Meshes[mi].Primitives {
					pm := m.Doc.Meshes[mi].Primitives[pi].Material
					if pm >= 0 && pm < len(docRemap) {
						m.Doc.Meshes[mi].Primitives[pi].Material = docRemap[pm]
					}
				}
			}
		}
	}

	return int(nextID - 1)
}

func mcleanRemapVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, keepOrder []uint32) {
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

func mcleanNorm64(v math3d.Vec3) [3]float64 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return [3]float64{}
	}
	return [3]float64{x / l, y / l, z / l}
}

func mcleanVec2DistSq(a, b math3d.Vec2) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	return dx*dx + dy*dy
}

func mcleanVec3DistSq(a, b math3d.Vec3) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	dz := float64(a.Z) - float64(b.Z)
	return dx*dx + dy*dy + dz*dz
}

func mcleanVec4DistSq(a, b math3d.Vec4) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	dz := float64(a.Z) - float64(b.Z)
	dw := float64(a.W) - float64(b.W)
	return dx*dx + dy*dy + dz*dz + dw*dw
}

func mcleanTriArea(a, b, c math3d.Vec3) float64 {
	e1x, e1y, e1z := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y), float64(b.Z)-float64(a.Z)
	e2x, e2y, e2z := float64(c.X)-float64(a.X), float64(c.Y)-float64(a.Y), float64(c.Z)-float64(a.Z)
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func mcleanSortTriple(a, b, c uint32) [3]uint32 {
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

// mcleanFixNormals replaces any missing, NaN, Inf, or near-zero normal (|n| < 1e-6)
// with the incident area-weighted smooth/face normal, and normalizes all normals to unit length.
func mcleanFixNormals(m *render3d.Mesh) int {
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
				X: mcleanCleanZero(float32(nx / l)),
				Y: mcleanCleanZero(float32(ny / l)),
				Z: mcleanCleanZero(float32(nz / l)),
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
		if !mcleanIsFiniteVec3(v) {
			m.Normals[i] = fallbackNormal(i)
			fixed++
			continue
		}
		l := math.Sqrt(x*x + y*y + z*z)
		if l < mcleanMinNormalLen || math.IsNaN(l) || math.IsInf(l, 0) {
			m.Normals[i] = fallbackNormal(i)
			fixed++
			continue
		}
		m.Normals[i] = math3d.Vec3{
			X: mcleanCleanZero(float32(x / l)),
			Y: mcleanCleanZero(float32(y / l)),
			Z: mcleanCleanZero(float32(z / l)),
		}
		if math.Abs(l-1.0) > mcleanUnitNormTol {
			fixed++
		}
	}
	return fixed
}

func mcleanIsFiniteVec3(v math3d.Vec3) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsInf(float64(v.X), 0) &&
		!math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.Y), 0) &&
		!math.IsNaN(float64(v.Z)) && !math.IsInf(float64(v.Z), 0)
}

func mcleanCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}
