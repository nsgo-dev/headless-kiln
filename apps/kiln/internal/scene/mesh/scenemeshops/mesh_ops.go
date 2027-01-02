package scenemeshops

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyMeshModifiers applies, in this order, repair, subdivision, the organic modifiers (mirror, smooth, taper, twist, bend), QEM decimation, world-space centering/grounding/normalization, and automatic UV unwrapping to every visible drawable in b, assigning fresh unique MeshIDs to mutated parts.
//
// Skinned parts keep their skins: subdivision smooths the joint influences with the Loop stencils of the positions, decimation keeps each surviving vertex's, the organic deformers work on the rest pose in world space and map the result back into the skin's bind space, and centering, grounding and normalization move the joints and inverse bind matrices with the vertices. Tangents are regenerated on every changed part that had them, or whose material has a normal map, when it has UVs. A modifier that would lose a skin or a texture map's UVs is refused with a *MeshModifierError before anything changes.
func ApplyMeshModifiers(b *scenemodel.Built, opts scenemesh.MeshProcessOptions) (scenemesh.MeshProcessReport, error) {
	return ApplyMeshModifiersCtx(context.Background(), b, opts)
}

// ApplyMeshModifiersCtx is ApplyMeshModifiers that stops promptly when ctx is cancelled.
func ApplyMeshModifiersCtx(ctx context.Context, b *scenemodel.Built, opts scenemesh.MeshProcessOptions) (scenemesh.MeshProcessReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return scenemesh.MeshProcessReport{}, err
	}
	if b == nil {
		return scenemesh.MeshProcessReport{}, fmt.Errorf("scene is not built")
	}
	rep := scenemesh.MeshProcessReport{Transform: math3d.Mat4Identity()}
	if err := scenemesh.CheckMeshModifiers(b, opts); err != nil {
		return rep, err
	}
	countGeo := func() (tris, verts int) {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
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
	mm := &scenemesh.MeshMutator{Next: 1}
	type tangentNeed struct {
		meshID uint32
		need   bool
	}
	tangents := map[*scenemodel.Part]tangentNeed{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID >= mm.Next {
				mm.Next = p.MeshID + 1
			}
			tangents[p] = tangentNeed{meshID: p.MeshID, need: len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil}
		}
	}

	// Morph targets ride onto the new vertices of subdivision, decimation and unwrapping, and follow the similarity of normalize-size, center and ground, as joint influences and colours do; see carryMorphs.
	carry := scenemesh.NewMorphCarrier(b)

	// 0. Repair each object's surface before anything works on it.
	if opts.Repair {
		r, err := scenemesh.RepairMeshes(b, mm)
		if err != nil {
			return rep, err
		}
		rep.Repair = &r
	}

	// 0b. Drop generator debris and hidden faces before anything spends work or triangles on them.
	if opts.Cleanup.Active() {
		r, err := scenemesh.CleanupMeshes(ctx, b, mm, opts.Cleanup)
		if err != nil {
			return rep, err
		}
		rep.Cleanup = &r
	}

	// 0c. Standalone vertex welding by distance before subdivision, deformations or decimation.
	if opts.Modifiers.HasWeld() {
		if err := scenemesh.ApplyWeldModifier(ctx, b, opts.Modifiers.WeldDistance, mm); err != nil {
			return rep, err
		}
	}

	// 1. Subdivide each visible part in local space.
	if opts.SubdivideLevels > 0 {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if p.Skin != nil {
					sm, vc, skin, err := scenemesh.SubdivideSkinnedPart(p.Mesh, opts.SubdivideLevels, p.Skin, p.VertexColors)
					if err != nil {
						return rep, fmt.Errorf("%s part %d subdivide: %w", d.Object, pi, err)
					}
					if err := mm.Set(d, pi, sm, vc, skin, "-subdivide"); err != nil {
						return rep, err
					}
					continue
				}
				sm, ex, err := scenemesh.SubdivideWithExtras(p.Mesh, opts.SubdivideLevels, scenemesh.VertexExtras{Colors: p.VertexColors})
				if err != nil {
					return rep, fmt.Errorf("%s part %d subdivide: %w", d.Object, pi, err)
				}
				if err := mm.Set(d, pi, sm, ex.Colors, nil, "-subdivide"); err != nil {
					return rep, err
				}
			}
		}
	}

	// 1b. Apply organic symmetry, Taubin smoothing, and taper/twist/bend deformations before decimating, so -mirror cannot double a -target-tris or -decimate budget and smoothing works on the full-resolution surface (the order the -lods path already uses).
	if opts.Organic.Active() {
		if err := scenemesh.ApplyOrganicModifiersCtx(ctx, b, opts.Organic, mm); err != nil {
			return rep, err
		}
	}

	// 1b2. Apply procedural displacement, shrinkwrap, solidify, and array modifiers before decimation.
	if opts.Modifiers.HasDeformOrTopology() {
		if err := scenepyramid.ApplyDeformAndTopologyModifiers(ctx, b, opts.Modifiers, mm); err != nil {
			return rep, err
		}
	}

	// 1c. QEM-decimate each visible part to the requested budget. detailed holds the parts as they were, for the normals of what is left.
	detailed := map[*scenemodel.Part]scenemodel.Part{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			detailed[&d.Parts[pi]] = d.Parts[pi]
		}
	}
	if opts.PartMeshes != nil {
		dec := &scenemesh.DecimationReport{TargetTriangles: opts.PartMeshTarget}
		dec.SourceTriangles, _ = countGeo()
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				if m, ok := opts.PartMeshes[&d.Parts[pi]]; ok {
					if err := mm.Set(d, pi, m.Mesh, m.VertexColors, m.Skin, "-decimate"); err != nil {
						return rep, err
					}
				}
			}
		}
		dec.Triangles, _ = countGeo()
		if dec.SourceTriangles > 0 {
			dec.RatioReached = scenecore3.Round4Topo(float64(dec.Triangles) / float64(dec.SourceTriangles))
		}
		rep.Decimation = dec
	} else if opts.PartTargets != nil || opts.TargetTriangles > 0 || (opts.DecimateRatio > 0 && opts.DecimateRatio < 1) {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		label := "-decimate"
		if opts.TargetTriangles > 0 {
			label = "-target-tris"
		}
		sopts := render3d.SimplifyOptions{
			Ratio:           opts.DecimateRatio,
			TargetTriangles: opts.TargetTriangles,
			MaxError:        opts.MaxError,
			LockBorder:      opts.LockBorder,
		}
		dec := &scenemesh.DecimationReport{}
		dec.SourceTriangles, _ = countGeo()
		var joinedBudget map[*scenemodel.Drawable]int
		if (opts.JoinParts || opts.WholeModel) && opts.TargetTriangles > 0 {
			joinedBudget = scenemesh.JoinedTargets(b, opts.TargetTriangles)
			dec.TargetTriangles = min(opts.TargetTriangles, dec.SourceTriangles)
		}
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			sopts := sopts
			if joinedBudget != nil {
				tris := 0
				for pi := range d.Parts {
					tris += len(d.Parts[pi].Mesh.Indices) / 3
				}
				target := joinedBudget[d]
				if tris == 0 || target >= tris {
					continue
				}
				sopts.TargetTriangles = max(target, 1)
				if opts.JoinParts && !scenemesh.Joinable(d) || !opts.JoinParts && len(d.Parts) > 1 {
					// Parts decimated one by one share the drawable's budget as one ratio.
					sopts.TargetTriangles, sopts.Ratio = 0, float32(max(target, 1))/float32(tris)
				}
			}
			if opts.JoinParts && scenemesh.Joinable(d) {
				if err := ctx.Err(); err != nil {
					return rep, err
				}
				if joinedBudget == nil {
					for pi := range d.Parts {
						dec.TargetTriangles += decimationTarget(d.Parts[pi].Mesh, sopts)
					}
				}
				if err := scenemesh.DecimateJoined(d, sopts, mm, label); err != nil {
					return rep, fmt.Errorf("%s decimate: %w", d.Object, err)
				}
				continue
			}
			joined, err := decimateMeeting(ctx, d, opts, sopts, mm, label)
			if err != nil {
				return rep, err
			}
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return rep, err
				}
				p := &d.Parts[pi]
				if target, ok := joined[pi]; ok {
					if joinedBudget == nil {
						dec.TargetTriangles += target
					}
					continue
				}
				sopts := sopts
				if opts.PartTargets != nil {
					n := partTriangles(p)
					target, ok := opts.PartTargets[p]
					if !ok || target >= n {
						dec.TargetTriangles += n
						continue
					}
					sopts.TargetTriangles = max(target, 1)
				}
				if joinedBudget == nil {
					dec.TargetTriangles += decimationTarget(p.Mesh, sopts)
				}
				sm, vc, skin, err := decimatePart(d, pi, opts, sopts)
				if err != nil {
					return rep, fmt.Errorf("%s part %d decimate: %w", d.Object, pi, err)
				}
				if err := mm.Set(d, pi, sm, vc, skin, label); err != nil {
					return rep, err
				}
			}
		}
		dec.Triangles, _ = countGeo()
		if dec.SourceTriangles > 0 {
			dec.RatioReached = scenecore3.Round4Topo(float64(dec.Triangles) / float64(dec.SourceTriangles))
		}
		rep.Decimation = dec
	}
	if rep.Decimation != nil {
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				if p := &d.Parts[pi]; p.MeshID != detailed[p].MeshID {
					p.Mesh = scenemesh.ReshadeDecimated(detailed[p].Mesh, p.Mesh)
				}
			}
		}
	}

	if err := carry.Transfer(); err != nil {
		return rep, err
	}

	// 2. Apply world-space normalize-size / center / ground by baking into vertices on identity nodes when requested.
	if opts.NormalizeSize > 0 || opts.NormalizeHeight > 0 || opts.Center || opts.Ground {
		label := "-center"
		switch {
		case opts.NormalizeSize > 0:
			label = "-normalize-size"
		case opts.NormalizeHeight > 0:
			label = "-normalize-height"
		case !opts.Center:
			label = "-ground"
		}
		if bounds, ok := scenemesh.RestWorldBounds(b); ok {
			scale := float32(1)
			if opts.NormalizeSize > 0 {
				sz := bounds.Size()
				maxDim := max(sz.X, max(sz.Y, sz.Z))
				if maxDim > 1e-6 {
					scale = opts.NormalizeSize / maxDim
				}
				rep.ScaleApplied = scenecore3.Round4Topo(float64(scale))
			} else if opts.NormalizeHeight > 0 {
				if sy := bounds.Size().Y; sy > 1e-6 {
					scale = opts.NormalizeHeight / sy
				}
				rep.ScaleApplied = scenecore3.Round4Topo(float64(scale))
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
				v := scenecore2.Vec{scenecore3.Round4Topo(float64(offset.X)), scenecore3.Round4Topo(float64(offset.Y)), scenecore3.Round4Topo(float64(offset.Z))}
				rep.OffsetApplied = &v
			}
			frames := carry.RestFrames()
			if err := scenemesh.ApplySimilarity(b, mm, scale, offset, label); err != nil {
				return rep, err
			}
			for _, d := range b.Drawables {
				if scale == 1 || d == nil {
					continue
				}
				for pi := range d.Parts {
					if p := &d.Parts[pi]; glassvolume.Filled(&p.Material) {
						glassvolume.Scale(&p.Material, scale)
					}
				}
			}
			if err := carry.Similarity(frames, scale); err != nil {
				return rep, err
			}
			rep.Transform = math3d.Translate(offset).Mul(math3d.Scale(math3d.Vec3{X: scale, Y: scale, Z: scale}))
		}
	}

	// 3. Auto-UV unwrap in world scale if requested.
	if opts.UnwrapUV {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		jms := map[*scenemodel.Skin][]math3d.Mat4{}
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			wm := d.Node.WorldMatrix()
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return rep, err
				}
				p := &d.Parts[pi]
				src, srcWM := p.Mesh, wm
				if scenecore2.PartSkinned(d, p) {
					// Chart a skinned part at its rest world positions, which glTF reaches through the joints rather than the node.
					srcWM = math3d.Mat4Identity()
					if !d.Skin.WorldSpace {
						jm, ok := jms[d.Skin]
						if !ok {
							jm = scenecore2.SkinRestJointMatrices(d.Skin)
							jms[d.Skin] = jm
						}
						src = scenecore2.CloneMesh(p.Mesh)
						for v, pos := range src.Positions {
							src.Positions[v] = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
						}
					}
				}
				var res lightbake.UnwrapResult
				var err error
				tiled := opts.UVProject != nil || opts.UVTrim != nil || opts.UVTile[0] > 0 && opts.UVTile[1] > 0
				if opts.UVProject != nil {
					var ok bool
					if res, ok = opts.UVProject(p, src, srcWM); !ok {
						continue
					}
				} else if opts.UVTrim != nil {
					res = scenelod.TrimProjectUV(src, srcWM, *opts.UVTrim)
				} else if tiled {
					res = scenelod.TileProjectUV(src, srcWM, opts.UVTile)
				} else if opts.UnwrapAtlasSize > 0 {
					var size int
					// The density is asked of the mesh before the similarity of step 2, whose uniform scale is the transform's first entry.
					var fine []bool
					if opts.UnwrapFine != nil {
						fine = opts.UnwrapFine(&src, rep.Transform)
					}
					res, size, err = scenemesh.UnwrapForAtlasFine(src, srcWM, opts.UnwrapAtlasSize, max(opts.UnwrapAtlasMax, opts.UnwrapAtlasSize), opts.UnwrapAtlasGap, opts.UnwrapMinTexelsPerUnit/float64(rep.Transform[0]), opts.UnwrapFineTexelsPerUnit/float64(rep.Transform[0]), opts.UnwrapUnfold, fine)
					for grown := 2 * max(opts.UnwrapAtlasMax, opts.UnwrapAtlasSize); grown <= opts.UnwrapAtlasSpill; grown *= 2 {
						if _, small := errors.AsType[*scenemesh.AtlasTooSmallError](err); !small {
							break
						}
						res, size, err = scenemesh.UnwrapForAtlasFine(src, srcWM, grown, grown, opts.UnwrapAtlasGap, opts.UnwrapMinTexelsPerUnit/float64(rep.Transform[0]), opts.UnwrapFineTexelsPerUnit/float64(rep.Transform[0]), opts.UnwrapUnfold, fine)
					}
					if err != nil {
						if ae, ok := errors.AsType[*scenemesh.AtlasTooSmallError](err); ok {
							if opts.UnwrapOptional {
								continue
							}
							ae.Object, ae.Part = d.Object, pi
						}
						return rep, err
					}
					rep.UVAtlasSize = max(rep.UVAtlasSize, size)
				} else {
					res, err = scenemesh.UnwrapMesh(src, srcWM, 16, 2, 1024)
					if err == nil && opts.UnwrapUnfold {
						var ures lightbake.UnwrapResult
						if ures, err = scenemesh.NewUnfoldUnwrapper(src, srcWM).Unwrap(16, 2, 1024); err == nil {
							res = scenemesh.BetterUnwrap(src, srcWM, res, ures, 1024)
						}
					}
				}
				if err != nil {
					return rep, fmt.Errorf("%s part %d unwrap-uv: %w", d.Object, pi, err)
				}
				m, srcIdx, err := scenemesh.ApplyUnwrappedUV(p.Mesh, res, opts.UnwrapAtlasSize > 0 || tiled)
				if err != nil {
					return rep, fmt.Errorf("%s part %d unwrap-uv: %w", d.Object, pi, err)
				}
				if tiled {
					// Repeating UVs leave the unit square, so they are no lightmap channel.
					m.UV2s = nil
				}
				if glassvolume.Measured(&p.Material) && len(p.Mesh.UV2s) == len(p.Mesh.Positions) {
					m.UV2s = p.Mesh.UV2s
					if srcIdx != nil {
						m.UV2s = make([]math3d.Vec2, len(srcIdx))
						for i, s := range srcIdx {
							m.UV2s[i] = p.Mesh.UV2s[s]
						}
					}
				}
				vc, skin := p.VertexColors, p.Skin
				if srcIdx != nil {
					vc = scenemesh.ExpandVec4(vc, srcIdx, len(p.Mesh.Positions))
					if skin != nil {
						skin = scenemesh.ExpandSkin(skin, srcIdx)
					}
				}
				if err := mm.Set(d, pi, m, vc, skin, "-unwrap-uv"); err != nil {
					return rep, err
				}
				if tiled {
					continue
				}
				cov := UvCoverage(m)
				if rep.UVCharts == 0 || cov < rep.UVCoverage {
					rep.UVCoverage = cov
				}
				rep.UVCharts += len(res.Charts)
			}
		}
	}

	if err := carry.Transfer(); err != nil {
		return rep, err
	}

	// 3b. Finalize shading normals (edge split and weighted normals) after decimation, transforms and UV unwrapping, before tangent regeneration.
	if opts.Modifiers.HasShading() {
		if err := scenemesh.ApplyShadingModifiers(ctx, b, opts.Modifiers, mm); err != nil {
			return rep, err
		}
	}

	// 4. Regenerate tangents, which follow positions, normals and UVs, on every changed part that had them or whose normal map needs them.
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
			if err := scenemesh.GltfTangents(&m); err != nil {
				return rep, fmt.Errorf("%s part %d tangents: %w", d.Object, pi, err)
			}
			if !hadNormals {
				m.Normals = nil
			}
			p.Mesh = m
		}
	}

	rep.AfterTriangles, rep.AfterVertices = countGeo()
	return rep, nil
}

// decimatePart returns part pi of d decimated by sopts, with its vertex colours and joint influences, the way opts has it: with opts.Simplify when the part is unskinned, and across its UV seams with opts.FreeSeams.
func decimatePart(d *scenemodel.Drawable, pi int, opts scenemesh.MeshProcessOptions, sopts render3d.SimplifyOptions) (sm render3d.Mesh, vc []math3d.Vec4, skin *scenemodel.PartSkin, err error) {
	p := &d.Parts[pi]
	in := p.Mesh
	n := len(in.Positions)
	free := opts.FreeSeams && n > 0 && len(in.UVs) == n && len(in.UV2s) == 0
	if free {
		in = scenecore2.CloneMesh(in)
		in.UVs, in.Tangents = nil, nil
	}
	skin = p.Skin
	if scenecore2.PartSkinned(d, p) {
		sm, vc, skin, err = scenemesh.SimplifySkinnedPart(in, p.Skin, len(d.Skin.Joints), sopts, p.VertexColors)
	} else {
		var ex scenemesh.VertexExtras
		if opts.Simplify != nil {
			sm, ex, err = scenemesh.SimplifyWithExtrasFunc(opts.Simplify, in, sopts, scenemesh.VertexExtras{Colors: p.VertexColors})
		} else {
			sm, ex, err = scenemesh.SimplifyWithExtras(in, sopts, scenemesh.VertexExtras{Colors: p.VertexColors})
		}
		vc = ex.Colors
	}
	if err != nil {
		return render3d.Mesh{}, nil, nil, err
	}
	if free {
		var srcIdx []int
		k := len(sm.Positions)
		sm, srcIdx = scenemesh.ReprojectUVs(p.Mesh, sm)
		vc = scenemesh.ExpandVec4(vc, srcIdx, k)
		if skin != nil && len(skin.Joints) == k {
			skin = scenemesh.ExpandSkin(skin, srcIdx)
		}
	}
	return sm, vc, skin, nil
}

// decimateMeeting decimates, with opts.JoinMeeting, each group of d's parts that are pieces of one surface to the triangles its parts would keep under opts and sopts one by one, and returns those triangles of each part it took.
func decimateMeeting(ctx context.Context, d *scenemodel.Drawable, opts scenemesh.MeshProcessOptions, sopts render3d.SimplifyOptions, mm *scenemesh.MeshMutator, label string) (map[int]int, error) {
	if !opts.JoinMeeting || opts.JoinParts || opts.Simplify != nil {
		return nil, nil
	}
	taken := map[int]int{}
	for _, group := range scenemesh.MeetingGroups(d) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		have, keep := 0, 0
		for _, pi := range group {
			p := &d.Parts[pi]
			n := partTriangles(p)
			t := n
			if opts.PartTargets == nil {
				t = decimationTarget(p.Mesh, sopts)
			} else if share, ok := opts.PartTargets[p]; ok {
				t = min(max(share, 1), n)
			}
			taken[pi] = t
			have += n
			keep += t
		}
		if keep >= have {
			continue
		}
		one := sopts
		one.Ratio, one.TargetTriangles = 0, keep
		if err := scenemesh.DecimateMeeting(d, group, one, opts.FreeSeams, mm, label); err != nil {
			return nil, fmt.Errorf("%s decimate: %w", d.Object, err)
		}
	}
	return taken, nil
}

// partTriangles counts the triangles of p.
func partTriangles(p *scenemodel.Part) int {
	if len(p.Mesh.Indices) > 0 {
		return len(p.Mesh.Indices) / 3
	}
	return len(p.Mesh.Positions) / 3
}

// decimationTarget is how many of m's triangles the simplifier aims to keep under o.
func decimationTarget(m render3d.Mesh, o render3d.SimplifyOptions) int {
	n := len(m.Indices) / 3
	if len(m.Indices) == 0 {
		n = len(m.Positions) / 3
	}
	if o.TargetTriangles > 0 {
		return min(o.TargetTriangles, n)
	}
	return min(max(1, int(math.Round(float64(n)*float64(o.Ratio)))), n)
}

// uvCoverage is the fraction of the [0,1] UV square m's UV triangles cover, rounded to 4 decimals; the charts of an unwrap never overlap, so their areas add up.
func UvCoverage(m render3d.Mesh) float64 {
	if len(m.UVs) != len(m.Positions) {
		return 0
	}
	n := len(m.Positions) / 3 * 3
	if len(m.Indices) > 0 {
		n = len(m.Indices) / 3 * 3
	}
	at := func(i int) math3d.Vec2 {
		if len(m.Indices) > 0 {
			return m.UVs[m.Indices[i]]
		}
		return m.UVs[i]
	}
	area := 0.0
	for i := 0; i < n; i += 3 {
		a, b, c := at(i), at(i+1), at(i+2)
		area += 0.5 * math.Abs(float64((b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X)))
	}
	return scenecore3.Round4Topo(area)
}
