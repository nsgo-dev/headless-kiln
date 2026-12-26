package sceneexportmesh

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WrittenMaps returns the function that gives the fields of a material whose images a file of format, fbx, dae, usda or usdz, holds, with the USD material mode usdMaterial (SolidOptions.USDMaterial) for the last two. The encoders write no map that is not among them, and MeshFormatDrops names the others.
func WrittenMaps(format, usdMaterial string) func(m *scenemodel.Material) []**scenemodel.Texture {
	decoded := func(t *scenemodel.Texture) bool { return t != nil && t.Image != nil }
	return func(m *scenemodel.Material) []**scenemodel.Texture {
		fields := []**scenemodel.Texture{&m.BaseColorTexture, &m.NormalTexture, &m.EmissiveTexture}
		switch format {
		case "fbx":
			fields = append(fields, &m.RoughnessTexture)
		case "usda", "usdz":
			if decoded(m.MetallicRoughnessTexture) {
				fields = append(fields, &m.MetallicRoughnessTexture)
			} else {
				fields = append(fields, &m.RoughnessTexture)
			}
			if usdMaterial != sceneexportmtlx.USDMaterialMaterialX {
				fields = append(fields, &m.OcclusionTexture)
			}
			if usdMaterial == sceneexportmtlx.USDMaterialMaterialX || usdMaterial == sceneexportmtlx.USDMaterialBoth {
				if m.Clearcoat > 0 {
					fields = append(fields, &m.ClearcoatTexture, &m.ClearcoatRoughnessTexture, &m.ClearcoatNormalTexture)
				}
				if m.Specular.Enabled {
					fields = append(fields, &m.SpecularTexture, &m.SpecularColorTexture)
				}
				if m.Sheen.Color != [3]float32{} {
					fields = append(fields, &m.SheenColorTexture, &m.SheenRoughnessTexture)
				}
				if m.Transmission > 0 {
					fields = append(fields, &m.TransmissionTexture)
				}
			}
		}
		return slices.DeleteFunc(fields, func(t **scenemodel.Texture) bool { return !decoded(*t) })
	}
}
