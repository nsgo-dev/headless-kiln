package scenelod

import (
	"testing"
)

// TestImageName takes off the one "image <n> (...)" wrapper an NSGo Game load adds, keeping a name the image really has, wrappers and all, and names kiln gave textures it made.
func TestImageName(t *testing.T) {
	for in, want := range map[string]string{
		"image 3 (FaceDecals_baseColor)":              "FaceDecals_baseColor",
		"image 0 (tide-healer-mesh_baseColor (toon))": "tide-healer-mesh_baseColor (toon)",
		"image 0 (image 1 (front))":                   "image 1 (front)",
		"image 3":                                     "",
		"image 2 (image 2)":                           "image 2",
		"hair (image 4 (x))":                          "hair (image 4 (x))",
		"my image 4 (raw)":                            "my image 4 (raw)",
		"albedo":                                      "albedo",
		"albedo (toon)":                               "albedo (toon)",
		"image 1 (a (b) c)":                           "a (b) c",
		"image 7 (unbalanced":                         "image 7 (unbalanced",
		"image x (y)":                                 "image x (y)",
	} {
		if got := imageName(in); got != want {
			t.Errorf("imageName(%q) = %q, want %q", in, got, want)
		}
	}
}
