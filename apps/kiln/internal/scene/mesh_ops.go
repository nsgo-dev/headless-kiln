package scene

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// MeshProcessOptions configures ApplyMeshModifiers.
type MeshProcessOptions struct {
	SubdivideLevels int     // 0 disables; 1..3 runs Loop subdivision
	DecimateRatio   float32 // (0, 1) fraction of triangles to keep
	TargetTriangles int     // explicit per-part target triangles (>0 overrides DecimateRatio)
	MaxError        float32 // optional QEM error bound
	Organic         OrganicDeformOptions
	UnwrapUV        bool    // generate non-overlapping planar UV charts via lightbake.UnwrapMesh
	Center          bool    // shift X/Z (or X/Y/Z if !Ground) bounds center to origin
	Ground          bool    // shift Y so bounds minY == 0
	NormalizeSize   float32 // when > 0, uniformly scale max bounding-box extent to this value (metres)
}

// MeshProcessReport summarises before/after geometry counts and transforms from ApplyMeshModifiers.
type MeshProcessReport struct {
	BeforeTriangles int     `json:"beforeTriangles"`
	AfterTriangles  int     `json:"afterTriangles"`
	BeforeVertices  int     `json:"beforeVertices"`
	AfterVertices   int     `json:"afterVertices"`
	UVCharts        int     `json:"uvCharts,omitempty"`
	ScaleApplied    float64 `json:"scaleApplied,omitempty"`
	OffsetApplied   *Vec    `json:"offsetApplied,omitempty"`
}

// SnapshotDrawableMeshes captures a deep copy of every drawable's parts in b and returns a closure that restores them verbatim (used for generating multiple LOD levels from the same base mesh).
func SnapshotDrawableMeshes(b *scenemodel.Built) func() {
	if b == nil {
		return func() {}
	}
	type partSnap struct {
		mesh         render3d.Mesh
		meshID       uint32
		vertexColors []math3d.Vec4
		lods         []scenemodel.PartLOD
	}
	snaps := make([][]partSnap, len(b.Drawables))
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		ps := make([]partSnap, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			ps[pi] = partSnap{
				mesh:         cloneMesh(p.Mesh),
				meshID:       p.MeshID,
				vertexColors: append([]math3d.Vec4(nil), p.VertexColors...),
				lods:         append([]scenemodel.PartLOD(nil), p.LODs...),
			}
		}
		snaps[di] = ps
	}
	return func() {
		for di, d := range b.Drawables {
			if d == nil || di >= len(snaps) {
				continue
			}
			for pi := range d.Parts {
				if pi >= len(snaps[di]) {
					continue
				}
				p := &d.Parts[pi]
				s := snaps[di][pi]
				p.Mesh = cloneMesh(s.mesh)
				p.MeshID = s.meshID
				p.VertexColors = append([]math3d.Vec4(nil), s.vertexColors...)
				p.LODs = append([]scenemodel.PartLOD(nil), s.lods...)
			}
		}
	}
}

// ApplyMeshModifiers applies, in this order, subdivision, the organic modifiers (mirror, smooth, taper, twist, bend), QEM decimation, world-space centering/grounding/normalization, and automatic UV unwrapping to every visible drawable in b, assigning fresh unique MeshIDs to mutated parts.
func ApplyMeshModifiers(b *scenemodel.Built, opts MeshProcessOptions) (MeshProcessReport, error) {
	if b == nil {
		return MeshProcessReport{}, fmt.Errorf("scene is not built")
	}
	var rep MeshProcessReport
	countGeo := func() (tris, verts int) {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				m := d.Parts[pi].Mesh
				verts += len(m.Positions)
				if len(m.Indices) >= 3 {
					tris += len(m.Indices) / 3
				} else {
					tris += len(m.Positions) / 3
				}
			}
		}
		return tris, verts
	}
	rep.BeforeTriangles, rep.BeforeVertices = countGeo()

	// Find highest existing MeshID so mutated parts get distinct IDs for ExportGLB accessor deduplication.
	var nextMeshID uint32 = 1
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if d.Parts[pi].MeshID >= nextMeshID {
				nextMeshID = d.Parts[pi].MeshID + 1
			}
		}
	}

	// mutatePart stores m and its vertex colours vc (nil when the part has none) as part p's new geometry under a fresh MeshID.
	mutatePart := func(p *scenemodel.Part, m render3d.Mesh, vc []math3d.Vec4) {
		p.Mesh = m
		p.MeshID = nextMeshID
		nextMeshID++
		p.LODs = nil
		p.VertexColors = vc
	}

	// 1. Subdivide each visible part in local space.
	if opts.SubdivideLevels > 0 {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				sm, err := p.Mesh.Subdivide(opts.SubdivideLevels)
				if err != nil {
					return rep, fmt.Errorf("%s part %d subdivide: %w", d.Object, pi, err)
				}
				ex := subdivideExtras(p.Mesh, sm, opts.SubdivideLevels, vertexExtras{Colors: p.VertexColors})
				mutatePart(p, sm, ex.Colors)
			}
		}
	}

	// 1b. Apply organic symmetry, Taubin smoothing, and taper/twist/bend deformations before decimating, so -mirror cannot double a -target-tris or -decimate budget and smoothing works on the full-resolution surface (the order the -lods path already uses).
	if opts.Organic.active() {
		applyOrganicModifiers(b, opts.Organic, &nextMeshID)
	}

	// 1c. QEM-decimate each visible part to the requested budget.
	if opts.TargetTriangles > 0 || (opts.DecimateRatio > 0 && opts.DecimateRatio < 1) {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				sm, err := render3d.SimplifyMesh(p.Mesh, render3d.SimplifyOptions{
					Ratio:           opts.DecimateRatio,
					TargetTriangles: opts.TargetTriangles,
					MaxError:        opts.MaxError,
				})
				if err != nil {
					return rep, fmt.Errorf("%s part %d decimate: %w", d.Object, pi, err)
				}
				ex := transferExtrasNearest(p.Mesh.Positions, sm.Positions, vertexExtras{Colors: p.VertexColors})
				mutatePart(p, sm, ex.Colors)
			}
		}
	}

	// 2. Apply world-space normalize-size / center / ground by baking into vertices on identity nodes when requested.
	if opts.NormalizeSize > 0 || opts.Center || opts.Ground {
		bounds, ok, _ := TargetBounds(b, "")
		if ok {
			scale := float32(1)
			if opts.NormalizeSize > 0 {
				sz := bounds.Size()
				maxDim := max(sz.X, max(sz.Y, sz.Z))
				if maxDim > 1e-6 {
					scale = opts.NormalizeSize / maxDim
				}
				rep.ScaleApplied = round4Topo(float64(scale))
			}
			// Scaled bounds before translation.
			scaledMin := bounds.Min.Scale(scale)
			scaledCenter := bounds.Center().Scale(scale)
			var offset math3d.Vec3
			if opts.Center {
				offset.X = -scaledCenter.X
				offset.Z = -scaledCenter.Z
				if !opts.Ground {
					offset.Y = -scaledCenter.Y
				}
			}
			if opts.Ground {
				offset.Y = -scaledMin.Y
			}
			if offset.LenSq() > 1e-12 {
				v := Vec{round4Topo(float64(offset.X)), round4Topo(float64(offset.Y)), round4Topo(float64(offset.Z))}
				rep.OffsetApplied = &v
			}

			// Capture original world matrices first before resetting node transforms.
			origWMs := make([]math3d.Mat4, len(b.Drawables))
			for i, d := range b.Drawables {
				if d != nil && d.Node != nil && nodeChainVisible(d.Node) {
					origWMs[i] = d.Node.WorldMatrix()
				}
			}

			// Bake world transform + scale + offset into each visible drawable's mesh while keeping nodes in b.Layers.
			for i, d := range b.Drawables {
				if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
					continue
				}
				wm := origWMs[i]
				nMat := normalMatrix3(wm)
				flip := mat3Det(wm) < 0
				for pi := range d.Parts {
					p := &d.Parts[pi]
					m := cloneMesh(p.Mesh)
					for vi, pos := range m.Positions {
						wp := wm.TransformPoint(pos)
						m.Positions[vi] = wp.Scale(scale).Add(offset)
					}
					for vi, n := range m.Normals {
						wn := mulMat3Vec3(nMat, n)
						if wn.LenSq() > 1e-12 {
							wn = wn.Norm()
						}
						m.Normals[vi] = wn
					}
					if flip {
						p.VertexColors = flipMeshWinding(&m, p.VertexColors)
					}
					p.Mesh = m
					p.MeshID = nextMeshID
					nextMeshID++
					p.LODs = nil
				}
			}
			// Reset local transforms along every visible drawable's ancestor chain to identity so world == baked mesh space.
			for _, d := range b.Drawables {
				if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
					continue
				}
				for cur := d.Node; cur != nil; cur = cur.Parent() {
					cur.SetLocal(math3d.TransformIdentity())
				}
			}
		}
	}

	// 3. Auto-UV unwrap in world scale if requested.
	if opts.UnwrapUV {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			wm := d.Node.WorldMatrix()
			for pi := range d.Parts {
				p := &d.Parts[pi]
				res, err := lightbake.UnwrapMesh(p.Mesh, wm, 16, 2, 1024)
				if err != nil {
					return rep, fmt.Errorf("%s part %d unwrap-uv: %w", d.Object, pi, err)
				}
				m, srcIdx, err := applyUnwrappedUV(p.Mesh, res)
				if err != nil {
					return rep, fmt.Errorf("%s part %d unwrap-uv: %w", d.Object, pi, err)
				}
				vc := p.VertexColors
				if srcIdx != nil {
					vc = expandVec4(vc, srcIdx, len(p.Mesh.Positions))
				}
				mutatePart(p, m, vc)
				rep.UVCharts += len(res.Charts)
			}
		}
	}

	rep.AfterTriangles, rep.AfterVertices = countGeo()
	return rep, nil
}

func cloneMesh(m render3d.Mesh) render3d.Mesh {
	out := m
	if len(m.Positions) > 0 {
		out.Positions = append([]math3d.Vec3(nil), m.Positions...)
	}
	if len(m.Normals) > 0 {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if len(m.UVs) > 0 {
		out.UVs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if len(m.UV2s) > 0 {
		out.UV2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	if len(m.Tangents) > 0 {
		out.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
	}
	if len(m.Colors) > 0 {
		out.Colors = append([]core.Color(nil), m.Colors...)
	}
	if len(m.Indices) > 0 {
		out.Indices = append([]uint32(nil), m.Indices...)
	}
	return out
}

// flipMeshWinding reverses the winding of every triangle of m, which the caller owns, and returns vc, the part's vertex colours, reordered to match: a copy when m is unindexed and its vertices move, vc itself otherwise.
func flipMeshWinding(m *render3d.Mesh, vc []math3d.Vec4) []math3d.Vec4 {
	if len(m.Indices) >= 3 {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			m.Indices[i+1], m.Indices[i+2] = m.Indices[i+2], m.Indices[i+1]
		}
		return vc
	}
	n := len(m.Positions)
	if len(vc) == n {
		vc = append([]math3d.Vec4(nil), vc...)
	}
	swap := func(i int) {
		m.Positions[i+1], m.Positions[i+2] = m.Positions[i+2], m.Positions[i+1]
		if len(m.Normals) == n {
			m.Normals[i+1], m.Normals[i+2] = m.Normals[i+2], m.Normals[i+1]
		}
		if len(m.UVs) == n {
			m.UVs[i+1], m.UVs[i+2] = m.UVs[i+2], m.UVs[i+1]
		}
		if len(m.UV2s) == n {
			m.UV2s[i+1], m.UV2s[i+2] = m.UV2s[i+2], m.UV2s[i+1]
		}
		if len(m.Tangents) == n {
			m.Tangents[i+1], m.Tangents[i+2] = m.Tangents[i+2], m.Tangents[i+1]
		}
		if len(m.Colors) == n {
			m.Colors[i+1], m.Colors[i+2] = m.Colors[i+2], m.Colors[i+1]
		}
		if len(vc) == n {
			vc[i+1], vc[i+2] = vc[i+2], vc[i+1]
		}
	}
	for i := 0; i+2 < n; i += 3 {
		swap(i)
	}
	return vc
}

// expandVec4 returns vs re-indexed by srcIdx (one entry per new vertex naming its source vertex), or nil when vs does not hold one value per each of the n source vertices.
func expandVec4(vs []math3d.Vec4, srcIdx []int, n int) []math3d.Vec4 {
	if len(vs) != n || n == 0 {
		return nil
	}
	out := make([]math3d.Vec4, len(srcIdx))
	for i, s := range srcIdx {
		out[i] = vs[s]
	}
	return out
}

// applyUnwrappedUV stores res's UVs on a copy of m as both UV sets. When res is per corner it rebuilds m with one vertex per triangle corner, copying normals and colours, and also returns each new vertex's source vertex in m so the caller can expand per-vertex data kept outside the mesh; otherwise the vertex order is unchanged and srcIdx is nil. Tangents, which follow the UVs, are regenerated when m had them.
func applyUnwrappedUV(m render3d.Mesh, res lightbake.UnwrapResult) (out render3d.Mesh, srcIdx []int, err error) {
	hadTangents := len(m.Tangents) == len(m.Positions) && len(m.Tangents) > 0
	if !res.PerCorner && len(res.UV2) == len(m.Positions) {
		out = cloneMesh(m)
		out.UVs = append([]math3d.Vec2(nil), res.UV2...)
		out.UV2s = append([]math3d.Vec2(nil), res.UV2...)
	} else {
		out, srcIdx = expandUnwrappedCorners(m, res)
	}
	if hadTangents {
		out.Tangents = nil
		if err := out.GenerateTangents(); err != nil {
			return render3d.Mesh{}, nil, err
		}
	}
	return out, srcIdx, nil
}

// expandUnwrappedCorners rebuilds m with one vertex per triangle corner carrying res's per-corner UV, so chart seams never smear across shared indices, and returns each new vertex's source vertex.
func expandUnwrappedCorners(m render3d.Mesh, res lightbake.UnwrapResult) (render3d.Mesh, []int) {
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	nVerts := triCount * 3
	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, nVerts),
		UVs:       make([]math3d.Vec2, 0, nVerts),
		UV2s:      make([]math3d.Vec2, 0, nVerts),
		Indices:   make([]uint32, 0, nVerts),
	}
	srcIdx := make([]int, 0, nVerts)
	hasNorm := len(m.Normals) == len(m.Positions)
	if hasNorm {
		out.Normals = make([]math3d.Vec3, 0, nVerts)
	}
	hasColor := len(m.Colors) == len(m.Positions) && len(m.Colors) > 0
	if hasColor {
		out.Colors = make([]core.Color, 0, nVerts)
	}
	for ti := range triCount {
		for k := range 3 {
			corner := ti*3 + k
			src := corner
			if indexed {
				src = int(m.Indices[corner])
			}
			if src >= len(m.Positions) {
				continue
			}
			srcIdx = append(srcIdx, src)
			out.Positions = append(out.Positions, m.Positions[src])
			if hasNorm {
				out.Normals = append(out.Normals, m.Normals[src])
			}
			if hasColor {
				out.Colors = append(out.Colors, m.Colors[src])
			}
			var uv math3d.Vec2
			if corner < len(res.UV2) {
				uv = res.UV2[corner]
			}
			out.UVs = append(out.UVs, uv)
			out.UV2s = append(out.UV2s, uv)
			out.Indices = append(out.Indices, uint32(len(out.Positions)-1))
		}
	}
	if !hasNorm {
		// Compute flat normals so downstream shaders stay valid.
		out.Normals = make([]math3d.Vec3, len(out.Positions))
		for i := 0; i+2 < len(out.Positions); i += 3 {
			n := out.Positions[i+1].Sub(out.Positions[i]).Cross(out.Positions[i+2].Sub(out.Positions[i]))
			if n.LenSq() > 1e-12 {
				n = n.Norm()
			} else {
				n = math3d.Vec3{Y: 1}
			}
			out.Normals[i], out.Normals[i+1], out.Normals[i+2] = n, n, n
		}
	}
	return out, srcIdx
}
