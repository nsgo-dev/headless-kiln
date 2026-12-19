package scenefbx

import (
	"strconv"
	"strings"
)

// toonSkinMaterial reports whether a material is one of the bare-skin parts kiln mesh -toon makes: face or skin, or face-<n> or skin-<n> when it split several source materials.
func ToonSkinMaterial(name string) bool {
	base, n, numbered := strings.Cut(name, "-")
	if numbered {
		if _, err := strconv.Atoi(n); err != nil {
			return false
		}
	}
	return base == ToonPartNames[ToonFace] || base == ToonPartNames[toonSkin]
}
