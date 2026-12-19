package scenecore2

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/core"
)

func TestCloneMeshCopiesColors(t *testing.T) {
	m := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, Colors: []core.Color{1, 2, 3}}
	c := CloneMesh(m)
	c.Colors[0] = 9
	if m.Colors[0] != 1 {
		t.Error("cloneMesh shares the Colors backing array")
	}
}
