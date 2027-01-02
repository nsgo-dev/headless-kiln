package scenefbx

import (
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// handledModelExtensions are the glTF extensions NSGo Game's loader reads, decodes or converts, so a model using them renders as authored. They do not all survive a written .glb: NSGo Game's exporter writes back only unlit, emissive strength, clearcoat, transmission, ior, sheen, specular, anisotropy, diffuse transmission with the volume that makes it solid, and texture transform, so lightmaps and VRMC spring bones are dropped by kiln mesh and kiln export without this warning. Variants are written back by kiln matswap, by kiln glbopt and kiln mesh to .glb through NSGo Game's exporter, written by kiln export -usd-variants into a .usda, .usdc or .usdz as a variant set, and dropped by kiln export otherwise and every other format. Lights from KHR_lights_punctual are reported by checkModelObject instead, since they depend on modelLights.
var handledModelExtensions = map[string]bool{
	"KHR_materials_unlit":                  true,
	"KHR_materials_emissive_strength":      true,
	"KHR_materials_clearcoat":              true,
	"KHR_materials_transmission":           true,
	"KHR_materials_ior":                    true,
	"KHR_materials_sheen":                  true,
	"KHR_materials_specular":               true,
	"KHR_materials_anisotropy":             true,
	extVolume:                              true,
	"KHR_materials_diffuse_transmission":   true,
	"KHR_materials_variants":               true,
	"KHR_texture_basisu":                   true,
	"KHR_texture_transform":                true,
	"KHR_mesh_quantization":                true,
	"KHR_draco_mesh_compression":           true,
	"EXT_meshopt_compression":              true,
	"KHR_meshopt_compression":              true,
	"KHR_lights_punctual":                  true,
	gltf.ExtMOZLightmap:                    true,
	gltf.ExtLightmap:                       true,
	gltf.ExtVRMCSpringBone:                 true,
	gltf.ExtVRMCSpringBoneExtendedCollider: true,
	gltf.ExtMaterialsPBRSpecularGlossiness: true,
	// MSFT_lod, as kiln mesh -lods writes it: the finest level draws, as a render of the model should show it, and NSGo Game reads the coarser levels through the import sidecar written beside the file.
	"MSFT_lod": true,
	// A node it hides is not drawn, and NSGo Game's exporter writes it back; the outputs that cannot hold it name the nodes they leave out.
	gltf.ExtNodeVisibility: true,
}

// UnhandledModelExtensions returns the extensions doc declares in extensionsUsed that NSGo Game ignores, in the order the file lists them. Their data, such as KHR_materials_dispersion's, neither renders nor survives kiln mesh or kiln export.
func UnhandledModelExtensions(doc *gltf.Document) []string {
	if doc == nil {
		return nil
	}
	var out []string
	for _, ext := range doc.ExtensionsUsed {
		if !handledModelExtensions[ext] && (ext != ExtMToon || !mtoonFromToonLooks(doc)) {
			out = append(out, ext)
		}
	}
	return out
}

const extVolume = "KHR_materials_volume"

// mtoonFromToonLooks reports whether every material of doc with a VRMC_materials_mtoon extension also carries a ToonLook, which Kiln draws and writes the extension from again, so the extension loses nothing.
func mtoonFromToonLooks(doc *gltf.Document) bool {
	any := false
	for i := range doc.Materials {
		m := &doc.Materials[i]
		if _, ok := m.Extensions[ExtMToon]; !ok {
			continue
		}
		if _, ok := toonLookOf(m); !ok {
			return false
		}
		any = true
	}
	return any
}
