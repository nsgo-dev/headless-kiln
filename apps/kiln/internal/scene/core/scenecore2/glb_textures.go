package scenecore2

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
)

// Texture formats CompactGLBTextures can write.
const (
	TextureFormatKeep = "keep"
	TextureFormatPNG  = "png"
	TextureFormatJPEG = "jpeg"
	TextureFormatKTX2 = "ktx2"
	TextureFormatAuto = "auto"
)

// TextureChange records what CompactGLBTextures did to one image.
type TextureChange struct {
	Image int    `json:"image"`
	Name  string `json:"name,omitempty"`
	// Role is how the materials sample the image: baseColor, metallicRoughness, normal, occlusion, emissive, or other for extension maps.
	Role        string `json:"role"`
	From        [2]int `json:"from"`
	To          [2]int `json:"to"`
	MimeType    string `json:"mimeType"`
	BytesBefore int    `json:"bytesBefore"`
	BytesAfter  int    `json:"bytesAfter"`
	// ColorSpace (srgb or linear) and Levels describe a KTX2 image.
	ColorSpace string `json:"colorSpace,omitempty"`
	Levels     int    `json:"levels,omitempty"`
}

// TextureSkip names an image CompactGLBTextures left as it was and why.
type TextureSkip struct {
	Image  int    `json:"image"`
	Name   string `json:"name,omitempty"`
	Reason string `json:"reason"`
}

// multipleOf4 rounds a KTX2 side n to the nearest multiple of 4, at least 4 and, when maxSize caps it, not over the cap.
func MultipleOf4(n, maxSize int) int {
	m := (n + 2) / 4 * 4
	if maxSize > 0 && m > maxSize {
		m = maxSize / 4 * 4
	}
	return max(4, m)
}

// selectBasisImages points every texture whose source is one of images at it through KHR_texture_basisu instead and declares the extension used and required, since core glTF loaders cannot read a KTX2 source.
func SelectBasisImages(doc map[string]json.RawMessage, images map[int]bool) error {
	var textures []map[string]json.RawMessage
	if err := json.Unmarshal(doc["textures"], &textures); err != nil {
		return fmt.Errorf("compact glb textures: textures: %w", err)
	}
	for i, tex := range textures {
		var src int
		if raw, ok := tex["source"]; !ok || json.Unmarshal(raw, &src) != nil || !images[src] {
			continue
		}
		exts := map[string]json.RawMessage{}
		if raw, ok := tex["extensions"]; ok {
			if err := json.Unmarshal(raw, &exts); err != nil {
				return fmt.Errorf("compact glb textures: textures[%d].extensions: %w", i, err)
			}
		}
		exts["KHR_texture_basisu"] = json.RawMessage(fmt.Sprintf(`{"source":%d}`, src))
		raw, _ := json.Marshal(exts)
		tex["extensions"] = raw
		delete(tex, "source")
	}
	raw, err := json.Marshal(textures)
	if err != nil {
		return err
	}
	doc["textures"] = raw
	for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
		var names []string
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, &names); err != nil {
				return fmt.Errorf("compact glb textures: %s: %w", key, err)
			}
		}
		if !slices.Contains(names, "KHR_texture_basisu") {
			names = append(names, "KHR_texture_basisu")
		}
		doc[key], _ = json.Marshal(names)
	}
	return nil
}

// GLBColorSlot reports whether a material slot named as in GLBImageUse.Slots samples color: base color, emissive, or an extension's *ColorTexture map.
func GLBColorSlot(slot string) bool {
	return slot == "baseColorTexture" || slot == "emissiveTexture" || strings.HasSuffix(slot, "ColorTexture")
}

// GLBImageUse records how the materials of a glTF document sample one image.
type GLBImageUse struct {
	// Slots are the material slots that sample the image, sorted and without repeats, named by their glTF keys: baseColorTexture, metallicRoughnessTexture, normalTexture, occlusionTexture, emissiveTexture, or a material extension's *Texture key such as clearcoatNormalTexture.
	Slots []string `json:"slots,omitempty"`
	// Alpha reports that a material blending or masking by alpha (alphaMode BLEND or MASK) samples the image as its base color.
	Alpha bool `json:"alpha,omitempty"`
}

// renormalizeNormalMap rescales each texel of a tangent-space normal map to a unit vector, which averaging neighbours in a resize shortens.
func RenormalizeNormalMap(m *image.NRGBA) {
	for i := 0; i+3 < len(m.Pix); i += 4 {
		x := float64(m.Pix[i])/127.5 - 1
		y := float64(m.Pix[i+1])/127.5 - 1
		z := float64(m.Pix[i+2])/127.5 - 1
		l := math.Sqrt(x*x + y*y + z*z)
		if l < 1e-6 {
			continue
		}
		m.Pix[i] = uint8(math.Round((x/l + 1) * 127.5))
		m.Pix[i+1] = uint8(math.Round((y/l + 1) * 127.5))
		m.Pix[i+2] = uint8(math.Round((z/l + 1) * 127.5))
	}
}

// opaqueImage reports whether every pixel of m is fully opaque.
func OpaqueImage(m image.Image) bool {
	if o, ok := m.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := m.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}

func OpaqueNRGBA(m *image.NRGBA) bool {
	for i := 3; i < len(m.Pix); i += 4 {
		if m.Pix[i] != 0xff {
			return false
		}
	}
	return true
}
