package formspec

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// authoring maps the ending of an authoring file to the command that builds it.
var authoring = []struct{ suffix, command string }{
	{".sculpt.yaml", "sculpt"}, {".cad.yaml", "cad"}, {".assembly.yaml", "assemble"}, {".texture.yaml", "texture"},
}

// BuildCommand returns the kiln command that builds the authoring file path, such as sculpt for a *.sculpt.yaml, or "" when it is none.
func BuildCommand(path string) string {
	for _, a := range authoring {
		if strings.HasSuffix(strings.ToLower(path), a.suffix) {
			return a.command
		}
	}
	return ""
}

// ModelExts are the endings of the model files commands write.
var ModelExts = []string{".glb", ".gltf", ".obj", ".stl", ".fbx", ".ply", ".3mf", ".step", ".dae", ".usda", ".usdc", ".usdz", ".abc", ".blend"}

// Unbuilt returns the line that builds path, a model file that is not there, from the authoring file of its name beside it, in the folder above or in the working directory; "" when there is none.
func Unbuilt(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if !slices.Contains(ModelExts, ext) {
		return ""
	}
	if _, err := os.Stat(path); err == nil {
		return ""
	}
	dir, name := filepath.Split(filepath.Clean(path))
	name = name[:len(name)-len(ext)]
	for _, d := range []string{dir, filepath.Join(dir, ".."), ""} {
		for _, a := range authoring {
			if a.command == "texture" {
				continue
			}
			if src := filepath.Join(d, name+a.suffix); isFile(src) {
				return "kiln " + a.command + " " + src + " -o " + path
			}
		}
	}
	return ""
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
