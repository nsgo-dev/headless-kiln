package sceneexportmesh

import (
	"image"
	"image/color"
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

// WrittenFactors returns the metallic and roughness factors of m for a file that holds the maps written, as WrittenMaps gives them, and none for nil. In glTF a factor, often 1, only scales its map, so without the map it would turn a brick into metal: a factor whose map is left out is multiplied by the map's mean.
func WrittenFactors(m *scenemodel.Material, written []**scenemodel.Texture) (metallic, roughness float32) {
	metallic, roughness = m.Metallic, m.Roughness
	mr, r := m.MetallicRoughnessTexture, m.RoughnessTexture
	switch {
	case slices.Contains(written, &m.MetallicRoughnessTexture):
	case mr != nil && mr.Image != nil:
		green, blue := MeanGreenBlue(mr.Image)
		metallic *= float32(blue)
		if !slices.Contains(written, &m.RoughnessTexture) {
			roughness *= float32(green)
		}
	case r != nil && r.Image != nil && !slices.Contains(written, &m.RoughnessTexture):
		green, _ := MeanGreenBlue(r.Image)
		roughness *= float32(green)
	}
	return metallic, roughness
}

// MeanGreenBlue returns the mean green and blue of a linear image, the roughness and the metalness of a glTF metallic-roughness map.
func MeanGreenBlue(img image.Image) (green, blue float64) {
	r := img.Bounds()
	if r.Empty() {
		return 1, 1
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			green += float64(c.G) / 255
			blue += float64(c.B) / 255
		}
	}
	n := float64(r.Dx() * r.Dy())
	return green / n, blue / n
}
