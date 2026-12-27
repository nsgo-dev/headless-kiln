package scenecore2

import (
	"fmt"
	"math"
	"strings"
)

// ImportOptions configures standalone 3D model loading (.glb, .gltf, .obj, .stl).
type ImportOptions struct {
	// Center horizontally centers the model at X=0, Z=0 (and Y=0 when Ground is false).
	Center bool
	// Ground places the bottom of the model at Y=0.
	Ground bool
	// Floor adds a neutral ground plane under the model.
	Floor bool
	// NormalizeSize, when > 0, uniformly scales the model so its largest dimension equals NormalizeSize metres.
	NormalizeSize float64
}

// ImportCameraNearYAML is the camera's near line for ImportCameraNear, empty for the default.
func ImportCameraNearYAML(near *float32) string {
	if near == nil {
		return ""
	}
	return fmt.Sprintf("          near: %.4g\n", *near)
}

func ImportRound4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

// PreviewID returns the ID of an object staged around a model, such as its camera "cam" or its light "key_light": id itself, or "preview_"+id when an object of the scene has that ID already, as a model imported from cam.glb does.
func PreviewID(id string, taken func(id string) bool) string {
	for taken(id) {
		id = "preview_" + id
	}
	return id
}

func SanitizeImportID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "asset"
	}
	return out
}
