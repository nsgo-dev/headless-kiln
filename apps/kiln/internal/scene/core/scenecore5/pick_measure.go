package scenecore5

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// PickResult is the raycast result for one screen pixel (X, Y) in a W x H viewport.
type PickResult struct {
	X        int             `json:"x"`
	Y        int             `json:"y"`
	Hit      bool            `json:"hit"`
	Object   string          `json:"object,omitempty"`
	Pos      *scenecore2.Vec `json:"pos,omitempty"`
	Normal   *scenecore2.Vec `json:"normal,omitempty"`
	Distance float64         `json:"distance,omitempty"`
}

// MeasureResult reports the exact closest distance between the meshes of two scene objects (and their subtrees): 0 when they intersect, with Penetration how deep the deepest vertex of either lies inside the other.
type MeasureResult struct {
	A            string         `json:"a"`
	B            string         `json:"b"`
	Distance     float64        `json:"distance"`
	Touching     bool           `json:"touching"`
	Intersecting bool           `json:"intersecting"`
	Penetration  float64        `json:"penetration,omitempty"`
	PointA       scenecore2.Vec `json:"pointA"`
	PointB       scenecore2.Vec `json:"pointB"`
	Delta        scenecore2.Vec `json:"delta"`
	CenterDelta  scenecore2.Vec `json:"centerDelta"`
}
