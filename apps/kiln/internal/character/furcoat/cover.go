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

// LongFrom is how many times AutoLength fur is at which it grows as locks of hair unless it says otherwise: shells part into steps where the eye can follow a single strand that far.
const LongFrom = 2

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

// furWords say that a material is fur, peltWords that it is a part or a marking of a furry animal, pawWords that it is one of its paws, and personWords that the figure is a person, who only wears fur.
var (
	furWords    = []string{"fur", "furry", "pelt", "fluff", "fluffy", "fuzz", "fuzzy", "fleece"}
	peltWords   = []string{"belly", "tummy", "underbelly", "chest", "breast", "throat", "neck", "muzzle", "snout", "face", "cheek", "forehead", "brow", "eyebrow", "mask", "ear", "tail", "leg", "arm", "limb", "body", "torso", "head", "rump", "back", "saddle", "sock", "stripe", "spot", "patch", "marking", "mark", "blaze", "ruff", "cream", "white", "black", "grey", "gray", "brown", "tan", "beige", "ginger", "orange", "dark", "light", "pale"}
	pawWords    = []string{"paw", "foot", "feet", "toe", "finger", "hand"}
	personWords = []string{"skin", "flesh", "hair", "human", "makeup", "lipstick"}
)

// faceWords are the bare things of an animal round which its fur is short, and eyeWords and noseWords its eyes and its nose, from which the fur flows.
var (
	faceWords = []string{"eye", "eyeball", "nose", "nostril", "mouth", "lip", "tongue", "tooth", "teeth", "beak", "claw", "nail", "hoof", "hooves", "pad"}
	eyeWords  = []string{"eye", "eyeball", "pupil", "iris", "sclera"}
	noseWords = []string{"nose", "nostril", "beak"}
)

// FaceName reports whether a material of this name is a bare thing of an animal round which its fur is short, such as an eye or a claw.
func FaceName(name string) bool { return says(name, faceWords) }

// EyeName reports whether a material of this name is an eye's.
func EyeName(name string) bool { return says(name, eyeWords) }

// NoseName reports whether a material of this name is a nose's.
func NoseName(name string) bool { return says(name, noseWords) }

// BareName reports whether a material of this name is no furry one, such as an eye's, a claw's or a collar's.
func BareName(name string) bool { return says(name, bareWords) }

// FurName reports whether a material of this name is fur, such as fur or brown_fur.
func FurName(name string) bool { return says(name, furWords) }

// PeltName reports whether a material of this name belongs to a furry animal's coat when there is one, such as its belly's or its stripes'.
func PeltName(name string) bool { return says(name, peltWords) }

// PawName reports whether a material of this name is an animal's paws, whose fingers and toes fur would bury.
func PawName(name string) bool { return says(name, pawWords) }

// PersonName reports whether a material of this name belongs to a person.
func PersonName(name string) bool { return says(name, personWords) }

// says reports whether a word of name, in the singular or the plural, is among those of list.
func says(name string, list []string) bool {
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
		return slices.Contains(list, w) || slices.Contains(list, strings.TrimSuffix(w, "s")) || slices.Contains(list, strings.TrimSuffix(w, "es"))
	})
}

// GlossyBelow is the roughness below which a surface is too glossy for fur.
const GlossyBelow = 0.35

// BareLook reports whether m looks like no surface fur grows on: glossy, metal, glowing, see-through or lacquered.
func BareLook(m *scenemodel.Material) bool {
	e := m.Emissive
	return m.Roughness < GlossyBelow && m.MetallicRoughnessTexture == nil || m.Metallic > 0.5 && m.MetallicRoughnessTexture == nil || e.X+e.Y+e.Z > 0 || m.BaseColor.W < 1 || m.Unlit || m.Clearcoat > 0 || m.AlphaMode != render3d.AlphaOpaque
}

// Named reports whether name matches one of patterns, which may hold * and ? and ignore case.
func Named(patterns []string, name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(patterns, func(p string) bool {
		ok, err := path.Match(strings.ToLower(p), name)
		return err == nil && ok
	})
}
