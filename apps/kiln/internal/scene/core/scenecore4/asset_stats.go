package scenecore4

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AssetStats is what a game engine pays for the visible parts of a built asset, as kiln check -budget measures it and kiln inspect reports it.
type AssetStats struct {
	Triangles int `json:"triangles"`
	Vertices  int `json:"vertices"`
	// Materials counts distinct materials; DrawCalls counts parts, one draw each per pass.
	Materials int `json:"materials"`
	DrawCalls int `json:"drawCalls"`
	Bones     int `json:"bones"`
	// Skins counts the skins whose joints Bones counts.
	Skins int `json:"skins,omitempty"`
	// Morphs counts distinct morph target names.
	Morphs   int                      `json:"morphs"`
	Textures []scenecore1.TextureInfo `json:"textures"`
	// MaterialNames names the materials Materials counts, in the order the parts first draw them, each as kiln export names it in a .glb.
	MaterialNames []string `json:"materialNames,omitempty"`
	// TextureBytes estimates the textures in GPU memory as uncompressed RGBA8 and CompressedTextureBytes as 4x4 block-compressed (BC7 or ASTC 4x4, one byte per texel), each with a full mip chain, which engines generate for 3D textures.
	TextureBytes           int64 `json:"textureBytes"`
	CompressedTextureBytes int64 `json:"compressedTextureBytes"`
	// TexelDensity lists the textured parts with UVs; TexelSpread is the highest density over the lowest.
	TexelDensity []scenecore1.PartTexelDensity `json:"texelDensity,omitempty"`
	TexelSpread  float64                       `json:"texelSpread,omitempty"`
}

// visibleParts calls fn for every part of every drawable whose node chain is visible, in drawable order.
func VisibleParts(b *scenemodel.Built, fn func(d *scenemodel.Drawable, pi int)) {
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			fn(d, pi)
		}
	}
}

// densityRange returns the indices of the lowest and highest densities of ds.
func DensityRange(ds []scenecore1.PartTexelDensity) (lo, hi int, ok bool) {
	if len(ds) == 0 {
		return 0, 0, false
	}
	for i, d := range ds {
		if d.TexelsPerMetre < ds[lo].TexelsPerMetre {
			lo = i
		}
		if d.TexelsPerMetre > ds[hi].TexelsPerMetre {
			hi = i
		}
	}
	return lo, hi, true
}

// textureInfo sizes t, reading a KTX2 container's size from its header.
func InternalTextureInfo(t *scenemodel.Texture) scenecore1.TextureInfo {
	ti := scenecore1.TextureInfo{Name: scenecore1.TextureName(t)}
	switch {
	case t.Image != nil:
		b := t.Image.Bounds()
		ti.Width, ti.Height = b.Dx(), b.Dy()
	case t.KTX2 != nil && len(t.KTX2.Bytes) >= 28:
		// KTX2 header: 12-byte identifier, vkFormat, typeSize, then pixelWidth and pixelHeight.
		ti.Width = int(binary.LittleEndian.Uint32(t.KTX2.Bytes[20:]))
		ti.Height = max(1, int(binary.LittleEndian.Uint32(t.KTX2.Bytes[24:])))
	}
	if ti.Name == "" {
		ti.Name = fmt.Sprintf("%dx%d texture", ti.Width, ti.Height)
	}
	for w, h := ti.Width, ti.Height; w > 0 && h > 0; w, h = max(1, w/2), max(1, h/2) {
		ti.Bytes += int64(w) * int64(h) * 4
		ti.CompressedBytes += int64((w+3)/4) * int64((h+3)/4) * 16
		if w == 1 && h == 1 {
			break
		}
	}
	return ti
}

// meanAlbedo is the mean linear luminance of m's base colour over its opaque texels; ok is false for a KTX2 base colour or no opaque texels.
func MeanAlbedo(m *scenemodel.Material, img image.Image) (float64, bool) {
	f := m.BaseColor
	lum := func(r, g, b float64) float64 {
		return 0.2126*r*float64(f.X) + 0.7152*g*float64(f.Y) + 0.0722*b*float64(f.Z)
	}
	if m.BaseColorTexture == nil {
		return lum(1, 1, 1), true
	}
	if img == nil {
		return 0, false
	}
	var sum float64
	n := 0
	scenecore1.SamplePixels(img, func(c color.NRGBA) {
		if float64(c.A)/255*float64(f.W) < scenecore1.AlbedoMinAlpha {
			return
		}
		sum += lum(scenecore1.SrgbToLinear(float64(c.R)/255), scenecore1.SrgbToLinear(float64(c.G)/255), scenecore1.SrgbToLinear(float64(c.B)/255))
		n++
	})
	if n == 0 {
		return 0, false
	}
	return sum / float64(n), true
}

// mixedMetalness is the fraction of m's surface, sampled over its metallic-roughness texture, whose metalness lies strictly between metallicMixedLow and metallicMixedHigh.
func MixedMetalness(m *scenemodel.Material, img image.Image) (float64, bool) {
	mixed := func(v float64) bool { return v > scenecore1.MetallicMixedLow && v < scenecore1.MetallicMixedHigh }
	if m.MetallicRoughnessTexture == nil {
		if mixed(float64(m.Metallic)) {
			return 1, true
		}
		return 0, true
	}
	if img == nil {
		return 0, false
	}
	n, k := 0, 0
	scenecore1.SamplePixels(img, func(c color.NRGBA) {
		n++
		if mixed(float64(c.B) / 255 * float64(m.Metallic)) {
			k++
		}
	})
	if n == 0 {
		return 0, false
	}
	return float64(k) / float64(n), true
}
