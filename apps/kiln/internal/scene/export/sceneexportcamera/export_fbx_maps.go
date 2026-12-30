package sceneexportcamera

import (
	"image"
	"image/color"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// fbxMap is a map of a Material: the properties it is connected to, the name of its file and where it is read.
type fbxMap struct {
	slots []string
	file  string
	uv    sceneuvsets.Map
	tex   *scenemodel.Texture
}

var (
	// Readers of the Phong material look for the two at ShininessExponent and ReflectionFactor. The others are those of the Standard Surface, which come first because NSGo Game's reader takes the first and a ShininessExponent map for gloss.
	fbxRoughnessSlots = []string{"Roughness", "ShininessExponent"}
	fbxMetallicSlots  = []string{"Metallic", "ReflectionFactor"}
)

// fbxPacked is what a metallic-roughness map is in a material with these factors.
type fbxPacked struct {
	tex                 *scenemodel.Texture
	metallic, roughness float32
}

// fbxChannels are the two channels of a metallic-roughness map as grey maps of their own, which is how FBX holds them, multiplied by the factors, as a map in FBX takes the place of the value it is on. A channel that is one value all over has no map and is that value; with a map, metallic is its mean, for readers that take no map, and roughness is 1.
type fbxChannels struct {
	metallicMap, roughnessMap *scenemodel.Texture
	metallic, roughness       float32
}

func (w *fbxWriter) splitMetallicRoughness(key fbxPacked) fbxChannels {
	if c, ok := w.packed[key]; ok {
		return c
	}
	r := key.tex.Image.Bounds()
	size := image.Rect(0, 0, r.Dx(), r.Dy())
	metal, rough := image.NewGray(size), image.NewGray(size)
	var scaleM, scaleR [256]uint8
	for v := range 256 {
		scaleM[v], scaleR[v] = uint8(min(max(float32(v)*key.metallic, 0), 255)+0.5), uint8(min(max(float32(v)*key.roughness, 0), 255)+0.5)
	}
	nrgba, _ := key.tex.Image.(*image.NRGBA)
	i, sum := 0, 0
	var first color.NRGBA
	flatM, flatR := true, true
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			var c color.NRGBA
			if nrgba != nil {
				c = nrgba.NRGBAAt(x, y)
			} else {
				c = color.NRGBAModel.Convert(key.tex.Image.At(x, y)).(color.NRGBA)
			}
			if i == 0 {
				first = c
			}
			flatM, flatR = flatM && c.B == first.B, flatR && c.G == first.G
			metal.Pix[i], rough.Pix[i] = scaleM[c.B], scaleR[c.G]
			sum += int(c.B)
			i++
		}
	}
	out := fbxChannels{metallic: key.metallic, roughness: key.roughness}
	grey := func(img *image.Gray) *scenemodel.Texture {
		return &scenemodel.Texture{Name: key.tex.Name, Image: img, Sampler: key.tex.Sampler, Mipmaps: key.tex.Mipmaps}
	}
	switch {
	case i == 0:
	case flatM || key.metallic == 0:
		out.metallic *= float32(first.B) / 255
	default:
		out.metallicMap = grey(metal)
		out.metallic *= float32(float64(sum) / float64(255*i))
	}
	switch {
	case i == 0:
	case flatR || key.roughness == 0:
		out.roughness *= float32(first.G) / 255
	default:
		out.roughnessMap, out.roughness = grey(rough), 1
	}
	if w.packed == nil {
		w.packed = map[fbxPacked]fbxChannels{}
	}
	w.packed[key] = out
	return out
}

// materialMaps returns the maps of m the file holds, of written, and the metallic and roughness beside them.
func (w *fbxWriter) materialMaps(m *scenemodel.Material, written []**scenemodel.Texture) (maps []fbxMap, metallic, roughness float32) {
	add := func(slots []string, file string, uv sceneuvsets.Map, t **scenemodel.Texture) {
		if slices.Contains(written, t) {
			maps = append(maps, fbxMap{slots, file, uv, *t})
		}
	}
	add([]string{"DiffuseColor"}, "basecolor", sceneuvsets.BaseColor, &m.BaseColorTexture)
	add([]string{"NormalMap"}, "normal", sceneuvsets.Normal, &m.NormalTexture)
	add([]string{"EmissiveColor"}, "emissive", sceneuvsets.Emissive, &m.EmissiveTexture)
	add(fbxRoughnessSlots, "roughness", sceneuvsets.MetallicRoughness, &m.RoughnessTexture)
	metallic, roughness = sceneexportmesh.WrittenFactors(m, written)
	if slices.Contains(written, &m.MetallicRoughnessTexture) {
		c := w.splitMetallicRoughness(fbxPacked{m.MetallicRoughnessTexture, metallic, roughness})
		metallic, roughness = c.metallic, c.roughness
		if c.roughnessMap != nil {
			maps = append(maps, fbxMap{fbxRoughnessSlots, "roughness", sceneuvsets.MetallicRoughness, c.roughnessMap})
		}
		if c.metallicMap != nil {
			maps = append(maps, fbxMap{fbxMetallicSlots, "metallic", sceneuvsets.MetallicRoughness, c.metallicMap})
		}
	}
	return maps, metallic, roughness
}
