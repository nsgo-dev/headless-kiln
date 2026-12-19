package scenecore7

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// MeshFrame returns the frame of a mesh file of ext (".stl", ".obj", ".glb", ...) in unit (m, cm, mm or in) with up axis up (y or z); an empty unit or up takes the format's default, millimetres and Z for STL and metres and Y for the others.
func MeshFrame(ext, unit, up string) (scenecore6.ModelFrame, error) {
	stl := strings.EqualFold(ext, ".stl")
	if unit == "" {
		unit = "m"
		if stl {
			unit = "mm"
		}
	}
	perMetre, err := scenecore1.UnitScale(unit)
	if err != nil {
		return scenecore6.ModelFrame{}, err
	}
	f := scenecore6.ModelFrame{Scale: 1 / perMetre, ZUp: stl}
	switch up {
	case "":
	case "y":
		f.ZUp = false
	case "z":
		f.ZUp = true
	default:
		return scenecore6.ModelFrame{}, fmt.Errorf("scene: unknown up axis %q (want y or z)", up)
	}
	return f, nil
}
