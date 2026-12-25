package rendercore

import (
	"encoding/json"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// RasterCullingExtrasKey is the key of the glTF material extras .blend import sets to true on a material with Blender's Backface Culling, which only Blender's rasterizers follow.
const RasterCullingExtrasKey = "kiln_raster_culling"

// IgnoreRasterCulling sets opts, and where needed b's materials, so that RenderCamera shades the back faces of b's single-sided materials marked with RasterCullingExtrasKey, as Cycles does, while other single-sided materials still cull theirs. It returns a function that restores the materials, to call after the render.
func IgnoreRasterCulling(b *scenemodel.Built, opts *lightbake.CameraRenderOptions) func() {
	marked := map[string]map[string]bool{}
	for id, m := range b.Models {
		if m == nil || m.Doc == nil {
			continue
		}
		for _, gm := range m.Doc.Materials {
			var ex map[string]json.RawMessage
			if len(gm.Extras) == 0 || json.Unmarshal(gm.Extras, &ex) != nil || string(ex[RasterCullingExtrasKey]) != "true" {
				continue
			}
			if marked[id] == nil {
				marked[id] = map[string]bool{}
			}
			marked[id][gm.Name] = true
		}
	}
	// The path tracer's IgnoreCulling covers the whole scene, so a scene that also holds other single-sided surfaces has the marked materials made double-sided for the render instead.
	var parts []*scenemodel.Part
	others := len(b.TerrainList) > 0
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			switch {
			case p.Material.DoubleSided:
			case marked[d.Object][p.SourceMaterialName()]:
				parts = append(parts, p)
			default:
				others = true
			}
		}
	}
	if len(parts) == 0 {
		return func() {}
	}
	if !others {
		opts.IgnoreCulling = true
		return func() {}
	}
	var changed []*scenemodel.Part
	for _, p := range parts {
		// Rays pass both sides of glass already, and a double-sided material would no longer bound the solid light scatters in.
		if p.Material.Transmission > 0 || opts.RandomWalkSubsurface != nil && p.Material.Subsurface.Amount > 0 {
			continue
		}
		p.Material.DoubleSided = true
		changed = append(changed, p)
	}
	return func() {
		for _, p := range changed {
			p.Material.DoubleSided = false
		}
	}
}
