package sceneperf

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildMaterialAtlas packs all unique materials across b's drawables (both textured PBR
// materials and solid-color materials) into a single texture atlas, composites combined
// BaseColor, optional Normal, and optional ORM maps with edge-padding dilation, remaps
// every part's UV0 into its packed tile, regenerates glTF tangents, assigns the single
// combined PBR material to all parts, and optionally merges static un-animated parts into
// a single draw call.
func BuildMaterialAtlas(b *scenemodel.Built, opts scenelod.MaterialAtlasOptions) (scenelod.MaterialAtlasResult, error) {
	var res scenelod.MaterialAtlasResult
	if b == nil {
		return res, errors.New("atlas: nil built scene")
	}

	size := opts.Size
	if size <= 0 {
		size = scenelod.DefaultMaterialAtlasSize
	}
	if size < 16 || size > scenelod.MaxMaterialAtlasSize {
		return res, fmt.Errorf("atlas: size must be between 16 and %d, got %d", scenelod.MaxMaterialAtlasSize, size)
	}
	if opts.Margin < 0 {
		return res, fmt.Errorf("atlas: margin must be >= 0, got %d", opts.Margin)
	}
	if opts.Margin*2 >= size {
		return res, fmt.Errorf("atlas: margin %d is too large for %dpx atlas", opts.Margin, size)
	}
	mode, err := scenelod.ParseMaterialAtlasMode(string(opts.Mode))
	if err != nil {
		return res, fmt.Errorf("atlas: %w", err)
	}
	if mode == scenelod.MaterialAtlasRebake {
		opts.Size = size
		return rebakeMaterialAtlas(b, opts)
	}

	scenelod.HydrateMaterialNames(b)
	// Each tile holds a unit square of the UV set its material reads, so every map is sampled there through its own transform.
	left := sceneuvsets.SwapToFirst(b)

	type partEntry struct {
		d    *scenemodel.Drawable
		pi   int
		slot int
	}

	var (
		slots          []scenelod.AtlasMaterialSlot
		entries        []partEntry
		seenMatIDs     = map[uint32]bool{}
		matIDToSlot    = map[uint32]int{}
		texHashCache   = map[*scenemodel.Texture][32]byte{}
		drawCallsStart int
	)

	// slotOf returns the slot of material mat, numbered id, adding one the first time.
	slotOf := func(mat *scenemodel.Material, id uint32) int {
		seenMatIDs[id] = true
		if slotIdx, ok := matIDToSlot[id]; ok {
			return slotIdx
		}
		// Deduplicate identical materials with different MaterialIDs so they share one tile.
		for i := range slots {
			if scenelod.MaterialsApproxEqual(slots[i].Mat, *mat, 1e-6, texHashCache) {
				matIDToSlot[id] = i
				return i
			}
		}
		slotIdx := len(slots)
		textured, natW, natH := scenelod.MaterialNaturalTileSize(*mat)
		name := mat.Name
		if name == "" {
			name = fmt.Sprintf("material_%d", id)
		}
		slots = append(slots, scenelod.AtlasMaterialSlot{
			Index:    slotIdx,
			Name:     name,
			Mat:      *mat,
			Textured: textured,
			NatW:     natW,
			NatH:     natH,
		})
		matIDToSlot[id] = slotIdx
		return slotIdx
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			drawCallsStart++
			entries = append(entries, partEntry{d: d, pi: pi, slot: slotOf(&p.Material, p.MaterialID)})
		}
	}
	// A coarser detail level reads the tiles of the materials it draws, which may be other parts' or its own.
	for _, e := range entries {
		p := &e.d.Parts[e.pi]
		for li := range p.LODs {
			if li > 0 && len(p.LODs[li].Mesh.Positions) > 0 {
				slotOf(p.LODMaterial(li))
			}
			for _, ex := range p.LODs[li].Extra {
				if ex.Material != nil {
					slotOf(ex.Material, ex.MaterialID)
				}
			}
		}
	}

	if len(slots) == 0 {
		return res, errors.New("atlas: model has no mesh parts to combine")
	}

	packed, err := scenelod.PackMaterialSlotsSkyline(slots, size, opts.Margin)
	if err != nil {
		return res, err
	}

	// Determine whether Normal and ORM atlases are required.
	hasNormal := false
	hasORM := false
	refRough := slots[0].Mat.Roughness
	refMetal := slots[0].Mat.Metallic
	for _, s := range slots {
		if scenelod.HasTextureImage(s.Mat.NormalTexture) {
			hasNormal = true
		}
		if scenelod.HasTextureImage(s.Mat.MetallicRoughnessTexture) ||
			scenelod.HasTextureImage(s.Mat.RoughnessTexture) ||
			scenelod.HasTextureImage(s.Mat.OcclusionTexture) {
			hasORM = true
		}
		if math.Abs(float64(s.Mat.Roughness-refRough)) > 1e-4 ||
			math.Abs(float64(s.Mat.Metallic-refMetal)) > 1e-4 {
			hasORM = true
		}
	}

	// Allocate and initialize atlas images.
	baseImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	scenelod.FillNRGBA(baseImg, color.NRGBA{R: 0, G: 0, B: 0, A: 255})

	var normImg *image.NRGBA
	if hasNormal {
		normImg = image.NewNRGBA(image.Rect(0, 0, size, size))
		scenelod.FillNRGBA(normImg, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	}

	var ormImg *image.NRGBA
	if hasORM {
		ormImg = image.NewNRGBA(image.Rect(0, 0, size, size))
		scenelod.FillNRGBA(ormImg, color.NRGBA{R: 255, G: 255, B: 0, A: 255})
	}

	// The emissive atlas holds each material's emission over the strongest factor, which the combined material carries.
	var emiImg, opImg *image.NRGBA
	emiFactor := 0.0
	if opts.Emissive {
		emiImg = image.NewNRGBA(image.Rect(0, 0, size, size))
		scenelod.FillNRGBA(emiImg, color.NRGBA{A: 255})
		for _, s := range slots {
			emiFactor = max(emiFactor, float64(s.Mat.Emissive.X), float64(s.Mat.Emissive.Y), float64(s.Mat.Emissive.Z))
		}
	}
	if opts.Opacity {
		opImg = image.NewNRGBA(image.Rect(0, 0, size, size))
		scenelod.FillNRGBA(opImg, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}

	// Composite every material slot into its packed tile and apply edge-padding dilation.
	tiles := make([]scenelod.AtlasTileRect, len(slots))
	fs := float64(size)
	for i, s := range slots {
		pt := packed[i]
		scenelod.CompositeBaseColorTile(baseImg, pt, s.Mat)
		if opts.Margin > 0 {
			scenelod.DilateAtlasTile(baseImg, pt, opts.Margin)
		}
		if normImg != nil {
			scenelod.CompositeNormalTile(normImg, pt, s.Mat)
			if opts.Margin > 0 {
				scenelod.DilateAtlasTile(normImg, pt, opts.Margin)
			}
		}
		if ormImg != nil {
			scenelod.CompositeORMTile(ormImg, pt, s.Mat)
			if opts.Margin > 0 {
				scenelod.DilateAtlasTile(ormImg, pt, opts.Margin)
			}
		}
		if emiImg != nil {
			scenelod.CompositeEmissiveTile(emiImg, pt, s.Mat, emiFactor)
			if opts.Margin > 0 {
				scenelod.DilateAtlasTile(emiImg, pt, opts.Margin)
			}
		}
		if opImg != nil {
			scenelod.CompositeOpacityTile(opImg, pt, s.Mat)
			if opts.Margin > 0 {
				scenelod.DilateAtlasTile(opImg, pt, opts.Margin)
			}
		}
		tiles[i] = scenelod.AtlasTileRect{
			Material: s.Name,
			Textured: s.Textured,
			X:        pt.X,
			Y:        pt.Y,
			Width:    pt.W,
			Height:   pt.H,
			UVMin:    [2]float64{scenelod.Round6Atlas(float64(pt.X) / fs), scenelod.Round6Atlas(float64(pt.Y) / fs)},
			UVMax:    [2]float64{scenelod.Round6Atlas(float64(pt.X+pt.W) / fs), scenelod.Round6Atlas(float64(pt.Y+pt.H) / fs)},
		}
	}

	// Build the single combined PBR atlas material.
	combinedMat := scenelod.BuildCombinedAtlasMaterial(slots, baseImg, normImg, ormImg)
	if emiImg != nil && emiFactor > 0 {
		f := float32(emiFactor)
		combinedMat.EmissiveTexture = &scenemodel.Texture{Name: "atlas_emissive.png", Image: emiImg, Mipmaps: true, Sampler: scenelod.AtlasClampSampler()}
		combinedMat.Emissive = math3d.Vec3{X: f, Y: f, Z: f}
	}

	// Remap UV0 on every part, regenerate tangents, and assign the combined material.
	split := make([]int, len(slots))
	remap := func(m *render3d.Mesh, slot int) error {
		pt := packed[slot]
		if slots[slot].Textured {
			split[slot] += scenelod.TileSplitTriangles(m)
		}
		scenelod.RemapPartUVsToTile(m, float64(pt.X)/fs, float64(pt.Y)/fs, float64(pt.X+pt.W)/fs, float64(pt.Y+pt.H)/fs)
		return sceneuvpack.RegeneratePartTangents(m)
	}
	for _, e := range entries {
		p := &e.d.Parts[e.pi]
		if err := remap(&p.Mesh, e.slot); err != nil {
			return res, fmt.Errorf("atlas: %s part %d tangents: %w", e.d.Object, e.pi, err)
		}
		// Every detail level reads the tile of the material it draws through the same wrap, so a coarser level samples the texels its finest one does. The levels are copied first, as instances of one mesh may share them.
		p.LODs = slices.Clone(p.LODs)
		for li := range p.LODs {
			lv := &p.LODs[li]
			slot := e.slot
			if li > 0 && lv.Material != nil && len(lv.Mesh.Positions) > 0 {
				slot = slotOf(lv.Material, lv.MaterialID)
			}
			if err := remap(&lv.Mesh, slot); err != nil {
				return res, fmt.Errorf("atlas: %s part %d LOD %d tangents: %w", e.d.Object, e.pi, li, err)
			}
			// A level with a material of its own now reads its tile, so it draws the atlas material as the part does.
			lv.Material, lv.MaterialID = nil, 0
			lv.Extra = slices.Clone(lv.Extra)
			for xi := range lv.Extra {
				ex := &lv.Extra[xi]
				if ex.Material == nil {
					continue
				}
				if err := remap(&ex.Mesh, slotOf(ex.Material, ex.MaterialID)); err != nil {
					return res, fmt.Errorf("atlas: %s part %d LOD %d tangents: %w", e.d.Object, e.pi, li, err)
				}
				m := combinedMat
				ex.Material, ex.MaterialID = &m, 1
			}
		}
		p.Material = combinedMat
		p.MaterialID = 1
	}

	if opts.JoinParts {
		scenelod.JoinPartsByMaterial(b)
		if opts.KeepSkins {
			scenelod.JoinSkinnedParts(b)
		}
	}

	materialsAfter, drawCallsAfter := scenelod.RenumberAtlasParts(b)
	res = scenelod.MaterialAtlasResult{
		Report: scenelod.MaterialAtlasReport{
			MaterialsBefore: len(seenMatIDs),
			MaterialsAfter:  materialsAfter,
			DrawCallsBefore: drawCallsStart,
			DrawCallsAfter:  drawCallsAfter,
			AtlasSize:       size,
			Margin:          opts.Margin,
			HasNormalAtlas:  hasNormal,
			HasORMAtlas:     hasORM,
			HasEmissive:     emiImg != nil,
			HasOpacity:      opImg != nil,
			Tiles:           tiles,
		},
		BaseColor: baseImg,
		Normal:    normImg,
		ORM:       ormImg,
		Emissive:  emiImg,
		Opacity:   opImg,

		Diagnostics: sceneuvsets.Diagnostics("", left),
	}
	for i, n := range split {
		if n == 0 {
			continue
		}
		res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeAtlasTilingSmeared,
			Stage:    diag.StageMesh,
			Message:  fmt.Sprintf("material %q repeats its texture across %d triangle(s), which one copy of it in the atlas cannot: they show it stretched", slots[i].Name, n),
			Fix:      "bake the repeats into an atlas of their own with -mode rebake, or keep the texture tiling and join the parts with kiln glbopt",
		})
	}
	return res, nil
}
