package scenecore5

import (
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// GLBRigCounts reports how many skins and animations a GLB carries, so a command that bakes transforms into vertices can tell it would break a rig or drop clips.
func GLBRigCounts(glb []byte) (skins, animations int, err error) {
	doc, _, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return 0, 0, err
	}
	var arr []json.RawMessage
	if raw, ok := doc["skins"]; ok {
		if err := json.Unmarshal(raw, &arr); err != nil {
			return 0, 0, fmt.Errorf("skins: %w", err)
		}
		skins = len(arr)
	}
	arr = nil
	if raw, ok := doc["animations"]; ok {
		if err := json.Unmarshal(raw, &arr); err != nil {
			return 0, 0, fmt.Errorf("animations: %w", err)
		}
		animations = len(arr)
	}
	return skins, animations, nil
}
