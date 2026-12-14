package scene

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// PivotOrigin selects which reference point of a model is moved to the world origin (0, 0, 0).
type PivotOrigin string

const (
	PivotOriginNone         PivotOrigin = ""
	PivotOriginBoundsCenter PivotOrigin = "bounds-center"
	PivotOriginBottomCenter PivotOrigin = "bottom-center"
	PivotOriginTopCenter    PivotOrigin = "top-center"
	PivotOriginMassCenter   PivotOrigin = "mass-center"
	PivotOriginCursor       PivotOrigin = "cursor"
)

// ParsePivotOrigin parses a -origin flag value into a PivotOrigin.
func ParsePivotOrigin(s string) (PivotOrigin, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return PivotOriginNone, nil
	case string(PivotOriginBoundsCenter):
		return PivotOriginBoundsCenter, nil
	case string(PivotOriginBottomCenter):
		return PivotOriginBottomCenter, nil
	case string(PivotOriginTopCenter):
		return PivotOriginTopCenter, nil
	case string(PivotOriginMassCenter):
		return PivotOriginMassCenter, nil
	case string(PivotOriginCursor):
		return PivotOriginCursor, nil
	default:
		return PivotOriginNone, fmt.Errorf("want bounds-center, bottom-center, top-center, mass-center or cursor, got %q", s)
	}
}

// PivotOptions configures ApplyPivot.
type PivotOptions struct {
	// Origin selects which point of the model moves to world origin (0, 0, 0).
	Origin PivotOrigin
	// Cursor is the world-space point moved to (0, 0, 0) when Origin is PivotOriginCursor.
	Cursor math3d.Vec3
	// ApplyTransforms bakes every visible drawable's world translation, rotation and scale into its mesh vertices (transforming normals by the inverse-transpose and flipping winding on negative determinant) and resets node transforms to identity.
	ApplyTransforms bool
	// SnapGrid, when > 0, quantizes vertex coordinates to the nearest multiple of SnapGrid and recomputes normals cleanly.
	SnapGrid float64
}

// PivotReport summarizes the bounds, pivot shift, transform bake and grid snap performed by ApplyPivot.
type PivotReport struct {
	Origin          string  `json:"origin,omitempty"`
	OldBounds       *Box    `json:"oldBounds,omitempty"`
	NewBounds       *Box    `json:"newBounds,omitempty"`
	PivotShift      Vec     `json:"pivotShift"`
	TransformsBaked bool    `json:"transformsBaked"`
	FlippedParts    int     `json:"flippedParts,omitempty"`
	SnapGrid        float64 `json:"snapGrid,omitempty"`
	TotalVertices   int     `json:"totalVertices"`
	SnappedVertices int     `json:"snappedVertices,omitempty"`
	MaxSnapDelta    float64 `json:"maxSnapDelta,omitempty"`
}

// ApplyPivot applies Blender-style Set Origin, Apply All Transforms, and modular grid snapping to every visible drawable in b.
//
// Rigid node transforms are baked into vertices with inverse-transpose normals and winding reversal when the 3x3 determinant is negative, and their node chains are reset to identity. Skinned parts move their bind-space vertices, skeleton joints, and inverse bind matrices together using the same similarity convention as ApplyMeshModifiers, and morph targets follow the transform cleanly.
func ApplyPivot(b *scenemodel.Built, opts PivotOptions) (PivotReport, error) {
	if b == nil {
		return PivotReport{}, fmt.Errorf("scene is not built")
	}
	if _, err := ParsePivotOrigin(string(opts.Origin)); err != nil {
		return PivotReport{}, fmt.Errorf("invalid origin: %w", err)
	}
	if math.IsNaN(opts.SnapGrid) || math.IsInf(opts.SnapGrid, 0) || opts.SnapGrid < 0 {
		return PivotReport{}, fmt.Errorf("snap-grid must be finite and non-negative, got %v", opts.SnapGrid)
	}

	label := "-apply-transforms"
	if opts.Origin != PivotOriginNone {
		label = "-origin"
	} else if !opts.ApplyTransforms && opts.SnapGrid > 0 {
		label = "-snap-grid"
	}

	// Validate skin integrity before mutating anything.
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin != nil && !skinLengthsMatch(p) {
				return PivotReport{}, &MeshModifierError{
					Object:   d.Object,
					Part:     pi,
					Modifier: label,
					Msg:      fmt.Sprintf("its skin has %d joint and %d weight entries for %d vertices", len(p.Skin.Joints), len(p.Skin.Weights), len(p.Mesh.Positions)),
				}
			}
		}
	}

	rep := PivotReport{
		Origin: string(opts.Origin),
	}
	oldBounds, hasBounds := RestWorldBounds(b)
	if hasBounds {
		rep.OldBounds = box(oldBounds)
	}

	// Track MeshIDs, tangent requirements, vertex count, and negative-determinant rigid parts.
	mm := &meshMutator{next: 1}
	type tangentNeed struct {
		meshID uint32
		need   bool
	}
	tangents := map[*scenemodel.Part]tangentNeed{}
	ident := math3d.Mat4Identity()
	hasNonIdentity := false
	flippedParts := 0
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		vis := d.Node != nil && nodeChainVisible(d.Node)
		var wm math3d.Mat4
		if vis {
			wm = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID >= mm.next {
				mm.next = p.MeshID + 1
			}
			tangents[p] = tangentNeed{
				meshID: p.MeshID,
				need:   len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil,
			}
			if !vis {
				continue
			}
			rep.TotalVertices += len(p.Mesh.Positions)
			if !partSkinned(d, p) && wm != ident {
				hasNonIdentity = true
				if mat3Det(wm) < 0 {
					flippedParts++
				}
			}
		}
	}

	carry := newMorphCarrier(b)

	// 1. Apply All Transforms and/or Set Origin.
	if opts.ApplyTransforms || opts.Origin != PivotOriginNone {
		var shift math3d.Vec3
		switch opts.Origin {
		case PivotOriginBoundsCenter:
			if hasBounds {
				shift = oldBounds.Center().Scale(-1)
			}
		case PivotOriginBottomCenter:
			if hasBounds {
				c := oldBounds.Center()
				shift = math3d.Vec3{X: -c.X, Y: -oldBounds.Min.Y, Z: -c.Z}
			}
		case PivotOriginTopCenter:
			if hasBounds {
				c := oldBounds.Center()
				shift = math3d.Vec3{X: -c.X, Y: -oldBounds.Max.Y, Z: -c.Z}
			}
		case PivotOriginMassCenter:
			if hasBounds {
				mc := restWorldMassCenter(b, oldBounds)
				shift = mc.Scale(-1)
			}
		case PivotOriginCursor:
			shift = opts.Cursor.Scale(-1)
		}

		frames := carry.restFrames()
		if err := applySimilarity(b, mm, 1, shift, label); err != nil {
			return rep, err
		}
		if err := carry.similarity(frames, 1); err != nil {
			return rep, err
		}
		rep.TransformsBaked = true
		rep.FlippedParts = flippedParts
		rep.PivotShift = vec(shift)
	}

	// 2. Modular grid snapping in world space with clean normal recomputation.
	if opts.SnapGrid > 0 {
		ws, err := enterWorldSpace(b, mm, "-snap-grid")
		if err != nil {
			return rep, err
		}
		if hasNonIdentity && !rep.TransformsBaked {
			rep.TransformsBaked = true
			rep.FlippedParts = flippedParts
		}

		snappedVerts := 0
		maxDelta := 0.0
		step := opts.SnapGrid
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if len(p.Mesh.Positions) == 0 {
					continue
				}
				m := cloneMesh(p.Mesh)
				for vi, pos := range m.Positions {
					np := math3d.Vec3{
						X: snapGridCoord(pos.X, step),
						Y: snapGridCoord(pos.Y, step),
						Z: snapGridCoord(pos.Z, step),
					}
					if np != pos {
						snappedVerts++
						if dLen := float64(np.Sub(pos).Len()); dLen > maxDelta {
							maxDelta = dLen
						}
						m.Positions[vi] = np
					}
				}
				recomputePivotNormals(&m)
				if err := mm.set(d, pi, m, p.VertexColors, p.Skin, "-snap-grid"); err != nil {
					return rep, err
				}
			}
		}
		if err := ws.leave(b, mm, "-snap-grid"); err != nil {
			return rep, err
		}
		rep.SnapGrid = opts.SnapGrid
		rep.SnappedVertices = snappedVerts
		rep.MaxSnapDelta = round4Topo(maxDelta)
	}

	// 3. Regenerate tangents on mutated parts that had them or whose material samples a normal map.
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tn, ok := tangents[p]
			n := len(p.Mesh.Positions)
			if !ok || !tn.need || tn.meshID == p.MeshID || n == 0 || len(p.Mesh.UVs) != n {
				continue
			}
			m := p.Mesh
			hadNormals := len(m.Normals) == n
			if err := gltfTangents(&m); err != nil {
				return rep, fmt.Errorf("%s part %d tangents: %w", d.Object, pi, err)
			}
			if !hadNormals {
				m.Normals = nil
			}
			p.Mesh = m
		}
	}

	if newBounds, ok := RestWorldBounds(b); ok {
		rep.NewBounds = box(newBounds)
	}
	return rep, nil
}

// restWorldMassCenter computes the volume-weighted center of mass of b's visible triangles in rest world space, falling back to the triangle-area-weighted centroid for open or zero-volume meshes and to bounds.Center() when all triangles are degenerate.
func restWorldMassCenter(b *scenemodel.Built, bounds math3d.AABB) math3d.Vec3 {
	c := bounds.Center()
	ref := [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}

	var volSum float64
	var volMoment [3]float64
	var areaSum float64
	var areaMoment [3]float64

	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos < 3 {
				continue
			}
			worldPos := make([][3]float64, nPos)
			skinned := partSkinned(d, p) && skinLengthsMatch(p)
			if !skinned {
				for v, pos := range p.Mesh.Positions {
					wp := wm.TransformPoint(pos)
					worldPos[v] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				}
			} else if d.Skin.WorldSpace {
				for v, pos := range p.Mesh.Positions {
					worldPos[v] = [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
				}
			} else {
				jm, ok := jms[d.Skin]
				if !ok {
					jm = skinRestJointMatrices(d.Skin)
					jms[d.Skin] = jm
				}
				for v, pos := range p.Mesh.Positions {
					wp := blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
					worldPos[v] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				}
			}

			indexed := len(p.Mesh.Indices) >= 3
			triCount := triangleCount(p.Mesh)
			for t := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0 = int(p.Mesh.Indices[t*3])
					i1 = int(p.Mesh.Indices[t*3+1])
					i2 = int(p.Mesh.Indices[t*3+2])
				} else {
					i0, i1, i2 = t*3, t*3+1, t*3+2
				}
				if i0 >= nPos || i1 >= nPos || i2 >= nPos {
					continue
				}
				a, bv, cv := worldPos[i0], worldPos[i1], worldPos[i2]

				// Area-weighted centroid contribution.
				e1 := [3]float64{bv[0] - a[0], bv[1] - a[1], bv[2] - a[2]}
				e2 := [3]float64{cv[0] - a[0], cv[1] - a[1], cv[2] - a[2]}
				cr := [3]float64{
					e1[1]*e2[2] - e1[2]*e2[1],
					e1[2]*e2[0] - e1[0]*e2[2],
					e1[0]*e2[1] - e1[1]*e2[0],
				}
				area := 0.5 * math.Sqrt(cr[0]*cr[0]+cr[1]*cr[1]+cr[2]*cr[2])
				if area > 0 {
					areaSum += area
					areaMoment[0] += area * (a[0] + bv[0] + cv[0]) / 3.0
					areaMoment[1] += area * (a[1] + bv[1] + cv[1]) / 3.0
					areaMoment[2] += area * (a[2] + bv[2] + cv[2]) / 3.0
				}

				// Signed tetrahedron volume contribution relative to ref.
				p0 := [3]float64{a[0] - ref[0], a[1] - ref[1], a[2] - ref[2]}
				p1 := [3]float64{bv[0] - ref[0], bv[1] - ref[1], bv[2] - ref[2]}
				p2 := [3]float64{cv[0] - ref[0], cv[1] - ref[1], cv[2] - ref[2]}
				c12 := [3]float64{
					p1[1]*p2[2] - p1[2]*p2[1],
					p1[2]*p2[0] - p1[0]*p2[2],
					p1[0]*p2[1] - p1[1]*p2[0],
				}
				vol := (p0[0]*c12[0] + p0[1]*c12[1] + p0[2]*c12[2]) / 6.0
				volSum += vol
				volMoment[0] += vol * (p0[0] + p1[0] + p2[0]) / 4.0
				volMoment[1] += vol * (p0[1] + p1[1] + p2[1]) / 4.0
				volMoment[2] += vol * (p0[2] + p1[2] + p2[2]) / 4.0
			}
		}
	}

	if math.Abs(volSum) > 1e-12 {
		vc := [3]float64{
			ref[0] + volMoment[0]/volSum,
			ref[1] + volMoment[1]/volSum,
			ref[2] + volMoment[2]/volSum,
		}
		sz := bounds.Size()
		diag := math.Sqrt(float64(sz.X*sz.X + sz.Y*sz.Y + sz.Z*sz.Z))
		eps := max(diag*1e-3, 1e-4)
		if vc[0] >= float64(bounds.Min.X)-eps && vc[0] <= float64(bounds.Max.X)+eps &&
			vc[1] >= float64(bounds.Min.Y)-eps && vc[1] <= float64(bounds.Max.Y)+eps &&
			vc[2] >= float64(bounds.Min.Z)-eps && vc[2] <= float64(bounds.Max.Z)+eps {
			return math3d.Vec3{X: float32(vc[0]), Y: float32(vc[1]), Z: float32(vc[2])}
		}
	}

	if areaSum > 1e-12 {
		return math3d.Vec3{
			X: float32(areaMoment[0] / areaSum),
			Y: float32(areaMoment[1] / areaSum),
			Z: float32(areaMoment[2] / areaSum),
		}
	}
	return c
}

// snapGridCoord quantizes v to the nearest multiple of step, normalizing -0 to +0.
func snapGridCoord(v float32, step float64) float32 {
	q := math.Round(float64(v)/step) * step
	if q == 0 {
		q = 0
	}
	return float32(q)
}

// recomputePivotNormals recomputes area-weighted vertex normals for indexed meshes (preserving hard edges on split-vertex faces and smooth shading on shared vertices) and flat normals for unindexed meshes.
func recomputePivotNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	prev := m.Normals
	out := make([]math3d.Vec3, n)
	fallback := func(v int) math3d.Vec3 {
		if v < len(prev) && prev[v].LenSq() > 1e-12 {
			return prev[v].Norm()
		}
		return math3d.Vec3{Y: 1}
	}

	if len(m.Indices) >= 3 {
		acc := make([][3]float64, n)
		for t := 0; t+2 < len(m.Indices); t += 3 {
			i0, i1, i2 := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
			if i0 >= n || i1 >= n || i2 >= n {
				continue
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
			e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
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
		for v := range n {
			a := acc[v]
			l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
			if l > 1e-12 {
				out[v] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
			} else {
				out[v] = fallback(v)
			}
		}
		m.Normals = out
		return
	}

	for i := 0; i+2 < n; i += 3 {
		p0, p1, p2 := m.Positions[i], m.Positions[i+1], m.Positions[i+2]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if l > 1e-12 {
			fn := math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
			out[i], out[i+1], out[i+2] = fn, fn, fn
		} else {
			out[i], out[i+1], out[i+2] = fallback(i), fallback(i+1), fallback(i+2)
		}
	}
	for i := (n / 3) * 3; i < n; i++ {
		out[i] = fallback(i)
	}
	m.Normals = out
}
