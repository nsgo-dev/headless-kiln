package scenelod

import (
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LODTexture is one texture a LOD level samples: the material slots it fills, joined by +, and its size in pixels.
type LODTexture struct {
	Maps   string `json:"maps"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// MeasureLODMaterials records in every level of c, the card included, the materials its parts draw with, the textures they sample and the memory those textures take on the GPU, estimated as uncompressed RGBA8 with a full mip chain. b supplies the drawable order, so the textures are listed the same way on every run.
func MeasureLODMaterials(b *scenemodel.Built, c *LODGenChain) {
	if b == nil || c == nil {
		return
	}
	set := func(i int, parts [][]scenemodel.Part) {
		mats, texs, bytes := measureParts(parts)
		for _, r := range []*LODGenLevelReport{&c.Reports[i], levelReport(c, i)} {
			r.Materials, r.Textures, r.TextureBytes = mats, texs, bytes
		}
	}
	for i, lv := range c.Levels {
		var parts [][]scenemodel.Part
		for _, d := range b.Drawables {
			if p, ok := lv.Parts[d]; ok && d != nil && d.Node != nil && scenecore4.NodeChainVisible(d.Node) {
				parts = append(parts, p)
			}
		}
		set(i, parts)
	}
	if c.Card != nil && c.Card.Drawable != nil {
		set(len(c.Levels), [][]scenemodel.Part{c.Card.Drawable.Parts})
	}
}

// levelReport returns the report level i of c keeps beside c.Reports[i]: its LODGenLevel's or its card's.
func levelReport(c *LODGenChain, i int) *LODGenLevelReport {
	if i < len(c.Levels) {
		return &c.Levels[i].Report
	}
	return &c.Card.Report
}

// measureParts counts the distinct materials of parts by MaterialID, which the GLB export shares a material by, and lists their distinct textures with the memory they take.
func measureParts(parts [][]scenemodel.Part) (materials int, textures []LODTexture, bytes int64) {
	mats := map[uint32]bool{}
	at := map[*scenemodel.Texture]int{}
	for _, ps := range parts {
		for pi := range ps {
			m := &ps[pi].Material
			mats[ps[pi].MaterialID] = true
			for _, slot := range []struct {
				name string
				tex  *scenemodel.Texture
			}{
				{"baseColor", m.BaseColorTexture},
				{"metallicRoughness", m.MetallicRoughnessTexture},
				{"roughness", m.RoughnessTexture},
				{"normal", m.NormalTexture},
				{"occlusion", m.OcclusionTexture},
				{"emissive", m.EmissiveTexture},
				{"transmission", m.TransmissionTexture},
			} {
				if !HasTextureImage(slot.tex) {
					continue
				}
				if i, ok := at[slot.tex]; ok {
					if !strings.Contains("+"+textures[i].Maps+"+", "+"+slot.name+"+") {
						textures[i].Maps += "+" + slot.name
					}
					continue
				}
				r := slot.tex.Image.Bounds()
				at[slot.tex] = len(textures)
				textures = append(textures, LODTexture{Maps: slot.name, Width: r.Dx(), Height: r.Dy()})
				bytes += MipChainBytes(r.Dx(), r.Dy())
			}
		}
	}
	return len(mats), textures, bytes
}

// MipChainBytes is the size in bytes of a w x h RGBA8 texture with every mip level down to 1x1.
func MipChainBytes(w, h int) int64 {
	var n int64
	for w > 0 && h > 0 {
		n += int64(w) * int64(h) * 4
		if w == 1 && h == 1 {
			break
		}
		w, h = max(w/2, 1), max(h/2, 1)
	}
	return n
}
