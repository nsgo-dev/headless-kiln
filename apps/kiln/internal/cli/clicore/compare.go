package clicore

import (
	_ "image/jpeg"
)

// IsStandaloneModelPath reports whether p names a model file kiln render, compare, inspect, check and the other commands that take a scene or a model stage on its own: any file IsMeshModel names, a non-glTF one converted as it loads.
func IsStandaloneModelPath(p string) bool {
	return IsMeshModel(p)
}
