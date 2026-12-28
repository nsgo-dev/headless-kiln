package sceneperf

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetextureatlas"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rebakeMaterialAtlas is BuildMaterialAtlas in MaterialAtlasRebake mode. It freezes the visible parts with their materials and UVs as the bake source, gives every visible part one placeholder material, joins them, unwraps and packs a fresh UV0 across all of them, and bakes the source onto it with BakeMaps: each texel finds the surface point it covers and reads the source material there through the source UVs and sampler, so a material tiled across a triangle repeats as it did instead of smearing.
func rebakeMaterialAtlas(b *scenemodel.Built, opts scenelod.MaterialAtlasOptions) (scenelod.MaterialAtlasResult, error) {
	var res scenelod.MaterialAtlasResult
	size := opts.Size
	if !scenecore5.IsValidBakeSize(size) {
		return res, fmt.Errorf("atlas: -mode rebake needs a power-of-two size between 64 and %d, got %d", scenecore3.MaxTextureSize, size)
	}
	if opts.Margin > 64 {
		return res, fmt.Errorf("atlas: -mode rebake needs a margin of at most 64, got %d", opts.Margin)
	}
	scenelod.HydrateMaterialNames(b)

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
		visible := d.Node != nil && scenecore4.NodeChainVisible(d.Node)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			drawCalls++
			seenMatIDs[p.MaterialID] = true
			maxMatID = max(maxMatID, p.MaterialID)
			for _, lv := range p.LODs {
				maxMatID = max(maxMatID, lv.MaterialID)
			}
			if !visible {
				continue
			}
			m := &p.Material
			if scenelod.HasTextureImage(m.NormalTexture) {
				hasNormal = true
			}
			if scenelod.HasTextureImage(m.MetallicRoughnessTexture) || scenelod.HasTextureImage(m.RoughnessTexture) || scenelod.HasTextureImage(m.OcclusionTexture) {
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
	hasNormal = hasNormal || opts.Normal

	src := sceneassembly.RebakeSource(scan)

	// Every visible part draws with one placeholder material until the bake binds the atlas onto it; its old UVs and tangents go, as the unwrap replaces them. A part keeps its detail levels through the joins, which leave such a part whole, and its finest mesh with the UVs the source was read through is kept for carrying the new UVs onto its coarser levels.
	placeholder := scenemodel.Material{Name: "atlas_material", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: refRough, Metallic: refMetal}
	matID := maxMatID + 1
	srcFine := map[*scenemodel.PartLOD]scenetextureatlas.RebakeLODPart{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.LODs) > 0 {
				srcFine[&p.LODs[0]] = scenetextureatlas.RebakeLODPart{Src: p.Mesh, MaterialID: p.MaterialID}
			}
			p.Material = placeholder
			p.MaterialID = matID
			p.Mesh.UVs = nil
			p.Mesh.Tangents = nil
		}
	}

	if opts.JoinParts {
		scenelod.JoinPartsByMaterial(b)
		if opts.KeepSkins {
			scenelod.JoinSkinnedParts(b)
		}
	}

	// The unwrap gives a part new geometry without its levels, which come back once the atlas is baked.
	var (
		lodParts  []scenetextureatlas.RebakeLODPart
		morphLODs []string
	)
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.LODs) == 0 {
				continue
			}
			if len(d.MorphTargets(pi)) > 0 {
				// The unwrap carries the part's morph targets onto its new vertices, but its finest level keeps its own copy of them, which this rebake does not rebuild through Drawable.SetLODMorphTargets, so the part keeps its morph targets and drops its coarser levels rather than draw a level whose morph targets no longer fit its mesh.
				morphLODs = append(morphLODs, d.Object)
				p.LODs = nil
				continue
			}
			if lp, ok := srcFine[&p.LODs[0]]; ok {
				lp.D, lp.Pi, lp.Levels = d, pi, p.LODs
				lodParts = append(lodParts, lp)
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

	if _, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{UnwrapUV: true}); err != nil {
		return res, fmt.Errorf("atlas: %w", err)
	}
	if _, err := sceneuvpack.PackBuiltUVs(b, "", sceneuvpack.UVPackOptions{Size: size, Margin: max(opts.Margin, 2)}); err != nil {
		return res, fmt.Errorf("atlas: %w", err)
	}

	// The source and target are the same surface, so a short cage reaches it without crossing a neighbouring part, and AO rays shorter than their own offset leave the material's occlusion alone.
	diagLen := scenelod.RebakeDiagonal(src)
	cage, reach := 1e-3*diagLen, 2e-3*diagLen
	if opts.RebakeSource != nil && opts.RebakeReach > 0 {
		cage, reach = opts.RebakeReach, opts.RebakeReach
	}
	bake, err := sceneassembly.BakeMaps(src, b, sceneassembly.BakeMapsOptions{
		Size:       size,
		Maps:       sceneassembly.BakeMapSet{BaseColor: true, Normal: hasNormal, ORM: hasORM, Emissive: opts.Emissive, Opacity: opts.Opacity},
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
		if err := lp.Restore(lodParts); err != nil {
			return res, fmt.Errorf("atlas: %w", err)
		}
	}

	materialsAfter, drawCallsAfter := scenelod.RenumberAtlasParts(b)
	res = scenelod.MaterialAtlasResult{
		Report: scenelod.MaterialAtlasReport{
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
			Mode:            string(scenelod.MaterialAtlasRebake),
			Tiles:           []scenelod.AtlasTileRect{},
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
