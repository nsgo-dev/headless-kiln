package sceneperf

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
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

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			drawCallsStart++
			seenMatIDs[p.MaterialID] = true

			slotIdx, ok := matIDToSlot[p.MaterialID]
			if !ok {
				// Deduplicate identical materials with different MaterialIDs so they share one tile.
				found := -1
				for i := range slots {
					if scenelod.MaterialsApproxEqual(slots[i].Mat, p.Material, 1e-6, texHashCache) {
						found = i
						break
					}
				}
				if found >= 0 {
					slotIdx = found
				} else {
					slotIdx = len(slots)
					textured, natW, natH := scenelod.MaterialNaturalTileSize(p.Material)
					name := p.Material.Name
					if name == "" {
						name = fmt.Sprintf("material_%d", p.MaterialID)
					}
					slots = append(slots, scenelod.AtlasMaterialSlot{
						Index:    slotIdx,
						Name:     name,
						Mat:      p.Material,
						Textured: textured,
						NatW:     natW,
						NatH:     natH,
					})
				}
				matIDToSlot[p.MaterialID] = slotIdx
			}
			entries = append(entries, partEntry{d: d, pi: pi, slot: slotIdx})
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
	for _, e := range entries {
		p := &e.d.Parts[e.pi]
		pt := packed[e.slot]
		u0 := float64(pt.X) / fs
		v0 := float64(pt.Y) / fs
		u1 := float64(pt.X+pt.W) / fs
		v1 := float64(pt.Y+pt.H) / fs

		scenelod.RemapPartUVsToTile(&p.Mesh, u0, v0, u1, v1)
		if err := sceneuvpack.RegeneratePartTangents(&p.Mesh); err != nil {
			return res, fmt.Errorf("atlas: %s part %d tangents: %w", e.d.Object, e.pi, err)
		}
		// Every detail level reads the same tile through the same wrap, so a coarser level samples the texels its finest one does. The levels are copied first, as instances of one mesh may share them.
		p.LODs = slices.Clone(p.LODs)
		for li := range p.LODs {
			lm := &p.LODs[li].Mesh
			scenelod.RemapPartUVsToTile(lm, u0, v0, u1, v1)
			// A level with a material of its own now reads the part's tile, so it draws the atlas material as the part does.
			p.LODs[li].Material, p.LODs[li].MaterialID = nil, 0
			if err := sceneuvpack.RegeneratePartTangents(lm); err != nil {
				return res, fmt.Errorf("atlas: %s part %d LOD %d tangents: %w", e.d.Object, e.pi, li, err)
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
	}
	return res, nil
}
