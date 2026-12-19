package sceneperf

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BakeLODMaterials gives each level i of c with sizes[i] above 0 one material drawing one atlas set of sizes[i] pixels, baked as kiln atlas -mode rebake bakes one: the level's parts are unwrapped afresh and every texel reads LOD0's surface, through LOD0's own materials, UVs and samplers, at the point the ray from the level's surface meets, so the normal atlas also carries the relief the decimation flattened. The level keeps its parts, each drawing the one material, so its draw calls and its pairing with LOD0 stay as they were. b draws LOD0 again on return.
func BakeLODMaterials(b *scenemodel.Built, c *scenelod.LODGenChain, sizes []int) ([]diag.Diagnostic, error) {
	if b == nil || c == nil || len(c.Levels) == 0 {
		return nil, errors.New("lodgen: empty LOD chain")
	}
	if len(sizes) > len(c.Levels) {
		return nil, fmt.Errorf("lodgen: %d material LOD sizes for a %d-level chain", len(sizes), len(c.Levels))
	}
	if len(sizes) > 0 && sizes[0] > 0 {
		return nil, errors.New("lodgen: LOD0 is the material LOD's source and keeps its materials")
	}
	src := levelScene(b, c.Levels[0].Parts)

	// Each merged level's parts take MeshIDs and a MaterialID no other level uses, as the GLB export shares a mesh or material between parts by their ID.
	var nextMesh, nextMat uint32
	note := func(p scenemodel.Part) {
		nextMesh, nextMat = max(nextMesh, p.MeshID+1), max(nextMat, p.MaterialID+1)
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			note(p)
		}
		for _, lv := range c.Levels {
			for _, p := range lv.Parts[d] {
				note(p)
			}
		}
	}

	var emissive, doubleSided, blended bool
	for _, d := range src.Drawables {
		for _, p := range d.Parts {
			m := &p.Material
			emissive = emissive || scenelod.HasTextureImage(m.EmissiveTexture) || m.Emissive.X > 0 || m.Emissive.Y > 0 || m.Emissive.Z > 0
			doubleSided = doubleSided || m.DoubleSided
			blended = blended || m.AlphaMode != render3d.AlphaOpaque
		}
	}

	var ds []diag.Diagnostic
	for i, size := range sizes {
		if size <= 0 {
			continue
		}
		parts, bakeDs, err := bakeLevelMaterial(b, src, c.Levels[i].Parts, size, emissive)
		if err != nil {
			return nil, fmt.Errorf("lodgen: LOD%d material: %w", i, err)
		}
		ds = append(ds, bakeDs...)
		for _, d := range b.Drawables {
			ps := parts[d]
			for pi := range ps {
				ps[pi].MeshID = nextMesh
				nextMesh++
				ps[pi].MaterialID = nextMat
				ps[pi].Material.Name = fmt.Sprintf("LOD%d_atlas", i)
				ps[pi].Material.DoubleSided = doubleSided
			}
		}
		nextMat++
		c.Levels[i].Parts = parts
		c.Levels[i].Report.AtlasSize, c.Reports[i].AtlasSize = size, size
	}
	if blended {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeBakeInputIgnored,
			Stage:    diag.StageBake,
			Message:  "the levels -material-lod merges draw opaque, though LOD0 has blended or cut-out materials",
			Fix:      "start -material-lod at a level where the transparency no longer shows, or leave it off",
		})
	}
	return ds, nil
}

// bakeLevelMaterial bakes the parts of level onto one atlas set from src, the scene drawing LOD0, and returns the parts that draw it; b is left drawing the parts it drew.
func bakeLevelMaterial(b, src *scenemodel.Built, level scenelod.LODParts, size int, emissive bool) (scenelod.LODParts, []diag.Diagnostic, error) {
	saved := make(map[*scenemodel.Drawable][]scenemodel.Part, len(b.Drawables))
	for _, d := range b.Drawables {
		if d != nil {
			saved[d] = d.Parts
		}
	}
	meshes, materials := b.Meshes, b.Materials
	defer func() {
		for d, p := range saved {
			d.Parts = p
		}
		b.Meshes, b.Materials = meshes, materials
	}()
	// The bake replaces the level's meshes; cloned, the level's captured parts, which share their arrays, stay as they were.
	scenelod.RestoreLODParts(level)
	for d := range level {
		for pi := range d.Parts {
			d.Parts[pi].Mesh = scenecore2.CloneMesh(d.Parts[pi].Mesh)
		}
	}
	res, err := BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{
		Size:         size,
		Margin:       hlodMargin(size),
		Mode:         scenelod.MaterialAtlasRebake,
		Emissive:     emissive,
		Normal:       true,
		RebakeSource: src,
		RebakeReach:  surfaceGap(src, b),
	})
	if err != nil {
		return nil, nil, err
	}
	return scenelod.CaptureLODParts(b), res.Diagnostics, nil
}

// levelScene is a scene of b's drawables drawing the parts of level, for reading only.
func levelScene(b *scenemodel.Built, level scenelod.LODParts) *scenemodel.Built {
	out := &scenemodel.Built{}
	for _, d := range b.Drawables {
		if p, ok := level[d]; ok {
			nd := *d
			nd.Parts = slices.Clone(p)
			out.Drawables = append(out.Drawables, &nd)
		}
	}
	return out
}
