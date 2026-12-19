package scenemesh

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyPivot applies Blender-style Set Origin, Apply All Transforms, and modular grid snapping to every visible drawable in b.
//
// Rigid node transforms are baked into vertices with inverse-transpose normals and winding reversal when the 3x3 determinant is negative, and their node chains are reset to identity. Skinned parts move their bind-space vertices, skeleton joints, and inverse bind matrices together using the same similarity convention as ApplyMeshModifiers, and morph targets follow the transform cleanly.
func ApplyPivot(b *scenemodel.Built, opts scenescatter.PivotOptions) (scenescatter.PivotReport, error) {
	if b == nil {
		return scenescatter.PivotReport{}, fmt.Errorf("scene is not built")
	}
	if _, err := scenescatter.ParsePivotOrigin(string(opts.Origin)); err != nil {
		return scenescatter.PivotReport{}, fmt.Errorf("invalid origin: %w", err)
	}
	if math.IsNaN(opts.SnapGrid) || math.IsInf(opts.SnapGrid, 0) || opts.SnapGrid < 0 {
		return scenescatter.PivotReport{}, fmt.Errorf("snap-grid must be finite and non-negative, got %v", opts.SnapGrid)
	}

	label := "-apply-transforms"
	if opts.Origin != scenescatter.PivotOriginNone {
		label = "-origin"
	} else if !opts.ApplyTransforms && opts.SnapGrid > 0 {
		label = "-snap-grid"
	}

	// Validate skin integrity before mutating anything.
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin != nil && !scenecore2.SkinLengthsMatch(p) {
				return scenescatter.PivotReport{}, &MeshModifierError{
					Object:   d.Object,
					Part:     pi,
					Modifier: label,
					Msg:      fmt.Sprintf("its skin has %d joint and %d weight entries for %d vertices", len(p.Skin.Joints), len(p.Skin.Weights), len(p.Mesh.Positions)),
				}
			}
		}
	}

	rep := scenescatter.PivotReport{
		Origin: string(opts.Origin),
	}
	oldBounds, hasBounds := RestWorldBounds(b)
	if hasBounds {
		rep.OldBounds = scenescatter.InternalBox(oldBounds)
	}

	// Track MeshIDs, tangent requirements, vertex count, and negative-determinant rigid parts.
	mm := &MeshMutator{Next: 1}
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
		vis := d.Node != nil && scenecore4.NodeChainVisible(d.Node)
		var wm math3d.Mat4
		if vis {
			wm = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID >= mm.Next {
				mm.Next = p.MeshID + 1
			}
			tangents[p] = tangentNeed{
				meshID: p.MeshID,
				need:   len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil,
			}
			if !vis {
				continue
			}
			rep.TotalVertices += len(p.Mesh.Positions)
			if !scenecore2.PartSkinned(d, p) && wm != ident {
				hasNonIdentity = true
				if scenecore1.Mat3Det(wm) < 0 {
					flippedParts++
				}
			}
		}
	}

	carry := NewMorphCarrier(b)

	// 1. Apply All Transforms and/or Set Origin.
	if opts.ApplyTransforms || opts.Origin != scenescatter.PivotOriginNone {
		var shift math3d.Vec3
		switch opts.Origin {
		case scenescatter.PivotOriginBoundsCenter:
			if hasBounds {
				shift = oldBounds.Center().Scale(-1)
			}
		case scenescatter.PivotOriginBottomCenter:
			if hasBounds {
				c := oldBounds.Center()
				shift = math3d.Vec3{X: -c.X, Y: -oldBounds.Min.Y, Z: -c.Z}
			}
		case scenescatter.PivotOriginTopCenter:
			if hasBounds {
				c := oldBounds.Center()
				shift = math3d.Vec3{X: -c.X, Y: -oldBounds.Max.Y, Z: -c.Z}
			}
		case scenescatter.PivotOriginMassCenter:
			if hasBounds {
				mc := scenescatter.RestWorldMassCenter(b, oldBounds)
				shift = mc.Scale(-1)
			}
		case scenescatter.PivotOriginCursor:
			shift = opts.Cursor.Scale(-1)
		}

		frames := carry.RestFrames()
		if err := ApplySimilarity(b, mm, 1, shift, label); err != nil {
			return rep, err
		}
		if err := carry.Similarity(frames, 1); err != nil {
			return rep, err
		}
		rep.TransformsBaked = true
		rep.FlippedParts = flippedParts
		rep.PivotShift = scenescatter.InternalVec(shift)
	}

	// 2. Modular grid snapping in world space with clean normal recomputation.
	if opts.SnapGrid > 0 {
		ws, err := EnterWorldSpace(b, mm, "-snap-grid")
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
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if len(p.Mesh.Positions) == 0 {
					continue
				}
				m := scenecore2.CloneMesh(p.Mesh)
				for vi, pos := range m.Positions {
					np := math3d.Vec3{
						X: scenescatter.SnapGridCoord(pos.X, step),
						Y: scenescatter.SnapGridCoord(pos.Y, step),
						Z: scenescatter.SnapGridCoord(pos.Z, step),
					}
					if np != pos {
						snappedVerts++
						if dLen := float64(np.Sub(pos).Len()); dLen > maxDelta {
							maxDelta = dLen
						}
						m.Positions[vi] = np
					}
				}
				scenescatter.RecomputePivotNormals(&m)
				if err := mm.Set(d, pi, m, p.VertexColors, p.Skin, "-snap-grid"); err != nil {
					return rep, err
				}
			}
		}
		if err := ws.Leave(b, mm, "-snap-grid"); err != nil {
			return rep, err
		}
		rep.SnapGrid = opts.SnapGrid
		rep.SnappedVertices = snappedVerts
		rep.MaxSnapDelta = scenecore3.Round4Topo(maxDelta)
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
			if err := GltfTangents(&m); err != nil {
				return rep, fmt.Errorf("%s part %d tangents: %w", d.Object, pi, err)
			}
			if !hadNormals {
				m.Normals = nil
			}
			p.Mesh = m
		}
	}

	if newBounds, ok := RestWorldBounds(b); ok {
		rep.NewBounds = scenescatter.InternalBox(newBounds)
	}
	return rep, nil
}
