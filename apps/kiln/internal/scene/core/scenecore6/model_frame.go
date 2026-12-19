package scenecore6

import (
	"fmt"
	"math"
	"strings"
)

// ModelFrame is how a model file's coordinates map into a scene's metres with Y up: Scale converts the file's unit to metres and ZUp turns a Z-up file upright. kiln reads and writes STL, which carries no unit and which slicers and CAD tools read as millimetres with Z up, that way by default, and every other mesh format as metres with Y up, as glTF defines them.
type ModelFrame struct {
	Scale float64
	ZUp   bool
}

// ObjectYAML is the transform lines of a scene object placing a model file of frame f, its scale multiplied by extra, at indent; empty for a metre, Y-up file at extra 1. The rotation turns +Z up into +Y and +Y into -Z, undoing the axis swap a Z-up export makes.
func (f ModelFrame) ObjectYAML(indent string, extra float64) string {
	var b strings.Builder
	if f.ZUp {
		fmt.Fprintf(&b, "%srotX: %.9g\n", indent, -math.Pi/2)
	}
	if s := f.Scale * extra; math.Abs(s-1) > 1e-9 {
		fmt.Fprintf(&b, "%sscaleX: %.6g\n%sscaleY: %.6g\n%sscaleZ: %.6g\n", indent, s, indent, s, indent, s)
	}
	return b.String()
}
