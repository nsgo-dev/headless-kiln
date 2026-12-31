package scenecore6

import (
	"encoding/json"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// glbImageRoles maps each image index to how the materials sample it through their textures: one of the core material slots when every use agrees, else other. KHR_materials_clearcoat's normal map counts as a normal map, so a glb whose writer kept clearcoat is resized correctly; other extension maps do not count.
func GlbImageRoles(doc map[string]json.RawMessage, n int) []string {
	slotRoles := map[string]string{
		"baseColorTexture":         "baseColor",
		"metallicRoughnessTexture": "metallicRoughness",
		"normalTexture":            "normal",
		"occlusionTexture":         "occlusion",
		"emissiveTexture":          "emissive",
		"clearcoatNormalTexture":   "normal",
	}
	roles := make([]string, n)
	for i, use := range scenecore4.GLBImageUses(doc, n) {
		for _, slot := range use.Slots {
			switch r := slotRoles[slot]; {
			case r == "":
			case roles[i] == "", roles[i] == r:
				roles[i] = r
			default:
				roles[i] = "other"
			}
		}
		if roles[i] == "" {
			roles[i] = "other"
		}
	}
	return roles
}

// ColorImageRole reports whether role, one GlbImageRoles gives, is that of an image whose colours are seen as they are.
func ColorImageRole(role string) bool { return role == "baseColor" || role == "emissive" }

// GLBImageSRGB reports for each image whether it holds color, and so is encoded with the sRGB transfer function: an image a color slot samples (base color, emissive, and the *ColorTexture maps of material extensions such as sheen and specular), or one no data slot samples, as NSGo Game's model packer decides.
func GLBImageSRGB(doc map[string]json.RawMessage, n int) []bool {
	out := make([]bool, n)
	for i, use := range scenecore4.GLBImageUses(doc, n) {
		color, data := false, false
		for _, slot := range use.Slots {
			if scenecore2.GLBColorSlot(slot) {
				color = true
			} else {
				data = true
			}
		}
		out[i] = color || !data
	}
	return out
}
