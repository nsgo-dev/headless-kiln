package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// rebakeMaterialAtlas is BuildMaterialAtlas in MaterialAtlasRebake mode. It freezes the visible parts with their materials and UVs as the bake source, gives every visible part one placeholder material, joins them, unwraps and packs a fresh UV0 across all of them, and bakes the source onto it with BakeMaps: each texel finds the surface point it covers and reads the source material there through the source UVs and sampler, so a material tiled across a triangle repeats as it did instead of smearing.
func rebakeMaterialAtlas(b *scenemodel.Built, opts MaterialAtlasOptions) (MaterialAtlasResult, error) {
	var res MaterialAtlasResult
	size := opts.Size
	if !IsValidBakeSize(size) {
		return res, fmt.Errorf("atlas: -mode rebake needs a power-of-two size between 64 and %d, got %d", MaxTextureSize, size)
	}
	if opts.Margin > 64 {
		return res, fmt.Errorf("atlas: -mode rebake needs a margin of at most 64, got %d", opts.Margin)
	}
	hydrateMaterialNames(b)

	var (
		seenMatIDs = map[uint32]bool{}
		drawCalls  int
		maxMatID   uint32
		hasNormal  bool
		hasORM     bool
		refSet     bool
		refRough   float32
		refMetal   float32
		ds         []diag.Diagnostic
	)
	scan := b
	if opts.RebakeSource != nil {
		scan = opts.RebakeSource
	}
	for _, d := range scan.Drawables {
		if d == nil {
			continue
		}
		visible := d.Node != nil && nodeChainVisible(d.Node)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			drawCalls++
			seenMatIDs[p.MaterialID] = true
			maxMatID = max(maxMatID, p.MaterialID)
			if !visible {
				continue
			}
			m := &p.Material
			if hasTextureImage(m.NormalTexture) {
				hasNormal = true
			}
			if hasTextureImage(m.MetallicRoughnessTexture) || hasTextureImage(m.RoughnessTexture) || hasTextureImage(m.OcclusionTexture) {
				hasORM = true
			}
			if !refSet {
				refSet, refRough, refMetal = true, m.Roughness, m.Metallic
			} else if math.Abs(float64(m.Roughness-refRough)) > 1e-4 || math.Abs(float64(m.Metallic-refMetal)) > 1e-4 {
				hasORM = true
			}
		}
	}
	if !refSet {
		return res, errors.New("atlas: model has no visible mesh parts to combine")
	}

	src := rebakeSource(scan)

	// Every visible part draws with one placeholder material until the bake binds the atlas onto it; its old UVs and tangents go, as the unwrap replaces them. A part keeps its detail levels through the joins, which leave such a part whole, and its finest mesh with the UVs the source was read through is kept for carrying the new UVs onto its coarser levels.
	placeholder := scenemodel.Material{Name: "atlas_material", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: refRough, Metallic: refMetal}
	matID := maxMatID + 1
	srcFine := map[*scenemodel.PartLOD]render3d.Mesh{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.LODs) > 0 {
				srcFine[&p.LODs[0]] = p.Mesh
			}
			p.Material = placeholder
			p.MaterialID = matID
			p.Mesh.UVs = nil
			p.Mesh.Tangents = nil
		}
	}

	if opts.JoinParts {
		joinPartsByMaterial(b)
		if opts.KeepSkins {
			joinSkinnedParts(b)
		}
	}

	// The unwrap gives a part new geometry without its levels, which come back once the atlas is baked.
	var (
		lodParts  []rebakeLODPart
		morphLODs []string
	)
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.LODs) == 0 {
				continue
			}
			if len(d.MorphTargets(pi)) > 0 {
				// The unwrap carries the part's morph targets onto its new vertices, but its finest level keeps its own copy of them, which kiln cannot reach (https://github.com/nsgo-dev/nsgo-game/issues/4080), so the part keeps its morph targets and drops its coarser levels rather than draw a level whose morph targets no longer fit its mesh.
				morphLODs = append(morphLODs, d.Object)
				p.LODs = nil
				continue
			}
			if src, ok := srcFine[&p.LODs[0]]; ok {
				lodParts = append(lodParts, rebakeLODPart{d: d, pi: pi, src: src, levels: p.LODs})
			}
		}
	}
	if len(morphLODs) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeBakeInputIgnored,
			Stage:    diag.StageBake,
			Message:  fmt.Sprintf("%s keep only their finest detail level, as their morph targets cannot follow the rebaked mesh onto the levels", strings.Join(morphLODs, ", ")),
			Fix:      "generate LODs from the atlased model with kiln lod",
		})
	}

	if _, err := ApplyMeshModifiers(b, MeshProcessOptions{UnwrapUV: true}); err != nil {
		return res, fmt.Errorf("atlas: %w", err)
	}
	if _, err := PackBuiltUVs(b, "", UVPackOptions{Size: size, Margin: max(opts.Margin, 2)}); err != nil {
		return res, fmt.Errorf("atlas: %w", err)
	}

	// The source and target are the same surface, so a short cage reaches it without crossing a neighbouring part, and AO rays shorter than their own offset leave the material's occlusion alone.
	diagLen := rebakeDiagonal(src)
	cage, reach := 1e-3*diagLen, 2e-3*diagLen
	if opts.RebakeSource != nil && opts.RebakeReach > 0 {
		cage, reach = opts.RebakeReach, opts.RebakeReach
	}
	bake, err := BakeMaps(src, b, BakeMapsOptions{
		Size:       size,
		Maps:       BakeMapSet{BaseColor: true, Normal: hasNormal, ORM: hasORM, Emissive: opts.Emissive, Opacity: opts.Opacity},
		Margin:     opts.Margin,
		MarginSet:  true,
		CageOffset: cage,
		MaxRayDist: reach,
		AOSamples:  1,
		AODistance: 1e-12,
		Name:       "atlas",
	})
	if err != nil {
		return res, fmt.Errorf("atlas: %w", err)
	}
	ds = append(ds, bake.Diagnostics...)
	for _, lp := range lodParts {
		if err := lp.restore(); err != nil {
			return res, fmt.Errorf("atlas: %w", err)
		}
	}

	materialsAfter, drawCallsAfter := renumberAtlasParts(b)
	res = MaterialAtlasResult{
		Report: MaterialAtlasReport{
			MaterialsBefore: len(seenMatIDs),
			MaterialsAfter:  materialsAfter,
			DrawCallsBefore: drawCalls,
			DrawCallsAfter:  drawCallsAfter,
			AtlasSize:       size,
			Margin:          opts.Margin,
			HasNormalAtlas:  hasNormal,
			HasORMAtlas:     hasORM,
			HasEmissive:     opts.Emissive,
			HasOpacity:      opts.Opacity,
			Mode:            string(MaterialAtlasRebake),
			Tiles:           []AtlasTileRect{},
		},
		BaseColor:   bake.Images["basecolor"],
		Normal:      bake.Images["normal"],
		ORM:         bake.Images["orm"],
		Emissive:    bake.Images["emissive"],
		Opacity:     bake.Images["opacity"],
		Diagnostics: ds,
	}
	return res, nil
}

// rebakeSource copies b's visible parts, with their materials and UVs, into a rigid scene at their rest world positions, which the later joins, unwraps and node detaches do not touch.
func rebakeSource(b *scenemodel.Built) *scenemodel.Built {
	root := scene3d.NewNode("atlas_source")
	out := &scenemodel.Built{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		nd := &scenemodel.Drawable{Node: root, Object: d.Object}
		for pi := range d.Parts {
			p := d.Parts[pi]
			p.Mesh = cloneMesh(p.Mesh)
			pl := newBakePlacement(d, &p, jms)
			if pl.perVtx != nil {
				p.Mesh = restPoseMesh(p.Mesh, pl.perVtx)
			} else {
				p = transformPart(p, pl.world)
			}
			p.Skin, p.LODs, p.Lightmap = nil, nil, nil
			nd.Parts = append(nd.Parts, p)
		}
		out.Drawables = append(out.Drawables, nd)
	}
	return out
}

// rebakeDiagonal returns the diagonal of the bounds of src's vertices, at least 1e-3.
func rebakeDiagonal(src *scenemodel.Built) float64 {
	box := math3d.AABBEmpty()
	for _, d := range src.Drawables {
		for pi := range d.Parts {
			for _, v := range d.Parts[pi].Mesh.Positions {
				box = box.ExpandPoint(v)
			}
		}
	}
	return max(float64(box.Max.Sub(box.Min).Len()), 1e-3)
}

// sameSkeleton reports whether skins a and b move the same joint nodes with the same inverse bind matrices, so a vertex's joint indices mean the same under either.
func sameSkeleton(a, b *scenemodel.Skin) bool {
	if a == b {
		return true
	}
	if len(a.Joints) != len(b.Joints) || len(a.InverseBind) != len(b.InverseBind) {
		return false
	}
	for i := range a.Joints {
		if a.Joints[i] != b.Joints[i] {
			return false
		}
	}
	for i := range a.InverseBind {
		if !a.InverseBind[i].ApproxEqual(b.InverseBind[i], 1e-6) {
			return false
		}
	}
	return true
}

// joinSkinnedParts merges the skinned parts of visible, enabled glTF-skinned drawables that deform with the same skeleton and share a material, attributes and draw settings into one part on the first such drawable. A glTF skinned vertex lands where its joints put it whatever node draws it, so the parts concatenate in bind space untransformed, and the merged part keeps every vertex's joints and weights. Drawables left without parts leave the scene unless their node has children or is a joint.
func joinSkinnedParts(b *scenemodel.Built) {
	if b == nil {
		return
	}
	type key struct {
		skin     *scenemodel.Skin
		matID    uint32
		attrs    meshAttrs
		shadow   render3d.ShadowMode
		visRange render3d.VisibilityRange
		margin   float32
		skipOcc  bool
	}
	type partRef struct{ di, pi int }
	var reps []*scenemodel.Skin
	joints := map[*scene3d.Node]bool{}
	groups := map[key][]partRef{}
	var order []key
	for di, d := range b.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		for _, j := range d.Skin.Joints {
			joints[j] = true
		}
		if d.Node == nil || d.Skin.WorldSpace || d.Skin.Drawable != nil || d.MorphTargetNames() != nil || !d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled() {
			continue
		}
		rep := d.Skin
		for _, r := range reps {
			if sameSkeleton(r, d.Skin) {
				rep = r
				break
			}
		}
		if rep == d.Skin {
			reps = append(reps, rep)
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin == nil || len(p.LODs) > 0 || p.Lightmap != nil || !skinLengthsMatch(p) {
				continue
			}
			k := key{rep, p.MaterialID, partAttrs(p), d.Shadow, d.VisibilityRange, d.ExtraCullMargin, d.SkipOcclusion}
			if _, ok := groups[k]; !ok {
				order = append(order, k)
			}
			groups[k] = append(groups[k], partRef{di, pi})
		}
	}

	removed := map[partRef]bool{}
	dirty := map[int]bool{}
	for _, k := range order {
		refs := groups[k]
		if len(refs) < 2 {
			continue
		}
		parts := make([]scenemodel.Part, len(refs))
		skin := &scenemodel.PartSkin{}
		for i, r := range refs {
			p := b.Drawables[r.di].Parts[r.pi]
			parts[i] = p
			skin.Joints = append(skin.Joints, p.Skin.Joints...)
			skin.Weights = append(skin.Weights, p.Skin.Weights...)
			if i > 0 {
				removed[r] = true
			}
		}
		merged := concatParts(parts)
		merged.Skin = skin
		dst := refs[0]
		b.Drawables[dst.di].Parts[dst.pi] = merged
		dirty[dst.di] = true
	}
	if len(dirty) == 0 {
		return
	}

	out := b.Drawables[:0]
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		kept := d.Parts[:0]
		for pi := range d.Parts {
			if !removed[partRef{di, pi}] {
				kept = append(kept, d.Parts[pi])
			}
		}
		if len(kept) == 0 {
			if d.Node != nil && len(d.Node.Children()) == 0 && !joints[d.Node] {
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
		if dirty[di] && d.Node != nil {
			bounds := math3d.AABBEmpty()
			for pi := range d.Parts {
				for _, pos := range d.Parts[pi].Mesh.Positions {
					bounds = bounds.ExpandPoint(pos)
				}
			}
			d.Node.SetLocalBounds(bounds)
		}
		out = append(out, d)
	}
	b.Drawables = out
}
