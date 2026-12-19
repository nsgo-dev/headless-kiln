package clitest2

import (
	"path/filepath"
)

// retargetKnight is NSGo Game's CC0 knight (library/packs/cc0-adventurers/knight.gltf): a 12-bone humanoid standing with its arms down, whose bones carry the humanoid role names and whose Walk clip turns the spine, legs and upper arms and bobs the hips.
var RetargetKnight = filepath.Join("testdata", "retarget", "knight.gltf")

type RetargetPoseNode struct {
	Name string     `json:"name"`
	Pos  [3]float32 `json:"pos"`
}
