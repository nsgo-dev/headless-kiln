package clicore

import (
	_ "image/jpeg"
	"path/filepath"
	"strings"
)

func IsStandaloneModelPath(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".glb", ".gltf", ".obj", ".stl":
		return true
	}
	return false
}
