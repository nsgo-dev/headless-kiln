package furcoat

import (
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// autoLength is the fur's length for the longest side of a model that names none.
const autoLength = 0.03

// AutoLength is a length, in world metres, that suits b.
func AutoLength(b *scenemodel.Built) float64 {
	box, ok, _ := scenecore8.TargetBounds(b, "")
	if !ok {
		return autoLength
	}
	return autoLength * float64(max(box.Max.X-box.Min.X, box.Max.Y-box.Min.Y, box.Max.Z-box.Min.Z))
}

// bareWords are words of a material's name, in the singular, that say no fur grows on it.
var bareWords = []string{
	"eye", "eyeball", "pupil", "iris", "sclera", "cornea", "lash", "eyelash", "highlight", "catchlight", "nose", "nostril", "mouth", "lip", "tongue", "gum", "tooth", "teeth", "fang", "tusk", "beak", "claw", "nail", "talon", "hoof", "hooves", "horn", "antler", "pad",
	"glass", "metal", "gem", "jewel", "stone", "wood", "leather", "cloth", "fabric", "rope", "lace", "button", "buckle", "bell", "collar", "strap", "belt", "ribbon", "scarf", "hat", "shirt", "jacket", "dress", "trouser", "pant", "shoe", "boot", "armor", "armour", "thread", "stitch",
}

// BareName reports whether a material of this name is no furry one, such as an eye's, a claw's or a collar's.
func BareName(name string) bool {
	var words []string
	from, rs := 0, []rune(name)
	for i := range rs {
		if !unicode.IsLetter(rs[i]) {
			words, from = append(words, string(rs[from:i])), i+1
		} else if i > from && unicode.IsUpper(rs[i]) && unicode.IsLower(rs[i-1]) {
			words, from = append(words, string(rs[from:i])), i
		}
	}
	words = append(words, string(rs[from:]))
	return slices.ContainsFunc(words, func(w string) bool {
		w = strings.ToLower(w)
		return slices.Contains(bareWords, w) || slices.Contains(bareWords, strings.TrimSuffix(w, "s"))
	})
}

// BareLook reports whether m looks like no surface fur grows on: glossy, metal, glowing, see-through or lacquered.
func BareLook(m *scenemodel.Material) bool {
	e := m.Emissive
	return m.Roughness < 0.35 && m.MetallicRoughnessTexture == nil || m.Metallic > 0.5 && m.MetallicRoughnessTexture == nil || e.X+e.Y+e.Z > 0 || m.BaseColor.W < 1 || m.Unlit || m.Clearcoat > 0 || m.AlphaMode != render3d.AlphaOpaque
}

// Named reports whether name matches one of patterns, which may hold * and ? and ignore case.
func Named(patterns []string, name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(patterns, func(p string) bool {
		ok, err := path.Match(strings.ToLower(p), name)
		return err == nil && ok
	})
}
