package scenecore4

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// moElementSize is the tightly packed size of one element of accessor a.
func MoElementSize(a map[string]any) int {
	ct, _ := scenecore2.QzInt(a["componentType"])
	size := map[int]int{5120: 1, 5121: 1, 5122: 2, 5123: 2, 5125: 4, 5126: 4}[ct]
	comps := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT2": 4, "MAT3": 9, "MAT4": 16}[fmt.Sprint(a["type"])]
	return size * comps
}
