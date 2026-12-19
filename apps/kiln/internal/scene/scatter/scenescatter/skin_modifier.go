package scenescatter

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// SkinMeshStats reports the generated mesh and optional armature statistics.
type SkinMeshStats struct {
	Nodes      int                          `json:"nodes"`
	Edges      int                          `json:"edges"`
	Resolution int                          `json:"resolution"`
	Blend      float64                      `json:"blend"`
	Smooth     int                          `json:"smooth"`
	Subdivide  int                          `json:"subdivide"`
	Vertices   int                          `json:"vertices"`
	Triangles  int                          `json:"triangles"`
	Watertight bool                         `json:"watertight"`
	Rigged     bool                         `json:"rigged"`
	Root       string                       `json:"root,omitempty"`
	Joints     int                          `json:"joints,omitempty"`
	Bones      []scenesculpt.SculptBoneInfo `json:"bones,omitempty"`
	Bounds     scenecore4.Box               `json:"bounds"`
}
