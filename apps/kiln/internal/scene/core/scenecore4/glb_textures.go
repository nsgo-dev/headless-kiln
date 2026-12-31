package scenecore4

import (
	"encoding/json"
	"image"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
)

// TextureCompactOptions says how CompactGLBTextures rewrites the images of a binary glTF.
type TextureCompactOptions struct {
	// MaxSize caps the longer side of every image in pixels, keeping its aspect ratio; 0 keeps every size.
	MaxSize int
	// MaxSizeData caps the images that hold no colour, such as normal and roughness maps, lower than MaxSize; 0 leaves them to MaxSize.
	MaxSizeData int
	// PowerOfTwo rounds each side, after MaxSize, down to a power of two.
	PowerOfTwo bool
	// Format is TextureFormatKeep, TextureFormatPNG, TextureFormatJPEG, TextureFormatAuto or TextureFormatKTX2. Keep writes each image in the format it has. JPEG applies only to opaque images that are not normal maps, whose blocks would bend the surface, so those stay PNG. Auto writes opaque base colour and emissive images as JPEG and every other image as PNG. KTX2 writes every PNG and JPEG image as a Basis Universal UASTC container that the textures select through a required KHR_texture_basisu, the only Basis codec NSGo Game's encoder writes, with each side rounded to a multiple of 4 as the extension requires.
	Format string
	// JPEGQuality is the JPEG quality from 1 to 100; 0 is 90.
	JPEGQuality int
	// KTX2Mipmaps writes a full mip chain into each KTX2 image, which the extension expects of a texture sampled with mipmaps.
	KTX2Mipmaps bool
	// SpecularAA raises the roughness of each KTX2 metallic-roughness image's mips after the first by the variance of its material's normal map over each texel's footprint (media.ApplySpecularAA), so shiny normal-mapped surfaces stop shimmering at a distance. It needs Format TextureFormatKTX2 and KTX2Mipmaps.
	SpecularAA bool
}

// Active reports whether opts changes anything.
func (opts TextureCompactOptions) Active() bool {
	return opts.MaxSize > 0 || opts.MaxSizeData > 0 || opts.PowerOfTwo || (opts.Format != "" && opts.Format != scenecore2.TextureFormatKeep)
}

// GLBImageUses reports for each of the n images of the glTF document doc which material slots sample it through its textures.
func GLBImageUses(doc map[string]json.RawMessage, n int) []scenecore2.GLBImageUse {
	var textures []struct {
		Source *int `json:"source"`
	}
	_ = json.Unmarshal(doc["textures"], &textures)
	type ref struct {
		Index *int `json:"index"`
	}
	var materials []struct {
		PBR *struct {
			BaseColor         *ref `json:"baseColorTexture"`
			MetallicRoughness *ref `json:"metallicRoughnessTexture"`
		} `json:"pbrMetallicRoughness"`
		Normal     *ref                                  `json:"normalTexture"`
		Occlusion  *ref                                  `json:"occlusionTexture"`
		Emissive   *ref                                  `json:"emissiveTexture"`
		AlphaMode  string                                `json:"alphaMode"`
		Extensions map[string]map[string]json.RawMessage `json:"extensions"`
	}
	_ = json.Unmarshal(doc["materials"], &materials)
	uses := make([]scenecore2.GLBImageUse, n)
	mark := func(r *ref, slot string) int {
		if r == nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(textures) {
			return -1
		}
		src := textures[*r.Index].Source
		if src == nil || *src < 0 || *src >= n {
			return -1
		}
		if !slices.Contains(uses[*src].Slots, slot) {
			uses[*src].Slots = append(uses[*src].Slots, slot)
		}
		return *src
	}
	for _, m := range materials {
		if m.PBR != nil {
			if i := mark(m.PBR.BaseColor, "baseColorTexture"); i >= 0 && (m.AlphaMode == "BLEND" || m.AlphaMode == "MASK") {
				uses[i].Alpha = true
			}
			mark(m.PBR.MetallicRoughness, "metallicRoughnessTexture")
		}
		mark(m.Normal, "normalTexture")
		mark(m.Occlusion, "occlusionTexture")
		mark(m.Emissive, "emissiveTexture")
		for _, ext := range m.Extensions {
			for key, raw := range ext {
				var r ref
				if !strings.HasSuffix(key, "Texture") || json.Unmarshal(raw, &r) != nil {
					continue
				}
				mark(&r, key)
			}
		}
	}
	for i := range uses {
		slices.Sort(uses[i].Slots)
	}
	return uses
}

// specularAAKTX2 encodes the metallic-roughness image mr as a KTX2 mip chain whose green (roughness) channel media.ApplySpecularAA raises from the paired normal map, setting *applied, or encodes it plainly with the reason in *skip when the normal map cannot be decoded.
func SpecularAAKTX2(mr *image.NRGBA, srgb bool, pair scenecore2.SpecularAAPair, decode func(int) (image.Image, string), applied *bool, skip *string) ([]byte, error) {
	normal, reason := decode(pair.Normal)
	if normal == nil {
		*skip = reason
		return mediacore.EncodeBasisKTX2(mr, srgb, true)
	}
	levels := ktx2.GenerateMipmaps(mr, srgb)
	if _, err := mediatexspecaa.ApplySpecularAA(levels, normal, mediacore.SpecularAAOptions{Channel: 1, Strength: 1, NormalScale: pair.Scale, Wrap: true}); err != nil {
		return nil, err
	}
	*applied = true
	return mediacore.EncodeBasisKTX2Levels(levels, srgb)
}
