package scenecore5

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

func MakeMeshEdge(u, v int) scenecore2.MeshEdge {
	if u < v {
		return scenecore2.MeshEdge{A: u, B: v}
	}
	return scenecore2.MeshEdge{A: v, B: u}
}
